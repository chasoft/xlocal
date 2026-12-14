package doctor

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chasoft/xlocal/pkg/config"
	"github.com/chasoft/xlocal/pkg/daemon"
	"github.com/chasoft/xlocal/pkg/domain"
	"github.com/chasoft/xlocal/pkg/hostctl"
	"github.com/chasoft/xlocal/pkg/service"
	"github.com/chasoft/xlocal/pkg/sys"
)

// Status represents the severity outcome of a diagnostic check.
type Status int

const (
	StatusPass Status = iota
	StatusWarn
	StatusFail
)

func (s Status) Symbol() string {
	switch s {
	case StatusPass:
		return "✓"
	case StatusWarn:
		return "!"
	case StatusFail:
		return "✗"
	default:
		return "?"
	}
}

func (s Status) Label() string {
	switch s {
	case StatusPass:
		return "PASS"
	case StatusWarn:
		return "WARN"
	case StatusFail:
		return "FAIL"
	default:
		return "UNKNOWN"
	}
}

// FixAction identifies an automated remediation action the UI/CLI can run.
type FixAction string

const (
	FixNone           FixAction = ""
	FixSetcap         FixAction = "setcap"
	FixStartDaemon    FixAction = "start_daemon"
	FixSyncHosts      FixAction = "sync_hosts"
	FixInstallService FixAction = "install_service"
	FixInstallWSLCert FixAction = "install_wsl_cert"
	FixFirefoxTrust   FixAction = "firefox_trust"
)

// Check is a single diagnostic result.
type Check struct {
	ID         string
	Name       string
	Status     Status
	Summary    string
	Detail     string
	Suggestion string
	Fix        FixAction
	FixLabel   string
}

// Report aggregates all diagnostic checks for the current machine & config.
type Report struct {
	Env           sys.EnvInfo
	ConfigPath    string
	DaemonPID     int
	ServiceActive bool
	ServiceInfo   service.Info
	SetcapOK      bool
	Upstreams     map[int]bool
	SyncedHosts   map[string]bool
	Checks        []Check
}

// Counts returns (pass, warn, fail) counts across all checks.
func (r Report) Counts() (int, int, int) {
	var pass, warn, fail int
	for _, c := range r.Checks {
		switch c.Status {
		case StatusPass:
			pass++
		case StatusWarn:
			warn++
		case StatusFail:
			fail++
		}
	}
	return pass, warn, fail
}

// NeedsSetup returns true when first-time setup is incomplete (e.g. missing Linux setcap,
// or no aliases configured while daemon is stopped).
func (r Report) NeedsSetup(entryCount int) bool {
	for _, c := range r.Checks {
		if c.ID == "setcap" && c.Status == StatusFail {
			return true
		}
	}
	return entryCount == 0 && r.DaemonPID == 0 && !r.ServiceActive
}

// Run executes all diagnostic checks against the current environment and config.
func Run(cfg *config.Config, hctl hostctl.Controller) Report {
	env := sys.DetectEnv()
	svcInfo := service.Status()
	proc, _ := daemon.Status()
	daemonPID := 0
	if proc != nil {
		daemonPID = proc.Pid
	}

	setcapCheck := checkSetcap(env)
	syncedHosts := SyncedHostsMap(hctl)
	upstreams := ProbeUpstreams(cfg.Entries, 200*time.Millisecond)

	report := Report{
		Env:           env,
		ConfigPath:    cfg.Path,
		DaemonPID:     daemonPID,
		ServiceActive: svcInfo.Active,
		ServiceInfo:   svcInfo,
		SetcapOK:      setcapCheck.Status == StatusPass,
		Upstreams:     upstreams,
		SyncedHosts:   syncedHosts,
	}

	report.Checks = append(report.Checks,
		setcapCheck,
		checkPrivilegedPorts(daemonPID, svcInfo.Active),
		checkDaemon(daemonPID, svcInfo),
		checkHostsSync(cfg, hctl),
		checkRootCert(cfg, env),
		checkFirefoxTrust(),
		checkAutostart(svcInfo),
		checkSuffixes(cfg, env),
		checkUpstreamsWithResults(cfg, upstreams),
	)

	return report
}

