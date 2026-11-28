package tui

import (
	"context"
	"fmt"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jimed-rand/fediscord/internal/app"
	"github.com/jimed-rand/fediscord/pkg/config"
	"github.com/jimed-rand/fediscord/pkg/storage"
)

const (
	minTermWidth  = 48
	minTermHeight = 14
	maxInputLimit = 512
)

// Service defines the domain operations required by the Bubble Tea TUI.
type Service interface {
	Status() app.StatusView
	Settings() config.Settings
	Version() string
	ActiveBackend() (storage.Backend, error)
	ValidateToken(raw string) (string, error)
	ValidateHandle(raw string) (string, error)
	ValidateVaultPassphrase(passphrase string) error
	CheckHandle(ctx context.Context, rawHandle string) (app.CheckResult, error)
	SaveSetup(ctx context.Context, input app.SetupInput) (string, error)
	UpdateToken(ctx context.Context, backend storage.Backend, rawToken, passphrase string) error
	UpdateHandle(rawHandle string) (string, error)
	SwitchEncryption(ctx context.Context, target storage.Backend, currentPass, newPass string) error
	GenerateURL(ctx context.Context, passphrase string, openInBrowser bool) (app.URLResult, error)
	OpenURL(ctx context.Context, rawURL string) error
	CopyURL(rawURL string) error
	MigrateLegacy(ctx context.Context, targetBackend storage.Backend, passphrase string) (storage.MigrationResult, error)
	Reset() error
}

type screen int

const (
	screenHome screen = iota
	screenGenerateURL
	screenSetup
	screenStatus
	screenUpdateToken
	screenUpdateHandle
	screenEncryption
	screenCheck
	screenMigrate
	screenReset
	screenHelp
)

type bannerKind int

const (
	bannerNone bannerKind = iota
	bannerInfo
	bannerSuccess
	bannerWarn
	bannerError
)

type menuEntry struct {
	key         string
	title       string
	description string
	target      screen
}

var homeMenu = []menuEntry{
	{key: "1", title: "Generate Connection URL", description: "Simple-access browser launch or manual URL", target: screenGenerateURL},
	{key: "2", title: "Setup Configuration", description: "Configure encrypted token and Fediverse handle", target: screenSetup},
	{key: "3", title: "View Status & Paths", description: "Inspect storage backend and config files", target: screenStatus},
	{key: "4", title: "Update Discord Token", description: "Replace encrypted Discord user token", target: screenUpdateToken},
	{key: "5", title: "Update Fediverse Handle", description: "Change handle and probe Mastodon API", target: screenUpdateHandle},
	{key: "6", title: "Encryption Settings", description: "Switch Vault / GPG or rotate passphrase", target: screenEncryption},
	{key: "7", title: "Check Instance", description: "Test any Fediverse handle compatibility", target: screenCheck},
	{key: "8", title: "Migrate Legacy Data", description: "Import old files and encrypt plain-text tokens", target: screenMigrate},
	{key: "9", title: "Delete All Data", description: "Remove stored token, handle, and settings", target: screenReset},
	{key: "h", title: "Help & Compatibility", description: "Token guide, API notes, and shortcuts", target: screenHelp},
}

type genStage int

const (
	genStagePrompt genStage = iota
	genStageResult
)

type genState struct {
	stage        genStage
	openOnSubmit bool
	passInput    textinput.Model
	result       *app.URLResult
}

type setupStep int

const (
	setupStepBackend setupStep = iota
	setupStepPassphrase
	setupStepConfirm
	setupStepToken
	setupStepHandle
	setupStepProbeWarn
)

type setupState struct {
	step         setupStep
	backendIdx   int
	backend      storage.Backend
	passInput    textinput.Model
	confirmInput textinput.Model
	tokenInput   textinput.Model
	handleInput  textinput.Model
	probeResult  *app.CheckResult
}

type tokenStep int

const (
	tokenStepBackend tokenStep = iota
	tokenStepPassphrase
	tokenStepConfirm
	tokenStepToken
)

type tokenState struct {
	step         tokenStep
	backendIdx   int
	backend      storage.Backend
	passInput    textinput.Model
	confirmInput textinput.Model
	tokenInput   textinput.Model
}

type handleStep int

const (
	handleStepInput handleStep = iota
	handleStepProbeWarn
)

type handleState struct {
	step        handleStep
	input       textinput.Model
	probeResult *app.CheckResult
}

type encStep int

const (
	encStepTarget encStep = iota
	encStepCurrentPass
	encStepNewPass
	encStepConfirmPass
)

type encState struct {
	step             encStep
	targetIdx        int
	target           storage.Backend
	currentPassInput textinput.Model
	newPassInput     textinput.Model
	confirmInput     textinput.Model
}

