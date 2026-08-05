package b24gosdk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// pageServer answers each request with the next canned reply and records the
// bodies it was sent.
func pageServer(t *testing.T, replies []string, sent *[]map[string]any) *httptest.Server {
	t.Helper()
	var n int
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("request body is not JSON: %v (%s)", err, body)
		}
		if sent != nil {
			*sent = append(*sent, got)
		}
		if n >= len(replies) {
			t.Errorf("server asked for page %d, only %d canned", n+1, len(replies))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, replies[n])
		n++
	}))
}

// The walk echoes the server's own cursor and ends when the server stops
// sending one.
func TestPagesWalksTheServerCursor(t *testing.T) {
	var sent []map[string]any
	srv := pageServer(t, []string{
		`{"result":[{"ID":"1"},{"ID":"2"}],"next":50,"total":3}`,
		`{"result":[{"ID":"3"}],"total":3}`, // no next: the list is over
	}, &sent)
	defer srv.Close()

	p, err := NewClient(srv.URL).Core().Pages("crm.deal.list", map[string]any{
		"select": []any{"ID"},
	})
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	ctx := context.Background()
	for p.Next(ctx) {
		for _, row := range p.Rows() {
			var d struct {
				ID string `json:"ID"`
			}
			if err := json.Unmarshal(row, &d); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, d.ID)
		}
	}
	if err := p.Err(); err != nil {
		t.Fatalf("Err = %v", err)
	}
	if len(ids) != 3 || ids[0] != "1" || ids[2] != "3" {
		t.Errorf("ids = %v", ids)
	}
	if p.Count() != 3 {
		t.Errorf("Count = %d, want 3", p.Count())
	}
	// The first request carries no start; the second echoes next verbatim.
	if _, has := sent[0]["start"]; has {
		t.Errorf("first page sent a start: %#v", sent[0])
	}
	if got := sent[1]["start"]; got != float64(50) {
		t.Errorf("second page start = %#v, want 50", got)
	}
	// Total comes off the envelope of the page just read.
	if p.Page().Total == nil || *p.Page().Total != 3 {
		t.Errorf("Total = %v", p.Page().Total)
	}
}

