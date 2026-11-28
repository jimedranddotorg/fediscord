package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jimed-rand/fediscord/internal/app"
	"github.com/jimed-rand/fediscord/pkg/storage"
)

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.syncInputWidths()
		return m, nil

	case spinner.TickMsg:
		if !m.loading {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			m.clearSensitiveInputs()
			return m, tea.Quit
		}
		if m.loading {
			if key.Matches(msg, keys.Back) {
				m.enterHome()
				m.setBanner(bannerInfo, "Cancelled operation.")
			}
			return m, nil
		}
		return m.handleKey(msg)

	case checkFinishedMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		m.stopLoading()
		return m.handleCheckFinished(msg)

	case setupSavedMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		m.stopLoading()
		if msg.err != nil {
			m.setBanner(bannerError, msg.err.Error())
			return m, nil
		}
		m.enterHome()
		m.setBanner(bannerSuccess, fmt.Sprintf("Saved encrypted configuration for @%s", msg.handle))
		return m, nil

	case urlGeneratedMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		m.stopLoading()
		if msg.err != nil {
			m.setBanner(bannerError, msg.err.Error())
			return m, nil
		}
		m.gen.passInput.SetValue("")
		m.gen.stage = genStageResult
		m.gen.result = new(msg.result)
		if msg.result.Opened {
			m.setBanner(bannerSuccess, "Browser launched! Approve the connection in your browser.")
		} else if msg.result.OpenErr != "" {
			m.setBanner(bannerWarn, "Could not open browser ("+msg.result.OpenErr+"); copy URL manually.")
		} else {
			m.setBanner(bannerSuccess, "Authorization URL ready. Press Enter/o to open or c to copy.")
		}
		return m, nil

	case browserOpenedMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		m.stopLoading()
		if msg.err != nil {
			m.setBanner(bannerWarn, "Browser launch failed: "+msg.err.Error())
			return m, nil
		}
		m.setBanner(bannerSuccess, "Opened URL in your browser.")
		return m, nil

	case urlCopiedMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		if msg.err != nil {
			m.setBanner(bannerWarn, "Clipboard unavailable ("+msg.err.Error()+"); copy the URL shown below.")
			return m, nil
		}
		m.setBanner(bannerSuccess, "Authorization URL copied to clipboard.")
		return m, nil

	case tokenUpdatedMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		m.stopLoading()
		if msg.err != nil {
			m.setBanner(bannerError, msg.err.Error())
			return m, nil
		}
		m.enterHome()
		m.setBanner(bannerSuccess, "Updated Discord token using "+msg.backend.Label())
		return m, nil

	case handleSavedMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		m.stopLoading()
		if msg.err != nil {
			m.setBanner(bannerError, msg.err.Error())
			return m, nil
		}
		m.enterHome()
		m.setBanner(bannerSuccess, "Updated Fediverse handle to @"+msg.handle)
		return m, nil

	case encryptionSwitchedMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		m.stopLoading()
		if msg.err != nil {
			m.setBanner(bannerError, msg.err.Error())
			return m, nil
		}
		m.enterHome()
		m.setBanner(bannerSuccess, "Encryption updated to "+msg.backend.Label())
		return m, nil

	case migratedMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		m.stopLoading()
		if msg.err != nil {
			m.setBanner(bannerError, msg.err.Error())
			return m, nil
		}
		m.enterHome()
		m.setBanner(bannerSuccess, fmt.Sprintf("Migration complete (encrypted token: %v, handle: %v)", msg.result.EncryptedPlainToken, msg.result.MigratedHandle))
		return m, nil

	case resetDoneMsg:
		if msg.gen != m.reqGen {
			return m, nil
		}
		m.stopLoading()
		if msg.err != nil {
			m.setBanner(bannerError, msg.err.Error())
			return m, nil
		}
		m.enterHome()
		m.setBanner(bannerSuccess, "All local fediscord configuration data deleted.")
		return m, nil
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.screen {
	case screenHome:
		return m.updateHomeKey(msg)
	case screenGenerateURL:
		return m.updateGenerateURLKey(msg)
	case screenSetup:
		return m.updateSetupKey(msg)
	case screenStatus, screenHelp:
		if key.Matches(msg, keys.Back, keys.Enter) || msg.String() == "q" {
			m.enterHome()
			return m, nil
		}
		return m, nil
	case screenUpdateToken:
		return m.updateTokenKey(msg)
	case screenUpdateHandle:
		return m.updateHandleKey(msg)
	case screenEncryption:
		return m.updateEncryptionKey(msg)
	case screenCheck:
		return m.updateCheckKey(msg)
	case screenMigrate:
		return m.updateMigrateKey(msg)
	case screenReset:
		return m.updateResetKey(msg)
	default:
		return m, nil
	}
}