func checkSetcap(env sys.EnvInfo) Check {
	c := Check{
		ID:   "setcap",
		Name: "Privileged ports capability (80/443)",
	}
	if !sys.NeedsSetcap(env) {
		c.Status = StatusPass
		if env.IsRoot {
			c.Summary = "Running as root (no setcap needed)"
		} else {
			c.Summary = fmt.Sprintf("Not required on %s", env.OS)
		}
		return c
	}

	ok, raw, err := sys.HasBindCapability(env.ExecutablePath)
	if err != nil {
		c.Status = StatusWarn
		c.Summary = "Could not verify cap_net_bind_service"
		c.Detail = err.Error()
		c.Suggestion = sys.SetcapCommandString(env.ExecutablePath)
		c.Fix = FixSetcap
		c.FixLabel = "Grant port 80/443 capability via sudo setcap"
		return c
	}
	if ok {
		c.Status = StatusPass
		c.Summary = "cap_net_bind_service is enabled"
		c.Detail = raw
		return c
	}
	c.Status = StatusFail
	c.Summary = "Missing cap_net_bind_service on binary"
	c.Detail = fmt.Sprintf("Linux blocks non-root binaries from binding ports 80/443.\nBinary: %s\nNote: re-run setcap after updating the binary.", env.ExecutablePath)
	c.Suggestion = sys.SetcapCommandString(env.ExecutablePath)
	c.Fix = FixSetcap
	c.FixLabel = "Grant port 80/443 capability via sudo setcap"
	return c
}

func checkPrivilegedPorts(daemonPID int, serviceActive bool) Check {
	c := Check{
		ID:   "ports",
		Name: "Ports 80 & 443 availability",
	}
	effectivePID := daemonPID
	if effectivePID == 0 && serviceActive {
		// Service is active via systemd/launchd; treat unlabeled xlocal sockets as expected.
		effectivePID = -1
	}
	conflicts := sys.CheckPrivilegedPorts(effectivePID)
	if len(conflicts) == 0 {
		c.Status = StatusPass
		if daemonPID > 0 || serviceActive {
			c.Summary = "Ports 80 & 443 served by xlocal"
		} else {
			c.Summary = "Ports 80 & 443 are free"
		}
		return c
	}

	parts := make([]string, 0, len(conflicts))
	for _, conf := range conflicts {
		procDesc := conf.Process
		if procDesc == "" {
			procDesc = "another process"
		}
		if conf.PID > 0 {
			parts = append(parts, fmt.Sprintf(":%d held by %s (pid %d)", conf.Port, procDesc, conf.PID))
		} else {
			parts = append(parts, fmt.Sprintf(":%d held by %s", conf.Port, procDesc))
		}
	}
	c.Status = StatusFail
	c.Summary = strings.Join(parts, ", ")
	c.Detail = "Another server (like nginx, Apache, or standalone Caddy) is listening on port 80 or 443."
	c.Suggestion = "Stop the conflicting service (e.g. `sudo ss -ltnp | grep -E ':80|:443'`)."
	return c
}

func checkDaemon(daemonPID int, svcInfo service.Info) Check {
	c := Check{
		ID:   "daemon",
		Name: "Proxy daemon status",
	}
	if daemonPID > 0 {
		c.Status = StatusPass
		c.Summary = fmt.Sprintf("Running (pid %d)", daemonPID)
		return c
	}
	if svcInfo.Active {
		c.Status = StatusPass
		c.Summary = fmt.Sprintf("Running via %s service", svcInfo.Manager)
		return c
	}
	c.Status = StatusFail
	c.Summary = "Proxy is not running"
	c.Detail = "Aliases will not resolve or proxy until the xlocal proxy is started."
	c.Suggestion = "Run `xlocal start`"
	c.Fix = FixStartDaemon
	c.FixLabel = "Start proxy daemon & apply /etc/hosts"
	return c
}

