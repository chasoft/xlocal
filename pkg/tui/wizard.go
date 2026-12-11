package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/peterldowns/localias/pkg/domain"
	"github.com/peterldowns/localias/pkg/service"
	"github.com/peterldowns/localias/pkg/sys"
)

// RunSetupWizard guides the user step-by-step from zero to a verified HTTPS local dev domain.
// Returns (openDashboard, error).
func RunSetupWizard(opts AppOptions) (bool, error) {
	env := sys.DetectEnv()
	cfg, err := opts.LoadConfig()
	if err != nil {
		return false, err
	}

	printWizardHeader(env, cfg.Path)

	// ── Step 1: Privileged ports (80/443) ────────────────────────────────────
	fmt.Println(stepHeaderStyle.Render("Step 1/5 · System permissions & ports 80/443"))
	if sys.NeedsSetcap(env) {
		ok, _, capErr := sys.HasBindCapability(env.ExecutablePath)
		if ok {
			fmt.Println(okStyle.Render("  ✓ Linux cap_net_bind_service is already granted on this binary."))
		} else {
			if capErr != nil {
				fmt.Println(warnStyle.Render("  ! Could not check capabilities: " + capErr.Error()))
			} else {
				fmt.Println(warnStyle.Render("  ! Linux blocks non-root binaries from binding ports 80 & 443."))
			}
			fmt.Println(mutedStyle.Render("    Command: " + sys.SetcapCommandString(env.ExecutablePath)))
			fmt.Println(mutedStyle.Render("    (Tip: re-run this after overwriting/upgrading the localias binary.)"))

			grantCap := true
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewConfirm().
						Title("Grant localias permission to bind ports 80/443 now? (uses sudo setcap)").
						Affirmative("Yes, run sudo setcap").
						Negative("Skip for now").
						Value(&grantCap),
				),
			).WithTheme(formTheme())

			if err := form.Run(); err != nil {
				if errors.Is(err, huh.ErrUserAborted) {
					return false, nil
				}
				return false, err
			}
			if grantCap {
				if runErr := runInteractive(sys.SetcapCommand(env.ExecutablePath)); runErr != nil {
					fmt.Println(failStyle.Render("  ✗ setcap failed: " + runErr.Error()))
				} else if verified, _, _ := sys.HasBindCapability(env.ExecutablePath); verified {
					fmt.Println(okStyle.Render("  ✓ Granted cap_net_bind_service!"))
				}
			}
		}
	} else {
		fmt.Println(okStyle.Render(fmt.Sprintf("  ✓ Port 80/443 binding requires no setcap on %s.", env.OS)))
	}

	conflicts := sys.CheckPrivilegedPorts(0)
	if len(conflicts) > 0 {
		var lines []string
		for _, c := range conflicts {
			proc := c.Process
			if proc == "" {
				proc = "another process"
			}
			if c.PID > 0 {
				lines = append(lines, fmt.Sprintf("port %d held by %s (pid %d)", c.Port, proc, c.PID))
			} else {
				lines = append(lines, fmt.Sprintf("port %d held by %s", c.Port, proc))
			}
		}
		fmt.Println(warnStyle.Render("  ! Port conflict detected: " + strings.Join(lines, ", ")))
		fmt.Println(mutedStyle.Render("    If localias is not already running, stop nginx/apache/caddy before starting localias."))
	} else {
		fmt.Println(okStyle.Render("  ✓ Ports 80 & 443 look clear."))
	}

	// ── Step 2: Configure aliases ────────────────────────────────────────────
	fmt.Println(stepHeaderStyle.Render("Step 2/5 · Configure local domain alias"))
	wantAdd := len(cfg.Entries) == 0
	if len(cfg.Entries) > 0 {
		fmt.Println(okStyle.Render(fmt.Sprintf("  ✓ Found %d existing alias(es):", len(cfg.Entries))))
		for _, e := range cfg.Entries {
			fmt.Printf("      %s  →  %s\n", accentStyle.Render(domain.DisplayURL(e.Alias)), e.TargetDisplay())
		}
		askAdd := huh.NewForm(
			huh.NewGroup(
				huh.NewConfirm().
					Title("Add another alias right now?").
					Affirmative("Yes, add one").
					Negative("Keep existing aliases").
					Value(&wantAdd),
			),
		).WithTheme(formTheme())
		if err := askAdd.Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				return false, nil
			}
			return false, err
		}
	}

	for wantAdd {
		res, err := PromptAlias(nil, env, false)
		if err != nil {
			return false, err
		}
		if res.Canceled {
			break
		}
		updated := cfg.Set(res.Entry)
		if err := cfg.Save(); err != nil {
			return false, fmt.Errorf("failed to save config: %w", err)
		}
		verb := "Added"
		if updated {
			verb = "Updated"
		}
		fmt.Println(okStyle.Render(fmt.Sprintf("  ✓ %s %s → %s", verb, domain.DisplayURL(res.Entry.Alias), res.Entry.TargetDisplay())))

		// Offer to automatically update Vite / Astro allowedHosts for the newly added alias
		if viteMsg, viteErr := maybeOfferViteConfig(res.Entry.Alias, res.Entry.PrimaryPort()); viteMsg != "" {
			if viteErr {
				fmt.Println(warnStyle.Render("  ! " + viteMsg))
			}
		}

		wantAdd = false
		moreForm := huh.NewForm(
			huh.NewGroup(
				huh.NewConfirm().
					Title("Add another alias?").
					Affirmative("Yes").
					Negative("No, continue to start proxy").
					Value(&wantAdd),
			),
		).WithTheme(formTheme())
		if err := moreForm.Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				break
			}
			return false, err
		}
	}

	// ── Step 3: Sync /etc/hosts, install CA & start proxy ────────────────────
	fmt.Println(stepHeaderStyle.Render("Step 3/5 · Sync /etc/hosts, trust local CA & start proxy"))
	startProxy := true
	startForm := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title("Apply /etc/hosts and start the localias HTTPS proxy now?").
				Description("May prompt for sudo once to update /etc/hosts and install Caddy's Localias Root CA.").
				Affirmative("Yes, start proxy").
				Negative("Skip for now").
				Value(&startProxy),
		),
	).WithTheme(formTheme())

	if err := startForm.Run(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return false, nil
		}
		return false, err
	}

	if startProxy {
		if runErr := runInteractive(sys.SelfCommand(cfg.Path, "start")); runErr != nil {
			fmt.Println(failStyle.Render("  ✗ Failed to start proxy: " + runErr.Error()))
			fmt.Println(mutedStyle.Render("    Run `localias doctor` to diagnose and fix issues."))
		} else {
			fmt.Println(okStyle.Render("  ✓ Proxy started and /etc/hosts updated!"))

			if env.IsWSL && sys.RootCertExists(cfg.CaddyStatePath()) {
				installWSL := true
				wslForm := huh.NewForm(
					huh.NewGroup(
						huh.NewConfirm().
							Title("WSL detected: install Localias Root CA into Windows trust store?").
							Description("Lets Chrome/Edge on Windows trust your local HTTPS domains without warnings.").
							Affirmative("Yes, install cert").
							Negative("Skip").
							Value(&installWSL),
					),
				).WithTheme(formTheme())
				if wErr := wslForm.Run(); wErr == nil && installWSL {
					if err := runInteractive(sys.SelfCommand(cfg.Path, "debug", "cert", "--install")); err != nil {
						fmt.Println(warnStyle.Render("  ! Windows cert install failed: " + err.Error()))
					} else {
						fmt.Println(okStyle.Render("  ✓ Installed Localias Root CA in Windows!"))
					}
				}
			}

			// Live verification probe on the first alias
			if len(cfg.Entries) > 0 {
				time.Sleep(400 * time.Millisecond)
				first := cfg.Entries[0]
				probe := sys.ProbeAlias(first.Alias, cfg.CaddyStatePath(), 2*time.Second)
				switch {
				case probe.Reachable:
					fmt.Println(okStyle.Render(fmt.Sprintf("  ✓ Verified %s (DNS: %s, HTTP %d, %dms)",
						probe.URL, strings.Join(probe.ResolvedIPs, ","), probe.HTTPStatus, probe.Latency.Milliseconds())))
				case probe.DNSResolved && !sys.IsPortOpen(first.PrimaryPort(), 200*time.Millisecond):
					fmt.Println(okStyle.Render(fmt.Sprintf("  ✓ DNS resolved %s → %s (proxy is ready; start your dev server on port %d).",
						probe.Host, strings.Join(probe.ResolvedIPs, ","), first.PrimaryPort())))
				case probe.DNSResolved:
					fmt.Println(warnStyle.Render(fmt.Sprintf("  ! DNS resolved %s, but probe got: %s", probe.Host, probe.Error)))
				default:
					fmt.Println(warnStyle.Render("  ! Verification probe warning: " + probe.Error))
				}
			}
		}
	}

	// ── Step 4: Auto-start on reboot ─────────────────────────────────────────
	fmt.Println(stepHeaderStyle.Render("Step 4/5 · Auto-start on login / reboot"))
	svcInfo := service.Status()
	switch {
	case !svcInfo.Supported:
		fmt.Println(mutedStyle.Render("  · Auto-start skipped (" + svcInfo.Reason + ")."))
	case svcInfo.Installed && svcInfo.Enabled:
		fmt.Println(okStyle.Render(fmt.Sprintf("  ✓ Auto-start already enabled via %s (%s).", svcInfo.Manager, svcInfo.UnitPath)))
	default:
		enableAuto := true
		autoForm := huh.NewForm(
			huh.NewGroup(
				huh.NewConfirm().
					Title(fmt.Sprintf("Start localias automatically after reboot using %s?", svcInfo.Manager)).
					Description("Avoids having to run `localias start` manually after restarting your machine.").
					Affirmative("Yes, enable auto-start").
					Negative("No, I'll start manually").
					Value(&enableAuto),
			),
		).WithTheme(formTheme())

		if err := autoForm.Run(); err != nil && !errors.Is(err, huh.ErrUserAborted) {
			return false, err
		}
		if enableAuto {
			if err := service.Install(service.Options{
				ExecutablePath: env.ExecutablePath,
				ConfigFile:     opts.ConfigFile,
				StartNow:       startProxy,
			}); err != nil {
				fmt.Println(warnStyle.Render("  ! Could not enable auto-start: " + err.Error()))
			} else {
				fmt.Println(okStyle.Render(fmt.Sprintf("  ✓ Enabled %s auto-start service!", svcInfo.Manager)))
			}
		}
	}

	// ── Step 5: Summary & Browser / Framework Tips ───────────────────────────
	fmt.Println(stepHeaderStyle.Render("Step 5/5 · All set!"))
	printQuickTips(cfg)

	openDash := true
	doneForm := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title("Open the interactive localias dashboard?").
				Affirmative("Open Dashboard").
				Negative("Exit to shell").
				Value(&openDash),
		),
	).WithTheme(formTheme())

	if err := doneForm.Run(); err != nil {
		return false, nil
	}
	return openDash, nil
}

