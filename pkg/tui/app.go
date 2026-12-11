package tui

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/chasoft/xlocal/pkg/config"
	"github.com/chasoft/xlocal/pkg/daemon"
	"github.com/chasoft/xlocal/pkg/doctor"
	"github.com/chasoft/xlocal/pkg/domain"
	"github.com/chasoft/xlocal/pkg/service"
	"github.com/chasoft/xlocal/pkg/sys"
)

// Tab identifies one of the four top-level TUI tabs.
type Tab int

const (
	TabAliases Tab = iota
	TabDoctor
	TabTroubleshoot
	TabLogs
)

type externalAction int

const (
	actionNone externalAction = iota
	actionAddAlias
	actionEditAlias
	actionRunWizard
	actionViteConfig
)

type snapshotMsg struct {
	cfg         *config.Config
	env         sys.EnvInfo
	report      doctor.Report
	upstreams   map[int]bool
	syncedHosts map[string]bool
	svcInfo     service.Info
	setcapOK    bool
	topics      []doctor.Topic
	logs        string
	err         error
}

type probeDoneMsg struct {
	result sys.ProbeResult
}

type execDoneMsg struct {
	label string
	err   error
}

type toastMsg struct {
	text    string
	isError bool
}

type tickMsg time.Time

type appModel struct {
	opts AppOptions

	width  int
	height int

	tab Tab

	// State snapshot
	loading     bool
	cfg         *config.Config
	env         sys.EnvInfo
	report      doctor.Report
	upstreams   map[int]bool
	syncedHosts map[string]bool
	svcInfo     service.Info
	setcapOK    bool
	topics      []doctor.Topic

	// Cursors per tab
	aliasCursor   int
	doctorCursor  int
	guideCursor   int
	confirmDelete bool

	// Live probe result for current alias
	probing     bool
	probeResult *sys.ProbeResult

	// Logs viewport
	logView  viewport.Model
	logReady bool
	logText  string

	// Feedback banner
	toast      string
	toastError bool

	// Yielded external action (handled by RunDashboard loop)
	nextAction   externalAction
	editingEntry *config.Entry
}

func newAppModel(opts AppOptions, initialTab Tab, initialToast string, initialToastErr bool) appModel {
	return appModel{
		opts:        opts,
		tab:         initialTab,
		loading:     true,
		env:         sys.DetectEnv(),
		upstreams:   make(map[int]bool),
		syncedHosts: make(map[string]bool),
		toast:       initialToast,
		toastError:  initialToastErr,
	}
}

func (m appModel) Init() tea.Cmd {
	return tea.Batch(
		m.refreshCmd(),
		tickEvery(5*time.Second),
	)
}

func tickEvery(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m appModel) refreshCmd() tea.Cmd {
	return func() tea.Msg {
		cfg, err := m.opts.LoadConfig()
		if err != nil {
			return snapshotMsg{err: err}
		}
		env := sys.DetectEnv()
		hctl := m.opts.HostController()
		report := doctor.Run(cfg, hctl)
		upstreams := doctor.ProbeUpstreams(cfg.Entries, 200*time.Millisecond)
		syncedHosts := doctor.SyncedHostsMap(hctl)
		svcInfo := service.Status()
		setcapOK := true
		if sys.NeedsSetcap(env) {
			ok, _, _ := sys.HasBindCapability(env.ExecutablePath)
			setcapOK = ok
		}
		topics := doctor.TroubleshootingTopics(cfg, env)
		logs, _ := sys.ReadTailLogs(300)

		return snapshotMsg{
			cfg:         cfg,
			env:         env,
			report:      report,
			upstreams:   upstreams,
			syncedHosts: syncedHosts,
			svcInfo:     svcInfo,
			setcapOK:    setcapOK,
			topics:      topics,
			logs:        logs,
		}
	}
}

