package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/peterldowns/localias/pkg/config"
	"github.com/peterldowns/localias/pkg/doctor"
	"github.com/peterldowns/localias/pkg/domain"
	"github.com/peterldowns/localias/pkg/hostctl"
	"github.com/peterldowns/localias/pkg/sys"
)

// AppOptions wires config loading and hostctl access into the TUI without circular imports.
type AppOptions struct {
	ConfigFile     string
	LoadConfig     func() (*config.Config, error)
	HostController func() hostctl.Controller
}

// RunAuto is the smart entrypoint for bare `localias` in an interactive terminal.
// On first run (missing Linux setcap, or no aliases while daemon is stopped), it launches
// the guided Setup Wizard first and then opens the Dashboard.
func RunAuto(opts AppOptions) error {
	cfg, err := opts.LoadConfig()
	if err != nil {
		return err
	}
	report := doctor.Run(cfg, opts.HostController())
	if report.NeedsSetup(len(cfg.Entries)) {
		openDash, err := RunSetupWizard(opts)
		if err != nil {
			return err
		}
		if !openDash {
			return nil
		}
	}
	return RunDashboard(opts, TabAliases)
}

// RunDoctor launches the interactive TUI focused on the Doctor tab.
func RunDoctor(opts AppOptions) error {
	return RunDashboard(opts, TabDoctor)
}

// RunDashboard runs the full-screen Bubble Tea TUI, cleanly yielding to guided huh forms
// (Add Alias, Edit Alias, Setup Wizard) and returning to the Dashboard afterward.
func RunDashboard(opts AppOptions, initialTab Tab) error {
	tab := initialTab
	toast := ""
	toastErr := false

	for {
		m := newAppModel(opts, tab, toast, toastErr)
		prog := tea.NewProgram(m, tea.WithAltScreen())
		finalModel, err := prog.Run()
		if err != nil {
			return err
		}

		res, ok := finalModel.(appModel)
		if !ok {
			return nil
		}
		tab = res.tab
		toast = ""
		toastErr = false

		switch res.nextAction {
		case actionNone:
			return nil
		case actionAddAlias:
			toast, toastErr = handleAliasFormAction(opts, nil)
		case actionEditAlias:
			toast, toastErr = handleAliasFormAction(opts, res.editingEntry)
		case actionRunWizard:
			openDash, wErr := RunSetupWizard(opts)
			if wErr != nil {
				toast = "Setup wizard error: " + wErr.Error()
				toastErr = true
				continue
			}
			if !openDash {
				return nil
			}
			toast = "✓ Setup wizard completed"
			toastErr = false
		case actionViteConfig:
			if res.editingEntry == nil {
				continue
			}
			vRes, vErr := RunViteConfigFlow(res.editingEntry.Alias, res.editingEntry.PrimaryPort(), "")
			if vErr != nil {
				toast = "✗ Vite/Astro config error: " + vErr.Error()
				toastErr = true
			} else if vRes.Canceled {
				toast = "Vite/Astro update canceled"
				toastErr = false
			} else {
				toast = vRes.Message
				toastErr = false
			}
		}
	}
}

func handleAliasFormAction(opts AppOptions, existing *config.Entry) (string, bool) {
	cfg, err := opts.LoadConfig()
	if err != nil {
		return "Failed to load config: " + err.Error(), true
	}
	env := sys.DetectEnv()
	formRes, err := PromptAlias(existing, env, true)
	if err != nil {
		return "Alias form error: " + err.Error(), true
	}
	if formRes.Canceled {
		return "Canceled", false
	}

	// If renaming an alias during edit, remove the old alias first.
	if formRes.WasEditing && formRes.OldAlias != "" && formRes.OldAlias != formRes.Entry.Alias {
		cfg.Remove(formRes.OldAlias)
	}
	updated := cfg.Set(formRes.Entry)
	if err := cfg.Save(); err != nil {
		return "Failed to save config: " + err.Error(), true
	}

	verb := "Added"
	if formRes.WasEditing || updated {
		verb = "Updated"
	}

	var statusMsg string
	if formRes.ApplyNow {
		if err := runInteractive(sys.SelfCommand(cfg.Path, "start")); err != nil {
			return fmt.Sprintf("%s %s, but reload failed: %v", verb, formRes.Entry.Alias, err), true
		}
		statusMsg = fmt.Sprintf("✓ %s %s → %s and reloaded proxy",
			verb, domain.DisplayURL(formRes.Entry.Alias), formRes.Entry.TargetDisplay())
	} else {
		statusMsg = fmt.Sprintf("✓ %s %s → %s (press [r] to reload proxy)",
			verb, domain.DisplayURL(formRes.Entry.Alias), formRes.Entry.TargetDisplay())
	}

	if viteMsg, viteErr := maybeOfferViteConfig(formRes.Entry.Alias, formRes.Entry.PrimaryPort()); viteMsg != "" {
		if viteErr {
			return statusMsg + " · " + viteMsg, true
		}
		return viteMsg, false
	}

	return statusMsg, false
}
