package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jimed-rand/fediscord/internal/app"
	"github.com/jimed-rand/fediscord/pkg/config"
	"github.com/jimed-rand/fediscord/pkg/discord"
	"github.com/jimed-rand/fediscord/pkg/storage"
)

func newTestModel(t *testing.T, opts ...app.Option) (Model, *app.Service) {
	t.Helper()

	paths := config.NewPaths(t.TempDir(), "")
	store := storage.NewStoreWithKDF(storage.KDFParams{Time: 1, MemoryKiB: 8 * 1024, Threads: 1})
	base := []app.Option{app.WithStore(store)}
	base = append(base, opts...)
	svc := app.New(paths, config.DefaultSettings(), "v-test", base...)
	return NewModel(svc, true), svc
}

func TestModel_ResizeGateAndNavigation(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t)

	// Below minimum size renders resize notice without panic.
	next, _ := m.Update(tea.WindowSizeMsg{Width: 30, Height: 10})
	small := next.(Model)
	if !strings.Contains(small.View(), "Terminal too small") {
		t.Fatalf("expected resize notice on tiny terminal, got:\n%s", small.View())
	}

	// Valid size renders home menu centered in viewport.
	next, _ = small.Update(tea.WindowSizeMsg{Width: 90, Height: 28})
	m = next.(Model)
	homeView := m.View()
	if !strings.Contains(homeView, "Generate Connection URL") {
		t.Fatalf("expected home menu, got:\n%s", homeView)
	}
	if homeLines := strings.Split(homeView, "\n"); len(homeLines) != 28 {
		t.Fatalf("expected full 28-row centered canvas, got %d lines", len(homeLines))
	}
	foundCenteredHeader := false
	for _, line := range strings.Split(homeView, "\n") {
		if strings.Contains(line, "fediscord") && strings.HasPrefix(line, "   ") {
			foundCenteredHeader = true
			break
		}
	}
	if !foundCenteredHeader {
		t.Fatalf("expected horizontally centered header in 90-col terminal, got:\n%s", homeView)
	}

	// Navigate down and back up.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(Model)
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.cursor)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = next.(Model)
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", m.cursor)
	}

	// Open Help screen and return via Esc.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = next.(Model)
	if m.screen != screenHelp || !strings.Contains(m.View(), "Help & Compatibility") {
		t.Fatalf("expected help screen, got screen=%v\n%s", m.screen, m.View())
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if m.screen != screenHome {
		t.Fatalf("expected esc to return to home, got %v", m.screen)
	}
}