func checkHostsSync(cfg *config.Config, hctl hostctl.Controller) Check {
	c := Check{
		ID:   "hosts",
		Name: "/etc/hosts synchronization",
	}
	if hctl == nil {
		c.Status = StatusWarn
		c.Summary = "Host controller unavailable"
		return c
	}

	listed, err := hctl.List()
	if err != nil {
		c.Status = StatusWarn
		c.Summary = "Could not inspect /etc/hosts"
		c.Detail = err.Error()
		return c
	}

	missing, extra := diffHosts(cfg.Entries, listed)
	if len(missing) == 0 && len(extra) == 0 {
		c.Status = StatusPass
		if len(cfg.Entries) == 0 {
			c.Summary = "No aliases configured yet"
		} else {
			c.Summary = fmt.Sprintf("All %d alias(es) synced in /etc/hosts", len(cfg.Entries))
		}
		return c
	}

	var details []string
	if len(missing) > 0 {
		details = append(details, "Missing from /etc/hosts: "+strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		details = append(details, "Stale in /etc/hosts: "+strings.Join(extra, ", "))
	}
	c.Status = StatusFail
	c.Summary = fmt.Sprintf("%d missing, %d stale host entry(ies)", len(missing), len(extra))
	c.Detail = strings.Join(details, "\n") + "\nWithout /etc/hosts entries, browsers return DNS_PROBE_FINISHED_NXDOMAIN."
	c.Suggestion = "Run `xlocal reload` to sync /etc/hosts"
	c.Fix = FixSyncHosts
	c.FixLabel = "Sync /etc/hosts & reload proxy"
	return c
}

func diffHosts(entries []config.Entry, listed map[string][]*hostctl.Line) ([]string, []string) {
	want := make(map[string]bool, len(entries))
	for _, e := range entries {
		h := domain.Host(e.Alias)
		if h != "" {
			want[h] = true
		}
	}

	have := make(map[string]bool)
	for _, lines := range listed {
		for _, line := range lines {
			if line.Entry == nil {
				continue
			}
			for _, a := range line.Entry.Aliases {
				have[strings.ToLower(a)] = true
			}
		}
	}

	var missing, extra []string
	for h := range want {
		if !have[h] {
			missing = append(missing, h)
		}
	}
	for h := range have {
		if !want[h] {
			extra = append(extra, h)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	return missing, extra
}

func checkRootCert(cfg *config.Config, env sys.EnvInfo) Check {
	c := Check{
		ID:   "cert",
		Name: "Local Root CA certificate",
	}
	certPath := sys.RootCertPath(cfg.CaddyStatePath())
	if sys.RootCertExists(cfg.CaddyStatePath()) {
		c.Status = StatusPass
		c.Summary = "Root CA generated"
		c.Detail = "Path: " + certPath + "\nChrome/Edge/Safari trust the system store automatically. Firefox needs `security.enterprise_roots.enabled = true` in `about:config`."
		if env.IsWSL {
			c.Fix = FixInstallWSLCert
			c.FixLabel = "Install xlocal Root CA into Windows trust store"
			c.Detail += "\nWSL detected: install the root cert into Windows so Windows browsers trust it."
		}
		return c
	}

	c.Status = StatusWarn
	c.Summary = "Root CA not generated yet"
	c.Detail = "Caddy creates and installs the xlocal Root CA automatically the first time you run `xlocal start`."
	c.Suggestion = "Run `xlocal start`"
	c.Fix = FixStartDaemon
	c.FixLabel = "Start proxy to generate & install Root CA"
	return c
}

func checkFirefoxTrust() Check {
	c := Check{
		ID:   "firefox",
		Name: "Firefox root CA trust",
	}
	ff := sys.CheckFirefoxTrust()
	if !ff.Installed {
		c.Status = StatusPass
		c.Summary = "Firefox not detected (skipped)"
		return c
	}
	if ff.Trusted {
		c.Status = StatusPass
		c.Summary = "Firefox trusts system root CAs"
		c.Detail = ff.Detail
		return c
	}
	c.Status = StatusWarn
	c.Summary = "Firefox does not trust system root CAs yet"
	c.Detail = ff.Detail
	c.Suggestion = "Press [f] in `xlocal doctor` to configure " + ff.PolicyPath + ", or set security.enterprise_roots.enabled = true in about:config"
	c.Fix = FixFirefoxTrust
	c.FixLabel = "Enable Firefox enterprise root CA trust via policies.json (sudo)"
	return c
}

func checkAutostart(svcInfo service.Info) Check {
	c := Check{
		ID:   "autostart",
		Name: "Auto-start on reboot",
	}
	if !svcInfo.Supported {
		c.Status = StatusWarn
		c.Summary = "Not supported in this environment"
		c.Detail = svcInfo.Reason
		return c
	}
	if svcInfo.Installed && svcInfo.Enabled {
		c.Status = StatusPass
		c.Summary = fmt.Sprintf("Enabled via %s", svcInfo.Manager)
		c.Detail = "Unit: " + svcInfo.UnitPath
		return c
	}
	c.Status = StatusWarn
	c.Summary = fmt.Sprintf("Not configured (%s)", svcInfo.Manager)
	c.Detail = "Without an auto-start service, you need to run `xlocal start` manually after each reboot."
	c.Suggestion = "Run `xlocal service install`"
	c.Fix = FixInstallService
	c.FixLabel = fmt.Sprintf("Install %s auto-start service", svcInfo.Manager)
	return c
}

func checkSuffixes(cfg *config.Config, env sys.EnvInfo) Check {
	c := Check{
		ID:   "suffixes",
		Name: "Domain suffix health",
	}
	if len(cfg.Entries) == 0 {
		c.Status = StatusPass
		c.Summary = "No aliases to validate"
		return c
	}

	var issues []string
	worst := StatusPass
	for _, e := range cfg.Entries {
		a := domain.Inspect(e.Alias, env.OS)
		switch a.Level {
		case domain.AdvisoryDanger:
			worst = StatusFail
			issues = append(issues, fmt.Sprintf("%s — %s", e.Alias, a.Summary))
		case domain.AdvisoryWarn:
			if worst == StatusPass {
				worst = StatusWarn
			}
			issues = append(issues, fmt.Sprintf("%s — %s", e.Alias, a.Summary))
		case domain.AdvisoryOK:
		}
	}
	if len(issues) == 0 {
		c.Status = StatusPass
		c.Summary = "All suffixes look safe"
		return c
	}
	c.Status = worst
	c.Summary = fmt.Sprintf("%d alias(es) have suffix caveats", len(issues))
	c.Detail = strings.Join(issues, "\n")
	c.Suggestion = "Prefer .test, .localhost, .internal, or a short custom suffix like .go."
	return c
}

func checkUpstreamsWithResults(cfg *config.Config, results map[int]bool) Check {
	c := Check{
		ID:   "upstreams",
		Name: "Upstream dev server ports",
	}
	if len(cfg.Entries) == 0 {
		c.Status = StatusWarn
		c.Summary = "No aliases configured yet"
		c.Suggestion = "Add an alias in the TUI or with `xlocal set myapp.test 5173`"
		return c
	}

	var up, down []string
	for _, e := range cfg.Entries {
		for _, port := range e.Ports() {
			if results[port] {
				up = append(up, fmt.Sprintf("%s (:%d)", e.Alias, port))
			} else {
				down = append(down, fmt.Sprintf("%s (:%d)", e.Alias, port))
			}
		}
	}
	if len(down) == 0 {
		c.Status = StatusPass
		c.Summary = fmt.Sprintf("All %d upstream port(s) listening", len(up))
		return c
	}
	c.Status = StatusWarn
	c.Summary = fmt.Sprintf("%d up, %d not listening", len(up), len(down))
	c.Detail = "Not currently listening: " + strings.Join(down, ", ") + "\nStart the corresponding dev server(s) to serve traffic on those aliases."
	return c
}

// ProbeUpstreams checks all unique entry ports concurrently and returns a map of port -> open.
func ProbeUpstreams(entries []config.Entry, timeout time.Duration) map[int]bool {
	unique := make(map[int]struct{}, len(entries))
	for _, e := range entries {
		for _, p := range e.Ports() {
			unique[p] = struct{}{}
		}
	}
	results := make(map[int]bool, len(unique))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for port := range unique {
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			open := sys.IsPortOpen(p, timeout)
			mu.Lock()
			results[p] = open
			mu.Unlock()
		}(port)
	}
	wg.Wait()
	return results
}

// SyncedHostsMap returns a set of hostnames currently managed by xlocal in /etc/hosts.
func SyncedHostsMap(hctl hostctl.Controller) map[string]bool {
	out := make(map[string]bool)
	if hctl == nil {
		return out
	}
	listed, err := hctl.List()
	if err != nil {
		return out
	}
	for _, lines := range listed {
		for _, line := range lines {
			if line.Entry == nil {
				continue
			}
			for _, a := range line.Entry.Aliases {
				out[strings.ToLower(a)] = true
			}
		}
	}
	return out
}
