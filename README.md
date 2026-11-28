# fediscord

A cross-platform Go CLI and terminal UI for linking a Mastodon-compatible Fediverse account to a Discord user profile, with mandatory local encryption for your Discord token.

---

## Overview

`fediscord` calls Discord's Connections API (`/api/v9/connections/mastodon/authorize`) to obtain the OAuth verification URL used to link a Fediverse identity to Discord.

It supports three terminal interaction modes sharing the same core workflows:

1. **Fullscreen Bubble Tea TUI** (`fediscord` on an interactive TTY, or `fediscord tui`) — keyboard-driven dashboard with masked inputs, live spinner feedback, resize handling, and `NO_COLOR`/`TERM=dumb` adaptation.
2. **Hybrid CLI + Styled Prompts** (`fediscord setup`, `fediscord url`, `fediscord status`, `fediscord check`, etc.) — scriptable subcommands with `--json`, `--yes`, `--no-input`, shell completions, and `huh`-powered interactive prompts when run in a terminal.
3. **Plain Line-Oriented Fallback** (`fediscord --plain` or `TERM=dumb`) — compact ASCII menu and accessible line prompts without full-screen rendering or color escape codes.

When generating a connection URL, both access modes are supported:

- **Simple-Access Mode (`--open` / `[o]` in TUI):** Opens the verification URL directly in your default browser (`$BROWSER`, `xdg-open`, `open`, or Windows URL handler) and prints the URL as a fallback if no browser launcher is available.
- **Manual Mode (`--manual` / `--copy` / `--json` / `[c]` in TUI):** Prints the URL cleanly (pipeable on stdout, or copied to clipboard via `wl-copy`/`xclip`/`xsel`/macOS/Windows) so you can paste and approve it manually.

---

## Supported Operating Systems (Linux, macOS, Windows & All BSD Variants)

Release builds compile with `CGO_ENABLED=0` so binaries require no system `libc` (`glibc` vs `musl` vs BSD `libc`) and run directly across:

| Family | Go `GOOS` | Architectures | Covered Operating Systems & Derivatives |
|--------|-----------|---------------|-----------------------------------------|
| **FreeBSD** | `freebsd` | `amd64`, `arm64`, `arm`, `386` | FreeBSD, GhostBSD, HardenedBSD, NomadBSD, helloSystem, ULBSD, MidnightBSD (FreeBSD ABI), TrueNAS Core, XigmaNAS, OPNsense, pfSense, ClonOS |
| **OpenBSD** | `openbsd` | `amd64`, `arm64`, `arm`, `386`, `ppc64`, `riscv64` | OpenBSD, FuguIta, adJ, LibertyBSD, HyperbolaBSD, SecBSD, UTMFW |
| **NetBSD** | `netbsd` | `amd64`, `arm64`, `arm`, `386` | NetBSD, OS108, Jibbed, smolBSD, PolyBSD |
| **DragonFly BSD** | `dragonfly` | `amd64` | DragonFly BSD |
| **Darwin** | `darwin` | `amd64`, `arm64` | macOS, Darwin, ravynOS |
| **Linux & BSD-like Linux** | `linux` | `amd64`, `arm64`, `arm`, `386` | Standard Linux distros plus BSD-inspired / musl distros: Void Linux, Chimera Linux, CRUX, Sabotage Linux |
| **Windows** | `windows` | `amd64`, `arm64`, `386` | Windows 10/11 (x64, ARM64, x86) |

