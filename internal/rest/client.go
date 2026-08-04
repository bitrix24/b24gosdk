package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultTimeout = 30 * time.Second

// Client is a minimal Bitrix24 REST API client for inbound webhooks.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	Retry      RetryConfig
}

// RetryConfig controls retry behavior for rate limit errors.
type RetryConfig struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

// Response is a parsed REST API response.
//
// Next and Total are set by list methods: Total is the number of records
// matching the query, Next is the offset to request the following page.
// Both are nil when the response does not carry them.
type Response struct {
	Result json.RawMessage
	Next   *int
	Total  *int
	Time   json.RawMessage
}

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

// NewClient creates a client with default settings.
func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL: normalizeBaseURL(baseURL),
		HTTPClient: &http.Client{
			Timeout: defaultTimeout,
		},
		Retry: RetryConfig{
			MaxAttempts: 4,
			BaseDelay:   1 * time.Second,
			MaxDelay:    8 * time.Second,
		},
	}
}

// Call calls a REST method with JSON parameters and returns the full response.
//
// idempotent tells the retry logic whether replaying this call is safe; see
// retryable.
func (c *Client) Call(ctx context.Context, method string, params any, idempotent bool) (*Response, error) {
	var bodyBytes []byte
	if params == nil {
		bodyBytes = []byte("{}")
	} else {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, fmt.Errorf("b24: marshal params: %w", err)
		}
		bodyBytes = b
	}

	return c.callWithRetry(ctx, method, idempotent, func() (io.Reader, string, error) {
		return bytes.NewReader(bodyBytes), "application/json", nil
	})
}

// CallJSON calls a REST method with JSON parameters and returns only the result.
func (c *Client) CallJSON(ctx context.Context, method string, params any, idempotent bool) (json.RawMessage, error) {
	resp, err := c.Call(ctx, method, params, idempotent)
	if err != nil {
		return nil, err
	}
	return resp.Result, nil
}

// CallMultipart calls a REST method with multipart form data (for uploads).
func (c *Client) CallMultipart(ctx context.Context, method string, params map[string]string, files map[string]io.Reader) (json.RawMessage, error) {
	// Files are buffered once so that a retried attempt can rebuild the body:
	// an io.Reader can only be consumed a single time.
	fileBytes := make(map[string][]byte, len(files))
	for field, r := range files {
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, fmt.Errorf("b24: read file %s: %w", field, err)
		}
		fileBytes[field] = b
	}

	// An upload is a write, and an ambiguous failure after the bytes reached the
	// portal would leave a second copy behind. Only the provably-not-executed
	// class is retried here.
	resp, err := c.callWithRetry(ctx, method, false, func() (io.Reader, string, error) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)

		for k, v := range params {
			if err := w.WriteField(k, v); err != nil {
				return nil, "", fmt.Errorf("b24: write field %s: %w", k, err)
			}
		}

		for field, data := range fileBytes {
			fw, err := w.CreateFormFile(field, "upload.bin")
			if err != nil {
				return nil, "", fmt.Errorf("b24: create form file %s: %w", field, err)
			}
			if _, err := fw.Write(data); err != nil {
				return nil, "", fmt.Errorf("b24: write form file %s: %w", field, err)
			}
		}

		if err := w.Close(); err != nil {
			return nil, "", fmt.Errorf("b24: close multipart writer: %w", err)
		}

		return bytes.NewReader(buf.Bytes()), w.FormDataContentType(), nil
	})
	if err != nil {
		return nil, err
	}
	return resp.Result, nil
}

// retryable decides whether a failed attempt may be repeated.
//
// The distinction that matters is not "transient vs permanent" but "did the
// request execute?", because a repeat of a call that DID execute duplicates
// whatever it wrote. Two classes:
//
//   - PROVABLY NOT EXECUTED. QUERY_LIMIT_EXCEEDED is the rate limiter refusing
//     the call before the portal ran it, so replaying it cannot double anything.
//     Retried always, whatever the method does.
//
//   - AMBIGUOUS. A dial failure, a timeout, a body that could not be read, a
//     5xx carrying no error code: the request may have reached the portal and
//     run. Replaying a crm.deal.add here creates a second deal. Retried ONLY
//     when the caller has declared the call safe to replay.
//
// A universal caller cannot know which methods are idempotent — the method is a
// string — so it does not guess. The default is the conservative one.
//
// A 2xx whose body does not parse is deliberately NOT retried: the call ran, the
// portal answered, and repeating it would run it again for a reply that is
// unlikely to become parseable.
func retryable(err error, idempotent bool) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		// No HTTP status at all: dial, TLS, timeout, body read. Ambiguous.
		return idempotent
	}
	if apiErr.Code == "QUERY_LIMIT_EXCEEDED" {
		return true
	}
	// A 5xx with no code in the body is usually a proxy or gateway, not the
	// portal answering — so whether the call ran is unknown.
	if apiErr.Code == "" && apiErr.HTTPStatus >= 500 {
		return idempotent
	}
	return false
}

