# xlocal

![Go](https://badgers.space/badge/go/1.24+/blue?corner_radius=m)
![License](https://badgers.space/badge/license/MIT/green?corner_radius=m)

**Stop typing `http://127.0.0.1:5173`.** `xlocal` turns your local dev servers into real, trusted HTTPS domains like `https://anh.go` or `https://myapp.test` — with an all-in-one interactive TUI, guided setup wizard, automatic Vite/Astro config patching, multi-service path routing, and built-in diagnostics.

> **Built on the shoulders of [`peterldowns/localias`](https://github.com/peterldowns/localias)** — `xlocal` is an actively evolved fork by [chasoft](https://github.com/chasoft) with full credit to [Peter Downs](https://github.com/peterldowns) for creating the original proxy, `/etc/hosts` controller, and Caddy-powered local PKI. See [Credits & Origin](#credits--origin) below.

---

## Why `xlocal` Exists

The original `localias` nailed the core proxy, but getting a real dev setup working smoothly still meant memorizing manual steps and troubleshooting gotchas (documented in our post: [Ditch localhost: pretty HTTPS dev domains with localias](https://anh.pw/posts/ditch-localhost-pretty-https-dev-domains-with-localias)):

- Granting Linux `cap_net_bind_service` (`setcap`) after every install or upgrade
- Remembering to reload the daemon after every `set` to avoid `DNS_PROBE_FINISHED_NXDOMAIN`
- Manually editing `vite.config.*` / `astro.config.*` (`server.allowedHosts`) for every repo
- Wiring up auto-start on boot (`systemd` / `launchd`)
- Routing multiple services under one domain (`/api/* -> 8080`, `/ -> 5173`)
- Fixing Firefox's root CA warning and diagnosing port `80`/`443` or Chrome Secure DNS issues

`xlocal` turns that whole workflow into a **guided, all-in-one CLI + TUI** that handles everything for you — while keeping a clean, scriptable CLI and human-readable YAML config.

---

## What's Inside

- **Interactive 4-Tab TUI (`xlocal` / `xlocal ui`)**: live daemon/setcap/autostart status, upstream port health, `/etc/hosts` sync, one-key alias management, doctor auto-fixes, pre-filled troubleshooting guide, and daemon log viewer.
- **Guided First-Run Setup Wizard (`xlocal setup`)**: detects OS/WSL, applies Linux `setcap`, checks port `80`/`443` conflicts, discovers running local dev ports, validates domain suffixes, starts the proxy, and optionally enables auto-start on reboot.
- **One-Command Project Onboarding (`xlocal link`)**: `cd` into any repo and run `xlocal link` — infers the project domain & dev port, saves the alias, reloads the proxy, updates `vite.config.*` / `astro.config.*`, and opens the browser.
- **Vite & Astro Shortcut (`xlocal config [path]`)**: lexer-aware JS/TS updater that detects `vite.config.*` and `astro.config.*`, previews a colorized diff, and safely updates `server.allowedHosts` (exact host or wildcard like `.go`).
- **Multi-Service Path Routing**: split one domain across multiple local services (`xlocal set anh.go 5173 --route /api/*=8080 --reload`) via Caddy `handle_path`.
- **Doctor & Auto-Fix (`xlocal doctor`)**: diagnoses `setcap`, port conflicts, daemon state, `/etc/hosts` drift, root CA, **Firefox trust (`policies.json` auto-fix)**, auto-start service, suffix caveats, and upstream ports.
- **Daily Shortcuts**: `xlocal open`, `xlocal test`, `xlocal logs -f`, `xlocal service install`, `xlocal up/down`, and `set/rm --reload`.
- **100% Local & Single Binary**: powered by embedded [Caddy](https://caddyserver.com/), zero external runtime, zero telemetry.

---

## Install & Build

### Option 1: Install via npm (prebuilt binary)

Requires **Node.js 18+** (macOS or Linux/WSL2, `x64` or `arm64`). Downloads the matching prebuilt Go binary from GitHub Releases during `postinstall` with SHA-256 verification:

```bash
npm install -g xlocal-cli
# or run without installing globally:
npx xlocal-cli
```

Then launch the guided setup (on Linux, the setup wizard will offer to run `sudo setcap` for ports `80`/`443`):

```bash
xlocal
```

### Option 2: Build from source

Requires **Go 1.24+** and `make` (Linux, macOS, or WSL2).

```bash
git clone https://github.com/chasoft/xlocal.git
cd xlocal

# 1-command build + install to ~/.local/bin/xlocal + Linux setcap:
make install
```

Make sure `~/.local/bin` is in your `PATH`, then launch the guided setup:

```bash
xlocal
```

### Other `make` targets
```bash
make build    # build ./bin/xlocal with version & git commit ldflags
make install  # build + install to ~/.local/bin/xlocal + grant Linux cap_net_bind_service
make test     # run all Go unit tests
make vet      # run go vet across all packages
make dev      # run from source without installing
make clean    # remove ./bin and ./result
```

*(Prefer `just`? `Justfile` includes the same `just build`, `just install`, `just test`, and `just lint` recipes.)*

---

## Quickstart

### 1. Run the interactive TUI (or first-time wizard)
```bash
xlocal
```
- **First run** (or missing Linux `setcap`): walks you through permissions, your first alias, `/etc/hosts` + CA setup, and optional `systemd` / `launchd` auto-start.
- **Everyday use**: opens the interactive dashboard with keyboard shortcuts:
  - `a` add · `e` edit · `d` delete · `v` update Vite/Astro config
  - `s` start/stop · `r` reload · `t` live HTTPS probe · `o` open in browser
  - `1`–`4` or `Tab` switch between **Aliases**, **Doctor**, **Troubleshoot**, and **Logs**

### 2. Onboard a project in one command (`xlocal link`)
```bash
cd ~/projects/my-app
xlocal link
```
Detects your folder slug, saved default suffix (e.g. `.go` or `.test`), dev port (`vite.config.*`, `astro.config.*`, `package.json`), registers the alias, reloads the proxy, and updates `server.allowedHosts` with a diff preview.

### 3. Fix Vite / Astro `allowedHosts` in any repo (`xlocal config`)
```bash
cd ~/projects/my-app
xlocal config                             # interactive in current directory
xlocal config ~/projects/other-app        # target another folder or config file
xlocal config . -a anh.go --dry-run       # preview diff without writing
xlocal config . -a anh.go --wildcard -y   # allow all *.go domains non-interactively
```

### 4. Route multiple services under one domain
```bash
# Route / -> localhost:5173 and /api/* -> localhost:8080
xlocal set anh.go 5173 --route /api/*=8080 --reload

# Add another path route later
xlocal set anh.go/ws/* 9090 --reload
```

### 5. Daily shortcuts & diagnostics
```bash
xlocal open              # open an alias in your default browser
xlocal test              # verify /etc/hosts, upstream ports, DNS, TLS, and HTTP status
xlocal logs -f           # follow daemon logs live
xlocal doctor            # interactive health check + one-key auto-fixes
xlocal doctor --plain    # plain text diagnostics for CI / scripts
xlocal service install   # auto-start on login/reboot (systemd on Linux, launchd on macOS)
```

---

## Command Reference

Run `xlocal -h` or `xlocal <command> --help` for full usage details.

| Command | Aliases | What it does |
| --- | --- | --- |
| `xlocal` | — | Guided setup on first run, interactive TUI dashboard thereafter (help in non-TTY) |
| `xlocal setup` | `init`, `wizard` | Run the step-by-step guided setup wizard |
| `xlocal ui` | `tui`, `dashboard` | Launch the 4-tab interactive TUI dashboard |
| `xlocal link [path]` | — | One-command project onboarding (alias + reload + Vite/Astro config) |
| `xlocal config [path]` | `cfg`, `configure` | Detect & update Vite/Astro `server.allowedHosts` in `.` or `[path]` |
| `xlocal vite [alias] [path]` | `allow`, `allow-host` | Update Vite/Astro `server.allowedHosts` for a specific alias |
| `xlocal doctor` | `check`, `diagnose` | Run health checks, one-key auto-fixes, and troubleshooting guides (`--plain`) |
| `xlocal test [alias]` | `probe`, `ping` | Verify `/etc/hosts`, upstream port(s), DNS, TLS trust, and HTTP response |
| `xlocal open [alias]` | `browse` | Open an alias in the default browser |
| `xlocal logs` | `log` | Print (`-n`) or live-follow (`-f`) daemon logs |
| `xlocal service` | — | Manage auto-start on boot (`install`, `uninstall`, `status`) |
| `xlocal set` | `add`, `upsert`, `update`, `edit` | Add/edit alias (supports `--route /path/*=port` and `--reload`) |
| `xlocal rm` | `remove`, `delete` | Remove alias(es) (supports `--reload`) |
| `xlocal list` | `l`, `ls`, `show` | List configured aliases |
| `xlocal clear` | — | Remove all aliases |
| `xlocal import` | — | Import aliases from another YAML config file |
| `xlocal start` | `reload`, `restart`, `up` | Sync `/etc/hosts` and start/reload the background proxy daemon |
| `xlocal stop` | `down` | Stop the background proxy daemon |
| `xlocal status` | `ps` | Show daemon status |
| `xlocal run` | — | Run the proxy server in the foreground |
| `xlocal debug` | — | Print config path/contents, inspect `/etc/hosts`, or manage root CA cert |

---

## Configuration

### Config file resolution order
1. `--configfile <path>` flag
2. `XLOCAL_CONFIGFILE=<path>` environment variable
3. `./.xlocal.yaml` in the current directory
4. `<git-repo-root>/.xlocal.yaml` (great for sharing team aliases in git)
5. `$XDG_CONFIG_HOME/xlocal.yaml` (`~/.config/xlocal.yaml` on Linux/WSL, `~/Library/Application Support/xlocal.yaml` on macOS)

Personal CLI preferences (like your saved default suffix) live in `$XDG_CONFIG_HOME/xlocal-prefs.yaml` (overrideable via `XLOCAL_SUFFIX=.go`), keeping shared `.xlocal.yaml` files clean.

### YAML syntax
```yaml
# Single-port aliases
myapp.test: 5173                    # HTTPS + HTTP redirect (default)
anh.go: 3512                        # custom local suffix
http://plain.test: 9001             # HTTP only

# Multi-service path routing under one domain
stack.go:
  /: 5173
  /api/*: 8080
```

---

## Troubleshooting

Run `xlocal doctor` to detect and fix most issues automatically.

| Symptom | Cause | Fix |
| --- | --- | --- |
| `DNS_PROBE_FINISHED_NXDOMAIN` | Proxy wasn't started/reloaded yet | `xlocal start` (or use `xlocal set ... --reload`) |
| `not allowed to bind to ports 443/80` | Linux blocks non-root ports `< 1024` | `make install` or `sudo setcap 'cap_net_bind_service=+ep' "$(which xlocal)"` |
| `Blocked request. This host is not allowed` | Vite / Astro host header check | Run `xlocal config` inside the repo, then restart the dev server |
| Config edit has no effect | Stale dev server still holds the port | `ss -ltnp \| grep :<port>` (Linux) or `lsof -nP -iTCP:<port> -sTCP:LISTEN` (macOS), kill & restart |
| `/etc/hosts` is set, Chrome still fails | Chrome Secure DNS (DoH) | Turn off "Use secure DNS" in `chrome://settings/security` |
| Certificate warning in Firefox | Firefox ignores OS trust store by default | Press `[f]` on the Firefox check in `xlocal doctor` (writes `policies.json`) and restart Firefox |
| Certificate warning on Windows browser (WSL) | Windows host lacks WSL root CA | Run `xlocal debug cert --install` |

### Choosing a domain suffix
- **Recommended:** `.test`, `.localhost`, `.internal` (reserved — will never become public TLDs), or short non-public suffixes like `.go`.
- **Avoid:** `.dev`, `.app`, `.page` (real Google TLDs with browser HSTS preload) and real production domains (cookie/HSTS conflicts).
- **`.local`:** broadcasts via mDNS on your LAN (handy for phone testing on macOS), but on Linux Avahi/mDNS can make `.local` lookups slow or flaky.

---

## Credits & Origin

`xlocal` is a fork of [**`peterldowns/localias`**](https://github.com/peterldowns/localias), originally created and maintained by **[Peter Downs](https://github.com/peterldowns)**.

All core architecture — including the embedded [Caddy](https://caddyserver.com/) reverse proxy & local PKI, `/etc/hosts` controller, WSL2 host/certificate integration, mDNS broadcaster, and YAML config model — comes from Peter's awesome original work. Full credit and thanks go to him and the upstream contributors.

Licensed under the [MIT License](./LICENSE).
