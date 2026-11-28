package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"github.com/jimed-rand/fediscord/internal/app"
	"github.com/jimed-rand/fediscord/internal/plain"
	"github.com/jimed-rand/fediscord/internal/tui"
	"github.com/jimed-rand/fediscord/pkg/config"
	"github.com/jimed-rand/fediscord/pkg/discord"
	"github.com/jimed-rand/fediscord/pkg/fediverse"
	"github.com/jimed-rand/fediscord/pkg/storage"
)

func testDeps(t *testing.T, opts ...app.Option) dependencies {
	t.Helper()

	return dependencies{
		version: "v-cli-test",
		serviceFactory: func(paths *config.Paths, settings config.Settings, ver string) (*app.Service, error) {
			store := storage.NewStoreWithKDF(storage.KDFParams{Time: 1, MemoryKiB: 8 * 1024, Threads: 1})
			allOpts := []app.Option{app.WithStore(store)}
			allOpts = append(allOpts, opts...)
			return app.New(paths, settings, ver, allOpts...), nil
		},
		isTTY:         func() bool { return false },
		supportsColor: func() bool { return false },
		runTUI: func(_ context.Context, _ tui.Service, _ bool) error {
			return nil
		},
		runPlain: func(_ context.Context, _ plain.Service, _ plain.Options) error {
			return nil
		},
	}
}

func TestCLI_VersionAndPrintConfigPath(t *testing.T) {
	t.Parallel()

	cfgDir := t.TempDir()

	t.Run("version flag", func(t *testing.T) {
		t.Parallel()
		cmd := newRootCmd(testDeps(t))
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"--version"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("--version error = %v", err)
		}
		if strings.TrimSpace(out.String()) != "v-cli-test" {
			t.Fatalf("version output = %q, want v-cli-test", out.String())
		}
	})

	t.Run("print-config-path json", func(t *testing.T) {
		t.Parallel()
		cmd := newRootCmd(testDeps(t))
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"--config-dir", cfgDir, "--print-config-path", "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("--print-config-path error = %v", err)
		}
		var payload map[string]string
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatalf("invalid json output: %v\n%s", err, out.String())
		}
		if payload["config_dir"] != cfgDir {
			t.Fatalf("config_dir = %q, want %q", payload["config_dir"], cfgDir)
		}
	})
}

