package crm_test

import (
	"context"
	"net/http"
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
