package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultAuthServer = "https://oauth.bitrix24.tech/oauth/token/"

// TokenResponse is returned by Bitrix24 OAuth server.
type TokenResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        int64  `json:"expires_in"`
	ClientEndpoint   string `json:"client_endpoint"`
	ServerEndpoint   string `json:"server_endpoint"`
	Domain           string `json:"domain"`
	MemberID         string `json:"member_id"`
	Scope            string `json:"scope"`
	Status           string `json:"status"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// Error represents OAuth errors returned by server.
type Error struct {
	Code        string
	Description string
}

func (e *Error) Error() string {
	if e.Description == "" {
		return fmt.Sprintf("b24 oauth: %s", e.Code)
	}
	return fmt.Sprintf("b24 oauth: %s: %s", e.Code, e.Description)
}

// Client handles OAuth token exchange and refresh.
type Client struct {
	ClientID     string
	ClientSecret string
	AuthServer   string
	HTTPClient   *http.Client
}

// Option configures OAuth client.
type Option func(*Client)

// WithAuthServer overrides OAuth server base URL.
func WithAuthServer(url string) Option {
	return func(c *Client) {
		c.AuthServer = url
	}
}

// WithHTTPClient sets custom HTTP client.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		c.HTTPClient = client
	}
}

// NewClient creates OAuth client.
func NewClient(clientID, clientSecret string, opts ...Option) *Client {
	c := &Client{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		AuthServer:   defaultAuthServer,
		HTTPClient:   &http.Client{Timeout: 30 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// AuthorizeURL builds the OAuth authorization URL for a portal.
func (c *Client) AuthorizeURL(portal string, state string, redirectURI string) string {
	portal = strings.TrimSpace(portal)
	if portal == "" {
		return ""
	}
	u := url.URL{
		Scheme: "https",
		Host:   portal,
		Path:   "/oauth/authorize/",
	}
	q := u.Query()
	q.Set("client_id", c.ClientID)
	if state != "" {
		q.Set("state", state)
	}
	if redirectURI != "" {
		q.Set("redirect_uri", redirectURI)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// ExchangeCode exchanges an authorization code for access/refresh tokens.
func (c *Client) ExchangeCode(ctx context.Context, code string) (*TokenResponse, error) {
	values := url.Values{}
	values.Set("grant_type", "authorization_code")
	values.Set("client_id", c.ClientID)
	values.Set("client_secret", c.ClientSecret)
	values.Set("code", code)
	return c.requestToken(ctx, values)
}

// RefreshToken refreshes access token using refresh token.
func (c *Client) RefreshToken(ctx context.Context, refreshToken string) (*TokenResponse, error) {
	values := url.Values{}
	values.Set("grant_type", "refresh_token")
	values.Set("client_id", c.ClientID)
	values.Set("client_secret", c.ClientSecret)
	values.Set("refresh_token", refreshToken)
	return c.requestToken(ctx, values)
}

func (c *Client) requestToken(ctx context.Context, values url.Values) (*TokenResponse, error) {
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	base := c.AuthServer
	if base == "" {
		base = defaultAuthServer
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}

	reqURL := base + "?" + values.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var payload TokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Error != "" {
		return nil, &Error{Code: payload.Error, Description: payload.ErrorDescription}
	}
	return &payload, nil
}
