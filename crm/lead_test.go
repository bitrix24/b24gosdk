package crm_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/b24test"
	"github.com/bitrix24/b24gosdk/crm"
	"github.com/bitrix24/b24gosdk/restv3"
)

func TestLeadGet(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.lead.get", `{"id":42,"select":["name","companyTitle","phone","UF_CRM_123"]}`)
	}, `{"result":{"item":{"name":"Ada","companyTitle":"Acme","phone":[{"id":"5","value":"+49300000003"}],"UF_CRM_123":7}}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	got, err := client.LeadGet(context.Background(), crm.LeadGetParams{ID: 42, Select: []string{"name", "companyTitle", "phone", "UF_CRM_123"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 0 || got.Name != "Ada" || got.CompanyTitle != "Acme" || len(got.Phone) != 1 || got.Phone[0].ID != 5 {
		t.Errorf("unexpected lead: %+v", got)
	}
	if raw, ok := b24.Unwrap(got.Raw, "UF_CRM_123"); !ok || string(raw) != "7" {
		t.Errorf("custom field = %s, %v", raw, ok)
	}
}

func TestLeadList(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/crm.lead.list", `{"auth":"token","filter":[["stageId","NEW"]],"order":{"id":"DESC"},"pagination":{"limit":10,"offset":20},"select":["id","opportunity","opened"]}`)
	}, `{"result":{"items":[{"id":"42","opportunity":0,"opened":false},{"id":41,"opportunity":null}]}}`)
	client := crm.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "token").Core())
	rows, err := client.LeadList(context.Background(), crm.LeadListParams{
		Select:     []string{"id", "opportunity", "opened"},
		Filter:     restv3.Filter{[]any{"stageId", "NEW"}},
		Order:      restv3.Order{{Field: "id", Direction: restv3.Desc}},
		Pagination: &restv3.Pagination{Limit: 10, Offset: 20},
	})
	if err != nil || len(rows) != 2 {
		t.Fatalf("LeadList = %+v, %v; want two leads", rows, err)
	}
	if l := rows[0]; l.ID != 42 || l.Opportunity == nil || *l.Opportunity != 0 || l.Opened == nil || *l.Opened {
		t.Errorf("expected zero and false: %+v", l)
	}
	if l := rows[1]; l.ID != 41 || l.Opportunity != nil || l.Opened != nil {
		t.Errorf("expected nil fields: %+v", l)
	}
}

func TestLeadListLikeMasks(t *testing.T) {
	for _, mask := range []string{"Бор%", "%Бор%", "Б_р", `Бор\%\_`} {
		t.Run(mask, func(t *testing.T) {
			srv := crmServer(t, func(r *http.Request) {
				want := fmt.Sprintf(`{"filter":[["id","in",[11,12,13,14,15]],["address.city","like",%q]],"select":["id"]}`, mask)
				checkCRMRequest(t, r, "/rest/api/1/tok/crm.lead.list", want)
			}, `{"result":{"items":[{"id":"11"},{"id":12}]}}`)
			client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
			rows, err := client.LeadList(context.Background(), crm.LeadListParams{
				Select: []string{"id"},
				Filter: restv3.Filter{
					[]any{"id", "in", []int{11, 12, 13, 14, 15}},
					[]any{"address.city", "like", mask},
				},
			})
			if err != nil || len(rows) != 2 || rows[0].ID != 11 || rows[1].ID != 12 {
				t.Fatalf("LeadList = %+v, %v; want IDs 11 and 12", rows, err)
			}
		})
	}
}

func TestLeadListLikePages(t *testing.T) {
	paramsFor := func(page int) crm.LeadListParams {
		return crm.LeadListParams{
			Select: []string{"id"},
			Filter: restv3.Filter{
				[]any{"id", "in", []int{11, 12, 13, 14, 15}},
				[]any{"address.city", "like", "Бор%"},
			},
			Order:      restv3.Order{{Field: "id", Direction: restv3.Asc}},
			Pagination: &restv3.Pagination{Page: page, Limit: 1},
		}
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := calls.Add(1)
		want := fmt.Sprintf(`{"filter":[["id","in",[11,12,13,14,15]],["address.city","like","Бор%%"]],"order":{"id":"ASC"},"pagination":{"page":%d,"limit":1},"select":["id"]}`, page)
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.lead.list", want)
		fmt.Fprintf(w, `{"result":{"items":[{"id":%d}]}}`, 10+page)
	}))
	defer srv.Close()
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	params := paramsFor(1)
	for page := 1; page <= 2; page++ {
		params.Pagination.Page = page
		rows, err := client.LeadList(context.Background(), params)
		if err != nil || len(rows) != 1 || rows[0].ID != b24.ID(10+page) {
			t.Fatalf("page %d: LeadList = %+v, %v", page, rows, err)
		}
		if !reflect.DeepEqual(params, paramsFor(page)) {
			t.Fatalf("LeadList modified page %d parameters: %+v", page, params)
		}
	}
}

func TestLeadListLikeInvalidField(t *testing.T) {
	const code = "BITRIX_REST_V3_EXCEPTION_UNKNOWNFILTEROPERATOREXCEPTION"
	const message = "Неизвестный оператор фильтра `like`"
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.lead.list", `{"filter":[["id","in",[11,12]],["title","like","Бор%"]],"select":["id"]}`)
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"error":{"code":%q,"message":%q}}`, code, message)
	}))
	defer srv.Close()
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	_, err := client.LeadList(context.Background(), crm.LeadListParams{
		Select: []string{"id"},
		Filter: restv3.Filter{
			[]any{"id", "in", []int{11, 12}},
			[]any{"title", "like", "Бор%"},
		},
	})
	var apiErr *b24.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != code ||
		apiErr.Description != message || apiErr.HTTPStatus != http.StatusBadRequest {
		t.Errorf("LeadList error = %v, want original unknown filter operator error", err)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("LeadList made %d requests, want one", got)
	}
}

