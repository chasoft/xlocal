package root

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/cmd/xlocal/shared"
	"github.com/chasoft/xlocal/pkg/domain"
	"github.com/chasoft/xlocal/pkg/sys"
	"github.com/chasoft/xlocal/pkg/tui"
)

var openCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "open [alias]",
	Aliases: []string{"browse"},
	Short:   "open an alias in your default browser",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		var alias string
		if len(args) == 1 {
			alias = args[0]
		} else {
			cfg, err := shared.LoadConfig()
			if err != nil {
				return err
			}
			if len(cfg.Entries) == 0 {
				return errors.New("no aliases configured yet (run `xlocal setup` or `xlocal set <alias> <port>`)")
			}
			if len(cfg.Entries) == 1 || !sys.IsTTY() {
				alias = cfg.Entries[0].Alias
			} else {
				picked, canceled, err := tui.RunOpenPicker(cfg.Entries)
				if err != nil {
					return err
				}
				if canceled {
					return nil
				}
				alias = picked
			}
		}

		url := domain.DisplayURL(alias)
		fmt.Printf("opening %s\n", url)
		return sys.OpenBrowser(url)
	},
}

func init() {
	Command.AddCommand(openCmd)
}
