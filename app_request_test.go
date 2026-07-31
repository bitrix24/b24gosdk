package b24gosdk

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// appForm mirrors the POST data documented for an application page.
func appForm() url.Values {
	return url.Values{
		"DOMAIN":       {"portal.bitrix24.com"},
		"PROTOCOL":     {"1"},
		"LANG":         {"ru"},
		"APP_SID":      {"dd8cec11e347088fe87c44870a9f1dba"},
		"AUTH_ID":      {"ahodg4h37n89vo17gbkgq0x1l825nnb5"},
		"AUTH_EXPIRES": {"3600"},
		"REFRESH_ID":   {"2lg086mxijlpvwh0h7r4nl19udm4try5"},
		"member_id":    {"a223c6b3710f85df22e9377d6c4f7553"},
		"status":       {"P"},
	}
}

func TestParseAppRequestForm(t *testing.T) {
	req, err := ParseAppRequestForm(appForm())
	if err != nil {
		t.Fatalf("ParseAppRequestForm: %v", err)
	}

	want := AppRequest{
		Domain:      "portal.bitrix24.com",
		Protocol:    "1",
		Lang:        "ru",
		AppSID:      "dd8cec11e347088fe87c44870a9f1dba",
		AuthID:      "ahodg4h37n89vo17gbkgq0x1l825nnb5",
		AuthExpires: "3600",
		RefreshID:   "2lg086mxijlpvwh0h7r4nl19udm4try5",
		MemberID:    "a223c6b3710f85df22e9377d6c4f7553",
		Status:      "P",
	}
	if *req != want {
		t.Errorf("request = %+v, want %+v", *req, want)
	}
}

func TestParseAppRequest(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/app", strings.NewReader(appForm().Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	req, err := ParseAppRequest(r)
	if err != nil {
		t.Fatalf("ParseAppRequest: %v", err)
	}
	if req.Domain != "portal.bitrix24.com" || req.AuthID != "ahodg4h37n89vo17gbkgq0x1l825nnb5" {
		t.Errorf("request = %+v", req)
	}
	if req.RefreshID != "2lg086mxijlpvwh0h7r4nl19udm4try5" {
		t.Errorf("REFRESH_ID = %q, want the refresh token to be kept", req.RefreshID)
	}
}

// TestParseAppRequestLiveShape uses a request captured from a real portal: the
// routing fields arrive in the query string and the credentials in the body.
func TestParseAppRequestLiveShape(t *testing.T) {
	const target = "/app?DOMAIN=portal.bitrix24.ru&PROTOCOL=1&LANG=ru&APP_SID=dd8cec11e347088fe87c44870a9f1dba"
	body := url.Values{
		"AUTH_ID":           {"access-token-value"},
		"AUTH_EXPIRES":      {"3600"},
		"REFRESH_ID":        {"refresh-token-value"},
		"SERVER_ENDPOINT":   {"https://oauth.bitrix24.tech/rest/"},
		"APPLICATION_TOKEN": {"51856fefc120afa4b628cc82d3935cce"},
		"APPLICATION_SCOPE": {"crm,user"},
		"member_id":         {"a223c6b3710f85df22e9377d6c4f7553"},
		"status":            {"L"},
		"PLACEMENT":         {"DEFAULT"},
		"PLACEMENT_OPTIONS": {`{"IFRAME":"Y","IFRAME_TYPE":"SIDE_SLIDER"}`},
	}.Encode()

	r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	req, err := ParseAppRequest(r)
	if err != nil {
		t.Fatalf("ParseAppRequest: %v", err)
	}

	if req.Domain != "portal.bitrix24.ru" || req.Protocol != "1" || req.Lang != "ru" {
		t.Errorf("query fields = %+v", req)
	}
	if req.AppSID != "dd8cec11e347088fe87c44870a9f1dba" {
		t.Errorf("APP_SID = %q", req.AppSID)
	}
	if req.AuthID != "access-token-value" || req.RefreshID != "refresh-token-value" {
		t.Errorf("tokens = %q / %q", req.AuthID, req.RefreshID)
	}
	if req.ApplicationToken != "51856fefc120afa4b628cc82d3935cce" {
		t.Errorf("APPLICATION_TOKEN = %q", req.ApplicationToken)
	}
	if req.ApplicationScope != "crm,user" || req.Status != "L" {
		t.Errorf("scope/status = %q / %q", req.ApplicationScope, req.Status)
	}
	if req.ServerEndpoint != "https://oauth.bitrix24.tech/rest/" {
		t.Errorf("SERVER_ENDPOINT = %q", req.ServerEndpoint)
	}
	if req.Placement != "DEFAULT" || !strings.Contains(req.PlacementOptions, "IFRAME") {
		t.Errorf("placement = %q / %q", req.Placement, req.PlacementOptions)
	}
	if got := req.ClientEndpoint(); got != "https://portal.bitrix24.ru/rest/" {
		t.Errorf("ClientEndpoint = %q", got)
	}
}

func TestParseAppRequestRejectsTokensFromQuery(t *testing.T) {
	// Credentials in a URL end up in server logs, so they are ignored there.
	const target = "/app?DOMAIN=portal.bitrix24.com&AUTH_ID=leaked&REFRESH_ID=leaked-refresh&APPLICATION_TOKEN=leaked-app"
	body := url.Values{"AUTH_ID": {"real-token"}}.Encode()

	r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	req, err := ParseAppRequest(r)
	if err != nil {
		t.Fatalf("ParseAppRequest: %v", err)
	}
	if req.AuthID != "real-token" {
		t.Errorf("AUTH_ID = %q, want the value from the body", req.AuthID)
	}
	if req.RefreshID != "" {
		t.Errorf("REFRESH_ID = %q, want empty: it must not come from the query", req.RefreshID)
	}
	if req.ApplicationToken != "" {
		t.Errorf("APPLICATION_TOKEN = %q, want empty: it must not come from the query", req.ApplicationToken)
	}
}