func (c *Client) callWithRetry(ctx context.Context, method string, idempotent bool, bodyFactory func() (io.Reader, string, error)) (*Response, error) {
	cfg := c.Retry
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = 1
	}
	if cfg.BaseDelay <= 0 {
		cfg.BaseDelay = 1 * time.Second
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = 8 * time.Second
	}

	attempt := 0
	delay := cfg.BaseDelay
	for {
		attempt++

		body, contentType, err := bodyFactory()
		if err != nil {
			return nil, err
		}

		result, apiErr := c.do(ctx, method, body, contentType)
		if apiErr == nil {
			return result, nil
		}

		if attempt < cfg.MaxAttempts && retryable(apiErr, idempotent) {
			if err := sleepContext(ctx, delay); err != nil {
				return nil, err
			}
			delay = delay * 2
			if delay > cfg.MaxDelay {
				delay = cfg.MaxDelay
			}
			continue
		}

		return nil, apiErr
	}
}

func (c *Client) do(ctx context.Context, method string, body io.Reader, contentType string) (*Response, error) {
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: defaultTimeout}
	}

	url := buildURL(c.BaseURL, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return nil, fmt.Errorf("b24: build request for %s: %w", method, scrubURL(err))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("b24: request %s failed: %w", method, scrubURL(err))
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("b24: read response: %w", scrubURL(err))
	}

	var apiResp envelope
	unmarshalErr := json.Unmarshal(bodyBytes, &apiResp)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Bitrix24 reports errors with real HTTP statuses and puts the code in
		// the body: QUERY_LIMIT_EXCEEDED comes with 503, expired_token with 401.
		apiErr := &APIError{HTTPStatus: resp.StatusCode, RawBody: string(bodyBytes)}
		if unmarshalErr == nil {
			apiErr.Code = apiResp.Error
			apiErr.Description = apiResp.ErrorDescription
		}
		return nil, apiErr
	}

	if unmarshalErr != nil {
		return nil, fmt.Errorf("b24: decode response: %w", unmarshalErr)
	}

	if apiResp.Error != "" {
		return nil, &APIError{Code: apiResp.Error, Description: apiResp.ErrorDescription, HTTPStatus: resp.StatusCode, RawBody: string(bodyBytes)}
	}

	return &Response{
		Result: apiResp.Result,
		Next:   optionalInt(apiResp.Next),
		Total:  optionalInt(apiResp.Total),
		Time:   apiResp.Time,
	}, nil
}

type envelope struct {
	Result           json.RawMessage `json:"result"`
	Next             json.RawMessage `json:"next"`
	Total            json.RawMessage `json:"total"`
	Time             json.RawMessage `json:"time"`
	Error            string          `json:"error"`
	ErrorDescription string          `json:"error_description"`
}

// optionalInt reads a numeric metadata field. A missing or unexpected value
// yields nil: response metadata must never fail an otherwise valid call.
func optionalInt(raw json.RawMessage) *int {
	if len(raw) == 0 {
		return nil
	}
	// A pointer target maps JSON null to nil instead of to zero.
	var n *int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if parsed, err := strconv.Atoi(s); err == nil {
			return &parsed
		}
	}
	return nil
}

// scrubURL removes the request URL from transport errors. The URL carries the
// webhook secret, so it must never reach logs through an error message.
func scrubURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return urlErr.Err
	}
	return err
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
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

func buildURL(baseURL, method string) string {
	method = strings.TrimSpace(method)
	method = strings.TrimPrefix(method, "/")
	if strings.HasSuffix(method, ".json") {
		return baseURL + method
	}
	return baseURL + method + ".json"
}
