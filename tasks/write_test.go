package tasks_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/tasks"
)

func TestAdd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkRequest(t, r, "/rest/api/tasks.task.add",
			`{"auth":"test-token","fields":{"title":"Collect feedback","creatorId":29,"responsibleId":42,"requireResult":false,"crmItemIds":["D_17"],"estimatedTime":0}}`)
		io.WriteString(w, `{"result":{"item":{"id":"81","title":"Collect feedback","requireResult":false}}}`)
	}))
	t.Cleanup(srv.Close)

	requireResult := false
	extra := b24.Params{"title": "Extra title", "estimatedTime": 0}
	client := tasks.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "test-token").Core())
	task, err := client.Add(context.Background(), tasks.AddParams{
		Title:         "Collect feedback",
		CreatorID:     29,
		ResponsibleID: 42,
		Fields: tasks.TaskFields{
			RequireResult: &requireResult,
			CRMItemIDs:    []string{"D_17"},
			Extra:         extra,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if task.ID != 81 || task.Title != "Collect feedback" {
		t.Fatalf("task = %+v", task)
	}
	if raw, ok := b24.Unwrap(task.Raw, "requireResult"); !ok || string(raw) != "false" {
		t.Fatalf("requireResult = %s, present = %v", raw, ok)
	}
	if len(extra) != 2 || extra["title"] != "Extra title" || extra["estimatedTime"] != 0 {
		t.Fatalf("caller fields mutated: %+v", extra)
	}
}

func TestAddRejectsUnsetOrNegativeID(t *testing.T) {
	for _, item := range []string{`{}`, `{"id":null}`, `{"id":""}`, `{"id":0}`, `{"id":"-1"}`} {
		t.Run(item, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, `{"result":{"item":`+item+`}}`)
			}))
			t.Cleanup(srv.Close)

			client := tasks.New(b24.NewClient(srv.URL + "/rest/api/").Core())
			task, err := client.Add(context.Background(), tasks.AddParams{Title: "New task", CreatorID: 1, ResponsibleID: 2})
			if task != nil || err == nil || !strings.Contains(err.Error(), "result.item.id") {
				t.Fatalf("Add = %v, %v, want positive ID error", task, err)
			}
		})
	}
}

func TestUpdateTypedFieldsOverrideExtra(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkRequest(t, r, "/rest/api/tasks.task.update",
			`{"auth":"test-token","id":81,"fields":{"title":"Reassigned","responsibleId":42,"parentId":null,"status":"pending"}}`)
		io.WriteString(w, `{"result":{"result":true}}`)
	}))
	t.Cleanup(srv.Close)

	title, responsible := "Reassigned", b24.ID(42)
	extra := b24.Params{"title": "Old", "responsibleId": 29, "parentId": nil, "status": "pending"}
	client := tasks.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "test-token").Core())
	updated, err := client.Update(context.Background(), tasks.UpdateParams{
		ID: 81, Title: &title, ResponsibleID: &responsible,
		Fields: tasks.TaskFields{Extra: extra},
	})
	if err != nil || !updated {
		t.Fatalf("Update = %v, %v", updated, err)
	}
	if extra["title"] != "Old" || extra["responsibleId"] != 29 {
		t.Fatalf("caller fields mutated: %+v", extra)
	}
}

func TestUpdateSendsExplicitValues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkRequest(t, r, "/rest/api/1/hook/tasks.task.update",
			`{"id":81,"fields":{"description":"","deadline":null,"groupId":0,"needsControl":false,"crmItemIds":[]}}`)
		io.WriteString(w, `{"result":{"result":true}}`)
	}))
	t.Cleanup(srv.Close)

	description := ""
	groupID := b24.ID(0)
	needsControl := false
	client := tasks.New(b24.NewClient(srv.URL + "/rest/api/1/hook/").Core())
	updated, err := client.Update(context.Background(), tasks.UpdateParams{
		ID: 81,
		Fields: tasks.TaskFields{
			Description:  &description,
			GroupID:      &groupID,
			NeedsControl: &needsControl,
			CRMItemIDs:   []string{},
			Extra:        b24.Params{"deadline": nil, "needsControl": true},
		},
	})
	if err != nil || !updated {
		t.Fatalf("Update = %v, %v", updated, err)
	}
}

func TestUpdateDecodesOnlyNestedBooleans(t *testing.T) {
	tests := []struct {
		name string
		body string
		ok   bool
	}{
		{"false", `{"result":{"result":false}}`, true},
		{"missing", `{"result":{}}`, false},
		{"null", `{"result":{"result":null}}`, false},
		{"string", `{"result":{"result":"true"}}`, false},
		{"flat", `{"result":true}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, tt.body)
			}))
			t.Cleanup(srv.Close)

			client := tasks.New(b24.NewClient(srv.URL + "/rest/api/").Core())
			updated, err := client.Update(context.Background(), tasks.UpdateParams{ID: 81})
			if updated || (err == nil) != tt.ok {
				t.Fatalf("Update = %v, %v, valid response = %v", updated, err, tt.ok)
			}
			if err != nil && !strings.Contains(err.Error(), "result.result") {
				t.Fatalf("Update error = %v, want invalid result.result", err)
			}
		})
	}
}

func TestWritesDoNotRetryAmbiguousFailure(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)

	client := tasks.New(b24.NewClient(srv.URL+"/rest/api/", b24.WithRetry(b24.RetryConfig{
		MaxAttempts: 2,
		BaseDelay:   time.Millisecond,
	})).Core())
	_, err := client.Add(context.Background(), tasks.AddParams{Title: "Collect feedback", CreatorID: 29, ResponsibleID: 42})
	if err == nil || calls.Load() != 1 {
		t.Fatalf("Add error = %v after %d attempts, want error after one", err, calls.Load())
	}
	calls.Store(0)
	_, err = client.Delete(context.Background(), 81)
	if err == nil || calls.Load() != 1 {
		t.Fatalf("Delete error = %v after %d attempts, want error after one", err, calls.Load())
	}
}

func TestDelete(t *testing.T) {
	for _, tc := range []struct {
		response      string
		want, wantErr bool
	}{
		{`{"result":{"result":true}}`, true, false},
		{`{"result":{"result":false}}`, false, false},
		{`{"result":{}}`, false, true},
		{`{"result":{"result":null}}`, false, true},
		{`{"result":true}`, false, true},
	} {
		t.Run(tc.response, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				checkRequest(t, r, "/rest/api/1/tok/tasks.task.delete", `{"id":81}`)
				io.WriteString(w, tc.response)
			}))
			defer srv.Close()
			c := tasks.New(b24.NewClient(srv.URL + "/rest/api/1/tok/").Core())
			if got, err := c.Delete(context.Background(), 81); got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("Delete = %v, %v", got, err)
			}
		})
	}
}

func TestDeleteRequiresREST3(t *testing.T) {
	for _, c := range []*tasks.Client{nil, tasks.New(nil), tasks.New(b24.NewClient("https://example.invalid/rest/").Core())} {
		if _, err := c.Delete(context.Background(), 81); err == nil || !strings.Contains(err.Error(), "REST 3.0") {
			t.Fatalf("Delete error = %v", err)
		}
	}
}
