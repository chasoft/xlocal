package root

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/cmd/xlocal/shared"
	"github.com/chasoft/xlocal/pkg/config"
	"github.com/chasoft/xlocal/pkg/domain"
	"github.com/chasoft/xlocal/pkg/prefs"
	"github.com/chasoft/xlocal/pkg/sys"
	"github.com/chasoft/xlocal/pkg/tui"
	"github.com/chasoft/xlocal/pkg/vitecfg"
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
	Long:  "Inspects the current directory (or [path]), infers the project name & dev port, adds the xlocal entry, syncs /etc/hosts & reloads the proxy, and updates vite.config.* / astro.config.* allowedHosts.",
	Example: shared.Example(`
# Onboard the current project folder interactively
xlocal link
# Onboard a specific project directory
xlocal link ~/projects/my-app
# Non-interactive onboarding
xlocal link . --alias myapp.go --port 5173 --yes
	`),
	Args: cobra.MaximumNArgs(1),
	RunE: linkImpl,
}

func linkImpl(_ *cobra.Command, args []string) error {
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
		picked, err := tui.PromptLinkConfig(alias, port, hint)
		if err != nil {
			return err
		}
		if picked.Canceled {
			return nil
		}
		alias = picked.Alias
		port = picked.Port
	}

	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid port %d: must be between 1 and 65535", port)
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
	if err := reloadProxy(cfg.Path); err != nil {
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

	if sys.IsTTY() && !*linkFlags.Yes && tui.ConfirmOpenBrowser(normAlias, port) {
		_ = sys.OpenBrowser(domain.DisplayURL(normAlias))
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