func (m appModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		vpHeight := maxInt(6, m.height-11)
		vpWidth := maxInt(40, m.width-6)
		if !m.logReady {
			m.logView = viewport.New(vpWidth, vpHeight)
			m.logView.SetContent(m.logText)
			m.logReady = true
		} else {
			m.logView.Width = vpWidth
			m.logView.Height = vpHeight
		}
		return m, nil

	case tickMsg:
		return m, tea.Batch(m.refreshCmd(), tickEvery(5*time.Second))

	case snapshotMsg:
		m.loading = false
		if msg.err != nil {
			m.toast = "Failed to load state: " + msg.err.Error()
			m.toastError = true
			return m, nil
		}
		m.cfg = msg.cfg
		m.env = msg.env
		m.report = msg.report
		m.upstreams = msg.upstreams
		m.syncedHosts = msg.syncedHosts
		m.svcInfo = msg.svcInfo
		m.setcapOK = msg.setcapOK
		m.topics = msg.topics
		m.logText = msg.logs
		if m.logReady {
			m.logView.SetContent(m.logText)
		}
		m.clampCursors()
		return m, nil

	case probeDoneMsg:
		m.probing = false
		r := msg.result
		m.probeResult = &r
		if r.Reachable {
			m.toast = fmt.Sprintf("✓ %s responded HTTP %d (%dms)", r.URL, r.HTTPStatus, r.Latency.Milliseconds())
			m.toastError = false
		} else {
			m.toast = fmt.Sprintf("! Probe %s: %s", r.URL, r.Error)
			m.toastError = true
		}
		return m, nil

	case execDoneMsg:
		if msg.err != nil {
			m.toast = fmt.Sprintf("✗ %s failed: %v", msg.label, msg.err)
			m.toastError = true
		} else {
			m.toast = "✓ " + msg.label
			m.toastError = false
		}
		return m, m.refreshCmd()

	case toastMsg:
		m.toast = msg.text
		m.toastError = msg.isError
		return m, m.refreshCmd()

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	if m.tab == TabLogs && m.logReady {
		var cmd tea.Cmd
		m.logView, cmd = m.logView.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *appModel) clampCursors() {
	if m.cfg != nil {
		if len(m.cfg.Entries) == 0 {
			m.aliasCursor = 0
		} else if m.aliasCursor >= len(m.cfg.Entries) {
			m.aliasCursor = len(m.cfg.Entries) - 1
		}
	}
	if len(m.report.Checks) > 0 && m.doctorCursor >= len(m.report.Checks) {
		m.doctorCursor = len(m.report.Checks) - 1
	}
	if len(m.topics) > 0 && m.guideCursor >= len(m.topics) {
		m.guideCursor = len(m.topics) - 1
	}
}

func (m appModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Handle inline delete confirmation first
	if m.confirmDelete {
		switch key {
		case "y", "Y", "enter":
			m.confirmDelete = false
			return m.deleteSelectedAlias()
		default:
			m.confirmDelete = false
			m.toast = "Delete canceled"
			m.toastError = false
			return m, nil
		}
	}

	// Global navigation & quit keys
	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "esc":
		if m.tab != TabAliases {
			m.tab = TabAliases
			return m, nil
		}
		return m, nil
	case "1":
		m.tab = TabAliases
		return m, nil
	case "2", "D":
		m.tab = TabDoctor
		return m, m.refreshCmd()
	case "3":
		m.tab = TabTroubleshoot
		return m, nil
	case "4", "l":
		m.tab = TabLogs
		return m, m.refreshCmd()
	case "tab":
		m.tab = (m.tab + 1) % 4
		return m, nil
	case "shift+tab":
		m.tab = (m.tab + 3) % 4
		return m, nil
	case "R":
		m.toast = "Refreshing..."
		m.toastError = false
		return m, m.refreshCmd()
	case "W":
		m.nextAction = actionRunWizard
		return m, tea.Quit
	}

	switch m.tab {
	case TabAliases:
		return m.handleAliasesKey(key)
	case TabDoctor:
		return m.handleDoctorKey(key)
	case TabTroubleshoot:
		return m.handleTroubleshootKey(key)
	case TabLogs:
		return m.handleLogsKey(msg)
	}
	return m, nil
}