// next:0 is a legitimate first-page offset, so only the ABSENCE of next ends a
// walk. Treating a zero value as the end would silently truncate a list.
func TestPagesEndsOnAbsentNextNotZero(t *testing.T) {
	srv := pageServer(t, []string{
		`{"result":[{"ID":"1"}],"next":0}`,
		`{"result":[{"ID":"2"}]}`,
	}, nil)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("crm.deal.list", nil)
	pages := 0
	for p.Next(context.Background()) {
		pages++
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if pages != 2 {
		t.Errorf("walked %d pages, want 2 (next:0 is not the end)", pages)
	}
}

// A method that ignores the cursor answers a valid success forever. Left alone
// that loop spends the customer's rate limit until something else breaks.
func TestPagesStopsWhenTheCursorDoesNotMove(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"result":[{"ID":"1"}],"next":50}`) // always page 1
	}))
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("some.list", nil)
	n := 0
	for p.Next(context.Background()) {
		n++
		if n > 5 {
			t.Fatal("the walk did not stop; it would run until the quota ran out")
		}
	}
	if !errors.Is(p.Err(), ErrCursorStalled) {
		t.Fatalf("Err = %v, want ErrCursorStalled", p.Err())
	}
}

// crm.item.list wraps rows in [items] and spells the id lowercase; tasks.task
// returns "id" but sorts by "ID". Both work without configuration.
func TestPagesKnownFamiliesNeedNoOptions(t *testing.T) {
	srv := pageServer(t, []string{`{"result":{"items":[{"id":1},{"id":2}]}}`}, nil)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("crm.item.list", map[string]any{"entityTypeId": 1})
	if !p.Next(context.Background()) {
		t.Fatalf("no page: %v", p.Err())
	}
	if len(p.Rows()) != 2 {
		t.Errorf("rows = %d, want 2", len(p.Rows()))
	}
}

// An unknown single-key wrapper is descended into; a multi-key object is
// refused rather than guessed at.
func TestPagesFindsRowsOrSaysWhy(t *testing.T) {
	srv := pageServer(t, []string{`{"result":{"whatever":[{"ID":"1"}]}}`}, nil)
	defer srv.Close()
	p, _ := NewClient(srv.URL).Core().Pages("x.list", nil)
	if !p.Next(context.Background()) {
		t.Fatalf("single-key wrapper was not descended: %v", p.Err())
	}

	srv2 := pageServer(t, []string{`{"result":{"ID":1,"TITLE":"a deal, not a list"}}`}, nil)
	defer srv2.Close()
	p2, _ := NewClient(srv2.URL).Core().Pages("crm.deal.get", nil)
	if p2.Next(context.Background()) {
		t.Error("a multi-key object was accepted as a row array")
	}
	if !errors.Is(p2.Err(), ErrNoRows) {
		t.Errorf("Err = %v, want ErrNoRows", p2.Err())
	}
}

func TestPagesWithRowPathAndIDField(t *testing.T) {
	srv := pageServer(t, []string{`{"result":{"a":{"b":[{"x":1}]}}}`}, nil)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("odd.list", nil, WithRowPath("a", "b"))
	if !p.Next(context.Background()) {
		t.Fatalf("WithRowPath did not find the rows: %v", p.Err())
	}
	if len(p.Rows()) != 1 {
		t.Errorf("rows = %d", len(p.Rows()))
	}
}

// Scan pages by id: start=-1 turns off the row count, and each page filters on
// the last id seen, so a deep page costs the same as a shallow one.
func TestScanPagesByID(t *testing.T) {
	var sent []map[string]any
	full := `{"result":[` + rowsWithIDs(1, 50) + `]}`
	srv := pageServer(t, []string{
		full,
		`{"result":[{"ID":"51"}]}`, // a short page ends the scan
	}, &sent)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Scan("crm.deal.list", nil)
	total := 0
	for p.Next(context.Background()) {
		total += len(p.Rows())
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if total != 51 {
		t.Errorf("scanned %d rows, want 51", total)
	}

	// start=-1 on every request: that is what turns off the count.
	for i, req := range sent {
		if req["start"] != float64(-1) {
			t.Errorf("request %d start = %#v, want -1", i, req["start"])
		}
	}
	// The first request has no id filter; the second filters above the last id
	// of the first page.
	if _, has := sent[0]["filter"]; has {
		t.Errorf("first scan request already filtered: %#v", sent[0]["filter"])
	}
	f, ok := sent[1]["filter"].(map[string]any)
	if !ok || f[">ID"] != "50" {
		t.Errorf("second request filter = %#v, want >ID = 50", sent[1]["filter"])
	}
	// And it orders by id ascending, or the cursor would be meaningless.
	if o, ok := sent[0]["order"].(map[string]any); !ok || o["ID"] != "ASC" {
		t.Errorf("order = %#v", sent[0]["order"])
	}
}

// A method that ignores the generated filter answers the same page forever.
func TestScanStopsWhenTheFilterIsIgnored(t *testing.T) {
	page := `{"result":[` + rowsWithIDs(1, 50) + `]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, page) // the same 50 rows, whatever we filter on
	}))
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Scan("stubborn.list", nil)
	n := 0
	for p.Next(context.Background()) {
		n++
		if n > 5 {
			t.Fatal("the scan did not stop")
		}
	}
	if !errors.Is(p.Err(), ErrCursorStalled) {
		t.Fatalf("Err = %v, want ErrCursorStalled", p.Err())
	}
}

// INV-PARAMS: the SDK writes only into maps it allocated. Scan writes the id
// bound into params["filter"], so a shallow copy would reach the caller's own
// nested map.
func TestPagerNeverMutatesCallerParams(t *testing.T) {
	srv := pageServer(t, []string{
		`{"result":[` + rowsWithIDs(1, 50) + `]}`,
		`{"result":[{"ID":"51"}]}`,
	}, nil)
	defer srv.Close()

	inner := map[string]any{"STAGE_ID": "NEW"}
	params := map[string]any{"filter": inner, "select": []any{"ID"}}

	p, _ := NewClient(srv.URL).Core().Scan("crm.deal.list", params)
	for p.Next(context.Background()) {
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}

	if _, leaked := inner[">ID"]; leaked {
		t.Errorf("the caller's nested filter was mutated: %#v", inner)
	}
	if len(inner) != 1 || inner["STAGE_ID"] != "NEW" {
		t.Errorf("caller's filter changed: %#v", inner)
	}
	if _, has := params["start"]; has {
		t.Errorf("the caller's params gained a start: %#v", params)
	}
	if _, has := params["order"]; has {
		t.Errorf("the caller's params gained an order: %#v", params)
	}
}

// user.get takes SORT/ORDER as top-level parameters and ignores order:{}.
func TestScanTopLevelOrderStyle(t *testing.T) {
	var sent []map[string]any
	srv := pageServer(t, []string{`{"result":[{"ID":"1"}]}`}, &sent)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Scan("user.get", nil)
	p.Next(context.Background())

	if sent[0]["SORT"] != "ID" || sent[0]["ORDER"] != "ASC" {
		t.Errorf("user.get got %#v, want top-level SORT/ORDER", sent[0])
	}
	if _, nested := sent[0]["order"]; nested {
		t.Error("user.get was sent a nested order it ignores")
	}
}

