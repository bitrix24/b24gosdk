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

// CallJSON calls a REST method with JSON parameters.
func (c *Core) CallJSON(ctx context.Context, method string, params any) (json.RawMessage, error) {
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
	res, err := c.client.CallJSON(ctx, method, params)
	return res, wrapAPIError(err)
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

func injectAuth(params any, token string) (any, error) {
	if params == nil {
		return map[string]any{"auth": token}, nil
	}

	switch v := params.(type) {
	case map[string]any:
		if v == nil {
			v = map[string]any{}
		}
		v["auth"] = token
		return v, nil
	case map[string]string:
		out := make(map[string]any, len(v)+1)
		for k, val := range v {
			out[k] = val
		}
		out["auth"] = token
		return out, nil
	default:
		return nil, fmt.Errorf("b24gosdk: oauth calls require params as map")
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
