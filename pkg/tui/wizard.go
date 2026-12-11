package tui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/chasoft/xlocal/pkg/config"
	"github.com/chasoft/xlocal/pkg/domain"
	"github.com/chasoft/xlocal/pkg/service"
	"github.com/chasoft/xlocal/pkg/sys"
)

// RunSetupWizard guides the user step-by-step from zero to a verified HTTPS local dev domain.
// Every step is a full-screen screen. Esc (or an explicit Back choice) returns to the previous
// step; Ctrl+C cancels the wizard. Returns (openDashboard, error).
func RunSetupWizard(opts AppOptions) (bool, error) {
	env := sys.DetectEnv()
	cfg, err := opts.LoadConfig()
	if err != nil {
		return false, err
	}

	const (
		stepPerms = iota
		stepAliases
		stepProxy
		stepAuto
		stepFinish
	)

	step := stepPerms
	startProxy := false

	for {
		switch step {
		case stepPerms:
			action, err := wizardPerms(env, cfg.Path)
			if err != nil {
				return false, err
			}
			if action != screenSubmit {
				return false, nil
			}
			step = stepAliases

		case stepAliases:
			action, err := wizardAliases(cfg, env)
			if err != nil {
				return false, err
			}
			switch action {
			case screenSubmit:
				step = stepProxy
			case screenBack:
				step = stepPerms
			case screenCancel:
				return false, nil
			}

		case stepProxy:
			started, action, err := wizardProxy(cfg, env)
			if err != nil {
				return false, err
			}
			switch action {
			case screenSubmit:
				startProxy = started
				step = stepAuto
			case screenBack:
				step = stepAliases
			case screenCancel:
				return false, nil
			}

		case stepAuto:
			action, err := wizardAutostart(opts, env, startProxy)
			if err != nil {
				return false, err
			}
			switch action {
			case screenSubmit:
				step = stepFinish
			case screenBack:
				step = stepProxy
			case screenCancel:
				return false, nil
			}

		case stepFinish:
			openDash, action, err := wizardFinish(cfg)
			if err != nil {
				return false, err
			}
			switch action {
			case screenSubmit:
				return openDash, nil
			case screenBack:
				step = stepAuto
			case screenCancel:
				return false, nil
			}
		}
	}
}

func wizardPerms(env sys.EnvInfo, configPath string) (screenResult, error) {
	for {
		needsGrant := false
		if sys.NeedsSetcap(env) {
			ok, _, _ := sys.HasBindCapability(env.ExecutablePath)
			needsGrant = !ok
		}

		choice := "continue"
		opts := make([]huh.Option[string], 0, 3)
		if needsGrant {
			choice = "grant"
			opts = append(opts, huh.NewOption("Grant permission to bind ports 80/443 (sudo setcap)", "grant"))
		}
		opts = append(opts,
			huh.NewOption("Continue", "continue"),
			huh.NewOption("Cancel setup", "cancel"),
		)

		form := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("System permissions & ports 80/443").
					Options(opts...).
					Value(&choice),
			),
		)

		action, err := runScreenForm("Guided Setup", "Step 1/5 · Permissions", wizardIntro(env, configPath), form)
		if err != nil {
			return screenCancel, err
		}
		if action != screenSubmit || choice == "cancel" {
			return screenCancel, nil
		}
		if choice != "grant" {
			return screenSubmit, nil
		}

		runErr := runInteractive(sys.SetcapCommand(env.ExecutablePath))
		verified, _, _ := sys.HasBindCapability(env.ExecutablePath)
		var body string
		switch {
		case runErr != nil:
			body = failStyle.Render("✗ setcap failed: " + runErr.Error())
		case verified:
			body = okStyle.Render("✓ Granted cap_net_bind_service. xlocal can bind ports 80 and 443.")
		default:
			body = warnStyle.Render("! setcap finished, but the capability was not detected. You can continue and fix this later with `xlocal doctor`.")
		}
		notice, nErr := runScreenNotice("Guided Setup", "Step 1/5 · Permissions", body)
		if nErr != nil {
			return screenCancel, nErr
		}
		if notice == screenCancel {
			return screenCancel, nil
		}
		if notice == screenBack || runErr != nil {
			continue
		}
		return screenSubmit, nil
	}
}

