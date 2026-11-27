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

// appInfoURL is where VerifyAppRequest asks about a token. It is a constant on
// purpose: the address that checks a request must not come from that request.
const appInfoURL = "https://oauth.bitrix24.tech/rest/app.info"

// maxAppInfoResponseSize limits how much of the authorization server answer is
// read.
const maxAppInfoResponseSize = 1 << 20

// ErrAppRequestNotVerified is returned by VerifyAppRequest when the
// authorization server knows the token, but the token belongs to another
// application, another portal or another installation than the request claims.
// Such a request is forged and must be rejected.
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
// The check sends AUTH_ID to the fixed address of the authorization server
// (oauth.bitrix24.tech) as app.info, never to the DOMAIN of the request, and
// requires that the token was issued to the application clientID, on the portal
// with the request's member_id and DOMAIN. A mismatch is reported as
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

	info, err := requestAppInfo(ctx, httpClient, req.AuthID)
	if err != nil {
		return nil, err
	}

	switch {
	case info.ClientID != strings.TrimSpace(clientID):
		return nil, fmt.Errorf("%w: client_id differs", ErrAppRequestNotVerified)
	case info.MemberID != req.MemberID:
		return nil, fmt.Errorf("%w: member_id differs", ErrAppRequestNotVerified)
	case info.Domain == "" || !strings.EqualFold(info.Domain, req.Domain):
		return nil, fmt.Errorf("%w: DOMAIN differs", ErrAppRequestNotVerified)
	}
	return info, nil
}

func requestAppInfo(ctx context.Context, httpClient *http.Client, accessToken string) (*AppInfo, error) {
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
