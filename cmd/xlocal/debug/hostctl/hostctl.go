package hostctl

import (
	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/cmd/xlocal/shared"
)

var Command = &cobra.Command{ //nolint:gochecknoglobals
	Use:   "hostctl",
	Short: "interact with the hosts file(s) that xlocal manages",
	Example: shared.Example(`
# Show the path(s) of the host file(s)
xlocal hostctl path
# Show any entries that xlocal has made to the host file(s)
xlocal hostctl list
# Apply the current configuration to the host file(s)
xlocal hostctl apply
# Clear all entries from the host file(s)
xlocal hostctl clear
	`),
}
