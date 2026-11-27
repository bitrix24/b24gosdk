package b24gosdk

import (
	"fmt"
	"net/http"
	"net/url"
)

// AppRequest contains data Bitrix24 sends to an application page: both to the
// regular app page and to the installation page shown during setup.
//
// All values are strings, as delivered in the request. AuthID is the access
// token, RefreshID is the refresh token — store both to keep working with REST
// after the access token expires.
type AppRequest struct {
	Domain      string // DOMAIN: portal domain, host or host:port
	Protocol    string // PROTOCOL: "0" for http, "1" for https
	Lang        string // LANG
	AppSID      string // APP_SID
	AuthID      string // AUTH_ID: access token
	AuthExpires string // AUTH_EXPIRES: access token lifetime in seconds
	RefreshID   string // REFRESH_ID: refresh token
	MemberID    string // member_id
	Status      string // status

	// Fields below are sent by the portal in addition to the documented set.
	ServerEndpoint   string // SERVER_ENDPOINT: REST endpoint of the auth server
	ApplicationToken string // APPLICATION_TOKEN: token identifying events of this install
	ApplicationScope string // APPLICATION_SCOPE: granted scopes, comma separated
	Placement        string // PLACEMENT: where the app was opened
	PlacementOptions string // PLACEMENT_OPTIONS: raw JSON with placement details
}

// appRequestQueryFields are the fields Bitrix24 passes in the query string of an
// application page request. Everything else, including every credential, is
// read from the body only.
var appRequestQueryFields = []string{"DOMAIN", "PROTOCOL", "LANG", "APP_SID"}

// ParseAppRequest parses application data from an incoming HTTP request.
//
// The portal splits the data: DOMAIN, PROTOCOL, LANG and APP_SID arrive in the
// query string, while the tokens and the remaining fields arrive in the body.
// Credentials are therefore accepted from the body only — a token supplied in
// the query string is ignored, because URLs end up in server logs.
//
// The body is limited to 1 MiB.
//
// Parsing does not authenticate. Anyone can send this request to the
// application's handler, and every field in it, DOMAIN and member_id included,
// is whatever the sender put there. Call VerifyAppRequest before trusting it.
func ParseAppRequest(r *http.Request) (*AppRequest, error) {
	body, err := postFormValues(r)
	if err != nil {
		return nil, fmt.Errorf("b24gosdk: parse app request: %w", err)
	}

	values := make(url.Values, len(body)+len(appRequestQueryFields))
	for name, list := range body {
		values[name] = list
	}
	if r != nil && r.URL != nil {
		query := r.URL.Query()
		for _, name := range appRequestQueryFields {
			if values.Get(name) == "" && query.Get(name) != "" {
				values.Set(name, query.Get(name))
			}
		}
	}
	return ParseAppRequestForm(values)
}

// ParseAppRequestForm parses application POST data from form values.
//
// DOMAIN and AUTH_ID are required: without them no REST client can be built.
// DOMAIN is additionally checked to be a plain host, so that a forged request
// cannot turn it into an arbitrary URL. That check is about syntax only: any
// host passes it, so the result still has to go through VerifyAppRequest.
func ParseAppRequestForm(values url.Values) (*AppRequest, error) {
	req := &AppRequest{
		Domain:      values.Get("DOMAIN"),
		Protocol:    values.Get("PROTOCOL"),
		Lang:        values.Get("LANG"),
		AppSID:      values.Get("APP_SID"),
		AuthID:      values.Get("AUTH_ID"),
		AuthExpires: values.Get("AUTH_EXPIRES"),
		RefreshID:   values.Get("REFRESH_ID"),
		MemberID:    values.Get("member_id"),
		Status:      values.Get("status"),

		ServerEndpoint:   values.Get("SERVER_ENDPOINT"),
		ApplicationToken: values.Get("APPLICATION_TOKEN"),
		ApplicationScope: values.Get("APPLICATION_SCOPE"),
		Placement:        values.Get("PLACEMENT"),
		PlacementOptions: values.Get("PLACEMENT_OPTIONS"),
	}

	if req.Domain == "" {
		return nil, fmt.Errorf("b24gosdk: parse app request: DOMAIN is missing")
	}
	if !isPortalHost(req.Domain) {
		return nil, fmt.Errorf("b24gosdk: parse app request: DOMAIN is not a valid host")
	}
	if req.AuthID == "" {
		return nil, fmt.Errorf("b24gosdk: parse app request: AUTH_ID is missing")
	}
	return req, nil
}

// ClientEndpoint returns the REST endpoint built from the DOMAIN of the request.
// It is the portal the request claims to come from: trust it only after
// VerifyAppRequest.
//
// The scheme is always https: REST requires it, and a plain http call is
// rejected by Bitrix24 with INVALID_REQUEST. The PROTOCOL field is therefore
// parsed and kept for reference, but does not affect the endpoint.
func (r *AppRequest) ClientEndpoint() string {
	if r == nil || !isPortalHost(r.Domain) {
		return ""
	}
	return "https://" + r.Domain + "/rest/"
}

// NewClientFromAppRequest creates a client authorized by the access token of an
// application request.
//
// The client talks to the DOMAIN of the request. Pass only a request that
// VerifyAppRequest accepted: for a forged one the client would send the token
// — and, with WithTokenRefresher, every renewed token — to a host the sender
// chose, and return that host's answers as the portal's.
//
// Note that the access token lives about an hour. For long running work store
// AuthID and RefreshID and renew the token when it expires.
func NewClientFromAppRequest(req *AppRequest, opts ...Option) (*Client, error) {
	if req == nil {
		return nil, fmt.Errorf("b24gosdk: new client from app request: nil request")
	}
	endpoint := req.ClientEndpoint()
	if endpoint == "" {
		return nil, fmt.Errorf("b24gosdk: new client from app request: invalid DOMAIN")
	}
	if req.AuthID == "" {
		return nil, fmt.Errorf("b24gosdk: new client from app request: empty AUTH_ID")
	}
	return NewOAuthClient(endpoint, req.AuthID, opts...), nil
}

// isPortalHost reports whether domain looks like a bare host or host:port.
// It rejects anything that could change the shape of the built URL, such as
// slashes, spaces, credentials or query separators.
func isPortalHost(domain string) bool {
	if domain == "" || len(domain) > 253 {
		return false
	}
	for i := 0; i < len(domain); i++ {
		c := domain[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.', c == '-', c == ':':
		default:
			return false
		}
	}
	return true
}
