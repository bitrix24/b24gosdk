package b24gosdk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/bitrix24/b24gosdk/internal/rest"
)

// APIError represents an error returned by the Bitrix24 REST API.
type APIError struct {
	Code        string
	Description string
	HTTPStatus  int
	RawBody     string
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

type coreOptions struct {
	httpClient *http.Client
	retry      *RetryConfig
	authToken  string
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

// Core provides low-level REST calls.
type Core struct {
	client    *rest.Client
	authToken string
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

	return &Core{client: client, authToken: options.authToken}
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
	c.authToken = strings.TrimSpace(token)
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

// Call calls a REST method with JSON parameters and returns the full response,
// including the pagination metadata of list methods.
func (c *Core) Call(ctx context.Context, method string, params any) (*CallResult, error) {
	if c == nil || c.client == nil {
		return nil, fmt.Errorf("b24gosdk: core is nil")
	}
	if c.authToken != "" {
		var err error
		params, err = injectAuth(params, c.authToken)
		if err != nil {
			return nil, err
		}
	}
	res, err := c.client.Call(ctx, method, params)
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

// CallJSON calls a REST method with JSON parameters and returns only the result.
//
// Use Call when the pagination metadata of a list method is needed.
func (c *Core) CallJSON(ctx context.Context, method string, params any) (json.RawMessage, error) {
	res, err := c.Call(ctx, method, params)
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
	if c.authToken != "" {
		if params == nil {
			params = map[string]string{}
		}
		params["auth"] = c.authToken
	}
	res, err := c.client.CallMultipart(ctx, method, params, files)
	return res, wrapAPIError(err)
}

func wrapAPIError(err error) error {
	if err == nil {
		return nil
	}
	if apiErr, ok := err.(*rest.APIError); ok {
		return &APIError{
			Code:        apiErr.Code,
			Description: apiErr.Description,
			HTTPStatus:  apiErr.HTTPStatus,
			RawBody:     apiErr.RawBody,
		}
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
