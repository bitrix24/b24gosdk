package b24gosdk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// batchServer captures the body the SDK sent and answers with the given JSON.
func batchServer(t *testing.T, reply string, captured *map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		if captured != nil {
			var got map[string]any
			if err := json.Unmarshal(body, &got); err != nil {
				t.Errorf("request body is not JSON: %v (%s)", err, body)
			}
			*captured = got
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, reply)
	}))
}

func TestBatchSendsMethodQueryPairs(t *testing.T) {
	var sent map[string]any
	srv := batchServer(t, `{"result":{"result":{"u":{"ID":1}},"result_error":[],"result_total":[],"result_next":[]}}`, &sent)
	defer srv.Close()

	b := NewBatch()
	if err := b.AddAs("u", "user.current", nil); err != nil {
		t.Fatal(err)
	}
	if err := b.AddAs("d", "crm.deal.list", map[string]any{
		"filter": map[string]any{">ID": 5},
		"select": []any{"ID", "TITLE"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b); err != nil {
		t.Fatalf("CallBatch: %v", err)
	}

	// halt travels as a real bool: the server treats the STRING "false" as
	// true, because it only checks that the key is set and non-empty.
	if got, ok := sent["halt"].(bool); !ok || got {
		t.Errorf("halt = %#v, want the bool false", sent["halt"])
	}

	cmd, ok := sent["cmd"].(map[string]any)
	if !ok {
		t.Fatalf("cmd = %#v, want an object", sent["cmd"])
	}
	// A method with no params still carries the separator, exactly as CRest
	// emits it.
	if cmd["u"] != "user.current?" {
		t.Errorf("cmd[u] = %#v, want %q", cmd["u"], "user.current?")
	}
	// Params ride as a PHP-bracket query, encoded exactly once.
	line, _ := cmd["d"].(string)
	method, query, found := strings.Cut(line, "?")
	if !found || method != "crm.deal.list" {
		t.Fatalf("cmd[d] = %q", line)
	}
	decoded, err := url.QueryUnescape(query)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"filter[>ID]=5", "select[0]=ID", "select[1]=TITLE"} {
		if !strings.Contains(decoded, want) {
			t.Errorf("query %q is missing %q", decoded, want)
		}
	}
}

// The server lifts next/total OUT of each command's result into their own
// sections, and spells an EMPTY section as [] while a populated one is {} —
// both in the same envelope.
func TestBatchDecodesSectionsAndTolerantEmptyArrays(t *testing.T) {
	srv := batchServer(t, `{"result":{
		"result":{"a":[{"ID":"1"}],"b":true},
		"result_error":[],
		"result_total":{"a":501},
		"result_next":{"a":50}
	}}`, nil)
	defer srv.Close()

	b := NewBatch()
	_ = b.AddAs("a", "crm.deal.list", nil)
	_ = b.AddAs("b", "crm.deal.update", nil)

	res, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b)
	if err != nil {
		t.Fatalf("CallBatch: %v", err)
	}
	if res.Total["a"] != 501 || res.Next["a"] != 50 {
		t.Errorf("total=%d next=%d, want 501/50", res.Total["a"], res.Next["a"])
	}
	raw, err := res.Get("a")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `[{"ID":"1"}]` {
		t.Errorf("result[a] = %s", raw)
	}
	if !res.Executed("b") {
		t.Error("b did not run")
	}
}

// A failed command comes back inside an HTTP 200, so the batch call "succeeds"
// while a command did not. The result must still carry what worked.
func TestBatchPartialFailureKeepsSuccesses(t *testing.T) {
	srv := batchServer(t, `{"result":{
		"result":{"ok":42},
		"result_error":{"bad":{"error":"ERROR_METHOD_NOT_FOUND","error_description":"no such method"}},
		"result_total":[],"result_next":[]
	}}`, nil)
	defer srv.Close()

	b := NewBatch()
	_ = b.AddAs("ok", "crm.deal.add", nil)
	_ = b.AddAs("bad", "nope.nope", nil)

	res, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b)
	if err == nil {
		t.Fatal("want a BatchError for the failed command")
	}
	var be *BatchError
	if !errors.As(err, &be) {
		t.Fatalf("err = %T, want *BatchError", err)
	}
	if len(be.Failed) != 1 || be.Failed["bad"].Code != "ERROR_METHOD_NOT_FOUND" {
		t.Errorf("Failed = %#v", be.Failed)
	}
	// The successes are NOT lost: retrying the whole batch would re-run them.
	if res == nil {
		t.Fatal("result was dropped along with the error")
	}
	if raw, err := res.Get("ok"); err != nil || string(raw) != "42" {
		t.Errorf("ok = %s, %v", raw, err)
	}
	// And the failed one reports its own error, not a missing key.
	if _, err := res.Get("bad"); err == nil {
		t.Error("Get(bad) returned no error")
	}
	if res.Executed("bad") != true {
		t.Error("a command that ran and failed counts as executed")
	}
}

