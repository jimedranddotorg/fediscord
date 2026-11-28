package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jimed-rand/fediscord/internal/app"
	"github.com/jimed-rand/fediscord/pkg/storage"
)

const envPassphrase = "FEDISCORD_PASSPHRASE"

func newURLCmd(state *runtimeState) *cobra.Command {
	var openBrowser bool
	var manualMode bool
	var copyURL bool
	var passStdin bool

	cmd := &cobra.Command{
		Use:     "url",
		Aliases: []string{"gen", "generate", "link"},
		GroupID: "core",
		Short:   "Generate the Discord Fediverse verification URL",
		Long: "Requests the Mastodon verification URL from Discord.\n\n" +
			"Supports both Simple-Access mode (--open, launches your browser automatically) " +
			"and Manual mode (--manual, prints/copies the URL cleanly).",
		Example: "  fediscord url --open\n" +
			"  fediscord url --manual --copy\n" +
			"  fediscord url --json",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := newPrompter(state, cmd)
			st := state.svc.Status()

			if st.HasLegacyPlainToken && !st.HasToken {
				return errors.New("unencrypted legacy token detected; run 'fediscord migrate' first")
			}
			if !st.HasToken || !st.HasHandle {
				return errors.New("configuration incomplete; run 'fediscord setup' first")
			}

			pass, err := resolvePassphrase(cmd, p, state, st.Backend, passStdin, "Passphrase to decrypt Discord token")
			if err != nil {
				return err
			}

			res, err := state.svc.GenerateURL(cmd.Context(), pass, openBrowser && !manualMode)
			if err != nil {
				return err
			}

			copied := false
			if copyURL {
				if copyErr := state.svc.CopyURL(res.URL); copyErr != nil {
					p.warn("could not copy URL to clipboard: " + copyErr.Error())
				} else {
					copied = true
				}
			}

			if state.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), struct {
					app.URLResult
					Copied bool `json:"copied,omitempty"`
				}{
					URLResult: res,
					Copied:    copied,
				})
			}

			if !state.isInteractive() || manualMode || openBrowser {
				if res.Opened {
					p.ok("Opened verification URL in browser for @" + res.Handle)
				} else if res.OpenErr != "" {
					p.warn("Browser launch failed (" + res.OpenErr + "); copy the URL below manually.")
				}
				if copied {
					p.ok("Copied URL to clipboard.")
				}
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), res.URL)
				return nil
			}

			_, _ = fmt.Fprintln(cmd.OutOrStdout(), p.renderURLCard(res.URL))
			if copied {
				p.ok("Copied URL to clipboard.")
			}

			wantOpen, err := p.confirm(cmd.Context(), "Simple-access mode: open verification URL in your browser now?", true)
			if err != nil {
				return err
			}
			if wantOpen {
				if openErr := state.svc.OpenURL(cmd.Context(), res.URL); openErr != nil {
					p.warn("Browser launch failed (" + openErr.Error() + "); copy the URL printed above.")
				} else {
					p.ok("Browser launched. Approve the link in your browser to complete verification.")
				}
			} else {
				p.info("Manual mode: paste the URL above into your browser to finish verification.")
			}

			return nil
		},
	}

	cmd.Flags().BoolVarP(&openBrowser, "open", "o", false, "Simple-access mode: open URL directly in browser")
	cmd.Flags().BoolVarP(&manualMode, "manual", "m", false, "Manual mode: print URL without interactive browser prompt")
	cmd.Flags().BoolVarP(&copyURL, "copy", "c", false, "Copy generated URL to clipboard")
	cmd.Flags().BoolVar(&passStdin, "passphrase-stdin", false, "Read decryption passphrase from stdin")
	cmd.MarkFlagsMutuallyExclusive("open", "manual")

	return cmd
}

