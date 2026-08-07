package b24gosdk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// countingPageServer answers with the next canned reply and counts the requests.
//
// The count is the point of this file. What Take is FOR is invisible in the
// rows — the wrong way to take 45 rows returns the same 45 — and shows up only
// as a request that was or was not sent.
func countingPageServer(t *testing.T, replies []string, n *int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := *n
		*n++
		if i >= len(replies) {
			// Not a fatal here: the test asserts on the count, and a clear extra
			// reply keeps the failure about the count rather than about a 500.
			t.Errorf("the walk asked for page %d, only %d were canned", i+1, len(replies))
			io.WriteString(w, `{"result":[]}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, replies[i])
	}))
}

// Take stops where it was asked to, and does NOT ask the portal for a page it
// will not read.
//
// This is the whole reason Take exists. Written by hand — break out of the inner
// range over Rows — the break leaves the OUTER condition to be evaluated again,
// and that condition is a call to the portal: the rows come back right and a
// rate-limit token is spent on a page nobody looks at. On a two-page list that
// is one wasted request; the loop does not stop of its own accord, so on a long
// list it walks the whole thing.
//
// The second half of this test pins that difference, so a Take that quietly
// regains the extra request fails here instead of on a customer's quota.
func TestTakeSpendsNoRequestOnAPageItWillNotRead(t *testing.T) {
	page1 := `{"result":[` + rowsWithIDs(1, 50) + `],"next":50,"total":100}`
	page2 := `{"result":[` + rowsWithIDs(51, 100) + `],"total":100}` // no next: the end

	var takeReqs int
	srv := countingPageServer(t, []string{page1, page2}, &takeReqs)
	defer srv.Close()

	p, err := NewClient(srv.URL).Core().Pages("crm.deal.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := p.Take(context.Background(), 45)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if len(rows) != 45 {
		t.Errorf("took %d rows, want 45", len(rows))
	}
	if takeReqs != 1 {
		t.Errorf("Take(45) sent %d requests, want 1: page 2 was never needed", takeReqs)
	}

	// The same 45 rows, the hand-written way, on an identical server.
	var loopReqs int
	srv2 := countingPageServer(t, []string{page1, page2}, &loopReqs)
	defer srv2.Close()

	p2, _ := NewClient(srv2.URL).Core().Pages("crm.deal.list", nil)
	var taken []json.RawMessage
	for p2.Next(context.Background()) {
		for _, row := range p2.Rows() {
			if len(taken) == 45 {
				break
			}
			taken = append(taken, row)
		}
	}
	if len(taken) != 45 {
		t.Fatalf("the hand-written loop took %d rows, want 45", len(taken))
	}
	if loopReqs != 2 {
		t.Fatalf("the hand-written loop sent %d requests; this test is stale if it is no longer 2", loopReqs)
	}
	if takeReqs >= loopReqs {
		t.Errorf("Take sent %d requests and the hand-written loop %d: Take is no longer buying anything", takeReqs, loopReqs)
	}
}

// Asking for exactly one page's worth must not reach for the next page to find
// out it is already done. Boundary values are where an "n rows" loop written as
// "while I have fewer than n, fetch" goes one fetch too far.
func TestTakeStopsExactlyOnAPageBoundary(t *testing.T) {
	var reqs int
	srv := countingPageServer(t, []string{
		`{"result":[` + rowsWithIDs(1, 50) + `],"next":50,"total":120}`,
		`{"result":[` + rowsWithIDs(51, 100) + `],"next":100,"total":120}`,
	}, &reqs)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("crm.deal.list", nil)
	rows, err := p.Take(context.Background(), 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 50 {
		t.Errorf("took %d rows, want 50", len(rows))
	}
	if reqs != 1 {
		t.Errorf("Take(50) sent %d requests, want 1", reqs)
	}
}

// More than one page is fetched when more than one page is needed, and not one
// page more.
func TestTakeCrossesPagesAndStops(t *testing.T) {
	var reqs int
	srv := countingPageServer(t, []string{
		`{"result":[` + rowsWithIDs(1, 50) + `],"next":50,"total":200}`,
		`{"result":[` + rowsWithIDs(51, 100) + `],"next":100,"total":200}`,
		`{"result":[` + rowsWithIDs(101, 150) + `],"next":150,"total":200}`,
	}, &reqs)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("crm.deal.list", nil)
	rows, err := p.Take(context.Background(), 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 60 {
		t.Errorf("took %d rows, want 60", len(rows))
	}
	if reqs != 2 {
		t.Errorf("Take(60) sent %d requests, want 2", reqs)
	}
	var last struct {
		ID string `json:"ID"`
	}
	if err := json.Unmarshal(rows[59], &last); err != nil {
		t.Fatal(err)
	}
	if last.ID != "60" {
		t.Errorf("last row = %s, want 60: the pages were stitched in the wrong order", last.ID)
	}
}

// A list shorter than n is not an error: Take returns what exists.
func TestTakeReturnsShortAtTheEndOfTheList(t *testing.T) {
	var reqs int
	srv := countingPageServer(t, []string{
		`{"result":[` + rowsWithIDs(1, 50) + `],"next":50,"total":60}`,
		`{"result":[` + rowsWithIDs(51, 60) + `],"total":60}`, // no next: the end
	}, &reqs)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("crm.deal.list", nil)
	rows, err := p.Take(context.Background(), 1000)
	if err != nil {
		t.Fatalf("running out of rows is not an error: %v", err)
	}
	if len(rows) != 60 {
		t.Errorf("took %d rows, want 60", len(rows))
	}
	if reqs != 2 {
		t.Errorf("sent %d requests, want 2", reqs)
	}
	// And a second Take on an exhausted walk asks for nothing at all.
	more, err := p.Take(context.Background(), 10)
	if err != nil || len(more) != 0 {
		t.Errorf("second Take = %d rows, %v; want 0, nil", len(more), err)
	}
	if reqs != 2 {
		t.Errorf("a Take past the end sent a request: %d total", reqs)
	}
}

// Rows a Take did not use are the NEXT rows, not lost rows.
//
// Take stops in the middle of a page, and the rest of that page has already been
// paid for. Dropping it would either lose 5 deals or re-fetch the page to get
// them back, and both are silent: the caller sees a walk that simply skipped a
// few rows.
func TestTakeThenNextContinuesInsideTheSamePage(t *testing.T) {
	var reqs int
	srv := countingPageServer(t, []string{
		`{"result":[` + rowsWithIDs(1, 50) + `],"next":50,"total":60}`,
		`{"result":[` + rowsWithIDs(51, 60) + `],"total":60}`,
	}, &reqs)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("crm.deal.list", nil)
	ctx := context.Background()
	if _, err := p.Take(ctx, 45); err != nil {
		t.Fatal(err)
	}
	if reqs != 1 {
		t.Fatalf("Take(45) sent %d requests, want 1", reqs)
	}

	if !p.Next(ctx) {
		t.Fatalf("Next after a partial Take reported the end: %v", p.Err())
	}
	if len(p.Rows()) != 5 {
		t.Errorf("Next handed over %d rows, want the 5 left in the page", len(p.Rows()))
	}
	if reqs != 1 {
		t.Errorf("Next re-fetched a page it already held: %d requests", reqs)
	}

	var ids []string
	for _, row := range p.Rows() {
		var d struct {
			ID string `json:"ID"`
		}
		if err := json.Unmarshal(row, &d); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	if len(ids) != 5 || ids[0] != "46" || ids[4] != "50" {
		t.Errorf("leftover rows = %v, want 46..50", ids)
	}

	// And the walk carries on into the next page from there.
	rest := 0
	for p.Next(ctx) {
		rest += len(p.Rows())
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if rest != 10 {
		t.Errorf("the rest of the list was %d rows, want 10", rest)
	}
	if p.Count() != 60 {
		t.Errorf("Count = %d, want 60", p.Count())
	}
}

// Count reports rows HANDED OVER, so a Take that stopped mid-page does not
// report the whole page.
//
// This is the half of the miscount the Pager can actually fix. The other half
// cannot be fixed and is documented instead: Next hands over a whole page, and a
// break inside the caller's inner loop is invisible from here.
func TestCountCountsRowsHandedOverNotRowsFetched(t *testing.T) {
	var reqs int
	srv := countingPageServer(t, []string{
		`{"result":[` + rowsWithIDs(1, 50) + `],"next":50,"total":120}`,
	}, &reqs)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("crm.deal.list", nil)
	if _, err := p.Take(context.Background(), 45); err != nil {
		t.Fatal(err)
	}
	if p.Count() != 45 {
		t.Errorf("Count = %d after Take(45), want 45: the other 5 rows were fetched, not handed over", p.Count())
	}
}

// A walk that fails partway returns the rows it did read ALONGSIDE the error.
// Dropping them buys the caller nothing but a second trip over the same pages.
func TestTakeReturnsWhatItReadWhenTheWalkFails(t *testing.T) {
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"result":[`+rowsWithIDs(1, 50)+`],"next":50,"total":200}`)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `{"error":"QUERY_LIMIT_EXCEEDED","error_description":"too many"}`)
	}))
	defer srv.Close()

	p, _ := NewClient(srv.URL, WithRetry(RetryConfig{MaxAttempts: 1})).Core().Pages("crm.deal.list", nil)
	rows, err := p.Take(context.Background(), 80)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "QUERY_LIMIT_EXCEEDED" {
		t.Fatalf("err = %v, want the API error", err)
	}
	if len(rows) != 50 {
		t.Errorf("got %d rows with the error, want the 50 that were read", len(rows))
	}
	if p.Err() == nil {
		t.Error("Err lost the failure that Take reported")
	}
}

