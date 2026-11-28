// Package plain implements the zero-clutter line-oriented interactive fallback UI.
package plain

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jimed-rand/fediscord/internal/app"
	"github.com/jimed-rand/fediscord/pkg/config"
	"github.com/jimed-rand/fediscord/pkg/storage"
	"github.com/jimed-rand/fediscord/pkg/terminal"
)

const ruleWidth = 60

// Service defines the domain operations needed by the plain interactive runner.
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
	CopyURL(rawURL string) error
	MigrateLegacy(ctx context.Context, targetBackend storage.Backend, passphrase string) (storage.MigrationResult, error)
	Reset() error
}

// Options configures I/O and terminal behavior for the plain interactive UI.
type Options struct {
	In           io.Reader
	Out          io.Writer
	NoClear      bool
	Color        bool
	Width        int
	Height       int
	SecretReader func() ([]byte, error)
}

// Runner drives the line-oriented interactive menu.
type Runner struct {
	svc          Service
	in           *bufio.Reader
	out          io.Writer
	noClear      bool
	color        bool
	width        int
	height       int
	secretReader func() ([]byte, error)
	notice       string
	noticeErr    bool
}

// New constructs a Runner backed by svc and opts.
func New(svc Service, opts Options) *Runner {
	reader := bufio.NewReader(opts.In)
	secret := opts.SecretReader
	if secret == nil {
		secret = defaultSecretReader(reader)
	}

	w, h := opts.Width, opts.Height
	if w <= 0 && !opts.NoClear && terminal.IsOutputTerminal() {
		w, h = terminal.Size()
	}

	return &Runner{
		svc:          svc,
		in:           reader,
		out:          opts.Out,
		noClear:      opts.NoClear,
		color:        opts.Color,
		width:        w,
		height:       h,
		secretReader: secret,
	}
}

func defaultSecretReader(reader *bufio.Reader) func() ([]byte, error) {
	if terminal.IsInputTerminal() {
		return terminal.ReadPassword
	}

	return func() ([]byte, error) {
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

// Run executes the interactive plain menu loop until exit or EOF.
func (r *Runner) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		r.printHeader("Main Menu")
		r.printStatusStrip(r.svc.Status())
		r.flushNotice()
		r.printMenu()

		choice, err := r.prompt("Select option (1-9, h/?, q): ")
		if err != nil {
			if errors.Is(err, io.EOF) {
				r.println("")
				return nil
			}
			return err
		}

		switch strings.ToLower(choice) {
		case "1":
			if err := r.flowGenerateURL(ctx); err != nil {
				return err
			}
		case "2":
			if err := r.flowSetup(ctx); err != nil {
				return err
			}
		case "3":
			if err := r.flowStatus(); err != nil {
				return err
			}
		case "4":
			if err := r.flowUpdateToken(ctx); err != nil {
				return err
			}
		case "5":
			if err := r.flowUpdateHandle(ctx); err != nil {
				return err
			}
		case "6":
			if err := r.flowSwitchEncryption(ctx); err != nil {
				return err
			}
		case "7":
			if err := r.flowCheckHandle(ctx); err != nil {
				return err
			}
		case "8":
			if err := r.flowReset(); err != nil {
				return err
			}
		case "9", "q", "quit", "exit":
			r.clearScreen()
			r.println("Goodbye.")
			return nil
		case "h", "?", "help":
			if err := r.flowHelp(); err != nil {
				return err
			}
		case "m":
			if err := r.flowMigrateLegacy(ctx); err != nil {
				return err
			}
		default:
			r.setError(fmt.Sprintf("invalid option %q: choose 1-9, h/?, or q", choice))
		}
	}
}

