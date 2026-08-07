package b24gosdk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bitrix24/b24gosdk/internal/rest"
)

// expiredTokenCode is the error code Bitrix24 returns for an outdated access
// token, along with HTTP status 401.
const expiredTokenCode = "expired_token"

// ValidationError names one field a REST 3.0 request was rejected over.
//
// REST 3.0 answers a bad request with a single generic code and message —
// BITRIX_REST_V3_EXCEPTION_VALIDATION_REQUESTVALIDATIONEXCEPTION, "Ошибка при
// валидации объекта запроса" — and puts the only part a caller can act on, the
// field, in a separate array. Without it the error says that something in the
// request was wrong but not what.
type ValidationError struct {
	Field   string
	Message string
}

// APIError represents an error returned by the Bitrix24 REST API.
type APIError struct {
	Code        string
	Description string
	HTTPStatus  int
	RawBody     string

	// Validation carries the per-field details of a REST 3.0 request
	// validation error. Empty for every other error and for all of REST v1,
	// which has no equivalent.
	Validation []ValidationError
}

func (e *APIError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("b24: http %d: %s", e.HTTPStatus, e.RawBody)
	}
	return fmt.Sprintf("b24: %s: %s", e.Code, e.Description)
}

// RetryConfig controls retry behavior for rate limit errors.
type RetryConfig struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

// TokenRefresher obtains a new access token. It is called by the SDK when the
// API reports that the current token has expired.
type TokenRefresher func(ctx context.Context) (accessToken string, err error)

type coreOptions struct {
	httpClient *http.Client
	retry      *RetryConfig
	authToken  string
	refresher  TokenRefresher
}

// Option configures SDK behavior.
type Option func(*coreOptions)

// WithHTTPClient sets a custom HTTP client.
func WithHTTPClient(client *http.Client) Option {
	return func(o *coreOptions) {
		o.httpClient = client
	}
}

// WithRetry sets retry policy for rate limit errors.
func WithRetry(cfg RetryConfig) Option {
	return func(o *coreOptions) {
		o.retry = &cfg
	}
}

// WithAccessToken injects OAuth access token into REST calls.
func WithAccessToken(token string) Option {
	return func(o *coreOptions) {
		o.authToken = strings.TrimSpace(token)
	}
}

// WithTokenRefresher enables automatic renewal of an expired access token.
//
// When a call fails with expired_token, the SDK calls refresh once, stores the
// returned token and repeats the call a single time. Renewal is not scheduled
// on a timer: the auth server must only be contacted when a token actually
// turns out to be expired.
//
// Concurrent calls that hit an expired token share one renewal, and a renewal
// that fails is not repeated for the same token, so that a broken authorization
// cannot flood the auth server.
//
// Use oauth.Refresher for a ready-made implementation that keeps track of the
// rotating refresh token.
func WithTokenRefresher(refresh TokenRefresher) Option {
	return func(o *coreOptions) {
		o.refresher = refresh
	}
}

// Core provides low-level REST calls.
type Core struct {
	client *rest.Client

	mu        sync.RWMutex
	authToken string

	refresher TokenRefresher

	// refreshMu serializes renewals; refreshErr remembers a failed renewal so
	// that waiting callers do not repeat it for the same token.
	refreshMu    sync.Mutex
	refreshErr   error
	refreshErrOn string
}

func newCore(baseURL string, opts ...Option) *Core {
	options := &coreOptions{}
	for _, opt := range opts {
		opt(options)
	}

	client := rest.NewClient(normalizeBaseURL(baseURL))
	if options.httpClient != nil {
		client.HTTPClient = options.httpClient
	}
	if options.retry != nil {
		client.Retry = rest.RetryConfig{
			MaxAttempts: options.retry.MaxAttempts,
			BaseDelay:   options.retry.BaseDelay,
			MaxDelay:    options.retry.MaxDelay,
		}
	}

	return &Core{client: client, authToken: options.authToken, refresher: options.refresher}
}

