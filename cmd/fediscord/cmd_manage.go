package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/jimed-rand/fediscord/pkg/storage"
)

func newTokenCmd(state *runtimeState) *cobra.Command {
	var tokenStdin bool
	var passStdin bool
	var backendFlag string

	cmd := &cobra.Command{
		Use:     "token",
		GroupID: "manage",
		Short:   "Replace the stored Discord user token (always encrypted)",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := newPrompter(state, cmd)
			st := state.svc.Status()

			backend := st.Backend
			if backendFlag != "" {
				parsed, err := storage.ParseBackend(backendFlag)
				if err != nil {
					return &exitError{code: 2, err: err}
				}
				backend = parsed
			} else if backend == storage.BackendUnknown {
				chosen, err := p.selectBackend(cmd.Context(), st.GPGAvailable)
				if err != nil {
					return err
				}
				backend = chosen
			}

			var pass string
			if passStdin {
				val, err := p.readLineFromStdin()
				if err != nil {
					return err
				}
				pass = val
			} else if envPass := os.Getenv(envPassphrase); envPass != "" {
				pass = envPass
			} else {
				var err error
				pass, err = p.promptNewPassphrase(cmd.Context(), backend, state.svc.ValidateVaultPassphrase)
				if err != nil {
					return err
				}
			}

			var token string
			if tokenStdin {
				val, err := p.readLineFromStdin()
				if err != nil {
					return err
				}
				token = val
			} else {
				var err error
				token, err = p.inputSecret(cmd.Context(), "New Discord user token", func(s string) error {
					_, err := state.svc.ValidateToken(s)
					return err
				})
				if err != nil {
					return err
				}
			}

			if err := state.svc.UpdateToken(cmd.Context(), backend, token, pass); err != nil {
				return err
			}

			if state.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{"backend": string(backend), "status": "updated"})
			}
			p.ok("Discord token updated using " + backend.Label())
			return nil
		},
	}

	cmd.Flags().StringVar(&backendFlag, "backend", "", "Encryption backend override: vault or gpg")
	cmd.Flags().BoolVar(&tokenStdin, "token-stdin", false, "Read replacement Discord token from stdin")
	cmd.Flags().BoolVar(&passStdin, "passphrase-stdin", false, "Read encryption passphrase from stdin")
	cmd.MarkFlagsMutuallyExclusive("token-stdin", "passphrase-stdin")

	return cmd
}

func newHandleCmd(state *runtimeState) *cobra.Command {
	var skipProbe bool

	cmd := &cobra.Command{
		Use:     "handle [handle]",
		GroupID: "manage",
		Short:   "Update the stored Fediverse handle",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p := newPrompter(state, cmd)

			var rawHandle string
			if len(args) == 1 {
				rawHandle = args[0]
			} else {
				var err error
				rawHandle, err = p.inputLine(cmd.Context(), "New Fediverse handle", "@alice@mastodon.social", func(s string) error {
					_, err := state.svc.ValidateHandle(s)
					return err
				})
				if err != nil {
					return err
				}
			}

			normalized, err := state.svc.ValidateHandle(rawHandle)
			if err != nil {
				return &exitError{code: 2, err: err}
			}

			if !skipProbe {
				res, err := state.svc.CheckHandle(cmd.Context(), normalized)
				if err != nil {
					return err
				}
				if !res.Compatible {
					p.warn("Instance probe warning: " + res.Warning)
					if state.isInteractive() {
						cont, confErr := p.confirm(cmd.Context(), "Save handle anyway?", false)
						if confErr != nil {
							return confErr
						}
						if !cont {
							p.info("Handle update cancelled.")
							return nil
						}
					} else if !state.assumeYes {
						return errors.New(res.Warning + " (pass --skip-probe or --yes to save anyway)")
					}
				} else {
					p.ok(fmt.Sprintf("Instance %s supports Mastodon API (%s)", res.Instance, res.Info.Version))
				}
			}

			saved, err := state.svc.UpdateHandle(normalized)
			if err != nil {
				return err
			}

			if state.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{"handle": saved})
			}
			p.ok("Fediverse handle updated to @" + saved)
			return nil
		},
	}

	cmd.Flags().BoolVar(&skipProbe, "skip-probe", false, "Skip live /api/v1/instance compatibility probe")
	return cmd
}

