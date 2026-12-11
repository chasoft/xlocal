package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"

	"github.com/chasoft/xlocal/pkg/config"
	"github.com/chasoft/xlocal/pkg/domain"
	"github.com/chasoft/xlocal/pkg/prefs"
	"github.com/chasoft/xlocal/pkg/sys"
)

const (
	manualPortSentinel = -1
	backSentinel       = -2
	customSuffixKey    = "__custom__"
	backSuffixKey      = "__back__"
)

// AliasFormResult captures the user's guided alias configuration.
type AliasFormResult struct {
	Entry      config.Entry
	ApplyNow   bool
	Canceled   bool
	OldAlias   string
	WasEditing bool
}

// PromptAlias guides the user through adding or editing a local alias in full-screen mode.
// Supports Esc, explicit Back menu options, and submitting an empty text input to go back/cancel.
func PromptAlias(existing *config.Entry, env sys.EnvInfo, askApply bool) (AliasFormResult, error) {
	result := AliasFormResult{
		WasEditing: existing != nil,
	}
	if existing != nil {
		result.OldAlias = existing.Alias
	}

	flowTitle := "Add Local Alias"
	if existing != nil {
		flowTitle = "Edit Local Alias · " + domain.DisplayURL(existing.Alias)
	}

	devPorts := sys.DevPorts()
	hasPortPicker := existing == nil && len(devPorts) > 0

	port := 0
	portStr := ""
	if existing != nil {
		port = existing.PrimaryPort()
		portStr = strconv.Itoa(port)
	}

	chosenSuffix := prefs.EffectiveDefaultSuffix(nil)
	nameInput := ""
	defaultSecure := true
	if existing != nil {
		scheme, host, err := domain.Parse(existing.Alias)
		if err == nil {
			defaultSecure = scheme != "http"
			if scheme == "http" {
				nameInput = "http://" + host
			} else {
				nameInput = host
			}
		} else {
			nameInput = existing.Alias
		}
		chosenSuffix = customSuffixKey
	}

	var extraRoutes []config.PathRoute
	if existing != nil && existing.IsMultiRoute() {
		for _, r := range existing.Routes {
			if config.NormalizeRoutePath(r.Path) != "/" {
				extraRoutes = append(extraRoutes, r)
			}
		}
	}

	const (
		stepPortPick = iota
		stepPortInput
		stepSuffix
		stepName
		stepWarn
		stepRoutes
		stepApply
		stepDone
	)

	step := stepPortInput
	if hasPortPicker {
		step = stepPortPick
	}
	cameFromPortPicker := false
	aliasStr := ""
	var pendingWarn domain.Assessment

	for step != stepDone {
		switch step {
		case stepPortPick:
			selectedPort := devPorts[0].Port
			options := make([]huh.Option[int], 0, len(devPorts)+2)
			for _, p := range devPorts {
				label := fmt.Sprintf("Port %d", p.Port)
				if p.Process != "" {
					label = fmt.Sprintf("Port %-5d  (%s, pid %d)", p.Port, p.Process, p.PID)
				}
				options = append(options, huh.NewOption(label, p.Port))
			}
			options = append(options, huh.NewOption("Enter a port number manually...", manualPortSentinel))
			options = append(options, huh.NewOption("← Cancel / Back", backSentinel))

			form := huh.NewForm(
				huh.NewGroup(
					huh.NewSelect[int]().
						Title("Which local dev server port should this alias point to?").
						Description("Detected running local servers below, or enter a port manually.").
						Options(options...).
						Value(&selectedPort),
				),
			)

			action, err := runScreenForm(flowTitle, "Step 1 · Target Port", "", form)
			if err != nil {
				return result, err
			}
			if action == screenCancel || action == screenBack || selectedPort == backSentinel {
				result.Canceled = true
				return result, nil
			}
			if selectedPort == manualPortSentinel {
				cameFromPortPicker = true
				step = stepPortInput
			} else {
				port = selectedPort
				portStr = strconv.Itoa(port)
				cameFromPortPicker = true
				step = stepSuffix
			}

		case stepPortInput:
			val := portStr
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().
						Title("Local target port").
						Description("Port your dev server listens on (e.g. 5173, 3000). Submit empty or press Esc to go back.").
						Placeholder("5173").
						Value(&val).
						Validate(emptyOrValidate(validatePortString)),
				),
			)

			action, err := runScreenForm(flowTitle, "Step 1 · Target Port", "", form)
			if err != nil {
				return result, err
			}
			if action == screenCancel {
				result.Canceled = true
				return result, nil
			}
			if action == screenBack || strings.TrimSpace(val) == "" {
				if hasPortPicker && cameFromPortPicker {
					step = stepPortPick
					continue
				}
				result.Canceled = true
				return result, nil
			}
			p, err := strconv.Atoi(strings.TrimSpace(val))
			if err != nil {
				continue
			}
			port = p
			portStr = strings.TrimSpace(val)
			if existing != nil {
				step = stepName
			} else {
				step = stepSuffix
			}

		case stepSuffix:
			recs := domain.RecommendedSuffixes()
			opts := make([]huh.Option[string], 0, len(recs)+3)
			hasSaved := false
			for _, r := range recs {
				if r.Suffix == chosenSuffix {
					hasSaved = true
				}
				opts = append(opts, huh.NewOption(fmt.Sprintf("%-22s  %s", r.Label, r.Description), r.Suffix))
			}
			if !hasSaved && chosenSuffix != "" && chosenSuffix != customSuffixKey && chosenSuffix != backSuffixKey {
				opts = append([]huh.Option[string]{
					huh.NewOption(fmt.Sprintf("%-22s  Saved default suffix", chosenSuffix), chosenSuffix),
				}, opts...)
			}
			opts = append(opts, huh.NewOption("Custom full domain      Enter any hostname yourself", customSuffixKey))
			opts = append(opts, huh.NewOption("← Back to Port", backSuffixKey))

			selectedSuffix := chosenSuffix
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewSelect[string]().
						Title("Choose a domain suffix").
						Description("Avoid .dev/.app (HSTS preload) and .local on Linux (Avahi/mDNS).").
						Options(opts...).
						Value(&selectedSuffix),
				),
			)

			summary := fmt.Sprintf("Target: %s", accentStyle.Render(fmt.Sprintf("localhost:%d", port)))
			action, err := runScreenForm(flowTitle, "Step 2 · Domain Suffix", summary, form)
			if err != nil {
				return result, err
			}
			if action == screenCancel {
				result.Canceled = true
				return result, nil
			}
			if action == screenBack || selectedSuffix == backSuffixKey {
				if hasPortPicker {
					step = stepPortPick
				} else {
					step = stepPortInput
				}
				continue
			}
			chosenSuffix = selectedSuffix
			step = stepName

		case stepName:
			val := nameInput
			var title, desc, placeholder string
			if chosenSuffix == customSuffixKey {
				title = "Domain alias"
				desc = "Full local hostname (e.g. myapp.test, api.anh.go, or http://myapp.test). Empty or Esc to go back."
				placeholder = "myapp.test"
			} else {
				title = fmt.Sprintf("Project name (will become https://<name>%s)", chosenSuffix)
				desc = "Subdomains work too (e.g. api.myapp). Prefix with http:// for plain HTTP. Empty or Esc to go back."
				placeholder = "myapp"
			}

			form := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().
						Title(title).
						Description(desc).
						Placeholder(placeholder).
						Value(&val).
						Validate(emptyOrValidate(func(s string) error {
							candidate, _ := aliasFromNameInput(s, chosenSuffix, defaultSecure)
							return domain.ValidateAlias(candidate)
						})),
				),
			)

			summary := fmt.Sprintf("Target: %s", accentStyle.Render(fmt.Sprintf("localhost:%d", port)))
			action, err := runScreenForm(flowTitle, "Step 3 · Domain Name", summary, form)
			if err != nil {
				return result, err
			}
			if action == screenCancel {
				result.Canceled = true
				return result, nil
			}
			if action == screenBack || strings.TrimSpace(val) == "" {
				if existing != nil {
					step = stepPortInput
				} else {
					step = stepSuffix
				}
				continue
			}

			nameInput = strings.TrimSpace(val)
			candidate, secure := aliasFromNameInput(nameInput, chosenSuffix, defaultSecure)
			norm, err := domain.NormalizeAlias(candidate, secure)
			if err != nil {
				continue
			}
			aliasStr = norm

			assessment := domain.Inspect(candidate, env.OS)
			if assessment.Level == domain.AdvisoryWarn || assessment.Level == domain.AdvisoryDanger {
				pendingWarn = assessment
				step = stepWarn
			} else {
				step = stepRoutes
			}

		case stepWarn:
			banner := warnStyle.Render("! " + pendingWarn.Summary)
			if pendingWarn.Level == domain.AdvisoryDanger {
				banner = failStyle.Render("✗ " + pendingWarn.Summary)
			}
			body := banner + "\n" + pendingWarn.Detail

			choice := "back"
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewSelect[string]().
						Title(fmt.Sprintf("Use %q anyway?", pendingWarn.Host)).
						Options(
							huh.NewOption("← Pick a different domain name (Recommended)", "back"),
							huh.NewOption("Yes, keep "+pendingWarn.Host+" anyway", "keep"),
						).
						Value(&choice),
				),
			)

			action, err := runScreenForm(flowTitle, "Domain Suffix Advisory", body, form)
			if err != nil {
				return result, err
			}
			if action == screenCancel {
				result.Canceled = true
				return result, nil
			}
			if action == screenBack || choice == "back" {
				step = stepName
				continue
			}
			step = stepRoutes

		case stepRoutes:
			routed, err := promptExtraRoutesScreen(flowTitle, aliasStr, port, extraRoutes)
			if err != nil {
				return result, err
			}
			if routed.action == screenCancel {
				result.Canceled = true
				return result, nil
			}
			if routed.action == screenBack || routed.choice == "back" {
				step = stepName
				continue
			}
			extraRoutes = routed.routes
			if askApply {
				step = stepApply
			} else {
				step = stepDone
			}

		case stepApply:
			applyChoice := "apply"
			summary := fmt.Sprintf("Alias: %s  →  %s",
				accentStyle.Render(domain.DisplayURL(aliasStr)),
				formatRouteSummary(port, extraRoutes),
			)
			form := huh.NewForm(
				huh.NewGroup(
					huh.NewSelect[string]().
						Title("Apply to /etc/hosts and reload the proxy now?").
						Description("Recommended — without reloading, browsers return DNS_PROBE_FINISHED_NXDOMAIN.").
						Options(
							huh.NewOption("Yes, save and apply now (Recommended)", "apply"),
							huh.NewOption("Save config only (apply later)", "save"),
							huh.NewOption("← Back", "back"),
							huh.NewOption("Cancel without saving", "cancel"),
						).
						Value(&applyChoice),
				),
			)

			action, err := runScreenForm(flowTitle, "Final Step · Save & Apply", summary, form)
			if err != nil {
				return result, err
			}
			if action == screenCancel || applyChoice == "cancel" {
				result.Canceled = true
				return result, nil
			}
			if action == screenBack || applyChoice == "back" {
				step = stepRoutes
				continue
			}
			result.ApplyNow = applyChoice == "apply"
			step = stepDone
		}
	}

	if len(extraRoutes) > 0 {
		routes := append([]config.PathRoute{{Path: "/", Port: port}}, extraRoutes...)
		result.Entry = config.Entry{
			Alias:  aliasStr,
			Routes: routes,
		}
	} else {
		result.Entry = config.Entry{
			Alias: aliasStr,
			Port:  port,
		}
	}

	// Remember chosen suffix for future runs.
	host := domain.Host(aliasStr)
	if idx := strings.LastIndex(host, "."); idx != -1 {
		_ = prefs.SaveDefaultSuffix(host[idx:])
	}

	return result, nil
}

