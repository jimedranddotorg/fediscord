// Package browser opens verified HTTPS authorization URLs in the user's default web browser.
package browser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

var errInvalidURL = errors.New("browser: authorization URL must be a valid https URL")

// ValidateURL verifies that rawURL is a well-formed HTTPS URL safe to hand to an OS launcher.
func ValidateURL(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", errInvalidURL
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errInvalidURL, err)
	}

	if !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" {
		return "", errInvalidURL
	}

	return parsed.String(), nil
}

// Open validates rawURL and opens it using the platform's default browser launcher.
func Open(ctx context.Context, rawURL string) error {
	safeURL, err := ValidateURL(rawURL)
	if err != nil {
		return err
	}

	return openPlatformURL(ctx, safeURL)
}
