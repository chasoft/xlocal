package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/peterldowns/testy/assert"

	"github.com/chasoft/xlocal/pkg/buildinfo"
	"github.com/chasoft/xlocal/pkg/config"
	"github.com/chasoft/xlocal/pkg/doctor"
	"github.com/chasoft/xlocal/pkg/sys"
)

func TestBuildCandidateHost(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "anh.go", buildCandidateHost("anh", ".go"))
	assert.Equal(t, "anh.go", buildCandidateHost("anh.go", ".go"))
	assert.Equal(t, "api.anh.test", buildCandidateHost("api.anh", ".test"))
	assert.Equal(t, "custom.internal", buildCandidateHost("custom.internal", customSuffixKey))
}

func TestAliasFromNameInput(t *testing.T) {
	t.Parallel()

	host, secure := aliasFromNameInput("myapp", ".test", true)
	assert.Equal(t, "myapp.test", host)
	assert.True(t, secure)

	host, secure = aliasFromNameInput("http://myapp", ".test", true)
	assert.Equal(t, "myapp.test", host)
	assert.False(t, secure)

	host, secure = aliasFromNameInput("https://api.anh.go", customSuffixKey, false)
	assert.Equal(t, "api.anh.go", host)
	assert.True(t, secure)
}

func TestEmptyOrValidate(t *testing.T) {
	t.Parallel()

	fn := emptyOrValidate(validatePortString)
	assert.NoError(t, fn(""))
	assert.NoError(t, fn("   "))
	assert.NoError(t, fn("5173"))
	assert.Error(t, fn("nope"))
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

func TestManualPortInputStaysVisible(t *testing.T) {
	t.Parallel()

	val := ""
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Local target port").
				Description("Port your dev server listens on (e.g. 5173, 3000). Submit empty or press Esc to go back.").
				Placeholder("5173").
				Value(&val).
				Validate(emptyOrValidate(validatePortString)),
		),
	).WithTheme(formTheme()).WithShowHelp(false)

	m := formScreenModel{title: "Add Local Alias", subtitle: "Step 1 · Target Port", form: form}
	_ = m.Init()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(formScreenModel)

	for _, r := range []rune{'5', '1', '7', '3'} {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(formScreenModel)
	}

	assert.Equal(t, "5173", val)
	assert.True(t, strings.Contains(m.form.View(), "> 5173"))
}

func TestFormScreenFillsTerminalAndEscGoesBack(t *testing.T) {
	t.Parallel()

	port := "5173"
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Local target port").Value(&port),
		),
	).WithTheme(formTheme())

	m := formScreenModel{
		title:    "Add Local Alias",
		subtitle: "Step 1 · Target Port",
		form:     form,
		result:   screenCancel,
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(formScreenModel)

	view := m.View()
	assert.Equal(t, 24, lineCount(view))
	assert.True(t, strings.Contains(view, "xlocal"))
	assert.True(t, strings.Contains(view, "Add Local Alias"))
	assert.True(t, strings.Contains(view, "[Esc]"))
	assert.True(t, strings.Contains(view, "empty = back"))
	assert.True(t, strings.Contains(view, "anh.pw"))
	assert.True(t, strings.Contains(view, buildinfo.Short()))

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(formScreenModel)
	assert.Equal(t, screenBack, m.result)

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	m = updated.(formScreenModel)
	assert.Equal(t, screenCancel, m.result)
}

func TestAppModelNavigationAndViews(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{
		Path: "/tmp/xlocal.yaml",
		Entries: []config.Entry{
			{Alias: "anh.go", Port: 3512},
			{Alias: "dev.test", Port: 5173},
		},
	}
	env := sys.EnvInfo{OS: "linux", Arch: "amd64", ExecutablePath: "/usr/local/bin/xlocal"}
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
		logs:        "INFO started xlocal\n",
	})
	m = updated.(appModel)

	view := m.View()
	assert.True(t, strings.Contains(view, "https://anh.go"))
	assert.True(t, strings.Contains(view, "https://dev.test"))
	assert.True(t, strings.Contains(view, "RUNNING"))
	assert.True(t, strings.Contains(view, "anh.pw"))
	assert.True(t, strings.Contains(view, "Brian Cao"))
	assert.True(t, strings.Contains(view, buildinfo.Short()))
	assert.Equal(t, 30, lineCount(view))

	// Esc on another tab returns to Aliases.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	m = updated.(appModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(appModel)
	assert.Equal(t, TabAliases, m.tab)
	assert.Equal(t, 30, lineCount(m.View()))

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
	assert.Equal(t, 30, lineCount(m.View()))
}

func TestBrandFooterFitsAndFallsBack(t *testing.T) {
	t.Parallel()

	wide := renderScreenFooter(100, "[q] quit")
	assert.True(t, strings.Contains(wide, "[q] quit"))
	assert.True(t, strings.Contains(wide, "anh.pw"))
	assert.True(t, strings.Contains(wide, "Brian Cao"))
	assert.True(t, strings.Contains(wide, "localhost:5173"))
	assert.True(t, strings.Contains(wide, buildinfo.Short()))
	assert.Equal(t, 2, lineCount(wide))

	narrow := renderScreenFooter(28, "[q] quit")
	assert.True(t, strings.Contains(narrow, "anh.pw"))
	assert.True(t, strings.Contains(narrow, buildinfo.Short()))
	assert.Equal(t, 2, lineCount(narrow))
}

func lineCount(view string) int {
	if view == "" {
		return 0
	}
	return len(strings.Split(strings.TrimRight(view, "\n"), "\n"))
}