func (m Model) updateHomeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, keys.Up):
		if m.cursor > 0 {
			m.cursor--
		} else {
			m.cursor = len(homeMenu) - 1
		}
		return m, nil
	case key.Matches(msg, keys.Down):
		if m.cursor < len(homeMenu)-1 {
			m.cursor++
		} else {
			m.cursor = 0
		}
		return m, nil
	case key.Matches(msg, keys.Help):
		return m.openScreen(screenHelp)
	case key.Matches(msg, keys.Enter):
		return m.openScreen(homeMenu[m.cursor].target)
	default:
		k := strings.ToLower(msg.String())
		for i, item := range homeMenu {
			if item.key == k {
				m.cursor = i
				return m.openScreen(item.target)
			}
		}
		return m, nil
	}
}

func (m Model) openScreen(target screen) (Model, tea.Cmd) {
	m.clearBanner()
	m.refreshStatus()
	m.screen = target

	switch target {
	case screenGenerateURL:
		m.gen = genState{
			stage:        genStagePrompt,
			openOnSubmit: true,
			passInput:    newTextInput("Passphrase (blank for gpg-agent if using GPG)", true),
		}
		m.syncInputWidths()
		if !m.status.HasToken || !m.status.HasHandle {
			if m.status.HasLegacyPlainToken && !m.status.HasToken {
				m.setBanner(bannerWarn, "Legacy plain-text token detected. Migrate it to encrypted storage first.")
			} else {
				m.setBanner(bannerWarn, "Setup required before generating a connection URL.")
			}
			return m, nil
		}
		return m, m.gen.passInput.Focus()

	case screenSetup:
		m.setup = setupState{
			step:         setupStepBackend,
			backendIdx:   0,
			backend:      storage.BackendVault,
			passInput:    newTextInput("Minimum 8 characters", true),
			confirmInput: newTextInput("Re-enter vault passphrase", true),
			tokenInput:   newTextInput("Paste Discord user token", true),
			handleInput:  newTextInput("@username@instance.domain", false),
		}
		m.syncInputWidths()
		return m, nil

	case screenUpdateToken:
		m.token = tokenState{
			passInput:    newTextInput("Passphrase to encrypt token", true),
			confirmInput: newTextInput("Confirm passphrase", true),
			tokenInput:   newTextInput("Paste new Discord user token", true),
		}
		m.syncInputWidths()
		if m.status.Backend != storage.BackendUnknown {
			m.token.backend = m.status.Backend
			m.token.step = tokenStepPassphrase
			return m, m.token.passInput.Focus()
		}
		m.token.step = tokenStepBackend
		return m, nil

	case screenUpdateHandle:
		m.handle = handleState{
			step:  handleStepInput,
			input: newTextInput("@username@instance.domain", false),
		}
		if m.status.HasHandle {
			m.handle.input.Placeholder = m.status.Handle
		}
		m.syncInputWidths()
		return m, m.handle.input.Focus()

	case screenEncryption:
		m.enc = encState{
			step:             encStepTarget,
			targetIdx:        0,
			target:           storage.BackendVault,
			currentPassInput: newTextInput("Current passphrase (blank for gpg-agent)", true),
			newPassInput:     newTextInput("New passphrase (min 8 chars for Vault)", true),
			confirmInput:     newTextInput("Confirm new vault passphrase", true),
		}
		m.syncInputWidths()
		return m, nil

	case screenCheck:
		m.check = checkState{
			input: newTextInput("@username@instance.domain", false),
		}
		m.syncInputWidths()
		return m, m.check.input.Focus()

	case screenMigrate:
		m.migrate = migrateState{
			step:         migrateStepBackend,
			backendIdx:   0,
			target:       storage.BackendVault,
			passInput:    newTextInput("Vault passphrase (min 8 chars)", true),
			confirmInput: newTextInput("Confirm vault passphrase", true),
		}
		m.syncInputWidths()
		return m, nil

	case screenReset:
		m.reset = resetState{
			input: newTextInput("DELETE", false),
		}
		m.syncInputWidths()
		return m, m.reset.input.Focus()
	}

	return m, nil
}

