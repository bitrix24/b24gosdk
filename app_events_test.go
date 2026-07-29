package b24gosdk

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// installForm mirrors the ONAPPINSTALL payload documented for the install
// callback: application/x-www-form-urlencoded with PHP-style keys.
func installForm() url.Values {
	return url.Values{
		"event":                   {"ONAPPINSTALL"},
		"ts":                      {"1466439714"},
		"data[VERSION]":           {"1"},
		"data[ACTIVE]":            {"Y"},
		"data[INSTALLED]":         {"Y"},
		"data[LANGUAGE_ID]":       {"ru"},
		"auth[access_token]":      {"s6p6eclrvim6da22ft9ch94ekreb52lv"},
		"auth[refresh_token]":     {"4s386p3q0tr8dy89xvmt96234v3dljg8"},
		"auth[expires_in]":        {"3600"},
		"auth[scope]":             {"entity,im"},
		"auth[domain]":            {"portal.bitrix24.com"},
		"auth[server_endpoint]":   {"https://oauth.bitrix24.tech/rest/"},
		"auth[client_endpoint]":   {"https://portal.bitrix24.ru/rest/"},
		"auth[member_id]":         {"a223c6b3710f85df22e9377d6c4f7553"},
		"auth[application_token]": {"51856fefc120afa4b628cc82d3935cce"},
		"auth[status]":            {"F"},
	}
}

func checkInstallEvent(t *testing.T, evt *OnAppInstallEvent) {
	t.Helper()

	if evt.Event != "ONAPPINSTALL" || evt.TS != "1466439714" {
		t.Errorf("event meta = %q/%q", evt.Event, evt.TS)
	}
	if evt.Data.Version != "1" || evt.Data.Active != "Y" || evt.Data.Installed != "Y" || evt.Data.LanguageID != "ru" {
		t.Errorf("data = %+v", evt.Data)
	}
	if evt.Auth.AccessToken != "s6p6eclrvim6da22ft9ch94ekreb52lv" {
		t.Errorf("access_token = %q", evt.Auth.AccessToken)
	}
	if evt.Auth.RefreshToken != "4s386p3q0tr8dy89xvmt96234v3dljg8" {
		t.Errorf("refresh_token = %q", evt.Auth.RefreshToken)
	}
	if evt.Auth.ExpiresIn != "3600" || evt.Auth.Scope != "entity,im" {
		t.Errorf("expires_in/scope = %q/%q", evt.Auth.ExpiresIn, evt.Auth.Scope)
	}
	if evt.Auth.ClientEndpoint != "https://portal.bitrix24.ru/rest/" {
		t.Errorf("client_endpoint = %q", evt.Auth.ClientEndpoint)
	}
	if evt.Auth.ServerEndpoint != "https://oauth.bitrix24.tech/rest/" {
		t.Errorf("server_endpoint = %q", evt.Auth.ServerEndpoint)
	}
	if evt.Auth.Domain != "portal.bitrix24.com" || evt.Auth.MemberID != "a223c6b3710f85df22e9377d6c4f7553" {
		t.Errorf("domain/member_id = %q/%q", evt.Auth.Domain, evt.Auth.MemberID)
	}
	if evt.Auth.ApplicationToken != "51856fefc120afa4b628cc82d3935cce" || evt.Auth.Status != "F" {
		t.Errorf("application_token/status = %q/%q", evt.Auth.ApplicationToken, evt.Auth.Status)
	}
}

func TestParseOnAppInstallForm(t *testing.T) {
	evt, err := ParseOnAppInstallForm(installForm())
	if err != nil {
		t.Fatalf("ParseOnAppInstallForm: %v", err)
	}
	checkInstallEvent(t, evt)
}

