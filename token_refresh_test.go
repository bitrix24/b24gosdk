package b24gosdk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const expiredTokenBody = `{"error":"expired_token","error_description":"The access token provided has expired"}`

// jsonAuthServer answers successfully only for validToken and reports an
// expired token otherwise, the way a portal does.
func jsonAuthServer(validToken string, requests *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["auth"] != validToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(expiredTokenBody))
			return
		}
		_, _ = w.Write([]byte(`{"result":"ok"}`))
	}))
}

func TestTokenRenewalOnExpired(t *testing.T) {
	var requests, refreshes atomic.Int32
	srv := jsonAuthServer("new-token", &requests)
	defer srv.Close()

	core := newCore(srv.URL,
		WithAccessToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refreshes.Add(1)
			return "new-token", nil
		}),
	)

	params := map[string]any{"ID": "5"}
	res, err := core.CallJSON(context.Background(), "crm.deal.get", params)
	if err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
	if string(res) != `"ok"` {
		t.Errorf("result = %s, want \"ok\"", res)
	}
	if got := refreshes.Load(); got != 1 {
		t.Errorf("refreshes = %d, want 1", got)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("requests = %d, want 2 (one failed, one repeated)", got)
	}
	if got := core.AccessToken(); got != "new-token" {
		t.Errorf("stored token = %q, want new-token", got)
	}
	if _, leaked := params["auth"]; leaked {
		t.Error("token leaked into the caller's params")
	}
}

// TestTokenRenewalIsSharedByConcurrentCalls covers the rule from the docs that
// the auth server must not be contacted more often than needed: many calls
// failing at once share a single renewal.
func TestTokenRenewalIsSharedByConcurrentCalls(t *testing.T) {
	var requests, refreshes atomic.Int32
	srv := jsonAuthServer("new-token", &requests)
	defer srv.Close()

	// The renewal is held until every caller has failed, so that all of them are
	// waiting for it: without that the callers could renew one after another.
	release := make(chan struct{})
	core := newCore(srv.URL,
		WithAccessToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refreshes.Add(1)
			<-release
			return "new-token", nil
		}),
	)

	const callers = 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			_, errs[idx] = core.CallJSON(context.Background(), "user.current", nil)
		}(i)
	}

	close(start)
	// Every caller has made its first request by now and is queued for renewal.
	waitFor(t, func() bool { return requests.Load() >= callers })
	close(release)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("caller %d: %v", i, err)
		}
	}
	if got := refreshes.Load(); got != 1 {
		t.Errorf("refreshes = %d, want exactly 1 for %d concurrent calls", got, callers)
	}
}

// waitFor blocks until cond holds, failing the test if it never does.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached in time")
		}
		time.Sleep(time.Millisecond)
	}
}

// TestFailedRenewalIsNotRepeated makes sure a broken authorization does not turn
// into a flood of renewal requests.
func TestFailedRenewalIsNotRepeated(t *testing.T) {
	var requests, refreshes atomic.Int32
	srv := jsonAuthServer("never-valid", &requests)
	defer srv.Close()

	refreshErr := errors.New("b24 oauth: invalid_grant: app removed")
	release := make(chan struct{})
	core := newCore(srv.URL,
		WithAccessToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refreshes.Add(1)
			<-release
			return "", refreshErr
		}),
	)

	const callers = 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			_, errs[idx] = core.CallJSON(context.Background(), "user.current", nil)
		}(i)
	}

	close(start)
	waitFor(t, func() bool { return requests.Load() >= callers })
	close(release)
	wg.Wait()

	for i, err := range errs {
		if !errors.Is(err, refreshErr) {
			t.Errorf("caller %d: error = %v, want the refresh error", i, err)
		}
	}
	if got := refreshes.Load(); got != 1 {
		t.Errorf("refreshes = %d, want 1: a failed renewal must not be retried", got)
	}
}

