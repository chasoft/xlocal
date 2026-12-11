package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	"github.com/chasoft/xlocal/pkg/buildinfo"
)

type screenResult int

const (
	screenSubmit screenResult = iota
	screenBack
	screenCancel
)

// emptyOrValidate allows an empty string through validation so pressing Enter
// on an empty input triggers "go back / cancel" cleanly.
func emptyOrValidate(fn func(string) error) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		if fn == nil {
			return nil
		}
		return fn(s)
	}
}

type formScreenModel struct {
	title    string
	subtitle string
	body     string
	form     *huh.Form
	width    int
	height   int
	result   screenResult
}

func runScreenForm(title string, subtitle string, body string, form *huh.Form) (screenResult, error) {
	form = form.WithTheme(formTheme()).WithShowHelp(false)
	m := formScreenModel{
		title:    title,
		subtitle: subtitle,
		body:     body,
		form:     form,
		result:   screenCancel,
	}
	prog := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := prog.Run()
	if err != nil {
		return screenCancel, err
	}
	if fm, ok := finalModel.(formScreenModel); ok {
		return fm.result, nil
	}
	return screenCancel, nil
}

func (m formScreenModel) Init() tea.Cmd {
	return m.form.Init()
}

func (m formScreenModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		formW := minInt(78, maxInt(40, m.width-10))
		// Width first, then let the form remeasure. Otherwise the group's
		// viewport keeps the height it had before the description wrapped,
		// and the text field is clipped off the bottom.
		m.form = m.form.WithWidth(formW)
		updated, cmd := m.form.Update(msg)
		if f, ok := updated.(*huh.Form); ok {
			m.form = f
		}
		return m, cmd

	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			m.result = screenBack
			return m, tea.Quit
		case "ctrl+c":
			m.result = screenCancel
			return m, tea.Quit
		}
	}

	updated, cmd := m.form.Update(msg)
	if f, ok := updated.(*huh.Form); ok {
		m.form = f
		switch f.State {
		case huh.StateCompleted:
			m.result = screenSubmit
			return m, tea.Quit
		case huh.StateAborted:
			m.result = screenBack
			return m, tea.Quit
		case huh.StateNormal:
		}
	}
	return m, cmd
}

func (m formScreenModel) View() string {
	w := m.width
	h := m.height
	if w <= 0 {
		w = 96
	}
	if h <= 0 {
		h = 28
	}

	header := renderScreenHeader(w, m.title, m.subtitle)
	footer := renderScreenFooter(w,
		helpKeyStyle.Render("[Enter]")+" "+helpDescStyle.Render("continue (empty = back)")+"  "+
			helpKeyStyle.Render("[Esc]")+" "+helpDescStyle.Render("back")+"  "+
			helpKeyStyle.Render("[Ctrl+C]")+" "+helpDescStyle.Render("cancel"),
	)

	topH := lipgloss.Height(header)
	botH := lipgloss.Height(footer)
	bodyH := maxInt(6, h-topH-botH)

	cardW := minInt(84, maxInt(44, w-6))
	var blocks []string
	if strings.TrimSpace(m.body) != "" {
		blocks = append(blocks, panelStyle.Width(cardW).BorderForeground(colorBorder).Padding(0, 2).Render(m.body))
	}
	blocks = append(blocks, calloutStyle.Width(cardW).Padding(1, 2).Render(m.form.View()))

	content := lipgloss.JoinVertical(lipgloss.Center, blocks...)
	centered := lipgloss.Place(w, bodyH, lipgloss.Center, lipgloss.Center, content)

	return lipgloss.JoinVertical(lipgloss.Left, header, centered, footer)
}

type noticeScreenModel struct {
	title         string
	subtitle      string
	body          string
	continueLabel string
	width         int
	height        int
	result        screenResult
}

func runScreenNotice(title string, subtitle string, body string) (screenResult, error) {
	continueLabel := "Continue"
	m := noticeScreenModel{
		title:         title,
		subtitle:      subtitle,
		body:          body,
		continueLabel: continueLabel,
		result:        screenSubmit,
	}
	prog := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := prog.Run()
	if err != nil {
		return screenCancel, err
	}
	if fm, ok := finalModel.(noticeScreenModel); ok {
		return fm.result, nil
	}
	return screenCancel, nil
}

func (noticeScreenModel) Init() tea.Cmd {
	return nil
}

func (m noticeScreenModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "enter", " ":
			m.result = screenSubmit
			return m, tea.Quit
		case "esc":
			m.result = screenBack
			return m, tea.Quit
		case "q", "ctrl+c":
			m.result = screenCancel
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m noticeScreenModel) View() string {
	w := m.width
	h := m.height
	if w <= 0 {
		w = 96
	}
	if h <= 0 {
		h = 28
	}

	header := renderScreenHeader(w, m.title, m.subtitle)
	footer := renderScreenFooter(w,
		helpKeyStyle.Render("[Enter]")+" "+helpDescStyle.Render(m.continueLabel)+"  "+
			helpKeyStyle.Render("[Esc]")+" "+helpDescStyle.Render("back")+"  "+
			helpKeyStyle.Render("[q]")+" "+helpDescStyle.Render("close"),
	)

	topH := lipgloss.Height(header)
	botH := lipgloss.Height(footer)
	bodyH := maxInt(6, h-topH-botH)

	cardW := minInt(86, maxInt(44, w-6))
	card := calloutStyle.Width(cardW).Padding(1, 2).Render(m.body)
	centered := lipgloss.Place(w, bodyH, lipgloss.Center, lipgloss.Center, card)

	return lipgloss.JoinVertical(lipgloss.Left, header, centered, footer)
}

func renderScreenHeader(width int, title string, subtitle string) string {
	innerW := maxInt(40, width-2)
	top := titleStyle.Render("xlocal") + "  " + accentStyle.Render("·  "+title)
	if subtitle != "" {
		top += "\n" + subtitleStyle.Render(subtitle)
	}
	return panelStyle.Width(innerW).Render(top)
}

func renderScreenFooter(width int, text string) string {
	barStyle := lipgloss.NewStyle().
		Width(width).
		Background(colorSurface).
		Padding(0, 1)
	help := barStyle.Render(text)
	brand := barStyle.Render(renderBrandLine(maxInt(1, width-2)))
	return lipgloss.JoinVertical(lipgloss.Left, help, brand)
}

func renderBrandLine(inner int) string {
	ver := versionStyle.Render(buildinfo.Short())
	site := siteStyle.Render("anh.pw")
	candidates := []string{
		mutedStyle.Render("no more localhost:5173  ·  Brian Cao  ·  ") + site,
		mutedStyle.Render("Brian Cao  ·  ") + site,
		site,
	}
	for _, right := range candidates {
		if lipgloss.Width(ver)+1+lipgloss.Width(right) <= inner {
			return splitFooterLine(inner, ver, right)
		}
	}
	return ver
}

func splitFooterLine(width int, left string, right string) string {
	space := width - lipgloss.Width(left) - lipgloss.Width(right)
	if space < 1 {
		return left + " " + right
	}
	return left + strings.Repeat(" ", space) + right
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
