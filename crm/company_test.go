package crm_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"testing"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/b24test"
	"github.com/bitrix24/b24gosdk/crm"
	"github.com/bitrix24/b24gosdk/restv3"
)

func TestCompanyGet(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.company.get", `{"id":42,"select":["title","contactsId","hasPhone","phone","revenue","UF_CRM_123"]}`)
	}, `{"result":{"item":{"title":"Acme","contactsId":["7",8],"hasPhone":true,"phone":[{"id":"21","valueTypeId":"WORK","value":"+49300000001"}],"revenue":null,"UF_CRM_123":["value"]}}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	company, err := client.CompanyGet(context.Background(), crm.CompanyGetParams{
		ID: 42, Select: []string{"title", "contactsId", "hasPhone", "phone", "revenue", "UF_CRM_123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if company.ID != 0 || company.Title != "Acme" || !reflect.DeepEqual(company.ContactsID, []b24.ID{7, 8}) || company.Revenue != nil {
		t.Errorf("company = %+v, want selected title, contacts and null revenue without ID", company)
	}
	if company.HasPhone == nil || !*company.HasPhone || len(company.Phone) != 1 || company.Phone[0] != (crm.FieldValue{ID: 21, ValueTypeID: "WORK", Value: "+49300000001"}) {
		t.Errorf("phone = %+v, hasPhone = %v", company.Phone, company.HasPhone)
	}
	if raw, ok := b24.Unwrap(company.Raw, "UF_CRM_123"); !ok || string(raw) != `["value"]` {
		t.Errorf("custom field = %s, %v", raw, ok)
	}
}

func TestCompanyList(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/crm.company.list", `{"auth":"token","filter":[["opened",false]],"order":{"title":"ASC","id":"DESC"},"pagination":{"page":2,"limit":10},"select":["id"]}`)
	}, `{"result":{"items":[{"id":"7"},{"id":8}]}}`)
	client := crm.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "token").Core())
	companies, err := client.CompanyList(context.Background(), crm.CompanyListParams{
		Select: []string{"id"},
		Filter: restv3.Filter{[]any{"opened", false}},
		Order: restv3.Order{
			{Field: "title", Direction: restv3.Asc},
			{Field: "id", Direction: restv3.Desc},
		},
		Pagination: &restv3.Pagination{Page: 2, Limit: 10},
	})
	if err != nil || len(companies) != 2 || companies[0].ID != 7 || companies[1].ID != 8 {
		t.Errorf("CompanyList = %+v, %v, want IDs 7 and 8", companies, err)
	}
}

func TestCompanyAdd(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/crm.company.add", `{"auth":"token","fields":{"UF_CRM_123":9007199254740993,"assignedById":9007199254740993,"phone":[{"valueTypeId":"WORK","value":"+49300000001"}],"revenue":0,"title":"Acme"}}`)
	}, `{"result":{"id":"42"}}`)
	client := crm.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "token").Core())
	extra := b24.Params{"title": "Override", "UF_CRM_123": json.Number("9007199254740993")}
	original := maps.Clone(extra)
	id, err := client.CompanyAdd(context.Background(), crm.CompanyAddParams{
		Title:        b24test.Ptr("Acme"),
		AssignedByID: b24test.Ptr(b24.ID(9007199254740993)),
		Revenue:      b24test.Ptr(0.0),
		Phone:        []crm.FieldValueInput{{ValueTypeID: "WORK", Value: "+49300000001"}},
		Extra:        extra,
	})
	if err != nil || id != 42 {
		t.Errorf("CompanyAdd = %d, %v, want 42", id, err)
	}
	if !reflect.DeepEqual(extra, original) {
		t.Errorf("CompanyAdd mutated Extra to %v, want %v", extra, original)
	}
}

func TestCompanyUpdate(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.company.update", `{"fields":{"comments":"","contactsId":[],"email":[],"logo":null,"opened":false,"revenue":0},"id":42}`)
	}, `{"result":{"result":true}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	updated, err := client.CompanyUpdate(context.Background(), crm.CompanyUpdateParams{
		ID: 42,
		Fields: crm.CompanyFields{
			Comments:   b24test.Ptr(""),
			ContactsID: []b24.ID{},
			Email:      []crm.FieldValueInput{},
			Opened:     b24test.Ptr(false),
			Revenue:    b24test.Ptr(0.0),
			Extra:      b24.Params{"logo": nil, "revenue": 100},
		},
	})
	if err != nil || !updated {
		t.Errorf("CompanyUpdate = %v, %v, want true", updated, err)
	}
}

func TestCompanyListDistinguishesOmittedFieldsFromZeroValues(t *testing.T) {
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/1/tok/crm.company.list", `{}`)
	}, `{"result":{"items":[{"id":1},{"id":2,"revenue":0,"opened":false,"contactsId":[]}]}}`)
	client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
	rows, err := client.CompanyList(context.Background(), crm.CompanyListParams{})
	if err != nil || len(rows) != 2 {
		t.Fatalf("CompanyList = %+v, %v; want two companies", rows, err)
	}
	if c := rows[0]; c.Revenue != nil || c.Opened != nil || c.ContactsID != nil {
		t.Errorf("omitted fields should be nil: %+v", c)
	}
	if c := rows[1]; c.Revenue == nil || *c.Revenue != 0 || c.Opened == nil || *c.Opened || c.ContactsID == nil || len(c.ContactsID) != 0 {
		t.Errorf("expected explicit zero, false and empty contacts: %+v", c)
	}
}