func TestParseAppRequestWithoutDomainAnywhere(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/app", strings.NewReader(url.Values{"AUTH_ID": {"t"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if _, err := ParseAppRequest(r); err == nil || !strings.Contains(err.Error(), "DOMAIN is missing") {
		t.Errorf("error = %v, want DOMAIN is missing", err)
	}
}

func TestParseAppRequestValidation(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(url.Values)
		wantErr string
	}{
		{"missing DOMAIN", func(v url.Values) { v.Del("DOMAIN") }, "DOMAIN is missing"},
		{"missing AUTH_ID", func(v url.Values) { v.Del("AUTH_ID") }, "AUTH_ID is missing"},
		{"domain with path", func(v url.Values) { v.Set("DOMAIN", "portal.bitrix24.com/evil") }, "not a valid host"},
		{"domain with scheme", func(v url.Values) { v.Set("DOMAIN", "https://portal.bitrix24.com") }, "not a valid host"},
		{"domain with credentials", func(v url.Values) { v.Set("DOMAIN", "user@evil.example") }, "not a valid host"},
		{"domain with space", func(v url.Values) { v.Set("DOMAIN", "portal example.com") }, "not a valid host"},
		{"domain with query", func(v url.Values) { v.Set("DOMAIN", "portal.example?x=1") }, "not a valid host"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values := appForm()
			tt.mutate(values)
			_, err := ParseAppRequestForm(values)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestAppRequestClientEndpoint(t *testing.T) {
	t.Run("https is used", func(t *testing.T) {
		req := &AppRequest{Domain: "portal.bitrix24.com", Protocol: "1"}
		if got := req.ClientEndpoint(); got != "https://portal.bitrix24.com/rest/" {
			t.Errorf("endpoint = %q", got)
		}
	})

	t.Run("PROTOCOL 0 stays https", func(t *testing.T) {
		req := &AppRequest{Domain: "portal.bitrix24.com", Protocol: "0"}
		if got := req.ClientEndpoint(); got != "https://portal.bitrix24.com/rest/" {
			t.Errorf("endpoint = %q, want https regardless of PROTOCOL", got)
		}
	})

	t.Run("host with port", func(t *testing.T) {
		req := &AppRequest{Domain: "portal.example:8443"}
		if got := req.ClientEndpoint(); got != "https://portal.example:8443/rest/" {
			t.Errorf("endpoint = %q", got)
		}
	})

	t.Run("invalid domain", func(t *testing.T) {
		req := &AppRequest{Domain: "portal.example/evil"}
		if got := req.ClientEndpoint(); got != "" {
			t.Errorf("endpoint = %q, want empty string", got)
		}
	})

	t.Run("nil receiver", func(t *testing.T) {
		var req *AppRequest
		if got := req.ClientEndpoint(); got != "" {
			t.Errorf("endpoint = %q, want empty string", got)
		}
	})
}

func TestNewClientFromAppRequest(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		req, err := ParseAppRequestForm(appForm())
		if err != nil {
			t.Fatalf("ParseAppRequestForm: %v", err)
		}
		client, err := NewClientFromAppRequest(req)
		if err != nil {
			t.Fatalf("NewClientFromAppRequest: %v", err)
		}
		if got := client.Core().BaseURL(); got != "https://portal.bitrix24.com/rest/" {
			t.Errorf("BaseURL = %q", got)
		}
		if client.CRM() == nil || client.App() == nil {
			t.Error("scopes must be initialized")
		}
	})

	t.Run("AUTH_ID becomes the access token", func(t *testing.T) {
		req := &AppRequest{Domain: "portal.bitrix24.com", AuthID: "the-token"}
		client, err := NewClientFromAppRequest(req)
		if err != nil {
			t.Fatalf("NewClientFromAppRequest: %v", err)
		}
		if client.core.authToken != "the-token" {
			t.Errorf("access token = %q, want the-token", client.core.authToken)
		}
	})

	t.Run("errors", func(t *testing.T) {
		if _, err := NewClientFromAppRequest(nil); err == nil {
			t.Error("want error for nil request")
		}
		if _, err := NewClientFromAppRequest(&AppRequest{Domain: "x/y", AuthID: "t"}); err == nil {
			t.Error("want error for invalid domain")
		}
		if _, err := NewClientFromAppRequest(&AppRequest{Domain: "portal.example"}); err == nil {
			t.Error("want error for empty AUTH_ID")
		}
	})
}

func TestIsPortalHost(t *testing.T) {
	valid := []string{"portal.bitrix24.com", "portal.example:8443", "my-portal.bitrix24.ru", "localhost"}
	for _, host := range valid {
		if !isPortalHost(host) {
			t.Errorf("isPortalHost(%q) = false, want true", host)
		}
	}

	invalid := []string{"", "portal.example/path", "https://portal.example", "portal example",
		"portal.example?x=1", "portal.example#f", "user@portal.example", "portal.example\\evil",
		strings.Repeat("a", 254)}
	for _, host := range invalid {
		if isPortalHost(host) {
			t.Errorf("isPortalHost(%q) = true, want false", host)
		}
	}
}
