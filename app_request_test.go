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

func TestParseAppRequestIgnoresQuery(t *testing.T) {
	// Tokens must never be accepted from the URL.
	target := "/app?DOMAIN=portal.bitrix24.com&AUTH_ID=leaked"
	r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(""))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if _, err := ParseAppRequest(r); err == nil {
		t.Error("want error: query parameters must not be parsed as app data")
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
