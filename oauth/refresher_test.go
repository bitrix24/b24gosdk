package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

// TestRefresherRotatesToken covers the rule that every renewal returns a new
// pair: the next renewal must use the refresh token from the previous response.
func TestRefresherRotatesToken(t *testing.T) {
	var mu sync.Mutex
	var seen []string

	var round atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.Query().Get("refresh_token"))
		mu.Unlock()

		n := round.Add(1)
		switch n {
		case 1:
			_, _ = w.Write([]byte(`{"access_token":"at2","refresh_token":"rt2","expires_in":3600}`))
		default:
			_, _ = w.Write([]byte(`{"access_token":"at3","refresh_token":"rt3","expires_in":3600}`))
		}
	}))
	defer srv.Close()

	refresher := NewRefresher(NewClient("id", "secret", WithAuthServer(srv.URL)), "rt1", nil)
	ctx := context.Background()

	token, err := refresher.Refresh(ctx)
	if err != nil {
		t.Fatalf("first Refresh: %v", err)
	}
	if token != "at2" {
		t.Errorf("access token = %q, want at2", token)
	}
	if got := refresher.RefreshToken(); got != "rt2" {
		t.Errorf("stored refresh token = %q, want rt2", got)
	}

	token, err = refresher.Refresh(ctx)
	if err != nil {
		t.Fatalf("second Refresh: %v", err)
	}
	if token != "at3" {
		t.Errorf("access token = %q, want at3", token)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []string{"rt1", "rt2"}
	if len(seen) != len(want) {
		t.Fatalf("requests = %v, want %v", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Errorf("request %d used refresh_token %q, want %q", i+1, seen[i], want[i])
		}
	}
}

func TestRefresherCallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"access_token": "at2",
			"refresh_token": "rt2",
			"expires_in": 3600,
			"expires": 1780319382,
			"client_endpoint": "https://portal.example/rest/",
			"member_id": "m1",
			"user_id": 67
		}`))
	}))
	defer srv.Close()

	var got TokenResponse
	var calls int
	refresher := NewRefresher(NewClient("id", "secret", WithAuthServer(srv.URL)), "rt1", func(resp TokenResponse) {
		calls++
		got = resp
	})

	if _, err := refresher.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if calls != 1 {
		t.Errorf("callback calls = %d, want 1", calls)
	}
	if got.AccessToken != "at2" || got.RefreshToken != "rt2" {
		t.Errorf("callback got %+v, want the new pair", got)
	}
	if got.ClientEndpoint != "https://portal.example/rest/" || got.UserID != 67 {
		t.Errorf("callback got %+v, want the full response", got)
	}
}

func TestRefresherError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"Invalid refresh token"}`))
	}))
	defer srv.Close()

	refresher := NewRefresher(NewClient("id", "secret", WithAuthServer(srv.URL)), "rt1", func(TokenResponse) {
		t.Error("callback must not run on failure")
	})

	_, err := refresher.Refresh(context.Background())
	var oauthErr *Error
	if !errors.As(err, &oauthErr) || oauthErr.Code != "invalid_grant" {
		t.Fatalf("error = %v, want invalid_grant", err)
	}
	if got := refresher.RefreshToken(); got != "rt1" {
		t.Errorf("stored refresh token = %q, want rt1 kept after a failure", got)
	}
}

func TestRefresherWithoutToken(t *testing.T) {
	refresher := NewRefresher(NewClient("id", "secret"), "", nil)
	if _, err := refresher.Refresh(context.Background()); err == nil {
		t.Error("want error when no refresh token is stored")
	}
}

func TestRefresherWithoutClient(t *testing.T) {
	var refresher *Refresher
	if _, err := refresher.Refresh(context.Background()); err == nil {
		t.Error("nil refresher: want error")
	}
	if got := refresher.RefreshToken(); got != "" {
		t.Errorf("nil refresher token = %q, want empty", got)
	}
	if _, err := NewRefresher(nil, "rt", nil).Refresh(context.Background()); err == nil {
		t.Error("refresher without client: want error")
	}
}

func TestRefresherConcurrent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"at","refresh_token":"rt-next","expires_in":3600}`))
	}))
	defer srv.Close()

	refresher := NewRefresher(NewClient("id", "secret", WithAuthServer(srv.URL)), "rt1", nil)

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := refresher.Refresh(context.Background()); err != nil {
				t.Errorf("Refresh: %v", err)
			}
		}()
	}
	wg.Wait()

	if got := refresher.RefreshToken(); got != "rt-next" {
		t.Errorf("stored refresh token = %q, want rt-next", got)
	}
}
