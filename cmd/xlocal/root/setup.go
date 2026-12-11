package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/pkg/sys"
	"github.com/chasoft/xlocal/pkg/tui"
)

var setupCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "setup",
	Aliases: []string{"init", "wizard"},
	Short:   "run the interactive guided setup wizard",
	Long:    "Step-by-step guided setup: Linux port 80/443 capability (setcap), first alias, /etc/hosts sync, local CA trust, and auto-start on boot.",
	RunE: func(_ *cobra.Command, _ []string) error {
		if !sys.IsTTY() {
			return fmt.Errorf("`xlocal setup` requires an interactive terminal (use `xlocal doctor --plain` in non-interactive shells)")
		}
		opts := tuiOptions()
		openDash, err := tui.RunSetupWizard(opts)
		if err != nil {
			return err
		}
		if openDash {
			return tui.RunDashboard(opts, tui.TabAliases)
		}
		return nil
	},
}

func init() {
	Command.AddCommand(setupCmd)
}