func newSetupCmd(state *runtimeState) *cobra.Command {
	var backendFlag string
	var handleFlag string
	var tokenStdin bool
	var passStdin bool
	var skipProbe bool

	cmd := &cobra.Command{
		Use:     "setup",
		GroupID: "core",
		Short:   "Configure encrypted Discord token and Fediverse handle",
		Example: "  fediscord setup\n" +
			"  printf '%s\\n' \"$TOKEN\" | fediscord setup --backend vault --handle @alice@mastodon.social --token-stdin",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := newPrompter(state, cmd)
			st := state.svc.Status()

			backend := storage.BackendUnknown
			if backendFlag != "" {
				parsed, err := storage.ParseBackend(backendFlag)
				if err != nil {
					return &exitError{code: 2, err: err}
				}
				if parsed == storage.BackendGPG && !st.GPGAvailable {
					return storage.ErrGPGAvailableRequired
				}
				backend = parsed
			} else {
				chosen, err := p.selectBackend(cmd.Context(), st.GPGAvailable)
				if err != nil {
					return err
				}
				backend = chosen
			}

			var passphrase string
			if passStdin {
				val, err := p.readLineFromStdin()
				if err != nil {
					return fmt.Errorf("reading passphrase from stdin: %w", err)
				}
				passphrase = val
			} else if envPass := os.Getenv(envPassphrase); envPass != "" {
				passphrase = envPass
			} else {
				var err error
				passphrase, err = p.promptNewPassphrase(cmd.Context(), backend, state.svc.ValidateVaultPassphrase)
				if err != nil {
					return err
				}
			}

			var token string
			if tokenStdin {
				val, err := p.readLineFromStdin()
				if err != nil {
					return fmt.Errorf("reading token from stdin: %w", err)
				}
				if _, err := state.svc.ValidateToken(val); err != nil {
					return err
				}
				token = val
			} else {
				p.info("Token guide: " + state.svc.Settings().TokenGuideURL)
				var err error
				token, err = p.inputSecret(cmd.Context(), "Discord user account token", func(s string) error {
					_, err := state.svc.ValidateToken(s)
					return err
				})
				if err != nil {
					return err
				}
			}

			handle := handleFlag
			if handle == "" {
				var err error
				handle, err = p.inputLine(cmd.Context(), "Fediverse handle", "@alice@mastodon.social", func(s string) error {
					_, err := state.svc.ValidateHandle(s)
					return err
				})
				if err != nil {
					return err
				}
			}

			normalized, err := state.svc.ValidateHandle(handle)
			if err != nil {
				return &exitError{code: 2, err: err}
			}

			if !skipProbe {
				check, err := state.svc.CheckHandle(cmd.Context(), normalized)
				if err != nil {
					return err
				}
				if !check.Compatible {
					p.warn("Instance check warning: " + check.Warning)
					if state.isInteractive() {
						cont, confErr := p.confirm(cmd.Context(), "Save configuration anyway?", false)
						if confErr != nil {
							return confErr
						}
						if !cont {
							p.info("Setup cancelled; nothing was saved.")
							return nil
						}
					} else if !state.assumeYes {
						return errors.New(check.Warning + " (pass --skip-probe or --yes to save anyway)")
					}
				} else {
					p.ok(fmt.Sprintf("Instance %s supports Mastodon API (%s)", check.Instance, check.Info.Version))
				}
			}

			saved, err := state.svc.SaveSetup(cmd.Context(), app.SetupInput{
				Token:      token,
				Handle:     normalized,
				Backend:    backend,
				Passphrase: passphrase,
			})
			if err != nil {
				return err
			}

			if state.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{
					"handle":  saved,
					"backend": string(backend),
					"dir":     state.svc.Paths().Dir,
				})
			}

			p.ok(fmt.Sprintf("Saved encrypted configuration (%s) for @%s", backend.Label(), saved))
			p.info("Next: run 'fediscord url --open' (simple-access) or 'fediscord url --manual'.")
			return nil
		},
	}

	cmd.Flags().StringVar(&backendFlag, "backend", "", "Encryption backend: vault or gpg")
	cmd.Flags().StringVar(&handleFlag, "handle", "", "Fediverse handle (username@instance.domain)")
	cmd.Flags().BoolVar(&tokenStdin, "token-stdin", false, "Read Discord token from stdin")
	cmd.Flags().BoolVar(&passStdin, "passphrase-stdin", false, "Read encryption passphrase from stdin")
	cmd.Flags().BoolVar(&skipProbe, "skip-probe", false, "Skip live /api/v1/instance compatibility probe")
	cmd.MarkFlagsMutuallyExclusive("token-stdin", "passphrase-stdin")

	return cmd
}