func TestParseOnAppInstallRequestForm(t *testing.T) {
	body := installForm().Encode()
	r := httptest.NewRequest(http.MethodPost, "/handler", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	evt, err := ParseOnAppInstallRequest(r)
	if err != nil {
		t.Fatalf("ParseOnAppInstallRequest: %v", err)
	}
	checkInstallEvent(t, evt)
}

func TestParseOnAppUninstallForm(t *testing.T) {
	values := url.Values{
		"event":                   {"ONAPPUNINSTALL"},
		"ts":                      {"1466460714"},
		"data[LANGUAGE_ID]":       {"ru"},
		"data[CLEAN]":             {"1"},
		"auth[domain]":            {"portal.bitrix24.com"},
		"auth[application_token]": {"51856fefc120afa4b628cc82d3935cce"},
		"auth[member_id]":         {"a223c6b3710f85df22e9377d6c4f7553"},
	}

	evt, err := ParseOnAppUninstallForm(values)
	if err != nil {
		t.Fatalf("ParseOnAppUninstallForm: %v", err)
	}
	if evt.Event != "ONAPPUNINSTALL" || evt.TS != "1466460714" {
		t.Errorf("event meta = %q/%q", evt.Event, evt.TS)
	}
	if evt.Data.LanguageID != "ru" || evt.Data.Clean != 1 {
		t.Errorf("data = %+v", evt.Data)
	}
	if evt.Auth.ApplicationToken != "51856fefc120afa4b628cc82d3935cce" {
		t.Errorf("application_token = %q", evt.Auth.ApplicationToken)
	}
}

func TestParseOnAppUninstallRequestForm(t *testing.T) {
	body := "event=ONAPPUNINSTALL&data[CLEAN]=0&auth[application_token]=tok"
	r := httptest.NewRequest(http.MethodPost, "/handler", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	evt, err := ParseOnAppUninstallRequest(r)
	if err != nil {
		t.Fatalf("ParseOnAppUninstallRequest: %v", err)
	}
	if evt.Event != "ONAPPUNINSTALL" || evt.Data.Clean != 0 || evt.Auth.ApplicationToken != "tok" {
		t.Errorf("event = %+v", evt)
	}
}

func TestParseEventRequestJSON(t *testing.T) {
	payload := `{"event":"ONAPPINSTALL","auth":{"access_token":"at","refresh_token":"rt","expires_in":"3600"}}`
	r := httptest.NewRequest(http.MethodPost, "/handler", strings.NewReader(payload))
	r.Header.Set("Content-Type", "application/json; charset=utf-8")

	evt, err := ParseOnAppInstallRequest(r)
	if err != nil {
		t.Fatalf("ParseOnAppInstallRequest: %v", err)
	}
	if evt.Auth.AccessToken != "at" || evt.Auth.RefreshToken != "rt" || evt.Auth.ExpiresIn != "3600" {
		t.Errorf("auth = %+v", evt.Auth)
	}
}

func TestParseEventRequestErrors(t *testing.T) {
	t.Run("nil request", func(t *testing.T) {
		if _, err := ParseOnAppInstallRequest(nil); err == nil {
			t.Error("want error for nil request")
		}
		if _, err := ParseOnAppUninstallRequest(nil); err == nil {
			t.Error("want error for nil request")
		}
	})

	t.Run("empty body", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/handler", strings.NewReader(""))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		_, err := ParseOnAppInstallRequest(r)
		if err == nil || !strings.Contains(err.Error(), "empty form") {
			t.Errorf("error = %v, want empty form", err)
		}
	})

	t.Run("query string is ignored", func(t *testing.T) {
		// Tokens must never be accepted from the URL.
		r := httptest.NewRequest(http.MethodPost, "/handler?event=ONAPPINSTALL&auth[access_token]=leaked", strings.NewReader(""))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if _, err := ParseOnAppInstallRequest(r); err == nil {
			t.Error("want error: query parameters must not be parsed as event data")
		}
	})

	t.Run("broken json", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/handler", strings.NewReader("{"))
		r.Header.Set("Content-Type", "application/json")
		if _, err := ParseOnAppInstallRequest(r); err == nil {
			t.Error("want parse error")
		}
	})
}

func TestSplitFormKey(t *testing.T) {
	tests := []struct {
		key    string
		outer  string
		inner  string
		nested bool
	}{
		{"auth[access_token]", "auth", "access_token", true},
		{"data[VERSION]", "data", "VERSION", true},
		{"event", "", "", false},
		{"[broken]", "", "", false},
		{"auth[]", "", "", false},
		{"auth[unclosed", "", "", false},
	}
	for _, tt := range tests {
		outer, inner, nested := splitFormKey(tt.key)
		if outer != tt.outer || inner != tt.inner || nested != tt.nested {
			t.Errorf("splitFormKey(%q) = %q/%q/%v, want %q/%q/%v",
				tt.key, outer, inner, nested, tt.outer, tt.inner, tt.nested)
		}
	}
}

func TestVerifyApplicationToken(t *testing.T) {
	const saved = "51856fefc120afa4b628cc82d3935cce"

	t.Run("match", func(t *testing.T) {
		auth := &AppAuth{ApplicationToken: saved}
		if !auth.VerifyApplicationToken(saved) {
			t.Error("want true for equal tokens")
		}
	})

	t.Run("mismatch", func(t *testing.T) {
		auth := &AppAuth{ApplicationToken: "other"}
		if auth.VerifyApplicationToken(saved) {
			t.Error("want false for different tokens")
		}
	})

	t.Run("empty values never match", func(t *testing.T) {
		if (&AppAuth{}).VerifyApplicationToken("") {
			t.Error("empty event token and empty saved token must not match")
		}
		if (&AppAuth{ApplicationToken: saved}).VerifyApplicationToken("") {
			t.Error("empty saved token must not match")
		}
		if (&AppAuth{}).VerifyApplicationToken(saved) {
			t.Error("event without token must not match")
		}
	})

	t.Run("nil receiver", func(t *testing.T) {
		var auth *AppAuth
		if auth.VerifyApplicationToken(saved) {
			t.Error("nil auth must not verify")
		}
	})
}

// The JSON parsers stay available for payloads already stored as JSON.

func TestParseOnAppInstall(t *testing.T) {
	payload := `{
		"event": "ONAPPINSTALL",
		"data": {"VERSION": "1", "ACTIVE": "Y", "INSTALLED": "Y", "LANGUAGE_ID": "ru"},
		"ts": "1466439714",
		"auth": {
			"access_token": "s6p6eclrvim6da22ft9ch94ekreb52lv",
			"refresh_token": "4s386p3q0tr8dy89xvmt96234v3dljg8",
			"expires_in": "3600",
			"scope": "entity,im",
			"domain": "portal.bitrix24.com",
			"server_endpoint": "https://oauth.bitrix24.tech/rest/",
			"client_endpoint": "https://portal.bitrix24.ru/rest/",
			"member_id": "a223c6b3710f85df22e9377d6c4f7553",
			"application_token": "51856fefc120afa4b628cc82d3935cce",
			"status": "F"
		}
	}`

	evt, err := ParseOnAppInstall([]byte(payload))
	if err != nil {
		t.Fatalf("ParseOnAppInstall: %v", err)
	}
	checkInstallEvent(t, evt)
}

func TestParseOnAppUninstall(t *testing.T) {
	payload := `{
		"event": "ONAPPUNINSTALL",
		"data": {"LANGUAGE_ID": "ru", "CLEAN": 1},
		"ts": "1466460714",
		"auth": {"domain": "portal.bitrix24.com", "application_token": "app-tok"}
	}`

	evt, err := ParseOnAppUninstall([]byte(payload))
	if err != nil {
		t.Fatalf("ParseOnAppUninstall: %v", err)
	}
	if evt.Event != "ONAPPUNINSTALL" {
		t.Errorf("event = %q", evt.Event)
	}
	if evt.Data.Clean != 1 || evt.Data.LanguageID != "ru" {
		t.Errorf("data = %+v", evt.Data)
	}
	if evt.Auth.ApplicationToken != "app-tok" {
		t.Errorf("auth = %+v", evt.Auth)
	}
}

func TestParseOnAppInstallInvalid(t *testing.T) {
	_, err := ParseOnAppInstall([]byte("{"))
	if err == nil || !strings.Contains(err.Error(), "parse OnAppInstall") {
		t.Errorf("error = %v, want parse error", err)
	}
}

func TestParseOnAppUninstallInvalid(t *testing.T) {
	_, err := ParseOnAppUninstall([]byte("not json"))
	if err == nil || !strings.Contains(err.Error(), "parse OnAppUninstall") {
		t.Errorf("error = %v, want parse error", err)
	}
}
