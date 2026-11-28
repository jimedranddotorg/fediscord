package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jimed-rand/fediscord/internal/app"
	"github.com/jimed-rand/fediscord/internal/plain"
	"github.com/jimed-rand/fediscord/internal/tui"
	"github.com/jimed-rand/fediscord/pkg/config"
	"github.com/jimed-rand/fediscord/pkg/terminal"
)

type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	return e.err.Error()
}

func (e *exitError) Unwrap() error {
	return e.err
}

func usageError(msg string) error {
	return &exitError{code: 2, err: errors.New(msg)}
}

type dependencies struct {
	version        string
	serviceFactory func(paths *config.Paths, settings config.Settings, version string) (*app.Service, error)
	isTTY          func() bool
	supportsColor  func() bool
	secretReader   func() ([]byte, error)
	runTUI         func(ctx context.Context, svc tui.Service, mono bool) error
	runPlain       func(ctx context.Context, svc plain.Service, opts plain.Options) error
}

func defaultDependencies(ver string) dependencies {
	return dependencies{
		version: ver,
		serviceFactory: func(paths *config.Paths, settings config.Settings, version string) (*app.Service, error) {
			return app.New(paths, settings, version), nil
		},
		isTTY:         terminal.IsTerminal,
		supportsColor: terminal.SupportsColor,
		secretReader:  terminal.ReadPassword,
		runTUI:        tui.Run,
		runPlain: func(ctx context.Context, svc plain.Service, opts plain.Options) error {
			return plain.New(svc, opts).Run(ctx)
		},
	}
}

type runtimeState struct {
	deps            dependencies
	svc             *app.Service
	configDir       string
	plainMode       bool
	jsonOutput      bool
	noInput         bool
	assumeYes       bool
	noClear         bool
	printConfigPath bool
}

func execute(ctx context.Context, args []string) error {
	cmd := newRootCmd(defaultDependencies(version))
	cmd.SetArgs(args)
	return cmd.ExecuteContext(ctx)
}

func newRootCmd(deps dependencies) *cobra.Command {
	state := &runtimeState{deps: deps}

	rootCmd := &cobra.Command{
		Use:           "fediscord",
		Short:         "Link a Mastodon-compatible Fediverse account to Discord",
		Long:          "fediscord connects your Fediverse handle to Discord's Mastodon connections flow while keeping your Discord token encrypted locally (Argon2id + AES-256-GCM Vault or GPG).",
		Version:       deps.version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Name() == "completion" || cmd.Name() == "help" {
				return nil
			}
			return state.initService()
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return state.runRoot(cmd)
		},
	}

	rootCmd.SetVersionTemplate("{{.Version}}\n")

	pf := rootCmd.PersistentFlags()
	pf.StringVar(&state.configDir, "config-dir", "", "Override the configuration directory path")
	pf.BoolVar(&state.plainMode, "plain", false, "Use plain line-oriented output and fallback menu")
	pf.BoolVar(&state.jsonOutput, "json", false, "Emit machine-readable JSON output")
	pf.BoolVar(&state.noInput, "no-input", false, "Disable interactive prompts")
	pf.BoolVarP(&state.assumeYes, "yes", "y", false, "Automatically accept confirmation prompts")
	pf.BoolVar(&state.noClear, "no-clear", false, "Do not clear the terminal screen in plain mode")

	rootCmd.Flags().BoolVar(&state.printConfigPath, "print-config-path", false, "Print resolved configuration paths and exit")

	rootCmd.AddGroup(
		&cobra.Group{ID: "core", Title: "Core Commands:"},
		&cobra.Group{ID: "manage", Title: "Credential & Config Management:"},
	)

	rootCmd.AddCommand(
		newURLCmd(state),
		newSetupCmd(state),
		newStatusCmd(state),
		newCheckCmd(state),
		newTUICmd(state),
		newTokenCmd(state),
		newHandleCmd(state),
		newEncryptionCmd(state),
		newMigrateCmd(state),
		newResetCmd(state),
	)

	return rootCmd
}

func (s *runtimeState) initService() error {
	paths, err := config.Load(s.configDir)
	if err != nil {
		return err
	}

	settings, err := paths.LoadSettings()
	if err != nil {
		return err
	}

	svc, err := s.deps.serviceFactory(paths, settings, s.deps.version)
	if err != nil {
		return err
	}

	s.svc = svc
	return nil
}

func (s *runtimeState) runRoot(cmd *cobra.Command) error {
	if s.printConfigPath {
		return writeStatusPaths(cmd.OutOrStdout(), s.svc.Status(), s.jsonOutput)
	}

	if s.noInput || !s.deps.isTTY() {
		return cmd.Help()
	}

	if s.plainMode || isDumbTerm() {
		return s.deps.runPlain(cmd.Context(), s.svc, plain.Options{
			In:           cmd.InOrStdin(),
			Out:          cmd.OutOrStdout(),
			NoClear:      s.noClear,
			Color:        !s.plainMode && s.deps.supportsColor(),
			SecretReader: s.deps.secretReader,
		})
	}

	mono := !s.deps.supportsColor()
	return s.deps.runTUI(cmd.Context(), s.svc, mono)
}

func (s *runtimeState) isInteractive() bool {
	return !s.noInput && s.deps.isTTY()
}

func isDumbTerm() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb")
}

func writeJSON(w io.Writer, value any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

func writeStatusPaths(w io.Writer, st app.StatusView, asJSON bool) error {
	if asJSON {
		return writeJSON(w, map[string]string{
			"config_dir":   st.ConfigDir,
			"legacy_dir":   st.LegacyDir,
			"token_vault":  st.TokenVaultPath,
			"token_gpg":    st.TokenGPGPath,
			"handle_file":  st.HandlePath,
			"backend_file": st.BackendPath,
			"settings":     st.SettingsPath,
		})
	}

	_, _ = fmt.Fprintf(w, "Config directory: %s\n", st.ConfigDir)
	_, _ = fmt.Fprintf(w, "Token (vault):    %s\n", st.TokenVaultPath)
	_, _ = fmt.Fprintf(w, "Token (GPG):      %s\n", st.TokenGPGPath)
	_, _ = fmt.Fprintf(w, "Fediverse handle: %s\n", st.HandlePath)
	_, _ = fmt.Fprintf(w, "Backend config:   %s\n", st.BackendPath)
	_, _ = fmt.Fprintf(w, "Settings file:    %s\n", st.SettingsPath)
	if st.HasLegacyDir {
		_, _ = fmt.Fprintf(w, "Legacy directory: %s\n", st.LegacyDir)
	}

	return nil
}
