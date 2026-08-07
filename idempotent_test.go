package b24gosdk_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	b24 "github.com/bitrix24/b24gosdk"
)

// The question a retry has to answer is not "was this transient?" but "did the
// request execute?". These tests pin both answers.

func fastRetry() b24.RetryConfig {
	return b24.RetryConfig{MaxAttempts: 4, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
}

// A dial failure is AMBIGUOUS: the request may have reached the portal and run.
// By default it must NOT be replayed, or a crm.deal.add creates a second deal.
func TestAmbiguousFailureIsNotRetriedByDefault(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		// A gateway 5xx with no error code: the portal itself did not answer, so
		// whether the call ran is unknown.
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>gateway</html>"))
	}))
	defer srv.Close()

	client := b24.NewClient(srv.URL, b24.WithRetry(fastRetry()))
	_, err := client.Core().Call(context.Background(), "crm.deal.add", nil)
	if err == nil {
		t.Fatal("want an error")
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Errorf("a write was attempted %d times; an ambiguous failure must not be replayed", got)
	}
}

// The same failure, on a call the caller declared safe to replay.
func TestAmbiguousFailureIsRetriedWhenIdempotent(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("<html>gateway</html>"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"ID":"1"}}`))
	}))
	defer srv.Close()

	client := b24.NewClient(srv.URL, b24.WithRetry(fastRetry()))
	res, err := client.Core().Call(context.Background(), "crm.deal.get", nil, b24.WithIdempotent())
	if err != nil {
		t.Fatalf("a read should have survived two gateway errors: %v", err)
	}
	if got := atomic.LoadInt32(&attempts); got != 3 {
		t.Errorf("attempts = %d, want 3", got)
	}
	if string(res.Result) != `{"ID":"1"}` {
		t.Errorf("result = %s", res.Result)
	}
}

// A network failure — nothing answered at all — is the same class.
func TestNetworkFailureFollowsTheSameRule(t *testing.T) {
	// A server that is closed immediately: every attempt fails to connect.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	client := b24.NewClient(url, b24.WithRetry(fastRetry()))

	start := time.Now()
	_, err := client.Core().Call(context.Background(), "crm.deal.add", nil)
	writeElapsed := time.Since(start)
	if err == nil {
		t.Fatal("want an error")
	}

	start = time.Now()
	_, err = client.Core().Call(context.Background(), "crm.deal.list", nil, b24.WithIdempotent())
	readElapsed := time.Since(start)
	if err == nil {
		t.Fatal("want an error")
	}
	// The idempotent call slept between attempts; the write did not retry at all.
	if readElapsed <= writeElapsed {
		t.Errorf("idempotent call took %v, non-idempotent %v; the retries did not happen",
			readElapsed, writeElapsed)
	}
}

// QUERY_LIMIT_EXCEEDED is the rate limiter refusing the call BEFORE the portal
// ran it, so replaying it cannot double anything — it is retried whatever the
// method does. This is the behaviour that existed before WithIdempotent and must
// not have changed.
func TestRateLimitIsRetriedEvenForAWrite(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"QUERY_LIMIT_EXCEEDED","error_description":"too many"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":42}`))
	}))
	defer srv.Close()

	client := b24.NewClient(srv.URL, b24.WithRetry(fastRetry()))
	// No WithIdempotent, and the method is a write.
	res, err := client.Core().Call(context.Background(), "crm.deal.add", nil)
	if err != nil {
		t.Fatalf("a rate-limited write must still be retried: %v", err)
	}
	if got := atomic.LoadInt32(&attempts); got != 3 {
		t.Errorf("attempts = %d, want 3", got)
	}
	if string(res.Result) != "42" {
		t.Errorf("result = %s", res.Result)
	}
}

// A 4xx carrying a real error code is the portal answering: the call ran and was
// rejected. Repeating it changes nothing, so it is terminal even when idempotent.
func TestTerminalErrorsAreNotRetried(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"ERROR_METHOD_NOT_FOUND","error_description":"nope"}`))
	}))
	defer srv.Close()

	client := b24.NewClient(srv.URL, b24.WithRetry(fastRetry()))
	_, err := client.Core().Call(context.Background(), "nope.nope", nil, b24.WithIdempotent())
	if err == nil {
		t.Fatal("want an error")
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Errorf("attempts = %d; a terminal error must not be retried", got)
	}
}

// A list walk is a read, so the pager retries a page on its own — without it a
// dropped connection mid-walk abandons the whole scan.
func TestPagesRetriesAPageOnAnAmbiguousFailure(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("<html>gateway</html>"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":[{"ID":"1"}]}`))
	}))
	defer srv.Close()

	client := b24.NewClient(srv.URL, b24.WithRetry(fastRetry()))
	p, err := client.Core().Pages("crm.deal.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Next(context.Background()) {
		t.Fatalf("the walk gave up on a retryable failure: %v", p.Err())
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&attempts); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

