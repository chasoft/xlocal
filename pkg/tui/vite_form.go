package tui

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"

	"github.com/chasoft/xlocal/pkg/config"
	"github.com/chasoft/xlocal/pkg/domain"
	"github.com/chasoft/xlocal/pkg/sys"
	"github.com/chasoft/xlocal/pkg/vitecfg"
)

// AliasChoice is a domain and port picked in a full-screen prompt.
// Canceled is set when the user presses Esc, Ctrl+C, or submits an empty value.
type AliasChoice struct {
	Alias    string
	Port     int
	Canceled bool
}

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
// the server.allowedHosts update, and apply it safely — all in full-screen mode.
func RunViteConfigFlow(alias string, port int, initialDir string) (ViteFlowResult, error) {
	res, _, err := runViteFlow(alias, port, initialDir, false, false)
	return res, err
}

// RunRepoConfigFlow is the folder-first shortcut (`xlocal config [path]`).
// It detects Vite/Astro config in targetPath immediately (skipping the path prompt when found),
// asks which existing or new alias to bind, previews the diff, and updates the config.
func RunRepoConfigFlow(opts AppOptions, targetPath string, preselectedAlias string) (ViteFlowResult, error) {
	result := ViteFlowResult{}
	if targetPath == "" {
		if cwd, err := os.Getwd(); err == nil {
			targetPath = cwd
		} else {
			targetPath = "."
		}
	}

	absPath, err := vitecfg.ExpandPath(targetPath)
	if err != nil {
		return result, err
	}

	detected, err := vitecfg.Detect(absPath)
	if err != nil {
		return result, err
	}

	skipPathPrompt := len(detected) > 0
	cfg, _ := opts.LoadConfig()

	if preselectedAlias != "" {
		if err := domain.ValidateAlias(preselectedAlias); err != nil {
			return result, err
		}
		port := lookupPortForAlias(cfg, preselectedAlias)
		res, _, rErr := runViteFlow(preselectedAlias, port, absPath, skipPathPrompt, false)
		return res, rErr
	}

	// Loop between alias picking and Vite flow so Esc/Back from Vite returns to alias picking.
	for {
		picked, pErr := pickOrCreateAlias(opts, cfg, absPath, skipPathPrompt)
		if pErr != nil {
			return result, pErr
		}
		if picked.Canceled {
			result.Canceled = true
			return result, nil
		}

		res, wentBack, rErr := runViteFlow(picked.Alias, picked.Port, absPath, skipPathPrompt, true)
		if rErr != nil {
			return result, rErr
		}
		if wentBack {
			cfg, _ = opts.LoadConfig()
			continue
		}
		return res, nil
	}
}

// PickAliasForVite runs a full-screen picker to choose or enter a local alias for `xlocal vite`.
func PickAliasForVite(loaded *config.Config) (AliasChoice, error) {
	const (
		customIdx = -1
		cancelIdx = -2
	)

	for {
		if loaded == nil || len(loaded.Entries) == 0 {
			var custom string
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().
						Title("Local alias domain to allow in Vite/Astro").
						Description("Example: anh.go or myapp.test. Submit empty or press Esc to cancel.").
						Placeholder("anh.go").
						Value(&custom).
						Validate(emptyOrValidate(domain.ValidateAlias)),
				),
			)
			action, err := runScreenForm("Vite / Astro Config Helper", "Step 1 · Select Alias", "", form)
			if err != nil {
				return AliasChoice{}, err
			}
			if action != screenSubmit || strings.TrimSpace(custom) == "" {
				return AliasChoice{Canceled: true}, nil
			}
			return AliasChoice{Alias: strings.TrimSpace(custom)}, nil
		}

		selected := 0
		opts := make([]huh.Option[int], 0, len(loaded.Entries)+2)
		for i, e := range loaded.Entries {
			opts = append(opts, huh.NewOption(fmt.Sprintf("%-28s (%s)", domain.DisplayURL(e.Alias), e.TargetDisplay()), i))
		}
		opts = append(opts, huh.NewOption("Enter a different domain manually...", customIdx))
		opts = append(opts, huh.NewOption("← Cancel", cancelIdx))

		selForm := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[int]().
					Title("Which local alias do you want to allow in your Vite / Astro repo?").
					Options(opts...).
					Value(&selected),
			),
		)
		action, err := runScreenForm("Vite / Astro Config Helper", "Step 1 · Select Alias", "", selForm)
		if err != nil {
			return AliasChoice{}, err
		}
		if action != screenSubmit || selected == cancelIdx {
			return AliasChoice{Canceled: true}, nil
		}

		if selected == customIdx {
			var custom string
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().
						Title("Local alias domain").
						Description("Submit empty or press Esc to go back.").
						Placeholder("anh.go").
						Value(&custom).
						Validate(emptyOrValidate(domain.ValidateAlias)),
				),
			)
			cAction, cErr := runScreenForm("Vite / Astro Config Helper", "Enter Custom Domain", "", form)
			if cErr != nil {
				return AliasChoice{}, cErr
			}
			if cAction == screenCancel {
				return AliasChoice{Canceled: true}, nil
			}
			if cAction == screenBack || strings.TrimSpace(custom) == "" {
				continue
			}
			return AliasChoice{Alias: strings.TrimSpace(custom)}, nil
		}

		entry := loaded.Entries[selected]
		return AliasChoice{Alias: entry.Alias, Port: entry.PrimaryPort()}, nil
	}
}