func TestCLI_SetupStatusURLAndReset(t *testing.T) {
	discordSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"url":"https://mastodon.social/oauth/authorize?client_id=42"}`))
	}))
	defer discordSrv.Close()

	var openedURL string
	deps := testDeps(
		t,
		app.WithDiscordClient(discord.NewClient(discord.ClientConfig{
			AuthorizeURL: discordSrv.URL,
			HTTPClient:   discordSrv.Client(),
		})),
		app.WithBrowserOpener(func(_ context.Context, u string) error {
			openedURL = u
			return nil
		}),
	)

	cfgDir := t.TempDir()
	t.Setenv(envPassphrase, "test-vault-passphrase")

	// 1. Non-interactive setup via --token-stdin --skip-probe
	setupCmd := newRootCmd(deps)
	var setupOut bytes.Buffer
	setupCmd.SetOut(&setupOut)
	setupCmd.SetIn(strings.NewReader("my-secret-discord-token\n"))
	setupCmd.SetArgs([]string{
		"--config-dir", cfgDir,
		"--json",
		"setup",
		"--backend", "vault",
		"--handle", "@alice@mastodon.social",
		"--token-stdin",
		"--skip-probe",
	})
	if err := setupCmd.Execute(); err != nil {
		t.Fatalf("setup command error = %v", err)
	}

	// 2. Status never prompts and reports encrypted backend
	statusCmd := newRootCmd(deps)
	var statusOut bytes.Buffer
	statusCmd.SetOut(&statusOut)
	statusCmd.SetArgs([]string{"--config-dir", cfgDir, "--json", "status"})
	if err := statusCmd.Execute(); err != nil {
		t.Fatalf("status command error = %v", err)
	}
	var st app.StatusView
	if err := json.Unmarshal(statusOut.Bytes(), &st); err != nil {
		t.Fatalf("status json unmarshal error = %v", err)
	}
	if !st.HasToken || st.Backend != storage.BackendVault || st.Handle != "alice@mastodon.social" {
		t.Fatalf("unexpected status view: %+v", st)
	}

	// 3. Manual URL mode prints raw URL without launching browser
	manualCmd := newRootCmd(deps)
	var manualOut bytes.Buffer
	manualCmd.SetOut(&manualOut)
	manualCmd.SetArgs([]string{"--config-dir", cfgDir, "url", "--manual"})
	if err := manualCmd.Execute(); err != nil {
		t.Fatalf("url --manual error = %v", err)
	}
	if strings.TrimSpace(manualOut.String()) != "https://mastodon.social/oauth/authorize?client_id=42" {
		t.Fatalf("manual URL output = %q", manualOut.String())
	}
	if openedURL != "" {
		t.Fatalf("expected --manual not to launch browser, got %q", openedURL)
	}

	// 4. Simple-access URL mode (--open) launches browser
	openCmd := newRootCmd(deps)
	var openOut bytes.Buffer
	openCmd.SetOut(&openOut)
	openCmd.SetArgs([]string{"--config-dir", cfgDir, "--json", "url", "--open"})
	if err := openCmd.Execute(); err != nil {
		t.Fatalf("url --open error = %v", err)
	}
	if openedURL != "https://mastodon.social/oauth/authorize?client_id=42" {
		t.Fatalf("expected --open to launch browser, got %q", openedURL)
	}

	// 5. Reset without --yes in non-TTY fails with usage error code 2
	failReset := newRootCmd(deps)
	failReset.SetArgs([]string{"--config-dir", cfgDir, "reset"})
	err := failReset.Execute()
	exitErr, ok := errors.AsType[*exitError](err)
	if !ok || exitErr.code != 2 {
		t.Fatalf("expected exit code 2 for non-interactive reset without --yes, got %v", err)
	}

	// 6. Reset --yes deletes config directory
	okReset := newRootCmd(deps)
	var resetOut bytes.Buffer
	okReset.SetOut(&resetOut)
	okReset.SetArgs([]string{"--config-dir", cfgDir, "--yes", "--json", "reset"})
	if err := okReset.Execute(); err != nil {
		t.Fatalf("reset --yes error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(cfgDir, "discord_token.vault")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected vault file to be deleted, statErr=%v", statErr)
	}
}

func TestCLI_CheckAndMigrateLegacy(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"uri":"example.org","title":"Example","version":"4.3.0"}`))
	}))
	defer srv.Close()

	parsed, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("url.Parse error = %v", err)
	}

	deps := testDeps(t, app.WithFediverseClient(fediverse.NewClient(fediverse.ClientConfig{
		Scheme: parsed.Scheme,
		HTTPClient: &http.Client{
			Transport: rewriteHostTransport{
				targetHost: parsed.Host,
				base:       srv.Client().Transport,
			},
		},
	})))

	cfgDir := t.TempDir()
	legacyPaths := config.NewPaths(cfgDir, "")
	if err := os.WriteFile(legacyPaths.LegacyPlainToken, []byte("legacy-token-123\n"), 0o600); err != nil {
		t.Fatalf("WriteFile error = %v", err)
	}

	// Check subcommand works.
	chk := newRootCmd(deps)
	var chkOut bytes.Buffer
	chk.SetOut(&chkOut)
	chk.SetArgs([]string{"--config-dir", cfgDir, "--json", "check", "@alice@example.org"})
	if err := chk.Execute(); err != nil {
		t.Fatalf("check command error = %v", err)
	}

	// Migrate subcommand encrypts legacy token and deletes plaintext file.
	mig := newRootCmd(deps)
	var migOut bytes.Buffer
	mig.SetOut(&migOut)
	mig.SetIn(strings.NewReader("migrated-vault-pass\n"))
	mig.SetArgs([]string{"--config-dir", cfgDir, "--json", "migrate", "--backend", "vault", "--passphrase-stdin"})
	if err := mig.Execute(); err != nil {
		t.Fatalf("migrate command error = %v", err)
	}

	if _, err := os.Stat(legacyPaths.LegacyPlainToken); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected plain-text token to be deleted after migrate, err=%v", err)
	}
}