// handleBackendPicker processes shared navigation/selection keys across all encryption pickers.
func (m *Model) handleBackendPicker(msg tea.KeyMsg, idx *int) (chosen storage.Backend, submitted bool) {
	switch msg.String() {
	case "up", "k", "down", "j", "tab":
		if m.status.GPGAvailable {
			*idx = 1 - *idx
		}
		return storage.BackendUnknown, false
	case "1":
		*idx = 0
		return storage.BackendVault, true
	case "2":
		if !m.status.GPGAvailable {
			m.setBanner(bannerWarn, "gpg/gpg2 is not installed in PATH; choose Built-in Passphrase Vault.")
			return storage.BackendUnknown, false
		}
		*idx = 1
		return storage.BackendGPG, true
	case "enter":
		if *idx == 1 && m.status.GPGAvailable {
			return storage.BackendGPG, true
		}
		return storage.BackendVault, true
	default:
		return storage.BackendUnknown, false
	}
}

func (m Model) updateGenerateURLKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, keys.Back) {
		m.enterHome()
		return m, nil
	}

	if m.gen.stage == genStageResult && m.gen.result != nil {
		switch strings.ToLower(msg.String()) {
		case "o", "enter":
			cmd := m.startLoading("Opening browser...")
			return m, tea.Batch(cmd, cmdOpenURL(m.svc, m.reqGen, m.gen.result.URL))
		case "c":
			m.reqGen++
			return m, cmdCopyURL(m.svc, m.reqGen, m.gen.result.URL)
		case "r":
			return m.openScreen(screenGenerateURL)
		case "q":
			return m, tea.Quit
		}
		return m, nil
	}

	if !m.status.HasToken || !m.status.HasHandle {
		switch strings.ToLower(msg.String()) {
		case "s", "enter":
			if m.status.HasLegacyPlainToken && !m.status.HasToken {
				return m.openScreen(screenMigrate)
			}
			return m.openScreen(screenSetup)
		case "m":
			if m.status.HasLegacyPlainToken {
				return m.openScreen(screenMigrate)
			}
		case "q":
			return m, tea.Quit
		}
		return m, nil
	}

	switch msg.String() {
	case "tab":
		m.gen.openOnSubmit = !m.gen.openOnSubmit
		return m, nil
	case "enter":
		pass := m.gen.passInput.Value()
		if m.status.Backend == storage.BackendVault && pass == "" {
			m.setBanner(bannerWarn, "Enter your vault passphrase.")
			return m, nil
		}
		loadCmd := m.startLoading("Requesting authorization URL from Discord...")
		return m, tea.Batch(loadCmd, cmdGenerateURL(m.svc, m.reqGen, pass, m.gen.openOnSubmit))
	}

	var cmd tea.Cmd
	m.gen.passInput, cmd = m.gen.passInput.Update(msg)
	return m, cmd
}

