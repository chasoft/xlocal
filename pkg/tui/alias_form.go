package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"

	"github.com/peterldowns/localias/pkg/config"
	"github.com/peterldowns/localias/pkg/domain"
	"github.com/peterldowns/localias/pkg/prefs"
	"github.com/peterldowns/localias/pkg/sys"
)

const manualPortSentinel = -1

// AliasFormResult captures the user's guided alias configuration.
type AliasFormResult struct {
	Entry      config.Entry
	ApplyNow   bool
	Canceled   bool
	OldAlias   string
	WasEditing bool
}

// PromptAlias guides the user through adding or editing a local alias with port discovery
// and domain suffix guardrails.
func PromptAlias(existing *config.Entry, env sys.EnvInfo, askApply bool) (AliasFormResult, error) {
	result := AliasFormResult{
		WasEditing: existing != nil,
	}
	if existing != nil {
		result.OldAlias = existing.Alias
	}

	// Step 1: Pick or enter target port
	port, err := promptPort(existing)
	if err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			result.Canceled = true
			return result, nil
		}
		return result, err
	}

	// Step 2: Pick suffix + hostname (or edit directly)
	aliasStr, err := promptAliasName(existing, env)
	if err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			result.Canceled = true
			return result, nil
		}
		return result, err
	}

	result.Entry = config.Entry{
		Alias: aliasStr,
		Port:  port,
	}

	// Preserve existing extra routes if editing a multi-route alias, and optionally add path routes.
	var existingExtra []config.PathRoute
	if existing != nil && existing.IsMultiRoute() {
		for _, r := range existing.Routes {
			if config.NormalizeRoutePath(r.Path) != "/" {
				existingExtra = append(existingExtra, r)
			}
		}
	}
	extraRoutes, err := promptExtraRoutes(port, existingExtra)
	if err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			result.Canceled = true
			return result, nil
		}
		return result, err
	}
	if len(extraRoutes) > 0 {
		routes := append([]config.PathRoute{{Path: "/", Port: port}}, extraRoutes...)
		result.Entry = config.Entry{
			Alias:  aliasStr,
			Routes: routes,
		}
	}

	// Remember chosen suffix for future runs.
	host := domain.Host(aliasStr)
	if idx := strings.LastIndex(host, "."); idx != -1 {
		_ = prefs.SaveDefaultSuffix(host[idx:])
	}

	// Step 3: Optionally ask whether to sync /etc/hosts & reload proxy immediately
	if askApply {
		apply := true
		confirmForm := huh.NewForm(
			huh.NewGroup(
				huh.NewConfirm().
					Title("Apply to /etc/hosts and reload the proxy now?").
					Description("Recommended — without reloading, browsers return DNS_PROBE_FINISHED_NXDOMAIN.").
					Affirmative("Yes, apply now").
					Negative("Save config only").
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
		result.ApplyNow = apply
	}

	return result, nil
}

func promptPort(existing *config.Entry) (int, error) {
	devPorts := sys.DevPorts()
	selectedPort := manualPortSentinel
	portStr := ""
	if existing != nil {
		portStr = strconv.Itoa(existing.PrimaryPort())
	}

	if existing == nil && len(devPorts) > 0 {
		options := make([]huh.Option[int], 0, len(devPorts)+1)
		for _, p := range devPorts {
			label := fmt.Sprintf("Port %d", p.Port)
			if p.Process != "" {
				label = fmt.Sprintf("Port %-5d  (%s, pid %d)", p.Port, p.Process, p.PID)
			}
			options = append(options, huh.NewOption(label, p.Port))
		}
		options = append(options, huh.NewOption("Enter a port number manually...", manualPortSentinel))

		selForm := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[int]().
					Title("Which local dev server port should this alias point to?").
					Description("Detected running local servers below, or choose manual entry.").
					Options(options...).
					Value(&selectedPort),
			),
		).WithTheme(formTheme())

		if err := selForm.Run(); err != nil {
			return 0, err
		}
		if selectedPort != manualPortSentinel {
			return selectedPort, nil
		}
	}

	inputForm := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Local target port").
				Description("The localhost port your dev server listens on (e.g. 5173, 3000, 3512).").
				Placeholder("5173").
				Value(&portStr).
				Validate(validatePortString),
		),
	).WithTheme(formTheme())

	if err := inputForm.Run(); err != nil {
		return 0, err
	}

	p, err := strconv.Atoi(strings.TrimSpace(portStr))
	if err != nil {
		return 0, err
	}
	return p, nil
}

