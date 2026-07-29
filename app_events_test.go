package b24gosdk

import (
	"strings"
	"testing"
)

// NOTE: these tests pin down the current JSON-based parsing. Real portals
// deliver app events as application/x-www-form-urlencoded; form parsing is
// added in plan stage 3, and the JSON parsers below are kept as is.

func TestParseOnAppInstall(t *testing.T) {
	payload := `{
		"event": "ONAPPINSTALL",
		"data": {"VERSION": "1", "ACTIVE": "Y", "INSTALLED": "Y", "LANGUAGE_ID": "ru"},
		"ts": "1466439714",
		"auth": {
			"domain": "portal.bitrix24.com",
			"server_endpoint": "https://oauth.bitrix24.tech/rest/",
			"client_endpoint": "https://portal.bitrix24.com/rest/",
			"member_id": "m1",
			"application_token": "app-tok",
			"status": "L"
		}
	}`

	evt, err := ParseOnAppInstall([]byte(payload))
	if err != nil {
		t.Fatalf("ParseOnAppInstall: %v", err)
	}
	if evt.Event != "ONAPPINSTALL" || evt.TS != "1466439714" {
		t.Errorf("event meta = %+v", evt)
	}
	if evt.Data.Version != "1" || evt.Data.LanguageID != "ru" {
		t.Errorf("data = %+v", evt.Data)
	}
	if evt.Auth.Domain != "portal.bitrix24.com" || evt.Auth.MemberID != "m1" {
		t.Errorf("auth = %+v", evt.Auth)
	}
	if evt.Auth.ApplicationToken != "app-tok" {
		t.Errorf("application_token = %q, want app-tok", evt.Auth.ApplicationToken)
	}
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
