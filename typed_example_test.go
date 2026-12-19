package b24gosdk_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"path"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/crm"
	"github.com/bitrix24/b24gosdk/tasks"
)

// Show only the method and updated fields, never the webhook URL.
func updateServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Fields json.RawMessage `json:"fields"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		fmt.Println(path.Base(r.URL.Path), string(request.Fields))
		fmt.Fprint(w, `{"result":{"result":true}}`)
	}))
}

// Share a REST 3.0 client across CRM updates. Nil fields stay unchanged.
func ExampleClient_Core_crmUpdates() {
	server := updateServer()
	defer server.Close()
	client := crm.New(b24.NewClient(server.URL + "/rest/api/1/example/").Core())
	ctx := context.Background()

	// Turn off shared access without replacing the contact's name or phone.
	opened := false
	ok, err := client.ContactUpdate(ctx, crm.ContactUpdateParams{
		ID:     42,
		Fields: crm.ContactFields{Opened: &opened},
	})
	if err != nil || !ok {
		log.Fatalf("contact update: ok=%t, err=%v", ok, err)
	}

	// Set revenue to zero without changing the company's currency.
	revenue := 0.0
	ok, err = client.CompanyUpdate(ctx, crm.CompanyUpdateParams{
		ID:     17,
		Fields: crm.CompanyFields{Revenue: &revenue},
	})
	if err != nil || !ok {
		log.Fatalf("company update: ok=%t, err=%v", ok, err)
	}
	// Output:
	// crm.contact.update {"opened":false}
	// crm.company.update {"revenue":0}
}

// Clear a task's deadline while keeping its title and responsible user.
func ExampleClient_Core_taskUpdate() {
	server := updateServer()
	defer server.Close()
	client := tasks.New(b24.NewClient(server.URL + "/rest/api/1/example/").Core())

	ok, err := client.Update(context.Background(), tasks.UpdateParams{
		ID:     81,
		Fields: tasks.TaskFields{Extra: b24.Params{"deadline": nil}},
	})
	if err != nil || !ok {
		log.Fatalf("task update: ok=%t, err=%v", ok, err)
	}
	// Output:
	// tasks.task.update {"deadline":null}
}