// BaseURL returns REST base URL.
func (c *Core) BaseURL() string {
	if c == nil || c.client == nil {
		return ""
	}
	return c.client.BaseURL
}

// SetAccessToken updates OAuth access token used in requests.
func (c *Core) SetAccessToken(token string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.authToken = strings.TrimSpace(token)
}

// AccessToken returns the OAuth access token currently used in requests.
func (c *Core) AccessToken() string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.authToken
}

// CallResult is a REST API response together with its pagination metadata.
//
// Next and Total are set by list methods: Total is the number of records
// matching the query, Next is the offset to pass to the following call.
// Both are nil when the response does not carry them.
type CallResult struct {
	Result json.RawMessage
	Next   *int
	Total  *int
	Time   json.RawMessage
}

// CallOption configures a single call.
type CallOption func(*callConfig)

type callConfig struct {
	idempotent bool
	timeout    time.Duration
}

// WithIdempotent declares that repeating this call cannot change the outcome, so
// the SDK may retry it after an AMBIGUOUS failure — a dial error, a timeout, an
// unreadable body, a 5xx with no error code — where it otherwise gives up.
//
// # Why this is opt-in
//
// After a network failure the SDK cannot tell whether the portal ran the call.
// Replaying crm.deal.add there would create a second deal, so by default an
// ambiguous failure is returned rather than retried, and only the
// provably-not-executed case (QUERY_LIMIT_EXCEEDED, which is the rate limiter
// refusing the call before it ran) is repeated. A universal caller cannot know
// which methods are idempotent — the method is a string — so it does not guess.
//
// Pass it for reads (*.get, *.list, *.fields) and for writes that are safe to
// repeat, such as an update that sets fields to fixed values. Do NOT pass it for
// *.add, and not for an update whose new value is derived from the old one.
//
//	res, err := client.Core().Call(ctx, "crm.deal.get",
//		map[string]any{"id": 42}, b24gosdk.WithIdempotent())
//
// # Why a walk is idempotent and the same method through Call is not
//
// Pages and Scan mark every page idempotent themselves — without it one dropped
// connection at page 40 abandons a 200-page scan the caller cannot resume — while
// Call(ctx, "crm.deal.list", …) does not, even though it is the very same method.
// The asymmetry is deliberate, and it is not about the name.
//
// A walk knows what it is doing by CONSTRUCTION. A Pager only ever re-issues the
// method it was built with, moving a cursor; there is no arrangement of options
// under which it writes anything. Call knows nothing: the method is a string it
// forwards, and "crm.deal.list" is not a fact about the call, it is text.
//
// Reading intent out of that text is the one thing this SDK will not do. A rule
// like "*.list is a read" would be a guess about every method family Bitrix24
// has shipped and every one it ships next, applied silently, on the side that
// creates duplicates when it is wrong. The universal caller is universal
// precisely because it does not interpret the name — so the caller, who knows
// which method they typed, says it.
func WithIdempotent() CallOption {
	return func(c *callConfig) { c.idempotent = true }
}

// WithTimeout bounds ONE call: everything the SDK does to answer it, retries
// and their backoff included, and a token renewal if one turns out to be
// needed.
//
// # Why a per-call timeout, when a context already exists
//
// Because inside a walk there is no per-call context to set. Pages and Scan take
// one ctx for the whole loop and issue a request per page, so bounding that ctx
// bounds the ENTIRE export — a 200-page scan then has to guess its own total
// duration up front — while leaving it unbounded lets one hung page hang the
// export forever. There is no way to say "this export may take as long as it
// takes, but no single page may stall for more than 30s" without an option that
// travels down to the individual call. That is what this is for, and it reaches
// a walk through WithCallOptions.
//
//	pager, err := client.Core().Scan("crm.deal.list", nil,
//		b24gosdk.WithCallOptions(b24gosdk.WithTimeout(30*time.Second)))
//
// A client-wide bound already exists and is a different thing:
// WithHTTPClient(&http.Client{Timeout: d}) limits each HTTP request separately,
// so a call retried three times can still take 3d. This limits the call.
//
// A timeout that fires ends the call with context.DeadlineExceeded, which — like
// any ambiguous failure — does NOT say whether the portal ran it. Do not treat
// it as "nothing happened" for a write.
//
// Zero or negative means no bound, which is the default.
func WithTimeout(d time.Duration) CallOption {
	return func(c *callConfig) { c.timeout = d }
}