// RunOpenPicker displays a full-screen alias selector for `xlocal open`.
func RunOpenPicker(entries []config.Entry) (string, bool, error) {
	const cancelIdx = -1
	selected := 0
	opts := make([]huh.Option[int], 0, len(entries)+1)
	for i, e := range entries {
		opts = append(opts, huh.NewOption(fmt.Sprintf("%-28s -> %s", domain.DisplayURL(e.Alias), e.TargetDisplay()), i))
	}
	opts = append(opts, huh.NewOption("← Cancel", cancelIdx))

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[int]().
				Title("Open which local alias in your browser?").
				Options(opts...).
				Value(&selected),
		),
	)
	action, err := runScreenForm("Open Alias in Browser", "Select Domain", "", form)
	if err != nil {
		return "", false, err
	}
	if action != screenSubmit || selected == cancelIdx {
		return "", true, nil
	}
	return entries[selected].Alias, false, nil
}

// PromptLinkConfig runs a full-screen two-step domain + port confirmation for `xlocal link`.
// Empty input or Esc on step 2 goes back to step 1; empty input or Esc on step 1 cancels.
func PromptLinkConfig(defaultAlias string, defaultPort int, hint vitecfg.ProjectHint) (AliasChoice, error) {
	alias := defaultAlias
	portStr := strconv.Itoa(defaultPort)

	desc := fmt.Sprintf("Project: %s", hint.Dir)
	if hint.Framework != "" {
		desc += fmt.Sprintf(" (%s)", hint.Framework)
	}
	portDesc := "Local dev server port. Submit empty or press Esc to go back."
	if hint.PortSource != "" {
		portDesc = fmt.Sprintf("Auto-detected from %s. Submit empty or press Esc to go back.", hint.PortSource)
	}

	step := 0
	for {
		switch step {
		case 0:
			val := alias
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().
						Title("Local HTTPS domain for this project").
						Description(desc + "  ·  Empty or Esc to cancel.").
						Placeholder(defaultAlias).
						Value(&val).
						Validate(emptyOrValidate(domain.ValidateAlias)),
				),
			)
			action, err := runScreenForm("xlocal link · Project Onboarding", "Step 1/2 · Domain Alias", "", form)
			if err != nil {
				return AliasChoice{}, err
			}
			if action != screenSubmit || strings.TrimSpace(val) == "" {
				return AliasChoice{Canceled: true}, nil
			}
			alias = strings.TrimSpace(val)
			step = 1

		case 1:
			val := portStr
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().
						Title("Local target port").
						Description(portDesc).
						Placeholder("5173").
						Value(&val).
						Validate(emptyOrValidate(validatePortString)),
				),
			)
			summary := fmt.Sprintf("Domain: %s", accentStyle.Render(domain.DisplayURL(alias)))
			action, err := runScreenForm("xlocal link · Project Onboarding", "Step 2/2 · Target Port", summary, form)
			if err != nil {
				return AliasChoice{}, err
			}
			if action == screenCancel {
				return AliasChoice{Canceled: true}, nil
			}
			if action == screenBack || strings.TrimSpace(val) == "" {
				step = 0
				continue
			}
			p, err := strconv.Atoi(strings.TrimSpace(val))
			if err != nil {
				continue
			}
			return AliasChoice{Alias: alias, Port: p}, nil
		}
	}
}

