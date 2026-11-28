package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jimed-rand/fediscord/pkg/storage"
)

// View implements tea.Model.
func (m Model) View() string {
	if m.width < minTermWidth || m.height < minTermHeight {
		msg := fmt.Sprintf(
			"Terminal too small (%dx%d).\nResize to at least %dx%d.",
			m.width,
			m.height,
			minTermWidth,
			minTermHeight,
		)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.theme.warning.Render(msg))
	}

	contentWidth := min(max(m.width-4, minTermWidth-4), 84)

	header := m.renderHeader()
	statusBar := m.renderStatusBar()
	banner := m.renderBanner(contentWidth)
	body := m.renderBody(contentWidth)
	footer := m.renderFooter()

	sections := []string{header, statusBar}
	if banner != "" {
		sections = append(sections, banner)
	}
	sections = append(sections, body, footer)

	joined := lipgloss.JoinVertical(lipgloss.Left, sections...)
	return lipgloss.NewStyle().Padding(1, 2).MaxWidth(m.width).Render(joined)
}

func (m Model) renderHeader() string {
	title := m.theme.title.Render("fediscord") + " " + m.theme.muted.Render(m.svc.Version())
	sub := m.theme.subtitle.Render("Fediverse ↔ Discord Mastodon Verification Tool")
	return lipgloss.JoinVertical(lipgloss.Left, title, sub)
}

func (m Model) renderStatusBar() string {
	var tokenPart string
	switch {
	case m.status.HasToken:
		tokenPart = m.theme.success.Render("✓ Token: " + string(m.status.Backend))
	case m.status.HasLegacyPlainToken:
		tokenPart = m.theme.warning.Render("! Token: legacy plain-text")
	default:
		tokenPart = m.theme.muted.Render("- Token: not set")
	}

	var handlePart string
	if m.status.HasHandle {
		handlePart = m.theme.success.Render("✓ @" + m.status.Handle)
	} else {
		handlePart = m.theme.muted.Render("- Handle: not set")
	}

	return tokenPart + "   " + handlePart
}

func (m Model) renderBanner(width int) string {
	if m.loading {
		return m.theme.accent.Render(m.spinner.View() + " " + m.loadingMsg)
	}

	if m.bannerMsg == "" || m.bannerKind == bannerNone {
		return ""
	}

	var prefix string
	var style lipgloss.Style
	switch m.bannerKind {
	case bannerSuccess:
		prefix = "✓ "
		style = m.theme.success
	case bannerWarn:
		prefix = "! "
		style = m.theme.warning
	case bannerError:
		prefix = "✗ "
		style = m.theme.err
	default:
		prefix = "• "
		style = m.theme.accent
	}

	return style.Width(width).Render(prefix + m.bannerMsg)
}

func (m Model) renderBody(width int) string {
	var content string

	switch m.screen {
	case screenHome:
		content = m.viewHome()
	case screenGenerateURL:
		content = m.viewGenerateURL(width)
	case screenSetup:
		content = m.viewSetup()
	case screenStatus:
		content = m.viewStatus()
	case screenUpdateToken:
		content = m.viewUpdateToken()
	case screenUpdateHandle:
		content = m.viewUpdateHandle()
	case screenEncryption:
		content = m.viewEncryption()
	case screenCheck:
		content = m.viewCheck()
	case screenMigrate:
		content = m.viewMigrate()
	case screenReset:
		content = m.viewReset()
	case screenHelp:
		content = m.viewHelp(width)
	}

	return m.theme.panel.Width(width).Render(content)
}

func (m Model) viewHome() string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Actions"))
	b.WriteString("\n\n")

	for i, item := range homeMenu {
		cursor := "  "
		title := m.theme.normalItem.Render(fmt.Sprintf("%s) %s", item.key, item.title))
		if i == m.cursor {
			cursor = m.theme.accent.Render("→ ")
			title = m.theme.selectedItem.Render(fmt.Sprintf("%s) %s", item.key, item.title))
		}
		desc := m.theme.muted.Render(" — " + item.description)
		b.WriteString(cursor + title + desc + "\n")
	}

	return strings.TrimRight(b.String(), "\n")
}