func newCallConfig(opts []CallOption) callConfig {
	var cc callConfig
	for _, o := range opts {
		if o != nil {
			o(&cc)
		}
	}
	return cc
}

// Call calls a REST method with JSON parameters and returns the full response,
// including the pagination metadata of list methods.
//
// An ambiguous network failure is NOT retried unless the call is marked with
// WithIdempotent; see that option for why.
func (c *Core) Call(ctx context.Context, method string, params any, opts ...CallOption) (*CallResult, error) {
	if c == nil || c.client == nil {
		return nil, fmt.Errorf("b24gosdk: core is nil")
	}
	cc := newCallConfig(opts)
	if cc.timeout > 0 {
		// Derived once, so the bound covers the whole call: the attempt, its
		// retries, and a token renewal and replay if one is needed. A deadline
		// re-derived per attempt would let a call with three retries take three
		// times what the caller asked for.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cc.timeout)
		defer cancel()
	}

	token := c.AccessToken()
	res, err := c.callJSON(ctx, method, params, token, cc.idempotent)
	if err == nil || !c.renewable(err, token) {
		return res, err
	}

	if err := c.renewAccessToken(ctx, token); err != nil {
		return nil, err
	}
	return c.callJSON(ctx, method, params, c.AccessToken(), cc.idempotent)
}

// CallJSON calls a REST method with JSON parameters and returns only the result.
//
// Use Call when the pagination metadata of a list method is needed.
func (c *Core) CallJSON(ctx context.Context, method string, params any, opts ...CallOption) (json.RawMessage, error) {
	res, err := c.Call(ctx, method, params, opts...)
	if err != nil {
		return nil, err
	}
	return res.Result, nil
}

// CallMultipart calls a REST method with multipart form data (uploads).
func (c *Core) CallMultipart(ctx context.Context, method string, params map[string]string, files map[string]io.Reader) (json.RawMessage, error) {
	if c == nil || c.client == nil {
		return nil, fmt.Errorf("b24gosdk: core is nil")
	}

	token := c.AccessToken()
	if c.refresher == nil {
		return c.callMultipart(ctx, method, params, files, token)
	}

	// Buffer the files: an io.Reader is consumed by the first attempt, and a
	// call repeated after renewal would otherwise upload nothing.
	buffered, err := bufferFiles(files)
	if err != nil {
		return nil, err
	}

	res, err := c.callMultipart(ctx, method, params, readersOf(buffered), token)
	if err == nil || !c.renewable(err, token) {
		return res, err
	}

	if err := c.renewAccessToken(ctx, token); err != nil {
		return nil, err
	}
	return c.callMultipart(ctx, method, params, readersOf(buffered), c.AccessToken())
}

func (c *Core) callJSON(ctx context.Context, method string, params any, token string, idempotent bool) (*CallResult, error) {
	if token != "" {
		var err error
		params, err = injectAuth(params, token)
		if err != nil {
			return nil, err
		}
	}

	res, err := c.client.Call(ctx, method, params, idempotent)
	if err != nil {
		return nil, wrapAPIError(err)
	}
	return &CallResult{
		Result: res.Result,
		Next:   res.Next,
		Total:  res.Total,
		Time:   res.Time,
	}, nil
}

