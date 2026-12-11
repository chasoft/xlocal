package tui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/huh"

	"github.com/peterldowns/localias/pkg/domain"
	"github.com/peterldowns/localias/pkg/sys"
	"github.com/peterldowns/localias/pkg/vitecfg"
)

// ViteFlowResult summarizes the outcome of the interactive Vite/Astro config updater.
type ViteFlowResult struct {
	FilePath       string
	HostEntry      string
	Updated        bool
	AlreadyAllowed bool
	Canceled       bool
	Message        string
}

// RunViteConfigFlow guides the user to locate a Vite or Astro repo config, preview
// the server.allowedHosts update, and apply it safely.
func RunViteConfigFlow(alias string, port int, initialDir string) (ViteFlowResult, error) {
	host := domain.Host(alias)
	result := ViteFlowResult{}

	if initialDir == "" {
		if cwd, err := os.Getwd(); err == nil {
			initialDir = cwd
		} else {
			initialDir = "."
		}
	}

	fmt.Println()
	fmt.Println(calloutStyle.Render(
		titleStyle.Render("Vite / Astro Config Helper") + "\n" +
			mutedStyle.Render("Automatically add ") + accentStyle.Render(host) + mutedStyle.Render(" to server.allowedHosts."),
	))

	// Step 1: Ask for target repo path (validating that a Vite/Astro config exists there)
	repoPath := initialDir
	var detected []vitecfg.ConfigFile

	pathForm := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Target repository directory (or config file path)").
				Description("Supports ~ and relative paths. Auto-detects vite.config.* and astro.config.*.").
				Placeholder("~/projects/my-app").
				Value(&repoPath).
				Validate(func(input string) error {
					files, err := vitecfg.Detect(input)
					if err != nil {
						return err
					}
					if len(files) == 0 {
						return errors.New("no vite.config.* or astro.config.* found in that path")
					}
					detected = files
					return nil
				}),
		),
	).WithTheme(formTheme())

	if err := pathForm.Run(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			result.Canceled = true
			return result, nil
		}
		return result, err
	}

	if len(detected) == 0 {
		var err error
		detected, err = vitecfg.Detect(repoPath)
		if err != nil {
			return result, err
		}
		if len(detected) == 0 {
			return result, fmt.Errorf("no vite.config.* or astro.config.* found in %s", repoPath)
		}
	}

	// Step 2: Select config file if multiple were detected (monorepo)
	chosen := detected[0]
	if len(detected) == 1 {
		fmt.Println(okStyle.Render(fmt.Sprintf("  ✓ Detected %s config: %s", chosen.Kind, chosen.Path)))
	} else {
		selectedIdx := 0
		opts := make([]huh.Option[int], 0, len(detected))
		for i, f := range detected {
			opts = append(opts, huh.NewOption(fmt.Sprintf("%-35s (%s)", f.RelPath, f.Kind), i))
		}
		selForm := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[int]().
					Title("Multiple Vite/Astro configs found — choose which one to update").
					Options(opts...).
					Value(&selectedIdx),
			),
		).WithTheme(formTheme())
		if err := selForm.Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				result.Canceled = true
				return result, nil
			}
			return result, err
		}
		chosen = detected[selectedIdx]
	}

	// Step 3: Choose exact host vs suffix wildcard
	exactEntry := vitecfg.HostEntryFor(host, false)
	wildcardEntry := vitecfg.HostEntryFor(host, true)
	hostEntry := exactEntry

	if wildcardEntry != exactEntry {
		modeForm := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("Which entry should be added to server.allowedHosts?").
					Options(
						huh.NewOption(fmt.Sprintf("%q  (Exact domain — Recommended)", exactEntry), exactEntry),
						huh.NewOption(fmt.Sprintf("%q  (Wildcard — allows all *%s domains in this repo)", wildcardEntry, wildcardEntry), wildcardEntry),
					).
					Value(&hostEntry),
			),
		).WithTheme(formTheme())

		if err := modeForm.Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				result.Canceled = true
				return result, nil
			}
			return result, err
		}
	}

	// Step 4: Plan update and preview diff
	plan, err := vitecfg.PlanFile(chosen.Path, hostEntry)
	if err != nil {
		return result, err
	}

	result.FilePath = chosen.Path
	result.HostEntry = hostEntry

	if plan.AlreadyAllowed {
		result.AlreadyAllowed = true
		result.Message = fmt.Sprintf("✓ %s already allows %q (%s)", chosen.RelPath, hostEntry, plan.Reason)
		fmt.Println(okStyle.Render("  " + result.Message))
		return result, nil
	}

	fmt.Println()
	fmt.Println(calloutStyle.Render(
		accentStyle.Render("Preview: "+chosen.Path) + "\n\n" +
			colorizeDiff(vitecfg.FormatPreview(plan.OldContent, plan.NewContent)),
	))

	apply := true
	confirmForm := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title(fmt.Sprintf("Write this update to %s?", chosen.RelPath)).
				Affirmative("Yes, update config").
				Negative("Cancel").
				Value(&apply),
		),
	).WithTheme(formTheme())

	if err := confirmForm.Run(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			result.Canceled = true
			return result, nil
		}
		return result, err
	}
	if !apply {
		result.Canceled = true
		return result, nil
	}

	if err := vitecfg.ApplyResult(plan); err != nil {
		return result, fmt.Errorf("failed to write %s: %w", chosen.Path, err)
	}

	result.Updated = true
	restartHint := "restart your dev server if running"
	if port > 0 {
		if l, ok := sys.ListenerForPort(port); ok {
			if l.Process != "" && l.PID > 0 {
				restartHint = fmt.Sprintf("restart %s (pid %d) on port %d to apply", l.Process, l.PID, port)
			} else {
				restartHint = fmt.Sprintf("restart the dev server on port %d to apply", port)
			}
		}
	}
	result.Message = fmt.Sprintf("✓ Updated %s with allowedHosts %q — %s", chosen.RelPath, hostEntry, restartHint)
	fmt.Println(okStyle.Render("  " + result.Message))
	return result, nil
}

// maybeOfferViteConfig asks the user if they want to configure Vite/Astro allowedHosts
// right after adding an alias. Defaults to Yes when a Vite/Astro config exists in cwd.
func maybeOfferViteConfig(alias string, port int) (string, bool) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	cwdConfigs, _ := vitecfg.Detect(cwd)
	wantVite := len(cwdConfigs) > 0

	desc := "Adds your domain to server.allowedHosts so Vite/Astro won't block requests."
	if len(cwdConfigs) > 0 {
		desc = fmt.Sprintf("Detected %s in current directory! Adds %s to server.allowedHosts.",
			cwdConfigs[0].RelPath, domain.Host(alias))
	}

	confirm := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title(fmt.Sprintf("Update a Vite / Astro repo config for %s?", domain.Host(alias))).
				Description(desc).
				Affirmative("Yes, update Vite/Astro config").
				Negative("Skip").
				Value(&wantVite),
		),
	).WithTheme(formTheme())

	if err := confirm.Run(); err != nil || !wantVite {
		return "", false
	}

	res, err := RunViteConfigFlow(alias, port, cwd)
	if err != nil {
		return "Vite/Astro config update failed: " + err.Error(), true
	}
	if res.Canceled {
		return "", false
	}
	return res.Message, false
}

func colorizeDiff(diff string) string {
	lines := strings.Split(diff, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "+ "):
			out = append(out, okStyle.Render(line))
		case strings.HasPrefix(line, "- "):
			out = append(out, failStyle.Render(line))
		default:
			out = append(out, mutedStyle.Render(line))
		}
	}
	return strings.Join(out, "\n")
}
