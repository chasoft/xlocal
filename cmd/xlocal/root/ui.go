package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/pkg/sys"
	"github.com/chasoft/xlocal/pkg/tui"
)

var uiCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "ui",
	Aliases: []string{"tui", "dashboard"},
	Short:   "launch the interactive terminal dashboard",
	RunE: func(_ *cobra.Command, _ []string) error {
		if !sys.IsTTY() {
			return fmt.Errorf("`xlocal ui` requires an interactive terminal")
		}
		return tui.RunDashboard(tuiOptions(), tui.TabAliases)
	},
}

func init() {
	Command.AddCommand(uiCmd)
}