func (m Model) viewGenerateURL(width int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Generate Connection URL"))
	b.WriteString("\n\n")

	if m.gen.stage == genStageResult && m.gen.result != nil {
		b.WriteString(m.theme.muted.Render("Handle: @"+m.gen.result.Handle) + "\n\n")
		innerWidth := max(width-8, 24)
		b.WriteString(m.theme.urlBox.Width(innerWidth).Render(m.gen.result.URL) + "\n\n")
		b.WriteString("  [o] Simple-access mode: open in browser\n")
		b.WriteString("  [c] Manual mode: copy URL to clipboard\n")
		b.WriteString("  [r] Generate again\n")
		return strings.TrimRight(b.String(), "\n")
	}

	if !m.status.HasToken || !m.status.HasHandle {
		b.WriteString("Configuration is incomplete.\n\n")
		if m.status.HasLegacyPlainToken && !m.status.HasToken {
			b.WriteString("  [m] Migrate legacy plain-text token\n")
		} else {
			b.WriteString("  [s] Run Setup Configuration\n")
		}
		return strings.TrimRight(b.String(), "\n")
	}

	modeText := "Manual mode (print URL only)"
	if m.gen.openOnSubmit {
		modeText = "Simple-access mode (auto-open browser + print URL)"
	}

	b.WriteString("Backend: " + m.status.BackendLabel + "\n")
	b.WriteString("Handle:  @" + m.status.Handle + "\n")
	b.WriteString("Mode:    " + m.theme.accent.Render(modeText) + "  " + m.theme.muted.Render("(Tab to toggle)") + "\n\n")
	b.WriteString("Passphrase:\n")
	b.WriteString(m.gen.passInput.View())
	return b.String()
}

func (m Model) viewSetup() string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Setup Configuration"))
	b.WriteString("\n\n")

	switch m.setup.step {
	case setupStepBackend:
		b.WriteString("Step 1/4 · Choose Encryption Backend (plain-text storage is disabled)\n\n")
		b.WriteString(m.renderBackendPicker(m.setup.backendIdx))
	case setupStepPassphrase:
		b.WriteString("Step 2/4 · Passphrase (" + m.setup.backend.Label() + ")\n\n")
		if m.setup.backend == storage.BackendGPG {
			b.WriteString(m.theme.muted.Render("Leave blank to let gpg-agent/pinentry prompt you.") + "\n")
		}
		b.WriteString(m.setup.passInput.View())
	case setupStepConfirm:
		b.WriteString("Step 2/4 · Confirm Vault Passphrase\n\n")
		b.WriteString(m.setup.confirmInput.View())
	case setupStepToken:
		b.WriteString("Step 3/4 · Discord User Account Token\n")
		b.WriteString(m.theme.muted.Render("Guide: "+m.svc.Settings().TokenGuideURL) + "\n\n")
		b.WriteString(m.setup.tokenInput.View())
	case setupStepHandle:
		b.WriteString("Step 4/4 · Fediverse Handle\n")
		b.WriteString(m.theme.muted.Render("Example: @alice@mastodon.social (Mastodon/Akkoma/Pleroma)") + "\n\n")
		b.WriteString(m.setup.handleInput.View())
	case setupStepProbeWarn:
		b.WriteString("Instance Probe Warning\n\n")
		if m.setup.probeResult != nil {
			b.WriteString(m.theme.warning.Render("! "+m.setup.probeResult.Warning) + "\n\n")
		}
		b.WriteString("Save configuration anyway? [y] Save  /  [n] Edit handle")
	}

	return b.String()
}

