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

	cardW := m.cardWidth()
	innerW := max(cardW-6, 20)

	header := m.renderHeaderCard(cardW, innerW)
	banner := m.renderBanner(cardW)
	body := m.renderBody(cardW, innerW)
	footer := m.theme.footer.Width(cardW).Align(lipgloss.Center).Render(m.footerText())

	sections := []string{header}
	if banner != "" {
		sections = append(sections, banner)
	}
	sections = append(sections, body, footer)

	frame := lipgloss.JoinVertical(lipgloss.Center, sections...)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, frame)
}

func (m Model) renderHeaderCard(cardW, innerW int) string {
	leftTitle := m.theme.title.Render("fediscord") + " " + m.theme.subtitle.Render("· Mastodon ↔ Discord")
	ver := m.theme.muted.Render(m.svc.Version())

	gap := max(innerW-lipgloss.Width(leftTitle)-lipgloss.Width(ver), 1)
	topRow := leftTitle + strings.Repeat(" ", gap) + ver
	statusRow := m.renderStatusBar(innerW)

	content := lipgloss.JoinVertical(lipgloss.Left, topRow, statusRow)
	return m.theme.headerBox.Width(cardW).Render(content)
}

func (m Model) renderStatusBar(innerW int) string {
	var tokenPart string
	switch {
	case m.status.HasToken:
		tokenPart = m.theme.success.Render("✓ Token: " + string(m.status.Backend))
	case m.status.HasLegacyPlainToken:
		tokenPart = m.theme.warning.Render("! Token: legacy plain-text")
	default:
		tokenPart = m.theme.muted.Render("○ Token: not set")
	}

	var handlePart string
	if m.status.HasHandle {
		handlePart = m.theme.success.Render("✓ @" + m.status.Handle)
	} else {
		handlePart = m.theme.muted.Render("○ Handle: not set")
	}

	return lipgloss.NewStyle().MaxWidth(innerW).Render(tokenPart + "   " + handlePart)
}

