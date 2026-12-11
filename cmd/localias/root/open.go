package root

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/cmd/localias/shared"
	"github.com/peterldowns/localias/pkg/domain"
	"github.com/peterldowns/localias/pkg/sys"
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
				return errors.New("no aliases configured yet (run `localias setup` or `localias set <alias> <port>`)")
			}
			if len(cfg.Entries) == 1 || !sys.IsTTY() {
				alias = cfg.Entries[0].Alias
			} else {
				selected := 0
				opts := make([]huh.Option[int], 0, len(cfg.Entries))
				for i, e := range cfg.Entries {
					opts = append(opts, huh.NewOption(fmt.Sprintf("%-28s -> %s", domain.DisplayURL(e.Alias), e.TargetDisplay()), i))
				}
				form := huh.NewForm(
					huh.NewGroup(
						huh.NewSelect[int]().
							Title("Open which local alias in your browser?").
							Options(opts...).
							Value(&selected),
					),
				).WithTheme(huh.ThemeCharm())
				if err := form.Run(); err != nil {
					if errors.Is(err, huh.ErrUserAborted) {
						return nil
					}
					return err
				}
				alias = cfg.Entries[selected].Alias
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
