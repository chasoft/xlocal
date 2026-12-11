package doctor

import (
	"fmt"
	"strings"

	"github.com/peterldowns/localias/pkg/config"
	"github.com/peterldowns/localias/pkg/domain"
	"github.com/peterldowns/localias/pkg/sys"
)

// Topic is a selectable troubleshooting reference entry tailored to the user's config.
type Topic struct {
	ID      string
	Title   string
	Symptom string
	Cause   string
	Fix     string
}

// TroubleshootingTopics returns curated troubleshooting entries pre-filled with the user's aliases and paths.
func TroubleshootingTopics(cfg *config.Config, env sys.EnvInfo) []Topic {
	exampleHost := "myapp.test"
	examplePort := 5173
	exampleSuffix := ".test"
	if cfg != nil && len(cfg.Entries) > 0 {
		exampleHost = domain.Host(cfg.Entries[0].Alias)
		examplePort = cfg.Entries[0].PrimaryPort()
		if idx := strings.LastIndex(exampleHost, "."); idx != -1 {
			exampleSuffix = exampleHost[idx:]
		}
	}

	certPath := "~/.local/state/localias/caddy/pki/authorities/local/root.crt"
	if cfg != nil {
		certPath = sys.RootCertPath(cfg.CaddyStatePath())
	}

	setcapCmd := sys.SetcapCommandString(env.ExecutablePath)
	if env.ExecutablePath == "" {
		setcapCmd = "sudo setcap 'cap_net_bind_service=+ep' /usr/local/bin/localias"
	}

	return []Topic{
		{
			ID:      "nxdomain",
			Title:   "DNS_PROBE_FINISHED_NXDOMAIN",
			Symptom: fmt.Sprintf("Browser says %s cannot be found (DNS_PROBE_FINISHED_NXDOMAIN).", exampleHost),
			Cause:   "The localias proxy hasn't been started/reloaded since adding the alias, so /etc/hosts has no entry yet.",
			Fix: strings.Join([]string{
				"1. Start or reload localias:  localias start",
				fmt.Sprintf("2. Verify /etc/hosts entry:   grep '%s' /etc/hosts", exampleHost),
				"3. If Chrome still fails despite /etc/hosts, check Chrome Secure DNS (DoH) below.",
			}, "\n"),
		},
		{
			ID:      "privports",
			Title:   "Not allowed to bind to ports 443/80 (Linux)",
			Symptom: "error: the server is not allowed to bind to ports 443/80",
			Cause:   "Linux prevents non-root binaries from binding ports below 1024.",
			Fix: strings.Join([]string{
				"Grant the capability once (and again whenever you overwrite/upgrade the binary):",
				"  " + setcapCmd,
				"",
				"Or press [f] on the setcap check in `localias doctor` to apply it automatically.",
			}, "\n"),
		},
		{
			ID:      "vite-astro",
			Title:   "Vite / Astro: \"Blocked request. This host is not allowed\"",
			Symptom: fmt.Sprintf("Vite or Astro dev server rejects https://%s with a Host header error.", exampleHost),
			Cause:   "Vite 6+ blocks unknown Host headers by default for DNS-rebinding protection.",
			Fix: strings.Join([]string{
				"Plain Vite (vite.config.js / vite.config.ts):",
				"  export default defineConfig({",
				fmt.Sprintf("    server: { allowedHosts: [%q] }, // or [%q] for all *%s", exampleHost, exampleSuffix, exampleSuffix),
				"  });",
				"",
				"Astro (astro.config.mjs — top-level `server`, not svelte.config.js):",
				"  export default defineConfig({",
				fmt.Sprintf("    server: { allowedHosts: [%q] },", exampleHost),
				"  });",
				"",
				"Then restart your dev server.",
			}, "\n"),
		},
		{
			ID:      "stale-server",
			Title:   "Config change has no effect / stale dev server",
			Symptom: "You updated vite.config / astro.config or localias, but the old response still shows.",
			Cause:   fmt.Sprintf("An older dev server process is still listening on port %d.", examplePort),
			Fix: strings.Join([]string{
				fmt.Sprintf("Find the PID holding port %d:", examplePort),
				fmt.Sprintf("  ss -ltnp | grep :%d   # Linux", examplePort),
				fmt.Sprintf("  lsof -nP -iTCP:%d -sTCP:LISTEN   # macOS", examplePort),
				"Kill the old process and start your dev server again.",
			}, "\n"),
		},
		{
			ID:      "chrome-doh",
			Title:   "Chrome fails even though /etc/hosts is correct",
			Symptom: "curl works and /etc/hosts has the alias, but Chrome shows NXDOMAIN.",
			Cause:   "Chrome's DNS-over-HTTPS (Use secure DNS) bypasses /etc/hosts for some TLDs.",
			Fix: strings.Join([]string{
				"1. Open: chrome://settings/security",
				"2. Scroll to 'Use secure DNS' and turn it OFF (or switch to OS default).",
				"3. Flush Chrome's DNS cache at chrome://net-internals/#dns -> Clear host cache.",
			}, "\n"),
		},
		{
			ID:      "firefox-cert",
			Title:   "Certificate warning in Firefox (or WSL)",
			Symptom: "Firefox warns SEC_ERROR_UNKNOWN_ISSUER on https://" + exampleHost,
			Cause:   "Firefox uses its own root certificate store instead of the OS trust store by default.",
			Fix: strings.Join([]string{
				"Option A (easiest on Linux/macOS):",
				"  1. Open about:config in Firefox",
				"  2. Set security.enterprise_roots.enabled = true",
				"  3. Restart Firefox",
				"",
				"Option B (manual import):",
				"  Settings -> Privacy & Security -> Certificates -> View Certificates -> Authorities -> Import:",
				"  " + certPath,
				"",
				"WSL Windows browsers:",
				"  Run: localias debug cert --install",
			}, "\n"),
		},
		{
			ID:      "lan-phone",
			Title:   "Phone or another PC on Wi-Fi can't open the alias",
			Symptom: "Works on this machine, but mobile/other devices cannot resolve it.",
			Cause:   "/etc/hosts entries only exist on this machine.",
			Fix: strings.Join([]string{
				"Option 1: Use a `.local` alias (broadcasts via mDNS on macOS / LAN).",
				"          Note: on Linux, Avahi may conflict with `.local`.",
				"Option 2: Point a LAN DNS server (dnsmasq, Pi-hole, router) at this machine's LAN IP.",
			}, "\n"),
		},
	}
}

// FormatPlainReport renders a clean, readable non-interactive diagnostic report.
func FormatPlainReport(r Report) string {
	var b strings.Builder
	pass, warn, fail := r.Counts()
	fmt.Fprintf(&b, "localias doctor (%s/%s", r.Env.OS, r.Env.Arch)
	if r.Env.IsWSL {
		b.WriteString(", WSL")
	}
	fmt.Fprintf(&b, ")\nConfig: %s\nBinary: %s\n\n", r.ConfigPath, r.Env.ExecutablePath)

	for _, c := range r.Checks {
		fmt.Fprintf(&b, " [%s] %-38s %s\n", c.Status.Symbol(), c.Name, c.Summary)
		if c.Status != StatusPass && c.Detail != "" {
			for _, line := range strings.Split(c.Detail, "\n") {
				fmt.Fprintf(&b, "      %s\n", line)
			}
		}
		if c.Status != StatusPass && c.Suggestion != "" {
			fmt.Fprintf(&b, "      -> Fix: %s\n", c.Suggestion)
		}
	}

	fmt.Fprintf(&b, "\nSummary: %d passed, %d warnings, %d failed\n", pass, warn, fail)
	return b.String()
}
