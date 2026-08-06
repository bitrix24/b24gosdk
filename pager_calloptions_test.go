package b24gosdk

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// These live in their own file rather than at the end of pager_test.go on
// purpose: every walk option added by a separate branch would otherwise append
// to the same last line of the same file, and the second one to be merged
// conflicts with the first over text neither of them shares any meaning with.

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
