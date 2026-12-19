package crm_test

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/b24test"
	"github.com/bitrix24/b24gosdk/crm"
	"github.com/bitrix24/b24gosdk/restv3"
)

func TestContactGet(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.contact.get", `{"id":42,"select":["name","phone","UF_CRM_123"]}`)
	}, `{"result":{"item":{"name":"Ada","phone":[{"id":"7","valueTypeId":"MOBILE","value":"+49300000003"}],"UF_CRM_123":["value"]}}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	got, err := client.ContactGet(context.Background(), crm.ContactGetParams{
		ID: 42, Select: []string{"name", "phone", "UF_CRM_123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 0 || got.Name != "Ada" || !reflect.DeepEqual(got.Phone, []crm.FieldValue{{ID: 7, ValueTypeID: "MOBILE", Value: "+49300000003"}}) {
		t.Errorf("contact = %+v, want selected name and phone without ID", got)
	}
	if raw, ok := b24.Unwrap(got.Raw, "UF_CRM_123"); !ok || string(raw) != `["value"]` {
		t.Errorf("custom field = %s, %v; want preserved field", raw, ok)
	}
}

func TestContactList(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/crm.contact.list", `{"auth":"token","filter":[["opened",false]],"order":{"lastName":"ASC","id":"DESC"},"pagination":{"limit":10,"offset":20},"select":["id","companyId","companiesId"]}`)
	}, `{"result":{"items":[{"id":42,"companyId":null,"companiesId":[]},{"id":"43","companyId":3,"companiesId":[3,"4"]}]}}`)
	client := crm.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "token").Core())
	got, err := client.ContactList(context.Background(), crm.ContactListParams{
		Select: []string{"id", "companyId", "companiesId"},
		Filter: restv3.Filter{[]any{"opened", false}},
		Order: restv3.Order{
			{Field: "lastName", Direction: restv3.Asc},
			{Field: "id", Direction: restv3.Desc},
		},
		Pagination: &restv3.Pagination{Limit: 10, Offset: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != 42 || got[0].CompanyID != 0 || got[1].ID != 43 || !reflect.DeepEqual(got[1].CompaniesID, []b24.ID{3, 4}) {
		t.Errorf("contacts = %+v, want IDs 42 and 43 with optional companies", got)
	}
}

func TestContactListExplicitEmptySelect(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.contact.list", `{"select":[]}`)
	}, `{"result":{"items":[[]]}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	got, err := client.ContactList(context.Background(), crm.ContactListParams{Select: []string{}})
	if err != nil || len(got) != 1 || string(got[0].Raw) != `[]` {
		t.Errorf("contacts = %+v, %v; want one empty row", got, err)
	}
}

func TestContactAdd(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.contact.add", `{"fields":{"UF_CRM_123":"value","im":[{"valueTypeId":"OTHER","value":"profile"}],"lastName":"Lovelace","phone":[{"value":"+49300000003"}],"web":[{"valueTypeId":"WORK","value":"https://example.com"}]}}`)
	}, `{"result":{"id":42}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	id, err := client.ContactAdd(context.Background(), crm.ContactAddParams{
		LastName: b24test.Ptr("Lovelace"),
		Phone:    []crm.FieldValueInput{{Value: "+49300000003"}},
		Web:      []crm.FieldValueInput{{ValueTypeID: "WORK", Value: "https://example.com"}},
		IM:       []crm.FieldValueInput{{ValueTypeID: "OTHER", Value: "profile"}},
		Extra:    b24.Params{"UF_CRM_123": "value"},
	})
	if err != nil || id != 42 {
		t.Errorf("ContactAdd = %d, %v; want 42", id, err)
	}
}

func TestContactUpdate(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/crm.contact.update", `{"auth":"token","fields":{"companiesId":[],"name":"","opened":false,"phone":[],"photo":null},"id":9007199254740993}`)
	}, `{"result":{"result":true}}`)
	client := crm.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "token").Core())
	extra := b24.Params{"name": "Ada", "opened": true, "photo": nil}
	updated, err := client.ContactUpdate(context.Background(), crm.ContactUpdateParams{
		ID: 9007199254740993,
		Fields: crm.ContactFields{
			Name:        b24test.Ptr(""),
			Opened:      b24test.Ptr(false),
			CompaniesID: []b24.ID{},
			Phone:       []crm.FieldValueInput{},
			Extra:       extra,
		},
	})
	if err != nil || !updated {
		t.Errorf("ContactUpdate = %v, %v; want true", updated, err)
	}
	if !reflect.DeepEqual(extra, b24.Params{"name": "Ada", "opened": true, "photo": nil}) {
		t.Errorf("ContactUpdate mutated Extra: %+v", extra)
	}
}

func TestContactUnmarshalNilReceiver(t *testing.T) {
	var contact *crm.Contact
	if err := contact.UnmarshalJSON([]byte(`{}`)); err == nil {
		t.Error("nil contact accepted JSON")
	}
}

func TestContactUpdateResultPresence(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response string
		wantErr  bool
	}{
		{"false", `{"result":{"result":false}}`, false},
		{"omitted", `{"result":{}}`, true},
		{"null", `{"result":{"result":null}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := crmServer(t, func(r *http.Request) {
				checkCRMRequest(t, r, "/rest/api/1/tok/crm.contact.update", `{"fields":{"export":false},"id":42}`)
			}, tc.response)
			client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
			updated, err := client.ContactUpdate(context.Background(), crm.ContactUpdateParams{
				ID:     42,
				Fields: crm.ContactFields{Export: b24test.Ptr(false)},
			})
			if updated || (err != nil) != tc.wantErr {
				t.Errorf("ContactUpdate = %v, %v; want false, error present = %v", updated, err, tc.wantErr)
			}
		})
	}
}
