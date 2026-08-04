package b24test_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/b24test"
)

// These tests are the package's own justification: they exercise b24test the way
// a user would — by testing a piece of integration code against it, without a
// network and without a portal. If the fixtures were only plausible rather than
// real, these would pass while production failed.

// findDealTitle is a stand-in for a user's integration code.
func findDealTitle(ctx context.Context, c *b24.Client, id int) (string, error) {
	res, err := c.Core().Call(ctx, "crm.deal.get", map[string]any{"id": id})
	if err != nil {
		return "", err
	}
	var deal struct {
		ID    b24.ID `json:"ID"`
		Title string `json:"TITLE"`
	}
	if err := json.Unmarshal(res.Result, &deal); err != nil {
		return "", err
	}
	return deal.Title, nil
}

func TestPortalServesASingleCall(t *testing.T) {
	p := b24test.NewPortal(t)
	// The portal answers a CRM id as a STRING, which is what it really does.
	p.On("crm.deal.get", b24test.Result(map[string]any{"ID": "42", "TITLE": "Big deal"}))

	title, err := findDealTitle(context.Background(), p.Client(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if title != "Big deal" {
		t.Errorf("title = %q", title)
	}

	calls := p.CallsTo("crm.deal.get")
	if len(calls) != 1 {
		t.Fatalf("%d calls", len(calls))
	}
	if got := calls[0].Params["id"]; got != float64(42) {
		t.Errorf("id sent as %#v", got)
	}
}

// The reason fixtures beat a hand-written mock: the wire shape is the thing that
// breaks. A plain int field would fail here, and no mock of the SDK's types
// would have revealed it.
func TestFixtureReproducesTheStringIDProblem(t *testing.T) {
	p := b24test.NewPortal(t)
	p.On("crm.deal.get", b24test.Result(map[string]any{"ID": "42"}))

	res, err := p.Client().Core().Call(context.Background(), "crm.deal.get", nil)
	if err != nil {
		t.Fatal(err)
	}
	var wrong struct {
		ID int `json:"ID"`
	}
	if err := json.Unmarshal(res.Result, &wrong); err == nil {
		t.Error("an int field decoded a quoted id; the fixture is not realistic")
	}
	var right struct {
		ID b24.ID `json:"ID"`
	}
	if err := json.Unmarshal(res.Result, &right); err != nil || right.ID != 42 {
		t.Errorf("b24.ID failed on the real shape: %v %d", err, right.ID)
	}
}

// A walk over several pages, driven entirely by fixtures.
func TestPortalDrivesPages(t *testing.T) {
	p := b24test.NewPortal(t)
	p.On("crm.deal.list",
		b24test.ListResult([]any{
			map[string]any{"ID": "1"}, map[string]any{"ID": "2"},
		}, b24test.Ptr(50), b24test.Ptr(3)),
		b24test.ListResult([]any{map[string]any{"ID": "3"}}, nil, b24test.Ptr(3)),
	)

	pager, err := p.Client().Core().Pages("crm.deal.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for pager.Next(context.Background()) {
		for _, row := range pager.Rows() {
			var d struct {
				ID string `json:"ID"`
			}
			if err := json.Unmarshal(row, &d); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, d.ID)
		}
	}
	if err := pager.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 {
		t.Fatalf("ids = %v", ids)
	}
	// The second request echoed the cursor the first reply carried.
	calls := p.CallsTo("crm.deal.list")
	if len(calls) != 2 || calls[1].Params["start"] != float64(50) {
		t.Errorf("second call params = %#v", calls[1].Params)
	}
}

// A method that hides its rows under a key, which is why WrappedListResult
// exists.
func TestPortalDrivesWrappedList(t *testing.T) {
	p := b24test.NewPortal(t)
	p.On("crm.item.list", b24test.WrappedListResult("items",
		[]any{map[string]any{"id": 1}, map[string]any{"id": 2}}, nil, nil))

	pager, err := p.Client().Core().Pages("crm.item.list", map[string]any{"entityTypeId": 1})
	if err != nil {
		t.Fatal(err)
	}
	if !pager.Next(context.Background()) {
		t.Fatalf("no page: %v", pager.Err())
	}
	if len(pager.Rows()) != 2 {
		t.Errorf("rows = %d", len(pager.Rows()))
	}
}

// A rate-limit error must arrive as the portal sends it — HTTP 503 with a body —
// or the SDK's classification and retry never see it.
func TestPortalErrorsCarryTheRealStatus(t *testing.T) {
	p := b24test.NewPortal(t)
	p.OnError("crm.deal.list", "QUERY_LIMIT_EXCEEDED", "too many requests")

	_, err := p.Client(b24.WithRetry(b24.RetryConfig{MaxAttempts: 1})).
		Core().Call(context.Background(), "crm.deal.list", nil)

	var apiErr *b24.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %T %v", err, err)
	}
	if apiErr.Code != "QUERY_LIMIT_EXCEEDED" {
		t.Errorf("code = %q — the body was not read", apiErr.Code)
	}
	if apiErr.HTTPStatus != 503 {
		t.Errorf("status = %d, want 503", apiErr.HTTPStatus)
	}
}