// The SAME list method retries inside a walk and does not through Call — and
// that must stay true.
//
// The asymmetry is the visible edge of the rule the whole SDK rests on: the
// method is a string, and the SDK does not read intent out of it. A walk is a
// read by construction — a Pager only ever re-issues the method it was built
// with — so it marks its own pages. A bare Call has nothing but the text
// "crm.deal.list", which is not a fact about the call.
//
// This test exists to fail if someone closes the gap the easy way, with a rule
// like "*.list is a read". That change would look like an improvement and pass
// every other test in this file: the first half here would go green while
// staying wrong, because a family whose *.list is not a read gets replayed
// silently, on the side that duplicates. The rule is what is under test, not the
// convenience.
func TestTheSameListMethodIsNotGuessedIdempotentFromItsName(t *testing.T) {
	newServer := func(attempts *int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if atomic.AddInt32(attempts, 1) == 1 {
				w.WriteHeader(http.StatusBadGateway) // ambiguous: did it run?
				_, _ = w.Write([]byte("<html>gateway</html>"))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"result":[{"ID":"1"}]}`))
		}))
	}

	// Through Call, with no option: one attempt, and the failure is returned.
	var direct int32
	srv := newServer(&direct)
	defer srv.Close()
	if _, err := b24.NewClient(srv.URL, b24.WithRetry(fastRetry())).
		Core().Call(context.Background(), "crm.deal.list", nil); err == nil {
		t.Fatal("want the ambiguous failure back")
	}
	if got := atomic.LoadInt32(&direct); got != 1 {
		t.Errorf("Call(\"crm.deal.list\") was attempted %d times: the SDK read intent out of the method name", got)
	}

	// The same method inside a walk: retried, because the walk knows.
	var walked int32
	srv2 := newServer(&walked)
	defer srv2.Close()
	p, err := b24.NewClient(srv2.URL, b24.WithRetry(fastRetry())).Core().Pages("crm.deal.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Next(context.Background()) {
		t.Fatalf("the walk gave up on a retryable failure: %v", p.Err())
	}
	if got := atomic.LoadInt32(&walked); got != 2 {
		t.Errorf("the walk attempted %d times, want 2", got)
	}
}

// A batch is never replayed on an ambiguous failure: it holds writes, and a
// repeat would re-run the sub-commands that already committed.
func TestBatchIsNotRetriedOnAmbiguousFailure(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>gateway</html>"))
	}))
	defer srv.Close()

	b := b24.NewBatch()
	_, _ = b.Add("crm.deal.add", nil)

	client := b24.NewClient(srv.URL, b24.WithRetry(fastRetry()))
	if _, err := client.Core().CallBatch(context.Background(), b); err == nil {
		t.Fatal("want an error")
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Errorf("a batch was attempted %d times; it may hold writes that already committed", got)
	}
}

// A client timeout shorter than the batch loses the batch's RESULT, not the
// batch.
//
// This is the shape the batch documentation warns about, and it is worth pinning
// because both halves of it are counter-intuitive. A batch of 50 crm.deal.add
// runs about half a minute on a real portal — the commands execute one after
// another inside one HTTP request — so an http.Client{Timeout: 30 * time.Second}
// cuts the connection while the portal is still working, LONG after the first
// entities were committed.
//
// What the caller gets back is an error and no result: the ids of everything
// that was created went with the response body. And the SDK must not soften
// that by retrying — a replay would create every one of them a second time —
// which is exactly why the documentation tells callers to size the timeout
// instead.
func TestBatchCutShortByAClientTimeoutLosesWhatItCreated(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		// The portal is executing the commands: by the time this returns, the
		// entities exist and have ids. The client will not be there to hear it.
		time.Sleep(200 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"result":{"cmd1":4309},"result_error":[],"result_total":[],"result_next":[]}}`))
	}))
	defer srv.Close()

	b := b24.NewBatch()
	if _, err := b.Add("crm.deal.add", nil); err != nil {
		t.Fatal(err)
	}

	client := b24.NewClient(srv.URL,
		b24.WithHTTPClient(&http.Client{Timeout: 20 * time.Millisecond}),
		b24.WithRetry(fastRetry()))

	res, err := client.Core().CallBatch(context.Background(), b)
	if err == nil {
		t.Fatal("the timeout did not surface as an error")
	}
	if res != nil {
		t.Errorf("res = %+v, want nil: the response never arrived, so 4309 is not recoverable here", res)
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Errorf("the batch was sent %d times; a replay creates everything a second time", got)
	}
}
