package user_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/b24test"
	"github.com/bitrix24/b24gosdk/user"
)

func TestProfile(t *testing.T) {
	portal := b24test.NewPortal(t).On("profile",
		b24test.Result(json.RawMessage(`{"ID":"52","ADMIN":true,"NAME":"Ada","TIME_ZONE":null}`)),
		b24test.Result([]any{}),
	)
	client := user.New(portal.Client().Core())
	ctx := context.Background()

	profile, err := client.Profile(ctx)
	if err != nil || profile == nil || profile.ID != 52 || !profile.Admin || profile.Name != "Ada" || profile.TimeZone != nil {
		t.Fatalf("Profile = %+v, %v", profile, err)
	}
	profile, err = client.Profile(ctx)
	if err != nil || profile != nil {
		t.Fatalf("inactive Profile = %+v, %v", profile, err)
	}
	for _, request := range portal.CallsTo("profile") {
		if got := string(request.Body); got != "{}" {
			t.Errorf("profile sent %q, want empty object", got)
		}
	}
}

func TestCurrent(t *testing.T) {
	portal := b24test.NewPortal(t).On("user.current", b24test.Result(json.RawMessage(
		`{"ID":"52","ACTIVE":false,"UF_DEPARTMENT":["8",9],"UF_USR_TAG":"engineer"}`,
	)))
	client := user.New(portal.Client().Core())

	current, err := client.Current(context.Background())
	if err != nil || current == nil {
		t.Fatalf("Current = %+v, %v", current, err)
	}
	if current.ID != 52 || current.Active == nil || *current.Active || !reflect.DeepEqual(current.DepartmentIDs, []b24.ID{8, 9}) {
		t.Fatalf("Current fields = %+v", current)
	}
	tag, ok := b24.Unwrap(current.Raw, "UF_USR_TAG")
	if !ok || string(tag) != `"engineer"` {
		t.Errorf("Current custom field = %s, %v", tag, ok)
	}
}

func TestGet(t *testing.T) {
	portal := b24test.NewPortal(t).On("user.get",
		b24test.ListResult([]json.RawMessage{json.RawMessage(`{"ID":"52","NAME":"Ada","UF_USR_TAG":1}`)},
			b24test.Ptr(50), b24test.Ptr(51)),
		b24test.ListResult([]any{}, nil, nil),
		b24test.ListResult([]json.RawMessage{json.RawMessage(`{"ID":"52"}`)}, nil, b24test.Ptr(0)),
	)
	client := user.New(b24.NewOAuthClient(portal.URL(), "test-token").Core())
	params := user.GetParams{
		Filter:      b24.Params{"ACTIVE": false, "ID": b24.ID(9007199254740993)},
		Select:      []string{"ID", "NAME", "UF_USR_TAG"},
		Sort:        "LAST_NAME",
		Order:       "DESC",
		AdminMode:   b24test.Ptr(false),
		ImageResize: "small",
		Start:       b24test.Ptr(0),
	}
	ctx := context.Background()
	page, err := client.Get(ctx, params)
	if err != nil || page == nil || len(page.Users) != 1 {
		t.Fatalf("Get = %+v, %v", page, err)
	}
	if page.Users[0].ID != 52 || page.Users[0].Active != nil || page.Next == nil || *page.Next != 50 || page.Total == nil || *page.Total != 51 {
		t.Fatalf("Get fields = %+v, first user = %+v", page, page.Users[0])
	}
	if tag, ok := b24.Unwrap(page.Users[0].Raw, "UF_USR_TAG"); !ok || string(tag) != "1" {
		t.Errorf("Get custom field = %s, %v", tag, ok)
	}
	request := portal.CallsTo("user.get")[0]
	want := map[string]any{
		"filter":       map[string]any{"ACTIVE": false, "ID": json.Number("9007199254740993")},
		"select":       []any{"ID", "NAME", "UF_USR_TAG"},
		"sort":         "LAST_NAME",
		"order":        "DESC",
		"ADMIN_MODE":   false,
		"IMAGE_RESIZE": "small",
		"start":        json.Number("0"),
		"auth":         "test-token",
	}
	var actual map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(request.Body)))
	decoder.UseNumber()
	if err := decoder.Decode(&actual); err != nil || !reflect.DeepEqual(actual, want) {
		t.Errorf("Get request = %#v, %v; want %#v", actual, err, want)
	}
	if len(params.Filter) != 2 {
		t.Errorf("Get modified the caller's filter: %v", params.Filter)
	}

	page, err = client.Get(ctx, user.GetParams{})
	if err != nil || page == nil || page.Users == nil || len(page.Users) != 0 || page.Next != nil || page.Total != nil {
		t.Fatalf("empty Get = %+v, %v", page, err)
	}
	if got := portal.CallsTo("user.get")[1].Params; !reflect.DeepEqual(got, map[string]any{"auth": "test-token"}) {
		t.Errorf("zero GetParams sent %#v, want auth only", got)
	}

	page, err = client.Get(ctx, user.GetParams{Start: b24test.Ptr(-1)})
	if err != nil || page == nil || page.Total == nil || *page.Total != 0 {
		t.Fatalf("Get without count = %+v, %v", page, err)
	}
	if got := portal.CallsTo("user.get")[2].Params["start"]; got != float64(-1) {
		t.Errorf("Get without count sent start %#v, want -1", got)
	}
}