func (m appModel) handleAliasesKey(key string) (tea.Model, tea.Cmd) {
	entries := m.entries()
	switch key {
	case "up", "k":
		if m.aliasCursor > 0 {
			m.aliasCursor--
			m.probeResult = nil
		}
	case "down", "j":
		if m.aliasCursor < len(entries)-1 {
			m.aliasCursor++
			m.probeResult = nil
		}
	case "a":
		m.nextAction = actionAddAlias
		return m, tea.Quit
	case "e", "enter":
		if len(entries) > 0 {
			entry := entries[m.aliasCursor]
			m.editingEntry = &entry
			m.nextAction = actionEditAlias
			return m, tea.Quit
		}
	case "d":
		if len(entries) > 0 {
			m.confirmDelete = true
		}
	case "s":
		return m.toggleDaemon()
	case "r":
		return m.execSelf("Reloaded proxy & synced /etc/hosts", "start")
	case "t":
		if len(entries) > 0 && !m.probing {
			entry := entries[m.aliasCursor]
			m.probing = true
			m.toast = "Probing " + domain.DisplayURL(entry.Alias) + "..."
			m.toastError = false
			caddyPath := ""
			if m.cfg != nil {
				caddyPath = m.cfg.CaddyStatePath()
			}
			return m, func() tea.Msg {
				res := sys.ProbeAlias(entry.Alias, caddyPath, 3*time.Second)
				return probeDoneMsg{result: res}
			}
		}
	case "o":
		if len(entries) > 0 {
			url := domain.DisplayURL(entries[m.aliasCursor].Alias)
			if err := sys.OpenBrowser(url); err != nil {
				m.toast = "Could not open browser: " + err.Error()
				m.toastError = true
			} else {
				m.toast = "Opened " + url
				m.toastError = false
			}
		}
	case "v":
		if len(entries) > 0 {
			entry := entries[m.aliasCursor]
			m.editingEntry = &entry
			m.nextAction = actionViteConfig
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m appModel) handleDoctorKey(key string) (tea.Model, tea.Cmd) {
	checks := m.report.Checks
	switch key {
	case "up", "k":
		if m.doctorCursor > 0 {
			m.doctorCursor--
		}
	case "down", "j":
		if m.doctorCursor < len(checks)-1 {
			m.doctorCursor++
		}
	case "f", "enter":
		if len(checks) > 0 {
			return m.runDoctorFix(checks[m.doctorCursor])
		}
	}
	return m, nil
}

func (m appModel) handleTroubleshootKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.guideCursor > 0 {
			m.guideCursor--
		}
	case "down", "j":
		if m.guideCursor < len(m.topics)-1 {
			m.guideCursor++
		}
	}
	return m, nil
}

func (m appModel) handleLogsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if !m.logReady {
		return m, nil
	}
	switch msg.String() {
	case "g":
		m.logView.GotoTop()
		return m, nil
	case "G":
		m.logView.GotoBottom()
		return m, nil
	}
	var cmd tea.Cmd
	m.logView, cmd = m.logView.Update(msg)
	return m, cmd
}

func (m appModel) deleteSelectedAlias() (tea.Model, tea.Cmd) {
	entries := m.entries()
	if m.cfg == nil || len(entries) == 0 {
		return m, nil
	}
	target := entries[m.aliasCursor]
	m.cfg.Remove(target.Alias)
	if err := m.cfg.Save(); err != nil {
		m.toast = "Failed to save config: " + err.Error()
		m.toastError = true
		return m, nil
	}
	m.clampCursors()
	// If daemon is running, reload so /etc/hosts & Caddy drop the removed alias immediately.
	if m.report.DaemonPID > 0 {
		return m.execSelf(fmt.Sprintf("Removed %s & reloaded proxy", target.Alias), "start")
	}
	m.toast = fmt.Sprintf("✓ Removed %s from config", target.Alias)
	m.toastError = false
	return m, m.refreshCmd()
}

