package b24gosdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// authServerHosts are the Bitrix24 authorization servers VerifyAppRequest and
// VerifyAppAuth may ask about a token. Which of them serves a portal depends on
// the region of its license: oauth.bitrix24.tech in the Russian documentation,
// oauth.bitrix.info in the international one. The list is fixed on purpose: the
// address that checks a request must not come from that request. The request
// may only pick one of these hosts through its server_endpoint, and every one
// of them is a genuine Bitrix24 server that answers truthfully about the token.
var authServerHosts = []string{"oauth.bitrix24.tech", "oauth.bitrix.info"}

// defaultAuthServerHost is asked when the request names no known authorization
// server. It is the same server the oauth package uses by default.
const defaultAuthServerHost = "oauth.bitrix24.tech"

// maxAppInfoResponseSize limits how much of the authorization server answer is
// read.
const maxAppInfoResponseSize = 1 << 20

// ErrAppRequestNotVerified is returned by VerifyAppRequest and VerifyAppAuth
// when the authorization server knows the token, but the token belongs to
// another application, another portal or another installation than the request
// claims. Such a request is forged and must be rejected.
var ErrAppRequestNotVerified = errors.New("b24gosdk: app request does not match its token")

// AppInfo is what the Bitrix24 authorization server reports about the access
// token of an application request. Unlike the fields of AppRequest, it does not
// come from the sender of the request.
type AppInfo struct {
	ClientID       string // client_id of the application the token was issued to
	Scope          string // granted scopes, comma separated
	UserID         string // id of the user the token belongs to
	MemberID       string // install.member_id: the portal the application is installed on
	Domain         string // install.domain: domain of that portal
	ClientEndpoint string // install.client_endpoint: REST endpoint of that portal
	Status         string // install.status: application status on the portal
	Installed      bool   // install.installed: whether installation has finished
}

// VerifyAppRequest checks an application request against the Bitrix24
// authorization server and returns what the server knows about its token.
//
// ParseAppRequest only parses: every field of an application page request,
// DOMAIN and member_id included, is set by whoever sends it, and anyone can
// send it. Call VerifyAppRequest before trusting the request — before building
// a client with NewClientFromAppRequest, before answering on behalf of a portal
// or a user.
//
// The check sends AUTH_ID as app.info to a Bitrix24 authorization server, never
// to the DOMAIN of the request. The server is oauth.bitrix24.tech or
// oauth.bitrix.info: SERVER_ENDPOINT of the request picks between them, and any
// other value falls back to oauth.bitrix24.tech. The check requires that the
// token was issued to the application clientID, on the portal with the
// request's member_id and DOMAIN. A mismatch is reported as
// ErrAppRequestNotVerified. A token the server does not accept is reported as
// *APIError, so errors.Is(err, ErrExpiredToken) and similar checks work.
//
// Of the options only WithHTTPClient has an effect.
func VerifyAppRequest(ctx context.Context, req *AppRequest, clientID string, opts ...Option) (*AppInfo, error) {
	if req == nil {
		return nil, fmt.Errorf("b24gosdk: verify app request: nil request")
	}
	if strings.TrimSpace(clientID) == "" {
		return nil, fmt.Errorf("b24gosdk: verify app request: empty client_id")
	}
	if req.AuthID == "" {
		return nil, fmt.Errorf("b24gosdk: verify app request: empty AUTH_ID")
	}
	if req.MemberID == "" {
		return nil, fmt.Errorf("b24gosdk: verify app request: empty member_id")
	}

	info, err := checkAccessToken(ctx, req.AuthID, req.ServerEndpoint, clientID, req.MemberID, opts)
	if err != nil {
		return nil, err
	}
	if info.Domain == "" || !strings.EqualFold(info.Domain, req.Domain) {
		return nil, fmt.Errorf("%w: DOMAIN differs", ErrAppRequestNotVerified)
	}
	return info, nil
}

// VerifyAppAuth checks the auth block of an application event against the
// Bitrix24 authorization server and returns what the server knows about its
// access token.
//
// It is meant for ONAPPINSTALL. Events are verified by comparing
// application_token with the one saved at installation
// (AppAuth.VerifyApplicationToken), but at the first installation nothing is
// saved yet, and after an update the token changes. Without this check a forged
// ONAPPINSTALL would be stored as the installation of the portal with its
// member_id — together with a client_endpoint the sender chose, which every
// later background client would then call.
//
// The access token is sent as app.info to the authorization server picked the
// same way as in VerifyAppRequest: oauth.bitrix24.tech or oauth.bitrix.info by
// auth.server_endpoint, never the client_endpoint or domain of the event. The
// token must be issued to the application clientID on the portal with the
// event's member_id, and client_endpoint (and domain, when present) must be
// those of that portal. A mismatch is reported as ErrAppRequestNotVerified, a
// token the server does not accept as *APIError.
//
// After a successful check store AppInfo.ClientEndpoint, which comes from the
// authorization server, as the address for background work.
//
// Of the options only WithHTTPClient has an effect.
func VerifyAppAuth(ctx context.Context, auth *AppAuth, clientID string, opts ...Option) (*AppInfo, error) {
	if auth == nil {
		return nil, fmt.Errorf("b24gosdk: verify app auth: nil auth")
	}
	if strings.TrimSpace(clientID) == "" {
		return nil, fmt.Errorf("b24gosdk: verify app auth: empty client_id")
	}
	if auth.AccessToken == "" {
		return nil, fmt.Errorf("b24gosdk: verify app auth: empty access_token")
	}
	if auth.MemberID == "" {
		return nil, fmt.Errorf("b24gosdk: verify app auth: empty member_id")
	}
	if auth.ClientEndpoint == "" {
		return nil, fmt.Errorf("b24gosdk: verify app auth: empty client_endpoint")
	}

	info, err := checkAccessToken(ctx, auth.AccessToken, auth.ServerEndpoint, clientID, auth.MemberID, opts)
	if err != nil {
		return nil, err
	}
	if info.Domain == "" || (auth.Domain != "" && !strings.EqualFold(info.Domain, auth.Domain)) {
		return nil, fmt.Errorf("%w: domain differs", ErrAppRequestNotVerified)
	}
	expected := info.ClientEndpoint
	if expected == "" {
		expected = "https://" + info.Domain + "/rest/"
	}
	if !sameEndpoint(auth.ClientEndpoint, expected) {
		return nil, fmt.Errorf("%w: client_endpoint differs", ErrAppRequestNotVerified)
	}
	return info, nil
}

