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

// CallJSON calls a REST method with JSON parameters.
func (c *Client) CallJSON(ctx context.Context, method string, params any) (json.RawMessage, error) {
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

	return c.callWithRetry(ctx, method, func() (io.Reader, string, error) {
		return bytes.NewReader(bodyBytes), "application/json", nil
	})
}

// CallMultipart calls a REST method with multipart form data (for uploads).
func (c *Client) CallMultipart(ctx context.Context, method string, params map[string]string, files map[string]io.Reader) (json.RawMessage, error) {
	fileBytes := make(map[string][]byte, len(files))
	for field, r := range files {
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, fmt.Errorf("b24: read file %s: %w", field, err)
		}
		fileBytes[field] = b
	}

	return c.callWithRetry(ctx, method, func() (io.Reader, string, error) {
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
}

func (c *Client) callWithRetry(ctx context.Context, method string, bodyFactory func() (io.Reader, string, error)) (json.RawMessage, error) {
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

		var b24Err *APIError
		if errors.As(apiErr, &b24Err) && b24Err.Code == "QUERY_LIMIT_EXCEEDED" && attempt < cfg.MaxAttempts {
			time.Sleep(delay)
			delay = delay * 2
			if delay > cfg.MaxDelay {
				delay = cfg.MaxDelay
			}
			continue
		}

		return nil, apiErr
	}
}

func (c *Client) do(ctx context.Context, method string, body io.Reader, contentType string) (json.RawMessage, error) {
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: defaultTimeout}
	}

	url := buildURL(c.BaseURL, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return nil, fmt.Errorf("b24: build request: %w", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("b24: request failed: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("b24: read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &APIError{HTTPStatus: resp.StatusCode, RawBody: string(bodyBytes)}
	}

	var apiResp struct {
		Result           json.RawMessage `json:"result"`
		Error            string          `json:"error"`
		ErrorDescription string          `json:"error_description"`
	}

	if err := json.Unmarshal(bodyBytes, &apiResp); err != nil {
		return nil, fmt.Errorf("b24: decode response: %w", err)
	}

	if apiResp.Error != "" {
		return nil, &APIError{Code: apiResp.Error, Description: apiResp.ErrorDescription, HTTPStatus: resp.StatusCode, RawBody: string(bodyBytes)}
	}

	return apiResp.Result, nil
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
