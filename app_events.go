package b24gosdk

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// maxEventBodySize limits how much of an incoming request body is read by the
// Parse*Request helpers.
const maxEventBodySize = 1 << 20

// AppAuth contains auth data provided in app events.
//
// All values are strings: Bitrix24 delivers events as
// application/x-www-form-urlencoded, where every value is textual.
// RefreshToken is present in ONAPPINSTALL and is normally absent in other
// events.
type AppAuth struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        string `json:"expires_in"`
	Expires          string `json:"expires"`
	Scope            string `json:"scope"`
	Domain           string `json:"domain"`
	ServerEndpoint   string `json:"server_endpoint"`
	ClientEndpoint   string `json:"client_endpoint"`
	MemberID         string `json:"member_id"`
	UserID           string `json:"user_id"`
	ApplicationToken string `json:"application_token"`
	Status           string `json:"status"`
}

// VerifyApplicationToken reports whether the application_token of an incoming
// event matches the one saved during installation. Comparison is constant-time.
//
// Empty values never match: an event carrying no token must not pass
// verification against an unsaved token.
func (a *AppAuth) VerifyApplicationToken(saved string) bool {
	if a == nil || saved == "" || a.ApplicationToken == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a.ApplicationToken), []byte(saved)) == 1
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

	// EventHandlerID identifies the handler registration the portal called.
	EventHandlerID string `json:"event_handler_id"`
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

// ParseOnAppInstall parses an ONAPPINSTALL event payload in JSON format.
//
// Bitrix24 itself sends events as form data; use ParseOnAppInstallRequest for
// incoming HTTP requests and this function for payloads already stored as JSON.
func ParseOnAppInstall(payload []byte) (*OnAppInstallEvent, error) {
	var evt OnAppInstallEvent
	if err := json.Unmarshal(payload, &evt); err != nil {
		return nil, fmt.Errorf("b24gosdk: parse OnAppInstall: %w", err)
	}
	return &evt, nil
}

// ParseOnAppUninstall parses an ONAPPUNINSTALL event payload in JSON format.
//
// See ParseOnAppInstall on choosing between JSON and form parsing.
func ParseOnAppUninstall(payload []byte) (*OnAppUninstallEvent, error) {
	var evt OnAppUninstallEvent
	if err := json.Unmarshal(payload, &evt); err != nil {
		return nil, fmt.Errorf("b24gosdk: parse OnAppUninstall: %w", err)
	}
	return &evt, nil
}

// ParseOnAppInstallForm parses an ONAPPINSTALL event from form values with
// PHP-style keys, for example auth[access_token].
func ParseOnAppInstallForm(values url.Values) (*OnAppInstallEvent, error) {
	flat, groups, err := eventForm(values, "OnAppInstall")
	if err != nil {
		return nil, err
	}

	data := groups["data"]
	return &OnAppInstallEvent{
		Event:          flat["event"],
		TS:             flat["ts"],
		EventHandlerID: flat["event_handler_id"],
		Data: OnAppInstallData{
			Version:    data["VERSION"],
			Active:     data["ACTIVE"],
			Installed:  data["INSTALLED"],
			LanguageID: data["LANGUAGE_ID"],
		},
		Auth: appAuthFromForm(groups["auth"]),
	}, nil
}

// ParseOnAppUninstallForm parses an ONAPPUNINSTALL event from form values with
// PHP-style keys, for example auth[application_token].
func ParseOnAppUninstallForm(values url.Values) (*OnAppUninstallEvent, error) {
	flat, groups, err := eventForm(values, "OnAppUninstall")
	if err != nil {
		return nil, err
	}

	data := groups["data"]
	clean, _ := strconv.Atoi(data["CLEAN"])
	return &OnAppUninstallEvent{
		Event: flat["event"],
		TS:    flat["ts"],
		Data: OnAppUninstallData{
			LanguageID: data["LANGUAGE_ID"],
			Clean:      clean,
		},
		Auth: appAuthFromForm(groups["auth"]),
	}, nil
}