func (m Model) renderBanner(width int) string {
	if m.loading {
		return lipgloss.NewStyle().Width(width).Padding(0, 1).Render(
			m.theme.accent.Render(m.spinner.View() + " " + m.loadingMsg),
		)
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

	return style.Width(width).Padding(0, 1).Render(prefix + m.bannerMsg)
}

func (m Model) renderBody(cardW, innerW int) string {
	var content string
	panelStyle := m.theme.panel
	if m.height >= 26 {
		panelStyle = panelStyle.Padding(1, 2)
	}

	switch m.screen {
	case screenHome:
		content = m.viewHome(innerW)
	case screenGenerateURL:
		content = m.viewGenerateURL(innerW)
	case screenSetup:
		content = m.viewSetup(innerW)
	case screenStatus:
		content = m.viewStatus(innerW)
	case screenUpdateToken:
		content = m.viewUpdateToken(innerW)
	case screenUpdateHandle:
		content = m.viewUpdateHandle(innerW)
	case screenEncryption:
		content = m.viewEncryption(innerW)
	case screenCheck:
		content = m.viewCheck(innerW)
	case screenMigrate:
		content = m.viewMigrate(innerW)
	case screenReset:
		panelStyle = m.theme.dangerPanel
		if m.height >= 26 {
			panelStyle = panelStyle.Padding(1, 2)
		}
		content = m.viewReset(innerW)
	case screenHelp:
		content = m.viewHelp(innerW)
	}

	return panelStyle.Width(cardW).Render(content)
}

func (m Model) viewHome(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Actions"))
	b.WriteString("\n")

	for i, item := range homeMenu {
		label := fmt.Sprintf("%s  %s", item.key, item.title)
		if i == m.cursor {
			b.WriteString(m.theme.selectedItem.Render("→ "+label) + "\n")
		} else {
			b.WriteString(m.theme.normalItem.Render("  "+label) + "\n")
		}
	}

	rule := strings.Repeat("─", min(innerW, 56))
	b.WriteString(m.theme.divider.Render(rule) + "\n")
	b.WriteString(m.theme.muted.Width(innerW).Render(homeMenu[m.cursor].description))

	return b.String()
}

func (m Model) viewGenerateURL(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Generate Connection URL") + "\n\n")

	if m.gen.stage == genStageResult && m.gen.result != nil {
		b.WriteString(m.theme.muted.Render("Handle: @"+m.gen.result.Handle) + "\n\n")
		b.WriteString(m.theme.urlBox.Width(max(innerW-2, 20)).Render(m.gen.result.URL) + "\n\n")
		b.WriteString("  [enter / o]  Simple-access mode: open in browser\n")
		b.WriteString("  [c]          Manual mode: copy URL to clipboard\n")
		b.WriteString("  [r]          Regenerate URL")
		return b.String()
	}

	if !m.status.HasToken || !m.status.HasHandle {
		b.WriteString("Configuration is incomplete.\n\n")
		if m.status.HasLegacyPlainToken && !m.status.HasToken {
			b.WriteString("  [enter / m]  Migrate legacy plain-text token\n")
		} else {
			b.WriteString("  [enter / s]  Run Setup Configuration\n")
		}
		return strings.TrimRight(b.String(), "\n")
	}

	modeText := "Manual mode (print & copy URL)"
	if m.gen.openOnSubmit {
		modeText = "Simple-access mode (auto-open browser)"
	}

	b.WriteString("Backend  " + m.status.BackendLabel + "\n")
	b.WriteString("Handle   @" + m.status.Handle + "\n")
	b.WriteString("Mode     " + m.theme.accent.Render(modeText) + " " + m.theme.muted.Render("(Tab)") + "\n\n")
	b.WriteString("Passphrase:\n")
	b.WriteString(m.renderInputBox(m.gen.passInput.View(), innerW))
	return b.String()
}

func (m Model) viewSetup(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Setup Configuration") + "\n\n")

	switch m.setup.step {
	case setupStepBackend:
		b.WriteString("Step 1/4 · Encryption Backend (plain-text storage is disabled)\n\n")
		b.WriteString(m.renderBackendPicker(m.setup.backendIdx, innerW))
	case setupStepPassphrase:
		b.WriteString("Step 2/4 · Passphrase (" + m.setup.backend.Label() + ")\n")
		if m.setup.backend == storage.BackendGPG {
			b.WriteString(m.theme.muted.Render("Leave blank to let gpg-agent/pinentry prompt you.") + "\n")
		}
		b.WriteString("\n" + m.renderInputBox(m.setup.passInput.View(), innerW))
	case setupStepConfirm:
		b.WriteString("Step 2/4 · Confirm Vault Passphrase\n\n")
		b.WriteString(m.renderInputBox(m.setup.confirmInput.View(), innerW))
	case setupStepToken:
		b.WriteString("Step 3/4 · Discord User Account Token\n")
		b.WriteString(m.theme.muted.Width(innerW).Render("Guide: "+m.svc.Settings().TokenGuideURL) + "\n\n")
		b.WriteString(m.renderInputBox(m.setup.tokenInput.View(), innerW))
	case setupStepHandle:
		b.WriteString("Step 4/4 · Fediverse Handle\n")
		b.WriteString(m.theme.muted.Render("Example: @alice@mastodon.social (Mastodon/Akkoma/Pleroma)") + "\n\n")
		b.WriteString(m.renderInputBox(m.setup.handleInput.View(), innerW))
	case setupStepProbeWarn:
		b.WriteString("Instance Probe Warning\n\n")
		if m.setup.probeResult != nil {
			b.WriteString(m.theme.warning.Width(innerW).Render("! "+m.setup.probeResult.Warning) + "\n\n")
		}
		b.WriteString("Save configuration anyway?  [y / enter] Save   [n / e] Edit handle")
	}

	return b.String()
}

func (m Model) viewStatus(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Configuration Status & Paths") + "\n\n")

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

	wrap := lipgloss.NewStyle().Width(innerW)
	b.WriteString(wrap.Render("Token:            "+tokenState) + "\n")
	b.WriteString(wrap.Render("Fediverse handle: "+handleState) + "\n")
	b.WriteString(wrap.Render(fmt.Sprintf("GPG available:    %v", m.status.GPGAvailable)) + "\n\n")
	b.WriteString(m.theme.muted.Render("Paths") + "\n")
	b.WriteString(wrap.Render("Config dir:  "+m.status.ConfigDir) + "\n")
	b.WriteString(wrap.Render("Vault file:  "+m.status.TokenVaultPath) + "\n")
	b.WriteString(wrap.Render("GPG file:    "+m.status.TokenGPGPath) + "\n")
	b.WriteString(wrap.Render("Handle file: "+m.status.HandlePath) + "\n")
	b.WriteString(wrap.Render("Settings:    " + m.status.SettingsPath))

	if m.status.HasLegacyDir {
		b.WriteString("\n\n" + m.theme.warning.Width(innerW).Render("! Legacy folder: "+m.status.LegacyDir))
	}

	return b.String()
}

func (m Model) viewUpdateToken(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Update Discord Token") + "\n\n")

	switch m.token.step {
	case tokenStepBackend:
		b.WriteString("Select encryption backend:\n\n")
		b.WriteString(m.renderBackendPicker(m.token.backendIdx, innerW))
	case tokenStepPassphrase:
		b.WriteString("Backend: " + m.token.backend.Label() + "\n\n")
		b.WriteString("Passphrase to encrypt token:\n")
		b.WriteString(m.renderInputBox(m.token.passInput.View(), innerW))
	case tokenStepConfirm:
		b.WriteString("Confirm Vault Passphrase:\n\n")
		b.WriteString(m.renderInputBox(m.token.confirmInput.View(), innerW))
	case tokenStepToken:
		b.WriteString("New Discord user account token:\n\n")
		b.WriteString(m.renderInputBox(m.token.tokenInput.View(), innerW))
	}

	return b.String()
}

func (m Model) viewUpdateHandle(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Update Fediverse Handle") + "\n\n")

	switch m.handle.step {
	case handleStepInput:
		b.WriteString("Enter new Fediverse handle:\n\n")
		b.WriteString(m.renderInputBox(m.handle.input.View(), innerW))
	case handleStepProbeWarn:
		if m.handle.probeResult != nil {
			b.WriteString(m.theme.warning.Width(innerW).Render("! "+m.handle.probeResult.Warning) + "\n\n")
		}
		b.WriteString("Save handle anyway?  [y / enter] Save   [n / e] Edit handle")
	}

	return b.String()
}

func (m Model) viewEncryption(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Encryption Settings") + "\n\n")
	b.WriteString("Active backend: " + m.status.BackendLabel + "\n\n")

	switch m.enc.step {
	case encStepTarget:
		b.WriteString("Choose target backend (pick Vault to rotate passphrase):\n\n")
		b.WriteString(m.renderBackendPicker(m.enc.targetIdx, innerW))
	case encStepCurrentPass:
		b.WriteString("Current passphrase to unlock existing token:\n\n")
		b.WriteString(m.renderInputBox(m.enc.currentPassInput.View(), innerW))
	case encStepNewPass:
		b.WriteString("New passphrase for " + m.enc.target.Label() + ":\n\n")
		b.WriteString(m.renderInputBox(m.enc.newPassInput.View(), innerW))
	case encStepConfirmPass:
		b.WriteString("Confirm new vault passphrase:\n\n")
		b.WriteString(m.renderInputBox(m.enc.confirmInput.View(), innerW))
	}

	return b.String()
}

func (m Model) viewCheck(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Check Instance Compatibility") + "\n\n")
	b.WriteString("Handle to probe (/api/v1/instance):\n\n")
	b.WriteString(m.renderInputBox(m.check.input.View(), innerW))

	if m.check.result != nil {
		b.WriteString("\n\n")
		b.WriteString(fmt.Sprintf("Normalized: @%s\n", m.check.result.Handle))
		b.WriteString(fmt.Sprintf("Instance:   %s\n", m.check.result.Instance))
		if m.check.result.Info.Title != "" {
			b.WriteString(lipgloss.NewStyle().Width(innerW).Render("Title:      "+m.check.result.Info.Title) + "\n")
		}
		if m.check.result.Compatible {
			b.WriteString(m.theme.success.Render("Status:     ✓ Compatible (" + m.check.result.Info.Version + ")"))
		} else {
			b.WriteString(m.theme.warning.Width(innerW).Render("Status:     ! " + m.check.result.Warning))
		}
	}

	return b.String()
}

func (m Model) viewMigrate(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.accent.Render("Migrate Legacy Data") + "\n\n")

	if !m.status.HasLegacyDir && !m.status.HasLegacyPlainToken {
		b.WriteString("No legacy ~/.fediverse-discord or plain-text token files found.")
		return b.String()
	}

	switch m.migrate.step {
	case migrateStepBackend:
		b.WriteString("Encrypt legacy credentials using:\n\n")
		b.WriteString(m.renderBackendPicker(m.migrate.backendIdx, innerW))
	case migrateStepPass:
		b.WriteString("Passphrase for " + m.migrate.target.Label() + ":\n\n")
		b.WriteString(m.renderInputBox(m.migrate.passInput.View(), innerW))
	case migrateStepConfirm:
		b.WriteString("Confirm vault passphrase:\n\n")
		b.WriteString(m.renderInputBox(m.migrate.confirmInput.View(), innerW))
	}

	return b.String()
}

