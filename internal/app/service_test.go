package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/jimed-rand/fediscord/pkg/config"
	"github.com/jimed-rand/fediscord/pkg/discord"
	"github.com/jimed-rand/fediscord/pkg/fediverse"
	"github.com/jimed-rand/fediscord/pkg/storage"
)

func newTestService(t *testing.T, opts ...Option) (*Service, *config.Paths) {
	t.Helper()

	paths := config.NewPaths(t.TempDir(), "")
	settings := config.DefaultSettings()
	store := storage.NewStoreWithKDF(storage.KDFParams{
		Time:      1,
		MemoryKiB: 8 * 1024,
		Threads:   1,
	})

	baseOpts := []Option{WithStore(store)}
	baseOpts = append(baseOpts, opts...)
	return New(paths, settings, "test", baseOpts...), paths
}

func TestService_SaveSetupIsAtomicOnValidationFailure(t *testing.T) {
	t.Parallel()

	svc, _ := newTestService(t)

	// Invalid handle must prevent token from being saved.
	_, err := svc.SaveSetup(t.Context(), SetupInput{
		Token:      "valid-token-123",
		Handle:     "not-a-valid-handle",
		Backend:    storage.BackendVault,
		Passphrase: "strong-passphrase",
	})
	if err == nil {
		t.Fatal("expected error for invalid handle")
	}

	st := svc.Status()
	if st.HasToken || st.HasHandle {
		t.Fatalf("expected clean state after failed SaveSetup, got %+v", st)
	}
}

func TestService_SetupAndGenerateURLModes(t *testing.T) {
	t.Parallel()

	discordSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"url":"https://mastodon.example/oauth/authorize?state=xyz"}`))
	}))
	defer discordSrv.Close()

	var openedURL string
	var copiedURL string

	svc, _ := newTestService(
		t,
		WithDiscordClient(discord.NewClient(discord.ClientConfig{
			AuthorizeURL: discordSrv.URL,
			HTTPClient:   discordSrv.Client(),
		})),
		WithBrowserOpener(func(_ context.Context, u string) error {
			openedURL = u
			return nil
		}),
		WithClipboardWriter(func(u string) error {
			copiedURL = u
			return nil
		}),
	)

	handle, err := svc.SaveSetup(t.Context(), SetupInput{
		Token:      "secret-user-token",
		Handle:     "@Alice@Mastodon.Example",
		Backend:    storage.BackendVault,
		Passphrase: "strong-passphrase",
	})
	if err != nil {
		t.Fatalf("SaveSetup error = %v", err)
	}
	if handle != "alice@mastodon.example" && handle != "Alice@mastodon.example" {
		t.Fatalf("unexpected normalized handle %q", handle)
	}

	// Non-blocking status must not decrypt or fail without passphrase.
	st := svc.Status()
	if !st.HasToken || !st.HasHandle || st.Backend != storage.BackendVault {
		t.Fatalf("unexpected status: %+v", st)
	}

	// Manual mode: openInBrowser = false.
	manualRes, err := svc.GenerateURL(t.Context(), "strong-passphrase", false)
	if err != nil {
		t.Fatalf("GenerateURL(manual) error = %v", err)
	}
	if manualRes.Opened || openedURL != "" {
		t.Fatal("expected manual mode not to launch browser")
	}

	if err := svc.CopyURL(manualRes.URL); err != nil {
		t.Fatalf("CopyURL error = %v", err)
	}
	if copiedURL != manualRes.URL {
		t.Fatalf("copiedURL = %q, want %q", copiedURL, manualRes.URL)
	}

	// Simple-access mode: openInBrowser = true.
	simpleRes, err := svc.GenerateURL(t.Context(), "strong-passphrase", true)
	if err != nil {
		t.Fatalf("GenerateURL(simple) error = %v", err)
	}
	if !simpleRes.Opened || openedURL != simpleRes.URL {
		t.Fatalf("expected simple-access mode to open %q, got opened=%v url=%q", simpleRes.URL, simpleRes.Opened, openedURL)
	}

	// If browser open fails, GenerateURL still returns the URL plus OpenErr fallback!
	svc.openURL = func(_ context.Context, _ string) error {
		return errors.New("no display")
	}
	fallbackRes, err := svc.GenerateURL(t.Context(), "strong-passphrase", true)
	if err != nil {
		t.Fatalf("expected URL fallback even when browser open fails, got err=%v", err)
	}
	if fallbackRes.Opened || fallbackRes.OpenErr == "" || fallbackRes.URL == "" {
		t.Fatalf("unexpected fallback result: %+v", fallbackRes)
	}
}

func TestService_CheckHandle(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"uri":"social.example","title":"Social","version":"4.2.0"}`))
	}))
	defer srv.Close()

	parsed, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("url.Parse error = %v", err)
	}

	fediClient := fediverse.NewClient(fediverse.ClientConfig{
		Scheme: parsed.Scheme,
		HTTPClient: &http.Client{
			Transport: rewriteHostTransport{
				targetHost: parsed.Host,
				base:       srv.Client().Transport,
			},
		},
	})

	svc, _ := newTestService(t, WithFediverseClient(fediClient))

	res, err := svc.CheckHandle(t.Context(), "@dev@social.example")
	if err != nil {
		t.Fatalf("CheckHandle error = %v", err)
	}
	if !res.Compatible || res.Info.Version != "4.2.0" {
		t.Fatalf("unexpected CheckResult: %+v", res)
	}
}

type rewriteHostTransport struct {
	targetHost string
	base       http.RoundTripper
}

func (rt rewriteHostTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Host = rt.targetHost
	return rt.base.RoundTrip(clone)
}