func (m Model) viewStatus() string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Configuration Status & Paths"))
	b.WriteString("\n\n")

	tokenState := "Not set"
	if m.status.HasToken {
		tokenState = "Encrypted (" + m.status.BackendLabel + ")"
	} else if m.status.HasLegacyPlainToken {
		tokenState = "Unencrypted legacy file (migration required)"
	}

	handleState := "Not set"
	if m.status.HasHandle {
		handleState = "@" + m.status.Handle
	}

	b.WriteString(fmt.Sprintf("Token:            %s\n", tokenState))
	b.WriteString(fmt.Sprintf("Fediverse handle: %s\n", handleState))
	b.WriteString(fmt.Sprintf("Config directory: %s\n", m.status.ConfigDir))
	b.WriteString(fmt.Sprintf("Vault file:       %s\n", m.status.TokenVaultPath))
	b.WriteString(fmt.Sprintf("GPG file:         %s\n", m.status.TokenGPGPath))
	b.WriteString(fmt.Sprintf("Handle file:      %s\n", m.status.HandlePath))
	b.WriteString(fmt.Sprintf("Settings file:    %s\n", m.status.SettingsPath))
	b.WriteString(fmt.Sprintf("GPG in PATH:      %v", m.status.GPGAvailable))

	if m.status.HasLegacyDir {
		b.WriteString("\n\n" + m.theme.warning.Render("! Legacy folder: "+m.status.LegacyDir))
	}

	return b.String()
}

func (m Model) viewUpdateToken() string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Update Discord Token"))
	b.WriteString("\n\n")

	switch m.token.step {
	case tokenStepBackend:
		b.WriteString("Select encryption backend:\n\n")
		b.WriteString(m.renderBackendPicker(m.token.backendIdx))
	case tokenStepPassphrase:
		b.WriteString("Backend: " + m.token.backend.Label() + "\n\n")
		b.WriteString("Passphrase to encrypt token:\n")
		b.WriteString(m.token.passInput.View())
	case tokenStepConfirm:
		b.WriteString("Confirm Vault Passphrase:\n\n")
		b.WriteString(m.token.confirmInput.View())
	case tokenStepToken:
		b.WriteString("New Discord user account token:\n\n")
		b.WriteString(m.token.tokenInput.View())
	}

	return b.String()
}

func (m Model) viewUpdateHandle() string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Update Fediverse Handle"))
	b.WriteString("\n\n")

	switch m.handle.step {
	case handleStepInput:
		b.WriteString("Enter new Fediverse handle:\n\n")
		b.WriteString(m.handle.input.View())
	case handleStepProbeWarn:
		if m.handle.probeResult != nil {
			b.WriteString(m.theme.warning.Render("! "+m.handle.probeResult.Warning) + "\n\n")
		}
		b.WriteString("Save handle anyway? [y] Save  /  [n] Edit handle")
	}

	return b.String()
}

func (m Model) viewEncryption() string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Encryption Settings"))
	b.WriteString("\n\n")
	b.WriteString("Active backend: " + m.status.BackendLabel + "\n\n")

	switch m.enc.step {
	case encStepTarget:
		b.WriteString("Choose target backend (choose Vault to rotate passphrase):\n\n")
		b.WriteString(m.renderBackendPicker(m.enc.targetIdx))
	case encStepCurrentPass:
		b.WriteString("Current passphrase to unlock existing token:\n\n")
		b.WriteString(m.enc.currentPassInput.View())
	case encStepNewPass:
		b.WriteString("New passphrase for " + m.enc.target.Label() + ":\n\n")
		b.WriteString(m.enc.newPassInput.View())
	case encStepConfirmPass:
		b.WriteString("Confirm new vault passphrase:\n\n")
		b.WriteString(m.enc.confirmInput.View())
	}

	return b.String()
}

