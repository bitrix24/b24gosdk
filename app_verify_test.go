package b24gosdk

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
)

const testClientID = "local.abc123def456"

// authServerStub answers every request the way the authorization server would
// and records where the request went. Nothing leaves the process.
type authServerStub struct {
	mu     sync.Mutex
	status int
	body   string
	// byHost overrides status and body for a host.
	byHost map[string]stubReply
	hosts  []string
	paths  []string
	auths  []string
}

func (s *authServerStub) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(r.Body)
	form, _ := url.ParseQuery(string(raw))
	s.mu.Lock()
	s.hosts = append(s.hosts, r.URL.Host)
	s.paths = append(s.paths, r.URL.Path)
	s.auths = append(s.auths, form.Get("auth"))
	s.mu.Unlock()
	status, body := s.status, s.body
	if reply, ok := s.byHost[r.URL.Host]; ok {
		status, body = reply.status, reply.body
	}
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}, nil
}

type stubReply struct {
	status int
	body   string
}

func (s *authServerStub) client() *http.Client { return &http.Client{Transport: s} }

const appInfoOK = `{"result":{"client_id":"local.abc123def456","scope":"crm,user","expires":"2026-11-27T12:00:00+00:00","user_id":1,
"install":{"installed":true,"version":1,"status":"L","scope":"crm,user","domain":"portal.bitrix24.com",
"uri":"https://portal.bitrix24.com","client_endpoint":"https://portal.bitrix24.com/rest/",
"member_id":"a223c6b3710f85df22e9377d6c4f7553","member_type":"PORTAL"}},"time":{}}`

func parsedAppRequest(t *testing.T, mutate func(url.Values)) *AppRequest {
	t.Helper()
	form := appForm()
	if mutate != nil {
		mutate(form)
	}
	req, err := ParseAppRequestForm(form)
	if err != nil {
		t.Fatalf("ParseAppRequestForm: %v", err)
	}
	return req
}

func TestVerifyAppRequestAccepts(t *testing.T) {
	stub := &authServerStub{body: appInfoOK}
	req := parsedAppRequest(t, nil)

	info, err := VerifyAppRequest(context.Background(), req, testClientID, WithHTTPClient(stub.client()))
	if err != nil {
		t.Fatalf("VerifyAppRequest: %v", err)
	}
	want := AppInfo{
		ClientID:       testClientID,
		Scope:          "crm,user",
		UserID:         "1",
		MemberID:       "a223c6b3710f85df22e9377d6c4f7553",
		Domain:         "portal.bitrix24.com",
		ClientEndpoint: "https://portal.bitrix24.com/rest/",
		Status:         "L",
		Installed:      true,
	}
	if *info != want {
		t.Fatalf("info = %+v, want %+v", *info, want)
	}
	if stub.hosts[0] != "oauth.bitrix24.tech" || stub.paths[0] != "/rest/app.info" {
		t.Fatalf("asked %s%s, want oauth.bitrix24.tech/rest/app.info", stub.hosts[0], stub.paths[0])
	}
	if stub.auths[0] != req.AuthID {
		t.Fatalf("auth = %q, want the request's AUTH_ID", stub.auths[0])
	}
}

// The address of the check never comes from the request: a forged DOMAIN is
// not contacted, and the request is rejected.
func TestVerifyAppRequestRejectsForgedDomain(t *testing.T) {
	for _, domain := range []string{"attacker.example", "169.254.169.254", "10.0.0.5:8443", "portal.bitrix24.com:8443"} {
		t.Run(domain, func(t *testing.T) {
			stub := &authServerStub{body: appInfoOK}
			req := parsedAppRequest(t, func(v url.Values) { v.Set("DOMAIN", domain) })

			_, err := VerifyAppRequest(context.Background(), req, testClientID, WithHTTPClient(stub.client()))
			if !errors.Is(err, ErrAppRequestNotVerified) {
				t.Fatalf("err = %v, want ErrAppRequestNotVerified", err)
			}
			for _, host := range stub.hosts {
				if host != "oauth.bitrix24.tech" {
					t.Fatalf("request went to %q", host)
				}
			}
		})
	}
}

func TestVerifyAppRequestDomainIgnoresCase(t *testing.T) {
	stub := &authServerStub{body: appInfoOK}
	req := parsedAppRequest(t, func(v url.Values) { v.Set("DOMAIN", "Portal.Bitrix24.com") })
	if _, err := VerifyAppRequest(context.Background(), req, testClientID, WithHTTPClient(stub.client())); err != nil {
		t.Fatalf("VerifyAppRequest: %v", err)
	}
}

