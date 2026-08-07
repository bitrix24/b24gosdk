package rest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// The bodies below are copied byte for byte from a live portal
// (mp24.bitrix24.ru, 2026-08-07). Hand-written approximations would test the
// approximation instead of the portal.

// TestV3BaseURLDropsTheJSONSuffix is the single reason REST 3.0 did not work
// through this SDK at all. v1 wants …/crm.deal.add.json; v3 answers 404
// "Метод `documentation.json` не найден" for exactly the same suffix, so a
// client that appends it unconditionally cannot reach a single v3 method.
func TestV3BaseURLDropsTheJSONSuffix(t *testing.T) {
	var gotPath atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath.Store(r.URL.Path)
		_, _ = w.Write([]byte(`{"result":{"total":19}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/api/1/tok")
	if _, err := c.CallJSON(context.Background(), "humanresources.employee.count", nil, false); err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
	if want := "/rest/api/1/tok/humanresources.employee.count"; gotPath.Load() != want {
		t.Errorf("path = %v, want %q", gotPath.Load(), want)
	}
}

// TestV1BaseURLKeepsTheJSONSuffix is the regression guard for the other half.
// The version is inferred from the URL, so a mistake in that inference is
// invisible until v1 — every existing user of this SDK — starts calling
// …/crm.deal.add without the suffix.
func TestV1BaseURLKeepsTheJSONSuffix(t *testing.T) {
	var gotPath atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath.Store(r.URL.Path)
		_, _ = w.Write([]byte(`{"result":42}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/1/tok")
	if _, err := c.CallJSON(context.Background(), "crm.deal.add", nil, false); err != nil {
		t.Fatalf("CallJSON: %v", err)
	}
	if want := "/rest/1/tok/crm.deal.add.json"; gotPath.Load() != want {
		t.Errorf("path = %v, want %q", gotPath.Load(), want)
	}
}

func TestBuildURLPerVersion(t *testing.T) {
	tests := []struct {
		name, base, method, want string
	}{
		{"v1 webhook", "https://x/rest/1/tok/", "crm.deal.add", "https://x/rest/1/tok/crm.deal.add.json"},
		{"v1 application", "https://x/rest/", "crm.deal.add", "https://x/rest/crm.deal.add.json"},
		{"v3 webhook", "https://x/rest/api/1/tok/", "tasks.task.list", "https://x/rest/api/1/tok/tasks.task.list"},
		{"v3 application", "https://x/rest/api/", "tasks.task.list", "https://x/rest/api/tasks.task.list"},
		// A method a caller spelled with the suffix out of v1 habit is passed
		// through, so the portal can name what it could not find. Rewriting it
		// would be the SDK guessing at intent.
		{"v3 keeps a typed suffix", "https://x/rest/api/1/tok/", "tasks.task.list.json", "https://x/rest/api/1/tok/tasks.task.list.json"},
		{"v1 tolerates a typed suffix", "https://x/rest/1/tok/", "crm.deal.add.json", "https://x/rest/1/tok/crm.deal.add.json"},
		// The marker is a whole path segment: a portal or method that merely
		// contains the letters "api" is still v1.
		{"api in the host is not v3", "https://api.example/rest/1/tok/", "crm.deal.add", "https://api.example/rest/1/tok/crm.deal.add.json"},
		{"api in the method is not v3", "https://x/rest/1/tok/", "rest.api.list", "https://x/rest/1/tok/rest.api.list.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := buildURL(tt.base, tt.method); got != tt.want {
				t.Errorf("buildURL(%q, %q) = %q, want %q", tt.base, tt.method, got, tt.want)
			}
		})
	}
}

