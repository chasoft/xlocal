package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chasoft/xlocal/cmd/xlocal/debug"
	"github.com/chasoft/xlocal/cmd/xlocal/shared"
	"github.com/chasoft/xlocal/pkg/sys"
	"github.com/chasoft/xlocal/pkg/tui"
)

var Command = &cobra.Command{ //nolint:gochecknoglobals
	Version: shared.VersionString(),
	Use:     "xlocal",
	Short:   "all-in-one tool to securely manage local HTTPS aliases for development servers",
	Example: shared.Example(`
# Launch the interactive TUI (or guided first-time setup wizard)
xlocal
# Run the step-by-step setup wizard (setcap, first alias, start proxy, autostart)
xlocal setup
# One-command project onboarding in current folder (alias + reload + Vite/Astro config)
xlocal link
# Automatically update Vite / Astro server.allowedHosts in the current folder (or [path])
xlocal config
xlocal config ~/projects/my-app
# Diagnose issues, auto-fix setcap/Firefox/hosts, & view troubleshooting fixes
xlocal doctor
# Quick daily shortcuts
xlocal open
xlocal test
xlocal logs -f
# Enable auto-start on login/reboot (systemd on Linux, launchd on macOS)
xlocal service install

# Scriptable CLI commands:
# Add an alias and reload immediately
xlocal set secure.test 9000 --reload
# Multi-service path routing under one domain (/ -> 5173, /api/* -> 8080)
xlocal set anh.go 5173 --route /api/*=8080 --reload
# Update an existing alias to forward to a different port
xlocal set secure.test 9001
# Remove an alias
xlocal rm secure.test
# List all aliases
xlocal list
# Clear all aliases
xlocal clear
# Import aliases from another config file
xlocal import path/to/another/config/xlocal.yaml

# Start the proxy server as a daemon process
xlocal start
# Show the status of the daemon process
xlocal status
# Apply the latest configuration and relaunch the daemon process
xlocal reload
# Stop the daemon process
xlocal stop
# Run the proxy server in the foreground
xlocal run
  `),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 {
			return fmt.Errorf(`invalid command: "%s"`, args[0])
		}
		if !sys.IsTTY() {
			return cmd.Help()
		}
		return tui.RunAuto(tuiOptions())
	},
}

func tuiOptions() tui.AppOptions {
	cfgFile := ""
	if shared.Flags.Configfile != nil {
		cfgFile = *shared.Flags.Configfile
	}
	return tui.AppOptions{
		ConfigFile:     cfgFile,
		LoadConfig:     shared.LoadConfig,
		HostController: shared.Controller,
	}
}

func init() {
	Command.CompletionOptions.HiddenDefaultCmd = true
	Command.TraverseChildren = true
	Command.SilenceErrors = true
	Command.SilenceUsage = true
	Command.SetVersionTemplate("{{.Version}}\n")

	shared.Flags.Configfile = Command.PersistentFlags().StringP("configfile", "c", "", "path to the configuration file to edit")

	Command.AddCommand(debug.Command)
}