func (m Model) updateSetupKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, keys.Back) {
		m.enterHome()
		return m, nil
	}

	switch m.setup.step {
	case setupStepBackend:
		if backend, ok := m.handleBackendPicker(msg, &m.setup.backendIdx); ok {
			m.clearBanner()
			m.setup.backend = backend
			m.setup.step = setupStepPassphrase
			return m, m.setup.passInput.Focus()
		}
		return m, nil

	case setupStepPassphrase:
		if msg.String() == "enter" {
			pass := m.setup.passInput.Value()
			if m.setup.backend == storage.BackendVault {
				if err := m.svc.ValidateVaultPassphrase(pass); err != nil {
					m.setBanner(bannerWarn, err.Error())
					return m, nil
				}
				m.clearBanner()
				m.setup.step = setupStepConfirm
				return m, m.setup.confirmInput.Focus()
			}
			m.clearBanner()
			m.setup.step = setupStepToken
			return m, m.setup.tokenInput.Focus()
		}
		var cmd tea.Cmd
		m.setup.passInput, cmd = m.setup.passInput.Update(msg)
		return m, cmd

	case setupStepConfirm:
		if msg.String() == "enter" {
			if m.setup.confirmInput.Value() != m.setup.passInput.Value() {
				m.setBanner(bannerWarn, "Passphrases do not match.")
				return m, nil
			}
			m.clearBanner()
			m.setup.step = setupStepToken
			return m, m.setup.tokenInput.Focus()
		}
		var cmd tea.Cmd
		m.setup.confirmInput, cmd = m.setup.confirmInput.Update(msg)
		return m, cmd

	case setupStepToken:
		if msg.String() == "enter" {
			if _, err := m.svc.ValidateToken(m.setup.tokenInput.Value()); err != nil {
				m.setBanner(bannerWarn, err.Error())
				return m, nil
			}
			m.clearBanner()
			m.setup.step = setupStepHandle
			return m, m.setup.handleInput.Focus()
		}
		var cmd tea.Cmd
		m.setup.tokenInput, cmd = m.setup.tokenInput.Update(msg)
		return m, cmd

	case setupStepHandle:
		if msg.String() == "enter" {
			normalized, err := m.svc.ValidateHandle(m.setup.handleInput.Value())
			if err != nil {
				m.setBanner(bannerWarn, err.Error())
				return m, nil
			}
			m.setup.handleInput.SetValue(normalized)
			loadCmd := m.startLoading("Probing " + normalized + "...")
			return m, tea.Batch(loadCmd, cmdCheckHandle(m.svc, m.reqGen, normalized))
		}
		var cmd tea.Cmd
		m.setup.handleInput, cmd = m.setup.handleInput.Update(msg)
		return m, cmd

	case setupStepProbeWarn:
		switch strings.ToLower(msg.String()) {
		case "y", "enter":
			loadCmd := m.startLoading("Encrypting and saving configuration...")
			return m, tea.Batch(loadCmd, cmdSaveSetup(m.svc, m.reqGen, app.SetupInput{
				Token:      m.setup.tokenInput.Value(),
				Handle:     m.setup.handleInput.Value(),
				Backend:    m.setup.backend,
				Passphrase: m.setup.passInput.Value(),
			}))
		case "n", "e":
			m.clearBanner()
			m.setup.step = setupStepHandle
			return m, m.setup.handleInput.Focus()
		}
		return m, nil
	}

	return m, nil
}

func (m Model) updateTokenKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, keys.Back) {
		m.enterHome()
		return m, nil
	}

	switch m.token.step {
	case tokenStepBackend:
		if backend, ok := m.handleBackendPicker(msg, &m.token.backendIdx); ok {
			m.clearBanner()
			m.token.backend = backend
			m.token.step = tokenStepPassphrase
			return m, m.token.passInput.Focus()
		}
		return m, nil

	case tokenStepPassphrase:
		if msg.String() == "enter" {
			pass := m.token.passInput.Value()
			if m.token.backend == storage.BackendVault {
				if err := m.svc.ValidateVaultPassphrase(pass); err != nil {
					m.setBanner(bannerWarn, err.Error())
					return m, nil
				}
				m.clearBanner()
				m.token.step = tokenStepConfirm
				return m, m.token.confirmInput.Focus()
			}
			m.clearBanner()
			m.token.step = tokenStepToken
			return m, m.token.tokenInput.Focus()
		}
		var cmd tea.Cmd
		m.token.passInput, cmd = m.token.passInput.Update(msg)
		return m, cmd

	case tokenStepConfirm:
		if msg.String() == "enter" {
			if m.token.confirmInput.Value() != m.token.passInput.Value() {
				m.setBanner(bannerWarn, "Passphrases do not match.")
				return m, nil
			}
			m.clearBanner()
			m.token.step = tokenStepToken
			return m, m.token.tokenInput.Focus()
		}
		var cmd tea.Cmd
		m.token.confirmInput, cmd = m.token.confirmInput.Update(msg)
		return m, cmd

	case tokenStepToken:
		if msg.String() == "enter" {
			tok := m.token.tokenInput.Value()
			if _, err := m.svc.ValidateToken(tok); err != nil {
				m.setBanner(bannerWarn, err.Error())
				return m, nil
			}
			loadCmd := m.startLoading("Encrypting and saving replacement token...")
			return m, tea.Batch(loadCmd, cmdUpdateToken(m.svc, m.reqGen, m.token.backend, tok, m.token.passInput.Value()))
		}
		var cmd tea.Cmd
		m.token.tokenInput, cmd = m.token.tokenInput.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) updateHandleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, keys.Back) {
		m.enterHome()
		return m, nil
	}

	switch m.handle.step {
	case handleStepInput:
		if msg.String() == "enter" {
			normalized, err := m.svc.ValidateHandle(m.handle.input.Value())
			if err != nil {
				m.setBanner(bannerWarn, err.Error())
				return m, nil
			}
			m.handle.input.SetValue(normalized)
			loadCmd := m.startLoading("Probing " + normalized + "...")
			return m, tea.Batch(loadCmd, cmdCheckHandle(m.svc, m.reqGen, normalized))
		}
		var cmd tea.Cmd
		m.handle.input, cmd = m.handle.input.Update(msg)
		return m, cmd

	case handleStepProbeWarn:
		switch strings.ToLower(msg.String()) {
		case "y", "enter":
			loadCmd := m.startLoading("Saving Fediverse handle...")
			return m, tea.Batch(loadCmd, cmdUpdateHandle(m.svc, m.reqGen, m.handle.input.Value()))
		case "n", "e":
			m.clearBanner()
			m.handle.step = handleStepInput
			return m, m.handle.input.Focus()
		}
		return m, nil
	}

	return m, nil
}

