package plain

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jimed-rand/fediscord/internal/app"
	"github.com/jimed-rand/fediscord/pkg/config"
	"github.com/jimed-rand/fediscord/pkg/discord"
	"github.com/jimed-rand/fediscord/pkg/fediverse"
	"github.com/jimed-rand/fediscord/pkg/storage"
)

func TestRunner_EOFExitsCleanlyWithoutInfiniteLoop(t *testing.T) {
	t.Parallel()

	paths := config.NewPaths(t.TempDir(), "")
	svc := app.New(paths, config.DefaultSettings(), "test")

	var out bytes.Buffer
	runner := New(svc, Options{
		In:      strings.NewReader(""),
		Out:     &out,
		NoClear: true,
	})

	if err := runner.Run(t.Context()); err != nil {
		t.Fatalf("Run on EOF returned error: %v", err)
	}

	if !strings.Contains(out.String(), "Main Menu") {
		t.Fatalf("expected menu header before EOF exit, got:\n%s", out.String())
	}
}

func TestRunner_InvalidChoiceNoticePersistsAndGenerateURLWorks(t *testing.T) {
	t.Parallel()

	discordSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"url":"https://mastodon.social/oauth/authorize?ok=1"}`))
	}))
	defer discordSrv.Close()

	paths := config.NewPaths(t.TempDir(), "")
	store := storage.NewStoreWithKDF(storage.KDFParams{Time: 1, MemoryKiB: 8 * 1024, Threads: 1})

	var opened string
	svc := app.New(
		paths,
		config.DefaultSettings(),
		"test",
		app.WithStore(store),
		app.WithDiscordClient(discord.NewClient(discord.ClientConfig{
			AuthorizeURL: discordSrv.URL,
			HTTPClient:   discordSrv.Client(),
		})),
		app.WithBrowserOpener(func(_ context.Context, u string) error {
			opened = u
			return nil
		}),
	)

	if _, err := svc.SaveSetup(t.Context(), app.SetupInput{
		Token:      "token-abc",
		Handle:     "alice@mastodon.social",
		Backend:    storage.BackendVault,
		Passphrase: "strong-passphrase",
	}); err != nil {
		t.Fatalf("SaveSetup error = %v", err)
	}

	// Sequence: invalid "99" -> "1" (generate URL) -> passphrase -> "y" (open browser) -> Enter -> "9" (exit).
	script := "99\n1\nstrong-passphrase\ny\n\n9\n"
	var out bytes.Buffer
	runner := New(svc, Options{
		In:      strings.NewReader(script),
		Out:     &out,
		NoClear: true,
		Width:   100,
		Height:  28,
	})

	if err := runner.Run(t.Context()); err != nil {
		t.Fatalf("Run error = %v", err)
	}

	text := out.String()
	if !strings.Contains(text, `invalid option "99"`) {
		t.Fatalf("expected persisted invalid option notice, got:\n%s", text)
	}
	if !strings.Contains(text, "https://mastodon.social/oauth/authorize?ok=1") {
		t.Fatalf("expected generated URL in output, got:\n%s", text)
	}
	if opened != "https://mastodon.social/oauth/authorize?ok=1" {
		t.Fatalf("expected simple-access browser opener to receive URL, got %q", opened)
	}
}

func TestRunner_SetupStatusCheckHelpAndReset(t *testing.T) {
	t.Parallel()

	fediSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"uri":"example.org","title":"Example","version":"4.3.0"}`))
	}))
	defer fediSrv.Close()

	parsed, err := url.Parse(fediSrv.URL)
	if err != nil {
		t.Fatalf("url.Parse error = %v", err)
	}

	paths := config.NewPaths(t.TempDir(), "")
	store := storage.NewStoreWithKDF(storage.KDFParams{Time: 1, MemoryKiB: 8 * 1024, Threads: 1})
	svc := app.New(
		paths,
		config.DefaultSettings(),
		"test",
		app.WithStore(store),
		app.WithFediverseClient(fediverse.NewClient(fediverse.ClientConfig{
			Scheme: parsed.Scheme,
			HTTPClient: &http.Client{
				Transport: rewriteHostTransport{
					targetHost: parsed.Host,
					base:       fediSrv.Client().Transport,
				},
			},
		})),
	)

	// Script:
	// 2 (setup) -> 1 (vault) -> pass -> confirm pass -> token -> handle
	// 3 (status) -> Enter
	// 7 (check) -> handle -> Enter
	// h (help) -> Enter
	// 8 (reset) -> DELETE
	// 9 (exit)
	script := strings.Join([]string{
		"2",
		"1",
		"strong-passphrase",
		"strong-passphrase",
		"discord-user-token-xyz",
		"@alice@example.org",
		"3",
		"",
		"7",
		"@bob@example.org",
		"",
		"h",
		"",
		"8",
		"DELETE",
		"9",
	}, "\n") + "\n"

	var out bytes.Buffer
	runner := New(svc, Options{
		In:      strings.NewReader(script),
		Out:     &out,
		NoClear: true,
	})

	if err := runner.Run(t.Context()); err != nil {
		t.Fatalf("Run error = %v", err)
	}

	text := out.String()
	for _, want := range []string{
		"Saved encrypted configuration",
		"Configuration Status",
		"Mastodon-compatible API detected (4.3.0)",
		"Help & Compatibility",
		"All local fediscord data deleted",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected %q in output, got:\n%s", want, text)
		}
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
