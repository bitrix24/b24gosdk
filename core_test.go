package b24gosdk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitrix24/b24gosdk/internal/rest"
)

func TestInjectAuth(t *testing.T) {
	t.Run("nil params", func(t *testing.T) {
		out, err := injectAuth(nil, "tok")
		if err != nil {
			t.Fatalf("injectAuth: %v", err)
		}
		m, ok := out.(map[string]any)
		if !ok || m["auth"] != "tok" {
			t.Errorf("out = %#v, want map with auth=tok", out)
		}
	})

	t.Run("map[string]any", func(t *testing.T) {
		out, err := injectAuth(map[string]any{"fields": 1}, "tok")
		if err != nil {
			t.Fatalf("injectAuth: %v", err)
		}
		m := out.(map[string]any)
		if m["auth"] != "tok" || m["fields"] != 1 {
			t.Errorf("out = %#v, want auth=tok and fields kept", m)
		}
	})

	t.Run("map[string]string", func(t *testing.T) {
		out, err := injectAuth(map[string]string{"ID": "5"}, "tok")
		if err != nil {
			t.Fatalf("injectAuth: %v", err)
		}
		m, ok := out.(map[string]any)
		if !ok || m["auth"] != "tok" || m["ID"] != "5" {
			t.Errorf("out = %#v, want map[string]any with auth and ID", out)
		}
	})

	t.Run("struct is accepted", func(t *testing.T) {
		params := struct {
			ID int `json:"ID"`
		}{5}
		out, err := injectAuth(params, "tok")
		if err != nil {
			t.Fatalf("injectAuth: %v", err)
		}
		m, ok := out.(map[string]any)
		if !ok {
			t.Fatalf("out = %#v, want map", out)
		}
		if m["auth"] != "tok" || m["ID"] != float64(5) {
			t.Errorf("out = %#v, want auth=tok and ID=5", m)
		}
	})

	t.Run("non-object params are rejected", func(t *testing.T) {
		_, err := injectAuth([]int{1, 2}, "tok")
		if err == nil || !strings.Contains(err.Error(), "JSON object") {
			t.Errorf("error = %v, want JSON object error", err)
		}
	})

	t.Run("callers map is not mutated", func(t *testing.T) {
		params := map[string]any{"ID": "5"}
		if _, err := injectAuth(params, "tok"); err != nil {
			t.Fatalf("injectAuth: %v", err)
		}
		if _, leaked := params["auth"]; leaked {
			t.Error("token leaked into the caller's map")
		}
		if len(params) != 1 {
			t.Errorf("caller's map = %#v, want untouched", params)
		}
	})
}

func TestCoreCallReturnsMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":[{"ID":"1"}],"next":50,"total":250,"time":{"duration":0.1}}`))
	}))
	defer srv.Close()

	core := newCore(srv.URL)
	res, err := core.Call(context.Background(), "crm.deal.list", nil)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if string(res.Result) != `[{"ID":"1"}]` {
		t.Errorf("Result = %s", res.Result)
	}
	if res.Next == nil || *res.Next != 50 {
		t.Errorf("Next = %v, want 50", res.Next)
	}
	if res.Total == nil || *res.Total != 250 {
		t.Errorf("Total = %v, want 250", res.Total)
	}
	if len(res.Time) == 0 {
		t.Error("Time is empty, want raw time block")
	}
}

func TestCoreCallJSONStillReturnsResultOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":42,"next":50,"total":250}`))
	}))
	defer srv.Close()

	core := newCore(srv.URL)
	res, err := core.CallJSON(context.Background(), "crm.deal.list", nil)
	if err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
	if string(res) != "42" {
		t.Errorf("result = %s, want 42", res)
	}
}

func TestCoreCallNilSafety(t *testing.T) {
	var core *Core
	if _, err := core.Call(context.Background(), "m", nil); err == nil {
		t.Error("nil core Call: want error")
	}
}

func TestCoreCallJSONInjectsAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if body["auth"] != "tok" {
			t.Errorf("auth = %v, want tok", body["auth"])
		}
		if body["ID"] != "5" {
			t.Errorf("ID = %v, want 5 (params must be kept)", body["ID"])
		}
		_, _ = w.Write([]byte(`{"result":1}`))
	}))
	defer srv.Close()

	core := newCore(srv.URL, WithAccessToken("tok"))
	if _, err := core.CallJSON(context.Background(), "crm.deal.get", map[string]any{"ID": "5"}); err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
}

func TestCoreCallMultipartInjectsAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
		}
		if got := r.FormValue("auth"); got != "tok" {
			t.Errorf("auth = %q, want tok", got)
		}
		_, _ = w.Write([]byte(`{"result":1}`))
	}))
	defer srv.Close()

	core := newCore(srv.URL, WithAccessToken("tok"))
	if _, err := core.CallMultipart(context.Background(), "some.upload", nil, nil); err != nil {
		t.Fatalf("CallMultipart: %v", err)
	}
}

func TestCoreWebhookNoAuthInjected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if _, ok := body["auth"]; ok {
			t.Error("webhook call must not inject auth")
		}
		_, _ = w.Write([]byte(`{"result":1}`))
	}))
	defer srv.Close()

	core := newCore(srv.URL)
	// Webhook mode also accepts structs since no auth injection happens.
	if _, err := core.CallJSON(context.Background(), "crm.deal.get", struct{ ID int }{5}); err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
}

