package b24gosdk

// Client is the main SDK entry point.
//
// Core can call any REST method by name. Typed method packages also take
// a Core, so all calls share the client's transport and authorization state.
//
//	res, err := client.Core().Call(ctx, "crm.deal.add", map[string]any{
//		"fields": map[string]any{"TITLE": "New Deal"},
//	})
type Client struct {
	core *Core
}

// NewClient creates a client for inbound webhook URL.
//
// The webhook secret is part of the URL, so no token handling is involved.
func NewClient(webhookURL string, opts ...Option) *Client {
	core := newCore(webhookURL, opts...)
	return newClientWithCore(core)
}

// NewOAuthClient creates a client for OAuth access token and client endpoint.
//
// The endpoint is the client_endpoint of the portal, for example
// https://portal.bitrix24.com/rest/. Since an access token expires in about an
// hour, pass WithTokenRefresher for long running work.
func NewOAuthClient(clientEndpoint, accessToken string, opts ...Option) *Client {
	opts = append(opts, WithAccessToken(accessToken))
	core := newCore(clientEndpoint, opts...)
	return newClientWithCore(core)
}

func newClientWithCore(core *Core) *Client {
	return &Client{core: core}
}

// Core returns the REST caller every method goes through.
func (c *Client) Core() *Core { return c.core }

// SetAccessToken updates OAuth access token used by the client.
//
// It is safe to call while requests are in flight. With WithTokenRefresher
// enabled the SDK keeps the token up to date on its own.
func (c *Client) SetAccessToken(token string) {
	if c == nil || c.core == nil {
		return
	}
	c.core.SetAccessToken(token)
}