// An empty list is a normal answer, not an error.
func TestPagesEmptyList(t *testing.T) {
	srv := pageServer(t, []string{`{"result":[]}`}, nil)
	defer srv.Close()
	p, _ := NewClient(srv.URL).Core().Pages("crm.deal.list", nil)
	if !p.Next(context.Background()) {
		t.Fatalf("an empty list should still yield one page: %v", p.Err())
	}
	if len(p.Rows()) != 0 || p.Count() != 0 {
		t.Errorf("rows = %d, count = %d", len(p.Rows()), p.Count())
	}
	if p.Next(context.Background()) {
		t.Error("walked past the end")
	}
	if err := p.Err(); err != nil {
		t.Errorf("Err = %v, want nil", err)
	}
}

// A transport failure must surface at Err, not vanish into a false from Next.
func TestPagerSurfacesCallErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `{"error":"QUERY_LIMIT_EXCEEDED","error_description":"too many"}`)
	}))
	defer srv.Close()

	p, _ := NewClient(srv.URL, WithRetry(RetryConfig{MaxAttempts: 1})).Core().Pages("crm.deal.list", nil)
	if p.Next(context.Background()) {
		t.Fatal("Next reported a page after a 503")
	}
	var apiErr *APIError
	if !errors.As(p.Err(), &apiErr) || apiErr.Code != "QUERY_LIMIT_EXCEEDED" {
		t.Errorf("Err = %v, want the API error", p.Err())
	}
}

func rowsWithIDs(from, to int) string {
	out := ""
	for i := from; i <= to; i++ {
		if i > from {
			out += ","
		}
		out += `{"ID":"` + itoa(i) + `"}`
	}
	return out
}

