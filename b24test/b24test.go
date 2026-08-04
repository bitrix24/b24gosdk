// Package b24test builds Bitrix24 wire fixtures and fake portals, so code that
// uses this SDK can be tested without a network and without a real portal.
//
// # Why fixtures rather than a mock client
//
// The interesting failures of a REST integration are on the WIRE: an identifier
// that arrives as a quoted number, a list wrapped in a key you did not expect, a
// rate-limit error that comes back with HTTP 503 and a body, a batch where one
// sub-command failed inside an HTTP 200. A hand-written mock of the SDK's own
// types cannot reproduce any of that — it reproduces your assumptions. These
// fixtures emit the bytes the portal really sends, and the fake portal serves
// them through the same decode path production uses.
//
//	srv := b24test.NewPortal(t)
//	srv.On("crm.deal.get", b24test.Result(map[string]any{"ID": "42"}))
//
//	client := srv.Client()
//	// ... drive the code under test with client, then:
//	if got := srv.Calls()[0].Method; got != "crm.deal.get" {
//		t.Errorf("called %s", got)
//	}
package b24test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// Result renders a successful envelope: {"result": …}.
//
// v is marshalled as-is, so pass the shape the method really answers with — a
// bare id for crm.deal.add, an object for crm.deal.get, an array for the plain
// list methods.
func Result(v any) []byte {
	return envelope(v, nil, nil, nil)
}

// ListResult renders a list envelope: the rows plus the `next` and `total` the
// server sends alongside them.
//
// next is the offset of the following page; pass nil for the last page. The
// ABSENCE of next is what ends a walk — next:0 is a legitimate first offset, so
// a zero here means "page one follows", not "the list is over".
func ListResult(rows any, next *int, total *int) []byte {
	return envelope(rows, next, total, nil)
}

// WrappedListResult renders a list that the method hides under a key, the way
// crm.item.list answers {"items": […]} and tasks.task.list answers
// {"tasks": […]}.
func WrappedListResult(key string, rows any, next *int, total *int) []byte {
	return envelope(map[string]any{key: rows}, next, total, nil)
}

// ErrorBody renders an error body.
//
// Pair it with the status the portal really uses — see StatusFor, and prefer
// Portal.OnError, which picks the status for you. A fixture that returns
// QUERY_LIMIT_EXCEEDED with HTTP 200 tests a portal that does not exist.
func ErrorBody(code, description string) []byte {
	b, _ := json.Marshal(struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}{code, description})
	return b
}

// StatusFor reports the HTTP status Bitrix24 sends an error code with.
//
// The codes that matter are not 400s: a rate-limit error arrives as 503 and an
// expired token as 401, which is exactly why an SDK that reads the body only on
// 2xx never sees them.
func StatusFor(code string) int {
	switch code {
	case "QUERY_LIMIT_EXCEEDED", "OVERLOAD_LIMIT":
		return 503
	case "OPERATION_TIME_LIMIT":
		return 429
	case "expired_token", "invalid_token", "NO_AUTH_FOUND", "insufficient_scope":
		return 401
	case "ACCESS_DENIED", "INVALID_CREDENTIALS":
		return 403
	case "PAYMENT_REQUIRED":
		return 402
	default:
		return 400
	}
}

// BatchResult renders a batch envelope.
//
// results and failures are keyed by command id; next and total may be nil.
//
// It reproduces a detail that breaks naive decoders: PHP renders an EMPTY map as
// [] and a populated one as {}, and both appear in one envelope — the
// documentation's own success example shows "result_error": [] beside
// "result_total": {…}.
func BatchResult(results map[string]any, failures map[string]string, next, total map[string]int) []byte {
	sections := map[string]string{
		"result":       phpMap(anyMap(results)),
		"result_error": phpMap(errorMap(failures)),
		"result_next":  phpMap(intMap(next)),
		"result_total": phpMap(intMap(total)),
	}
	inner := "{" +
		`"result":` + sections["result"] + "," +
		`"result_error":` + sections["result_error"] + "," +
		`"result_next":` + sections["result_next"] + "," +
		`"result_total":` + sections["result_total"] +
		"}"
	return []byte(`{"result":` + inner + `}`)
}

// InstallForm builds the body of an ONAPPINSTALL event.
//
// Bitrix24 sends events as application/x-www-form-urlencoded with bracket keys
// (auth[access_token]), NOT as JSON — a fixture written as JSON tests a delivery
// format the portal does not use.
//
// The install is the only moment the tokens arrive, so they are here.
func InstallForm(auth AuthFixture) url.Values {
	v := url.Values{}
	v.Set("event", "ONAPPINSTALL")
	v.Set("ts", "1466439714")
	v.Set("data[VERSION]", "1")
	v.Set("data[LANGUAGE_ID]", "ru")
	auth.into(v, "auth")
	return v
}

// UninstallForm builds the body of an ONAPPUNINSTALL event.
func UninstallForm(auth AuthFixture) url.Values {
	v := url.Values{}
	v.Set("event", "ONAPPUNINSTALL")
	v.Set("ts", "1466439714")
	v.Set("data[CLEAN]", "0")
	auth.into(v, "auth")
	return v
}