func TestSetAccessToken(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotAuth, _ = body["auth"].(string)
		_, _ = w.Write([]byte(`{"result":1}`))
	}))
	defer srv.Close()

	client := NewOAuthClient(srv.URL, "old")
	ctx := context.Background()

	if _, err := client.Core().CallJSON(ctx, "user.current", nil); err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
	if gotAuth != "old" {
		t.Errorf("auth = %q, want old", gotAuth)
	}

	client.SetAccessToken("  new  ")
	if _, err := client.Core().CallJSON(ctx, "user.current", nil); err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
	if gotAuth != "new" {
		t.Errorf("auth = %q, want new (trimmed)", gotAuth)
	}
}

func TestNilSafety(t *testing.T) {
	var core *Core
	core.SetAccessToken("x") // must not panic
	if _, err := core.CallJSON(context.Background(), "m", nil); err == nil {
		t.Error("nil core CallJSON: want error")
	}
	if _, err := core.CallMultipart(context.Background(), "m", nil, nil); err == nil {
		t.Error("nil core CallMultipart: want error")
	}
	if core.BaseURL() != "" {
		t.Error("nil core BaseURL: want empty string")
	}

	var client *Client
	client.SetAccessToken("x") // must not panic
}

func TestWrapAPIError(t *testing.T) {
	if wrapAPIError(nil) != nil {
		t.Error("wrapAPIError(nil) must be nil")
	}

	plain := errors.New("plain")
	if got := wrapAPIError(plain); got != plain {
		t.Errorf("plain error must pass through, got %v", got)
	}

	restErr := &rest.APIError{Code: "C", Description: "D", HTTPStatus: 418, RawBody: "raw"}
	got := wrapAPIError(restErr)
	var apiErr *APIError
	if !errors.As(got, &apiErr) {
		t.Fatalf("got %T, want *APIError", got)
	}
	if apiErr.Code != "C" || apiErr.Description != "D" || apiErr.HTTPStatus != 418 || apiErr.RawBody != "raw" {
		t.Errorf("fields not copied: %+v", apiErr)
	}
}

func TestOptions(t *testing.T) {
	hc := &http.Client{Timeout: 5 * time.Second}
	core := newCore("https://x/rest",
		WithHTTPClient(hc),
		WithRetry(RetryConfig{MaxAttempts: 2, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond}),
		WithAccessToken("  tok  "),
	)
	if core.client.HTTPClient != hc {
		t.Error("WithHTTPClient not applied")
	}
	if core.client.Retry.MaxAttempts != 2 {
		t.Errorf("WithRetry not applied: %+v", core.client.Retry)
	}
	if core.authToken != "tok" {
		t.Errorf("WithAccessToken = %q, want trimmed tok", core.authToken)
	}
	if core.BaseURL() != "https://x/rest/" {
		t.Errorf("BaseURL = %q, want normalized", core.BaseURL())
	}
}

// WithTimeout must bound the call the caller marked, and nothing else.
func TestWithTimeoutEndsACallThatStalls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(300 * time.Millisecond): // far past the 50ms bound
		case <-r.Context().Done(): // the client hung up, which is the point
		}
		io.WriteString(w, `{"result":true}`)
	}))
	defer srv.Close()

	core := NewClient(srv.URL).Core()
	ctx := context.Background()

	_, err := core.Call(ctx, "crm.deal.get", nil, WithTimeout(50*time.Millisecond))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want a deadline", err)
	}

	// The caller's context must be untouched: the bound belongs to the call, so
	// a timed-out page must not poison the walk or the request it came from.
	if err := ctx.Err(); err != nil {
		t.Errorf("the caller's context was cancelled by the call: %v", err)
	}
}

// The bound covers the RETRIES, not just one attempt.
//
// QUERY_LIMIT_EXCEEDED is retried unconditionally with a one-second backoff, so
// four attempts take over three seconds. A caller who asked for 50ms must get an
// answer at 50ms — which only happens if the deadline reaches the sleep between
// attempts as well as the request itself.
func TestWithTimeoutCoversTheRetryBackoff(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `{"error":"QUERY_LIMIT_EXCEEDED","error_description":"too many"}`)
	}))
	defer srv.Close()

	start := time.Now()
	_, err := NewClient(srv.URL).Core().Call(context.Background(), "crm.deal.list", nil,
		WithTimeout(50*time.Millisecond))
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want a deadline", err)
	}
	if elapsed > time.Second {
		t.Errorf("call took %v: the deadline did not reach the backoff sleep", elapsed)
	}
	if n := atomic.LoadInt32(&attempts); n != 1 {
		t.Errorf("attempts = %d, want 1: the deadline fired during the first backoff", n)
	}
}

// Without the option there is no per-call bound. A call that simply takes a
// while must still succeed, or the option would have changed the default for
// everyone.
func TestCallHasNoDeadlineOfItsOwnByDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		io.WriteString(w, `{"result":true}`)
	}))
	defer srv.Close()

	if _, err := NewClient(srv.URL).Core().Call(context.Background(), "crm.deal.get", nil); err != nil {
		t.Fatalf("Call: %v", err)
	}
}

// A deadline the CALLER already set must not be widened by a longer WithTimeout:
// the two bounds compose, and the earlier one wins.
func TestWithTimeoutDoesNotOutliveTheCallersDeadline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(300 * time.Millisecond):
		case <-r.Context().Done():
		}
		io.WriteString(w, `{"result":true}`)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := NewClient(srv.URL).Core().Call(ctx, "crm.deal.get", nil, WithTimeout(time.Hour))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want a deadline", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("call took %v: the caller's deadline was overridden", elapsed)
	}
}
