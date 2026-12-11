# 🏠 localias

![Latest Version](https://badgers.space/badge/latest%20version/v3.0.0/blueviolet?corner_radius=m)
![Golang](https://badgers.space/badge/golang/1.24+/blue?corner_radius=m)

An all-in-one CLI & interactive TUI to manage pretty local HTTPS domains for development servers — without ports, manual `/etc/hosts` editing, or certificate headaches.

Redirect `https://myapp.test` (or `https://anh.go`) &rarr; `http://localhost:5173` in your browser and command line, with guided setup, automatic Vite/Astro `allowedHosts` patching, multi-service path routing, and built-in diagnostics.

### Major Features
- **Interactive All-in-One TUI & Guided Setup Wizard**: run bare `localias` (or `localias setup`) to walk step-by-step through Linux `setcap`, port discovery, safe domain suffixes (with remembered default suffix), `/etc/hosts` sync, local CA trust, and auto-start on boot.
- **One-Command Project Onboarding (`localias link`)**: `cd` into any repo and run `localias link` to auto-detect project slug & dev port, register the alias, reload the proxy, and update `vite.config.*` / `astro.config.*`.
- **Automatic Vite & Astro Config Updater (`localias config [path]`)**: detects `vite.config.*` and `astro.config.*`, previews a colorized diff, and safely updates `server.allowedHosts` (exact domain or wildcard suffix like `.go`).
- **Multi-Service Path Routing**: route multiple local ports under one domain (`localias set anh.go 5173 --route /api/*=8080 --reload`) using Caddy `handle_path`.
- **Built-in Diagnostics & Auto-Fix (`localias doctor`)**: checks Linux `setcap`, port `80`/`443` conflicts, daemon state, `/etc/hosts` sync, root CA, Firefox trust (`policies.json` auto-fix), auto-start service, suffix caveats, and upstream dev ports — plus an interactive troubleshooting guide pre-filled with your aliases.
- **Daily Shortcuts**: `localias open`, `localias test`, `localias logs -f`, `localias service install`, and `localias set/rm --reload`.
- **Zero-Friction HTTPS via [`caddy`](https://caddyserver.com/)**: single static binary, works on Linux, macOS, and WSL2, updates `/etc/hosts` automatically, supports shared `.localias.yaml` files per git repo, and broadcasts `.local` domains over mDNS.

---

# Install & Build

### Build & install locally from source (Go 1.24+)
```bash
git clone https://github.com/chasoft/localias.git
cd localias

# 1-command build + install to ~/.local/bin/localias + Linux setcap:
make install
```

Other `make` shortcuts: `make build`, `make test`, `make vet`, `make dev`, `make clean` (or `make help` to list all).

*(Manual equivalent without `make`: `go build -ldflags "$(./scripts/golang-ldflags.sh)" -o ./bin/localias ./cmd/localias && install -m 0755 ./bin/localias ~/.local/bin/localias && sudo setcap 'cap_net_bind_service=+ep' ~/.local/bin/localias`.)*

### Other install options
- **Homebrew:** `brew install peterldowns/tap/localias`
- **Go:** `go install github.com/peterldowns/localias/cmd/localias@latest`
- **Nix (flakes):** `nix profile install --refresh github:peterldowns/localias`

---

# Quickstart

## 1. Interactive TUI & Guided Setup (Recommended)
Just run `localias` in your terminal:

```bash
localias
```

- On **first run** (or if Linux `setcap` is missing), `localias` launches the **Guided Setup Wizard** (`localias setup`):
  1. Checks OS/WSL and grants Linux `cap_net_bind_service` (`sudo setcap`) if needed.
  2. Checks for port `80`/`443` conflicts.
  3. Scans currently running local dev ports and walks you through creating your first alias (with suffix guardrails against `.dev`/`.app` HSTS preload and Linux `.local` Avahi conflicts).
  4. Syncs `/etc/hosts`, installs Caddy's Localias Root CA (plus Windows cert install on WSL), starts the proxy, and probes `https://<alias>`.
  5. Optionally installs an auto-start service (`systemd --user` on Linux, `launchd` on macOS).
- On **subsequent runs**, `localias` opens the **4-tab Interactive Dashboard** (`localias ui`):
  - **1 · Aliases**: live daemon/setcap/autostart badges, upstream port health, `/etc/hosts` sync, and one-key actions (`a` add, `e` edit, `d` delete, `v` Vite/Astro config, `s` start/stop, `r` reload, `t` live test, `o` open browser, `W` setup wizard).
  - **2 · Doctor**: live health checks with `[f]` one-key auto-fixes (`setcap`, start proxy, sync `/etc/hosts`, Firefox trust, auto-start service).
  - **3 · Troubleshoot**: interactive reference for common gotchas pre-filled with your actual aliases and paths.
  - **4 · Logs**: scrollable viewer for `daemon.log`.

## 2. One-Command Project Onboarding (`localias link`)
`cd` into any web project and run:

```bash
cd ~/projects/my-app
localias link
```

`localias link` automatically:
1. Infers the domain name (`my-app.<default-suffix>`) and dev port from `astro.config.*`, `vite.config.*`, or `package.json`.
2. Saves the alias (and remembers your preferred suffix in `~/.config/localias-prefs.yaml`).
3. Syncs `/etc/hosts` and reloads the proxy.
4. Detects `vite.config.*` / `astro.config.*`, previews the diff, and adds the domain to `server.allowedHosts`.
5. Offers to open the new `https://...` URL in your browser.

Non-interactive form:
```bash
localias link . --alias myapp.go --port 5173 --yes
```

## 3. Update Vite / Astro `allowedHosts` (`localias config`)
Already have an alias and just want to fix Vite/Astro's `"Blocked request. This host is not allowed"` error for a repo?

```bash
cd ~/projects/my-app
localias config                   # interactive: detects config, picks or creates alias, previews diff

# Or point to any repo / config file directly:
localias config ~/projects/my-app
localias config . -a anh.go --dry-run
localias config ./apps/web -a anh.go --wildcard --yes   # adds ".go" for all *.go domains
```

*(You can also run `localias vite [alias] [repo-path]` or press `v` on any alias in the TUI dashboard.)*

## 4. Multi-Service Path Routing
Route multiple local ports under a single domain using Caddy's `handle_path`:

```bash
# Route / -> localhost:5173 and /api/* -> localhost:8080 and reload immediately
localias set anh.go 5173 --route /api/*=8080 --reload

# Append another path route onto an existing alias
localias set anh.go/ws/* 9090 --reload
```

This writes clean, human-readable YAML to your config file:
```yaml
anh.go:
  /: 5173
  /api/*: 8080
  /ws/*: 9090
```

## 5. Daily Shortcuts & Diagnostics
```bash
localias open                   # open an alias in your default browser
localias test                   # verify /etc/hosts, upstream ports, DNS, TLS, and HTTP status
localias logs -f                # tail/follow daemon logs live
localias doctor                 # interactive diagnostics & one-key auto-fixes
localias doctor --plain         # plain non-interactive diagnostics (CI / scripts)
localias service install        # auto-start proxy on login/reboot (systemd / launchd)
localias service status         # check auto-start service state
localias service uninstall      # disable & remove auto-start service
```

## 6. Scriptable CLI & Daemon Commands
All traditional non-interactive commands remain fully supported:

```bash
localias set frontend.test 3000 --reload   # add/update alias and reload immediately
localias set http://plain.test 9001        # HTTP-only alias
localias rm frontend.test --reload         # remove alias and reload immediately
localias list                              # list all aliases
localias clear                             # remove all aliases
localias import path/to/localias.yaml      # import aliases from another config file

localias start                             # start/reload background daemon (aliases: reload, restart, up)
localias status                            # check daemon PID
localias stop                              # stop background daemon (alias: down)
localias run                               # run proxy in the foreground (Ctrl-C to stop)
```

---

# Command Reference

Run `localias -h` (or `localias <command> --help`) for detailed flags and examples:

| Command | Aliases | Description |
| --- | --- | --- |
| `localias` | — | Launch Setup Wizard (first run) or Interactive Dashboard (TTY); prints help in non-TTY |
| `localias setup` | `init`, `wizard` | Run the guided step-by-step setup wizard |
| `localias ui` | `tui`, `dashboard` | Open the 4-tab interactive TUI dashboard |
| `localias link [path]` | — | One-command project onboarding (alias + reload + Vite/Astro config) |
| `localias config [path]` | `cfg`, `configure` | Detect & update Vite/Astro `server.allowedHosts` in current folder or `[path]` |
| `localias vite [alias] [path]` | `allow`, `allow-host` | Update Vite/Astro `server.allowedHosts` for a specific alias |
| `localias doctor` | `check`, `diagnose` | Run diagnostics, auto-fix issues, and browse troubleshooting guides (`--plain` for text) |
| `localias test [alias]` | `probe`, `ping` | Test `/etc/hosts`, upstream port(s), DNS, TLS, and HTTP response |
| `localias open [alias]` | `browse` | Open an alias in the default browser |
| `localias logs` | `log` | Show (`-n`) or live-follow (`-f`) daemon logs |
| `localias service` | — | Manage auto-start on boot (`install`, `uninstall`, `status`) |
| `localias set` | `add`, `upsert`, `update`, `edit` | Add/update an alias (supports `--route /path/*=port` and `--reload`) |
| `localias rm` | `remove`, `delete` | Remove alias(es) (supports `--reload`) |
| `localias list` | `l`, `ls`, `show` | List all aliases |
| `localias clear` | — | Clear all aliases |
| `localias import` | — | Import aliases from another config file |
| `localias start` | `reload`, `restart`, `up` | Sync `/etc/hosts` and start/reload the background daemon |
| `localias stop` | `down` | Stop the background daemon |
| `localias status` | `ps` | Show daemon status |
| `localias run` | — | Run the proxy server in the foreground |
| `localias debug` | — | Inspect config path/contents, `/etc/hosts`, and root CA cert |

---

# How It Works

Localias has two parts:
- **Configuration file** (`localias.yaml`)
- **Embedded Caddy proxy server** (with local PKI/CA + `/etc/hosts` manager + mDNS)

### Configuration file lookup order
Every time you run `localias`, it uses the first config file it finds:
1. `--configfile <path>` flag
2. `LOCALIAS_CONFIGFILE=<path>` environment variable
3. `./.localias.yaml` in the current directory
4. `<git-repo-root>/.localias.yaml`
5. `$XDG_CONFIG_HOME/localias.yaml` (`~/.config/localias.yaml` on Linux/WSL, `~/Library/Application Support/localias.yaml` on macOS)

User-level CLI preferences (such as your remembered default suffix) are stored separately in `$XDG_CONFIG_HOME/localias-prefs.yaml` (overrideable via `LOCALIAS_SUFFIX=.go`), keeping shared `.localias.yaml` files clean.

### YAML syntax
```yaml
# Single-port aliases
bareTLD: 9003                       # serves over https and http
implicitly_secure.test: 9002        # serves over https and http
https://explicit_secure.test: 9000  # serves over https and http
http://explicit_insecure.test: 9001 # serves over http only

# Multi-service path routing
anh.go:
  /: 5173
  /api/*: 8080
```

Localias is entirely local and performs no telemetry. Elevated privileges (`sudo`) are only requested when modifying `/etc/hosts`, installing system/Firefox trust policies, or setting `cap_net_bind_service` on Linux.

---

# Troubleshooting & Gotchas

Run `localias doctor` to diagnose most issues automatically. Quick reference:

| Symptom | Cause | Fix |
| --- | --- | --- |
| `DNS_PROBE_FINISHED_NXDOMAIN` | Proxy wasn't started/reloaded after adding alias | `localias start` (or use `localias set ... --reload`) |
| `not allowed to bind to ports 443/80` | Linux privileged ports | `localias setup` or `sudo setcap 'cap_net_bind_service=+ep' "$(which localias)"` (re-run after binary updates) |
| `Blocked request. This host is not allowed` | Vite / Astro host check | Run `localias config` inside the repo, then restart the dev server |
| Config change has no effect | Stale dev server still holds the port | `ss -ltnp \| grep :<port>` (Linux) or `lsof -nP -iTCP:<port> -sTCP:LISTEN` (macOS), kill & restart |
| `/etc/hosts` is set but Chrome still fails | Chrome Secure DNS (DoH) | Turn off "Use secure DNS" in `chrome://settings/security` |
| Certificate warning in Firefox | Firefox ignores OS trust store by default | Press `[f]` on the Firefox check in `localias doctor` (writes `policies.json`), or set `security.enterprise_roots.enabled = true` in `about:config` and restart Firefox |
| Certificate warning on Windows browser (WSL) | Windows host trust store lacks Linux VM CA | Run `localias debug cert --install` |

### Choosing a domain suffix
- **Recommended:** `.test`, `.localhost`, `.internal` (reserved — will never become real TLDs), or short non-public suffixes like `.go`.
- **Avoid:** `.dev`, `.app`, `.page` (real Google TLDs on the browser HSTS preload list) and real production domains (cookie/HSTS conflicts).
- **`.local` domains:** broadcast over mDNS to your LAN (great for testing on a phone on macOS), but on Linux Avahi/mDNS can cause slow or flaky lookups.

### Running tests
```bash
go test ./...
```

### Using Localias in GitHub Actions
For CI testing with Chromium and Ubuntu NSS certificate handling, see the community-maintained [github-action-localias](https://github.com/iloveitaly/github-action-localias) action.

---

# References
- [Caddy Automatic HTTPS](https://caddyserver.com/docs/automatic-https#overview)
- [Vite `server.allowedHosts`](https://vite.dev/config/server-options#server-allowedhosts)
- [Astro `server.allowedHosts`](https://docs.astro.build/en/reference/configuration-reference/#serverallowedhosts)
- [Linux `capabilities(7)` — `CAP_NET_BIND_SERVICE`](https://man.archlinux.org/man/capabilities.7#CAP_NET_BIND_SERVICE)
- [Firefox Root Certificate Store](https://blog.mozilla.org/security/2019/02/14/why-does-mozilla-maintain-our-own-root-certificate-store/)