func (m Model) updateEncryptionKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, keys.Back) {
		m.enterHome()
		return m, nil
	}

	switch m.enc.step {
	case encStepTarget:
		if backend, ok := m.handleBackendPicker(msg, &m.enc.targetIdx); ok {
			m.clearBanner()
			m.enc.target = backend
			if m.status.HasToken {
				m.enc.step = encStepCurrentPass
				return m, m.enc.currentPassInput.Focus()
			}
			m.enc.step = encStepNewPass
			return m, m.enc.newPassInput.Focus()
		}
		return m, nil

	case encStepCurrentPass:
		if msg.String() == "enter" {
			if m.status.Backend == storage.BackendVault && m.enc.currentPassInput.Value() == "" {
				m.setBanner(bannerWarn, "Current vault passphrase is required.")
				return m, nil
			}
			m.clearBanner()
			m.enc.step = encStepNewPass
			return m, m.enc.newPassInput.Focus()
		}
		var cmd tea.Cmd
		m.enc.currentPassInput, cmd = m.enc.currentPassInput.Update(msg)
		return m, cmd

	case encStepNewPass:
		if msg.String() == "enter" {
			pass := m.enc.newPassInput.Value()
			if m.enc.target == storage.BackendVault {
				if err := m.svc.ValidateVaultPassphrase(pass); err != nil {
					m.setBanner(bannerWarn, err.Error())
					return m, nil
				}
				m.clearBanner()
				m.enc.step = encStepConfirmPass
				return m, m.enc.confirmInput.Focus()
			}
			loadCmd := m.startLoading("Re-encrypting token with GPG...")
			return m, tea.Batch(loadCmd, cmdSwitchEncryption(m.svc, m.reqGen, m.enc.target, m.enc.currentPassInput.Value(), pass))
		}
		var cmd tea.Cmd
		m.enc.newPassInput, cmd = m.enc.newPassInput.Update(msg)
		return m, cmd

	case encStepConfirmPass:
		if msg.String() == "enter" {
			if m.enc.confirmInput.Value() != m.enc.newPassInput.Value() {
				m.setBanner(bannerWarn, "Passphrases do not match.")
				return m, nil
			}
			loadCmd := m.startLoading("Re-encrypting token into Vault...")
			return m, tea.Batch(loadCmd, cmdSwitchEncryption(m.svc, m.reqGen, m.enc.target, m.enc.currentPassInput.Value(), m.enc.newPassInput.Value()))
		}
		var cmd tea.Cmd
		m.enc.confirmInput, cmd = m.enc.confirmInput.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) updateCheckKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, keys.Back) {
		m.enterHome()
		return m, nil
	}

	if msg.String() == "enter" {
		normalized, err := m.svc.ValidateHandle(m.check.input.Value())
		if err != nil {
			m.setBanner(bannerWarn, err.Error())
			return m, nil
		}
		m.check.input.SetValue(normalized)
		loadCmd := m.startLoading("Probing " + normalized + "...")
		return m, tea.Batch(loadCmd, cmdCheckHandle(m.svc, m.reqGen, normalized))
	}

	var cmd tea.Cmd
	m.check.input, cmd = m.check.input.Update(msg)
	return m, cmd
}