func TestLeadAdd(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/crm.lead.add", `{"auth":"token","fields":{"UF_CRM_123":7,"assignedById":9007199254740993,"email":[{"value":"ada@example.com"}],"stageId":"NEW","title":"Callback"}}`)
	}, `{"result":{"id":"42"}}`)
	client := crm.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "token").Core())
	extra := b24.Params{"UF_CRM_123": 7, "title": "Original"}
	id, err := client.LeadAdd(context.Background(), crm.LeadAddParams{
		Title:        b24test.Ptr("Callback"),
		AssignedByID: b24test.Ptr(b24.ID(9007199254740993)),
		StageID:      b24test.Ptr("NEW"),
		Email:        []crm.FieldValueInput{{Value: "ada@example.com"}},
		Extra:        extra,
	})
	if err != nil || id != 42 {
		t.Errorf("LeadAdd = %d, %v; want 42", id, err)
	}
	if len(extra) != 2 || extra["title"] != "Original" {
		t.Errorf("LeadAdd mutated Extra: %v", extra)
	}
}

func TestLeadUpdate(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.lead.update", `{"fields":{"comments":"","opened":false,"opportunity":0,"phone":[],"post":null},"id":42}`)
	}, `{"result":{"result":true}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	updated, err := client.LeadUpdate(context.Background(), crm.LeadUpdateParams{ID: 42,
		Fields: crm.LeadFields{
			Comments:    b24test.Ptr(""),
			Opened:      b24test.Ptr(false),
			Opportunity: b24test.Ptr(0.0),
			Phone:       []crm.FieldValueInput{},
			Extra:       b24.Params{"post": nil},
		}})
	if err != nil || !updated {
		t.Errorf("LeadUpdate = %v, %v; want true", updated, err)
	}
}

func TestLeadNilUnmarshal(t *testing.T) {
	var l *crm.Lead
	if err := l.UnmarshalJSON([]byte(`{}`)); err == nil {
		t.Error("nil lead accepted JSON")
	}
}