// A batch where one command failed inside an HTTP 200 — the shape a mock never
// gets right, and the one that loses data if the caller drops the result.
func TestPortalDrivesBatchWithPartialFailure(t *testing.T) {
	p := b24test.NewPortal(t)
	p.On("batch", b24test.BatchResult(
		map[string]any{"ok": 42},
		map[string]string{"bad": "ERROR_METHOD_NOT_FOUND"},
		nil, nil,
	))

	b := b24.NewBatch()
	_ = b.AddAs("ok", "crm.deal.add", nil)
	_ = b.AddAs("bad", "nope.nope", nil)

	res, err := p.Client().Core().CallBatch(context.Background(), b)

	var be *b24.BatchError
	if !errors.As(err, &be) {
		t.Fatalf("err = %T %v, want *BatchError", err, err)
	}
	if len(be.Failed) != 1 {
		t.Errorf("failed = %v", be.Failed)
	}
	// The success survived alongside the error.
	raw, err := res.Get("ok")
	if err != nil || string(raw) != "42" {
		t.Errorf("ok = %s, %v", raw, err)
	}
}

// The empty sections of a batch envelope are [] and the populated ones {} — both
// in one payload. A fixture that renders {} everywhere would hide a decoder that
// cannot read [].
func TestBatchFixtureUsesPHPEmptyArrays(t *testing.T) {
	body := string(b24test.BatchResult(map[string]any{"a": 1}, nil, nil, nil))
	if !contains(body, `"result_error":[]`) {
		t.Errorf("empty section not rendered as []: %s", body)
	}
	if !contains(body, `"result":{"a":1}`) {
		t.Errorf("populated section not rendered as an object: %s", body)
	}
}

// The install event is form-encoded with bracket keys, and it is the only time
// the tokens arrive.
func TestInstallFixtureFeedsTheRealParser(t *testing.T) {
	auth := b24test.AuthFixture{MemberID: "member-1"}.Fill()
	form := b24test.InstallForm(auth)

	ev, err := b24.ParseOnAppInstallForm(form)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Auth.AccessToken != auth.AccessToken || ev.Auth.RefreshToken != auth.RefreshToken {
		t.Errorf("tokens did not survive: %+v", ev.Auth)
	}
	if ev.Auth.MemberID != "member-1" {
		t.Errorf("member_id = %q", ev.Auth.MemberID)
	}
	if !ev.Auth.VerifyApplicationToken(auth.ApplicationToken) {
		t.Error("application_token did not verify against the fixture's own value")
	}
	if ev.Auth.VerifyApplicationToken("something else") {
		t.Error("verification accepted a wrong token")
	}
}

// The application page gets a different shape from an event, and a client can be
// built straight from it.
func TestAppPageFixtureBuildsAClient(t *testing.T) {
	auth := b24test.AuthFixture{Domain: "portal.bitrix24.ru"}.Fill()

	req, err := b24.ParseAppRequestForm(b24test.AppPageForm(auth))
	if err != nil {
		t.Fatal(err)
	}
	client, err := b24.NewClientFromAppRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := client.Core().BaseURL(); got != "https://portal.bitrix24.ru/rest/" {
		t.Errorf("base URL = %q", got)
	}
}

// Fixtures must never carry a real credential: they get committed.
func TestFixtureCredentialsArePlaceholders(t *testing.T) {
	a := b24test.AuthFixture{}.Fill()
	if a.Domain != "portal.bitrix24.ru" {
		t.Errorf("domain = %q, want the documentation's example", a.Domain)
	}
	if a.AccessToken == "" || a.ApplicationToken == "" {
		t.Error("Fill left a credential empty")
	}
}

func TestStatusForKnownCodes(t *testing.T) {
	for code, want := range map[string]int{
		"QUERY_LIMIT_EXCEEDED": 503,
		"OPERATION_TIME_LIMIT": 429,
		"expired_token":        401,
		"ACCESS_DENIED":        403,
		"WHATEVER":             400,
	} {
		if got := b24test.StatusFor(code); got != want {
			t.Errorf("StatusFor(%s) = %d, want %d", code, got, want)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