func printWizardHeader(env sys.EnvInfo, configPath string) {
	osDesc := fmt.Sprintf("%s/%s", env.OS, env.Arch)
	if env.IsWSL {
		osDesc += " (WSL)"
	}
	content := strings.Join([]string{
		titleStyle.Render("localias · Guided All-in-One Setup"),
		mutedStyle.Render("Pretty local HTTPS domains without ports — zero guesswork."),
		"",
		fmt.Sprintf("%s %s", mutedStyle.Render("System:"), osDesc),
		fmt.Sprintf("%s %s", mutedStyle.Render("Binary:"), env.ExecutablePath),
		fmt.Sprintf("%s %s", mutedStyle.Render("Config:"), configPath),
	}, "\n")
	fmt.Println()
	fmt.Println(calloutStyle.Render(content))
}

func printQuickTips(cfg interface{ CaddyStatePath() string }) {
	var lines []string
	lines = append(lines,
		accentStyle.Render("Good to know:"),
		"  • Vite / Astro: if you see \"Blocked request. This host is not allowed\",",
		"    add your alias to `server: { allowedHosts: [...] }` and restart the dev server.",
		"  • Chrome: if `/etc/hosts` is set but Chrome still shows NXDOMAIN,",
		"    disable \"Use secure DNS\" in `chrome://settings/security`.",
		"  • Firefox: enable `security.enterprise_roots.enabled = true` in `about:config`",
		"    or import root CA: "+mutedStyle.Render(sys.RootCertPath(cfg.CaddyStatePath())),
		"  • Run `localias doctor` anytime to diagnose and auto-fix issues.",
	)
	fmt.Println()
	fmt.Println(calloutStyle.Render(strings.Join(lines, "\n")))
	fmt.Println()
}

func runInteractive(cmd *exec.Cmd) error {
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