func newEncryptionCmd(state *runtimeState) *cobra.Command {
	var targetFlag string

	cmd := &cobra.Command{
		Use:     "encryption",
		GroupID: "manage",
		Short:   "Switch encryption backend (vault/gpg) or rotate Vault passphrase",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := newPrompter(state, cmd)
			st := state.svc.Status()

			if st.HasLegacyPlainToken && !st.HasToken {
				return errors.New("unencrypted legacy token detected; run 'fediscord migrate' first")
			}

			var target storage.Backend
			if targetFlag != "" {
				parsed, err := storage.ParseBackend(targetFlag)
				if err != nil {
					return &exitError{code: 2, err: err}
				}
				target = parsed
			} else {
				chosen, err := p.selectBackend(cmd.Context(), st.GPGAvailable)
				if err != nil {
					return err
				}
				target = chosen
			}

			var currentPass string
			if st.HasToken {
				var err error
				currentPass, err = resolvePassphrase(cmd, p, state, st.Backend, false, "Current passphrase to unlock existing token")
				if err != nil {
					return err
				}
			}

			newPass, err := p.promptNewPassphrase(cmd.Context(), target, state.svc.ValidateVaultPassphrase)
			if err != nil {
				return err
			}

			if err := state.svc.SwitchEncryption(cmd.Context(), target, currentPass, newPass); err != nil {
				return err
			}

			if state.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{"backend": string(target), "status": "updated"})
			}
			p.ok("Encryption updated to " + target.Label())
			return nil
		},
	}

	cmd.Flags().StringVar(&targetFlag, "backend", "", "Target encryption backend: vault or gpg")
	return cmd
}

func newMigrateCmd(state *runtimeState) *cobra.Command {
	var targetFlag string
	var passStdin bool

	cmd := &cobra.Command{
		Use:     "migrate",
		GroupID: "manage",
		Short:   "Migrate legacy ~/.fediverse-discord config and encrypt plain-text tokens",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := newPrompter(state, cmd)
			st := state.svc.Status()

			if !st.HasLegacyDir && !st.HasLegacyPlainToken {
				if state.jsonOutput {
					return writeJSON(cmd.OutOrStdout(), storage.MigrationResult{})
				}
				p.info("No legacy configuration or plain-text token found.")
				return nil
			}

			target := storage.BackendVault
			if targetFlag != "" {
				parsed, err := storage.ParseBackend(targetFlag)
				if err != nil {
					return &exitError{code: 2, err: err}
				}
				target = parsed
			} else if state.isInteractive() {
				chosen, err := p.selectBackend(cmd.Context(), st.GPGAvailable)
				if err != nil {
					return err
				}
				target = chosen
			}

			var pass string
			if st.HasLegacyPlainToken {
				if passStdin {
					val, err := p.readLineFromStdin()
					if err != nil {
						return err
					}
					pass = val
				} else if envPass := os.Getenv(envPassphrase); envPass != "" {
					pass = envPass
				} else {
					var err error
					pass, err = p.promptNewPassphrase(cmd.Context(), target, state.svc.ValidateVaultPassphrase)
					if err != nil {
						return err
					}
				}
			}

			res, err := state.svc.MigrateLegacy(cmd.Context(), target, pass)
			if err != nil {
				return err
			}

			if state.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), res)
			}

			p.ok(fmt.Sprintf("Migration finished (encrypted plain token: %v, migrated handle: %v)", res.EncryptedPlainToken, res.MigratedHandle))
			return nil
		},
	}

	cmd.Flags().StringVar(&targetFlag, "backend", "", "Target encryption backend for legacy plain-text tokens: vault or gpg")
	cmd.Flags().BoolVar(&passStdin, "passphrase-stdin", false, "Read encryption passphrase from stdin")
	return cmd
}

func newResetCmd(state *runtimeState) *cobra.Command {
	return &cobra.Command{
		Use:     "reset",
		GroupID: "manage",
		Short:   "Permanently delete all stored fediscord data",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := newPrompter(state, cmd)

			if !state.assumeYes {
				if !state.isInteractive() {
					return usageError("refusing destructive reset non-interactively without --yes")
				}
				ans, err := p.inputLine(cmd.Context(), "Type DELETE to permanently remove all fediscord data", "DELETE", nil)
				if err != nil {
					return err
				}
				if ans != "DELETE" {
					p.info("Deletion cancelled.")
					return nil
				}
			}

			if err := state.svc.Reset(); err != nil {
				return err
			}

			if state.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{"status": "deleted", "dir": state.svc.Paths().Dir})
			}
			p.ok("Deleted configuration directory: " + state.svc.Paths().Dir)
			return nil
		},
	}
}
