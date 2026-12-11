package root

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/cmd/localias/shared"
	"github.com/peterldowns/localias/pkg/config"
	"github.com/peterldowns/localias/pkg/domain"
	"github.com/peterldowns/localias/pkg/prefs"
	"github.com/peterldowns/localias/pkg/sys"
	"github.com/peterldowns/localias/pkg/tui"
	"github.com/peterldowns/localias/pkg/vitecfg"
)

var linkFlags struct { //nolint:gochecknoglobals
	Alias    *string
	Port     *int
	Wildcard *bool
	Yes      *bool
}

var linkCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:   "link [path]",
	Short: "one-command project onboarding: add alias, reload proxy, and update Vite/Astro config",
	Long:  "Inspects the current directory (or [path]), infers the project name & dev port, adds the localias entry, syncs /etc/hosts & reloads the proxy, and updates vite.config.* / astro.config.* allowedHosts.",
	Example: shared.Example(`
# Onboard the current project folder interactively
localias link
# Onboard a specific project directory
localias link ~/projects/my-app
# Non-interactive onboarding
localias link . --alias myapp.go --port 5173 --yes
	`),
	Args: cobra.MaximumNArgs(1),
	RunE: linkImpl,
}

func linkImpl(cmd *cobra.Command, args []string) error {
	targetDir := "."
	if len(args) == 1 {
		targetDir = args[0]
	}

	cfg, err := shared.LoadConfig()
	if err != nil {
		return err
	}

	hint := vitecfg.InspectProject(targetDir)
	existingAliases := make([]string, 0, len(cfg.Entries))
	for _, e := range cfg.Entries {
		existingAliases = append(existingAliases, e.Alias)
	}
	defaultSuffix := prefs.EffectiveDefaultSuffix(existingAliases)

	alias := *linkFlags.Alias
	if alias == "" {
		alias = hint.Slug + defaultSuffix
	}
	port := *linkFlags.Port
	if port == 0 {
		port = hint.Port
	}
	if port == 0 {
		port = 5173
	}

	// Interactive confirmation/customization when in TTY and not --yes
	if sys.IsTTY() && !*linkFlags.Yes {
		portStr := strconv.Itoa(port)
		desc := fmt.Sprintf("Project: %s", hint.Dir)
		if hint.Framework != "" {
			desc += fmt.Sprintf(" (%s)", hint.Framework)
		}
		portDesc := "Local dev server port"
		if hint.PortSource != "" {
			portDesc = fmt.Sprintf("Auto-detected from %s", hint.PortSource)
		}

		form := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("Local HTTPS domain for this project").
					Description(desc).
					Value(&alias).
					Validate(domain.ValidateAlias),
				huh.NewInput().
					Title("Local target port").
					Description(portDesc).
					Value(&portStr).
					Validate(func(s string) error {
						p, pErr := strconv.Atoi(strings.TrimSpace(s))
						if pErr != nil || p < 1 || p > 65535 {
							return errors.New("enter a valid port between 1 and 65535")
						}
						return nil
					}),
			),
		).WithTheme(huh.ThemeCharm())

		if err := form.Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				return nil
			}
			return err
		}
		p, err := strconv.Atoi(strings.TrimSpace(portStr))
		if err != nil {
			return err
		}
		port = p
	}

	normAlias, err := domain.NormalizeAlias(alias, !strings.HasPrefix(strings.ToLower(alias), "http://"))
	if err != nil {
		return err
	}

	// 1. Save alias & remember chosen suffix
	entry := config.Entry{Alias: normAlias, Port: port}
	updated := cfg.Set(entry)
	if err := cfg.Save(); err != nil {
		return err
	}
	shared.PrintUpdate(entry, updated)

	host := domain.Host(normAlias)
	if idx := strings.LastIndex(host, "."); idx != -1 {
		_ = prefs.SaveDefaultSuffix(host[idx:])
	}

	// 2. Sync /etc/hosts & start/reload proxy
	if err := startImpl(cmd, nil); err != nil {
		return err
	}

	// 3. Automatically update Vite / Astro config if detected
	if len(hint.Configs) > 0 {
		if *linkFlags.Yes || !sys.IsTTY() {
			if err := runViteNonInteractive(normAlias, hint.Dir, *linkFlags.Wildcard, false); err != nil {
				fmt.Printf("warning: could not update Vite/Astro config: %v\n", err)
			}
		} else {
			if _, err := tui.RunViteConfigFlow(normAlias, port, hint.Dir); err != nil {
				fmt.Printf("warning: could not update Vite/Astro config: %v\n", err)
			}
		}
	}

	fmt.Printf("\nready: %s -> localhost:%d\n", domain.DisplayURL(normAlias), port)

	if sys.IsTTY() && !*linkFlags.Yes {
		openNow := false
		openForm := huh.NewForm(
			huh.NewGroup(
				huh.NewConfirm().
					Title(fmt.Sprintf("Open %s in your browser now?", domain.DisplayURL(normAlias))).
					Affirmative("Open browser").
					Negative("Done").
					Value(&openNow),
			),
		).WithTheme(huh.ThemeCharm())
		if openForm.Run() == nil && openNow {
			_ = sys.OpenBrowser(domain.DisplayURL(normAlias))
		}
	}

	return nil
}

func init() {
	linkFlags.Alias = linkCmd.Flags().StringP("alias", "a", "", "override inferred domain alias (e.g. myapp.go)")
	linkFlags.Port = linkCmd.Flags().IntP("port", "p", 0, "override inferred local port (e.g. 5173)")
	linkFlags.Wildcard = linkCmd.Flags().BoolP("wildcard", "w", false, "use suffix wildcard (e.g. .go) in Vite/Astro allowedHosts")
	linkFlags.Yes = linkCmd.Flags().BoolP("yes", "y", false, "apply non-interactively without confirmation")
	Command.AddCommand(linkCmd)
}