func TestRenewalHappensOnlyOncePerCall(t *testing.T) {
	var requests, refreshes atomic.Int32
	srv := jsonAuthServer("never-valid", &requests)
	defer srv.Close()

	core := newCore(srv.URL,
		WithAccessToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refreshes.Add(1)
			return "still-wrong", nil
		}),
	)

	_, err := core.CallJSON(context.Background(), "user.current", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != expiredTokenCode {
		t.Fatalf("error = %v, want expired_token", err)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("requests = %d, want 2: the call is repeated once, not in a loop", got)
	}
	if got := refreshes.Load(); got != 1 {
		t.Errorf("refreshes = %d, want 1", got)
	}
}

func TestNoRenewalWithoutRefresher(t *testing.T) {
	var requests atomic.Int32
	srv := jsonAuthServer("new-token", &requests)
	defer srv.Close()

	core := newCore(srv.URL, WithAccessToken("old-token"))

	_, err := core.CallJSON(context.Background(), "user.current", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != expiredTokenCode {
		t.Fatalf("error = %v, want expired_token passed through", err)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

func TestNoRenewalForOtherErrors(t *testing.T) {
	var requests, refreshes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"INVALID_CREDENTIALS","error_description":"Invalid request credentials"}`))
	}))
	defer srv.Close()

	core := newCore(srv.URL,
		WithAccessToken("token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refreshes.Add(1)
			return "new-token", nil
		}),
	)

	_, err := core.CallJSON(context.Background(), "user.current", nil)
	if err == nil {
		t.Fatal("want error")
	}
	if got := refreshes.Load(); got != 0 {
		t.Errorf("refreshes = %d, want 0: only expired_token triggers renewal", got)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

func TestRenewalRejectsEmptyToken(t *testing.T) {
	var requests, refreshes atomic.Int32
	srv := jsonAuthServer("new-token", &requests)
	defer srv.Close()

	core := newCore(srv.URL,
		WithAccessToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refreshes.Add(1)
			return "   ", nil
		}),
	)

	_, err := core.CallJSON(context.Background(), "user.current", nil)
	if err == nil || !strings.Contains(err.Error(), "empty access token") {
		t.Errorf("error = %v, want an empty token error", err)
	}
	if got := core.AccessToken(); got != "old-token" {
		t.Errorf("stored token = %q, want the old token kept", got)
	}
}

// TestTokenRenewalKeepsUploadedFiles covers the trap of repeating a multipart
// call: an io.Reader is consumed by the first attempt.
func TestTokenRenewalKeepsUploadedFiles(t *testing.T) {
	var mu sync.Mutex
	var uploads []string
	var refreshes atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
		}
		file, _, err := r.FormFile("DATA")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			return
		}
		defer file.Close()
		content, _ := io.ReadAll(file)

		mu.Lock()
		uploads = append(uploads, string(content))
		mu.Unlock()

		if r.FormValue("auth") != "new-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(expiredTokenBody))
			return
		}
		_, _ = w.Write([]byte(`{"result":1}`))
	}))
	defer srv.Close()

	core := newCore(srv.URL,
		WithAccessToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refreshes.Add(1)
			return "new-token", nil
		}),
	)

	params := map[string]string{"FIELD": "value"}
	_, err := core.CallMultipart(context.Background(), "some.upload", params,
		map[string]io.Reader{"DATA": strings.NewReader("payload")})
	if err != nil {
		t.Fatalf("CallMultipart: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(uploads) != 2 {
		t.Fatalf("uploads = %d, want 2 attempts", len(uploads))
	}
	for i, content := range uploads {
		if content != "payload" {
			t.Errorf("attempt %d uploaded %q, want payload", i+1, content)
		}
	}
	if _, leaked := params["auth"]; leaked {
		t.Error("token leaked into the caller's params")
	}
}

func TestMultipartWithoutRefresherIsUnchanged(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
		}
		if got := r.FormValue("auth"); got != "token" {
			t.Errorf("auth = %q, want token", got)
		}
		_, _ = w.Write([]byte(`{"result":1}`))
	}))
	defer srv.Close()

	core := newCore(srv.URL, WithAccessToken("token"))
	if _, err := core.CallMultipart(context.Background(), "some.upload", nil, nil); err != nil {
		t.Fatalf("CallMultipart: %v", err)
	}
}
