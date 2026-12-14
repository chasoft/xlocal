package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/pkg/daemon"
	"github.com/chasoft/xlocal/pkg/service"
)

var statusCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "status",
	Aliases: []string{"ps"},
	Short:   "show the status of the daemon process",
	RunE:    statusImpl,
}

func statusImpl(_ *cobra.Command, _ []string) error {
	proc, err := daemon.Status()
	if err != nil {
		return err
	}
	if proc != nil {
		fmt.Printf("daemon running with pid %d\n", proc.Pid)
		return nil
	}
	svcInfo := service.Status()
	if svcInfo.Active {
		fmt.Printf("running via %s service (%s)\n", svcInfo.Manager, svcInfo.UnitPath)
		return nil
	}
	fmt.Printf("daemon is not running\n")
	return nil
}

func init() {
	Command.AddCommand(statusCmd)
}
