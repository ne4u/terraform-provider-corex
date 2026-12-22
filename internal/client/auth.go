package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// loginResponse is the response from POST /auth/token.
type loginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	Role        string `json:"role"`
}

// newFormRequest creates an HTTP request with form-encoded body.
func newFormRequest(ctx context.Context, method, url string, formData url.Values) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req, nil
}

// loginLocked authenticates with username/password and stores the JWT.
// Caller must hold c.mu.
func (c *Client) loginLocked(ctx context.Context) error {
	if c.username == "" || c.password == "" {
		return fmt.Errorf("username and password are required for authentication")
	}

	formData := url.Values{
		"username": {c.username},
		"password": {c.password},
	}
	if c.totpCode != "" {
		if c.totpUsed {
			return fmt.Errorf("the session token expired or was rejected, and the configured TOTP code has already been used " +
				"(TOTP codes are single-use); use a pre-issued token for long runs, or re-run with a fresh TOTP code")
		}
		formData.Set("totp_code", c.totpCode)
	}

	fullURL := c.BaseURL + "/api/v1/auth/token"
	req, err := newFormRequest(ctx, http.MethodPost, fullURL, formData)
	if err != nil {
		return err
	}

	httpResp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(httpResp.Body)
		var errResp struct {
			Detail string `json:"detail"`
		}
		if json.Unmarshal(respBody, &errResp) == nil && errResp.Detail != "" {
			return fmt.Errorf("login failed (HTTP %d): %s", httpResp.StatusCode, errResp.Detail)
		}
		return fmt.Errorf("login failed (HTTP %d): %s", httpResp.StatusCode, string(respBody))
	}

	var resp loginResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return fmt.Errorf("failed to decode login response: %w", err)
	}

	c.accessToken = resp.AccessToken
	if c.totpCode != "" {
		c.totpUsed = true
	}
	c.tokenExpiry = refreshTime(resp.AccessToken, time.Now())
	return nil
}

// refreshTime returns when a token should be renewed: one minute before its
// "exp" claim (or halfway, for very short-lived tokens). If the expiry cannot
// be read, it falls back to 15 minutes; a 401 triggers a fresh login anyway.
func refreshTime(token string, now time.Time) time.Time {
	fallback := now.Add(15 * time.Minute)
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return fallback
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return fallback
	}
	var claims struct {
		Exp float64 `json:"exp"`
	}
	if json.Unmarshal(payload, &claims) != nil || claims.Exp == 0 {
		return fallback
	}
	exp := time.Unix(int64(claims.Exp), 0)
	lifetime := exp.Sub(now)
	if lifetime <= 0 {
		return now
	}
	margin := time.Minute
	if lifetime < 2*margin {
		margin = lifetime / 2
	}
	return exp.Add(-margin)
}
