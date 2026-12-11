package root

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/cmd/xlocal/shared"
	"github.com/chasoft/xlocal/pkg/domain"
	"github.com/chasoft/xlocal/pkg/sys"
	"github.com/chasoft/xlocal/pkg/tui"
	"github.com/chasoft/xlocal/pkg/vitecfg"
)

var viteFlags struct { //nolint:gochecknoglobals
	Dir      *string
	Wildcard *bool
	DryRun   *bool
	Yes      *bool
}

var viteCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "vite [alias] [repo-path]",
	Aliases: []string{"allow", "allow-host"},
	Short:   "detect and update Vite or Astro config (server.allowedHosts) for a local alias",
	Example: shared.Example(`
# Interactive guided mode (pick alias + target repo, preview diff, apply)
xlocal vite
# Guide update for a specific alias in a target repo
xlocal vite anh.go ~/projects/my-app
# Non-interactive apply to current directory
xlocal vite anh.go . --yes
# Allow all *.go domains (wildcard suffix) and preview only
xlocal vite anh.go ~/projects/my-app --wildcard --dry-run
	`),
	Args: cobra.MaximumNArgs(2),
	RunE: viteImpl,
}

func viteImpl(_ *cobra.Command, args []string) error {
	cfg, _ := shared.LoadConfig()

	var alias string
	repoPath := *viteFlags.Dir
	if len(args) >= 1 {
		alias = args[0]
	}
	if len(args) >= 2 && repoPath == "" {
		repoPath = args[1]
	}

	// Non-interactive / scripted mode (--yes, --dry-run, or non-TTY)
	if *viteFlags.Yes || *viteFlags.DryRun || !sys.IsTTY() {
		if alias == "" {
			return errors.New("alias is required in non-interactive mode (usage: xlocal vite <alias> [repo-path] --yes)")
		}
		if err := domain.ValidateAlias(alias); err != nil {
			return err
		}
		return runViteNonInteractive(alias, repoPath, *viteFlags.Wildcard, *viteFlags.DryRun)
	}

	// Interactive guided mode
	port := 0
	if alias == "" {
		picked, err := tui.PickAliasForVite(cfg)
		if err != nil {
			return err
		}
		if picked.Canceled {
			return nil
		}
		alias = picked.Alias
		port = picked.Port
	} else {
		if err := domain.ValidateAlias(alias); err != nil {
			return err
		}
		if cfg != nil {
			targetHost := domain.Host(alias)
			for _, e := range cfg.Entries {
				if domain.Host(e.Alias) == targetHost {
					port = e.PrimaryPort()
					break
				}
			}
		}
	}

	_, err := tui.RunViteConfigFlow(alias, port, repoPath)
	return err
}

func runViteNonInteractive(alias string, repoPath string, wildcard bool, dryRun bool) error {
	files, err := vitecfg.Detect(repoPath)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		abs, _ := vitecfg.ExpandPath(repoPath)
		return fmt.Errorf("no vite.config.* or astro.config.* found in %s", abs)
	}
	if len(files) > 1 {
		paths := make([]string, 0, len(files))
		for _, f := range files {
			paths = append(paths, f.RelPath)
		}
		return fmt.Errorf("multiple Vite/Astro configs found (%s) — pass the exact config file or subdirectory path", strings.Join(paths, ", "))
	}

	chosen := files[0]
	hostEntry := vitecfg.HostEntryFor(domain.Host(alias), wildcard)
	plan, err := vitecfg.PlanFile(chosen.Path, hostEntry)
	if err != nil {
		return err
	}
	if plan.AlreadyAllowed {
		fmt.Printf("ok: %s already allows %q (%s)\n", chosen.Path, hostEntry, plan.Reason)
		return nil
	}

	fmt.Printf("File: %s (%s)\n", chosen.Path, chosen.Kind)
	fmt.Println(vitecfg.FormatPreview(plan.OldContent, plan.NewContent))

	if dryRun {
		fmt.Println("\n(dry-run: no changes written)")
		return nil
	}
	if err := vitecfg.ApplyResult(plan); err != nil {
		return err
	}
	fmt.Printf("\nupdated %s with allowedHosts: [%q] (restart your dev server to apply)\n", chosen.Path, hostEntry)
	return nil
}

func init() {
	viteFlags.Dir = viteCmd.Flags().StringP("dir", "d", "", "target repository directory or Vite/Astro config file path")
	viteFlags.Wildcard = viteCmd.Flags().BoolP("wildcard", "w", false, "allow the entire suffix wildcard (e.g. .go) instead of exact host")
	viteFlags.DryRun = viteCmd.Flags().Bool("dry-run", false, "preview the diff without writing changes")
	viteFlags.Yes = viteCmd.Flags().BoolP("yes", "y", false, "apply changes without interactive confirmation")
	Command.AddCommand(viteCmd)
}
