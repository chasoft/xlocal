# xlocal-cli

Turn local dev servers (`http://127.0.0.1:5173`) into real, trusted HTTPS domains (`https://myapp.test`, `https://anh.go`) with an interactive TUI, guided setup wizard, Vite/Astro config patching, multi-service path routing, and built-in diagnostics.

This package installs the `xlocal` CLI by downloading the prebuilt Go binary for your platform from [GitHub Releases](https://github.com/chasoft/xlocal/releases) during `postinstall` (with SHA-256 checksum verification).

## Install

```bash
npm install -g xlocal-cli
```

Or run directly with `npx`:

```bash
npx xlocal-cli
```

Also works with `pnpm` / `bun`:

```bash
pnpm add -g xlocal-cli
# or
bun add -g xlocal-cli
```

> **Note for Linux users:** Linux blocks non-root binaries from binding ports `80`/`443`. Run `xlocal` after installing — the first-run wizard (or `xlocal doctor`) will guide you through granting `cap_net_bind_service` via `sudo setcap` to the installed binary.

## Quickstart

```bash
xlocal              # Launch guided first-run setup or interactive 4-tab TUI
xlocal link         # Onboard the current project (alias + reload + Vite/Astro allowedHosts)
xlocal config       # Update Vite/Astro server.allowedHosts with a diff preview
xlocal doctor       # Diagnose and auto-fix setcap, hosts, CA, Firefox, and ports
```

## Supported Platforms

- macOS (`darwin` — `x64`, `arm64`)
- Linux / WSL2 (`linux` — `x64`, `arm64`)

## Environment Variables

- `XLOCAL_SKIP_DOWNLOAD=1` — skip downloading the binary during `postinstall`
- `XLOCAL_DOWNLOAD_BASE_URL` — override the release download base URL (for mirrors/testing)

## Documentation & Credits

Full documentation, YAML configuration reference, and troubleshooting guide: [github.com/chasoft/xlocal](https://github.com/chasoft/xlocal).

Built on the shoulders of [`peterldowns/localias`](https://github.com/peterldowns/localias). Licensed under MIT.