func (r *Runner) flowGenerateURL(ctx context.Context) error {
	r.printHeader("Generate Connection URL")

	st := r.svc.Status()
	if st.HasLegacyPlainToken && !st.HasToken {
		r.warn("Legacy unencrypted token detected. Encrypting it first prevents leaks.")
		if err := r.flowMigrateLegacy(ctx); err != nil {
			return err
		}
		st = r.svc.Status()
	}

	if !st.HasToken || !st.HasHandle {
		r.errLine("Configuration incomplete. Run option 2 (Setup Configuration) first.")
		return r.waitEnter()
	}

	passphrase, err := r.promptUnlockPassphrase(st.Backend, "Passphrase to decrypt token")
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		r.errLine(err.Error())
		return r.waitEnter()
	}

	openBrowser, err := r.confirm("Simple-access mode: open URL in browser automatically? [Y/n]: ", true)
	if err != nil {
		return err
	}

	res, err := r.svc.GenerateURL(ctx, passphrase, openBrowser)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	r.ok("Authorization URL generated for @" + res.Handle)
	r.println("")
	r.println("  " + res.URL)
	r.println("")

	if res.Opened {
		r.ok("Browser launched. Approve the link in your browser to finish.")
	} else {
		if res.OpenErr != "" {
			r.warn("Could not open browser automatically: " + res.OpenErr)
		}
		r.println("Manual mode: copy the URL above into your browser and approve the link.")
		if copyErr := r.svc.CopyURL(res.URL); copyErr == nil {
			r.ok("URL copied to clipboard.")
		}
	}

	return r.waitEnter()
}

func (r *Runner) flowSetup(ctx context.Context) error {
	r.printHeader("Setup Configuration")

	st := r.svc.Status()
	if st.HasLegacyPlainToken || st.HasLegacyDir {
		r.warn("Legacy fediverse-discord data detected.")
		ok, err := r.confirm("Migrate legacy data and delete plain-text files instead? [y/N]: ", false)
		if err != nil {
			return err
		}
		if ok {
			return r.flowMigrateLegacy(ctx)
		}
	}

	r.println("Discord token guide: " + r.svc.Settings().TokenGuideURL)
	r.warn("User tokens grant full account access. Unencrypted storage is disabled.")
	r.println("")

	backend, err := r.chooseBackend(st.GPGAvailable)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		r.errLine(err.Error())
		return r.waitEnter()
	}

	passphrase, err := r.promptNewPassphrase(backend)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		r.errLine(err.Error())
		return r.waitEnter()
	}

	rawToken, err := r.promptSecret("Discord user token (hidden): ")
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		r.errLine(err.Error())
		return r.waitEnter()
	}

	if _, err := r.svc.ValidateToken(rawToken); err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	rawHandle, err := r.prompt("Fediverse handle (user@instance.domain): ")
	if err != nil {
		return err
	}

	check, err := r.svc.CheckHandle(ctx, rawHandle)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	if !check.Compatible {
		r.warn("Instance probe warning: " + check.Warning)
		cont, err := r.confirm("Save configuration anyway? [y/N]: ", false)
		if err != nil {
			return err
		}
		if !cont {
			r.setNotice("Setup cancelled; nothing was written.")
			return nil
		}
	} else {
		r.ok(fmt.Sprintf("Instance %s supports Mastodon API (%s)", check.Instance, check.Info.Version))
	}

	savedHandle, err := r.svc.SaveSetup(ctx, app.SetupInput{
		Token:      rawToken,
		Handle:     check.Handle,
		Backend:    backend,
		Passphrase: passphrase,
	})
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	r.setNotice(fmt.Sprintf("Saved encrypted configuration (%s) for @%s", backend.Label(), savedHandle))
	return nil
}

func (r *Runner) flowStatus() error {
	r.printHeader("Configuration Status")
	st := r.svc.Status()

	tokenState := "not set"
	if st.HasToken {
		tokenState = "stored (" + st.BackendLabel + ")"
	} else if st.HasLegacyPlainToken {
		tokenState = "UNENCRYPTED LEGACY FILE (migration required)"
	}

	handleState := "not set"
	if st.HasHandle {
		handleState = "@" + st.Handle
	}

	r.println("Token:            " + tokenState)
	r.println("Fediverse handle: " + handleState)
	r.println("Config directory: " + st.ConfigDir)
	r.println("Vault path:       " + st.TokenVaultPath)
	r.println("GPG path:         " + st.TokenGPGPath)
	r.println("Handle path:      " + st.HandlePath)
	r.println("Settings path:    " + st.SettingsPath)

	if st.HasLegacyDir {
		r.warn("Legacy directory found: " + st.LegacyDir + " (press m on menu to migrate)")
	}

	return r.waitEnter()
}