// A command halt skipped is a different thing from one that ran and failed.
func TestBatchDistinguishesNeverRanFromFailed(t *testing.T) {
	srv := batchServer(t, `{"result":{
		"result":{"a":1},
		"result_error":{"b":{"error":"BOOM"}},
		"result_total":[],"result_next":[]
	}}`, nil)
	defer srv.Close()

	b := NewBatch()
	b.Halt = true
	_ = b.AddAs("a", "m1", nil)
	_ = b.AddAs("b", "m2", nil)
	_ = b.AddAs("c", "m3", nil)

	res, _ := NewClient(srv.URL).Core().CallBatch(context.Background(), b)
	if res.Executed("c") {
		t.Error("c never ran, but Executed says it did")
	}
	_, err := res.Get("c")
	if err == nil || !strings.Contains(err.Error(), "did not run") {
		t.Errorf("Get(c) = %v, want a 'did not run' error", err)
	}
}

func TestBatchRefusesOverlongBatch(t *testing.T) {
	b := NewBatch()
	for i := 0; i < MaxBatchCommands+1; i++ {
		if _, err := b.Add("crm.deal.add", nil); err != nil {
			t.Fatal(err)
		}
	}
	_, err := NewClient("https://example.invalid/rest/1/x/").Core().CallBatch(context.Background(), b)
	if !errors.Is(err, ErrBatchLengthExceeded) {
		t.Fatalf("err = %v, want ErrBatchLengthExceeded", err)
	}
}

func TestBatchChunksAtTheServerLimit(t *testing.T) {
	b := NewBatch()
	for i := 0; i < 120; i++ {
		_, _ = b.Add("crm.contact.add", map[string]any{"fields": map[string]any{"NAME": "x"}})
	}
	chunks := b.Chunks()
	if len(chunks) != 3 {
		t.Fatalf("120 commands split into %d chunks, want 3", len(chunks))
	}
	if chunks[0].Len() != 50 || chunks[1].Len() != 50 || chunks[2].Len() != 20 {
		t.Errorf("chunk sizes = %d/%d/%d", chunks[0].Len(), chunks[1].Len(), chunks[2].Len())
	}
	// A batch that fits is returned as-is, not copied into one chunk.
	small := NewBatch()
	_, _ = small.Add("user.current", nil)
	if got := small.Chunks(); len(got) != 1 || got[0] != small {
		t.Error("a short batch should be its own single chunk")
	}
}

func TestCallBatchChunkedMergesAndKeepsGoing(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		// The first chunk has one failure; the second is clean. A per-command
		// failure must not abandon the remaining chunks.
		if calls == 1 {
			io.WriteString(w, `{"result":{"result":{"cmd1":1},"result_error":{"cmd2":{"error":"BOOM"}},"result_total":[],"result_next":[]}}`)
			return
		}
		io.WriteString(w, `{"result":{"result":{"cmd51":3},"result_error":[],"result_total":[],"result_next":[]}}`)
	}))
	defer srv.Close()

	b := NewBatch()
	for i := 0; i < 51; i++ {
		_, _ = b.Add("crm.contact.add", nil)
	}

	res, err := NewClient(srv.URL).Core().CallBatchChunked(context.Background(), b)
	if calls != 2 {
		t.Errorf("sent %d requests, want 2", calls)
	}
	var be *BatchError
	if !errors.As(err, &be) || len(be.Failed) != 1 {
		t.Fatalf("err = %v, want a BatchError with one failure", err)
	}
	// Results from BOTH chunks survived.
	if _, err := res.Get("cmd1"); err != nil {
		t.Errorf("cmd1 from chunk 1 lost: %v", err)
	}
	if _, err := res.Get("cmd51"); err != nil {
		t.Errorf("cmd51 from chunk 2 lost: %v", err)
	}
}