// checkAccessToken asks the authorization server about accessToken and
// requires that it was issued to clientID on the portal with memberID.
func checkAccessToken(ctx context.Context, accessToken, serverEndpoint, clientID, memberID string, opts []Option) (*AppInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	options := &coreOptions{}
	for _, opt := range opts {
		opt(options)
	}
	httpClient := options.httpClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}

	info, err := requestAppInfo(ctx, httpClient, appInfoURL(serverEndpoint), accessToken)
	if err != nil {
		return nil, err
	}

	switch {
	case info.ClientID != strings.TrimSpace(clientID):
		return nil, fmt.Errorf("%w: client_id differs", ErrAppRequestNotVerified)
	case info.MemberID != memberID:
		return nil, fmt.Errorf("%w: member_id differs", ErrAppRequestNotVerified)
	}
	return info, nil
}

// appInfoURL returns the app.info address of the authorization server named by
// serverEndpoint, if it is one of authServerHosts, and of the default server
// otherwise. Only the host is taken from serverEndpoint, and only after it
// matched the list: the rest of the address is fixed.
func appInfoURL(serverEndpoint string) string {
	host := defaultAuthServerHost
	if u, err := url.Parse(strings.TrimSpace(serverEndpoint)); err == nil && u.Scheme == "https" && u.User == nil {
		for _, known := range authServerHosts {
			if strings.EqualFold(u.Host, known) {
				host = known
				break
			}
		}
	}
	return "https://" + host + "/rest/app.info"
}

// sameEndpoint reports whether two REST endpoints are the same https address:
// host compared without case, a trailing slash of the path ignored.
func sameEndpoint(a, b string) bool {
	ua, errA := url.Parse(strings.TrimSpace(a))
	ub, errB := url.Parse(strings.TrimSpace(b))
	if errA != nil || errB != nil {
		return false
	}
	if ua.Scheme != "https" || ub.Scheme != "https" || ua.User != nil || ub.User != nil {
		return false
	}
	if ua.RawQuery != "" || ua.Fragment != "" || ua.Opaque != "" {
		return false
	}
	return strings.EqualFold(ua.Host, ub.Host) &&
		strings.TrimSuffix(ua.Path, "/") == strings.TrimSuffix(ub.Path, "/")
}

func requestAppInfo(ctx context.Context, httpClient *http.Client, endpoint, accessToken string) (*AppInfo, error) {
	body := url.Values{"auth": {accessToken}}.Encode()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("b24gosdk: verify app request: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("b24gosdk: verify app request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAppInfoResponseSize))
	if err != nil {
		return nil, fmt.Errorf("b24gosdk: verify app request: read response: %w", err)
	}

	var envelope struct {
		Result *struct {
			ClientID json.RawMessage `json:"client_id"`
			Scope    json.RawMessage `json:"scope"`
			UserID   json.RawMessage `json:"user_id"`
			Install  struct {
				MemberID       json.RawMessage `json:"member_id"`
				Domain         json.RawMessage `json:"domain"`
				ClientEndpoint json.RawMessage `json:"client_endpoint"`
				Status         json.RawMessage `json:"status"`
				Installed      json.RawMessage `json:"installed"`
			} `json:"install"`
		} `json:"result"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	decodeErr := json.Unmarshal(raw, &envelope)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 || (decodeErr == nil && envelope.Error != "") {
		return nil, &APIError{
			Code:        envelope.Error,
			Description: envelope.ErrorDescription,
			HTTPStatus:  resp.StatusCode,
			RawBody:     string(raw),
		}
	}
	if decodeErr != nil {
		return nil, fmt.Errorf("b24gosdk: verify app request: decode response: %w", decodeErr)
	}
	if envelope.Result == nil {
		return nil, fmt.Errorf("b24gosdk: verify app request: response has no result")
	}

	r := envelope.Result
	return &AppInfo{
		ClientID:       scalarString(r.ClientID),
		Scope:          scalarString(r.Scope),
		UserID:         scalarString(r.UserID),
		MemberID:       scalarString(r.Install.MemberID),
		Domain:         scalarString(r.Install.Domain),
		ClientEndpoint: scalarString(r.Install.ClientEndpoint),
		Status:         scalarString(r.Install.Status),
		Installed:      scalarBool(r.Install.Installed),
	}, nil
}

// scalarString returns a JSON string or number as text, and "" for anything
// else. Bitrix24 sends ids both ways.
func scalarString(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return n.String()
	}
	return ""
}

// scalarBool accepts true, 1, "Y", "1" and "true" as true.
func scalarBool(raw json.RawMessage) bool {
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b
	}
	switch strings.ToUpper(scalarString(raw)) {
	case "Y", "1", "TRUE":
		return true
	}
	return false
}