func (r *Runner) flowUpdateToken(ctx context.Context) error {
	r.printHeader("Update Discord Token")

	st := r.svc.Status()
	backend := st.Backend
	if backend == storage.BackendUnknown {
		var err error
		backend, err = r.chooseBackend(st.GPGAvailable)
		if err != nil {
			r.errLine(err.Error())
			return r.waitEnter()
		}
	}

	passphrase, err := r.promptNewPassphrase(backend)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	rawToken, err := r.promptSecret("New Discord user token (hidden): ")
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	if err := r.svc.UpdateToken(ctx, backend, rawToken, passphrase); err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	r.setNotice("Discord token updated using " + backend.Label())
	return nil
}

func (r *Runner) flowUpdateHandle(ctx context.Context) error {
	r.printHeader("Update Fediverse Handle")

	rawHandle, err := r.prompt("New Fediverse handle (user@instance.domain): ")
	if err != nil {
		return err
	}

	check, err := r.svc.CheckHandle(ctx, rawHandle)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	if !check.Compatible {
		r.warn("Instance probe warning: " + check.Warning)
		cont, err := r.confirm("Save handle anyway? [y/N]: ", false)
		if err != nil {
			return err
		}
		if !cont {
			r.setNotice("Handle update cancelled.")
			return nil
		}
	}

	saved, err := r.svc.UpdateHandle(check.Handle)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	r.setNotice("Fediverse handle updated to @" + saved)
	return nil
}

func (r *Runner) flowSwitchEncryption(ctx context.Context) error {
	r.printHeader("Encryption Settings")

	st := r.svc.Status()
	if st.HasLegacyPlainToken && !st.HasToken {
		return r.flowMigrateLegacy(ctx)
	}

	r.println("Current backend: " + st.BackendLabel)
	r.println("")

	target, err := r.chooseBackend(st.GPGAvailable)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	var currentPass string
	if st.HasToken {
		currentPass, err = r.promptUnlockPassphrase(st.Backend, "Current passphrase to unlock existing token")
		if err != nil {
			r.errLine(err.Error())
			return r.waitEnter()
		}
	}

	newPass, err := r.promptNewPassphrase(target)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	if err := r.svc.SwitchEncryption(ctx, target, currentPass, newPass); err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	r.setNotice("Encryption updated to " + target.Label())
	return nil
}

func (r *Runner) flowCheckHandle(ctx context.Context) error {
	r.printHeader("Check Instance Compatibility")

	rawHandle, err := r.prompt("Fediverse handle to check (user@instance.domain): ")
	if err != nil {
		return err
	}

	res, err := r.svc.CheckHandle(ctx, rawHandle)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	r.println("Normalized handle: @" + res.Handle)
	r.println("Instance:          " + res.Instance)
	if res.Compatible {
		r.ok("Mastodon-compatible API detected (" + res.Info.Version + ")")
	} else {
		r.warn("Not compatible or unreachable: " + res.Warning)
	}

	return r.waitEnter()
}

func (r *Runner) flowMigrateLegacy(ctx context.Context) error {
	r.printHeader("Migrate Legacy Data")
	st := r.svc.Status()

	if !st.HasLegacyDir && !st.HasLegacyPlainToken {
		r.println("No legacy data found.")
		return r.waitEnter()
	}

	target, err := r.chooseBackend(st.GPGAvailable)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	pass, err := r.promptNewPassphrase(target)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	res, err := r.svc.MigrateLegacy(ctx, target, pass)
	if err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	r.setNotice(fmt.Sprintf("Migration finished (encrypted plain token: %v, migrated handle: %v)", res.EncryptedPlainToken, res.MigratedHandle))
	return nil
}

