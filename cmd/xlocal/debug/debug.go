package debug

import (
	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/cmd/xlocal/debug/hostctl"
	"github.com/chasoft/xlocal/cmd/xlocal/shared"
)

var Command = &cobra.Command{ //nolint:gochecknoglobals
	Use:   "debug",
	Short: "various helpers for debugging xlocal",
	Example: shared.Example(`
# show the path to the current configuration file
xlocal debug config
# print the contents of the current configuration file
xlocal debug config --print
# show the path to the root certificate
xlocal debug cert
# print the contents of the root certificate
xlocal debug cert --print
	`),
	Hidden: true,
}

func init() {
	Command.AddCommand(hostctl.Command)
}