// AppPageForm builds the POST body Bitrix24 sends to an application page.
//
// It is not the same shape as an event: the page gets AUTH_ID/REFRESH_ID rather
// than an auth[…] block, plus the placement it was opened from.
func AppPageForm(auth AuthFixture) url.Values {
	v := url.Values{}
	v.Set("DOMAIN", auth.Domain)
	v.Set("PROTOCOL", "1")
	v.Set("LANG", "ru")
	v.Set("APP_SID", "e4c4e0e0c9b0e0e0c9b0e0e0c9b0e0e0")
	v.Set("AUTH_ID", auth.AccessToken)
	v.Set("REFRESH_ID", auth.RefreshToken)
	v.Set("AUTH_EXPIRES", "3600")
	v.Set("member_id", auth.MemberID)
	v.Set("status", "L")
	v.Set("PLACEMENT", "DEFAULT")
	v.Set("PLACEMENT_OPTIONS", `{"ID":"42"}`)
	if auth.ApplicationToken != "" {
		v.Set("APPLICATION_TOKEN", auth.ApplicationToken)
	}
	return v
}

// AuthFixture is the authorization block an event or an application page
// carries. The zero value is filled in with usable placeholders by Fill.
type AuthFixture struct {
	AccessToken      string
	RefreshToken     string
	ExpiresIn        int
	Scope            string
	Domain           string
	ServerEndpoint   string
	ClientEndpoint   string
	MemberID         string
	UserID           string
	ApplicationToken string
	Status           string
}

// Fill returns a copy with every empty field replaced by a placeholder, so a
// test states only what it cares about.
//
// The values are the documentation's own examples, never anything from a real
// portal: a fixture is committed to a repository, and a real token in one is a
// leaked credential.
func (a AuthFixture) Fill() AuthFixture {
	set := func(dst *string, v string) {
		if *dst == "" {
			*dst = v
		}
	}
	set(&a.AccessToken, "s6p6eclrvim6da22ft9ch94ekreb52lv")
	set(&a.RefreshToken, "4s386p3q0tr8dy89xvmt96234v3dljg8")
	set(&a.Scope, "crm,user")
	set(&a.Domain, "portal.bitrix24.ru")
	set(&a.ServerEndpoint, "https://oauth.bitrix.info/rest/")
	set(&a.ClientEndpoint, "https://"+a.Domain+"/rest/")
	set(&a.MemberID, "a223c6b3710f85df22e9377d6c4f7553")
	set(&a.UserID, "1")
	set(&a.ApplicationToken, "51856fefc120afa4b628cc82d3935cce")
	set(&a.Status, "L")
	if a.ExpiresIn == 0 {
		a.ExpiresIn = 3600
	}
	return a
}

func (a AuthFixture) into(v url.Values, prefix string) {
	a = a.Fill()
	p := func(k string) string { return prefix + "[" + k + "]" }
	v.Set(p("access_token"), a.AccessToken)
	v.Set(p("refresh_token"), a.RefreshToken)
	v.Set(p("expires_in"), strconv.Itoa(a.ExpiresIn))
	v.Set(p("expires"), "1466443314")
	v.Set(p("scope"), a.Scope)
	v.Set(p("domain"), a.Domain)
	v.Set(p("server_endpoint"), a.ServerEndpoint)
	v.Set(p("client_endpoint"), a.ClientEndpoint)
	v.Set(p("member_id"), a.MemberID)
	v.Set(p("user_id"), a.UserID)
	v.Set(p("application_token"), a.ApplicationToken)
	v.Set(p("status"), a.Status)
}

func envelope(result any, next, total *int, timing any) []byte {
	var sb []byte
	sb = append(sb, '{')
	raw, err := json.Marshal(result)
	if err != nil {
		raw = []byte(`null`)
	}
	sb = append(sb, `"result":`...)
	sb = append(sb, raw...)
	if next != nil {
		sb = append(sb, `,"next":`...)
		sb = append(sb, strconv.Itoa(*next)...)
	}
	if total != nil {
		sb = append(sb, `,"total":`...)
		sb = append(sb, strconv.Itoa(*total)...)
	}
	sb = append(sb, `,"time":{"start":1466439714.1,"finish":1466439714.2,"duration":0.1,"processing":0.05,"operating":0.05}`...)
	sb = append(sb, '}')
	return sb
}

// phpMap renders a map the way PHP does: [] when empty, {…} otherwise.
func phpMap(m map[string]json.RawMessage) string {
	if len(m) == 0 {
		return "[]"
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func anyMap(in map[string]any) map[string]json.RawMessage {
	if in == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(in))
	for k, v := range in {
		b, err := json.Marshal(v)
		if err != nil {
			b = []byte("null")
		}
		out[k] = b
	}
	return out
}

func errorMap(in map[string]string) map[string]json.RawMessage {
	if in == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(in))
	for k, code := range in {
		out[k] = json.RawMessage(fmt.Sprintf(`{"error":%q,"error_description":%q}`, code, code))
	}
	return out
}

func intMap(in map[string]int) map[string]json.RawMessage {
	if in == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(in))
	for k, n := range in {
		out[k] = json.RawMessage(strconv.Itoa(n))
	}
	return out
}

// Ptr is a convenience for the *int parameters of ListResult.
func Ptr[T any](v T) *T { return &v }
