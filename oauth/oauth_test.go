package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const tokenJSON = `{
	"access_token": "at",
	"refresh_token": "rt",
	"expires_in": 3600,
	"client_endpoint": "https://portal.example/rest/",
	"server_endpoint": "https://oauth.bitrix24.tech/rest/",
	"domain": "oauth.bitrix24.tech",
	"member_id": "m1",
	"scope": "crm",
	"status": "L"
}`

func TestExchangeCode(t *testing.T) {
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(tokenJSON))
	}))
	defer srv.Close()

	c := NewClient("id", "secret", WithAuthServer(srv.URL))
	resp, err := c.ExchangeCode(context.Background(), "the-code")
	if err != nil {
		t.Fatalf("ExchangeCode: %v", err)
	}

	want := map[string]string{
		"grant_type":    "authorization_code",
		"client_id":     "id",
		"client_secret": "secret",
		"code":          "the-code",
	}
	for k, v := range want {
		if got := gotQuery.Get(k); got != v {
			t.Errorf("query %s = %q, want %q", k, got, v)
		}
	}

	if resp.AccessToken != "at" || resp.RefreshToken != "rt" || resp.ExpiresIn != 3600 {
		t.Errorf("tokens = %+v", resp)
	}
	if resp.ClientEndpoint != "https://portal.example/rest/" || resp.MemberID != "m1" {
		t.Errorf("endpoints = %+v", resp)
	}
	if resp.Scope != "crm" || resp.Status != "L" || resp.Domain != "oauth.bitrix24.tech" {
		t.Errorf("meta = %+v", resp)
	}
}

func TestRefreshToken(t *testing.T) {
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(tokenJSON))
	}))
	defer srv.Close()

	c := NewClient("id", "secret", WithAuthServer(srv.URL))
	if _, err := c.RefreshToken(context.Background(), "old-rt"); err != nil {
		t.Fatalf("RefreshToken: %v", err)
	}

	if gotQuery.Get("grant_type") != "refresh_token" {
		t.Errorf("grant_type = %q, want refresh_token", gotQuery.Get("grant_type"))
	}
	if gotQuery.Get("refresh_token") != "old-rt" {
		t.Errorf("refresh_token = %q, want old-rt", gotQuery.Get("refresh_token"))
	}
}

func TestTokenError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"Invalid refresh token"}`))
	}))
	defer srv.Close()

	c := NewClient("id", "secret", WithAuthServer(srv.URL))
	_, err := c.RefreshToken(context.Background(), "bad")
	var oauthErr *Error
	if !errors.As(err, &oauthErr) {
		t.Fatalf("error = %v, want *Error", err)
	}
	if oauthErr.Code != "invalid_grant" {
		t.Errorf("Code = %q, want invalid_grant", oauthErr.Code)
	}
	if got, want := oauthErr.Error(), "b24 oauth: invalid_grant: Invalid refresh token"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestAuthorizeURL(t *testing.T) {
	c := NewClient("app.123", "secret")

	t.Run("full", func(t *testing.T) {
		raw := c.AuthorizeURL("portal.bitrix24.com", "st", "https://app.example/cb")
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if u.Scheme != "https" || u.Host != "portal.bitrix24.com" || u.Path != "/oauth/authorize/" {
			t.Errorf("url = %q", raw)
		}
		q := u.Query()
		if q.Get("client_id") != "app.123" || q.Get("state") != "st" || q.Get("redirect_uri") != "https://app.example/cb" {
			t.Errorf("query = %v", q)
		}
	})

	t.Run("optional params omitted", func(t *testing.T) {
		raw := c.AuthorizeURL("portal.bitrix24.com", "", "")
		u, _ := url.Parse(raw)
		q := u.Query()
		if len(q) != 1 || q.Get("client_id") != "app.123" {
			t.Errorf("query = %v, want only client_id", q)
		}
	})

	t.Run("portal trimmed", func(t *testing.T) {
		raw := c.AuthorizeURL("  portal.example  ", "", "")
		u, _ := url.Parse(raw)
		if u.Host != "portal.example" {
			t.Errorf("host = %q, want portal.example", u.Host)
		}
	})

	t.Run("empty portal", func(t *testing.T) {
		if got := c.AuthorizeURL("", "st", "r"); got != "" {
			t.Errorf("got %q, want empty string", got)
		}
	})
}

func TestRefreshTokenFullResponse(t *testing.T) {
	// The auth server adds expires and user_id when renewing a token.
	const payload = `{
		"access_token": "at2",
		"refresh_token": "rt2",
		"expires_in": 3600,
		"expires": 1780319382,
		"user_id": 67,
		"client_endpoint": "https://portal.example/rest/",
		"member_id": "m1",
		"scope": "app",
		"status": "T"
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	c := NewClient("id", "secret", WithAuthServer(srv.URL))
	resp, err := c.RefreshToken(context.Background(), "rt1")
	if err != nil {
		t.Fatalf("RefreshToken: %v", err)
	}
	if resp.Expires != 1780319382 {
		t.Errorf("Expires = %d, want 1780319382", resp.Expires)
	}
	if resp.UserID != 67 {
		t.Errorf("UserID = %d, want 67", resp.UserID)
	}
	if resp.RefreshToken != "rt2" {
		t.Errorf("RefreshToken = %q, want the rotated token rt2", resp.RefreshToken)
	}
}

func TestNonJSONResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html><body>502 Bad Gateway</body></html>"))
	}))
	defer srv.Close()

	c := NewClient("id", "secret", WithAuthServer(srv.URL))
	_, err := c.RefreshToken(context.Background(), "rt")
	var oauthErr *Error
	if !errors.As(err, &oauthErr) {
		t.Fatalf("error = %v, want *Error", err)
	}
	if oauthErr.Code != "http_502" {
		t.Errorf("Code = %q, want http_502", oauthErr.Code)
	}
	if !strings.Contains(oauthErr.Description, "Bad Gateway") {
		t.Errorf("Description = %q, want a snippet of the response", oauthErr.Description)
	}
}

func TestNonSuccessStatusWithJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"access_token":""}`))
	}))
	defer srv.Close()

	c := NewClient("id", "secret", WithAuthServer(srv.URL))
	_, err := c.RefreshToken(context.Background(), "rt")
	var oauthErr *Error
	if !errors.As(err, &oauthErr) {
		t.Fatalf("error = %v, want *Error", err)
	}
	if oauthErr.Code != "http_403" {
		t.Errorf("Code = %q, want http_403", oauthErr.Code)
	}
}

// TestTransportErrorHidesSecrets guards the rule that secrets never reach error
// messages: client_secret and refresh_token travel in the request URL.
func TestTransportErrorHidesSecrets(t *testing.T) {
	const (
		secret       = "LJSl0lNB76B5YY6u0YVQ3AW0DrVADcRTwVr4y99PXU1BWQybWK"
		refreshToken = "nfhxkzk3gvrg375wl7u7xex9awz6o3k8"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	authServer := srv.URL
	srv.Close() // nothing is listening any more, so the request fails

	c := NewClient("app.123", secret, WithAuthServer(authServer))
	_, err := c.RefreshToken(context.Background(), refreshToken)
	if err == nil {
		t.Fatal("want a transport error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error message leaks client_secret: %v", err)
	}
	if strings.Contains(err.Error(), refreshToken) {
		t.Errorf("error message leaks refresh_token: %v", err)
	}
}

func TestNewClientDefaults(t *testing.T) {
	c := NewClient("id", "secret")
	if c.AuthServer != defaultAuthServer {
		t.Errorf("AuthServer = %q, want %q", c.AuthServer, defaultAuthServer)
	}
	if c.HTTPClient == nil || c.HTTPClient.Timeout != 30*time.Second {
		t.Errorf("HTTPClient = %+v, want 30s timeout", c.HTTPClient)
	}
	if c.ClientID != "id" || c.ClientSecret != "secret" {
		t.Errorf("credentials not stored: %+v", c)
	}
}