func TestCLI_TokenHandleEncryptionAndModes(t *testing.T) {
	cfgDir := t.TempDir()
	deps := testDeps(t)

	t.Setenv(envPassphrase, "initial-pass-123")

	// Setup initial config
	setup := newRootCmd(deps)
	setup.SetIn(strings.NewReader("first-token\n"))
	setup.SetArgs([]string{
		"--config-dir", cfgDir,
		"setup", "--backend", "vault", "--handle", "alice@example.org", "--token-stdin", "--skip-probe",
	})
	if err := setup.Execute(); err != nil {
		t.Fatalf("setup error = %v", err)
	}

	// Update token via --token-stdin
	tokCmd := newRootCmd(deps)
	var tokOut bytes.Buffer
	tokCmd.SetOut(&tokOut)
	tokCmd.SetIn(strings.NewReader("second-token\n"))
	tokCmd.SetArgs([]string{"--config-dir", cfgDir, "--json", "token", "--token-stdin"})
	if err := tokCmd.Execute(); err != nil {
		t.Fatalf("token command error = %v", err)
	}
	if !strings.Contains(tokOut.String(), `"status": "updated"`) {
		t.Fatalf("unexpected token output: %s", tokOut.String())
	}

	// Update handle with --skip-probe
	hdlCmd := newRootCmd(deps)
	var hdlOut bytes.Buffer
	hdlCmd.SetOut(&hdlOut)
	hdlCmd.SetArgs([]string{"--config-dir", cfgDir, "--json", "handle", "@bob@example.org", "--skip-probe"})
	if err := hdlCmd.Execute(); err != nil {
		t.Fatalf("handle command error = %v", err)
	}
	if !strings.Contains(hdlOut.String(), "bob@example.org") {
		t.Fatalf("unexpected handle output: %s", hdlOut.String())
	}

	// Non-TTY tui command fails cleanly with exit code 2
	tuiCmd := newRootCmd(deps)
	tuiCmd.SetArgs([]string{"--config-dir", cfgDir, "tui"})
	if err := tuiCmd.Execute(); err == nil {
		t.Fatal("expected tui in non-TTY mode to fail")
	}

	// Root dispatch routes to TUI vs Plain when TTY is true
	tuiLaunched := false
	plainLaunched := false
	ttyDeps := testDeps(t)
	ttyDeps.isTTY = func() bool { return true }
	ttyDeps.runTUI = func(_ context.Context, _ tui.Service, _ bool) error {
		tuiLaunched = true
		return nil
	}
	ttyDeps.runPlain = func(_ context.Context, _ plain.Service, _ plain.Options) error {
		plainLaunched = true
		return nil
	}

	rootTUI := newRootCmd(ttyDeps)
	rootTUI.SetArgs([]string{"--config-dir", cfgDir})
	if err := rootTUI.Execute(); err != nil || !tuiLaunched {
		t.Fatalf("expected root TTY to launch TUI, err=%v launched=%v", err, tuiLaunched)
	}

	rootPlain := newRootCmd(ttyDeps)
	rootPlain.SetArgs([]string{"--config-dir", cfgDir, "--plain"})
	if err := rootPlain.Execute(); err != nil || !plainLaunched {
		t.Fatalf("expected root --plain TTY to launch Plain runner, err=%v launched=%v", err, plainLaunched)
	}
}

func TestCenteredFormModel_CentersAndAbortsOnEsc(t *testing.T) {
	t.Parallel()

	var value string
	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Handle").Value(&value),
	))
	m := newCenteredFormModel("fediscord · test", form, false)

	next, _ := m.Update(tea.WindowSizeMsg{Width: 90, Height: 28})
	m = next.(centeredFormModel)

	view := m.View()
	lines := strings.Split(view, "\n")
	if len(lines) != 28 {
		t.Fatalf("expected 28-line centered canvas, got %d", len(lines))
	}

	centered := false
	for _, line := range lines {
		if strings.Contains(line, "fediscord · test") && strings.HasPrefix(line, "   ") {
			centered = true
			break
		}
	}
	if !centered {
		t.Fatalf("expected horizontally centered card header, got:\n%s", view)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(centeredFormModel)
	if !m.aborted {
		t.Fatal("expected Esc to set aborted=true")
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
