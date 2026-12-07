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

// authServers are the Bitrix24 authorization servers a token may be checked
// with: oauth.bitrix24.tech serves portals in Russia, oauth.bitrix.info the rest
// of the world. The list is fixed on purpose: the address that checks a request
// must not come from that request. A request may only choose which of these two
// to ask first.
var authServers = []string{
	"https://oauth.bitrix24.tech/rest/",
	"https://oauth.bitrix.info/rest/",
}

// maxAppInfoResponseSize limits how much of the authorization server answer is
// read.
const maxAppInfoResponseSize = 1 << 20

// ErrAppRequestNotVerified is returned by VerifyAppRequest and VerifyAppAuth
// when the authorization server knows the token, but the token belongs to
// another application, another portal or another installation than the request
// claims. Such a request is forged and must be rejected.
var ErrAppRequestNotVerified = errors.New("b24gosdk: app request does not match its token")

// AppInfo is what the Bitrix24 authorization server reports about the access
// token of an application request. Unlike the fields of AppRequest and AppAuth,
// it does not come from the sender of the request.
type AppInfo struct {
	ClientID       string // client_id of the application the token was issued to
	Scope          string // granted scopes, comma separated
	UserID         string // id of the user the token belongs to
	MemberID       string // install.member_id: the portal the application is installed on
	Domain         string // install.domain, or the host of install.client_endpoint when absent
	ClientEndpoint string // install.client_endpoint: REST endpoint of that portal
	Status         string // install.status: application status on the portal
	Installed      bool   // install.installed: whether installation has finished
}

// VerifyAppRequest checks an application page request against the Bitrix24
// authorization server and returns what the server knows about its token.
//
// ParseAppRequest only parses: every field of an application page request,
// DOMAIN and member_id included, is set by whoever sends it, and anyone can
// send it. Call VerifyAppRequest before trusting the request — before building
// a client with NewClientFromAppRequest, before answering on behalf of a portal
// or a user.
//
// The check sends AUTH_ID as app.info to an authorization server, never to the
// DOMAIN of the request, and requires that the token was issued to the
// application clientID, on the portal with the request's member_id and DOMAIN.
// A mismatch is reported as ErrAppRequestNotVerified. A token the server does
// not accept is reported as *APIError, so errors.Is(err, ErrExpiredToken) and
// similar checks work.
//
// The server is oauth.bitrix24.tech or oauth.bitrix.info. SERVER_ENDPOINT of the
// request picks which one is asked first, but only between these two; if the
// first does not recognise the token, the other is asked.
//
// Of the options only WithHTTPClient has an effect.
func VerifyAppRequest(ctx context.Context, req *AppRequest, clientID string, opts ...Option) (*AppInfo, error) {
	if req == nil {
		return nil, fmt.Errorf("b24gosdk: verify app request: nil request")
	}
	info, err := verifyToken(ctx, req.AuthID, req.MemberID, req.ServerEndpoint, clientID, opts)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(info.Domain, req.Domain) {
		return nil, fmt.Errorf("%w: DOMAIN differs", ErrAppRequestNotVerified)
	}
	return info, nil
}

// VerifyAppAuth checks the auth block of an application event against the
// Bitrix24 authorization server and returns what the server knows about its
// access token.
//
// It is meant above all for ONAPPINSTALL. Later events are verified with
// AppAuth.VerifyApplicationToken against the application_token saved at
// installation, but at installation there is nothing saved yet: anyone can send
// an install event, with any member_id and any client_endpoint. Storing those
// unchecked lets a forged install plant an address of the sender's choice for
// another portal. Call VerifyAppAuth before storing anything from the event.
//
// It requires that the token was issued to the application clientID, on the
// portal with the event's member_id and domain, and, when the event carries a
// client_endpoint, that it is the one the server reports. Errors are reported
// as by VerifyAppRequest, and the server is chosen the same way, by
// server_endpoint.
//
// Only an event that carries an access token can be checked this way.
//
// Of the options only WithHTTPClient has an effect.
func VerifyAppAuth(ctx context.Context, auth *AppAuth, clientID string, opts ...Option) (*AppInfo, error) {
	if auth == nil {
		return nil, fmt.Errorf("b24gosdk: verify app request: nil auth")
	}
	info, err := verifyToken(ctx, auth.AccessToken, auth.MemberID, auth.ServerEndpoint, clientID, opts)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(info.Domain, auth.Domain) {
		return nil, fmt.Errorf("%w: domain differs", ErrAppRequestNotVerified)
	}
	if auth.ClientEndpoint != "" && !sameEndpoint(auth.ClientEndpoint, info.ClientEndpoint) {
		return nil, fmt.Errorf("%w: client_endpoint differs", ErrAppRequestNotVerified)
	}
	return info, nil
}

