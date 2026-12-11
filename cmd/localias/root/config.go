package root

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/cmd/localias/shared"
	"github.com/peterldowns/localias/pkg/domain"
	"github.com/peterldowns/localias/pkg/sys"
	"github.com/peterldowns/localias/pkg/tui"
)

var configFlags struct { //nolint:gochecknoglobals
	Alias    *string
	Wildcard *bool
	DryRun   *bool
	Yes      *bool
}

var configCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "config [path]",
	Aliases: []string{"cfg", "configure"},
	Short:   "configure Vite or Astro allowedHosts in the current folder (or [path])",
	Long:    "Shortcut to detect and update vite.config.* or astro.config.* in the current directory (or [path]) for a localias domain. Can pick an existing alias or create a new one on the spot.",
	Example: shared.Example(`
# Configure the current project folder interactively
localias config
# Configure a specific repo folder or config file
localias config ~/projects/my-app
# Pre-select an alias interactively
localias config . --alias anh.go
# Non-interactive update in current directory
localias config --alias anh.go --yes
# Preview allowing all *.go domains in a subfolder
localias config ./apps/web --alias anh.go --wildcard --dry-run
	`),
	Args: cobra.MaximumNArgs(1),
	RunE: configImpl,
}

func configImpl(_ *cobra.Command, args []string) error {
	targetPath := "."
	if len(args) == 1 {
		targetPath = args[0]
	}

	alias := *configFlags.Alias

	// Non-interactive / scripted mode
	if *configFlags.Yes || *configFlags.DryRun || !sys.IsTTY() {
		if alias == "" {
			return errors.New("`--alias` is required in non-interactive mode (e.g. `localias config [path] --alias anh.go --yes`)")
		}
		if err := domain.ValidateAlias(alias); err != nil {
			return err
		}
		return runViteNonInteractive(alias, targetPath, *configFlags.Wildcard, *configFlags.DryRun)
	}

	_, err := tui.RunRepoConfigFlow(tuiOptions(), targetPath, alias)
	return err
}

func init() {
	configFlags.Alias = configCmd.Flags().StringP("alias", "a", "", "local alias domain to allow (e.g. anh.go)")
	configFlags.Wildcard = configCmd.Flags().BoolP("wildcard", "w", false, "allow the entire suffix wildcard (e.g. .go) instead of exact host")
	configFlags.DryRun = configCmd.Flags().Bool("dry-run", false, "preview the diff without writing changes")
	configFlags.Yes = configCmd.Flags().BoolP("yes", "y", false, "apply changes without interactive confirmation")
	Command.AddCommand(configCmd)
}
