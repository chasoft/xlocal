package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/cmd/localias/shared"
	"github.com/peterldowns/localias/pkg/doctor"
	"github.com/peterldowns/localias/pkg/sys"
	"github.com/peterldowns/localias/pkg/tui"
)

var doctorFlags struct { //nolint:gochecknoglobals
	Plain *bool
}

var doctorCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "doctor",
	Aliases: []string{"check", "diagnose"},
	Short:   "diagnose setup issues, auto-fix problems, and browse troubleshooting guides",
	RunE: func(_ *cobra.Command, _ []string) error {
		if *doctorFlags.Plain || !sys.IsTTY() {
			cfg, err := shared.LoadConfig()
			if err != nil {
				return err
			}
			report := doctor.Run(cfg, shared.Controller())
			fmt.Print(doctor.FormatPlainReport(report))
			_, _, fail := report.Counts()
			if fail > 0 {
				return fmt.Errorf("%d diagnostic check(s) failed", fail)
			}
			return nil
		}
		return tui.RunDoctor(tuiOptions())
	},
}

func init() {
	doctorFlags.Plain = doctorCmd.Flags().Bool("plain", false, "print plain non-interactive diagnostics")
	Command.AddCommand(doctorCmd)
}
