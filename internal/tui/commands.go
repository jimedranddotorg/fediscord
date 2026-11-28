package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jimed-rand/fediscord/internal/app"
	"github.com/jimed-rand/fediscord/pkg/storage"
)

const opTimeout = 20 * time.Second

type checkFinishedMsg struct {
	gen    int
	result app.CheckResult
	err    error
}

type setupSavedMsg struct {
	gen    int
	handle string
	err    error
}

type urlGeneratedMsg struct {
	gen    int
	result app.URLResult
	err    error
}

type browserOpenedMsg struct {
	gen int
	err error
}

type urlCopiedMsg struct {
	gen int
	err error
}

type tokenUpdatedMsg struct {
	gen     int
	backend storage.Backend
	err     error
}

type handleSavedMsg struct {
	gen    int
	handle string
	err    error
}

type encryptionSwitchedMsg struct {
	gen     int
	backend storage.Backend
	err     error
}

type migratedMsg struct {
	gen    int
	result storage.MigrationResult
	err    error
}

type resetDoneMsg struct {
	gen int
	err error
}

func cmdCheckHandle(svc Service, gen int, rawHandle string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
		defer cancel()

		res, err := svc.CheckHandle(ctx, rawHandle)
		return checkFinishedMsg{gen: gen, result: res, err: err}
	}
}

func cmdSaveSetup(svc Service, gen int, input app.SetupInput) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
		defer cancel()

		handle, err := svc.SaveSetup(ctx, input)
		return setupSavedMsg{gen: gen, handle: handle, err: err}
	}
}

func cmdGenerateURL(svc Service, gen int, passphrase string, openInBrowser bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
		defer cancel()

		res, err := svc.GenerateURL(ctx, passphrase, openInBrowser)
		return urlGeneratedMsg{gen: gen, result: res, err: err}
	}
}

func cmdOpenURL(svc Service, gen int, rawURL string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
		defer cancel()

		err := svc.OpenURL(ctx, rawURL)
		return browserOpenedMsg{gen: gen, err: err}
	}
}

func cmdCopyURL(svc Service, gen int, rawURL string) tea.Cmd {
	return func() tea.Msg {
		return urlCopiedMsg{gen: gen, err: svc.CopyURL(rawURL)}
	}
}

func cmdUpdateToken(svc Service, gen int, backend storage.Backend, token, passphrase string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
		defer cancel()

		err := svc.UpdateToken(ctx, backend, token, passphrase)
		return tokenUpdatedMsg{gen: gen, backend: backend, err: err}
	}
}

func cmdUpdateHandle(svc Service, gen int, handle string) tea.Cmd {
	return func() tea.Msg {
		saved, err := svc.UpdateHandle(handle)
		return handleSavedMsg{gen: gen, handle: saved, err: err}
	}
}

func cmdSwitchEncryption(svc Service, gen int, target storage.Backend, currentPass, newPass string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
		defer cancel()

		err := svc.SwitchEncryption(ctx, target, currentPass, newPass)
		return encryptionSwitchedMsg{gen: gen, backend: target, err: err}
	}
}

func cmdMigrateLegacy(svc Service, gen int, target storage.Backend, passphrase string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
		defer cancel()

		res, err := svc.MigrateLegacy(ctx, target, passphrase)
		return migratedMsg{gen: gen, result: res, err: err}
	}
}

func cmdReset(svc Service, gen int) tea.Cmd {
	return func() tea.Msg {
		return resetDoneMsg{gen: gen, err: svc.Reset()}
	}
}