func TestVerifyAppRequestRejectsMismatch(t *testing.T) {
	cases := map[string]struct {
		clientID string
		mutate   func(url.Values)
		body     string
		reason   string
	}{
		"another application": {clientID: "local.other", reason: "client_id"},
		"victim member_id": {
			clientID: testClientID,
			mutate:   func(v url.Values) { v.Set("member_id", "victim-member-id") },
			reason:   "member_id",
		},
		"server reports neither domain nor endpoint": {
			clientID: testClientID,
			body: strings.NewReplacer(`"domain":"portal.bitrix24.com",`, "",
				`"client_endpoint":"https://portal.bitrix24.com/rest/",`, "").Replace(appInfoOK),
			reason: "no domain",
		},
		"server reports no install": {
			clientID: testClientID,
			body:     `{"result":{"client_id":"local.abc123def456"}}`,
			reason:   "member_id",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := tc.body
			if body == "" {
				body = appInfoOK
			}
			stub := &authServerStub{body: body}
			req := parsedAppRequest(t, tc.mutate)

			_, err := VerifyAppRequest(context.Background(), req, tc.clientID, WithHTTPClient(stub.client()))
			if !errors.Is(err, ErrAppRequestNotVerified) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("err = %v, want ErrAppRequestNotVerified about %s", err, tc.reason)
			}
		})
	}
}

