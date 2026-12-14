package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/pkg/daemon"
	"github.com/chasoft/xlocal/pkg/service"
)

var stopCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "stop",
	Aliases: []string{"down"},
	Short:   "stop the daemon process",
	RunE:    stopImpl,
}

func stopImpl(_ *cobra.Command, _ []string) error {
	stoppedAny := false

	svcInfo := service.Status()
	if svcInfo.Active {
		fmt.Printf("stopping %s service\n", svcInfo.Manager)
		if err := service.Stop(); err != nil {
			return err
		}
		stoppedAny = true
	}

	existing, err := daemon.Status()
	if err != nil {
		return err
	}
	if existing != nil {
		fmt.Printf("stopping daemon on pid %d\n", existing.Pid)
		if err := existing.Kill(); err != nil {
			return err
		}
		stoppedAny = true
	}

	if !stoppedAny {
		fmt.Println("daemon is not running")
	}
	return nil
}

func init() {
	Command.AddCommand(stopCmd)
}