func promptAliasName(existing *config.Entry, env sys.EnvInfo) (string, error) {
	const customSuffix = "__custom__"

	defaultSecure := true
	initialInput := ""
	chosenSuffix := prefs.EffectiveDefaultSuffix(nil)

	if existing != nil {
		scheme, host, err := domain.Parse(existing.Alias)
		if err == nil {
			defaultSecure = scheme != "http"
			initialInput = host
		} else {
			initialInput = existing.Alias
		}
		chosenSuffix = customSuffix
	}

	if existing == nil {
		recs := domain.RecommendedSuffixes()
		opts := make([]huh.Option[string], 0, len(recs)+2)
		hasSaved := false
		for _, r := range recs {
			if r.Suffix == chosenSuffix {
				hasSaved = true
			}
			opts = append(opts, huh.NewOption(fmt.Sprintf("%-22s  %s", r.Label, r.Description), r.Suffix))
		}
		if !hasSaved && chosenSuffix != "" {
			opts = append([]huh.Option[string]{
				huh.NewOption(fmt.Sprintf("%-22s  Saved default suffix", chosenSuffix), chosenSuffix),
			}, opts...)
		}
		opts = append(opts, huh.NewOption("Custom full domain     Enter any hostname yourself", customSuffix))

		suffixForm := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("Choose a domain suffix").
					Description("Avoid .dev/.app (HSTS preload) and .local on Linux (Avahi/mDNS).").
					Options(opts...).
					Value(&chosenSuffix),
			),
		).WithTheme(formTheme())

		if err := suffixForm.Run(); err != nil {
			return "", err
		}
	}

	secure := defaultSecure
	for {
		var nameInput string
		var title, desc, placeholder string
		if chosenSuffix == customSuffix {
			nameInput = initialInput
			title = "Domain alias"
			desc = "Full local hostname without port (e.g. myapp.test, api.anh.go)."
			placeholder = "myapp.test"
		} else {
			nameInput = initialInput
			title = fmt.Sprintf("Project name (will become <name>%s)", chosenSuffix)
			desc = "Subdomains are allowed too, e.g. 'api.myapp' -> api.myapp" + chosenSuffix
			placeholder = "myapp"
		}

		nameForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title(title).
					Description(desc).
					Placeholder(placeholder).
					Value(&nameInput).
					Validate(func(s string) error {
						candidate := buildCandidateHost(s, chosenSuffix, customSuffix)
						return domain.ValidateAlias(candidate)
					}),
				huh.NewConfirm().
					Title("Serve over HTTPS?").
					Description("Recommended: localias automatically signs a trusted local TLS cert.").
					Affirmative("HTTPS (Recommended)").
					Negative("HTTP only").
					Value(&secure),
			),
		).WithTheme(formTheme())

		if err := nameForm.Run(); err != nil {
			return "", err
		}

		candidate := buildCandidateHost(nameInput, chosenSuffix, customSuffix)
		assessment := domain.Inspect(candidate, env.OS)

		if assessment.Level == domain.AdvisoryWarn || assessment.Level == domain.AdvisoryDanger {
			warnBanner := warnStyle.Render("! " + assessment.Summary)
			if assessment.Level == domain.AdvisoryDanger {
				warnBanner = failStyle.Render("✗ " + assessment.Summary)
			}
			fmt.Println()
			fmt.Println(calloutStyle.Render(warnBanner + "\n" + assessment.Detail))

			useAnyway := false
			confirmWarn := huh.NewForm(
				huh.NewGroup(
					huh.NewConfirm().
						Title(fmt.Sprintf("Use %q anyway?", assessment.Host)).
						Affirmative("Yes, keep it").
						Negative("Pick a different name").
						Value(&useAnyway),
				),
			).WithTheme(formTheme())

			if err := confirmWarn.Run(); err != nil {
				return "", err
			}
			if !useAnyway {
				initialInput = nameInput
				continue
			}
		}

		return domain.NormalizeAlias(candidate, secure)
	}
}

func buildCandidateHost(input string, chosenSuffix string, customSentinel string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" || chosenSuffix == customSentinel {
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

func promptExtraRoutes(primaryPort int, existing []config.PathRoute) ([]config.PathRoute, error) {
	routes := append([]config.PathRoute(nil), existing...)
	wantMore := false
	title := fmt.Sprintf("Add path-based route(s) alongside / → :%d? (e.g. /api/* → 8080)", primaryPort)
	if len(routes) > 0 {
		title = fmt.Sprintf("Keep %d existing path route(s) — add another path route?", len(routes))
	}

	confirm := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title(title).
				Description("Optional: split one domain across multiple local services via Caddy handle_path.").
				Affirmative("Yes, add path route").
				Negative("No, continue").
				Value(&wantMore),
		),
	).WithTheme(formTheme())

	if err := confirm.Run(); err != nil {
		return nil, err
	}

	for wantMore {
		routePath := "/api/*"
		routePortStr := ""
		routeForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("URL path prefix").
					Description("Example: /api/* or /graphql/*").
					Placeholder("/api/*").
					Value(&routePath).
					Validate(func(s string) error {
						if strings.TrimSpace(s) == "" || strings.TrimSpace(s) == "/" {
							return errors.New("enter a non-root path prefix like /api/*")
						}
						return nil
					}),
				huh.NewInput().
					Title("Target port for this path").
					Placeholder("8080").
					Value(&routePortStr).
					Validate(validatePortString),
			),
		).WithTheme(formTheme())

		if err := routeForm.Run(); err != nil {
			return nil, err
		}

		rp, err := strconv.Atoi(strings.TrimSpace(routePortStr))
		if err != nil {
			return nil, err
		}
		normPath := config.NormalizeRoutePath(routePath)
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

		wantMore = false
		moreForm := huh.NewForm(
			huh.NewGroup(
				huh.NewConfirm().
					Title("Add another path route?").
					Affirmative("Yes").
					Negative("No, continue").
					Value(&wantMore),
			),
		).WithTheme(formTheme())
		if err := moreForm.Run(); err != nil {
			return nil, err
		}
	}

	return routes, nil
}
