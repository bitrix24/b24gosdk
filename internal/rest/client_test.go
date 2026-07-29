package rest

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
)

func fastRetry(attempts int) RetryConfig {
	return RetryConfig{
		MaxAttempts: attempts,
		BaseDelay:   time.Millisecond,
		MaxDelay:    2 * time.Millisecond,
	}
}

func TestCallJSONSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/crm.deal.add.json" {
			t.Errorf("path = %s, want /crm.deal.add.json", r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %s, want application/json", ct)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		fields, ok := body["fields"].(map[string]any)
		if !ok || fields["TITLE"] != "New Deal" {
			t.Errorf("request body = %v, want fields.TITLE=New Deal", body)
		}
		_, _ = w.Write([]byte(`{"result":42}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	res, err := c.CallJSON(context.Background(), "crm.deal.add", map[string]any{
		"fields": map[string]any{"TITLE": "New Deal"},
	})
	if err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
	if string(res) != "42" {
		t.Errorf("result = %s, want 42", res)
	}
}

func TestCallJSONNilParams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if string(body) != "{}" {
			t.Errorf("request body = %q, want {}", body)
		}
		_, _ = w.Write([]byte(`{"result":true}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	res, err := c.CallJSON(context.Background(), "user.current", nil)
	if err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
	if string(res) != "true" {
		t.Errorf("result = %s, want true", res)
	}
}

func TestCallJSONAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"ERROR_METHOD_NOT_FOUND","error_description":"Method not found!"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	_, err := c.CallJSON(context.Background(), "no.such.method", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.Code != "ERROR_METHOD_NOT_FOUND" {
		t.Errorf("Code = %q, want ERROR_METHOD_NOT_FOUND", apiErr.Code)
	}
	if apiErr.Description != "Method not found!" {
		t.Errorf("Description = %q", apiErr.Description)
	}
	if apiErr.HTTPStatus != http.StatusOK {
		t.Errorf("HTTPStatus = %d, want 200", apiErr.HTTPStatus)
	}
	if apiErr.RawBody == "" {
		t.Error("RawBody is empty, want original response body")
	}
	if got, want := apiErr.Error(), "b24: ERROR_METHOD_NOT_FOUND: Method not found!"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestCallJSONHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	_, err := c.CallJSON(context.Background(), "user.current", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.HTTPStatus != http.StatusInternalServerError {
		t.Errorf("HTTPStatus = %d, want 500", apiErr.HTTPStatus)
	}
	if apiErr.RawBody != "boom" {
		t.Errorf("RawBody = %q, want boom", apiErr.RawBody)
	}
	if got, want := apiErr.Error(), "b24: http 500: boom"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestCallJSONDecodeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	_, err := c.CallJSON(context.Background(), "user.current", nil)
	if err == nil || !strings.Contains(err.Error(), "decode response") {
		t.Errorf("error = %v, want decode response error", err)
	}
}

// TestCallJSONRetryMechanism checks the retry loop itself: when the rate limit
// error code is visible to the client, the call is retried with growing delay.
func TestCallJSONRetryMechanism(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) <= 2 {
			_, _ = w.Write([]byte(`{"error":"QUERY_LIMIT_EXCEEDED","error_description":"Too many requests"}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":"ok"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.Retry = fastRetry(4)

	start := time.Now()
	res, err := c.CallJSON(context.Background(), "user.current", nil)
	if err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
	if string(res) != `"ok"` {
		t.Errorf("result = %s, want \"ok\"", res)
	}
	if got := attempts.Load(); got != 3 {
		t.Errorf("attempts = %d, want 3", got)
	}
	// Delays: 1ms after attempt 1, then 2ms (capped) after attempt 2.
	if elapsed := time.Since(start); elapsed < 3*time.Millisecond {
		t.Errorf("elapsed = %v, want >= 3ms (retry delays)", elapsed)
	}
}

// TestCallJSONRateLimit503NoRetry pins down CURRENT behavior: a real portal
// sends QUERY_LIMIT_EXCEEDED with HTTP 503, but the error code is parsed only
// for 2xx responses, so no retry happens and APIError.Code stays empty.
// This is scheduled to be fixed (plan stage 4); update this test then.
func TestCallJSONRateLimit503NoRetry(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"QUERY_LIMIT_EXCEEDED","error_description":"Too many requests"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.Retry = fastRetry(4)

	_, err := c.CallJSON(context.Background(), "user.current", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.Code != "" {
		t.Errorf("Code = %q, current behavior keeps it empty for non-2xx", apiErr.Code)
	}
	if apiErr.HTTPStatus != http.StatusServiceUnavailable {
		t.Errorf("HTTPStatus = %d, want 503", apiErr.HTTPStatus)
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("attempts = %d, current behavior does not retry non-2xx", got)
	}
}

func TestCallJSONRetryExhausted(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		_, _ = w.Write([]byte(`{"error":"QUERY_LIMIT_EXCEEDED","error_description":"Too many requests"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.Retry = fastRetry(3)

	_, err := c.CallJSON(context.Background(), "user.current", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.Code != "QUERY_LIMIT_EXCEEDED" {
		t.Errorf("Code = %q, want QUERY_LIMIT_EXCEEDED", apiErr.Code)
	}
	if got := attempts.Load(); got != 3 {
		t.Errorf("attempts = %d, want 3 (MaxAttempts)", got)
	}
}

func TestCallJSONNoRetryOnOtherErrors(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		_, _ = w.Write([]byte(`{"error":"ACCESS_DENIED","error_description":"denied"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.Retry = fastRetry(4)

	_, err := c.CallJSON(context.Background(), "user.current", nil)
	if err == nil {
		t.Fatal("want error")
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("attempts = %d, want 1 (no retry for non-limit errors)", got)
	}
}

func TestCallMultipart(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
		}
		if got := r.FormValue("FIELD"); got != "value" {
			t.Errorf("FIELD = %q, want value", got)
		}
		f, fh, err := r.FormFile("DATA")
		if err != nil {
			t.Fatalf("FormFile: %v", err)
		}
		defer f.Close()
		if fh.Filename != "upload.bin" {
			t.Errorf("filename = %q, want upload.bin", fh.Filename)
		}
		content, _ := io.ReadAll(f)
		if string(content) != "file-bytes" {
			t.Errorf("file content = %q, want file-bytes", content)
		}
		_, _ = w.Write([]byte(`{"result":7}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	res, err := c.CallMultipart(context.Background(), "bizproc.workflow.template.add",
		map[string]string{"FIELD": "value"},
		map[string]io.Reader{"DATA": strings.NewReader("file-bytes")},
	)
	if err != nil {
		t.Fatalf("CallMultipart: %v", err)
	}
	if string(res) != "7" {
		t.Errorf("result = %s, want 7", res)
	}
}

func TestNewClientDefaults(t *testing.T) {
	c := NewClient("https://portal.example/rest")
	if c.BaseURL != "https://portal.example/rest/" {
		t.Errorf("BaseURL = %q, want trailing slash added", c.BaseURL)
	}
	if c.HTTPClient == nil || c.HTTPClient.Timeout != 30*time.Second {
		t.Errorf("HTTPClient timeout = %v, want 30s", c.HTTPClient)
	}
	want := RetryConfig{MaxAttempts: 4, BaseDelay: time.Second, MaxDelay: 8 * time.Second}
	if c.Retry != want {
		t.Errorf("Retry = %+v, want %+v", c.Retry, want)
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"https://x/rest", "https://x/rest/"},
		{"https://x/rest/", "https://x/rest/"},
		{"  https://x/rest  ", "https://x/rest/"},
		{"", ""},
		{"   ", ""},
	}
	for _, tt := range tests {
		if got := normalizeBaseURL(tt.in); got != tt.want {
			t.Errorf("normalizeBaseURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBuildURL(t *testing.T) {
	const base = "https://x/rest/"
	tests := []struct {
		method, want string
	}{
		{"crm.deal.add", base + "crm.deal.add.json"},
		{"crm.deal.add.json", base + "crm.deal.add.json"},
		{"/crm.deal.add", base + "crm.deal.add.json"},
		{"  crm.deal.add  ", base + "crm.deal.add.json"},
	}
	for _, tt := range tests {
		if got := buildURL(base, tt.method); got != tt.want {
			t.Errorf("buildURL(%q) = %q, want %q", tt.method, got, tt.want)
		}
	}
}
