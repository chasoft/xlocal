package tui

import (
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
)

var (
	colorPrimary = lipgloss.AdaptiveColor{Light: "#4F46E5", Dark: "#818CF8"}
	colorAccent  = lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#38BDF8"}
	colorSuccess = lipgloss.AdaptiveColor{Light: "#059669", Dark: "#34D399"}
	colorWarn    = lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"}
	colorDanger  = lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"}
	colorMuted   = lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#94A3B8"}
	colorBorder  = lipgloss.AdaptiveColor{Light: "#CBD5E1", Dark: "#334155"}
	colorSurface = lipgloss.AdaptiveColor{Light: "#F1F5F9", Dark: "#1E293B"}
	colorText    = lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#F8FAFC"}

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	mutedStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	accentStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent)

	okStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(colorSuccess)

	warnStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorWarn)

	failStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDanger)

	badgeRunningStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#022C22")).
				Background(lipgloss.Color("#34D399")).
				Padding(0, 1)

	badgeStoppedStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#450A0A")).
				Background(lipgloss.Color("#F87171")).
				Padding(0, 1)

	badgeWarnStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#451A03")).
			Background(lipgloss.Color("#FBBF24")).
			Padding(0, 1)

	badgeInfoStyle = lipgloss.NewStyle().
			Foreground(colorText).
			Background(colorSurface).
			Padding(0, 1)

	tabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorPrimary).
			Padding(0, 2)

	tabInactiveStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 2)

	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	calloutStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Padding(1, 2)

	selectedRowStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorText).
				Background(colorSurface)

	tableHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorMuted)

	helpKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent)

	helpDescStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	versionStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary)

	siteStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent)

	stepHeaderStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent).
			MarginTop(1)
)

func formTheme() *huh.Theme {
	return huh.ThemeCharm()
}
