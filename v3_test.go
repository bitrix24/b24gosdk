package b24gosdk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// v3Portal answers every request with one canned body and status, at a base URL
// that says REST 3.0.
func v3Portal(t *testing.T, status int, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL + "/rest/api/1/tok")
}

// TestV3MethodNotFoundMatchesTheV1Sentinel is the reason v3Aliases exists.
// Code strings differ between the versions — ERROR_METHOD_NOT_FOUND against
// BITRIX_REST_V3_EXCEPTION_METHODNOTFOUNDEXCEPTION — so without the fold, code
// written against errors.Is stops recognizing the condition the moment its
// caller switches to a v3 URL, and silently takes the else branch.
func TestV3MethodNotFoundMatchesTheV1Sentinel(t *testing.T) {
	c := v3Portal(t, http.StatusNotFound,
		`{"error":{"code":"BITRIX_REST_V3_EXCEPTION_METHODNOTFOUNDEXCEPTION","message":"Метод не найден"}}`)

	_, err := c.Core().Call(context.Background(), "no.such.method", nil)
	if !errors.Is(err, ErrMethodNotFound) {
		t.Errorf("errors.Is(err, ErrMethodNotFound) = false for %v", err)
	}
	// The fold is one-way and narrow: it must not make the error match every
	// other sentinel too.
	if errors.Is(err, ErrAccessDenied) || errors.Is(err, ErrQueryLimitExceeded) {
		t.Error("the v3 code matched an unrelated sentinel")
	}
}

// TestCodeOfReportsTheWireCode fixes the division of labour between the two
// ways of asking. CodeOf answers "what did the portal say" and must stay
// literal — it is what ends up in a log or a bug report, and a translated code
// there sends the reader looking for a string the portal never sent. errors.Is
// answers "which condition is this" and folds.
func TestCodeOfReportsTheWireCode(t *testing.T) {
	c := v3Portal(t, http.StatusNotFound,
		`{"error":{"code":"BITRIX_REST_V3_EXCEPTION_METHODNOTFOUNDEXCEPTION","message":"Метод не найден"}}`)

	_, err := c.Core().Call(context.Background(), "no.such.method", nil)
	code, ok := CodeOf(err)
	if !ok || code != CodeV3MethodNotFound {
		t.Errorf("CodeOf = %q, %v; want the v3 code as it arrived", code, ok)
	}
}

// TestV3AccessDeniedIsNotFoldedIntoV1AccessDenied pins a deliberate NON-entry
// in v3Aliases. The names read alike, but the conditions are not the same set:
// a wrong webhook token answers INVALID_CREDENTIALS on v1 and
// ...ACCESSDENIEDEXCEPTION on v3 (measured on a live portal). Folding it would
// make errors.Is(err, ErrAccessDenied) true for a bad token — a branch that on
// v1 means the credentials are valid and the rights are not, which is where a
// caller decides to give up instead of re-authorizing.
func TestV3AccessDeniedIsNotFoldedIntoV1AccessDenied(t *testing.T) {
	c := v3Portal(t, http.StatusUnauthorized,
		`{"error":{"code":"BITRIX_REST_V3_EXCEPTION_ACCESSDENIEDEXCEPTION","message":"Доступ запрещен"}}`)

	_, err := c.Core().Call(context.Background(), "humanresources.employee.count", nil)
	if errors.Is(err, ErrAccessDenied) {
		t.Error("the v3 access code was folded into ErrAccessDenied; v3 spends it where v1 spends INVALID_CREDENTIALS too")
	}
	if !errors.Is(err, ErrV3AccessDenied) {
		t.Errorf("errors.Is(err, ErrV3AccessDenied) = false for %v", err)
	}
}

// TestV3AliasKeysAreNormalized: the fold is a map lookup on the normalized
// code, so a key written in any other case would never be found and the alias
// would quietly do nothing.
func TestV3AliasKeysAreNormalized(t *testing.T) {
	for key := range v3Aliases {
		if key.Normalize() != key {
			t.Errorf("v3Aliases key %q is not normalized (want %q)", key, key.Normalize())
		}
	}
}