func (m appModel) toggleDaemon() (tea.Model, tea.Cmd) {
	if m.report.DaemonPID > 0 {
		return m, func() tea.Msg {
			if err := daemon.Kill(); err != nil {
				return toastMsg{text: "Failed to stop daemon: " + err.Error(), isError: true}
			}
			return toastMsg{text: "✓ Stopped xlocal daemon"}
		}
	}
	if m.report.ServiceActive {
		return m, func() tea.Msg {
			if err := service.Uninstall(); err != nil {
				return toastMsg{text: "Failed to stop service: " + err.Error(), isError: true}
			}
			return toastMsg{text: "✓ Stopped auto-start service"}
		}
	}
	return m.execSelf("Started proxy daemon & synced /etc/hosts", "start")
}

func (m appModel) runDoctorFix(c doctor.Check) (tea.Model, tea.Cmd) {
	switch c.Fix {
	case doctor.FixNone:
		m.toast = "No automatic fix for this check — see details below."
		m.toastError = false
		return m, nil
	case doctor.FixSetcap:
		cmd := sys.SetcapCommand(m.env.ExecutablePath)
		return m.execCmd("Granted cap_net_bind_service", cmd)
	case doctor.FixStartDaemon:
		return m.execSelf("Started proxy daemon & installed local CA", "start")
	case doctor.FixSyncHosts:
		return m.execSelf("Synced /etc/hosts & reloaded proxy", "start")
	case doctor.FixInstallWSLCert:
		return m.execSelf("Installed xlocal Root CA into Windows", "debug", "cert", "--install")
	case doctor.FixFirefoxTrust:
		ff := sys.CheckFirefoxTrust()
		cmd, err := sys.FirefoxPolicyInstallCommand(ff.PolicyPath)
		if err != nil {
			m.toast = "✗ Firefox policy error: " + err.Error()
			m.toastError = true
			return m, nil
		}
		return m.execCmd("Enabled Firefox enterprise root CA trust (restart Firefox to apply)", cmd)
	case doctor.FixInstallService:
		exe := m.env.ExecutablePath
		cfgFile := m.opts.ConfigFile
		startNow := m.report.DaemonPID > 0
		return m, func() tea.Msg {
			err := service.Install(service.Options{
				ExecutablePath: exe,
				ConfigFile:     cfgFile,
				StartNow:       startNow,
			})
			if err != nil {
				return toastMsg{text: "✗ Auto-start install failed: " + err.Error(), isError: true}
			}
			return toastMsg{text: "✓ Enabled auto-start service on boot"}
		}
	default:
		return m, nil
	}
}

func (m appModel) execSelf(label string, args ...string) (tea.Model, tea.Cmd) {
	cfgPath := m.opts.ConfigFile
	if cfgPath == "" && m.cfg != nil {
		cfgPath = m.cfg.Path
	}
	cmd := sys.SelfCommand(cfgPath, args...)
	return m.execCmd(label, cmd)
}

func (m appModel) execCmd(label string, cmd *exec.Cmd) (tea.Model, tea.Cmd) {
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execDoneMsg{label: label, err: err}
	})
}

func (m appModel) entries() []config.Entry {
	if m.cfg == nil {
		return nil
	}
	return m.cfg.Entries
}

// ── Rendering ────────────────────────────────────────────────────────────────

func (m appModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 96
	}
	if height <= 0 {
		height = 28
	}
	innerWidth := maxInt(60, width-2)

	topSection := lipgloss.JoinVertical(lipgloss.Left,
		m.renderHeader(innerWidth),
		m.renderTabs(),
	)

	var bottomParts []string
	if m.confirmDelete && len(m.entries()) > 0 {
		target := m.entries()[m.aliasCursor]
		prompt := warnStyle.Render(fmt.Sprintf("Delete alias %q (%s)?  [y] Yes, delete   [n/Esc] Cancel", target.Alias, target.TargetDisplay()))
		bottomParts = append(bottomParts, panelStyle.Width(innerWidth).BorderForeground(colorWarn).Render(prompt))
	} else if m.toast != "" {
		style := okStyle
		if m.toastError {
			style = failStyle
		}
		bottomParts = append(bottomParts, " "+style.Render(m.toast))
	}
	bottomParts = append(bottomParts, renderScreenFooter(width, m.renderFooter()))
	bottomSection := lipgloss.JoinVertical(lipgloss.Left, bottomParts...)

	topH := lipgloss.Height(topSection)
	botH := lipgloss.Height(bottomSection)
	bodyH := maxInt(8, height-topH-botH)

	var body string
	if m.loading && m.cfg == nil {
		body = panelStyle.Width(innerWidth).Height(maxInt(4, bodyH-2)).Render("Loading xlocal status & checking ports...")
	} else {
		switch m.tab {
		case TabAliases:
			body = m.renderAliasesTab(innerWidth, bodyH)
		case TabDoctor:
			body = m.renderDoctorTab(innerWidth, bodyH)
		case TabTroubleshoot:
			body = m.renderTroubleshootTab(innerWidth, bodyH)
		case TabLogs:
			body = m.renderLogsTab(innerWidth, bodyH)
		}
	}

	bodyBox := lipgloss.Place(width, bodyH, lipgloss.Left, lipgloss.Top, body)
	return lipgloss.JoinVertical(lipgloss.Left, topSection, bodyBox, bottomSection)
}