*(Note: Legacy embedded 2.11BSD/4.4BSD PIC32/MIPS/VAX targets such as RetroBSD, DiscoBSD, LiteBSD, and discontinued appliance forks are outside Go's supported OS/architecture matrix.)*

### BSD-Specific Notes

- **Building on BSD:** Run `go build -o fediscord ./cmd/fediscord` directly with the native Go toolchain, or use `gmake` with the `Makefile` (`PREFIX=/usr/pkg` supported for NetBSD `pkgsrc`).
- **GPG (`gpg` or `gpg2`):** Both `gpg` and `gpg2` are detected automatically (`pkg install gnupg` on FreeBSD/DragonFly, `pkg_add gnupg` on OpenBSD, `pkgin install gnupg2` on NetBSD). If GnuPG is not installed, the built-in **Passphrase Vault** works out of the box with zero external tools.
- **Simple-Access Browser Launch:** Respects `$BROWSER` (colon-separated, e.g. `BROWSER=firefox:chromium`) before falling back to `xdg-open` / `sensible-browser`. Headless BSD firewalls/servers (OPNsense, pfSense, TrueNAS, SSH sessions) work smoothly with `--manual`.

---

## Encryption & Token Security

A Discord user token grants full access to your Discord account. **Unencrypted plain-text token storage is disabled.** All stored tokens use one of two encrypted backends:

| Backend | Identifier | Mechanism | Platform Support |
|---------|------------|-----------|------------------|
| **Built-in Passphrase Vault** | `vault` | Argon2id (`t=3`, `64 MiB`, `p=4`) + AES-256-GCM (`discord_token.vault`) | Linux, all BSDs, macOS, Windows (zero external tools) |
| **GPG Symmetric** | `gpg` | `gpg`/`gpg2 --symmetric --cipher-algo AES256` (`discord_token.enc`) | Any platform with `gpg` or `gpg2` in `PATH` |

All credential writes use atomic temp-file replacement with `0600` file permissions and `0700` directory permissions. Viewing status (`fediscord status`) reads non-secret metadata only and never triggers decryption.

### Migrating Legacy Configuration

Older versions stored credentials under `~/.fediverse-discord` (or `fediverse-discord` in AppData/Application Support) and permitted plain-text `discord_token.txt`.

Run:

```sh
fediscord migrate
```

This imports your handle and GPG token into the `fediscord` configuration folder, encrypts any legacy `discord_token.txt` into your chosen backend (`vault` or `gpg`), and overwrites and removes the plain-text token file.

---

## Requirements & Installation

- **Go 1.26 or later** ([https://go.dev/dl/](https://go.dev/dl/))
- **GNU make (`make` / `gmake`)** *(optional, for convenience targets)*
- **gpg / gpg2** *(optional, only required when selecting the `gpg` backend)*

### Build from Source

```sh
git clone https://github.com/jimedranddotorg/fediscord.git
cd fediscord
make build
```

Or directly with Go on any supported host (including BSDs without `gmake`):

```sh
CGO_ENABLED=0 go build -o fediscord ./cmd/fediscord
```

Install system-wide on Linux, macOS, or BSD:

```sh
make install                 # installs to /usr/local/bin/fediscord
make install PREFIX=/usr/pkg # example for NetBSD pkgsrc prefix
```

Cross-compile release binaries for Linux, macOS, Windows, and all BSDs into `./dist/`:

```sh
make release
```

---

## Automated Rolling Snapshot Releases

`.github/workflows/release.yml` and `.goreleaser.yml` automatically publish snapshot releases on every push to `main` (and via manual `workflow_dispatch`):

- Runs `go vet` across Linux, Windows, macOS, FreeBSD, OpenBSD, NetBSD, and DragonFly BSD plus `go test -race -shuffle=on ./...`.
- Classifies each commit into a release tag using the 6-character commit SHA and commit UTC date (`yymmdd`):
  - **`<6code>-yymmdd-dirty`** (standard release): triggered for `feat:` commits, breaking changes (`!:` / `BREAKING CHANGE`), `[big]`/`[major]` markers, or larger multi-file code changes (`>= 6` files or `>= 250` lines).
  - **`<6code>-yymmdd-smalldirty`** (pre-release): triggered automatically for smaller fixes (`fix:`, `docs:`, `ci:`, `chore:`, `test:`, `style:`, small `refactor:`) or `[small]` markers.
  - Add `[skip release]` in a commit message to skip publishing for that commit.
- Attaches `CGO_ENABLED=0` release archives for all 24 OS/architecture targets, `checksums.txt`, and generated change notes since the previous snapshot release.

---

## Usage

### Launch Interactive Mode

```sh
fediscord          # Fullscreen TUI on TTY (falls back to help when piped)
fediscord tui      # Force fullscreen TUI
fediscord --plain  # Compact ASCII menu & line prompts
```

### CLI Commands

| Command | Purpose |
|---------|---------|
| `fediscord setup` | Configure encrypted Discord token and Fediverse handle |
| `fediscord url` | Generate Discord Fediverse verification URL (`--open`, `--manual`, `--copy`, `--json`) |
| `fediscord status` | Show non-secret config status, active backend, and file paths |
| `fediscord check <handle>` | Validate handle format and probe `/api/v1/instance` compatibility |
| `fediscord token` | Replace stored Discord token using active encryption backend |
| `fediscord handle [handle]` | Update stored Fediverse handle with compatibility probe |
| `fediscord encryption` | Switch between `vault` and `gpg` or rotate your Vault passphrase |
| `fediscord migrate` | Migrate legacy `~/.fediverse-discord` files and encrypt plain-text tokens |
| `fediscord reset` | Permanently delete all stored configuration (`--yes` for scripts) |
| `fediscord completion` | Generate shell completions (`bash`, `zsh`, `fish`, `powershell`) |

### Common Examples

```sh
# Interactive setup wizard
fediscord setup

# Simple-access mode: decrypt token and launch browser directly
fediscord url --open

# Manual mode: print URL only (pipe-friendly)
fediscord url --manual

# Machine-readable status (no decryption prompt)
fediscord status --json

# Check whether an instance supports the Mastodon API
fediscord check @alice@mastodon.social

# Switch from GPG to Built-in Passphrase Vault (or rotate Vault passphrase)
fediscord encryption --backend vault

# Non-interactive setup via stdin/env
export FEDISCORD_PASSPHRASE="your-strong-passphrase"
printf '%s\n' "$DISCORD_TOKEN" | fediscord setup --backend vault --handle @alice@mastodon.social --token-stdin
```

### Global Flags

| Flag | Description |
|------|-------------|
| `--config-dir <path>` | Override the configuration directory path |
| `--plain` | Disable TUI/colors and use plain output |
| `--json` | Emit structured JSON on stdout |
| `--no-input` | Disable all interactive prompts |
| `-y`, `--yes` | Automatically accept confirmation prompts |
| `--no-clear` | Skip screen clearing in `--plain` mode |
| `--print-config-path` | Print resolved file paths and exit |
| `--version` | Print embedded version string and exit |

---

## Fediverse Instance Compatibility

Discord's Mastodon connection flow expects a Mastodon-compatible REST API (`/api/v1/instance` and OAuth endpoints):

- **Usually compatible:** Mastodon, Akkoma, Pleroma, Glitch-Soc, Hometown, and forks implementing Mastodon v1 endpoints.
- **Incompatible:** Misskey, Firefish, Calckey, Foundkey, Sharkey, Iceshrimp (different API architecture).

`fediscord check <handle>` probes `https://<instance>/api/v1/instance` and warns if the server is unreachable or identifies as an incompatible stack.

---

## Configuration Storage & Overrides

Configuration is stored under your OS user configuration folder (`os.UserConfigDir()`) in a directory named `fediscord`:

| OS | Default Directory |
|----|-------------------|
| Linux & BSDs (FreeBSD, OpenBSD, NetBSD, DragonFly) | `$XDG_CONFIG_HOME/fediscord` (typically `~/.config/fediscord`) |
| macOS / Darwin | `~/Library/Application Support/fediscord` |
| Windows | `%AppData%\fediscord` |

Files inside the directory:

| File | Purpose |
|------|---------|
| `discord_token.vault` | Token encrypted with Argon2id + AES-256-GCM (`0600`) |
| `discord_token.enc` | Token encrypted with GPG symmetric AES-256 (`0600`) |
| `fediverse_handle.txt` | Normalized Fediverse handle (`0600`) |
| `encryption_backend` | Active backend identifier (`vault` or `gpg`, `0600`) |
| `settings.json` | Optional operational settings override |

Operational settings can also be overridden via `settings.json` or environment variables:

- `FEDISCORD_CONFIG_DIR`
- `FEDISCORD_DISCORD_AUTHORIZE_URL`
- `FEDISCORD_FEDIVERSE_SCHEME`
- `FEDISCORD_HTTP_TIMEOUT_SECONDS`
- `FEDISCORD_TOKEN_GUIDE_URL`
- `FEDISCORD_INCOMPATIBLE_PLATFORMS` (comma-separated)
- `FEDISCORD_PASSPHRASE` (optional non-interactive passphrase input)

---

## Project Structure

```text
fediscord/
├── cmd/fediscord/      Cobra CLI commands, prompt adapters, and entry point
├── internal/
│   ├── app/            Application service coordinating domain workflows
│   ├── plain/          Compact ASCII line-oriented interactive menu
│   └── tui/            Fullscreen Bubble Tea UI (Elm architecture)
├── pkg/
│   ├── browser/        HTTPS-validated cross-platform browser launcher ($BROWSER / xdg-open / open / rundll32)
│   ├── config/         Config paths (`fediscord`), settings, and legacy paths
│   ├── discord/        Discord Mastodon authorization client & token sanitizer
│   ├── fediverse/      Handle validation and Mastodon API probe client
│   ├── storage/        Argon2id/AES-GCM vault, GPG/GPG2 loopback wrapper, migration
│   └── terminal/       Terminal TTY/color capability and console helpers
├── .github/workflows/  CI (ci.yml) and automated tag/edge releases (release.yml)
├── .goreleaser.yml     Multi-OS / BSD archive & checksum release configuration
├── .golangci.yml       Linter configuration
├── Makefile            Build, test, vet, lint, install, and cross-compile targets
└── README.md
```

---

## Development & Contributing

Run the verification suite locally:

```sh
make fmt
make vet
make test-race
make lint   # requires golangci-lint
make audit  # requires govulncheck
```

Contribution guidelines:

- Follow standard Go conventions (`gofmt`, godoc comments on exported symbols, wrapped `%w` errors, `errors.Is` / `errors.AsType`).
- Isolate OS-specific behavior behind `//go:build` files (`pkg/terminal`, `pkg/browser`, `pkg/config`, `pkg/storage`) rather than scattering runtime OS checks.
- Keep `cmd/fediscord` thin and route shared logic through `internal/app` and `pkg/`.
- Externalize configurable endpoints, timeouts, and platform lists through `pkg/config.Settings`.
- Add table-driven tests (`*_test.go`) for new behavior and ensure `go test -race -shuffle=on ./...` passes.

---

## License

GNU General Public License v2.0 — James "Jim" Ed Randson. See [LICENSE](./LICENSE).
