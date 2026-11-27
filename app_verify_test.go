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
	status := s.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(s.body)),
		Request:    r,
	}, nil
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
		"server reports no domain": {
			clientID: testClientID,
			body:     strings.Replace(appInfoOK, `"domain":"portal.bitrix24.com",`, "", 1),
			reason:   "DOMAIN",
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

// SERVER_ENDPOINT of the request may only pick one of the known authorization
// servers; anything else falls back to the default, and the path is fixed.
func TestVerifyAppRequestPicksAuthServer(t *testing.T) {
	for endpoint, wantHost := range map[string]string{
		"":                                  "oauth.bitrix24.tech",
		"https://oauth.bitrix24.tech/rest/": "oauth.bitrix24.tech",
		"https://oauth.bitrix.info/rest/":   "oauth.bitrix.info",
		"https://OAuth.Bitrix.Info/rest/":   "oauth.bitrix.info",
		"https://oauth.bitrix.info/somewhere/else/":        "oauth.bitrix.info",
		"https://attacker.example/rest/":                   "oauth.bitrix24.tech",
		"https://oauth.bitrix.info.attacker.example/rest/": "oauth.bitrix24.tech",
		"https://oauth.bitrix.info:8443/rest/":             "oauth.bitrix24.tech",
		"https://user@oauth.bitrix.info/rest/":             "oauth.bitrix24.tech",
		"http://oauth.bitrix.info/rest/":                   "oauth.bitrix24.tech",
		"https://169.254.169.254/rest/":                    "oauth.bitrix24.tech",
		"oauth.bitrix.info":                                "oauth.bitrix24.tech",
	} {
		t.Run(endpoint, func(t *testing.T) {
			stub := &authServerStub{body: appInfoOK}
			req := parsedAppRequest(t, func(v url.Values) { v.Set("SERVER_ENDPOINT", endpoint) })

			if _, err := VerifyAppRequest(context.Background(), req, testClientID, WithHTTPClient(stub.client())); err != nil {
				t.Fatalf("VerifyAppRequest: %v", err)
			}
			if len(stub.hosts) != 1 || stub.hosts[0] != wantHost || stub.paths[0] != "/rest/app.info" {
				t.Fatalf("asked %v%v, want %s/rest/app.info", stub.hosts, stub.paths, wantHost)
			}
		})
	}
}

// appInfoInstall is what the authorization server reports for the token of
// installForm.
var appInfoInstall = strings.ReplaceAll(appInfoOK, "portal.bitrix24.com", "portal.bitrix24.ru")

func parsedInstallAuth(t *testing.T, mutate func(url.Values)) *AppAuth {
	t.Helper()
	form := installForm()
	if mutate != nil {
		mutate(form)
	}
	evt, err := ParseOnAppInstallForm(form)
	if err != nil {
		t.Fatalf("ParseOnAppInstallForm: %v", err)
	}
	return &evt.Auth
}

func TestVerifyAppAuthAccepts(t *testing.T) {
	stub := &authServerStub{body: appInfoInstall}
	auth := parsedInstallAuth(t, nil)

	info, err := VerifyAppAuth(context.Background(), auth, testClientID, WithHTTPClient(stub.client()))
	if err != nil {
		t.Fatalf("VerifyAppAuth: %v", err)
	}
	if info.ClientEndpoint != "https://portal.bitrix24.ru/rest/" || info.MemberID != auth.MemberID {
		t.Fatalf("info = %+v", *info)
	}
	if len(stub.hosts) != 1 || stub.hosts[0] != "oauth.bitrix24.tech" || stub.paths[0] != "/rest/app.info" {
		t.Fatalf("asked %v%v, want oauth.bitrix24.tech/rest/app.info", stub.hosts, stub.paths)
	}
	if stub.auths[0] != auth.AccessToken {
		t.Fatalf("auth = %q, want the event's access_token", stub.auths[0])
	}
}

func TestVerifyAppAuthAcceptsEquivalentEndpoint(t *testing.T) {
	for _, endpoint := range []string{"https://Portal.Bitrix24.ru/rest/", "https://portal.bitrix24.ru/rest"} {
		t.Run(endpoint, func(t *testing.T) {
			stub := &authServerStub{body: appInfoInstall}
			auth := parsedInstallAuth(t, func(v url.Values) { v.Set("auth[client_endpoint]", endpoint) })
			if _, err := VerifyAppAuth(context.Background(), auth, testClientID, WithHTTPClient(stub.client())); err != nil {
				t.Fatalf("VerifyAppAuth: %v", err)
			}
		})
	}
}

// A forged ONAPPINSTALL that carries a genuine token of the attacker's own
// installation must not plant another client_endpoint or member_id.
func TestVerifyAppAuthRejectsForgedInstall(t *testing.T) {
	cases := map[string]struct {
		clientID string
		mutate   func(url.Values)
		body     string
		reason   string
	}{
		"another application": {clientID: "local.other", reason: "client_id"},
		"victim member_id": {
			mutate: func(v url.Values) { v.Set("auth[member_id]", "victim-member-id") },
			reason: "member_id",
		},
		"attacker client_endpoint": {
			mutate: func(v url.Values) { v.Set("auth[client_endpoint]", "https://attacker.example/rest/") },
			reason: "client_endpoint",
		},
		"internal client_endpoint": {
			mutate: func(v url.Values) { v.Set("auth[client_endpoint]", "https://169.254.169.254/rest/") },
			reason: "client_endpoint",
		},
		"client_endpoint with port": {
			mutate: func(v url.Values) { v.Set("auth[client_endpoint]", "https://portal.bitrix24.ru:8443/rest/") },
			reason: "client_endpoint",
		},
		"client_endpoint over http": {
			mutate: func(v url.Values) { v.Set("auth[client_endpoint]", "http://portal.bitrix24.ru/rest/") },
			reason: "client_endpoint",
		},
		"client_endpoint with credentials": {
			mutate: func(v url.Values) { v.Set("auth[client_endpoint]", "https://x@portal.bitrix24.ru/rest/") },
			reason: "client_endpoint",
		},
		"client_endpoint with another path": {
			mutate: func(v url.Values) { v.Set("auth[client_endpoint]", "https://portal.bitrix24.ru/rest/../evil/") },
			reason: "client_endpoint",
		},
		"client_endpoint with query": {
			mutate: func(v url.Values) { v.Set("auth[client_endpoint]", "https://portal.bitrix24.ru/rest/?x=1") },
			reason: "client_endpoint",
		},
		"another domain": {
			mutate: func(v url.Values) { v.Set("auth[domain]", "attacker.example") },
			reason: "domain",
		},
		"server reports no domain": {
			body:   strings.Replace(appInfoInstall, `"domain":"portal.bitrix24.ru",`, "", 1),
			reason: "domain",
		},
		"server reports no install": {
			body:   `{"result":{"client_id":"local.abc123def456"}}`,
			reason: "member_id",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			clientID := tc.clientID
			if clientID == "" {
				clientID = testClientID
			}
			body := tc.body
			if body == "" {
				body = appInfoInstall
			}
			stub := &authServerStub{body: body}
			auth := parsedInstallAuth(t, tc.mutate)

			_, err := VerifyAppAuth(context.Background(), auth, clientID, WithHTTPClient(stub.client()))
			if !errors.Is(err, ErrAppRequestNotVerified) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("err = %v, want ErrAppRequestNotVerified about %s", err, tc.reason)
			}
			for _, host := range stub.hosts {
				if host != "oauth.bitrix24.tech" {
					t.Fatalf("request went to %q", host)
				}
			}
		})
	}
}

