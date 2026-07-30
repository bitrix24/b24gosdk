package b24gosdk

// Client is the main SDK entry point.
type Client struct {
	core        *Core
	ai          *AIScope
	app         *AppScope
	biconnector *BiconnectorScope
	bizproc     *BizprocScope
	booking     *BookingScope
	calendar    *CalendarScope
	catalog     *CatalogScope
	crm         *CRMScope
	user        *UserScope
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
	c := &Client{core: core}
	c.ai = newAIScope(core)
	c.app = newAppScope(core)
	c.biconnector = newBiconnectorScope(core)
	c.bizproc = newBizprocScope(core)
	c.booking = newBookingScope(core)
	c.calendar = newCalendarScope(core)
	c.catalog = newCatalogScope(core)
	c.crm = newCRMScope(core)
	c.user = newUserScope(core)
	return c
}

// Core returns low-level REST caller.
func (c *Client) Core() *Core { return c.core }

func (c *Client) AI() *AIScope                   { return c.ai }
func (c *Client) App() *AppScope                 { return c.app }
func (c *Client) Biconnector() *BiconnectorScope { return c.biconnector }
func (c *Client) Bizproc() *BizprocScope         { return c.bizproc }
func (c *Client) Booking() *BookingScope         { return c.booking }
func (c *Client) Calendar() *CalendarScope       { return c.calendar }
func (c *Client) Catalog() *CatalogScope         { return c.catalog }
func (c *Client) CRM() *CRMScope                 { return c.crm }
func (c *Client) User() *UserScope               { return c.user }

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