// TestV3NestedErrorFillsAPIError covers the second incompatibility: v3 nests
// the code in an object where v1 has a flat string, so the v1-only parser left
// Code empty and the whole taxonomy — errors.Is, CodeOf, the retry decision —
// had nothing to work with.
func TestV3NestedErrorFillsAPIError(t *testing.T) {
	const body = `{"error":{"code":"BITRIX_REST_V3_EXCEPTION_METHODNOTFOUNDEXCEPTION","message":"Метод ` + "`no.such.method`" + ` не найден"}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/api/1/tok")
	_, err := c.CallJSON(context.Background(), "no.such.method", nil, false)

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.Code != "BITRIX_REST_V3_EXCEPTION_METHODNOTFOUNDEXCEPTION" {
		t.Errorf("Code = %q, want the code from error.code", apiErr.Code)
	}
	if apiErr.Description == "" {
		t.Error("Description is empty, want the text from error.message")
	}
	if apiErr.HTTPStatus != http.StatusNotFound {
		t.Errorf("HTTPStatus = %d, want 404", apiErr.HTTPStatus)
	}
}

// TestV3ValidationDetailsSurvive keeps the only actionable part of the most
// common v3 error. Its code and message are the same generic pair for every bad
// request; the field that was wrong lives only in error.validation, so dropping
// that array leaves a caller told that something is wrong and not what.
func TestV3ValidationDetailsSurvive(t *testing.T) {
	const body = `{"error":{"code":"BITRIX_REST_V3_EXCEPTION_VALIDATION_REQUESTVALIDATIONEXCEPTION","message":"Ошибка при валидации объекта запроса","validation":[{"message":"Обязательное поле ` + "`id`" + ` не указано","field":"id"}]}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/api/1/tok")
	_, err := c.CallJSON(context.Background(), "tasks.task.get", nil, false)

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if len(apiErr.Validation) != 1 {
		t.Fatalf("Validation = %+v, want one entry", apiErr.Validation)
	}
	if apiErr.Validation[0].Field != "id" || apiErr.Validation[0].Message == "" {
		t.Errorf("Validation[0] = %+v, want field id with a message", apiErr.Validation[0])
	}
}

// TestFlatErrorOnAV3URLStillParses is why the parser looks at the SHAPE of the
// body and not at the version of the URL. A v3 URL answers in BOTH shapes: the
// REST gateway in front of the v3 controller reports in the v1 flat form, so
// version-driven parsing would drop the code of every gateway error — including
// QUERY_LIMIT_EXCEEDED, which the retry loop depends on.
//
// Measured: …/rest/api/…/tasks.task.get with {"id":"abc"} answers HTTP 500
// {"error":"INTERNAL_SERVER_ERROR","error_description":"Internal server error"}.
func TestFlatErrorOnAV3URLStillParses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"INTERNAL_SERVER_ERROR","error_description":"Internal server error"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/api/1/tok")
	_, err := c.CallJSON(context.Background(), "tasks.task.get", nil, false)

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.Code != "INTERNAL_SERVER_ERROR" {
		t.Errorf("Code = %q, want INTERNAL_SERVER_ERROR", apiErr.Code)
	}
	if apiErr.Description != "Internal server error" {
		t.Errorf("Description = %q, want the flat error_description", apiErr.Description)
	}
}

// TestRateLimitRetriesInBothErrorShapes protects the retry loop across the two
// shapes. retryable decides on the CODE, so a shape whose code does not get
// parsed silently turns "the limiter refused the call before it ran" — the one
// class that is always safe to repeat — into a hard failure.
func TestRateLimitRetriesInBothErrorShapes(t *testing.T) {
	shapes := map[string]string{
		"flat":   `{"error":"QUERY_LIMIT_EXCEEDED","error_description":"Too many requests"}`,
		"nested": `{"error":{"code":"QUERY_LIMIT_EXCEEDED","message":"Too many requests"}}`,
	}
	for name, body := range shapes {
		t.Run(name, func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if attempts.Add(1) == 1 {
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = w.Write([]byte(body))
					return
				}
				_, _ = w.Write([]byte(`{"result":{"total":19}}`))
			}))
			defer srv.Close()

			c := NewClient(srv.URL + "/rest/api/1/tok")
			c.Retry = fastRetry(3)
			// idempotent=false on purpose: a rate limit is retried whatever the
			// method does, because it never reached the method.
			if _, err := c.CallJSON(context.Background(), "humanresources.employee.count", nil, false); err != nil {
				t.Fatalf("CallJSON: %v", err)
			}
			if got := attempts.Load(); got != 2 {
				t.Errorf("attempts = %d, want 2 (one refusal, one success)", got)
			}
		})
	}
}

// TestErrorFieldThatCarriesNoCode guards the parser against reading a code out
// of something that is not one. A body whose "error" is absent, null or of an
// unexpected type must leave Code empty rather than invent a value: Code drives
// the retry decision, and a fabricated one could make the SDK repeat a write.
func TestErrorFieldThatCarriesNoCode(t *testing.T) {
	bodies := map[string]string{
		"absent":          `{"result":1}`,
		"null":            `{"result":1,"error":null}`,
		"number":          `{"error":500}`,
		"object no code":  `{"error":{"message":"boom"}}`,
		"array":           `{"error":["boom"]}`,
		"empty flat code": `{"error":"","error_description":"boom"}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			var env envelope
			if err := json.Unmarshal([]byte(body), &env); err != nil {
				t.Fatalf("unmarshal fixture: %v", err)
			}
			if code, _, _ := env.errorFields(); code != "" {
				t.Errorf("code = %q, want empty", code)
			}
		})
	}
}

func TestIsV3(t *testing.T) {
	tests := []struct {
		base string
		want bool
	}{
		{"https://portal.bitrix24.ru/rest/api/1/tok/", true},
		{"https://portal.bitrix24.ru/rest/api/", true},
		{"https://portal.bitrix24.ru/rest/1/tok/", false},
		{"https://portal.bitrix24.ru/rest/", false},
		{"https://api.bitrix24.ru/rest/1/tok/", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := IsV3(tt.base); got != tt.want {
			t.Errorf("IsV3(%q) = %v, want %v", tt.base, got, tt.want)
		}
	}
}
