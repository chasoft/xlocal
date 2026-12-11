package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/cmd/localias/shared"
	"github.com/peterldowns/localias/pkg/service"
	"github.com/peterldowns/localias/pkg/sys"
)

var serviceCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:   "service",
	Short: "manage auto-start on login/reboot (systemd on Linux, launchd on macOS)",
	RunE: func(_ *cobra.Command, _ []string) error {
		return printServiceStatus()
	},
}

var serviceInstallFlags struct { //nolint:gochecknoglobals
	NoStart *bool
}

var serviceInstallCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:   "install",
	Short: "install and enable the auto-start service",
	RunE: func(_ *cobra.Command, _ []string) error {
		env := sys.DetectEnv()
		cfgFile := ""
		if shared.Flags.Configfile != nil {
			cfgFile = *shared.Flags.Configfile
		}
		err := service.Install(service.Options{
			ExecutablePath: env.ExecutablePath,
			ConfigFile:     cfgFile,
			StartNow:       !*serviceInstallFlags.NoStart,
		})
		if err != nil {
			return err
		}
		fmt.Println("auto-start service installed and enabled")
		return printServiceStatus()
	},
}

var serviceUninstallCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "uninstall",
	Aliases: []string{"remove", "rm"},
	Short:   "disable and remove the auto-start service",
	RunE: func(_ *cobra.Command, _ []string) error {
		if err := service.Uninstall(); err != nil {
			return err
		}
		fmt.Println("auto-start service removed")
		return nil
	},
}

var serviceStatusCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:   "status",
	Short: "show the auto-start service status",
	RunE: func(_ *cobra.Command, _ []string) error {
		return printServiceStatus()
	},
}

func printServiceStatus() error {
	info := service.Status()
	if !info.Supported {
		fmt.Printf("auto-start service: unsupported (%s)\n", info.Reason)
		return nil
	}
	fmt.Printf("manager:   %s\n", info.Manager)
	fmt.Printf("unit:      %s\n", info.UnitPath)
	fmt.Printf("installed: %t\n", info.Installed)
	fmt.Printf("enabled:   %t\n", info.Enabled)
	fmt.Printf("active:    %t\n", info.Active)
	return nil
}

func init() {
	serviceInstallFlags.NoStart = serviceInstallCmd.Flags().Bool("no-start", false, "enable on boot without starting immediately")
	serviceCmd.AddCommand(serviceInstallCmd, serviceUninstallCmd, serviceStatusCmd)
	Command.AddCommand(serviceCmd)
}