func wizardAliases(cfg *config.Config, env sys.EnvInfo) (screenResult, error) {
	for {
		body := aliasListBody(cfg)
		choice := "continue"
		options := make([]huh.Option[string], 0, 4)
		if len(cfg.Entries) == 0 {
			choice = "add"
			options = append(options, huh.NewOption("Add your first local alias", "add"))
			options = append(options, huh.NewOption("Continue without an alias", "continue"))
		} else {
			options = append(options, huh.NewOption("Continue", "continue"))
			options = append(options, huh.NewOption("Add another alias", "add"))
		}
		options = append(options,
			huh.NewOption("← Back", "back"),
			huh.NewOption("Cancel setup", "cancel"),
		)

		form := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("Configure a local domain alias").
					Options(options...).
					Value(&choice),
			),
		)

		action, err := runScreenForm("Guided Setup", "Step 2/5 · Aliases", body, form)
		if err != nil {
			return screenCancel, err
		}
		if action == screenCancel || choice == "cancel" {
			return screenCancel, nil
		}
		if action == screenBack || choice == "back" {
			return screenBack, nil
		}
		if choice == "continue" {
			return screenSubmit, nil
		}

		for {
			res, err := PromptAlias(nil, env, false)
			if err != nil {
				return screenCancel, err
			}
			if res.Canceled {
				break
			}
			updated := cfg.Set(res.Entry)
			if err := cfg.Save(); err != nil {
				return screenCancel, fmt.Errorf("failed to save config: %w", err)
			}
			verb := "Added"
			if updated {
				verb = "Updated"
			}
			saved := okStyle.Render(fmt.Sprintf("✓ %s %s → %s", verb, domain.DisplayURL(res.Entry.Alias), res.Entry.TargetDisplay()))
			if _, nErr := runScreenNotice("Guided Setup", "Alias saved", saved); nErr != nil {
				return screenCancel, nErr
			}

			if viteMsg, viteErr := maybeOfferViteConfig(res.Entry.Alias, res.Entry.PrimaryPort()); viteMsg != "" && viteErr {
				_, _ = runScreenNotice("Guided Setup", "Vite / Astro", warnStyle.Render("! "+viteMsg))
			}

			more := "continue"
			moreForm := huh.NewForm(
				huh.NewGroup(
					huh.NewSelect[string]().
						Title("Add another alias?").
						Options(
							huh.NewOption("No, continue", "continue"),
							huh.NewOption("Yes, add another", "add"),
							huh.NewOption("← Back to alias list", "back"),
						).
						Value(&more),
				),
			)
			mAction, mErr := runScreenForm("Guided Setup", "Step 2/5 · Aliases", aliasListBody(cfg), moreForm)
			if mErr != nil {
				return screenCancel, mErr
			}
			if mAction == screenCancel {
				return screenCancel, nil
			}
			if mAction == screenBack || more == "back" || more != "add" {
				break
			}
		}
	}
}

func wizardProxy(cfg *config.Config, env sys.EnvInfo) (bool, screenResult, error) {
	choice := "start"
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Apply /etc/hosts and start the xlocal HTTPS proxy now?").
				Description("May prompt for sudo once to update /etc/hosts and install the local Root CA.").
				Options(
					huh.NewOption("Yes, start proxy", "start"),
					huh.NewOption("Skip for now", "skip"),
					huh.NewOption("← Back", "back"),
					huh.NewOption("Cancel setup", "cancel"),
				).
				Value(&choice),
		),
	)

	action, err := runScreenForm("Guided Setup", "Step 3/5 · Start proxy", aliasListBody(cfg), form)
	if err != nil {
		return false, screenCancel, err
	}
	if action == screenCancel || choice == "cancel" {
		return false, screenCancel, nil
	}
	if action == screenBack || choice == "back" {
		return false, screenBack, nil
	}
	if choice == "skip" {
		return false, screenSubmit, nil
	}

	var lines []string
	if runErr := runInteractive(sys.SelfCommand(cfg.Path, "start")); runErr != nil {
		lines = append(lines, failStyle.Render("✗ Failed to start proxy: "+runErr.Error()))
		lines = append(lines, mutedStyle.Render("Run `xlocal doctor` to diagnose and fix issues."))
	} else {
		lines = append(lines, okStyle.Render("✓ Proxy started and /etc/hosts updated."))
		if env.IsWSL && sys.RootCertExists(cfg.CaddyStatePath()) {
			if install := confirmChoice(
				"Guided Setup",
				"Step 3/5 · Windows trust",
				"WSL detected: install the xlocal Root CA into the Windows trust store?",
				"Yes, install cert",
				"Skip",
			); install {
				if err := runInteractive(sys.SelfCommand(cfg.Path, "debug", "cert", "--install")); err != nil {
					lines = append(lines, warnStyle.Render("! Windows cert install failed: "+err.Error()))
				} else {
					lines = append(lines, okStyle.Render("✓ Installed xlocal Root CA in Windows."))
				}
			}
		}
		if len(cfg.Entries) > 0 {
			time.Sleep(400 * time.Millisecond)
			lines = append(lines, probeLine(cfg))
		}
	}

	notice, nErr := runScreenNotice("Guided Setup", "Step 3/5 · Start proxy", strings.Join(lines, "\n"))
	if nErr != nil {
		return true, screenCancel, nErr
	}
	if notice == screenCancel {
		return true, screenCancel, nil
	}
	if notice == screenBack {
		return true, screenBack, nil
	}
	return true, screenSubmit, nil
}