func (m appModel) renderHeader(width int) string {
	var daemonBadge string
	switch {
	case m.report.DaemonPID > 0:
		daemonBadge = badgeRunningStyle.Render(fmt.Sprintf("● RUNNING (pid %d)", m.report.DaemonPID))
	case m.report.ServiceActive:
		daemonBadge = badgeRunningStyle.Render(fmt.Sprintf("● RUNNING (%s)", m.svcInfo.Manager))
	default:
		daemonBadge = badgeStoppedStyle.Render("○ STOPPED")
	}

	var badges []string
	badges = append(badges, daemonBadge)

	if sys.NeedsSetcap(m.env) {
		if m.setcapOK {
			badges = append(badges, badgeInfoStyle.Render("✓ setcap"))
		} else {
			badges = append(badges, badgeWarnStyle.Render("! needs setcap"))
		}
	}
	if m.svcInfo.Installed && m.svcInfo.Enabled {
		badges = append(badges, badgeInfoStyle.Render("✓ autostart"))
	}

	pass, warn, fail := m.report.Counts()
	if fail > 0 {
		badges = append(badges, badgeStoppedStyle.Render(fmt.Sprintf("%d issue(s)", fail)))
	} else if warn > 0 {
		badges = append(badges, badgeWarnStyle.Render(fmt.Sprintf("%d warning(s)", warn)))
	} else if pass > 0 {
		badges = append(badges, badgeInfoStyle.Render("✓ healthy"))
	}

	cfgPath := m.opts.ConfigFile
	if m.cfg != nil {
		cfgPath = m.cfg.Path
	}

	topLine := titleStyle.Render("xlocal") + "  " + strings.Join(badges, " ")
	subLine := subtitleStyle.Render("Config: " + cfgPath)
	return panelStyle.Width(width).Render(topLine + "\n" + subLine)
}

func (m appModel) renderTabs() string {
	_, warn, fail := m.report.Counts()
	doctorLabel := "2 Doctor"
	if fail > 0 {
		doctorLabel = fmt.Sprintf("2 Doctor (%d✗)", fail)
	} else if warn > 0 {
		doctorLabel = fmt.Sprintf("2 Doctor (%d!)", warn)
	}

	tabs := []struct {
		id    Tab
		label string
	}{
		{TabAliases, fmt.Sprintf("1 Aliases (%d)", len(m.entries()))},
		{TabDoctor, doctorLabel},
		{TabTroubleshoot, "3 Troubleshoot"},
		{TabLogs, "4 Logs"},
	}

	rendered := make([]string, 0, len(tabs))
	for _, t := range tabs {
		if t.id == m.tab {
			rendered = append(rendered, tabActiveStyle.Render(t.label))
		} else {
			rendered = append(rendered, tabInactiveStyle.Render(t.label))
		}
	}
	return " " + strings.Join(rendered, " ")
}

