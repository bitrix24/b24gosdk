package crm_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/crm"
)

func TestCRMDelete(t *testing.T) {
	for method, call := range map[string]func(*crm.Client, context.Context, b24.ID, ...b24.CallOption) (bool, error){
		"crm.deal.delete":    (*crm.Client).DealDelete,
		"crm.company.delete": (*crm.Client).CompanyDelete,
		"crm.contact.delete": (*crm.Client).ContactDelete,
		"crm.lead.delete":    (*crm.Client).LeadDelete,
	} {
		t.Run(method, func(t *testing.T) {
			srv := crmServer(t, func(r *http.Request) {
				checkCRMRequest(t, r, "/rest/api/1/hook/"+method, `{"id":42}`)
			}, `{"result":{"result":true}}`)
			client := crm.New(b24.NewClient(srv.URL + "/rest/api/1/hook/").Core())
			if ok, err := call(client, context.Background(), 42); err != nil || !ok {
				t.Fatalf("delete = %v, %v", ok, err)
			}
			for _, invalid := range []*crm.Client{nil, crm.New(nil), crm.New(b24.NewClient(srv.URL + "/rest/1/hook/").Core())} {
				if ok, err := call(invalid, context.Background(), 42); err == nil || ok {
					t.Fatalf("invalid client delete = %v, %v", ok, err)
				}
			}
		})
	}
}

func TestCRMDeleteRequiresNestedBool(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`{"result":{"result":false}}`, true},
		{`{"result":{"result":false,"RESULT":true}}`, true},
		{`{"result":{"RESULT":true}}`, false},
		{`{"result":true}`, false},
		{`{"result":{"result":null}}`, false},
		{`{"result":{"result":"true"}}`, false},
	} {
		srv := crmServer(t, func(*http.Request) {}, tc.body)
		client := crm.New(b24.NewClient(srv.URL + "/rest/api/").Core())
		ok, err := client.ContactDelete(context.Background(), 42)
		if ok || (err == nil) != tc.valid {
			t.Errorf("response %s: delete = %v, %v", tc.body, ok, err)
		}
	}
}

func TestCRMDeleteDoesNotRetryAmbiguousFailure(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)
	client := crm.New(b24.NewClient(srv.URL+"/rest/api/", b24.WithRetry(b24.RetryConfig{MaxAttempts: 2, BaseDelay: time.Millisecond})).Core())
	ok, err := client.DealDelete(context.Background(), 42)
	if ok || err == nil || attempts.Load() != 1 {
		t.Fatalf("delete = %v, %v after %d attempts", ok, err, attempts.Load())
	}
}
