package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/peterldowns/testy/assert"

	"github.com/peterldowns/localias/pkg/config"
	"github.com/peterldowns/localias/pkg/doctor"
	"github.com/peterldowns/localias/pkg/sys"
)

func TestBuildCandidateHost(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "anh.go", buildCandidateHost("anh", ".go", "__custom__"))
	assert.Equal(t, "anh.go", buildCandidateHost("anh.go", ".go", "__custom__"))
	assert.Equal(t, "api.anh.test", buildCandidateHost("api.anh", ".test", "__custom__"))
	assert.Equal(t, "custom.internal", buildCandidateHost("custom.internal", "__custom__", "__custom__"))
}

func TestValidatePortString(t *testing.T) {
	t.Parallel()

	assert.NoError(t, validatePortString("5173"))
	assert.NoError(t, validatePortString("80"))
	assert.Error(t, validatePortString(""))
	assert.Error(t, validatePortString("0"))
	assert.Error(t, validatePortString("70000"))
	assert.Error(t, validatePortString("abc"))
}

func TestAppModelNavigationAndViews(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{
		Path: "/tmp/localias.yaml",
		Entries: []config.Entry{
			{Alias: "anh.go", Port: 3512},
			{Alias: "dev.test", Port: 5173},
		},
	}
	env := sys.EnvInfo{OS: "linux", Arch: "amd64", ExecutablePath: "/usr/local/bin/localias"}
	m := newAppModel(AppOptions{}, TabAliases, "", false)

	// Apply window size + snapshot
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(appModel)
	updated, _ = m.Update(snapshotMsg{
		cfg: cfg,
		env: env,
		report: doctor.Report{
			Env:        env,
			ConfigPath: cfg.Path,
			DaemonPID:  1234,
			Checks: []doctor.Check{
				{ID: "setcap", Name: "Privileged ports capability (80/443)", Status: doctor.StatusPass, Summary: "ok"},
			},
		},
		upstreams:   map[int]bool{3512: true, 5173: false},
		syncedHosts: map[string]bool{"anh.go": true},
		setcapOK:    true,
		topics:      doctor.TroubleshootingTopics(cfg, env),
		logs:        "INFO started localias\n",
	})
	m = updated.(appModel)

	view := m.View()
	assert.True(t, strings.Contains(view, "https://anh.go"))
	assert.True(t, strings.Contains(view, "https://dev.test"))
	assert.True(t, strings.Contains(view, "RUNNING"))

	// Move cursor down
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(appModel)
	assert.Equal(t, 1, m.aliasCursor)

	// Switch to Doctor tab
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	m = updated.(appModel)
	assert.Equal(t, TabDoctor, m.tab)
	assert.True(t, strings.Contains(m.View(), "SYSTEM HEALTH"))

	// Switch to Troubleshoot tab
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	m = updated.(appModel)
	assert.Equal(t, TabTroubleshoot, m.tab)
	assert.True(t, strings.Contains(m.View(), "COMMON GOTCHAS"))

	// Switch to Logs tab
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'4'}})
	m = updated.(appModel)
	assert.Equal(t, TabLogs, m.tab)
	assert.True(t, strings.Contains(m.View(), "DAEMON LOGS"))
}