func TestBatchRejectsDuplicateAndEmptyIDs(t *testing.T) {
	b := NewBatch()
	if err := b.AddAs("x", "m", nil); err != nil {
		t.Fatal(err)
	}
	// The server keeps only the last of a duplicated id, silently dropping a
	// command the caller believes it sent.
	if err := b.AddAs("x", "m2", nil); err == nil {
		t.Error("duplicate id was accepted")
	}
	if err := b.AddAs("", "m", nil); err == nil {
		t.Error("empty id was accepted")
	}
	if err := b.AddAs("y", "  ", nil); err == nil {
		t.Error("empty method was accepted")
	}
}

func TestRef(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   CmdID
		path []string
		want string
	}{
		{"whole result", "new_contact", nil, "$result[new_contact]"},
		{"one segment", "get_user", []string{"ID"}, "$result[get_user][ID]"},
		{"nested", "cmd4", []string{"49", "ID"}, "$result[cmd4][49][ID]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Ref(tc.id, tc.path...)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Ref = %q, want %q", got, tc.want)
			}
		})
	}
}

// A malformed placeholder does NOT fail server-side: the walk stops at the last
// resolved ancestor and substitutes it, so the call silently gets a wrong value.
// Ref must therefore refuse rather than return a string.
func TestRefRefusesWhatTheServerWouldMisread(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   CmdID
		path []string
	}{
		{"empty id", "", nil},
		{"whitespace terminates the placeholder", "get user", nil},
		{"dollar in id", "get$user", nil},
		{"bracket in id", "a[b]", nil},
		{"empty segment", "u", []string{""}},
		{"bracket in segment", "u", []string{"a]b"}},
		{"whitespace in segment", "u", []string{"a b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Ref(tc.id, tc.path...)
			if err == nil {
				t.Fatalf("Ref returned %q, want an error", got)
			}
			if !errors.Is(err, ErrBadRef) {
				t.Errorf("err = %v, want it to wrap ErrBadRef", err)
			}
		})
	}
}

// The chained batch a real integration writes: create, then reference the new
// id in the follow-up.
func TestBatchChainedWithRef(t *testing.T) {
	var sent map[string]any
	srv := batchServer(t, `{"result":{"result":{"c":7,"note":true},"result_error":[],"result_total":[],"result_next":[]}}`, &sent)
	defer srv.Close()

	b := NewBatch()
	b.Halt = true // a chained batch must halt; see the Halt doc
	if err := b.AddAs("c", "crm.contact.add", map[string]any{
		"fields": map[string]any{"NAME": "Ann"},
	}); err != nil {
		t.Fatal(err)
	}
	ref, err := Ref("c") // crm.contact.add answers with the bare id
	if err != nil {
		t.Fatal(err)
	}
	if err := b.AddAs("note", "crm.timeline.comment.add", map[string]any{
		"fields": map[string]any{"ENTITY_ID": ref, "ENTITY_TYPE": "contact"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b); err != nil {
		t.Fatal(err)
	}

	if halt, _ := sent["halt"].(bool); !halt {
		t.Error("halt was not sent as true")
	}
	cmd := sent["cmd"].(map[string]any)
	line, _ := cmd["note"].(string)
	decoded, err := url.QueryUnescape(line)
	if err != nil {
		t.Fatal(err)
	}
	// The placeholder must reach the server intact — the server decodes before
	// substituting, so it ships percent-encoded and arrives verbatim.
	if !strings.Contains(decoded, "fields[ENTITY_ID]=$result[c]") {
		t.Errorf("placeholder did not survive encoding: %q", decoded)
	}
}

func TestBatchRefusesEmpty(t *testing.T) {
	c := NewClient("https://example.invalid/rest/1/x/").Core()
	if _, err := c.CallBatch(context.Background(), NewBatch()); err == nil {
		t.Error("an empty batch was sent")
	}
	if _, err := c.CallBatchChunked(context.Background(), NewBatch()); err == nil {
		t.Error("an empty chunked batch was sent")
	}
}

// A struct is accepted the way Call accepts one.
func TestBatchAcceptsStructParams(t *testing.T) {
	var sent map[string]any
	srv := batchServer(t, `{"result":{"result":{"cmd1":1},"result_error":[],"result_total":[],"result_next":[]}}`, &sent)
	defer srv.Close()

	params := struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
	}{42, "x"}

	b := NewBatch()
	if _, err := b.Add("crm.deal.update", params); err != nil {
		t.Fatal(err)
	}
	if _, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	cmd := sent["cmd"].(map[string]any)
	line, _ := cmd["cmd1"].(string)
	if !strings.Contains(line, "id=42") || !strings.Contains(line, "title=x") {
		t.Errorf("struct params encoded as %q", line)
	}
}

// rawBatchServer captures the request body BYTE FOR BYTE.
//
// Decoding into a map — which the other batch tests do, and which is enough for
// them — destroys the very thing these tests are about: a Go map has no order.
func rawBatchServer(t *testing.T, reply string, body *[]byte) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		*body = b
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, reply)
	}))
}