// ConfirmOpenBrowser shows a full-screen confirmation to open an alias in the browser.
func ConfirmOpenBrowser(alias string, port int) bool {
	openNow := false
	choice := "done"
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title(fmt.Sprintf("Open %s in your browser now?", domain.DisplayURL(alias))).
				Options(
					huh.NewOption("Open in browser", "open"),
					huh.NewOption("Done (exit to shell)", "done"),
				).
				Value(&choice),
		),
	)
	body := okStyle.Render(fmt.Sprintf("✓ Ready: %s → localhost:%d", domain.DisplayURL(alias), port))
	action, err := runScreenForm("xlocal link · Ready", "Project Linked", body, form)
	if err == nil && action == screenSubmit && choice == "open" {
		openNow = true
	}
	return openNow
}

func lookupPortForAlias(cfg *config.Config, alias string) int {
	if cfg == nil {
		return 0
	}
	targetHost := domain.Host(alias)
	for _, e := range cfg.Entries {
		if domain.Host(e.Alias) == targetHost {
			return e.PrimaryPort()
		}
	}
	return 0
}

func pickOrCreateAlias(opts AppOptions, cfg *config.Config, absPath string, hasConfig bool) (AliasChoice, error) {
	const (
		newAliasIdx = -1
		manualIdx   = -2
		cancelIdx   = -3
	)

	statusLine := okStyle.Render("✓ Vite/Astro config detected in ") + accentStyle.Render(absPath)
	if !hasConfig {
		statusLine = warnStyle.Render("! No vite.config.* or astro.config.* found directly in ") + accentStyle.Render(absPath)
	}

	for {
		var options []huh.Option[int]
		if cfg != nil {
			for i, e := range cfg.Entries {
				options = append(options, huh.NewOption(fmt.Sprintf("%-28s (%s)", domain.DisplayURL(e.Alias), e.TargetDisplay()), i))
			}
		}
		options = append(options, huh.NewOption("+ Create a new xlocal alias for this project...", newAliasIdx))
		options = append(options, huh.NewOption("Enter a domain name manually (don't modify xlocal.yaml)...", manualIdx))
		options = append(options, huh.NewOption("← Cancel", cancelIdx))

		selected := 0
		if cfg == nil || len(cfg.Entries) == 0 {
			selected = newAliasIdx
		}

		selForm := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[int]().
					Title("Which local domain should be allowed in this project?").
					Options(options...).
					Value(&selected),
			),
		)

		action, err := runScreenForm("xlocal config · Project Setup", "Select Domain", statusLine, selForm)
		if err != nil {
			return AliasChoice{}, err
		}
		if action != screenSubmit || selected == cancelIdx {
			return AliasChoice{Canceled: true}, nil
		}

		switch selected {
		case newAliasIdx:
			env := sys.DetectEnv()
			formRes, err := PromptAlias(nil, env, true)
			if err != nil {
				return AliasChoice{}, err
			}
			if formRes.Canceled {
				continue
			}
			target := cfg
			if target == nil {
				var lErr error
				target, lErr = opts.LoadConfig()
				if lErr != nil {
					return AliasChoice{}, lErr
				}
			}
			target.Set(formRes.Entry)
			if err := target.Save(); err != nil {
				return AliasChoice{}, fmt.Errorf("failed to save config: %w", err)
			}
			if formRes.ApplyNow {
				_ = runInteractive(sys.SelfCommand(target.Path, "start"))
			}
			return AliasChoice{Alias: formRes.Entry.Alias, Port: formRes.Entry.PrimaryPort()}, nil

		case manualIdx:
			var custom string
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().
						Title("Local alias domain").
						Description("Example: anh.go or myapp.test. Submit empty or press Esc to go back.").
						Placeholder("anh.go").
						Value(&custom).
						Validate(emptyOrValidate(domain.ValidateAlias)),
				),
			)
			mAction, mErr := runScreenForm("xlocal config · Project Setup", "Custom Domain", statusLine, form)
			if mErr != nil {
				return AliasChoice{}, mErr
			}
			if mAction == screenCancel {
				return AliasChoice{Canceled: true}, nil
			}
			if mAction == screenBack || strings.TrimSpace(custom) == "" {
				continue
			}
			return AliasChoice{Alias: strings.TrimSpace(custom)}, nil

		default:
			entry := cfg.Entries[selected]
			return AliasChoice{Alias: entry.Alias, Port: entry.PrimaryPort()}, nil
		}
	}
}

