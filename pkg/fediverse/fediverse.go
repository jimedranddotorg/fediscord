// Package fediverse validates Fediverse handles and probes Mastodon-compatible instances.
package fediverse

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jimed-rand/fediscord/pkg/config"
)

var (
	// ErrInvalidHandle indicates that a Fediverse handle does not match username@instance.domain.
	ErrInvalidHandle = errors.New("fediverse: invalid handle format (expected username@instance.domain)")

	// ErrIncompatiblePlatform indicates an instance runs software known not to expose the Mastodon API.
	ErrIncompatiblePlatform = errors.New("fediverse: instance uses an incompatible non-Mastodon API")

	// ErrInvalidInstanceResponse indicates the remote instance did not return a valid Mastodon v1 instance payload.
	ErrInvalidInstanceResponse = errors.New("fediverse: invalid Mastodon API v1 instance response")
)

var (
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]*$`)
	domainRegex   = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$`)
)

// InstanceInfo describes metadata returned by /api/v1/instance.
type InstanceInfo struct {
	URI     string `json:"uri"`
	Title   string `json:"title"`
	Version string `json:"version"`
}

// ClientConfig configures a Fediverse API client.
type ClientConfig struct {
	HTTPClient            *http.Client
	Scheme                string
	UserAgent             string
	MaxResponseBytes      int64
	IncompatiblePlatforms []string
}

// Client probes Fediverse instances for Mastodon API compatibility.
type Client struct {
	httpClient            *http.Client
	scheme                string
	userAgent             string
	maxResponseBytes      int64
	incompatiblePlatforms []string
}

// NewClient creates a Client using settings and optional overrides.
func NewClient(cfg ClientConfig) *Client {
	defaults := config.DefaultSettings()

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	platforms := cfg.IncompatiblePlatforms
	if len(platforms) == 0 {
		platforms = defaults.IncompatiblePlatforms
	}

	normalizedPlatforms := make([]string, 0, len(platforms))
	for _, p := range platforms {
		if trimmed := strings.TrimSpace(strings.ToLower(p)); trimmed != "" {
			normalizedPlatforms = append(normalizedPlatforms, trimmed)
		}
	}

	maxBytes := cfg.MaxResponseBytes
	if maxBytes <= 0 {
		maxBytes = defaults.MaxResponseBytes
	}

	return &Client{
		httpClient:            httpClient,
		scheme:                cmp.Or(strings.TrimSpace(cfg.Scheme), defaults.FediverseScheme),
		userAgent:             cmp.Or(strings.TrimSpace(cfg.UserAgent), "fediscord"),
		maxResponseBytes:      maxBytes,
		incompatiblePlatforms: normalizedPlatforms,
	}
}

// ValidateHandle validates and normalizes a Fediverse handle into username@instance.domain without a leading @.
func ValidateHandle(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "@")

	username, domain, ok := strings.Cut(trimmed, "@")
	if !ok || strings.Contains(domain, "@") {
		return "", ErrInvalidHandle
	}

	domain = strings.ToLower(strings.TrimSpace(domain))
	if !usernameRegex.MatchString(username) || strings.Contains(username, "..") {
		return "", ErrInvalidHandle
	}

	if !domainRegex.MatchString(domain) {
		return "", ErrInvalidHandle
	}

	return username + "@" + domain, nil
}

// ExtractInstance extracts the instance domain from a validated Fediverse handle.
func ExtractInstance(handle string) string {
	cleaned := strings.TrimPrefix(strings.TrimSpace(handle), "@")
	_, domain, ok := strings.Cut(cleaned, "@")
	if !ok {
		return ""
	}

	return strings.ToLower(domain)
}

// CheckInstance queries /api/v1/instance on the target host and checks Mastodon API compatibility.
func (c *Client) CheckInstance(ctx context.Context, instance string) (InstanceInfo, error) {
	host := strings.ToLower(strings.TrimSpace(instance))
	if host == "" || !domainRegex.MatchString(host) {
		return InstanceInfo{}, fmt.Errorf("%w: invalid instance host %q", ErrInvalidHandle, instance)
	}

	endpoint := (&url.URL{
		Scheme: c.scheme,
		Host:   host,
		Path:   "/api/v1/instance",
	}).String()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return InstanceInfo{}, fmt.Errorf("constructing instance request: %w", err)
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return InstanceInfo{}, fmt.Errorf("reaching instance %s: %w", host, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return InstanceInfo{}, fmt.Errorf("%w: HTTP %d (%s)", ErrInvalidInstanceResponse, resp.StatusCode, http.StatusText(resp.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxResponseBytes))
	if err != nil {
		return InstanceInfo{}, fmt.Errorf("reading instance response: %w", err)
	}

	var info InstanceInfo
	if err := json.Unmarshal(body, &info); err != nil || strings.TrimSpace(info.Version) == "" {
		return InstanceInfo{}, ErrInvalidInstanceResponse
	}

	versionLower := strings.ToLower(info.Version)
	for _, platform := range c.incompatiblePlatforms {
		if strings.Contains(versionLower, platform) {
			return info, fmt.Errorf("%w: %s", ErrIncompatiblePlatform, info.Version)
		}
	}

	return info, nil
}
