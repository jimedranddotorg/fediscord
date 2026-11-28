package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/jimed-rand/fediscord/pkg/storage"
	"github.com/jimed-rand/fediscord/pkg/terminal"
)

type prompter struct {
	state      *runtimeState
	cmd        *cobra.Command
	in         io.Reader
	reader     *bufio.Reader
	errOut     io.Writer
	useHuh     bool
	useColor   bool
	readSecret func() ([]byte, error)
}

func newPrompter(state *runtimeState, cmd *cobra.Command) *prompter {
	in := cmd.InOrStdin()
	reader := bufio.NewReader(in)

	secret := state.deps.secretReader
	if secret == nil || !state.deps.isTTY() {
		secret = func() ([]byte, error) {
			line, err := reader.ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			if errors.Is(err, io.EOF) && len(line) == 0 {
				return nil, io.EOF
			}
			return []byte(strings.TrimRight(line, "\r\n")), nil
		}
	}

	interactive := state.isInteractive()
	useColor := interactive && !state.plainMode && state.deps.supportsColor()

	return &prompter{
		state:      state,
		cmd:        cmd,
		in:         in,
		reader:     reader,
		errOut:     cmd.ErrOrStderr(),
		useHuh:     interactive && !state.plainMode && !isDumbTerm(),
		useColor:   useColor,
		readSecret: secret,
	}
}

func (p *prompter) huhTheme() *huh.Theme {
	if p.useColor {
		return huh.ThemeCharm()
	}
	return huh.ThemeBase()
}

type centeredFormModel struct {
	header  string
	form    *huh.Form
	width   int
	height  int
	useClr  bool
	aborted bool
}

func newCenteredFormModel(header string, form *huh.Form, useColor bool) centeredFormModel {
	w, h := terminal.Size()
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}

	form.WithWidth(min(max(w-10, 36), 68))

	return centeredFormModel{
		header: header,
		form:   form,
		width:  w,
		height: h,
		useClr: useColor,
	}
}

func (m centeredFormModel) Init() tea.Cmd {
	return m.form.Init()
}

func (m centeredFormModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.form.WithWidth(min(max(m.width-10, 36), 68))
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" || msg.String() == "esc" {
			m.aborted = true
			return m, tea.Quit
		}
	}

	updated, cmd := m.form.Update(msg)
	if f, ok := updated.(*huh.Form); ok {
		m.form = f
	}

	switch m.form.State {
	case huh.StateCompleted:
		return m, tea.Quit
	case huh.StateAborted:
		m.aborted = true
		return m, tea.Quit
	}

	return m, cmd
}

func (m centeredFormModel) View() string {
	cardW := min(max(m.width-6, 40), 74)

	border := lipgloss.RoundedBorder()
	borderStyle := lipgloss.NewStyle().Border(border).Padding(1, 2).Width(cardW)
	titleStyle := lipgloss.NewStyle().Bold(true)
	hintStyle := lipgloss.NewStyle().Faint(true)

	if m.useClr {
		accent := lipgloss.AdaptiveColor{Light: "#0B6E99", Dark: "#56D4DD"}
		muted := lipgloss.AdaptiveColor{Light: "#57606A", Dark: "#8B949E"}
		borderStyle = borderStyle.BorderForeground(accent)
		titleStyle = titleStyle.Foreground(accent)
		hintStyle = lipgloss.NewStyle().Foreground(muted)
	}

	header := titleStyle.Render(m.header)
	body := m.form.View()
	hint := hintStyle.Render("enter: continue  ·  esc / ctrl+c: cancel")

	card := borderStyle.Render(lipgloss.JoinVertical(lipgloss.Left, header, "", body))
	stack := lipgloss.JoinVertical(lipgloss.Center, card, hint)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, stack)
}