func (r *Runner) flowReset() error {
	r.printHeader("Delete All Data")
	r.warn("This permanently deletes your encrypted token, handle, and settings.")

	answer, err := r.prompt("Type DELETE to confirm: ")
	if err != nil {
		return err
	}

	if answer != "DELETE" {
		r.setNotice("Deletion cancelled.")
		return nil
	}

	if err := r.svc.Reset(); err != nil {
		r.errLine(err.Error())
		return r.waitEnter()
	}

	r.setNotice("All local fediscord data deleted.")
	return nil
}

func (r *Runner) flowHelp() error {
	r.printHeader("Help & Compatibility")
	r.println("fediscord obtains a Discord Mastodon verification URL using your local")
	r.println("Discord user token and Fediverse handle. Open the URL in your browser")
	r.println("to approve the link on Discord and your Fediverse instance.")
	r.println("")
	r.println("Token security:")
	r.println("  Unencrypted storage is disabled. Choose Built-in Vault (cross-platform")
	r.println("  Argon2id + AES-256-GCM) or GPG Symmetric AES-256.")
	r.println("")
	r.println("Compatible instances:")
	r.println("  Mastodon, Akkoma, Pleroma, Glitch-Soc, Hometown (Mastodon v1 API).")
	r.println("Incompatible:")
	r.println("  " + strings.Join(r.svc.Settings().IncompatiblePlatforms, ", "))
	r.println("")
	r.println("Config directory: " + r.svc.Status().ConfigDir)
	return r.waitEnter()
}

func (r *Runner) chooseBackend(gpgAvailable bool) (storage.Backend, error) {
	r.println("Select encryption backend:")
	r.println("  1) Built-in Passphrase Vault (Argon2id + AES-256-GCM, cross-platform)")
	if gpgAvailable {
		r.println("  2) GPG Symmetric (AES-256)")
	} else {
		r.println("  2) GPG Symmetric (unavailable: gpg/gpg2 not found in PATH)")
	}

	for {
		choice, err := r.prompt("Backend (1 or 2): ")
		if err != nil {
			return storage.BackendUnknown, err
		}
		switch choice {
		case "1", "":
			return storage.BackendVault, nil
		case "2":
			if !gpgAvailable {
				r.warn("gpg/gpg2 is not installed in PATH; choose 1 for Built-in Passphrase Vault.")
				continue
			}
			return storage.BackendGPG, nil
		default:
			r.warn("Choose 1 or 2.")
		}
	}
}

func (r *Runner) promptNewPassphrase(backend storage.Backend) (string, error) {
	if backend == storage.BackendGPG {
		return r.promptSecret("GPG passphrase (leave blank to use gpg-agent/pinentry): ")
	}

	for {
		pass, err := r.promptSecret(fmt.Sprintf("Vault passphrase (min %d chars, hidden): ", storage.MinPassphraseLength))
		if err != nil {
			return "", err
		}
		if err := r.svc.ValidateVaultPassphrase(pass); err != nil {
			r.warn(err.Error())
			continue
		}

		confirmPass, err := r.promptSecret("Confirm vault passphrase (hidden): ")
		if err != nil {
			return "", err
		}
		if pass != confirmPass {
			r.warn("Passphrases do not match.")
			continue
		}

		return pass, nil
	}
}

func (r *Runner) promptUnlockPassphrase(backend storage.Backend, label string) (string, error) {
	if backend == storage.BackendGPG {
		return r.promptSecret(label + " (blank = gpg-agent/pinentry): ")
	}

	return r.promptSecret(label + " (hidden): ")
}

func (r *Runner) printHeader(title string) {
	r.clearScreen()
	if r.height > 22 {
		topPad := max((r.height-18)/3, 1)
		for range topPad {
			fmt.Fprintln(r.out)
		}
	}
	r.println(strings.Repeat("-", ruleWidth))
	r.println(fmt.Sprintf("  fediscord (%s) - %s", r.svc.Version(), title))
	r.println(strings.Repeat("-", ruleWidth))
	r.println("")
}