// ParseOnAppInstallRequest parses an ONAPPINSTALL event from an incoming HTTP
// request, choosing form or JSON parsing by Content-Type.
//
// The request body is limited to 1 MiB. Parsing does not authenticate the
// request: anyone can send it, with any member_id and client_endpoint. Verify
// AppAuth.ApplicationToken against the saved value with
// AppAuth.VerifyApplicationToken, and when there is no saved value yet — at the
// first install — or it does not match, check the event with VerifyAppAuth
// before storing anything from it.
func ParseOnAppInstallRequest(r *http.Request) (*OnAppInstallEvent, error) {
	if isJSONRequest(r) {
		payload, err := readLimitedBody(r)
		if err != nil {
			return nil, fmt.Errorf("b24gosdk: parse OnAppInstall: %w", err)
		}
		return ParseOnAppInstall(payload)
	}

	values, err := postFormValues(r)
	if err != nil {
		return nil, fmt.Errorf("b24gosdk: parse OnAppInstall: %w", err)
	}
	return ParseOnAppInstallForm(values)
}

// ParseOnAppUninstallRequest parses an ONAPPUNINSTALL event from an incoming
// HTTP request. See ParseOnAppInstallRequest for details.
func ParseOnAppUninstallRequest(r *http.Request) (*OnAppUninstallEvent, error) {
	if isJSONRequest(r) {
		payload, err := readLimitedBody(r)
		if err != nil {
			return nil, fmt.Errorf("b24gosdk: parse OnAppUninstall: %w", err)
		}
		return ParseOnAppUninstall(payload)
	}

	values, err := postFormValues(r)
	if err != nil {
		return nil, fmt.Errorf("b24gosdk: parse OnAppUninstall: %w", err)
	}
	return ParseOnAppUninstallForm(values)
}

func appAuthFromForm(auth map[string]string) AppAuth {
	return AppAuth{
		AccessToken:      auth["access_token"],
		RefreshToken:     auth["refresh_token"],
		ExpiresIn:        auth["expires_in"],
		Expires:          auth["expires"],
		Scope:            auth["scope"],
		Domain:           auth["domain"],
		ServerEndpoint:   auth["server_endpoint"],
		ClientEndpoint:   auth["client_endpoint"],
		MemberID:         auth["member_id"],
		UserID:           auth["user_id"],
		ApplicationToken: auth["application_token"],
		Status:           auth["status"],
	}
}

func eventForm(values url.Values, what string) (map[string]string, map[string]map[string]string, error) {
	flat, groups := splitFormValues(values)
	if len(flat) == 0 && len(groups) == 0 {
		return nil, nil, fmt.Errorf("b24gosdk: parse %s: empty form", what)
	}
	return flat, groups, nil
}

// splitFormValues splits form values into plain keys and one level of PHP-style
// groups: "auth[access_token]" becomes groups["auth"]["access_token"], while
// "event" stays in flat. Only the first value of every key is used.
func splitFormValues(values url.Values) (flat map[string]string, groups map[string]map[string]string) {
	flat = make(map[string]string)
	groups = make(map[string]map[string]string)

	for key, list := range values {
		if len(list) == 0 {
			continue
		}
		outer, inner, nested := splitFormKey(key)
		if !nested {
			flat[key] = list[0]
			continue
		}
		if groups[outer] == nil {
			groups[outer] = make(map[string]string)
		}
		groups[outer][inner] = list[0]
	}
	return flat, groups
}

func splitFormKey(key string) (outer, inner string, nested bool) {
	open := strings.IndexByte(key, '[')
	if open <= 0 || !strings.HasSuffix(key, "]") {
		return "", "", false
	}
	outer = key[:open]
	inner = key[open+1 : len(key)-1]
	if inner == "" {
		return "", "", false
	}
	return outer, inner, true
}

func isJSONRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return false
	}
	return mediaType == "application/json" || strings.HasSuffix(mediaType, "+json")
}

func readLimitedBody(r *http.Request) ([]byte, error) {
	if r == nil || r.Body == nil {
		return nil, fmt.Errorf("request has no body")
	}
	return io.ReadAll(http.MaxBytesReader(nil, r.Body, maxEventBodySize))
}

// postFormValues returns values sent in the request body only. Query string
// parameters are ignored on purpose: auth tokens must not travel in URLs.
func postFormValues(r *http.Request) (url.Values, error) {
	if r == nil {
		return nil, fmt.Errorf("nil request")
	}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(nil, r.Body, maxEventBodySize)
	}
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	return r.PostForm, nil
}
