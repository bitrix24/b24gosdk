package b24test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	b24 "github.com/bitrix24/b24gosdk"
)

// Portal is a fake Bitrix24 that answers REST calls with canned replies and
// records what it was asked.
//
// It speaks the real wire protocol — the path is /<method>.json, the reply is an
// envelope, an error comes back with the status the portal really uses — so code
// under test goes through the SDK's actual decode, retry and error-classification
// path rather than around it.
//
// A Portal is safe for concurrent use, because the code under test may well make
// concurrent calls.
type Portal struct {
	t      testing.TB
	srv    *httptest.Server
	mu     sync.Mutex
	routes map[string]*route
	calls  []Call
}

type route struct {
	replies [][]byte
	status  []int
	n       int
}

// Call is one request the portal received.
type Call struct {
	// Method is the REST method name, taken from the path.
	Method string
	// Params is the decoded JSON body, or nil for a body that was not JSON.
	Params map[string]any
	// Body is the raw request body.
	Body []byte
}

// NewPortal starts a fake portal and stops it when the test ends.
func NewPortal(t testing.TB) *Portal {
	t.Helper()
	p := &Portal{t: t, routes: map[string]*route{}}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	return p
}

// On queues replies for a method. Each call consumes the next one; the last
// reply repeats once the queue is exhausted, so a method that is called an
// unpredictable number of times needs only one reply.
//
//	p.On("crm.deal.get", b24test.Result(deal))
//	p.On("crm.deal.list",
//		b24test.ListResult(page1, b24test.Ptr(50), b24test.Ptr(51)),
//		b24test.ListResult(page2, nil, b24test.Ptr(51)))
func (p *Portal) On(method string, replies ...[]byte) *Portal {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := p.routes[method]
	if r == nil {
		r = &route{}
		p.routes[method] = r
	}
	for _, b := range replies {
		r.replies = append(r.replies, b)
		r.status = append(r.status, http.StatusOK)
	}
	return p
}

// OnError queues an error reply, sent with the HTTP status Bitrix24 really uses
// for that code — 503 for QUERY_LIMIT_EXCEEDED, 401 for expired_token, and so
// on. Getting the status right is the point: an SDK that reads the body only on
// 2xx sees none of these.
func (p *Portal) OnError(method, code, description string) *Portal {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := p.routes[method]
	if r == nil {
		r = &route{}
		p.routes[method] = r
	}
	r.replies = append(r.replies, ErrorBody(code, description))
	r.status = append(r.status, StatusFor(code))
	return p
}

// URL is the portal's base URL, in the shape of an inbound webhook.
func (p *Portal) URL() string { return p.srv.URL + "/rest/1/testwebhooksecret/" }

// Client returns a client wired to this portal.
func (p *Portal) Client(opts ...b24.Option) *b24.Client {
	return b24.NewClient(p.URL(), opts...)
}

// Calls returns every request the portal received, in order.
func (p *Portal) Calls() []Call {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Call(nil), p.calls...)
}

// CallsTo returns the requests for one method.
func (p *Portal) CallsTo(method string) []Call {
	var out []Call
	for _, c := range p.Calls() {
		if c.Method == method {
			out = append(out, c)
		}
	}
	return out
}

// Reset forgets the recorded calls, leaving the queued replies alone.
func (p *Portal) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = nil
}

func (p *Portal) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	method := strings.TrimSuffix(strings.TrimPrefix(pathTail(r.URL.Path), "/"), ".json")

	call := Call{Method: method, Body: body}
	var params map[string]any
	if err := json.Unmarshal(body, &params); err == nil {
		call.Params = params
	}

	p.mu.Lock()
	p.calls = append(p.calls, call)
	rt := p.routes[method]
	var reply []byte
	status := http.StatusOK
	if rt != nil && len(rt.replies) > 0 {
		i := rt.n
		if i >= len(rt.replies) {
			i = len(rt.replies) - 1 // the last reply repeats
		}
		reply, status = rt.replies[i], rt.status[i]
		rt.n++
	}
	p.mu.Unlock()

	if reply == nil {
		// An unstubbed method is a test bug, not a portal error: say so loudly
		// rather than answering something plausible.
		p.t.Errorf("b24test: no reply queued for method %q", method)
		w.WriteHeader(http.StatusNotImplemented)
		_, _ = w.Write(ErrorBody("ERROR_METHOD_NOT_FOUND", "no reply queued in the test"))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(reply)
}

// pathTail returns everything after the webhook prefix, which is where the
// method name lives: /rest/1/secret/crm.deal.get.json -> /crm.deal.get.json
func pathTail(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[i:]
	}
	return path
}