// TestV3ValidationDetailsReachTheCaller carries the field names through the
// public API. The generic code and message of a v3 validation error say only
// that the request was rejected; error.validation is the part naming which
// field, and it has no v1 equivalent to fall back on.
func TestV3ValidationDetailsReachTheCaller(t *testing.T) {
	c := v3Portal(t, http.StatusBadRequest,
		`{"error":{"code":"BITRIX_REST_V3_EXCEPTION_VALIDATION_REQUESTVALIDATIONEXCEPTION","message":"Ошибка при валидации объекта запроса","validation":[{"message":"Обязательное поле `+"`id`"+` не указано","field":"id"}]}}`)

	_, err := c.Core().Call(context.Background(), "tasks.task.get", nil)
	if !errors.Is(err, ErrV3Validation) {
		t.Fatalf("errors.Is(err, ErrV3Validation) = false for %v", err)
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if len(apiErr.Validation) != 1 || apiErr.Validation[0].Field != "id" {
		t.Errorf("Validation = %+v, want one entry for field id", apiErr.Validation)
	}
}

// TestV1ErrorTaxonomyIsUnchanged is the regression guard for every existing
// user. Error parsing now looks at the JSON type of "error" instead of assuming
// a string, and that rewrite must leave the v1 flat form matching exactly as
// before.
func TestV1ErrorTaxonomyIsUnchanged(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"ERROR_METHOD_NOT_FOUND","error_description":"Method not found!"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/1/tok")
	_, err := c.Core().Call(context.Background(), "no.such.method", nil)

	if !errors.Is(err, ErrMethodNotFound) {
		t.Errorf("errors.Is(err, ErrMethodNotFound) = false for %v", err)
	}
	code, ok := CodeOf(err)
	if !ok || code != CodeMethodNotFound {
		t.Errorf("CodeOf = %q, %v; want ERROR_METHOD_NOT_FOUND", code, ok)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.Description != "Method not found!" {
		t.Errorf("Description = %q, want the flat error_description", apiErr.Description)
	}
	if apiErr.Validation != nil {
		t.Errorf("Validation = %+v, want nil: v1 has no such section", apiErr.Validation)
	}
}

// TestPagesRefusesAV3Client is the guard against a partial export that reports
// success. v3 ignores `start` and returns no `next`, so the walk reads page one,
// concludes the list ended and stops with Err() == nil — measured on a live
// portal as 2 rows out of 423. An error at construction is the only outcome a
// caller cannot mistake for a finished walk.
func TestPagesRefusesAV3Client(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"result":{"items":[{"id":1},{"id":2}]}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/api/1/tok")
	for _, tc := range []struct {
		name string
		open func() (*Pager, error)
	}{
		{"Pages", func() (*Pager, error) { return c.Core().Pages("tasks.task.list", nil) }},
		{"Scan", func() (*Pager, error) { return c.Core().Scan("tasks.task.list", nil) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := tc.open()
			if !errors.Is(err, ErrV3WalkUnsupported) {
				t.Errorf("err = %v, want ErrV3WalkUnsupported", err)
			}
			if p != nil {
				t.Error("a Pager was returned; a caller could loop over it and read a truncated list")
			}
		})
	}
	// The refusal happens before any request: spending a rate-limit token to
	// learn that the walk cannot work is not an improvement.
	if calls != 0 {
		t.Errorf("requests = %d, want 0", calls)
	}
}

// TestPagesStillWorksOnV1 pins the other side of that refusal. The version is
// inferred from the URL, so a mistake there silently disables paging for every
// existing v1 caller.
func TestPagesStillWorksOnV1(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":[{"ID":"1"},{"ID":"2"}],"total":2}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/1/tok")
	p, err := c.Core().Pages("crm.deal.list", nil)
	if err != nil {
		t.Fatalf("Pages: %v", err)
	}
	if !p.Next(context.Background()) {
		t.Fatalf("Next = false, Err = %v", p.Err())
	}
	if got := len(p.Rows()); got != 2 {
		t.Errorf("rows = %d, want 2", got)
	}
}

// TestCallBatchRefusesAV3Client turns the portal's own answer — an
// INVALIDSELECTEXCEPTION complaining about `select`, for a batch body that has
// none — into an error that names the actual incompatibility. v3 does have a
// batch, but with a different request shape and a positional array reply, so
// Batch, Ref, Halt and BatchResult have nothing to decode.
func TestCallBatchRefusesAV3Client(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"result":[{"total":19}]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/api/1/tok")
	b := NewBatch()
	if _, err := b.Add("humanresources.employee.count", nil); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if _, err := c.Core().CallBatch(context.Background(), b); !errors.Is(err, ErrV3BatchUnsupported) {
		t.Errorf("CallBatch err = %v, want ErrV3BatchUnsupported", err)
	}
	// CallBatchChunked runs chunks through CallBatch, so it must carry the same
	// refusal out rather than swallow it as a per-command failure.
	if _, err := c.Core().CallBatchChunked(context.Background(), b); !errors.Is(err, ErrV3BatchUnsupported) {
		t.Errorf("CallBatchChunked err = %v, want ErrV3BatchUnsupported", err)
	}
	if calls != 0 {
		t.Errorf("requests = %d, want 0", calls)
	}
}

// TestV3BatchThroughCall is the documented way round the refusal above, and the
// reason the refusal is not a dead end. The shape is what the portal accepted:
// commands at the top level of the body, results as an array in submission
// order with the keys thrown away.
func TestV3BatchThroughCall(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"result":[{"total":19},{"items":[{"id":25}]}]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/api/1/tok")
	res, err := c.Core().Call(context.Background(), "batch", Params{
		"cnt": Params{"method": "humanresources.employee.count", "query": Params{}},
		"tsk": Params{"method": "tasks.task.list", "query": Params{"select": []string{"id"}}},
	})
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if _, ok := got["cnt"].(map[string]any)["query"]; !ok {
		t.Errorf("request body = %v, want each command at the top level with a query", got)
	}
	if Result(res.Result).Kind() != KindArray {
		t.Errorf("result kind = %v, want an array: v3 answers positionally", Result(res.Result).Kind())
	}
}

// TestV3CallReachesTheMethodWithoutTheJSONSuffix checks the whole path from the
// public API down, not just buildURL. The suffix is added deep in the transport,
// and every v3 method 404s while it is there.
func TestV3CallReachesTheMethodWithoutTheJSONSuffix(t *testing.T) {
	paths := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		_, _ = w.Write([]byte(`{"result":{"total":19}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/rest/api/1/tok")
	res, err := c.Core().Call(context.Background(), "humanresources.employee.count", nil)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if got, want := <-paths, "/rest/api/1/tok/humanresources.employee.count"; got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
	// The v3 success envelope is the v1 one, so Result, Unwrap and friends keep
	// working; only the error half and the URL differ.
	total, ok := Unwrap(res.Result, "total")
	if !ok || string(total) != "19" {
		t.Errorf("Unwrap(total) = %s, %v; want 19", total, ok)
	}
}