type routeStep struct {
	choice string
	routes []config.PathRoute
	action screenResult
}

func promptExtraRoutesScreen(flowTitle string, aliasStr string, primaryPort int, existing []config.PathRoute) (routeStep, error) {
	routes := append([]config.PathRoute(nil), existing...)

	for {
		summary := fmt.Sprintf("Alias: %s  →  %s",
			accentStyle.Render(domain.DisplayURL(aliasStr)),
			formatRouteSummary(primaryPort, routes),
		)

		choice := "continue"
		opts := []huh.Option[string]{
			huh.NewOption("Continue", "continue"),
			huh.NewOption("+ Add path route (e.g. /api/* → 8080)", "add"),
		}
		if len(routes) > 0 {
			opts = append(opts, huh.NewOption("Clear extra path routes", "clear"))
		}
		opts = append(opts, huh.NewOption("← Back to Domain Name", "back"))

		form := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("Path-based routing (optional)").
					Description("Split one domain across multiple local services via Caddy handle_path.").
					Options(opts...).
					Value(&choice),
			),
		)

		action, err := runScreenForm(flowTitle, "Step 4 · Path Routes", summary, form)
		if err != nil {
			return routeStep{}, err
		}
		if action == screenCancel {
			return routeStep{action: screenCancel}, nil
		}
		if action == screenBack || choice == "back" {
			return routeStep{choice: "back", routes: routes, action: screenBack}, nil
		}
		if choice == "clear" {
			routes = nil
			continue
		}
		if choice == "continue" {
			return routeStep{choice: "continue", routes: routes, action: screenSubmit}, nil
		}

		// Add a single path route (path -> port), both supporting empty = back!
		routePath := ""
		pathForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("URL path prefix").
					Description("Example: /api/* or /graphql/*. Submit empty or press Esc to go back.").
					Placeholder("/api/*").
					Value(&routePath).
					Validate(emptyOrValidate(func(s string) error {
						if strings.TrimSpace(s) == "/" {
							return errors.New("enter a non-root path prefix like /api/*")
						}
						return nil
					})),
			),
		)
		pAction, err := runScreenForm(flowTitle, "Add Path Route · Prefix", summary, pathForm)
		if err != nil {
			return routeStep{}, err
		}
		if pAction == screenCancel {
			return routeStep{action: screenCancel}, nil
		}
		if pAction == screenBack || strings.TrimSpace(routePath) == "" {
			continue
		}

		routePortStr := ""
		normPath := config.NormalizeRoutePath(routePath)
		portForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title(fmt.Sprintf("Target port for %s", normPath)).
					Description("Submit empty or press Esc to go back.").
					Placeholder("8080").
					Value(&routePortStr).
					Validate(emptyOrValidate(validatePortString)),
			),
		)
		rpAction, err := runScreenForm(flowTitle, "Add Path Route · Target Port", summary+"\nRoute: "+accentStyle.Render(normPath), portForm)
		if err != nil {
			return routeStep{}, err
		}
		if rpAction == screenCancel {
			return routeStep{action: screenCancel}, nil
		}
		if rpAction == screenBack || strings.TrimSpace(routePortStr) == "" {
			continue
		}

		rp, err := strconv.Atoi(strings.TrimSpace(routePortStr))
		if err != nil {
			continue
		}
		replaced := false
		for i, r := range routes {
			if config.NormalizeRoutePath(r.Path) == normPath {
				routes[i] = config.PathRoute{Path: normPath, Port: rp}
				replaced = true
				break
			}
		}
		if !replaced {
			routes = append(routes, config.PathRoute{Path: normPath, Port: rp})
		}
	}
}