func (r *Runner) printStatusStrip(st app.StatusView) {
	tok := "no"
	if st.HasToken {
		tok = "yes (" + string(st.Backend) + ")"
	} else if st.HasLegacyPlainToken {
		tok = "LEGACY PLAIN (migrate with m)"
	}

	hdl := "no"
	if st.HasHandle {
		hdl = "@" + st.Handle
	}

	r.println(fmt.Sprintf("Status: token=%s | handle=%s", tok, hdl))
	if st.HasLegacyDir || st.HasLegacyPlainToken {
		r.warn("Legacy data found — press 'm' to migrate & encrypt.")
	}
	r.println("")
}

func (r *Runner) printMenu() {
	r.println("  1) Generate Connection URL (Simple-Access / Manual)")
	r.println("  2) Setup Configuration")
	r.println("  3) View Status & Paths")
	r.println("  4) Update Discord Token")
	r.println("  5) Update Fediverse Handle")
	r.println("  6) Encryption Settings (Vault / GPG)")
	r.println("  7) Check Instance Compatibility")
	r.println("  8) Delete All Data")
	r.println("  9) Exit  (h/?: help)")
	r.println("")
}

func (r *Runner) prompt(label string) (string, error) {
	fmt.Fprint(r.out, r.leftMargin()+label)
	line, err := r.in.ReadString('\n')
	trimmed := strings.TrimSpace(line)
	if err != nil {
		if errors.Is(err, io.EOF) && trimmed != "" {
			return trimmed, nil
		}
		return "", err
	}
	return trimmed, nil
}

func (r *Runner) promptSecret(label string) (string, error) {
	fmt.Fprint(r.out, r.leftMargin()+label)
	raw, err := r.secretReader()
	fmt.Fprintln(r.out)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func (r *Runner) confirm(label string, defaultYes bool) (bool, error) {
	ans, err := r.prompt(label)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return false, err
		}
		return false, err
	}

	switch strings.ToLower(ans) {
	case "":
		return defaultYes, nil
	case "y", "yes":
		return true, nil
	case "n", "no":
		return false, nil
	default:
		return false, nil
	}
}

func (r *Runner) waitEnter() error {
	r.println("")
	_, err := r.prompt("Press Enter to continue...")
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func (r *Runner) clearScreen() {
	if r.noClear || !terminal.IsOutputTerminal() {
		return
	}
	if seq := terminal.ClearScreen(); seq != "" {
		fmt.Fprint(r.out, seq)
	}
}

func (r *Runner) setNotice(msg string) {
	r.notice = msg
	r.noticeErr = false
}

func (r *Runner) setError(msg string) {
	r.notice = msg
	r.noticeErr = true
}

func (r *Runner) flushNotice() {
	if r.notice == "" {
		return
	}
	if r.noticeErr {
		r.errLine(r.notice)
	} else {
		r.ok(r.notice)
	}
	r.println("")
	r.notice = ""
	r.noticeErr = false
}

func (r *Runner) leftMargin() string {
	if r.width <= ruleWidth+2 {
		return ""
	}
	return strings.Repeat(" ", (r.width-ruleWidth)/2)
}

func (r *Runner) println(s string) {
	if s == "" {
		fmt.Fprintln(r.out)
		return
	}
	fmt.Fprintln(r.out, r.leftMargin()+s)
}

func (r *Runner) ok(s string) {
	r.println(r.paint("32", "✓ "+s))
}

func (r *Runner) warn(s string) {
	r.println(r.paint("33", "! "+s))
}

func (r *Runner) errLine(s string) {
	r.println(r.paint("31", "✗ "+s))
}

func (r *Runner) paint(ansiCode, msg string) string {
	if !r.color {
		return msg
	}
	return "\033[" + ansiCode + "m" + msg + "\033[0m"
}
