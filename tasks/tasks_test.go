package tasks_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/restv3"
	"github.com/bitrix24/b24gosdk/tasks"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkRequest(t, r, "/rest/api/1/hook/tasks.task.get", `{"id":42,"select":["title","responsible.name"]}`)
		io.WriteString(w, `{"result":{"item":{"title":"Collect feedback","responsible":{"name":"Alex"},"deadline":null}}}`)
	}))
	t.Cleanup(srv.Close)

	client := tasks.New(b24.NewClient(srv.URL + "/rest/api/1/hook/").Core())
	task, err := client.Get(context.Background(), tasks.GetParams{ID: 42, Select: []string{"title", "responsible.name"}})
	if err != nil {
		t.Fatal(err)
	}
	if task.ID != 0 || task.Title != "Collect feedback" || task.Deadline != nil {
		t.Fatalf("task = %+v", task)
	}
	raw, ok := b24.Unwrap(task.Raw, "responsible", "name")
	if !ok || string(raw) != `"Alex"` {
		t.Fatalf("related field = %s, present = %v", raw, ok)
	}
}

func TestListOAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkRequest(t, r, "/rest/api/tasks.task.list",
			`{"auth":"test-token","filter":[["id",">",5]],"order":{"title":"ASC","id":"DESC"},"pagination":{"page":2,"limit":10},"select":["id","title"]}`)
		io.WriteString(w, `{"result":{"items":[{"id":9,"title":"Approve estimate","deadline":"2026-12-25T23:00:00+03:00"},{"id":"8"}]}}`)
	}))
	t.Cleanup(srv.Close)

	client := tasks.New(b24.NewOAuthClient(srv.URL+"/rest/api/", "test-token").Core())
	items, err := client.List(context.Background(), tasks.ListParams{
		Select: []string{"id", "title"},
		Filter: restv3.Filter{[]any{"id", ">", 5}},
		Order: restv3.Order{
			{Field: "title", Direction: restv3.Asc},
			{Field: "id", Direction: restv3.Desc},
		},
		Pagination: &restv3.Pagination{Page: 2, Limit: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != 9 || items[0].Title != "Approve estimate" || items[1].ID != 8 {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Deadline == nil || *items[0].Deadline != "2026-12-25T23:00:00+03:00" || items[1].Deadline != nil {
		t.Fatalf("unexpected deadlines: %+v", items)
	}
}

func TestListExplicitEmptySelection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkRequest(t, r, "/rest/api/tasks.task.list", `{"select":[]}`)
		io.WriteString(w, `{"result":{"items":[{"id":9}]}}`)
	}))
	t.Cleanup(srv.Close)

	client := tasks.New(b24.NewClient(srv.URL + "/rest/api/").Core())
	items, err := client.List(context.Background(), tasks.ListParams{Select: []string{}})
	if err != nil || len(items) != 1 || items[0].ID != 9 {
		t.Fatalf("List = %+v, %v", items, err)
	}
}

func TestListPreservesRetryOptions(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkRequest(t, r, "/rest/api/tasks.task.list", `{}`)
		if attempts.Add(1) <= 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		io.WriteString(w, `{"result":{"items":[]}}`)
	}))
	t.Cleanup(srv.Close)

	client := tasks.New(b24.NewClient(srv.URL+"/rest/api/", b24.WithRetry(b24.RetryConfig{
		MaxAttempts: 2,
		BaseDelay:   time.Millisecond,
	})).Core())
	if _, err := client.List(context.Background(), tasks.ListParams{}); err == nil || attempts.Load() != 1 {
		t.Fatalf("default call error = %v after %d attempts, want error after one", err, attempts.Load())
	}
	items, err := client.List(context.Background(), tasks.ListParams{}, b24.WithIdempotent())
	if err != nil || attempts.Load() != 3 || items == nil || len(items) != 0 {
		t.Fatalf("idempotent call = %v, %v after %d total attempts", items, err, attempts.Load())
	}
}

func TestResponseErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"legacy envelope", `{"result":{"task":{"id":"8"}}}`, "result.item"},
		{"null item", `{"result":{"item":null}}`, "result.item"},
		{"invalid item", `{"result":{"item":{"id":"invalid"}}}`, "decode task"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, tt.body)
			}))
			t.Cleanup(srv.Close)

			client := tasks.New(b24.NewClient(srv.URL + "/rest/api/").Core())
			if _, err := client.Get(context.Background(), tasks.GetParams{ID: 8}); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Get error = %v, want %q", err, tt.want)
			}
		})
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, `{"error":{"code":%q,"message":"method not found"}}`, b24.CodeV3MethodNotFound)
	}))
	t.Cleanup(srv.Close)

	client := tasks.New(b24.NewClient(srv.URL + "/rest/api/").Core())
	if _, err := client.List(context.Background(), tasks.ListParams{}); !errors.Is(err, b24.ErrMethodNotFound) {
		t.Fatalf("List error = %v, want REST method-not-found error", err)
	}
}

func TestRejectsLegacyEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("legacy endpoint was contacted")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	for _, client := range []*tasks.Client{nil, tasks.New(nil), tasks.New(b24.NewClient(srv.URL + "/rest/1/hook-secret/").Core())} {
		if _, err := client.Get(context.Background(), tasks.GetParams{ID: 42}); err == nil ||
			!strings.Contains(err.Error(), "requires a REST 3.0 endpoint") || strings.Contains(err.Error(), "hook-secret") {
			t.Fatalf("Get error = %v, want endpoint error without credentials", err)
		}
	}
}

func checkRequest(t *testing.T, r *http.Request, path, body string) {
	t.Helper()
	if r.Method != http.MethodPost || r.URL.Path != path {
		t.Errorf("request = %s %s, want POST %s", r.Method, r.URL.Path, path)
	}
	var got json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		t.Errorf("decode request: %v", err)
	}
	var actual, expected b24.Params
	if err := json.Unmarshal(got, &actual); err != nil {
		t.Errorf("decode actual body: %v", err)
		return
	}
	if err := json.Unmarshal([]byte(body), &expected); err != nil {
		t.Errorf("decode expected body: %v", err)
		return
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("body = %s, want %s", got, body)
	}
	if wantOrder, ok := b24.Unwrap(json.RawMessage(body), "order"); ok {
		gotOrder, _ := b24.Unwrap(got, "order")
		if string(gotOrder) != string(wantOrder) {
			t.Errorf("order = %s, want %s", gotOrder, wantOrder)
		}
	}
}