func (p *prompter) runCenteredForm(ctx context.Context, field huh.Field) error {
	form := huh.NewForm(huh.NewGroup(field)).
		WithTheme(p.huhTheme()).
		WithShowHelp(true)

	header := "fediscord · " + p.state.svc.Version()
	model := newCenteredFormModel(header, form, p.useColor)

	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprint(p.errOut, "\x1b[?1049l")
			panic(r)
		}
	}()

	prog := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithInput(p.in),
		tea.WithOutput(p.errOut),
		tea.WithContext(ctx),
	)
	finalModel, err := prog.Run()
	if err != nil {
		return err
	}
	if cm, ok := finalModel.(centeredFormModel); ok && cm.aborted {
		return huh.ErrUserAborted
	}

	return nil
}

func (p *prompter) inputLine(ctx context.Context, title, placeholder string, validate func(string) error) (string, error) {
	if !p.state.isInteractive() {
		return "", usageError("interactive input disabled; provide required flags")
	}

	if p.useHuh {
		var value string
		field := huh.NewInput().
			Title(title).
			Placeholder(placeholder).
			Value(&value)
		if validate != nil {
			field = field.Validate(validate)
		}

		if err := p.runCenteredForm(ctx, field); err != nil {
			return "", err
		}
		return strings.TrimSpace(value), nil
	}

	for {
		_, _ = fmt.Fprintf(p.errOut, "%s: ", title)
		line, err := p.reader.ReadString('\n')
		trimmed := strings.TrimSpace(line)
		if err != nil && (!errors.Is(err, io.EOF) || trimmed == "") {
			return "", err
		}
		if validate != nil {
			if valErr := validate(trimmed); valErr != nil {
				p.warn(valErr.Error())
				if errors.Is(err, io.EOF) {
					return "", valErr
				}
				continue
			}
		}
		return trimmed, nil
	}
}

func (p *prompter) inputSecret(ctx context.Context, title string, validate func(string) error) (string, error) {
	if !p.state.isInteractive() {
		return "", usageError("interactive input disabled; supply secret via stdin or interactive terminal")
	}

	if p.useHuh {
		var value string
		field := huh.NewInput().
			Title(title).
			EchoMode(huh.EchoModePassword).
			Value(&value)
		if validate != nil {
			field = field.Validate(validate)
		}

		if err := p.runCenteredForm(ctx, field); err != nil {
			return "", err
		}
		return strings.TrimSpace(value), nil
	}

	for {
		_, _ = fmt.Fprintf(p.errOut, "%s: ", title)
		raw, err := p.readSecret()
		_, _ = fmt.Fprintln(p.errOut)
		if err != nil {
			return "", err
		}
		val := strings.TrimSpace(string(raw))
		if validate != nil {
			if valErr := validate(val); valErr != nil {
				p.warn(valErr.Error())
				continue
			}
		}
		return val, nil
	}
}

func (p *prompter) selectBackend(ctx context.Context, gpgAvailable bool) (storage.Backend, error) {
	if !p.state.isInteractive() {
		return "", usageError("interactive input disabled; specify --backend vault or --backend gpg")
	}

	if p.useHuh {
		choice := storage.BackendVault
		opts := []huh.Option[storage.Backend]{
			huh.NewOption("Built-in Passphrase Vault (Argon2id + AES-256-GCM, cross-platform)", storage.BackendVault),
		}
		if gpgAvailable {
			opts = append(opts, huh.NewOption("GPG Symmetric (AES-256)", storage.BackendGPG))
		}

		field := huh.NewSelect[storage.Backend]().
			Title("Select encryption backend").
			Description("Plain-text token storage is disabled.").
			Options(opts...).
			Value(&choice)

		if err := p.runCenteredForm(ctx, field); err != nil {
			return storage.BackendUnknown, err
		}
		return choice, nil
	}

	_, _ = fmt.Fprintln(p.errOut, "Select encryption backend:")
	_, _ = fmt.Fprintln(p.errOut, "  1) Built-in Passphrase Vault (Argon2id + AES-256-GCM)")
	if gpgAvailable {
		_, _ = fmt.Fprintln(p.errOut, "  2) GPG Symmetric (AES-256)")
	} else {
		_, _ = fmt.Fprintln(p.errOut, "  2) GPG Symmetric (unavailable: gpg/gpg2 not found in PATH)")
	}

	for {
		_, _ = fmt.Fprint(p.errOut, "Backend (1 or 2): ")
		line, err := p.reader.ReadString('\n')
		trimmed := strings.TrimSpace(line)
		if err != nil && (!errors.Is(err, io.EOF) || trimmed == "") {
			return storage.BackendUnknown, err
		}
		switch trimmed {
		case "", "1":
			return storage.BackendVault, nil
		case "2":
			if !gpgAvailable {
				p.warn("gpg/gpg2 not found in PATH; select 1 for Built-in Passphrase Vault")
				continue
			}
			return storage.BackendGPG, nil
		default:
			p.warn("choose 1 or 2")
		}
	}
}