func TestVerifyAppRequestServerError(t *testing.T) {
	stub := &authServerStub{status: http.StatusUnauthorized, body: `{"error":"expired_token","error_description":"The access token provided has expired."}`}
	req := parsedAppRequest(t, nil)

	_, err := VerifyAppRequest(context.Background(), req, testClientID, WithHTTPClient(stub.client()))
	if !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("err = %v, want ErrExpiredToken", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusUnauthorized {
		t.Fatalf("err = %#v, want *APIError with status 401", err)
	}
	if strings.Contains(err.Error(), req.AuthID) {
		t.Fatalf("error text leaks the token: %v", err)
	}
}

func TestVerifyAppRequestBadResponses(t *testing.T) {
	for name, body := range map[string]string{
		"not json":  `<html>`,
		"no result": `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			stub := &authServerStub{body: body}
			_, err := VerifyAppRequest(context.Background(), parsedAppRequest(t, nil), testClientID, WithHTTPClient(stub.client()))
			if err == nil || errors.Is(err, ErrAppRequestNotVerified) {
				t.Fatalf("err = %v, want a response error", err)
			}
		})
	}
}

func TestVerifyAppRequestArguments(t *testing.T) {
	stub := &authServerStub{body: appInfoOK}
	opt := WithHTTPClient(stub.client())
	ctx := context.Background()

	if _, err := VerifyAppRequest(ctx, nil, testClientID, opt); err == nil {
		t.Error("nil request: no error")
	}
	if _, err := VerifyAppRequest(ctx, parsedAppRequest(t, nil), " ", opt); err == nil {
		t.Error("empty client_id: no error")
	}
	if _, err := VerifyAppRequest(ctx, &AppRequest{Domain: "portal.bitrix24.com", MemberID: "m"}, testClientID, opt); err == nil {
		t.Error("empty AUTH_ID: no error")
	}
	if _, err := VerifyAppRequest(ctx, &AppRequest{Domain: "portal.bitrix24.com", AuthID: "t"}, testClientID, opt); err == nil {
		t.Error("empty member_id: no error")
	}
	if len(stub.hosts) != 0 {
		t.Fatalf("invalid arguments still reached the server: %v", stub.hosts)
	}
}

func TestScalarHelpers(t *testing.T) {
	for raw, want := range map[string]string{`"a"`: "a", `12`: "12", `null`: "", `{}`: "", ``: ""} {
		if got := scalarString([]byte(raw)); got != want {
			t.Errorf("scalarString(%s) = %q, want %q", raw, got, want)
		}
	}
	for raw, want := range map[string]bool{`true`: true, `"Y"`: true, `1`: true, `"1"`: true, `false`: false, `"N"`: false, `null`: false} {
		if got := scalarBool([]byte(raw)); got != want {
			t.Errorf("scalarBool(%s) = %v, want %v", raw, got, want)
		}
	}
}

// app.info is documented without install.domain: the host of
// install.client_endpoint stands in for it.
func TestVerifyAppRequestDomainFromClientEndpoint(t *testing.T) {
	stub := &authServerStub{body: strings.Replace(appInfoOK, `"domain":"portal.bitrix24.com",`, "", 1)}
	info, err := VerifyAppRequest(context.Background(), parsedAppRequest(t, nil), testClientID, WithHTTPClient(stub.client()))
	if err != nil {
		t.Fatalf("VerifyAppRequest: %v", err)
	}
	if info.Domain != "portal.bitrix24.com" {
		t.Fatalf("Domain = %q", info.Domain)
	}

	forged := parsedAppRequest(t, func(v url.Values) { v.Set("DOMAIN", "attacker.example") })
	if _, err := VerifyAppRequest(context.Background(), forged, testClientID, WithHTTPClient(stub.client())); !errors.Is(err, ErrAppRequestNotVerified) {
		t.Fatalf("forged DOMAIN: err = %v", err)
	}
}

func TestVerifyAppRequestServerChoice(t *testing.T) {
	cases := map[string]struct {
		serverEndpoint string
		want           string
	}{
		"no SERVER_ENDPOINT":       {"", "oauth.bitrix24.tech"},
		"international":            {"https://oauth.bitrix.info/rest/", "oauth.bitrix.info"},
		"russian":                  {"https://oauth.bitrix24.tech/rest/", "oauth.bitrix24.tech"},
		"case and slash":           {"HTTPS://OAUTH.BITRIX.INFO/rest", "oauth.bitrix.info"},
		"forged server is ignored": {"https://attacker.example/rest/", "oauth.bitrix24.tech"},
		"look-alike is ignored":    {"https://oauth.bitrix.info.attacker.example/rest/", "oauth.bitrix24.tech"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			stub := &authServerStub{body: appInfoOK}
			req := parsedAppRequest(t, func(v url.Values) { v.Set("SERVER_ENDPOINT", tc.serverEndpoint) })
			if _, err := VerifyAppRequest(context.Background(), req, testClientID, WithHTTPClient(stub.client())); err != nil {
				t.Fatalf("VerifyAppRequest: %v", err)
			}
			if len(stub.hosts) != 1 || stub.hosts[0] != tc.want {
				t.Fatalf("asked %v, want only %s", stub.hosts, tc.want)
			}
		})
	}
}

// A token of another region is unknown to the first server: the other one is
// asked, and nothing else.
func TestVerifyAppRequestFallsBackToTheOtherRegion(t *testing.T) {
	stub := &authServerStub{byHost: map[string]stubReply{
		"oauth.bitrix24.tech": {http.StatusUnauthorized, `{"error":"NO_AUTH_FOUND","error_description":"Wrong authorization data"}`},
		"oauth.bitrix.info":   {http.StatusOK, appInfoOK},
	}}
	if _, err := VerifyAppRequest(context.Background(), parsedAppRequest(t, nil), testClientID, WithHTTPClient(stub.client())); err != nil {
		t.Fatalf("VerifyAppRequest: %v", err)
	}
	if strings.Join(stub.hosts, ",") != "oauth.bitrix24.tech,oauth.bitrix.info" {
		t.Fatalf("asked %v", stub.hosts)
	}
}

func TestVerifyAppRequestUnknownEverywhere(t *testing.T) {
	stub := &authServerStub{status: http.StatusUnauthorized, body: `{"error":"NO_AUTH_FOUND","error_description":"Wrong authorization data"}`}
	_, err := VerifyAppRequest(context.Background(), parsedAppRequest(t, nil), testClientID, WithHTTPClient(stub.client()))
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "NO_AUTH_FOUND" {
		t.Fatalf("err = %v, want NO_AUTH_FOUND", err)
	}
	if len(stub.hosts) != 2 {
		t.Fatalf("asked %v, want both servers", stub.hosts)
	}
}

// An expired token is known to the server that answered: asking the other one
// would only double the traffic.
func TestVerifyAppRequestNoFallbackOnExpiredToken(t *testing.T) {
	stub := &authServerStub{status: http.StatusUnauthorized, body: `{"error":"expired_token","error_description":"expired"}`}
	_, err := VerifyAppRequest(context.Background(), parsedAppRequest(t, nil), testClientID, WithHTTPClient(stub.client()))
	if !errors.Is(err, ErrExpiredToken) || len(stub.hosts) != 1 {
		t.Fatalf("err = %v, asked %v", err, stub.hosts)
	}
}

func installAuth() *AppAuth {
	return &AppAuth{
		AccessToken:      "s6p6eclrvim6da22ft9ch94ekreb52lv",
		RefreshToken:     "4s386p3q0tr8dy89xvmt96234v3dljg8",
		Domain:           "portal.bitrix24.com",
		ServerEndpoint:   "https://oauth.bitrix24.tech/rest/",
		ClientEndpoint:   "https://portal.bitrix24.com/rest/",
		MemberID:         "a223c6b3710f85df22e9377d6c4f7553",
		ApplicationToken: "51856fefc120afa4b628cc82d3935cce",
	}
}

func TestVerifyAppAuthAccepts(t *testing.T) {
	stub := &authServerStub{body: appInfoOK}
	auth := installAuth()
	info, err := VerifyAppAuth(context.Background(), auth, testClientID, WithHTTPClient(stub.client()))
	if err != nil {
		t.Fatalf("VerifyAppAuth: %v", err)
	}
	if info.ClientEndpoint != "https://portal.bitrix24.com/rest/" {
		t.Fatalf("ClientEndpoint = %q", info.ClientEndpoint)
	}
	if stub.auths[0] != auth.AccessToken || stub.hosts[0] != "oauth.bitrix24.tech" {
		t.Fatalf("asked %s with %q", stub.hosts[0], stub.auths[0])
	}

	// No client_endpoint in the event: nothing to plant, the rest still counts.
	auth.ClientEndpoint = ""
	if _, err := VerifyAppAuth(context.Background(), auth, testClientID, WithHTTPClient(stub.client())); err != nil {
		t.Fatalf("without client_endpoint: %v", err)
	}
}

// A forged ONAPPINSTALL tries to plant an endpoint for someone else's portal.
func TestVerifyAppAuthRejectsForgedInstall(t *testing.T) {
	cases := map[string]struct {
		mutate func(*AppAuth)
		reason string
	}{
		"planted client_endpoint":  {func(a *AppAuth) { a.ClientEndpoint = "https://attacker.example/rest/" }, "client_endpoint"},
		"internal client_endpoint": {func(a *AppAuth) { a.ClientEndpoint = "https://169.254.169.254/rest/" }, "client_endpoint"},
		"endpoint with a port":     {func(a *AppAuth) { a.ClientEndpoint = "https://portal.bitrix24.com:8443/rest/" }, "client_endpoint"},
		"another domain":           {func(a *AppAuth) { a.Domain = "attacker.example" }, "domain"},
		"victim member_id":         {func(a *AppAuth) { a.MemberID = "victim-member-id" }, "member_id"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			stub := &authServerStub{body: appInfoOK}
			auth := installAuth()
			tc.mutate(auth)
			_, err := VerifyAppAuth(context.Background(), auth, testClientID, WithHTTPClient(stub.client()))
			if !errors.Is(err, ErrAppRequestNotVerified) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("err = %v, want ErrAppRequestNotVerified about %s", err, tc.reason)
			}
		})
	}
}

func TestVerifyAppAuthArguments(t *testing.T) {
	stub := &authServerStub{body: appInfoOK}
	opt := WithHTTPClient(stub.client())
	if _, err := VerifyAppAuth(context.Background(), nil, testClientID, opt); err == nil {
		t.Error("nil auth: no error")
	}
	// Events other than ONAPPINSTALL may come without an access token.
	noToken := installAuth()
	noToken.AccessToken = ""
	if _, err := VerifyAppAuth(context.Background(), noToken, testClientID, opt); err == nil {
		t.Error("empty access token: no error")
	}
	if len(stub.hosts) != 0 {
		t.Fatalf("invalid arguments still reached the server: %v", stub.hosts)
	}
}

func TestSameEndpoint(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"https://portal.bitrix24.com/rest/", "https://portal.bitrix24.com/rest/", true},
		{"https://Portal.Bitrix24.com/rest", "https://portal.bitrix24.com/rest/", true},
		{"https://portal.bitrix24.com/rest/", "http://portal.bitrix24.com/rest/", false},
		{"https://portal.bitrix24.com:443/rest/", "https://portal.bitrix24.com/rest/", false},
		{"https://user@portal.bitrix24.com/rest/", "https://portal.bitrix24.com/rest/", false},
		{"https://portal.bitrix24.com/rest/?x=1", "https://portal.bitrix24.com/rest/", false},
		{"", "", false},
		{"portal.bitrix24.com", "portal.bitrix24.com", false},
	} {
		if got := sameEndpoint(tc.a, tc.b); got != tc.want {
			t.Errorf("sameEndpoint(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}
