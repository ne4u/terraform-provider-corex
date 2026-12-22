package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Client is the HTTP client for the coreX Manager API.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client

	// Auth
	username string
	password string
	totpCode string
	token    string

	// Internal
	mu           sync.Mutex
	accessToken  string
	tokenExpiry  time.Time
	useStaticTok bool
	// totpUsed records that the configured TOTP code has already been spent
	// on a login. TOTP codes are single-use, so it cannot be replayed.
	totpUsed bool

	// applyMu serializes config applies: Terraform creates resources in
	// parallel, and overlapping applies on the server would race.
	applyMu sync.Mutex
}

// APIError is returned for any HTTP response with status >= 400.
type APIError struct {
	StatusCode int
	Detail     string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API error (HTTP %d): %s", e.StatusCode, e.Detail)
}

// IsNotFound reports whether err is an API 404 for the object itself. A 404
// from the config apply (wrapped in ApplyError) does not count: the object
// change succeeded but the running config may not reflect it yet.
func IsNotFound(err error) bool {
	if IsApplyError(err) {
		return false
	}
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// currentToken returns the access token under the lock.
func (c *Client) currentToken() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.accessToken
}

// Config holds the provider configuration for the client.
type Config struct {
	Host     string
	Username string
	Password string
	TOTPCode string
	Token    string
	Insecure bool
}

// New creates a new Client from the given Config.
func New(cfg Config) (*Client, error) {
	baseURL := strings.TrimSuffix(cfg.Host, "/")
	if baseURL == "" {
		return nil, fmt.Errorf("host is required")
	}

	transport := &http.Transport{}
	if cfg.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}

	c := &Client{
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Transport: transport, Timeout: 60 * time.Second},
		username:   cfg.Username,
		password:   cfg.Password,
		totpCode:   cfg.TOTPCode,
		token:      cfg.Token,
	}

	if cfg.Token != "" {
		c.accessToken = cfg.Token
		c.useStaticTok = true
	}

	return c, nil
}

// EnsureToken makes sure we have a valid access token, logging in if needed.
func (c *Client) EnsureToken(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.useStaticTok {
		return nil
	}
	// If we have a token that's not near expiry, keep it.
	if c.accessToken != "" && time.Now().Before(c.tokenExpiry) {
		return nil
	}
	return c.loginLocked(ctx)
}

// do performs an HTTP request and decodes the response into out (if non-nil).
// It automatically adds the Authorization header and handles 401 re-auth.
func (c *Client) do(ctx context.Context, method, path string, body interface{}, out interface{}) error {
	if err := c.EnsureToken(ctx); err != nil {
		return err
	}

	usedToken := c.currentToken()
	resp, err := c.doRaw(ctx, method, path, body, usedToken)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// On 401, try to re-auth once (only in username/password mode).
	if resp.StatusCode == http.StatusUnauthorized && !c.useStaticTok {
		c.mu.Lock()
		// Another request may already have logged in again; only log in
		// if the token is still the one that was rejected.
		if c.accessToken == usedToken {
			if err := c.loginLocked(ctx); err != nil {
				c.mu.Unlock()
				return fmt.Errorf("re-authentication failed: %w", err)
			}
		}
		newToken := c.accessToken
		c.mu.Unlock()

		resp2, err := c.doRaw(ctx, method, path, body, newToken)
		if err != nil {
			return err
		}
		defer resp2.Body.Close()
		return c.decodeResponse(resp2, out)
	}

	return c.decodeResponse(resp, out)
}

// doRaw performs the raw HTTP request without auth retry logic.
func (c *Client) doRaw(ctx context.Context, method, path string, body interface{}, token string) (*http.Response, error) {
	fullURL := c.BaseURL + "/api/v1" + path

	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	return c.HTTPClient.Do(req)
}

// decodeResponse reads the HTTP response and decodes into out, or returns an error.
func (c *Client) decodeResponse(resp *http.Response, out interface{}) error {
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode >= 400 {
		var errResp struct {
			Detail string `json:"detail"`
		}
		if json.Unmarshal(respBody, &errResp) == nil && errResp.Detail != "" {
			return &APIError{StatusCode: resp.StatusCode, Detail: errResp.Detail}
		}
		return &APIError{StatusCode: resp.StatusCode, Detail: string(respBody)}
	}

	if out != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
	}
	return nil
}

// Get performs a GET request.
func (c *Client) Get(ctx context.Context, path string, out interface{}) error {
	return c.do(ctx, http.MethodGet, path, nil, out)
}

// Post performs a POST request with a JSON body.
func (c *Client) Post(ctx context.Context, path string, body, out interface{}) error {
	return c.do(ctx, http.MethodPost, path, body, out)
}

// Put performs a PUT request with a JSON body.
func (c *Client) Put(ctx context.Context, path string, body, out interface{}) error {
	return c.do(ctx, http.MethodPut, path, body, out)
}

// Delete performs a DELETE request.
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// PostNoApply performs a POST without triggering auto-apply (for MCP resources).
func (c *Client) PostNoApply(ctx context.Context, path string, body, out interface{}) error {
	return c.do(ctx, http.MethodPost, path, body, out)
}

// PutNoApply performs a PUT without triggering auto-apply (for MCP resources).
func (c *Client) PutNoApply(ctx context.Context, path string, body, out interface{}) error {
	return c.do(ctx, http.MethodPut, path, body, out)
}

// DeleteNoApply performs a DELETE without triggering auto-apply (for MCP resources).
func (c *Client) DeleteNoApply(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}
