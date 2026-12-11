package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/cmd/localias/debug"
	"github.com/peterldowns/localias/cmd/localias/shared"
	"github.com/peterldowns/localias/pkg/sys"
	"github.com/peterldowns/localias/pkg/tui"
)

var Command = &cobra.Command{ //nolint:gochecknoglobals
	Version: shared.VersionString(),
	Use:     "localias",
	Short:   "all-in-one tool to securely manage local HTTPS aliases for development servers",
	Example: shared.Example(`
# Launch the interactive TUI (or guided first-time setup wizard)
localias
# Run the step-by-step setup wizard (setcap, first alias, start proxy, autostart)
localias setup
# One-command project onboarding in current folder (alias + reload + Vite/Astro config)
localias link
# Automatically update Vite / Astro server.allowedHosts in the current folder (or [path])
localias config
localias config ~/projects/my-app
# Diagnose issues, auto-fix setcap/Firefox/hosts, & view troubleshooting fixes
localias doctor
# Quick daily shortcuts
localias open
localias test
localias logs -f
# Enable auto-start on login/reboot (systemd on Linux, launchd on macOS)
localias service install

# Scriptable CLI commands:
# Add an alias and reload immediately
localias set secure.test 9000 --reload
# Multi-service path routing under one domain (/ -> 5173, /api/* -> 8080)
localias set anh.go 5173 --route /api/*=8080 --reload
# Update an existing alias to forward to a different port
localias set secure.test 9001
# Remove an alias
localias rm secure.test
# List all aliases
localias list
# Clear all aliases
localias clear
# Import aliases from another config file
localias import path/to/another/config/localias.yaml

# Start the proxy server as a daemon process
localias start
# Show the status of the daemon process
localias status
# Apply the latest configuration and relaunch the daemon process
localias reload
# Stop the daemon process
localias stop
# Run the proxy server in the foreground
localias run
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