func (m appModel) renderAliasesTab(width int, bodyH int) string {
	entries := m.entries()
	if len(entries) == 0 {
		empty := strings.Join([]string{
			accentStyle.Render("No aliases configured yet."),
			"",
			"Press " + helpKeyStyle.Render("[a]") + " to add your first pretty HTTPS domain (with auto port detection),",
			"or press " + helpKeyStyle.Render("[W]") + " to run the step-by-step Setup Wizard.",
		}, "\n")
		inner := lipgloss.Place(maxInt(40, width-4), maxInt(6, bodyH-4), lipgloss.Center, lipgloss.Center, empty)
		return panelStyle.Width(width).Height(maxInt(6, bodyH-2)).Render(inner)
	}

	detailH := minInt(7, maxInt(4, bodyH/3))
	tableH := maxInt(4, bodyH-detailH-4) // minus borders of both panels (2 each)
	visibleRows := maxInt(1, tableH-2)   // minus header + separator

	startIdx, endIdx := sliceWindow(m.aliasCursor, len(entries), visibleRows)

	var rows []string
	header := fmt.Sprintf("  %-32s %-25s %-14s %s", "URL", "TARGET", "UPSTREAM", "/ETC/HOSTS")
	rows = append(rows, tableHeaderStyle.Render(header))
	rows = append(rows, mutedStyle.Render(strings.Repeat("─", maxInt(40, width-4))))

	for i := startIdx; i < endIdx; i++ {
		e := entries[i]
		url := domain.DisplayURL(e.Alias)
		target := truncate(e.TargetDisplay(), 24)
		upLabel, upStyled := entryUpstreamStatus(e, m.upstreams)
		hostStatus := warnStyle.Render("✗ not synced")
		if m.syncedHosts[domain.Host(e.Alias)] {
			hostStatus = okStyle.Render("✓ synced")
		}

		prefix := "  "
		if i == m.aliasCursor {
			prefix = accentStyle.Render("▸ ")
		}

		plainURL := truncate(url, 30)
		line := fmt.Sprintf("%s%-32s %-25s %-23s %s", prefix, plainURL, target, upStyled, hostStatus)
		if i == m.aliasCursor {
			line = selectedRowStyle.Width(width - 4).Render(fmt.Sprintf("▸ %-32s %-25s %-14s %s",
				plainURL, target, upLabel, plainSynced(m.syncedHosts[domain.Host(e.Alias)])))
		}
		rows = append(rows, line)
	}

	tableBox := panelStyle.Width(width).Height(tableH).Render(strings.Join(rows, "\n"))

	// Selected alias detail bar
	sel := entries[m.aliasCursor]
	assessment := domain.Inspect(sel.Alias, m.env.OS)
	var detailLines []string
	detailLines = append(detailLines,
		fmt.Sprintf("%s %s  →  %s",
			accentStyle.Render("Selected:"),
			domain.DisplayURL(sel.Alias),
			sel.TargetDisplay(),
		),
	)
	switch assessment.Level {
	case domain.AdvisoryOK:
		detailLines = append(detailLines, okStyle.Render("✓ "+assessment.Summary)+" "+mutedStyle.Render("— "+assessment.Detail))
	case domain.AdvisoryWarn:
		detailLines = append(detailLines, warnStyle.Render("! "+assessment.Summary)+" "+mutedStyle.Render("— "+assessment.Detail))
	case domain.AdvisoryDanger:
		detailLines = append(detailLines, failStyle.Render("✗ "+assessment.Summary)+" "+mutedStyle.Render("— "+assessment.Detail))
	}

	if m.probing {
		detailLines = append(detailLines, accentStyle.Render("⟳ Probing DNS, TLS, and HTTP response..."))
	} else if m.probeResult != nil && m.probeResult.Alias == sel.Alias {
		pr := m.probeResult
		if pr.Reachable {
			tlsNote := "HTTP"
			if pr.TLSChecked {
				tlsNote = "TLS OK"
			}
			detailLines = append(detailLines, okStyle.Render(fmt.Sprintf("✓ Live probe: DNS [%s] · %s · HTTP %d · %dms",
				strings.Join(pr.ResolvedIPs, ","), tlsNote, pr.HTTPStatus, pr.Latency.Milliseconds())))
		} else {
			detailLines = append(detailLines, failStyle.Render("✗ Live probe: "+pr.Error))
		}
	} else if !m.syncedHosts[domain.Host(sel.Alias)] {
		detailLines = append(detailLines, warnStyle.Render("! Press [r] to sync /etc/hosts and reload the proxy so this domain resolves."))
	}

	detailBox := panelStyle.Width(width).Height(detailH).Render(strings.Join(detailLines, "\n"))
	return lipgloss.JoinVertical(lipgloss.Left, tableBox, detailBox)
}