func wizardAutostart(opts AppOptions, env sys.EnvInfo, startProxy bool) (screenResult, error) {
	info := service.Status()
	switch {
	case !info.Supported:
		notice, err := runScreenNotice("Guided Setup", "Step 4/5 · Auto-start",
			mutedStyle.Render("Auto-start skipped ("+info.Reason+")."))
		if err != nil {
			return screenCancel, err
		}
		if notice == screenSubmit {
			return screenSubmit, nil
		}
		return notice, nil
	case info.Installed && info.Enabled:
		notice, err := runScreenNotice("Guided Setup", "Step 4/5 · Auto-start",
			okStyle.Render(fmt.Sprintf("✓ Auto-start already enabled via %s (%s).", info.Manager, info.UnitPath)))
		if err != nil {
			return screenCancel, err
		}
		if notice == screenSubmit {
			return screenSubmit, nil
		}
		return notice, nil
	}

	choice := "enable"
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title(fmt.Sprintf("Start xlocal automatically after reboot using %s?", info.Manager)).
				Description("Avoids running `xlocal start` manually after a restart.").
				Options(
					huh.NewOption("Yes, enable auto-start", "enable"),
					huh.NewOption("No, I'll start it manually", "skip"),
					huh.NewOption("← Back", "back"),
					huh.NewOption("Cancel setup", "cancel"),
				).
				Value(&choice),
		),
	)
	action, err := runScreenForm("Guided Setup", "Step 4/5 · Auto-start", "", form)
	if err != nil {
		return screenCancel, err
	}
	if action == screenCancel || choice == "cancel" {
		return screenCancel, nil
	}
	if action == screenBack || choice == "back" {
		return screenBack, nil
	}
	if choice == "enable" {
		if err := service.Install(service.Options{
			ExecutablePath: env.ExecutablePath,
			ConfigFile:     opts.ConfigFile,
			StartNow:       startProxy,
		}); err != nil {
			_, _ = runScreenNotice("Guided Setup", "Step 4/5 · Auto-start",
				warnStyle.Render("! Could not enable auto-start: "+err.Error()))
		} else {
			_, _ = runScreenNotice("Guided Setup", "Step 4/5 · Auto-start",
				okStyle.Render(fmt.Sprintf("✓ Enabled %s auto-start.", info.Manager)))
		}
	}
	return screenSubmit, nil
}

func wizardFinish(cfg *config.Config) (bool, screenResult, error) {
	choice := "dash"
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Open the interactive xlocal dashboard?").
				Options(
					huh.NewOption("Open dashboard", "dash"),
					huh.NewOption("Exit to shell", "exit"),
					huh.NewOption("← Back", "back"),
				).
				Value(&choice),
		),
	)
	action, err := runScreenForm("Guided Setup", "Step 5/5 · All set", wizardTips(cfg), form)
	if err != nil {
		return false, screenCancel, err
	}
	if action == screenCancel {
		return false, screenCancel, nil
	}
	if action == screenBack || choice == "back" {
		return false, screenBack, nil
	}
	return choice == "dash", screenSubmit, nil
}

func confirmChoice(title, subtitle, question, yes, no string) bool {
	choice := "no"
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title(question).
				Options(
					huh.NewOption(yes, "yes"),
					huh.NewOption(no, "no"),
				).
				Value(&choice),
		),
	)
	action, err := runScreenForm(title, subtitle, "", form)
	return err == nil && action == screenSubmit && choice == "yes"
}

func wizardIntro(env sys.EnvInfo, configPath string) string {
	osDesc := fmt.Sprintf("%s/%s", env.OS, env.Arch)
	if env.IsWSL {
		osDesc += " (WSL)"
	}
	var lines []string
	lines = append(lines, stepHeaderStyle.Render("Pretty local HTTPS domains, one step at a time."))
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("%s %s", mutedStyle.Render("System:"), osDesc))
	lines = append(lines, fmt.Sprintf("%s %s", mutedStyle.Render("Binary:"), env.ExecutablePath))
	lines = append(lines, fmt.Sprintf("%s %s", mutedStyle.Render("Config:"), configPath))
	lines = append(lines, "")
	lines = append(lines, permsStatusLines(env)...)
	return strings.Join(lines, "\n")
}