func newStatusCmd(state *runtimeState) *cobra.Command {
	return &cobra.Command{
		Use:     "status",
		GroupID: "core",
		Short:   "View stored configuration status and file paths without decrypting",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			st := state.svc.Status()
			if state.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), st)
			}

			out := cmd.OutOrStdout()
			tokenState := "not set"
			if st.HasToken {
				tokenState = "encrypted (" + st.BackendLabel + ")"
			} else if st.HasLegacyPlainToken {
				tokenState = "UNENCRYPTED LEGACY FILE (run 'fediscord migrate')"
			}

			handleState := "not set"
			if st.HasHandle {
				handleState = "@" + st.Handle
			}

			_, _ = fmt.Fprintf(out, "Token:            %s\n", tokenState)
			_, _ = fmt.Fprintf(out, "Fediverse handle: %s\n", handleState)
			_, _ = fmt.Fprintf(out, "GPG available:    %v\n", st.GPGAvailable)
			_, _ = fmt.Fprintf(out, "Config directory: %s\n", st.ConfigDir)
			_, _ = fmt.Fprintf(out, "Vault file:       %s\n", st.TokenVaultPath)
			_, _ = fmt.Fprintf(out, "GPG file:         %s\n", st.TokenGPGPath)
			_, _ = fmt.Fprintf(out, "Handle file:      %s\n", st.HandlePath)
			_, _ = fmt.Fprintf(out, "Settings file:    %s\n", st.SettingsPath)
			if st.HasLegacyDir {
				_, _ = fmt.Fprintf(out, "Legacy folder:    %s (run 'fediscord migrate')\n", st.LegacyDir)
			}

			return nil
		},
	}
}

func newCheckCmd(state *runtimeState) *cobra.Command {
	return &cobra.Command{
		Use:     "check <handle>",
		GroupID: "core",
		Short:   "Validate a Fediverse handle and probe Mastodon API compatibility",
		Example: "  fediscord check @alice@mastodon.social",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := state.svc.CheckHandle(cmd.Context(), args[0])
			if err != nil {
				return &exitError{code: 2, err: err}
			}

			if state.jsonOutput {
				if err := writeJSON(cmd.OutOrStdout(), res); err != nil {
					return err
				}
				if !res.Compatible {
					return errors.New(res.Warning)
				}
				return nil
			}

			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(out, "Handle:   @%s\n", res.Handle)
			_, _ = fmt.Fprintf(out, "Instance: %s\n", res.Instance)
			if res.Compatible {
				_, _ = fmt.Fprintf(out, "Status:   ✓ compatible (%s)\n", res.Info.Version)
				return nil
			}

			_, _ = fmt.Fprintf(out, "Status:   ✗ incompatible or unreachable (%s)\n", res.Warning)
			return errors.New(res.Warning)
		},
	}
}

func newTUICmd(state *runtimeState) *cobra.Command {
	return &cobra.Command{
		Use:     "tui",
		GroupID: "core",
		Short:   "Launch the fullscreen interactive terminal UI",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !state.deps.isTTY() {
				return usageError("tui requires an interactive terminal (use subcommands or --plain for non-TTY)")
			}

			mono := state.plainMode || !state.deps.supportsColor()
			return state.deps.runTUI(cmd.Context(), state.svc, mono)
		},
	}
}

func resolvePassphrase(
	_ *cobra.Command,
	p *prompter,
	state *runtimeState,
	backend storage.Backend,
	passStdin bool,
	promptTitle string,
) (string, error) {
	if passStdin {
		return p.readLineFromStdin()
	}
	if envPass := os.Getenv(envPassphrase); envPass != "" {
		return envPass, nil
	}
	if backend == storage.BackendGPG && !state.isInteractive() {
		return "", nil
	}
	if backend == storage.BackendGPG {
		return p.inputSecret(p.cmd.Context(), promptTitle+" (blank = gpg-agent/pinentry)", nil)
	}
	return p.inputSecret(p.cmd.Context(), promptTitle, func(s string) error {
		if strings.TrimSpace(s) == "" {
			return storage.ErrInvalidPassphrase
		}
		return nil
	})
}