func (m appModel) renderDoctorTab(width int, bodyH int) string {
	checks := m.report.Checks
	if len(checks) == 0 {
		return panelStyle.Width(width).Height(maxInt(4, bodyH-2)).Render("Running diagnostics...")
	}

	detailH := minInt(9, maxInt(5, bodyH/3))
	listH := maxInt(5, bodyH-detailH-4)
	visibleRows := maxInt(1, listH-2)
	startIdx, endIdx := sliceWindow(m.doctorCursor, len(checks), visibleRows)

	var rows []string
	pass, warn, fail := m.report.Counts()
	rows = append(rows, tableHeaderStyle.Render(fmt.Sprintf("  SYSTEM HEALTH · %d passed · %d warnings · %d failed", pass, warn, fail)))
	rows = append(rows, mutedStyle.Render(strings.Repeat("─", maxInt(40, width-4))))

	for i := startIdx; i < endIdx; i++ {
		c := checks[i]
		var sym string
		switch c.Status {
		case doctor.StatusPass:
			sym = okStyle.Render("✓")
		case doctor.StatusWarn:
			sym = warnStyle.Render("!")
		case doctor.StatusFail:
			sym = failStyle.Render("✗")
		}

		fixBadge := ""
		if c.Fix != doctor.FixNone && c.Status != doctor.StatusPass {
			fixBadge = " " + accentStyle.Render("[f: fix]")
		}

		if i == m.doctorCursor {
			rawLine := fmt.Sprintf("▸ %s %-36s %s", c.Status.Symbol(), c.Name, c.Summary)
			if c.Fix != doctor.FixNone && c.Status != doctor.StatusPass {
				rawLine += "  [f: fix]"
			}
			rows = append(rows, selectedRowStyle.Width(width-4).Render(rawLine))
		} else {
			rows = append(rows, fmt.Sprintf("  %s %-36s %s%s", sym, c.Name, c.Summary, fixBadge))
		}
	}

	listBox := panelStyle.Width(width).Height(listH).Render(strings.Join(rows, "\n"))

	sel := checks[m.doctorCursor]
	var detail []string
	detail = append(detail, accentStyle.Render(sel.Name)+" · "+sel.Summary)
	if sel.Detail != "" {
		detail = append(detail, "", sel.Detail)
	}
	if sel.Suggestion != "" {
		detail = append(detail, "", mutedStyle.Render("Command: ")+sel.Suggestion)
	}
	if sel.Fix != doctor.FixNone {
		detail = append(detail, "", okStyle.Render("Press [f] or [Enter] → "+sel.FixLabel))
	}

	detailBox := panelStyle.Width(width).Height(detailH).Render(strings.Join(detail, "\n"))
	return lipgloss.JoinVertical(lipgloss.Left, listBox, detailBox)
}

func (m appModel) renderTroubleshootTab(width int, bodyH int) string {
	if len(m.topics) == 0 {
		return panelStyle.Width(width).Height(maxInt(4, bodyH-2)).Render("No troubleshooting topics loaded.")
	}

	listH := minInt(len(m.topics)+2, maxInt(5, bodyH/2-1))
	detailH := maxInt(6, bodyH-listH-4)
	visibleRows := maxInt(1, listH-2)
	startIdx, endIdx := sliceWindow(m.guideCursor, len(m.topics), visibleRows)

	var rows []string
	rows = append(rows, tableHeaderStyle.Render("  COMMON GOTCHAS & FIXES (PRE-FILLED WITH YOUR ALIASES)"))
	rows = append(rows, mutedStyle.Render(strings.Repeat("─", maxInt(40, width-4))))
	for i := startIdx; i < endIdx; i++ {
		t := m.topics[i]
		if i == m.guideCursor {
			rows = append(rows, selectedRowStyle.Width(width-4).Render("▸ "+t.Title))
		} else {
			rows = append(rows, "  "+t.Title)
		}
	}
	listBox := panelStyle.Width(width).Height(listH).Render(strings.Join(rows, "\n"))

	sel := m.topics[m.guideCursor]
	detail := strings.Join([]string{
		accentStyle.Render(sel.Title),
		"",
		warnStyle.Render("Symptom: ") + sel.Symptom,
		mutedStyle.Render("Cause:   ") + sel.Cause,
		"",
		okStyle.Render("Fix:"),
		sel.Fix,
	}, "\n")
	detailBox := panelStyle.Width(width).Height(detailH).Render(detail)

	return lipgloss.JoinVertical(lipgloss.Left, listBox, detailBox)
}