func permsStatusLines(env sys.EnvInfo) []string {
	var lines []string
	if sys.NeedsSetcap(env) {
		ok, _, capErr := sys.HasBindCapability(env.ExecutablePath)
		switch {
		case ok:
			lines = append(lines, okStyle.Render("✓ Linux cap_net_bind_service is already granted."))
		case capErr != nil:
			lines = append(lines, warnStyle.Render("! Could not check capabilities: "+capErr.Error()))
		default:
			lines = append(lines, warnStyle.Render("! Linux blocks non-root binaries from binding ports 80 and 443."))
			lines = append(lines, mutedStyle.Render("  "+sys.SetcapCommandString(env.ExecutablePath)))
		}
	} else {
		lines = append(lines, okStyle.Render(fmt.Sprintf("✓ Port 80/443 binding needs no setcap on %s.", env.OS)))
	}

	conflicts := sys.CheckPrivilegedPorts(0)
	if len(conflicts) == 0 {
		lines = append(lines, okStyle.Render("✓ Ports 80 and 443 look clear."))
		return lines
	}
	var parts []string
	for _, c := range conflicts {
		proc := c.Process
		if proc == "" {
			proc = "another process"
		}
		if c.PID > 0 {
			parts = append(parts, fmt.Sprintf("port %d held by %s (pid %d)", c.Port, proc, c.PID))
		} else {
			parts = append(parts, fmt.Sprintf("port %d held by %s", c.Port, proc))
		}
	}
	lines = append(lines, warnStyle.Render("! Port conflict: "+strings.Join(parts, ", ")))
	lines = append(lines, mutedStyle.Render("  Stop nginx, apache, or another caddy before starting xlocal."))
	return lines
}

func aliasListBody(cfg *config.Config) string {
	if cfg == nil || len(cfg.Entries) == 0 {
		return mutedStyle.Render("No aliases yet. Add one to get a pretty HTTPS domain.")
	}
	lines := []string{okStyle.Render(fmt.Sprintf("%d alias(es) configured:", len(cfg.Entries)))}
	for _, e := range cfg.Entries {
		lines = append(lines, fmt.Sprintf("  %s  →  %s", accentStyle.Render(domain.DisplayURL(e.Alias)), e.TargetDisplay()))
	}
	return strings.Join(lines, "\n")
}

func probeLine(cfg *config.Config) string {
	first := cfg.Entries[0]
	probe := sys.ProbeAlias(first.Alias, cfg.CaddyStatePath(), 2*time.Second)
	switch {
	case probe.Reachable:
		return okStyle.Render(fmt.Sprintf("✓ Verified %s (DNS: %s, HTTP %d, %dms)",
			probe.URL, strings.Join(probe.ResolvedIPs, ","), probe.HTTPStatus, probe.Latency.Milliseconds()))
	case probe.DNSResolved && !sys.IsPortOpen(first.PrimaryPort(), 200*time.Millisecond):
		return okStyle.Render(fmt.Sprintf("✓ DNS resolved %s → %s (start your dev server on port %d).",
			probe.Host, strings.Join(probe.ResolvedIPs, ","), first.PrimaryPort()))
	case probe.DNSResolved:
		return warnStyle.Render(fmt.Sprintf("! DNS resolved %s, but the probe got: %s", probe.Host, probe.Error))
	default:
		return warnStyle.Render("! Verification probe: " + probe.Error)
	}
}

func wizardTips(cfg *config.Config) string {
	return strings.Join([]string{
		accentStyle.Render("Good to know"),
		"  • Vite / Astro: if you see \"Blocked request. This host is not allowed\",",
		"    add your alias to server.allowedHosts and restart the dev server.",
		"  • Chrome: if /etc/hosts is set but Chrome still shows NXDOMAIN,",
		"    disable \"Use secure DNS\" in chrome://settings/security.",
		"  • Firefox: set security.enterprise_roots.enabled = true in about:config,",
		"    or import " + mutedStyle.Render(sys.RootCertPath(cfg.CaddyStatePath())),
		"  • Run `xlocal doctor` anytime to diagnose and auto-fix issues.",
		"",
		mutedStyle.Render("Esc goes back a step. Ctrl+C cancels setup."),
	}, "\n")
}

func runInteractive(cmd *exec.Cmd) error {
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
