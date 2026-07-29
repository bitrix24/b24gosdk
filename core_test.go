package b24gosdk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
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

	t.Run("struct is rejected", func(t *testing.T) {
		_, err := injectAuth(struct{ ID int }{1}, "tok")
		if err == nil || !strings.Contains(err.Error(), "require params as map") {
			t.Errorf("error = %v, want params-as-map error", err)
		}
	})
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