func formatRouteSummary(primaryPort int, extra []config.PathRoute) string {
	if len(extra) == 0 {
		return fmt.Sprintf("localhost:%d", primaryPort)
	}
	parts := []string{fmt.Sprintf("/→:%d", primaryPort)}
	for _, r := range extra {
		parts = append(parts, fmt.Sprintf("%s→:%d", r.Path, r.Port))
	}
	return strings.Join(parts, ", ")
}

// aliasFromNameInput strips an optional http:// or https:// prefix, appends the
// chosen suffix, and reports whether the alias should be served over HTTPS.
func aliasFromNameInput(input string, chosenSuffix string, defaultSecure bool) (string, bool) {
	raw := strings.TrimSpace(input)
	secure := defaultSecure
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "http://"):
		secure = false
		raw = strings.TrimSpace(raw[len("http://"):])
	case strings.HasPrefix(lower, "https://"):
		secure = true
		raw = strings.TrimSpace(raw[len("https://"):])
	}
	return buildCandidateHost(raw, chosenSuffix), secure
}

func buildCandidateHost(input string, chosenSuffix string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" || chosenSuffix == customSuffixKey {
		return trimmed
	}
	// If the user typed the suffix already (or included a scheme), don't double-append.
	if strings.Contains(trimmed, "://") || strings.HasSuffix(strings.ToLower(trimmed), chosenSuffix) {
		return trimmed
	}
	return trimmed + chosenSuffix
}

func validatePortString(s string) error {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return errors.New("port is required")
	}
	p, err := strconv.Atoi(trimmed)
	if err != nil || p < 1 || p > 65535 {
		return errors.New("enter a valid port number between 1 and 65535")
	}
	return nil
}