// verifyToken asks app.info about accessToken and checks the parts common to
// every request: the application and the portal.
func verifyToken(ctx context.Context, accessToken, memberID, serverEndpoint, clientID string, opts []Option) (*AppInfo, error) {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return nil, fmt.Errorf("b24gosdk: verify app request: empty client_id")
	}
	if accessToken == "" {
		return nil, fmt.Errorf("b24gosdk: verify app request: empty access token")
	}
	if memberID == "" {
		return nil, fmt.Errorf("b24gosdk: verify app request: empty member_id")
	}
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

	var info *AppInfo
	var err error
	for _, server := range authServerOrder(serverEndpoint) {
		info, err = requestAppInfo(ctx, httpClient, server+"app.info", accessToken)
		if err == nil || !unknownToken(err) {
			break
		}
	}
	if err != nil {
		return nil, err
	}

	switch {
	case info.ClientID != clientID:
		return nil, fmt.Errorf("%w: client_id differs", ErrAppRequestNotVerified)
	case info.MemberID != memberID:
		return nil, fmt.Errorf("%w: member_id differs", ErrAppRequestNotVerified)
	case info.Domain == "":
		return nil, fmt.Errorf("%w: the server reported no domain", ErrAppRequestNotVerified)
	}
	return info, nil
}

// authServerOrder returns authServers with the one named by serverEndpoint
// first. A serverEndpoint that is not in the list changes nothing.
func authServerOrder(serverEndpoint string) []string {
	order := append([]string(nil), authServers...)
	for i, server := range order {
		if sameEndpoint(serverEndpoint, server) {
			order[0], order[i] = order[i], order[0]
			break
		}
	}
	return order
}

// unknownToken reports whether the server answered that it does not know the
// token, which is what a server of another region answers.
func unknownToken(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || errors.Is(err, ErrExpiredToken) {
		return false
	}
	return apiErr.HTTPStatus == http.StatusUnauthorized ||
		strings.EqualFold(apiErr.Code, "NO_AUTH_FOUND") || strings.EqualFold(apiErr.Code, "invalid_token")
}

// sameEndpoint compares two REST endpoints ignoring the case of scheme and host
// and a trailing slash.
func sameEndpoint(a, b string) bool {
	ua, errA := url.Parse(strings.TrimSpace(a))
	ub, errB := url.Parse(strings.TrimSpace(b))
	if errA != nil || errB != nil || ua.Host == "" || ub.Host == "" {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) &&
		strings.EqualFold(ua.Host, ub.Host) &&
		strings.TrimSuffix(ua.Path, "/") == strings.TrimSuffix(ub.Path, "/") &&
		ua.RawQuery == ub.RawQuery && ua.User == nil && ub.User == nil
}

func requestAppInfo(ctx context.Context, httpClient *http.Client, appInfoURL, accessToken string) (*AppInfo, error) {
	body := url.Values{"auth": {accessToken}}.Encode()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, appInfoURL, strings.NewReader(body))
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
	info := &AppInfo{
		ClientID:       scalarString(r.ClientID),
		Scope:          scalarString(r.Scope),
		UserID:         scalarString(r.UserID),
		MemberID:       scalarString(r.Install.MemberID),
		Domain:         scalarString(r.Install.Domain),
		ClientEndpoint: scalarString(r.Install.ClientEndpoint),
		Status:         scalarString(r.Install.Status),
		Installed:      scalarBool(r.Install.Installed),
	}
	if info.Domain == "" && info.ClientEndpoint != "" {
		// app.info is documented without install.domain; the host of the
		// endpoint the server reports is the same fact from the same source.
		if u, err := url.Parse(info.ClientEndpoint); err == nil {
			info.Domain = u.Host
		}
	}
	return info, nil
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