func (p *prompter) confirm(ctx context.Context, title string, defaultYes bool) (bool, error) {
	if p.state.assumeYes {
		return true, nil
	}
	if !p.state.isInteractive() {
		return false, usageError("confirmation required; pass --yes to confirm non-interactively")
	}

	if p.useHuh {
		value := defaultYes
		field := huh.NewConfirm().
			Title(title).
			Affirmative("Yes").
			Negative("No").
			Value(&value)

		if err := p.runCenteredForm(ctx, field); err != nil {
			return false, err
		}
		return value, nil
	}

	hint := "[y/N]"
	if defaultYes {
		hint = "[Y/n]"
	}
	_, _ = fmt.Fprintf(p.errOut, "%s %s: ", title, hint)
	line, err := p.reader.ReadString('\n')
	trimmed := strings.ToLower(strings.TrimSpace(line))
	if err != nil && (!errors.Is(err, io.EOF) || trimmed == "") {
		return false, err
	}
	if trimmed == "" {
		return defaultYes, nil
	}
	return trimmed == "y" || trimmed == "yes", nil
}

func (p *prompter) promptNewPassphrase(ctx context.Context, backend storage.Backend, validateFn func(string) error) (string, error) {
	if backend == storage.BackendGPG {
		if !p.state.isInteractive() {
			return "", nil
		}
		return p.inputSecret(ctx, "GPG passphrase (leave blank to use gpg-agent/pinentry)", nil)
	}

	for {
		pass, err := p.inputSecret(ctx, fmt.Sprintf("Vault passphrase (min %d characters)", storage.MinPassphraseLength), validateFn)
		if err != nil {
			return "", err
		}

		confirmPass, err := p.inputSecret(ctx, "Confirm vault passphrase", nil)
		if err != nil {
			return "", err
		}
		if pass != confirmPass {
			p.warn("passphrases do not match; try again")
			continue
		}
		return pass, nil
	}
}

func (p *prompter) readLineFromStdin() (string, error) {
	line, err := p.reader.ReadString('\n')
	trimmed := strings.TrimSpace(line)
	if err != nil && (!errors.Is(err, io.EOF) || trimmed == "") {
		return "", err
	}
	return trimmed, nil
}

func (p *prompter) ok(msg string) {
	if p.useColor {
		s := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#1E7F3E", Dark: "#5CE08A"})
		_, _ = fmt.Fprintln(p.errOut, s.Render("✓ "+msg))
		return
	}
	_, _ = fmt.Fprintln(p.errOut, "✓ "+msg)
}

func (p *prompter) warn(msg string) {
	if p.useColor {
		s := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#F2CC60"})
		_, _ = fmt.Fprintln(p.errOut, s.Render("! "+msg))
		return
	}
	_, _ = fmt.Fprintln(p.errOut, "! "+msg)
}

func (p *prompter) info(msg string) {
	_, _ = fmt.Fprintln(p.errOut, msg)
}

func (p *prompter) renderURLCard(rawURL string) string {
	if !p.useColor || !terminal.IsOutputTerminal() {
		return rawURL
	}

	w, _ := terminal.Size()
	boxW := min(max(w-6, 40), 74)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.AdaptiveColor{Light: "#1E7F3E", Dark: "#5CE08A"}).
		Padding(0, 1).
		Width(boxW).
		Render(rawURL)

	if w > boxW {
		return lipgloss.PlaceHorizontal(w, lipgloss.Center, box)
	}

	return box
}
