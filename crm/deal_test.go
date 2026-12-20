package crm_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/b24test"
	"github.com/bitrix24/b24gosdk/crm"
	"github.com/bitrix24/b24gosdk/restv3"
)

func crmServer(t *testing.T, check func(*http.Request), response string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		check(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func checkCRMRequest(t *testing.T, r *http.Request, path, body string) {
	t.Helper()
	if r.URL.Path != path {
		t.Errorf("path = %q, want %q", r.URL.Path, path)
	}
	var got json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil || string(got) != body {
		t.Errorf("request body = %s, %v; want %s", got, err, body)
	}
}

func TestDealGet(t *testing.T) {
	const customField = "UF_CRM_123"
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.deal.get", `{"id":42,"select":["title","opened","UF_CRM_123"]}`)
	}, `{"result":{"item":{"title":"Example","opened":false,"UF_CRM_123":["value"]}}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	got, err := client.DealGet(context.Background(), crm.DealGetParams{ID: 42, Select: []string{"title", "opened", customField}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Example" || got.ID != 0 || got.Opened == nil || *got.Opened {
		t.Fatalf("deal = %+v, want selected title and false opened, without ID", got)
	}
	if raw, ok := b24.Unwrap(got.Raw, customField); !ok || string(raw) != `["value"]` {
		t.Errorf("custom field = %s, %v", raw, ok)
	}
}

func TestDealList(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/crm.deal.list", `{"auth":"token","filter":[["opened",false]],"order":{"title":"ASC","id":"DESC"},"pagination":{"page":2,"limit":10},"select":["id"]}`)
	}, `{"result":{"items":[{"id":"7"},{"id":8}]}}`)
	client := crm.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "token").Core())
	got, err := client.DealList(context.Background(), crm.DealListParams{
		Select: []string{"id"},
		Filter: restv3.Filter{[]any{"opened", false}},
		Order: restv3.Order{
			{Field: "title", Direction: restv3.Asc},
			{Field: "id", Direction: restv3.Desc},
		},
		Pagination: &restv3.Pagination{Page: 2, Limit: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != 7 || got[1].ID != 8 {
		t.Errorf("deals = %+v, want IDs 7 and 8", got)
	}
}

func TestDealListExplicitEmptySelect(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.deal.list", `{"select":[]}`)
	}, `{"result":{"items":[[]]}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	got, err := client.DealList(context.Background(), crm.DealListParams{Select: []string{}})
	if err != nil || len(got) != 1 || string(got[0].Raw) != `[]` {
		t.Errorf("deals = %+v, %v; want one empty row", got, err)
	}
}

func TestDealAdd(t *testing.T) {
	for _, tc := range []struct {
		name   string
		params crm.DealAddParams
		body   string
	}{
		{name: "defaults", body: `{"fields":{}}`},
		{
			name: "custom and typed fields",
			params: crm.DealAddParams{
				Title:        b24test.Ptr(""),
				CategoryID:   b24test.Ptr(b24.ID(0)),
				StageID:      b24test.Ptr("NEW"),
				AssignedByID: b24test.Ptr(b24.ID(42)),
				Opened:       b24test.Ptr(false),
				Fields:       b24.Params{"title": "Example", "opened": true, "UF_CRM_123": json.Number("9007199254740993")},
			},
			body: `{"fields":{"UF_CRM_123":9007199254740993,"assignedById":42,"categoryId":0,"opened":false,"stageId":"NEW","title":""}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := crmServer(t, func(r *http.Request) {
				checkCRMRequest(t, r, "/rest/api/1/tok/crm.deal.add", tc.body)
			}, `{"result":{"id":42}}`)
			client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
			originalFields := maps.Clone(tc.params.Fields)
			id, err := client.DealAdd(context.Background(), tc.params)
			if !reflect.DeepEqual(tc.params.Fields, originalFields) {
				t.Errorf("caller Fields = %v, want %v", tc.params.Fields, originalFields)
			}
			if err != nil || id != 42 {
				t.Errorf("DealAdd = %d, %v; want 42", id, err)
			}
		})
	}
}

func TestDealAddDoesNotReplayAmbiguousFailure(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)
	core := b24.NewClient(srv.URL+"/rest/api/1/tok/", b24.WithRetry(b24.RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   time.Millisecond,
		MaxDelay:    time.Millisecond,
	})).Core()
	_, err := crm.New(core).DealAdd(context.Background(), crm.DealAddParams{})
	if err == nil || attempts.Load() != 1 {
		t.Errorf("DealAdd error = %v, attempts = %d; want an error after one attempt", err, attempts.Load())
	}
}

func TestDealMethodsRejectWrongVersion(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		t.Errorf("unexpected request to %s", r.URL.Path)
	}, `{"result":{"id":42}}`)
	for _, client := range []*crm.Client{nil, crm.New(nil), crm.New(b24.NewClient(srv.URL + "/rest/1/test-secret/").Core())} {
		_, err := client.DealAdd(context.Background(), crm.DealAddParams{})
		if err == nil || !strings.Contains(err.Error(), "REST 3.0") || strings.Contains(err.Error(), "test-secret") {
			t.Errorf("DealAdd error = %v, want endpoint error without secret", err)
		}
	}
}

func TestDealListPreservesRESTError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"code":"BITRIX_REST_V3_EXCEPTION_METHODNOTFOUNDEXCEPTION","message":"Unknown method"}}`)
	}))
	t.Cleanup(srv.Close)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	_, err := client.DealList(context.Background(), crm.DealListParams{})
	if !errors.Is(err, b24.ErrMethodNotFound) {
		t.Errorf("DealList error = %v, want ErrMethodNotFound", err)
	}
}

func TestDealNilUnmarshal(t *testing.T) {
	var deal *crm.Deal
	if err := deal.UnmarshalJSON([]byte(`{"id":42}`)); err == nil {
		t.Fatal("nil deal receiver accepted")
	}
}

func TestDealUpdate(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/crm.deal.update", `{"auth":"token","fields":{"UF_CRM_12":null,"categoryId":0,"opened":false,"stageId":"NEW","title":"Updated"},"id":42}`)
	}, `{"result":{"result":true}}`)
	client := crm.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "token").Core())
	title, stage, category, opened := "Updated", "NEW", b24.ID(0), false
	fields := b24.Params{"UF_CRM_12": nil, "opened": true}
	before := maps.Clone(fields)
	ok, err := client.DealUpdate(context.Background(), crm.DealUpdateParams{
		ID: 42, Title: &title, CategoryID: &category, StageID: &stage, Opened: &opened, Fields: fields,
	})
	if err != nil || !ok {
		t.Fatalf("DealUpdate = %v, %v", ok, err)
	}
	if !maps.Equal(fields, before) {
		t.Fatalf("caller fields mutated: %v", fields)
	}
}
