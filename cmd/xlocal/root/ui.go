package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/pkg/sys"
	"github.com/peterldowns/localias/pkg/tui"
)

var uiCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "ui",
	Aliases: []string{"tui", "dashboard"},
	Short:   "launch the interactive terminal dashboard",
	RunE: func(_ *cobra.Command, _ []string) error {
		if !sys.IsTTY() {
			return fmt.Errorf("`localias ui` requires an interactive terminal")
		}
		return tui.RunDashboard(tuiOptions(), tui.TabAliases)
	},
}

func init() {
	Command.AddCommand(uiCmd)
}