func TestUserErrors(t *testing.T) {
	portal := b24test.NewPortal(t).
		OnError("user.current", "ACCESS_DENIED", "denied").
		On("user.get", b24test.Result([]any{nil})).
		On("profile", b24test.Result([]int{1}))
	client := user.New(portal.Client().Core())
	ctx := context.Background()

	if _, err := client.Current(ctx); !errors.Is(err, b24.ErrAccessDenied) {
		t.Errorf("Current error = %v, want ErrAccessDenied", err)
	}
	if _, err := client.Get(ctx, user.GetParams{}); err == nil {
		t.Error("Get accepted a null user")
	}
	if _, err := client.Profile(ctx); err == nil {
		t.Error("Profile accepted a non-empty array")
	}
	url := strings.Replace(portal.URL(), "/rest/", "/rest/api/", 1)
	v3 := user.New(b24.NewClient(url).Core())
	if _, err := v3.Profile(ctx); err == nil || len(portal.Calls()) != 3 {
		t.Errorf("Profile used a REST 3.0 client: err = %v, calls = %d", err, len(portal.Calls()))
	}

	if _, err := v3.Admin(ctx); err == nil || len(portal.Calls()) != 3 {
		t.Errorf("Admin used a REST 3.0 client: err = %v, calls = %d", err, len(portal.Calls()))
	}
	if _, err := v3.Fields(ctx); err == nil || len(portal.Calls()) != 3 {
		t.Errorf("Fields used a REST 3.0 client: err = %v, calls = %d", err, len(portal.Calls()))
	}

	var uninitialized *user.Client
	if _, err := uninitialized.Current(ctx); err == nil {
		t.Error("Current accepted a nil client")
	}
}

func TestAdminAndFields(t *testing.T) {
	ctx := context.Background()
	p := b24test.NewPortal(t).
		On("user.admin", b24test.Result(false), b24test.Result(true), b24test.Result(nil), b24test.Result("true")).
		On("user.fields",
			b24test.Result(map[string]string{"NAME": "Имя", "UF_USR_42": "Office", "EMPTY": ""}),
			b24test.Result([]string{}),
			b24test.Result(map[string]any{"NAME": nil}),
		)
	c := user.New(p.Client().Core())
	for _, want := range []bool{false, true} {
		if got, err := c.Admin(ctx); err != nil || got != want {
			t.Fatalf("Admin = %v, %v, want %v", got, err, want)
		}
	}
	for _, bad := range []string{"null", "string"} {
		if _, err := c.Admin(ctx); err == nil {
			t.Errorf("Admin accepted %s", bad)
		}
	}
	if got, err := c.Fields(ctx); err != nil || got["NAME"] != "Имя" || got["UF_USR_42"] != "Office" || len(got) != 3 {
		t.Fatalf("Fields = %v, %v", got, err)
	}
	if _, err := c.Fields(ctx); err == nil {
		t.Error("Fields accepted an array")
	}
	if _, err := c.Fields(ctx); err == nil {
		t.Error("Fields accepted a null label")
	}
	for _, method := range []string{"user.admin", "user.fields"} {
		for _, req := range p.CallsTo(method) {
			if string(req.Body) != "{}" {
				t.Errorf("%s body = %s", method, req.Body)
			}
		}
	}
}