// n <= 0 is a request for nothing, and must cost nothing.
func TestTakeZeroAsksThePortalForNothing(t *testing.T) {
	var reqs int
	srv := countingPageServer(t, []string{`{"result":[{"ID":"1"}]}`}, &reqs)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("crm.deal.list", nil)
	rows, err := p.Take(context.Background(), 0)
	if err != nil || len(rows) != 0 {
		t.Errorf("Take(0) = %d rows, %v", len(rows), err)
	}
	if _, err := p.Take(context.Background(), -5); err != nil {
		t.Errorf("Take(-5) = %v", err)
	}
	if reqs != 0 {
		t.Errorf("Take(0) sent %d requests", reqs)
	}
}

// A page with no rows, while the server still reports more, ends the take
// rather than being asked for again.
//
// This is the one loop Take could run away with. Next answers such a page with
// true and zero rows and lets the caller's loop decide — the caller owns that
// loop. Inside Take there is nothing to break out of, so a server that keeps
// saying "no rows, but there is more" would spend the customer's rate limit
// until the quota ran out, from inside a single call. The cursor stall detector
// does not save it either: this cursor ADVANCES, it just never yields anything.
// Before this check the walk below issued over two hundred requests.
func TestTakeStopsOnAPageThatAddsNothing(t *testing.T) {
	var reqs int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs++
		if reqs > 20 {
			t.Fatal("Take kept asking; on a portal this runs until the quota is gone")
		}
		w.Header().Set("Content-Type", "application/json")
		// No rows, and a cursor that MOVES, so nothing else ends the walk.
		io.WriteString(w, `{"result":[],"next":`+itoa(reqs*50)+`,"total":5000}`)
	}))
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Pages("weird.list", nil)
	rows, err := p.Take(context.Background(), 10)
	if !errors.Is(err, ErrCursorStalled) {
		t.Fatalf("err = %v, want ErrCursorStalled", err)
	}
	if len(rows) != 0 {
		t.Errorf("rows = %d, want 0", len(rows))
	}
	if reqs != 1 {
		t.Errorf("sent %d requests, want 1: the empty page must not be asked for again", reqs)
	}

	// Next keeps its own behaviour: the caller's loop still gets that page, and
	// decides for itself. Only Take, which owns the loop, draws the line.
	p2, _ := NewClient(srv.URL).Core().Pages("weird.list", nil)
	if !p2.Next(context.Background()) {
		t.Errorf("Next refused an empty page: %v", p2.Err())
	}
	if err := p2.Err(); err != nil {
		t.Errorf("Next reported %v, want nil", err)
	}
}