// When the server does not report client_endpoint, the event's one is compared
// with the portal domain the server reported.
func TestVerifyAppAuthWithoutServerEndpoint(t *testing.T) {
	body := strings.Replace(appInfoInstall, `"client_endpoint":"https://portal.bitrix24.ru/rest/",`, "", 1)

	stub := &authServerStub{body: body}
	if _, err := VerifyAppAuth(context.Background(), parsedInstallAuth(t, nil), testClientID, WithHTTPClient(stub.client())); err != nil {
		t.Fatalf("VerifyAppAuth: %v", err)
	}

	stub = &authServerStub{body: body}
	forged := parsedInstallAuth(t, func(v url.Values) { v.Set("auth[client_endpoint]", "https://attacker.example/rest/") })
	if _, err := VerifyAppAuth(context.Background(), forged, testClientID, WithHTTPClient(stub.client())); !errors.Is(err, ErrAppRequestNotVerified) {
		t.Fatalf("err = %v, want ErrAppRequestNotVerified", err)
	}
}

func TestVerifyAppAuthServerError(t *testing.T) {
	stub := &authServerStub{status: http.StatusUnauthorized, body: `{"error":"invalid_token","error_description":"The access token provided is invalid."}`}
	auth := parsedInstallAuth(t, nil)

	_, err := VerifyAppAuth(context.Background(), auth, testClientID, WithHTTPClient(stub.client()))
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "invalid_token" {
		t.Fatalf("err = %#v, want *APIError invalid_token", err)
	}
	if errors.Is(err, ErrAppRequestNotVerified) {
		t.Fatalf("err = %v: a rejected token is not a mismatch", err)
	}
	if strings.Contains(err.Error(), auth.AccessToken) {
		t.Fatalf("error text leaks the token: %v", err)
	}
}

func TestVerifyAppAuthArguments(t *testing.T) {
	stub := &authServerStub{body: appInfoInstall}
	opt := WithHTTPClient(stub.client())
	ctx := context.Background()

	if _, err := VerifyAppAuth(ctx, nil, testClientID, opt); err == nil {
		t.Error("nil auth: no error")
	}
	if _, err := VerifyAppAuth(ctx, parsedInstallAuth(t, nil), " ", opt); err == nil {
		t.Error("empty client_id: no error")
	}
	for _, field := range []string{"access_token", "member_id", "client_endpoint"} {
		auth := parsedInstallAuth(t, func(v url.Values) { v.Del("auth[" + field + "]") })
		if _, err := VerifyAppAuth(ctx, auth, testClientID, opt); err == nil {
			t.Errorf("empty %s: no error", field)
		}
	}
	if len(stub.hosts) != 0 {
		t.Fatalf("invalid arguments still reached the server: %v", stub.hosts)
	}
}

func TestSameEndpoint(t *testing.T) {
	const want = "https://portal.bitrix24.ru/rest/"
	for got, same := range map[string]bool{
		"https://portal.bitrix24.ru/rest/":      true,
		"https://PORTAL.bitrix24.ru/rest/":      true,
		"https://portal.bitrix24.ru/rest":       true,
		" https://portal.bitrix24.ru/rest/ ":    true,
		"http://portal.bitrix24.ru/rest/":       false,
		"https://portal.bitrix24.ru:443/rest/":  false,
		"https://portal.bitrix24.ru/":           false,
		"https://portal.bitrix24.ru/rest/x/":    false,
		"https://portal.bitrix24.ru/rest/#x":    false,
		"https://portal.bitrix24.ru.evil/rest/": false,
		"https://a@portal.bitrix24.ru/rest/":    false,
		"//portal.bitrix24.ru/rest/":            false,
		"portal.bitrix24.ru":                    false,
		"":                                      false,
	} {
		if sameEndpoint(got, want) != same {
			t.Errorf("sameEndpoint(%q, %q) = %v, want %v", got, want, !same, same)
		}
	}
}