// rowsDescending is rowsWithIDs the other way round, for a descending walk:
// the boundary id a descending scan filters on is the SMALLEST on the page,
// which only shows up if the rows arrive in the order the portal would send
// them.
func rowsDescending(from, to int) string {
	out := ""
	for i := from; i >= to; i-- {
		if i < from {
			out += ","
		}
		out += `{"ID":"` + itoa(i) + `"}`
	}
	return out
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

// A descending Scan must flip BOTH halves of its window.
//
// This is the test the option exists for. Reversing only the order gives
// order DESC + filter ">ID": rows ABOVE the newest one already seen, of which
// there are none — so the walk returns an empty second page, stops, and reports
// a complete export that contains only the first page. No error is raised
// anywhere along that path, which is why it has to be caught here.
func TestScanDescendingFlipsOrderAndBound(t *testing.T) {
	var sent []map[string]any
	srv := pageServer(t, []string{
		`{"result":[` + rowsDescending(100, 51) + `]}`, // 50 rows, 100 down to 51
		`{"result":[{"ID":"50"}]}`,                     // a short page ends the scan
	}, &sent)
	defer srv.Close()

	p, err := NewClient(srv.URL).Core().Scan("crm.deal.list", nil, WithDescending())
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for p.Next(context.Background()) {
		total += len(p.Rows())
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if total != 51 {
		t.Errorf("scanned %d rows, want 51", total)
	}

	if o, ok := sent[0]["order"].(map[string]any); !ok || o["ID"] != "DESC" {
		t.Errorf("order = %#v, want ID DESC", sent[0]["order"])
	}
	if _, has := sent[0]["filter"]; has {
		t.Errorf("first scan request already filtered: %#v", sent[0]["filter"])
	}
	f, ok := sent[1]["filter"].(map[string]any)
	if !ok || f["<ID"] != "51" {
		t.Errorf("second request filter = %#v, want <ID = 51", sent[1]["filter"])
	}
	if _, has := f[">ID"]; has {
		t.Errorf("the ascending bound is still there: %#v", f)
	}
}

// In Pages the direction is only the order parameter — the cursor is the
// server's own — but it must still be the order the caller asked for.
func TestPagesDescendingSetsTheOrder(t *testing.T) {
	var sent []map[string]any
	srv := pageServer(t, []string{`{"result":[{"ID":"9"}]}`}, &sent)
	defer srv.Close()

	p, err := NewClient(srv.URL).Core().Pages("crm.deal.list", nil, WithDescending())
	if err != nil {
		t.Fatal(err)
	}
	for p.Next(context.Background()) {
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if o, ok := sent[0]["order"].(map[string]any); !ok || o["ID"] != "DESC" {
		t.Errorf("order = %#v, want ID DESC", sent[0]["order"])
	}
}

// The default is unchanged: without the option a scan still runs ascending with
// the ">" bound. A direction added as an afterthought is exactly the kind of
// change that quietly reverses every existing export.
func TestScanStaysAscendingByDefault(t *testing.T) {
	var sent []map[string]any
	srv := pageServer(t, []string{
		`{"result":[` + rowsWithIDs(1, 50) + `]}`,
		`{"result":[{"ID":"51"}]}`,
	}, &sent)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Scan("crm.deal.list", nil)
	for p.Next(context.Background()) {
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if o, ok := sent[0]["order"].(map[string]any); !ok || o["ID"] != "ASC" {
		t.Errorf("order = %#v, want ID ASC", sent[0]["order"])
	}
	if f, ok := sent[1]["filter"].(map[string]any); !ok || f[">ID"] != "50" {
		t.Errorf("filter = %#v, want >ID = 50", sent[1]["filter"])
	}
}

// A Pages walk that was NOT asked to descend must not have an order forced on
// it: the caller may be ordering by something else entirely, and the walk has
// no reason to care.
func TestPagesLeavesTheOrderAloneByDefault(t *testing.T) {
	var sent []map[string]any
	srv := pageServer(t, []string{`{"result":[{"ID":"9"}]}`}, &sent)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("crm.deal.list", map[string]any{
		"order": map[string]any{"TITLE": "ASC"},
	})
	for p.Next(context.Background()) {
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	o, ok := sent[0]["order"].(map[string]any)
	if !ok || o["TITLE"] != "ASC" || len(o) != 1 {
		t.Errorf("order = %#v, want the caller's TITLE ASC untouched", sent[0]["order"])
	}
}

// The methods that take SORT/ORDER as top-level parameters must descend through
// that spelling too, not through an order:{} they ignore.
func TestDescendingUsesTheTopLevelOrderStyle(t *testing.T) {
	var sent []map[string]any
	srv := pageServer(t, []string{`{"result":[{"ID":"9"}]}`}, &sent)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Scan("user.get", nil, WithDescending())
	for p.Next(context.Background()) {
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if sent[0]["ORDER"] != "DESC" || sent[0]["SORT"] != "ID" {
		t.Errorf("SORT/ORDER = %#v/%#v, want ID/DESC", sent[0]["SORT"], sent[0]["ORDER"])
	}
}

// WithCallOptions must reach the calls a walk makes on its own.
//
// This is the whole reason the option exists: a walk takes ONE ctx for the
// entire loop, so a caller can bound the whole export or nothing at all. Here
// page one is fast and page two stalls; the walk must give up on page two
// without the caller having had to put a deadline on the export.
func TestWithCallOptionsAppliesToEveryPage(t *testing.T) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) > 1 {
			select {
			case <-time.After(300 * time.Millisecond): // far past the 50ms bound
			case <-r.Context().Done():
			}
		}
		io.WriteString(w, `{"result":[{"ID":"1"}],"next":50,"total":99}`)
	}))
	defer srv.Close()

	ctx := context.Background()
	p, err := NewClient(srv.URL).Core().Pages("crm.deal.list", nil,
		WithCallOptions(WithTimeout(50*time.Millisecond)))
	if err != nil {
		t.Fatal(err)
	}

	pages := 0
	for p.Next(ctx) {
		pages++
	}
	if pages != 1 {
		t.Errorf("walked %d pages, want 1 before the stall", pages)
	}
	if !errors.Is(p.Err(), context.DeadlineExceeded) {
		t.Fatalf("Err = %v, want a deadline", p.Err())
	}
	// The bound was the page's, not the export's: the caller's context is still
	// good, so the caller can retry or carry on.
	if err := ctx.Err(); err != nil {
		t.Errorf("the walk cancelled the caller's context: %v", err)
	}
}

// Passing call options must not cost the walk its idempotency.
//
// A 5xx with no error code is ambiguous — the SDK retries it only for a call
// marked idempotent — and a walk marks every page so. If caller options replaced
// that mark instead of adding to it, this walk would abandon page one.
func TestWalkStaysIdempotentWithCallOptions(t *testing.T) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.WriteHeader(http.StatusBadGateway) // no code: did it run? unknown
			return
		}
		io.WriteString(w, `{"result":[{"ID":"1"}],"total":1}`)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, WithRetry(RetryConfig{
		MaxAttempts: 2,
		BaseDelay:   time.Millisecond,
		MaxDelay:    time.Millisecond,
	}))
	p, err := client.Core().Pages("crm.deal.list", nil,
		WithCallOptions(WithTimeout(5*time.Second)))
	if err != nil {
		t.Fatal(err)
	}

	rows := 0
	for p.Next(context.Background()) {
		rows += len(p.Rows())
	}
	if err := p.Err(); err != nil {
		t.Fatalf("Err = %v: the ambiguous 502 was not retried", err)
	}
	if rows != 1 {
		t.Errorf("walked %d rows, want 1", rows)
	}
}