func TestModel_GenerateURLFlowSimpleAndManual(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"url":"https://fe.disroot.org/oauth/authorize?code=xyz"}`))
	}))
	defer srv.Close()

	var opened string
	var copied string
	m, svc := newTestModel(
		t,
		app.WithDiscordClient(discord.NewClient(discord.ClientConfig{
			AuthorizeURL: srv.URL,
			HTTPClient:   srv.Client(),
		})),
		app.WithBrowserOpener(func(_ context.Context, u string) error {
			opened = u
			return nil
		}),
		app.WithClipboardWriter(func(u string) error {
			copied = u
			return nil
		}),
	)

	if _, err := svc.SaveSetup(t.Context(), app.SetupInput{
		Token:      "secret-token",
		Handle:     "alice@fe.disroot.org",
		Backend:    storage.BackendVault,
		Passphrase: "strong-passphrase",
	}); err != nil {
		t.Fatalf("SaveSetup error = %v", err)
	}
	m.refreshStatus()

	// Enter Generate Connection URL screen via hotkey '1'.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = next.(Model)
	if m.screen != screenGenerateURL {
		t.Fatalf("screen = %v, want screenGenerateURL", m.screen)
	}

	// Toggle mode to manual via Tab, type passphrase, press Enter.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if m.gen.openOnSubmit {
		t.Fatal("expected Tab to toggle openOnSubmit to false (manual mode)")
	}

	for _, r := range "strong-passphrase" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if !m.loading || cmd == nil {
		t.Fatal("expected loading state and async command on Enter")
	}

	// Execute the returned command batch synchronously in test.
	msgs := collectCmdMsgs(cmd)
	for _, msg := range msgs {
		if resMsg, ok := msg.(urlGeneratedMsg); ok {
			next, _ = m.Update(resMsg)
			m = next.(Model)
		}
	}

	if m.gen.stage != genStageResult || m.gen.result == nil {
		t.Fatalf("expected result stage, got stage=%v banner=%q", m.gen.stage, m.bannerMsg)
	}

	// Test manual copy ('c') and simple-access browser open ('o').
	next, copyCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = next.(Model)
	if copyCmd != nil {
		next, _ = m.Update(copyCmd())
		m = next.(Model)
	}
	if copied != "https://fe.disroot.org/oauth/authorize?code=xyz" {
		t.Fatalf("copied = %q, want generated URL", copied)
	}

	next, openCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	m = next.(Model)
	for _, msg := range collectCmdMsgs(openCmd) {
		if om, ok := msg.(browserOpenedMsg); ok {
			next, _ = m.Update(om)
			m = next.(Model)
		}
	}
	if opened != "https://fe.disroot.org/oauth/authorize?code=xyz" {
		t.Fatalf("opened = %q, want generated URL", opened)
	}
}

func TestModel_StaleAsyncMessageIgnoredAfterEsc(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'7'}})
	m = next.(Model)

	m.startLoading("Probing...")
	staleGen := m.reqGen

	// Cancel back to home before async finishes.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)

	next, _ = m.Update(checkFinishedMsg{
		gen: staleGen,
		result: app.CheckResult{
			Handle:     "alice@example.org",
			Compatible: true,
		},
	})
	m = next.(Model)
	if m.screen != screenHome {
		t.Fatalf("expected screenHome to ignore stale checkFinishedMsg, got %v", m.screen)
	}
}

func TestModel_UnicodeStatusDoesNotPanic(t *testing.T) {
	t.Parallel()

	m, svc := newTestModel(t)
	if err := svc.Paths().Initialize(); err != nil {
		t.Fatalf("Initialize error = %v", err)
	}
	if _, err := svc.UpdateHandle("alice@xn--bcher-kva.example"); err != nil {
		t.Fatalf("UpdateHandle error = %v", err)
	}
	m.refreshStatus()
	m.bannerMsg = "测试 مرحبا 👨‍💻"
	m.bannerKind = bannerInfo

	out := m.View()
	if !strings.Contains(out, "alice@xn--bcher-kva.example") {
		t.Fatalf("expected handle in view:\n%s", out)
	}
}

func TestModel_SetupCheckEncryptionStatusAndResetViews(t *testing.T) {
	t.Parallel()

	fediSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"uri":"social.example","title":"Social","version":"4.3.1"}`))
	}))
	defer fediSrv.Close()

	m, svc := newTestModel(t)

	// Open Setup (2) and step through Vault backend -> passphrase -> confirm -> token -> handle.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	m = next.(Model)
	if m.screen != screenSetup || !strings.Contains(m.View(), "Step 1/4 · Encryption Backend") {
		t.Fatalf("expected setup backend screen, got screen=%v\n%s", m.screen, m.View())
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	for _, r := range "vault-pass-123" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	for _, r := range "vault-pass-123" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.setup.step != setupStepToken || !strings.Contains(m.View(), "Discord User Account Token") {
		t.Fatalf("expected setupStepToken, got %v", m.setup.step)
	}

	for _, r := range "user-token-secret" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.setup.step != setupStepHandle {
		t.Fatalf("expected setupStepHandle, got %v", m.setup.step)
	}

	// Simulate checkFinishedMsg compatible -> SaveSetup command.
	for _, r := range "@alice@social.example" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)

	next, saveCmd := m.Update(checkFinishedMsg{
		gen: m.reqGen,
		result: app.CheckResult{
			Handle:     "alice@social.example",
			Instance:   "social.example",
			Compatible: true,
		},
	})
	m = next.(Model)
	for _, msg := range collectCmdMsgs(saveCmd) {
		if savedMsg, ok := msg.(setupSavedMsg); ok {
			next, _ = m.Update(savedMsg)
			m = next.(Model)
		}
	}
	if m.screen != screenHome || !svc.Status().HasToken || !svc.Status().HasHandle {
		t.Fatalf("expected setup saved and returned home, screen=%v st=%+v", m.screen, svc.Status())
	}

	// Open Status (3) and verify path rendering without decryption.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	m = next.(Model)
	if !strings.Contains(m.View(), "Configuration Status & Paths") || !strings.Contains(m.View(), "alice@social.example") {
		t.Fatalf("unexpected status view:\n%s", m.View())
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)

	// Open Encryption (6) and rotate Vault passphrase.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'6'}})
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	for _, r := range "vault-pass-123" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	for _, r := range "new-vault-pass-456" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	for _, r := range "new-vault-pass-456" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	next, swCmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	for _, msg := range collectCmdMsgs(swCmd) {
		if sm, ok := msg.(encryptionSwitchedMsg); ok {
			next, _ = m.Update(sm)
			m = next.(Model)
		}
	}
	if m.screen != screenHome || m.bannerKind != bannerSuccess {
		t.Fatalf("expected encryption switch success, screen=%v banner=%q", m.screen, m.bannerMsg)
	}

	// Open Reset (9) and confirm DELETE.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'9'}})
	m = next.(Model)
	for _, r := range "DELETE" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	next, resetCmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	for _, msg := range collectCmdMsgs(resetCmd) {
		if rm, ok := msg.(resetDoneMsg); ok {
			next, _ = m.Update(rm)
			m = next.(Model)
		}
	}
	if svc.Status().HasToken || svc.Status().HasHandle {
		t.Fatalf("expected all config deleted after reset, st=%+v", svc.Status())
	}
}

func collectCmdMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, sub := range batch {
			out = append(out, collectCmdMsgs(sub)...)
		}
		return out
	}
	return []tea.Msg{msg}
}