// cmdOrderOf lists the command ids in the order they appear in the JSON, which
// is the order the server runs them in.
func cmdOrderOf(t *testing.T, body []byte) []string {
	t.Helper()
	var envelope struct {
		Cmd json.RawMessage `json:"cmd"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("request body is not JSON: %v (%s)", err, body)
	}
	dec := json.NewDecoder(strings.NewReader(string(envelope.Cmd)))
	if _, err := dec.Token(); err != nil { // the opening {
		t.Fatalf("cmd is not a JSON object: %v (%s)", err, envelope.Cmd)
	}
	var ids []string
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			t.Fatalf("read key: %v", err)
		}
		ids = append(ids, key.(string))
		var discard json.RawMessage
		if err := dec.Decode(&discard); err != nil {
			t.Fatalf("read value: %v", err)
		}
	}
	return ids
}

// A batch must reach the wire in SUBMISSION order, whatever the ids are called.
//
// The server runs the commands in the order they appear in the JSON. Held in a
// Go map they are written out SORTED, so a named command that sorts early runs
// before the commands that produce what it references. This is the shape that
// found it on a live portal: crm.address.add named after its address type, added
// last, executed first, and failed with "ENTITY_ID is not defined or invalid"
// because the requisite its $result pointed at did not exist yet.
func TestBatchKeepsSubmissionOrderWhateverTheIDsSortAs(t *testing.T) {
	var body []byte
	srv := rawBatchServer(t, `{"result":{"result":{}}}`, &body)
	defer srv.Close()

	b := NewBatch()
	b.Halt = true
	contact, err := b.Add("crm.contact.add", map[string]any{"fields": map[string]any{"NAME": "X"}})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := Ref(contact)
	if err != nil {
		t.Fatal(err)
	}
	requisite, err := b.Add("crm.requisite.add", map[string]any{
		"fields": map[string]any{"ENTITY_ID": ref},
	})
	if err != nil {
		t.Fatal(err)
	}
	reqRef, err := Ref(requisite)
	if err != nil {
		t.Fatal(err)
	}
	// "address_11" sorts BEFORE "cmd1" — the whole point.
	if err := b.AddAs("address_11", "crm.address.add", map[string]any{
		"fields": map[string]any{"ENTITY_ID": reqRef},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b); err != nil {
		t.Fatalf("CallBatch: %v", err)
	}

	got := cmdOrderOf(t, body)
	want := []string{"cmd1", "cmd2", "address_11"}
	if len(got) != len(want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sent %v, want %v: a consumer runs before its producer", got, want)
		}
	}
}

// Auto-generated ids hide the same bug until the TENTH command, because "cmd10"
// sorts before "cmd2". A chain of ten or more would break with ids the caller
// never chose and cannot see.
func TestBatchAutoIDsSurviveTheTenthCommand(t *testing.T) {
	var body []byte
	srv := rawBatchServer(t, `{"result":{"result":{}}}`, &body)
	defer srv.Close()

	b := NewBatch()
	var want []string
	for i := 1; i <= 12; i++ {
		id, err := b.Add("crm.deal.add", map[string]any{"fields": map[string]any{"TITLE": "d"}})
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, string(id))
	}

	if _, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b); err != nil {
		t.Fatalf("CallBatch: %v", err)
	}

	got := cmdOrderOf(t, body)
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("sent %v,\nwant %v", got, want)
		}
	}
}

// Chunking must not reorder either: each chunk is its own request, and the
// commands inside it keep the order they were added in.
func TestBatchChunksKeepOrderWithinEachRequest(t *testing.T) {
	var bodies [][]byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, b)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"result":{"result":{}}}`)
	}))
	defer srv.Close()

	b := NewBatch()
	var want []string
	for i := 0; i < MaxBatchCommands+5; i++ {
		id, err := b.Add("crm.deal.add", nil)
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, string(id))
	}

	if _, err := NewClient(srv.URL).Core().CallBatchChunked(context.Background(), b); err != nil {
		t.Fatalf("CallBatchChunked: %v", err)
	}
	if len(bodies) != 2 {
		t.Fatalf("sent %d requests, want 2", len(bodies))
	}

	var got []string
	for _, body := range bodies {
		got = append(got, cmdOrderOf(t, body)...)
	}
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("sent %v,\nwant %v", got, want)
		}
	}
}