func (m Model) viewReset(innerW int) string {
	var b strings.Builder
	b.WriteString(m.theme.err.Render("Delete All Configuration Data") + "\n\n")
	b.WriteString(lipgloss.NewStyle().Width(innerW).Render(
		"This permanently deletes your encrypted token, handle, and settings.",
	) + "\n\n")
	b.WriteString("Type DELETE to confirm:\n")
	b.WriteString(m.renderInputBox(m.reset.input.View(), innerW))
	return b.String()
}

func (m Model) viewHelp(innerW int) string {
	var b strings.Builder
	wrap := lipgloss.NewStyle().Width(innerW)

	b.WriteString(m.theme.accent.Render("Help & Compatibility") + "\n\n")
	b.WriteString(wrap.Render("1. fediscord obtains your Mastodon verification URL from Discord.") + "\n")
	b.WriteString(wrap.Render("2. Simple-access opens the URL in your browser; Manual prints/copies it.") + "\n\n")
	b.WriteString(wrap.Render("Security:     Plain-text tokens disabled (Argon2id Vault or GPG).") + "\n")
	b.WriteString(wrap.Render("Token guide:  "+m.svc.Settings().TokenGuideURL) + "\n\n")
	b.WriteString(wrap.Render("Compatible:   Mastodon, Akkoma, Pleroma, Glitch-Soc, Hometown") + "\n")
	b.WriteString(wrap.Render("Incompatible: " + strings.Join(m.svc.Settings().IncompatiblePlatforms, ", ")))

	return b.String()
}

func (m Model) renderInputBox(view string, innerW int) string {
	return m.theme.inputBox.Width(max(innerW-2, 20)).Render(view)
}

func (m Model) renderBackendPicker(selected, innerW int) string {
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

	wrap := lipgloss.NewStyle().MaxWidth(innerW)
	return wrap.Render(opt0) + "\n" + wrap.Render(opt1)
}

func (m Model) footerText() string {
	if m.loading {
		return "esc: cancel  ·  ctrl+c: quit"
	}
	switch m.screen {
	case screenHome:
		return "↑/↓ j/k: navigate  ·  enter / 1-9: select  ·  ?: help  ·  q: quit"
	case screenStatus, screenHelp:
		return "enter / esc: back to menu"
	case screenGenerateURL:
		if m.gen.stage == genStageResult {
			return "enter / o: open browser  ·  c: copy URL  ·  r: regenerate  ·  esc: menu"
		}
		if !m.status.HasToken || !m.status.HasHandle {
			return "enter: setup/migrate  ·  esc: menu"
		}
		return "tab: toggle mode  ·  enter: submit  ·  esc: menu"
	default:
		return "enter: submit  ·  esc: back  ·  ctrl+c: quit"
	}
}