func runViteFlow(alias string, port int, initialDir string, skipPathPrompt bool, allowBackToCaller bool) (ViteFlowResult, bool, error) {
	host := domain.Host(alias)
	result := ViteFlowResult{}
	flowTitle := "Vite / Astro Config · " + host

	if initialDir == "" {
		if cwd, err := os.Getwd(); err == nil {
			initialDir = cwd
		} else {
			initialDir = "."
		}
	}

	repoPath := initialDir
	var detected []vitecfg.ConfigFile

	if skipPathPrompt {
		var err error
		detected, err = vitecfg.Detect(repoPath)
		if err != nil {
			return result, false, err
		}
	}

	const (
		stepPath = iota
		stepPickConfig
		stepMode
		stepConfirm
		stepDone
	)

	step := stepPath
	if len(detected) > 0 {
		if len(detected) == 1 {
			step = stepMode
		} else {
			step = stepPickConfig
		}
	}

	chosenIdx := 0
	exactEntry := vitecfg.HostEntryFor(host, false)
	wildcardEntry := vitecfg.HostEntryFor(host, true)
	hostEntry := exactEntry

	for step != stepDone {
		switch step {
		case stepPath:
			val := repoPath
			var found []vitecfg.ConfigFile
			pathForm := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().
						Title("Target repository directory (or config file path)").
						Description("Auto-detects vite.config.* & astro.config.*. Submit empty or press Esc to go back.").
						Placeholder("~/projects/my-app").
						Value(&val).
						Validate(emptyOrValidate(func(input string) error {
							files, err := vitecfg.Detect(input)
							if err != nil {
								return err
							}
							if len(files) == 0 {
								return errors.New("no vite.config.* or astro.config.* found in that path")
							}
							found = files
							return nil
						})),
				),
			)

			body := mutedStyle.Render("Automatically add ") + accentStyle.Render(host) + mutedStyle.Render(" to server.allowedHosts.")
			action, err := runScreenForm(flowTitle, "Step 1 · Target Repository", body, pathForm)
			if err != nil {
				return result, false, err
			}
			if action == screenCancel {
				result.Canceled = true
				return result, false, nil
			}
			if action == screenBack || strings.TrimSpace(val) == "" {
				result.Canceled = true
				return result, allowBackToCaller, nil
			}
			repoPath = strings.TrimSpace(val)
			if len(found) == 0 {
				found, err = vitecfg.Detect(repoPath)
				if err != nil || len(found) == 0 {
					continue
				}
			}
			detected = found
			chosenIdx = 0
			if len(detected) == 1 {
				step = stepMode
			} else {
				step = stepPickConfig
			}

		case stepPickConfig:
			const backIdx = -1
			selectedIdx := chosenIdx
			opts := make([]huh.Option[int], 0, len(detected)+1)
			for i, f := range detected {
				opts = append(opts, huh.NewOption(fmt.Sprintf("%-35s (%s)", f.RelPath, f.Kind), i))
			}
			opts = append(opts, huh.NewOption("← Back", backIdx))

			selForm := huh.NewForm(
				huh.NewGroup(
					huh.NewSelect[int]().
						Title("Multiple Vite/Astro configs found — choose which one to update").
						Options(opts...).
						Value(&selectedIdx),
				),
			)

			action, err := runScreenForm(flowTitle, "Select Config File", "", selForm)
			if err != nil {
				return result, false, err
			}
			if action == screenCancel {
				result.Canceled = true
				return result, false, nil
			}
			if action == screenBack || selectedIdx == backIdx {
				if skipPathPrompt {
					result.Canceled = true
					return result, allowBackToCaller, nil
				}
				step = stepPath
				continue
			}
			chosenIdx = selectedIdx
			step = stepMode

		case stepMode:
			if wildcardEntry == exactEntry {
				hostEntry = exactEntry
				step = stepConfirm
				continue
			}

			chosen := detected[chosenIdx]
			const backVal = "__back__"
			sel := hostEntry
			modeForm := huh.NewForm(
				huh.NewGroup(
					huh.NewSelect[string]().
						Title("Which entry should be added to server.allowedHosts?").
						Options(
							huh.NewOption(fmt.Sprintf("%q  (Exact domain — Recommended)", exactEntry), exactEntry),
							huh.NewOption(fmt.Sprintf("%q  (Wildcard — allows all *%s domains in this repo)", wildcardEntry, wildcardEntry), wildcardEntry),
							huh.NewOption("← Back", backVal),
						).
						Value(&sel),
				),
			)

			body := okStyle.Render(fmt.Sprintf("✓ Detected %s config: %s", chosen.Kind, chosen.Path))
			action, err := runScreenForm(flowTitle, "Allowed Host Scope", body, modeForm)
			if err != nil {
				return result, false, err
			}
			if action == screenCancel {
				result.Canceled = true
				return result, false, nil
			}
			if action == screenBack || sel == backVal {
				if len(detected) > 1 {
					step = stepPickConfig
				} else if !skipPathPrompt {
					step = stepPath
				} else {
					result.Canceled = true
					return result, allowBackToCaller, nil
				}
				continue
			}
			hostEntry = sel
			step = stepConfirm

		case stepConfirm:
			chosen := detected[chosenIdx]
			plan, err := vitecfg.PlanFile(chosen.Path, hostEntry)
			if err != nil {
				return result, false, err
			}

			result.FilePath = chosen.Path
			result.HostEntry = hostEntry

			if plan.AlreadyAllowed {
				result.AlreadyAllowed = true
				result.Message = fmt.Sprintf("✓ %s already allows %q (%s)", chosen.RelPath, hostEntry, plan.Reason)
				_, _ = runScreenNotice(flowTitle, "Already Configured", okStyle.Render(result.Message))
				return result, false, nil
			}

			previewBody := accentStyle.Render("Preview: "+chosen.Path) + "\n\n" +
				colorizeDiff(vitecfg.FormatPreview(plan.OldContent, plan.NewContent))

			choice := "apply"
			confirmForm := huh.NewForm(
				huh.NewGroup(
					huh.NewSelect[string]().
						Title(fmt.Sprintf("Write this update to %s?", chosen.RelPath)).
						Options(
							huh.NewOption("Yes, update config", "apply"),
							huh.NewOption("← Back", "back"),
							huh.NewOption("Cancel without modifying file", "cancel"),
						).
						Value(&choice),
				),
			)

			action, err := runScreenForm(flowTitle, "Confirm Diff", previewBody, confirmForm)
			if err != nil {
				return result, false, err
			}
			if action == screenCancel || choice == "cancel" {
				result.Canceled = true
				return result, false, nil
			}
			if action == screenBack || choice == "back" {
				if wildcardEntry != exactEntry {
					step = stepMode
				} else if len(detected) > 1 {
					step = stepPickConfig
				} else if !skipPathPrompt {
					step = stepPath
				} else {
					result.Canceled = true
					return result, allowBackToCaller, nil
				}
				continue
			}

			if err := vitecfg.ApplyResult(plan); err != nil {
				return result, false, fmt.Errorf("failed to write %s: %w", chosen.Path, err)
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
			_, _ = runScreenNotice(flowTitle, "Config Updated", okStyle.Render(result.Message))
			step = stepDone
		}
	}

	return result, false, nil
}

// maybeOfferViteConfig asks the user in full-screen mode if they want to configure
// Vite/Astro allowedHosts right after adding an alias.
func maybeOfferViteConfig(alias string, port int) (string, bool) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	cwdConfigs, _ := vitecfg.Detect(cwd)

	desc := "Adds your domain to server.allowedHosts so Vite/Astro won't block requests."
	defaultChoice := "skip"
	if len(cwdConfigs) > 0 {
		defaultChoice = "yes"
		desc = fmt.Sprintf("Detected %s in current directory! Adds %s to server.allowedHosts.",
			cwdConfigs[0].RelPath, domain.Host(alias))
	}

	choice := defaultChoice
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title(fmt.Sprintf("Update a Vite / Astro repo config for %s?", domain.Host(alias))).
				Description(desc).
				Options(
					huh.NewOption("Yes, update Vite/Astro config", "yes"),
					huh.NewOption("Skip for now", "skip"),
				).
				Value(&choice),
		),
	)

	action, err := runScreenForm("Vite / Astro Integration", "Optional Step", "", form)
	if err != nil || action != screenSubmit || choice != "yes" {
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