func (c *Core) callMultipart(ctx context.Context, method string, params map[string]string, files map[string]io.Reader, token string) (json.RawMessage, error) {
	if token != "" {
		// The caller's map is left untouched: it must not receive the token.
		withAuth := make(map[string]string, len(params)+1)
		for key, value := range params {
			withAuth[key] = value
		}
		withAuth["auth"] = token
		params = withAuth
	}

	res, err := c.client.CallMultipart(ctx, method, params, files)
	return res, wrapAPIError(err)
}

// renewable reports whether err means the access token used for the call has
// expired and a renewal can be attempted.
func (c *Core) renewable(err error, token string) bool {
	if c.refresher == nil || token == "" {
		return false
	}
	apiErr, ok := err.(*APIError)
	return ok && apiErr.Code == expiredTokenCode
}

// renewAccessToken renews the token exactly once for a given stale value, even
// when many calls fail at the same time.
func (c *Core) renewAccessToken(ctx context.Context, staleToken string) error {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	// Another call may have renewed the token while this one waited.
	if c.AccessToken() != staleToken {
		return nil
	}
	// A renewal for this very token has already failed; repeating it would only
	// add load on the auth server, which risks the app being blocked.
	if c.refreshErr != nil && c.refreshErrOn == staleToken {
		return c.refreshErr
	}

	token, err := c.refresher(ctx)
	if err != nil {
		c.refreshErr = err
		c.refreshErrOn = staleToken
		return err
	}
	if strings.TrimSpace(token) == "" {
		err := fmt.Errorf("b24gosdk: token refresher returned an empty access token")
		c.refreshErr = err
		c.refreshErrOn = staleToken
		return err
	}

	c.refreshErr = nil
	c.refreshErrOn = ""
	c.SetAccessToken(token)
	return nil
}

func bufferFiles(files map[string]io.Reader) (map[string][]byte, error) {
	buffered := make(map[string][]byte, len(files))
	for field, reader := range files {
		data, err := io.ReadAll(reader)
		if err != nil {
			return nil, fmt.Errorf("b24gosdk: read file %s: %w", field, err)
		}
		buffered[field] = data
	}
	return buffered, nil
}

func readersOf(buffered map[string][]byte) map[string]io.Reader {
	if buffered == nil {
		return nil
	}
	files := make(map[string]io.Reader, len(buffered))
	for field, data := range buffered {
		files[field] = bytes.NewReader(data)
	}
	return files
}

func wrapAPIError(err error) error {
	if err == nil {
		return nil
	}
	if apiErr, ok := err.(*rest.APIError); ok {
		out := &APIError{
			Code:        apiErr.Code,
			Description: apiErr.Description,
			HTTPStatus:  apiErr.HTTPStatus,
			RawBody:     apiErr.RawBody,
		}
		for _, item := range apiErr.Validation {
			out.Validation = append(out.Validation, ValidationError{Field: item.Field, Message: item.Message})
		}
		return out
	}
	return err
}

// injectAuth returns a copy of params with the OAuth token added.
//
// The caller's value is never modified: mutating it would leak the token into
// data the caller may log or reuse.
func injectAuth(params any, token string) (any, error) {
	switch v := params.(type) {
	case nil:
		return map[string]any{"auth": token}, nil
	case map[string]any:
		out := make(map[string]any, len(v)+1)
		for key, val := range v {
			out[key] = val
		}
		out["auth"] = token
		return out, nil
	case map[string]string:
		out := make(map[string]any, len(v)+1)
		for key, val := range v {
			out[key] = val
		}
		out["auth"] = token
		return out, nil
	default:
		// Structs and other values are round-tripped through JSON, so that
		// typed parameters work the same way as maps.
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("b24gosdk: marshal params: %w", err)
		}
		out := map[string]any{}
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("b24gosdk: params must encode to a JSON object: %w", err)
		}
		out["auth"] = token
		return out, nil
	}
}

func normalizeBaseURL(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return ""
	}
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	return baseURL
}