func (m appModel) renderLogsTab(width int, bodyH int) string {
	header := tableHeaderStyle.Render("  DAEMON LOGS · " + sys.DaemonLogPath())
	body := m.logText
	if m.logReady {
		vp := m.logView
		vp.Height = maxInt(4, bodyH-4)
		vp.Width = maxInt(40, width-4)
		body = vp.View()
	}
	return panelStyle.Width(width).Height(maxInt(6, bodyH-2)).Render(
		header + "\n" + mutedStyle.Render(strings.Repeat("─", maxInt(40, width-4))) + "\n" + body,
	)
}

func sliceWindow(cursor int, total int, maxRows int) (start int, end int) {
	if total <= maxRows || maxRows <= 0 {
		return 0, total
	}
	start = cursor - maxRows/2
	if start < 0 {
		start = 0
	}
	end = start + maxRows
	if end > total {
		end = total
		start = maxInt(0, end-maxRows)
	}
	return start, end
}

func (m appModel) renderFooter() string {
	var pairs [][2]string
	switch m.tab {
	case TabAliases:
		pairs = [][2]string{
			{"a", "add"},
			{"e", "edit"},
			{"d", "delete"},
			{"v", "vite/astro"},
			{"s", "start/stop"},
			{"r", "reload"},
			{"t", "test"},
			{"o", "open"},
			{"W", "wizard"},
			{"Tab", "tabs"},
			{"q", "quit"},
		}
	case TabDoctor:
		pairs = [][2]string{
			{"↑/↓", "select"},
			{"f", "auto-fix"},
			{"R", "re-check"},
			{"W", "wizard"},
			{"Esc", "back"},
			{"q", "quit"},
		}
	case TabTroubleshoot:
		pairs = [][2]string{
			{"↑/↓", "topic"},
			{"Esc", "back"},
			{"Tab", "tabs"},
			{"q", "quit"},
		}
	case TabLogs:
		pairs = [][2]string{
			{"↑/↓", "scroll"},
			{"g/G", "top/bottom"},
			{"R", "refresh"},
			{"Esc", "back"},
			{"q", "quit"},
		}
	}

	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, helpKeyStyle.Render("["+p[0]+"]")+" "+helpDescStyle.Render(p[1]))
	}
	return " " + strings.Join(parts, "  ")
}

func entryUpstreamStatus(e config.Entry, upstreams map[int]bool) (label string, styled string) {
	ports := e.Ports()
	if len(ports) <= 1 {
		up := len(ports) == 1 && upstreams[ports[0]]
		if up {
			return "● listening", okStyle.Render("● listening")
		}
		return "○ down", mutedStyle.Render("○ down")
	}
	upCount := 0
	for _, p := range ports {
		if upstreams[p] {
			upCount++
		}
	}
	label = fmt.Sprintf("● %d/%d up", upCount, len(ports))
	switch upCount {
	case len(ports):
		return label, okStyle.Render(label)
	case 0:
		return "○ 0/" + fmt.Sprintf("%d up", len(ports)), mutedStyle.Render("○ 0/" + fmt.Sprintf("%d up", len(ports)))
	default:
		return label, warnStyle.Render(label)
	}
}

func plainSynced(ok bool) string {
	if ok {
		return "✓ synced"
	}
	return "✗ unsynced"
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-1] + "…"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
