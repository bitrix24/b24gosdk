package crm_test

import (
	"context"
	"net/http"
	"testing"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/crm"
)

func TestFieldListMethods(t *testing.T) {
	for _, tc := range []struct {
		method string
		list   func(*crm.Client, context.Context, crm.FieldListParams, ...b24.CallOption) ([]crm.Field, error)
	}{
		{"crm.deal.field.list", (*crm.Client).DealFieldList},
		{"crm.lead.field.list", (*crm.Client).LeadFieldList},
		{"crm.contact.field.list", (*crm.Client).ContactFieldList},
		{"crm.company.field.list", (*crm.Client).CompanyFieldList},
	} {
		t.Run(tc.method, func(t *testing.T) {
			srv := crmServer(t, func(r *http.Request) {
				checkCRMRequest(t, r, "/rest/api/1/tok/"+tc.method, `{"select":["name","editable"]}`)
			}, `{"result":{"items":[{"name":"id","editable":false},{"name":"UF_CRM_42","editable":true}]}}`)
			c := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
			params := crm.FieldListParams{Select: []string{"name", "editable"}}
			fields, err := tc.list(c, context.Background(), params)
			if err != nil || len(fields) != 2 || fields[0].Name != "id" ||
				fields[0].Editable == nil || *fields[0].Editable || fields[0].Sortable != nil ||
				fields[1].Name != "UF_CRM_42" || fields[1].Editable == nil || !*fields[1].Editable {
				t.Fatalf("fields = %+v, %v", fields, err)
			}
			for _, bad := range []*crm.Client{nil, crm.New(nil), crm.New(b24.NewClient(srv.URL + "/rest/1/tok/").Core())} {
				if _, err := tc.list(bad, context.Background(), params); err == nil {
					t.Error("accepted client without REST 3.0")
				}
			}
		})
	}
}

func TestFieldMetadata(t *testing.T) {
	const item = `{"name":"title","type":"string","elementType":null,"multiple":false,"title":"Название","description":null,"validationRules":[{"name":"Length","parameters":{"max":255}},{"name":"NotEmpty","parameters":[]}],"requiredGroups":["add"],"filterable":true,"sortable":true,"editable":true,"extra":"data"}`
	srv := crmServer(t, func(r *http.Request) {
		checkCRMRequest(t, r, "/rest/api/crm.deal.field.list", `{"auth":"token"}`)
	}, `{"result":{"items":[`+item+`]}}`)
	c := crm.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "token").Core())
	fields, err := c.DealFieldList(context.Background(), crm.FieldListParams{})
	if err != nil || len(fields) != 1 {
		t.Fatalf("fields = %+v, %v", fields, err)
	}
	f := fields[0]
	if f.Type != "string" || f.Title == nil || *f.Title != "Название" || f.Multiple == nil || *f.Multiple ||
		f.Description != nil || f.ElementType != nil || string(f.Raw) != item {
		t.Errorf("field = %+v", f)
	}
	if len(f.ValidationRules) != 2 || f.ValidationRules[0].Name != "Length" ||
		string(f.ValidationRules[0].Parameters) != `{"max":255}` ||
		string(f.ValidationRules[1].Parameters) != "[]" ||
		len(f.RequiredGroups) != 1 || f.RequiredGroups[0] != "add" {
		t.Errorf("rules = %+v, groups = %v", f.ValidationRules, f.RequiredGroups)
	}
}

func TestFieldListInvalidResponse(t *testing.T) {
	for _, response := range []string{`{"result":{}}`, `{"result":{"items":null}}`, `{"result":{"items":[null]}}`, `{"result":{"items":[[]]}}`, `{"result":{"items":[{"editable":"Y"}]}}`} {
		srv := crmServer(t, func(r *http.Request) {
			checkCRMRequest(t, r, "/rest/api/1/tok/crm.contact.field.list", `{"select":[]}`)
		}, response)
		c := crm.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
		if _, err := c.ContactFieldList(context.Background(), crm.FieldListParams{Select: []string{}}); err == nil {
			t.Errorf("accepted %s", response)
		}
	}
}
