// Package garmin is a client for Garmin's official Personal API
// (https://developer.garmin.com/gc-developer-program/personal/personal-api/).
//
// A Personal API key, created in Garmin Connect settings, is exchanged for a
// bearer token valid for up to 24 hours. There are no refresh tokens: a new
// token is obtained by exchanging the key again.
package garmin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBaseURL = "https://personal.connectapi.garmin.com"
	// BaseURLEnvVar overrides the API host, matching Garmin's own client.
	BaseURLEnvVar = "GARMIN_PERSONAL_API_BASE_URL"

	tokenPath = "/personalapitoken-service/personal-api/personal-api-key/token"
	// Exchange the key again when the token has less than this left, as
	// Garmin's reference client does.
	renewWindow = time.Hour
)

// ErrKeyRejected means Garmin refused the API key, usually because it expired
// or was deleted.
var ErrKeyRejected = errors.New("Garmin rejected the Personal API key (it may have expired or been deleted): " +
	"create a new one at " + KeyPageURL + " and run `garmin-go-mcp login`")

// Client makes authenticated calls to the Personal API. It resolves the key on
// every call, so `garmin-go-mcp login` and `logout` take effect on a running
// server immediately. Bearer tokens are kept in memory only.
type Client struct {
	BaseURL string
	KeyPath string

	hc *http.Client

	mu      sync.Mutex
	keyHash [32]byte // key the cached token was issued for
	token   string
	expires time.Time
}

func NewClient(keyPath string) *Client {
	base := os.Getenv(BaseURLEnvVar)
	if base == "" {
		base = DefaultBaseURL
	}
	return &Client{
		BaseURL: strings.TrimRight(base, "/"),
		KeyPath: keyPath,
		hc:      &http.Client{Timeout: 30 * time.Second},
	}
}

// bearer returns a bearer token, exchanging the key for a new one when there
// is none for the current key, it is about to expire, or force is set.
func (c *Client) bearer(ctx context.Context, force bool) (string, error) {
	key, err := ResolveKey(c.KeyPath)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256([]byte(key))

	c.mu.Lock()
	defer c.mu.Unlock()
	if !force && c.token != "" && h == c.keyHash && time.Until(c.expires) > renewWindow {
		return c.token, nil
	}
	token, expires, err := c.exchange(ctx, key)
	if err != nil {
		c.token = ""
		return "", err
	}
	c.keyHash, c.token, c.expires = h, token, expires
	return token, nil
}

// TokenExpiry exchanges the key if needed and reports when the current bearer
// token expires.
func (c *Client) TokenExpiry(ctx context.Context) (time.Time, error) {
	if _, err := c.bearer(ctx, false); err != nil {
		return time.Time{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.expires, nil
}

func (c *Client) exchange(ctx context.Context, key string) (string, time.Time, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+tokenPath, nil)
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Authorization", "ApiKey "+key)
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("exchanging API key: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("exchanging API key: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return "", time.Time{}, ErrKeyRejected
	case resp.StatusCode == http.StatusTooManyRequests:
		return "", time.Time{}, errors.New("Garmin is rate limiting API key exchanges (HTTP 429): try again later")
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return "", time.Time{}, fmt.Errorf("API key exchange returned HTTP %d: %s", resp.StatusCode, snippet(body))
	}
	token := strings.TrimSpace(string(body))
	if token == "" {
		return "", time.Time{}, errors.New("API key exchange returned an empty token")
	}
	expires := jwtExpiry(token)
	if expires.IsZero() {
		// Documented lifetime is 24 hours (or until the key expires).
		expires = time.Now().Add(24 * time.Hour)
	}
	return token, expires, nil
}

// Get fetches an API path and returns the raw JSON body. On a 401 it exchanges
// the key for a fresh token and retries once.
func (c *Client) Get(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	u := c.BaseURL + "/" + strings.TrimLeft(path, "/")
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	for attempt := 0; ; attempt++ {
		token, err := c.bearer(ctx, attempt > 0)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		resp, err := c.hc.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		switch {
		case resp.StatusCode == http.StatusUnauthorized && attempt == 0:
			continue
		case resp.StatusCode == http.StatusUnauthorized:
			return nil, fmt.Errorf("Garmin rejected a freshly issued token for %s (HTTP 401)", path)
		case resp.StatusCode == http.StatusTooManyRequests:
			return nil, errors.New("Garmin is rate limiting requests (HTTP 429): try again later")
		case resp.StatusCode >= 400:
			return nil, fmt.Errorf("Garmin API %s returned HTTP %d: %s", path, resp.StatusCode, snippet(body))
		case len(body) == 0:
			return json.RawMessage("null"), nil
		}
		return body, nil
	}
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}

// jwtExpiry reads the exp claim of a JWT without verifying it; only Garmin
// holds the signing key. It returns the zero time if there is none.
func jwtExpiry(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return time.Time{}
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}
	}
	var claims struct {
		Exp float64 `json:"exp"`
	}
	if json.Unmarshal(b, &claims) != nil || claims.Exp <= 0 {
		return time.Time{}
	}
	return time.Unix(int64(claims.Exp), 0)
}