func (m Model) viewCheck() string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Check Instance Compatibility"))
	b.WriteString("\n\n")
	b.WriteString("Handle to probe (/api/v1/instance):\n\n")
	b.WriteString(m.check.input.View())

	if m.check.result != nil {
		b.WriteString("\n\n")
		b.WriteString(fmt.Sprintf("Normalized: @%s\n", m.check.result.Handle))
		b.WriteString(fmt.Sprintf("Instance:   %s\n", m.check.result.Instance))
		if m.check.result.Compatible {
			b.WriteString(m.theme.success.Render("Status:     ✓ Compatible (" + m.check.result.Info.Version + ")"))
		} else {
			b.WriteString(m.theme.warning.Render("Status:     ! " + m.check.result.Warning))
		}
	}

	return b.String()
}

func (m Model) viewMigrate() string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Migrate Legacy Data"))
	b.WriteString("\n\n")

	if !m.status.HasLegacyDir && !m.status.HasLegacyPlainToken {
		b.WriteString("No legacy ~/.fediverse-discord or plain-text token files found.")
		return b.String()
	}

	switch m.migrate.step {
	case migrateStepBackend:
		b.WriteString("Encrypt legacy credentials using:\n\n")
		b.WriteString(m.renderBackendPicker(m.migrate.backendIdx))
	case migrateStepPass:
		b.WriteString("Passphrase for " + m.migrate.target.Label() + ":\n\n")
		b.WriteString(m.migrate.passInput.View())
	case migrateStepConfirm:
		b.WriteString("Confirm vault passphrase:\n\n")
		b.WriteString(m.migrate.confirmInput.View())
	}

	return b.String()
}

func (m Model) viewReset() string {
	var b strings.Builder
	b.WriteString(m.theme.err.Render("Delete All Configuration Data"))
	b.WriteString("\n\n")
	b.WriteString("This permanently removes your encrypted token, handle, and settings.\n\n")
	b.WriteString(m.reset.input.View())
	return b.String()
}

func (m Model) viewHelp(width int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Help & Compatibility"))
	b.WriteString("\n\n")
	b.WriteString("1. fediscord queries Discord's Mastodon authorize API using your saved user token.\n")
	b.WriteString("2. Simple-access mode opens the verification URL directly in your browser.\n")
	b.WriteString("   Manual mode prints/copies the URL for you to paste manually.\n\n")
	b.WriteString("Security: Plain-text storage is removed. Tokens use Argon2id + AES-256-GCM or GPG.\n")
	b.WriteString("Guide:    " + m.svc.Settings().TokenGuideURL + "\n\n")
	b.WriteString("Compatible:   Mastodon, Akkoma, Pleroma, Glitch-Soc, Hometown\n")
	b.WriteString("Incompatible: " + strings.Join(m.svc.Settings().IncompatiblePlatforms, ", "))

	return lipgloss.NewStyle().Width(max(width-6, 20)).Render(b.String())
}

func (m Model) renderBackendPicker(selected int) string {
	opt0 := "  1) Built-in Passphrase Vault (Argon2id + AES-256-GCM)"
	opt1 := "  2) GPG Symmetric (AES-256)"
	if !m.status.GPGAvailable {
		opt1 = "  2) GPG Symmetric (gpg/gpg2 not found in PATH)"
	}

	if selected == 0 {
		opt0 = m.theme.selectedItem.Render("→ 1) Built-in Passphrase Vault (Argon2id + AES-256-GCM)")
	} else {
		opt1 = m.theme.selectedItem.Render("→ 2) GPG Symmetric (AES-256)")
	}

	return opt0 + "\n" + opt1
}

func (m Model) renderFooter() string {
	if m.loading {
		return m.theme.footer.Render("esc: cancel  ·  ctrl+c: quit")
	}
	if m.screen == screenHome {
		return m.theme.footer.Render("↑/↓ j/k: navigate  ·  enter / 1-9: open  ·  ?: help  ·  q: quit")
	}
	if m.screen == screenGenerateURL && m.gen.stage == genStageResult {
		return m.theme.footer.Render("o: open browser  ·  c: copy URL  ·  r: regenerate  ·  esc: menu  ·  q: quit")
	}
	return m.theme.footer.Render("enter: submit  ·  esc: back to menu  ·  ctrl+c: quit")
}