// In a Scan the cursor is built from the last row FETCHED, not the last row
// handed over.
//
// Scan filters on the id it last saw. If a partial Take moved that cursor back
// to row 45, the next page would start at 46 — and rows 46..50, already in hand,
// would arrive a second time. Duplicates in an export are not an error anywhere:
// they are just wrong.
func TestScanTakeKeepsTheCursorOnTheFetchedPage(t *testing.T) {
	var sent []map[string]any
	srv := pageServer(t, []string{
		`{"result":[` + rowsWithIDs(1, 50) + `]}`,
		`{"result":[` + rowsWithIDs(51, 60) + `]}`, // a short page ends the scan
	}, &sent)
	defer srv.Close()

	p, _ := NewClient(srv.URL).Core().Scan("crm.deal.list", nil)
	ctx := context.Background()
	if _, err := p.Take(ctx, 45); err != nil {
		t.Fatal(err)
	}
	rest, err := p.Take(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 15 {
		t.Errorf("the rest of the scan was %d rows, want 15 (5 left in page 1 + 10 in page 2)", len(rest))
	}
	if len(sent) != 2 {
		t.Fatalf("sent %d requests, want 2", len(sent))
	}
	f, ok := sent[1]["filter"].(map[string]any)
	if !ok || f[">ID"] != "50" {
		t.Errorf("second request filter = %#v, want >ID = 50, the last id FETCHED", sent[1]["filter"])
	}
}
