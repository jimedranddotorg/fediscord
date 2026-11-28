// Package discord interacts with the Discord Mastodon connection authorization endpoint.
package discord

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jimed-rand/fediscord/pkg/config"
)

var (
	// ErrEmptyToken indicates an empty Discord token was supplied.
	ErrEmptyToken = errors.New("discord: token cannot be empty")

	// ErrInvalidTokenFormat indicates a token contains whitespace or unsupported prefixes.
	ErrInvalidTokenFormat = errors.New("discord: token format is invalid")

	// ErrBotTokenUnsupported indicates a Bot-prefixed token was supplied instead of a user token.
	ErrBotTokenUnsupported = errors.New("discord: bot tokens are not supported; provide your Discord user account token")

	// ErrMissingAuthURL indicates Discord returned a 2xx payload without an authorization URL.
	ErrMissingAuthURL = errors.New("discord: API response did not contain a valid authorization URL")
)

// APIError represents a structured HTTP error returned by the Discord API.
type APIError struct {
	StatusCode int
	Code       int
	Message    string
	RetryAfter float64
}

func (e *APIError) Error() string {
	switch e.StatusCode {
	case http.StatusUnauthorized:
		if e.Message != "" {
			return fmt.Sprintf("discord API 401 unauthorized (%s): token may be invalid or revoked", e.Message)
		}
		return "discord API 401 unauthorized: token may be invalid or revoked"
	case http.StatusTooManyRequests:
		if e.RetryAfter > 0 {
			return fmt.Sprintf("discord API 429 rate limited: retry after %.1fs", e.RetryAfter)
		}
		return "discord API 429 rate limited"
	default:
		if e.Message != "" && e.Code != 0 {
			return fmt.Sprintf("discord API HTTP %d (code %d): %s", e.StatusCode, e.Code, e.Message)
		}
		if e.Message != "" {
			return fmt.Sprintf("discord API HTTP %d: %s", e.StatusCode, e.Message)
		}
		return fmt.Sprintf("discord API HTTP %d (%s)", e.StatusCode, http.StatusText(e.StatusCode))
	}
}

type authorizationResponse struct {
	URL string `json:"url"`
}

type apiErrorPayload struct {
	Code       int     `json:"code"`
	Message    string  `json:"message"`
	RetryAfter float64 `json:"retry_after"`
}

// ClientConfig configures a Discord API client.
type ClientConfig struct {
	AuthorizeURL     string
	HTTPClient       *http.Client
	UserAgent        string
	MaxResponseBytes int64
}

// Client communicates with Discord's connections API.
type Client struct {
	authorizeURL     string
	httpClient       *http.Client
	userAgent        string
	maxResponseBytes int64
}

// NewClient constructs a Discord API client from ClientConfig and defaults.
func NewClient(cfg ClientConfig) *Client {
	defaults := config.DefaultSettings()

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaults.HTTPTimeout()}
	}

	maxBytes := cfg.MaxResponseBytes
	if maxBytes <= 0 {
		maxBytes = defaults.MaxResponseBytes
	}

	return &Client{
		authorizeURL:     cmp.Or(strings.TrimSpace(cfg.AuthorizeURL), defaults.DiscordAuthorizeURL),
		httpClient:       httpClient,
		userAgent:        cmp.Or(strings.TrimSpace(cfg.UserAgent), "fediscord"),
		maxResponseBytes: maxBytes,
	}
}

// SanitizeToken cleans accidental surrounding quotes/whitespace and rejects invalid or bot tokens.
func SanitizeToken(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = stripMatchingQuotes(cleaned)
	cleaned = strings.TrimSpace(cleaned)

	if cleaned == "" {
		return "", ErrEmptyToken
	}

	if strings.HasPrefix(strings.ToLower(cleaned), "bot ") {
		return "", ErrBotTokenUnsupported
	}

	if strings.ContainsAny(cleaned, " \t\r\n") {
		return "", fmt.Errorf("%w: token must not contain whitespace", ErrInvalidTokenFormat)
	}

	return cleaned, nil
}

func stripMatchingQuotes(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}

	return s
}

// GenerateConnectionURL requests Discord's Fediverse/Mastodon authorization URL for handle using token.
func (c *Client) GenerateConnectionURL(ctx context.Context, handle, token string) (string, error) {
	cleanToken, err := SanitizeToken(token)
	if err != nil {
		return "", err
	}

	cleanHandle := strings.TrimPrefix(strings.TrimSpace(handle), "@")
	if cleanHandle == "" {
		return "", errors.New("discord: Fediverse handle cannot be empty")
	}

	endpoint, err := url.Parse(c.authorizeURL)
	if err != nil {
		return "", fmt.Errorf("parsing Discord authorize URL: %w", err)
	}

	query := endpoint.Query()
	query.Set("handle", "@"+cleanHandle)
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return "", fmt.Errorf("constructing Discord request: %w", err)
	}
	req.Header.Set("authorization", cleanToken)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("contacting Discord API: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxResponseBytes))
	if err != nil {
		return "", fmt.Errorf("reading Discord API response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		var payload apiErrorPayload
		_ = json.Unmarshal(body, &payload)

		return "", &APIError{
			StatusCode: resp.StatusCode,
			Code:       payload.Code,
			Message:    strings.TrimSpace(payload.Message),
			RetryAfter: payload.RetryAfter,
		}
	}

	var result authorizationResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("parsing Discord API response: %w", err)
	}

	authURL := strings.TrimSpace(result.URL)
	if authURL == "" {
		return "", ErrMissingAuthURL
	}

	parsedOut, err := url.Parse(authURL)
	if err != nil || !strings.EqualFold(parsedOut.Scheme, "https") || parsedOut.Host == "" {
		return "", fmt.Errorf("%w: unexpected URL scheme or host", ErrMissingAuthURL)
	}

	return authURL, nil
}

// DefaultTimeout returns a fallback timeout when no client is configured.
func DefaultTimeout() time.Duration {
	return config.DefaultSettings().HTTPTimeout()
}