func (m Model) updateMigrateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, keys.Back) {
		m.enterHome()
		return m, nil
	}

	if !m.status.HasLegacyDir && !m.status.HasLegacyPlainToken {
		if key.Matches(msg, keys.Enter) || msg.String() == "q" {
			m.enterHome()
			return m, nil
		}
		return m, nil
	}

	switch m.migrate.step {
	case migrateStepBackend:
		if backend, ok := m.handleBackendPicker(msg, &m.migrate.backendIdx); ok {
			m.migrate.target = backend
			if !m.status.HasLegacyPlainToken {
				loadCmd := m.startLoading("Migrating legacy configuration...")
				return m, tea.Batch(loadCmd, cmdMigrateLegacy(m.svc, m.reqGen, m.migrate.target, ""))
			}
			m.clearBanner()
			m.migrate.step = migrateStepPass
			return m, m.migrate.passInput.Focus()
		}
		return m, nil

	case migrateStepPass:
		if msg.String() == "enter" {
			pass := m.migrate.passInput.Value()
			if m.migrate.target == storage.BackendVault {
				if err := m.svc.ValidateVaultPassphrase(pass); err != nil {
					m.setBanner(bannerWarn, err.Error())
					return m, nil
				}
				m.clearBanner()
				m.migrate.step = migrateStepConfirm
				return m, m.migrate.confirmInput.Focus()
			}
			loadCmd := m.startLoading("Encrypting and migrating legacy configuration...")
			return m, tea.Batch(loadCmd, cmdMigrateLegacy(m.svc, m.reqGen, m.migrate.target, pass))
		}
		var cmd tea.Cmd
		m.migrate.passInput, cmd = m.migrate.passInput.Update(msg)
		return m, cmd

	case migrateStepConfirm:
		if msg.String() == "enter" {
			if m.migrate.confirmInput.Value() != m.migrate.passInput.Value() {
				m.setBanner(bannerWarn, "Passphrases do not match.")
				return m, nil
			}
			loadCmd := m.startLoading("Encrypting and migrating legacy configuration...")
			return m, tea.Batch(loadCmd, cmdMigrateLegacy(m.svc, m.reqGen, m.migrate.target, m.migrate.passInput.Value()))
		}
		var cmd tea.Cmd
		m.migrate.confirmInput, cmd = m.migrate.confirmInput.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) updateResetKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, keys.Back) {
		m.enterHome()
		return m, nil
	}

	if msg.String() == "enter" {
		if m.reset.input.Value() != "DELETE" {
			m.setBanner(bannerWarn, "Confirmation did not match 'DELETE'.")
			return m, nil
		}
		loadCmd := m.startLoading("Deleting stored configuration...")
		return m, tea.Batch(loadCmd, cmdReset(m.svc, m.reqGen))
	}

	var cmd tea.Cmd
	m.reset.input, cmd = m.reset.input.Update(msg)
	return m, cmd
}

func (m Model) handleCheckFinished(msg checkFinishedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.setBanner(bannerError, msg.err.Error())
		return m, nil
	}

	switch m.screen {
	case screenCheck:
		m.check.result = new(msg.result)
		if msg.result.Compatible {
			m.setBanner(bannerSuccess, fmt.Sprintf("%s supports Mastodon API (%s)", msg.result.Instance, msg.result.Info.Version))
		} else {
			m.setBanner(bannerWarn, msg.result.Warning)
		}
		return m, nil

	case screenSetup:
		m.setup.probeResult = new(msg.result)
		if msg.result.Compatible {
			loadCmd := m.startLoading("Encrypting and saving configuration...")
			return m, tea.Batch(loadCmd, cmdSaveSetup(m.svc, m.reqGen, app.SetupInput{
				Token:      m.setup.tokenInput.Value(),
				Handle:     msg.result.Handle,
				Backend:    m.setup.backend,
				Passphrase: m.setup.passInput.Value(),
			}))
		}
		m.setup.step = setupStepProbeWarn
		m.setBanner(bannerWarn, msg.result.Warning)
		return m, nil

	case screenUpdateHandle:
		m.handle.probeResult = new(msg.result)
		if msg.result.Compatible {
			loadCmd := m.startLoading("Saving Fediverse handle...")
			return m, tea.Batch(loadCmd, cmdUpdateHandle(m.svc, m.reqGen, msg.result.Handle))
		}
		m.handle.step = handleStepProbeWarn
		m.setBanner(bannerWarn, msg.result.Warning)
		return m, nil
	}

	return m, nil
}