type checkState struct {
	input  textinput.Model
	result *app.CheckResult
}

type migrateStep int

const (
	migrateStepBackend migrateStep = iota
	migrateStepPass
	migrateStepConfirm
)

type migrateState struct {
	step         migrateStep
	backendIdx   int
	target       storage.Backend
	passInput    textinput.Model
	confirmInput textinput.Model
}

type resetState struct {
	input textinput.Model
}

// Model holds the complete Bubble Tea application state.
type Model struct {
	svc        Service
	theme      theme
	width      int
	height     int
	screen     screen
	cursor     int
	status     app.StatusView
	loading    bool
	loadingMsg string
	reqGen     int
	spinner    spinner.Model
	bannerMsg  string
	bannerKind bannerKind

	gen     genState
	setup   setupState
	token   tokenState
	handle  handleState
	enc     encState
	check   checkState
	migrate migrateState
	reset   resetState
}

// NewModel creates an initialized Bubble Tea Model backed by svc.
func NewModel(svc Service, mono bool) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot

	m := Model{
		svc:     svc,
		theme:   newTheme(mono),
		width:   80,
		height:  24,
		screen:  screenHome,
		status:  svc.Status(),
		spinner: sp,
	}
	m.spinner.Style = m.theme.accent

	if m.status.HasLegacyPlainToken {
		m.setBanner(bannerWarn, "Legacy plain-text token detected. Choose option 8 to encrypt & remove it.")
	} else if m.status.HasLegacyDir {
		m.setBanner(bannerInfo, "Legacy ~/.fediverse-discord folder found. Choose option 8 to migrate.")
	}

	return m
}

func newTextInput(placeholder string, secret bool) textinput.Model {
	ti := textinput.New()
	ti.Prompt = "› "
	ti.Placeholder = placeholder
	ti.CharLimit = maxInputLimit
	ti.Width = 44
	if secret {
		ti.EchoMode = textinput.EchoPassword
		ti.EchoCharacter = '•'
	}
	return ti
}

func (m *Model) cardWidth() int {
	return min(max(m.width-4, minTermWidth-2), 74)
}

func (m *Model) syncInputWidths() {
	w := max(m.cardWidth()-12, 20)
	m.gen.passInput.Width = w
	m.setup.passInput.Width = w
	m.setup.confirmInput.Width = w
	m.setup.tokenInput.Width = w
	m.setup.handleInput.Width = w
	m.token.passInput.Width = w
	m.token.confirmInput.Width = w
	m.token.tokenInput.Width = w
	m.handle.input.Width = w
	m.enc.currentPassInput.Width = w
	m.enc.newPassInput.Width = w
	m.enc.confirmInput.Width = w
	m.check.input.Width = w
	m.migrate.passInput.Width = w
	m.migrate.confirmInput.Width = w
	m.reset.input.Width = w
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

func (m *Model) setBanner(kind bannerKind, msg string) {
	m.bannerKind = kind
	m.bannerMsg = msg
}

func (m *Model) clearBanner() {
	m.bannerKind = bannerNone
	m.bannerMsg = ""
}

func (m *Model) refreshStatus() {
	m.status = m.svc.Status()
}

func (m *Model) startLoading(msg string) tea.Cmd {
	m.reqGen++
	m.loading = true
	m.loadingMsg = msg
	m.clearBanner()
	return m.spinner.Tick
}

func (m *Model) stopLoading() {
	m.loading = false
	m.loadingMsg = ""
}

func (m *Model) enterHome() {
	m.reqGen++
	m.stopLoading()
	m.clearSensitiveInputs()
	m.screen = screenHome
	m.refreshStatus()
}

func (m *Model) clearSensitiveInputs() {
	m.gen.passInput.SetValue("")
	m.setup.passInput.SetValue("")
	m.setup.confirmInput.SetValue("")
	m.setup.tokenInput.SetValue("")
	m.token.passInput.SetValue("")
	m.token.confirmInput.SetValue("")
	m.token.tokenInput.SetValue("")
	m.enc.currentPassInput.SetValue("")
	m.enc.newPassInput.SetValue("")
	m.enc.confirmInput.SetValue("")
	m.migrate.passInput.SetValue("")
	m.migrate.confirmInput.SetValue("")
}

// Run launches the fullscreen Bubble Tea TUI with panic recovery to restore terminal state.
func Run(ctx context.Context, svc Service, mono bool) (err error) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Print("\x1b[?1049l")
			panic(r)
		}
	}()

	model := NewModel(svc, mono)
	program := tea.NewProgram(model, tea.WithAltScreen(), tea.WithContext(ctx))
	_, err = program.Run()
	return err
}
