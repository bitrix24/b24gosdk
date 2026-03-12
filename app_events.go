package b24gosdk

import (
	"encoding/json"
	"fmt"
)

// AppAuth contains auth data provided in app events.
type AppAuth struct {
	Domain           string `json:"domain"`
	ServerEndpoint   string `json:"server_endpoint"`
	ClientEndpoint   string `json:"client_endpoint"`
	MemberID         string `json:"member_id"`
	ApplicationToken string `json:"application_token"`
	Status           string `json:"status"`
}

// OnAppInstallData contains payload for ONAPPINSTALL.
type OnAppInstallData struct {
	Version    string `json:"VERSION"`
	Active     string `json:"ACTIVE"`
	Installed  string `json:"INSTALLED"`
	LanguageID string `json:"LANGUAGE_ID"`
}

// OnAppInstallEvent is sent after successful app installation.
type OnAppInstallEvent struct {
	Event string           `json:"event"`
	Data  OnAppInstallData `json:"data"`
	TS    string           `json:"ts"`
	Auth  AppAuth          `json:"auth"`
}

// OnAppUninstallData contains payload for ONAPPUNINSTALL.
type OnAppUninstallData struct {
	LanguageID string `json:"LANGUAGE_ID"`
	Clean      int    `json:"CLEAN"`
}

// OnAppUninstallEvent is sent when app is removed.
type OnAppUninstallEvent struct {
	Event string             `json:"event"`
	Data  OnAppUninstallData `json:"data"`
	TS    string             `json:"ts"`
	Auth  AppAuth            `json:"auth"`
}

// ParseOnAppInstall parses an ONAPPINSTALL event payload.
func ParseOnAppInstall(payload []byte) (*OnAppInstallEvent, error) {
	var evt OnAppInstallEvent
	if err := json.Unmarshal(payload, &evt); err != nil {
		return nil, fmt.Errorf("b24gosdk: parse OnAppInstall: %w", err)
	}
	return &evt, nil
}

// ParseOnAppUninstall parses an ONAPPUNINSTALL event payload.
func ParseOnAppUninstall(payload []byte) (*OnAppUninstallEvent, error) {
	var evt OnAppUninstallEvent
	if err := json.Unmarshal(payload, &evt); err != nil {
		return nil, fmt.Errorf("b24gosdk: parse OnAppUninstall: %w", err)
	}
	return &evt, nil
}
