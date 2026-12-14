package root

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/cmd/xlocal/shared"
	"github.com/chasoft/xlocal/pkg/config"
	"github.com/chasoft/xlocal/pkg/daemon"
	"github.com/chasoft/xlocal/pkg/service"
	"github.com/chasoft/xlocal/pkg/sys"
)

var startCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "start",
	Aliases: []string{"reload", "restart", "up"},
	Short:   "start the proxy server as a daemon process",
	Long: shared.Example(`
Apply the current configuration and start the proxy server as a daemon process.
- If the auto-start service (systemd/launchd) is installed, restarts it.
- If the daemon is not running, starts a new one.
- If the daemon is already running, replaces it with a new one.
	`),
	RunE: startImpl,
}

func startImpl(_ *cobra.Command, _ []string) error {
	// Apply the config to /etc/hosts
	hctl := shared.Controller()
	cfg := shared.Config()
	if err := config.Apply(hctl, cfg); err != nil {
		return err
	}

	// If managed by an OS auto-start service, restart that service instead of
	// spawning a conflicting standalone daemon.
	svcInfo := service.Status()
	if svcInfo.Installed && (svcInfo.Active || svcInfo.Enabled) {
		_ = daemon.Kill()
		if err := service.Restart(); err != nil {
			return err
		}
		fmt.Printf("restarted xlocal via %s service\n", svcInfo.Manager)
		return nil
	}

	// Warn if the daemon was already running
	existing, err := daemon.Status()
	if err != nil {
		return err
	}
	if existing != nil {
		fmt.Printf("replacing existing daemon on pid %d\n", existing.Pid)
	}
	// Start the daemon with the new config.
	return daemon.Start(cfg)
}

// reloadProxy invokes `xlocal start` as a fresh subprocess so go-daemon's
// Reborn() never re-executes caller commands like `set`, `rm`, or `link`.
func reloadProxy(configPath string) error {
	cmd := sys.SelfCommand(configPath, "start")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func init() {
	Command.AddCommand(startCmd)
}
