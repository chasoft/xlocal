package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/chasoft/xlocal/pkg/daemon"
	"github.com/chasoft/xlocal/pkg/sys"
)

const (
	systemdUnitName = "xlocal.service"
	launchdLabel    = "com.chasoft.xlocal"
)

// Info describes the current state of the OS auto-start service.
type Info struct {
	Manager   string // "systemd", "launchd", or "unsupported"
	Supported bool
	Installed bool
	Enabled   bool
	Active    bool
	UnitPath  string
	Reason    string
}

// Options configures how the auto-start service is installed.
type Options struct {
	ExecutablePath string
	ConfigFile     string
	StartNow       bool
}

// Status inspects whether an OS auto-start service is supported, installed, and active.
func Status() Info {
	switch runtime.GOOS {
	case "linux":
		return systemdStatus()
	case "darwin":
		return launchdStatus()
	default:
		return Info{
			Manager:   "unsupported",
			Supported: false,
			Reason:    fmt.Sprintf("auto-start service is not supported on %s", runtime.GOOS),
		}
	}
}

// Install creates and enables the OS auto-start service for xlocal.
func Install(opts Options) error {
	exe := opts.ExecutablePath
	if exe == "" {
		exe = sys.DetectEnv().ExecutablePath
	}
	if exe == "" {
		return errors.New("could not resolve xlocal executable path")
	}

	switch runtime.GOOS {
	case "linux":
		return installSystemd(exe, opts.ConfigFile, opts.StartNow)
	case "darwin":
		return installLaunchd(exe, opts.ConfigFile, opts.StartNow)
	default:
		return fmt.Errorf("auto-start service is not supported on %s", runtime.GOOS)
	}
}

// Uninstall disables and removes the OS auto-start service.
func Uninstall() error {
	switch runtime.GOOS {
	case "linux":
		return uninstallSystemd()
	case "darwin":
		return uninstallLaunchd()
	default:
		return fmt.Errorf("auto-start service is not supported on %s", runtime.GOOS)
	}
}

// Start starts an installed OS auto-start service.
func Start() error {
	switch runtime.GOOS {
	case "linux":
		if out, err := exec.Command("systemctl", "--user", "start", systemdUnitName).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl start failed: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	case "darwin":
		return startLaunchd()
	default:
		return fmt.Errorf("auto-start service is not supported on %s", runtime.GOOS)
	}
}

// Stop stops a running OS auto-start service without uninstalling it.
func Stop() error {
	switch runtime.GOOS {
	case "linux":
		if out, err := exec.Command("systemctl", "--user", "stop", systemdUnitName).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl stop failed: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	case "darwin":
		return stopLaunchd()
	default:
		return fmt.Errorf("auto-start service is not supported on %s", runtime.GOOS)
	}
}

// Restart restarts an installed OS auto-start service to pick up config changes.
func Restart() error {
	switch runtime.GOOS {
	case "linux":
		if out, err := exec.Command("systemctl", "--user", "restart", systemdUnitName).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl restart failed: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	case "darwin":
		return restartLaunchd()
	default:
		return fmt.Errorf("auto-start service is not supported on %s", runtime.GOOS)
	}
}

// RenderSystemdUnit returns the systemd user unit file content for xlocal.
func RenderSystemdUnit(exePath string, configFile string) string {
	return RenderSystemdUnitWithLog(exePath, configFile, "")
}

// RenderSystemdUnitWithLog returns the systemd user unit file content, optionally appending logs to logPath.
func RenderSystemdUnitWithLog(exePath string, configFile string, logPath string) string {
	execStart := quoteSystemdArg(exePath) + " run"
	if configFile != "" {
		execStart = quoteSystemdArg(exePath) + " --configfile " + quoteSystemdArg(configFile) + " run"
	}
	logLines := ""
	if logPath != "" {
		logLines = fmt.Sprintf("StandardOutput=append:%s\nStandardError=append:%s\n", logPath, logPath)
	}
	return fmt.Sprintf(`[Unit]
Description=xlocal local HTTPS reverse proxy
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%s
%sRestart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
`, execStart, logLines)
}

func quoteSystemdArg(s string) string {
	if strings.ContainsAny(s, " \t\"") {
		escaped := strings.ReplaceAll(s, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `"`, `\"`)
		return `"` + escaped + `"`
	}
	return s
}

// RenderLaunchdPlist returns the macOS LaunchAgent plist XML content for xlocal.
func RenderLaunchdPlist(exePath string, configFile string, logPath string) string {
	args := []string{exePath}
	if configFile != "" {
		args = append(args, "--configfile", configFile)
	}
	args = append(args, "run")

	var argLines strings.Builder
	for _, a := range args {
		argLines.WriteString("\t\t<string>")
		argLines.WriteString(xmlEscape(a))
		argLines.WriteString("</string>\n")
	}

	logBlock := ""
	if logPath != "" {
		escaped := xmlEscape(logPath)
		logBlock = fmt.Sprintf("\t<key>StandardOutPath</key>\n\t<string>%s</string>\n\t<key>StandardErrorPath</key>\n\t<string>%s</string>\n", escaped, escaped)
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
%s	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
%s</dict>
</plist>
`, launchdLabel, argLines.String(), logBlock)
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}

func systemdUnitPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user", systemdUnitName), nil
}

func systemdStatus() Info {
	unitPath, _ := systemdUnitPath()
	info := Info{
		Manager:  "systemd",
		UnitPath: unitPath,
	}

	if _, err := exec.LookPath("systemctl"); err != nil {
		info.Reason = "systemctl not found"
		return info
	}
	// Verify systemd user bus is reachable
	if err := exec.Command("systemctl", "--user", "show-environment").Run(); err != nil {
		info.Reason = "systemd user session is not active"
		return info
	}
	info.Supported = true

	if unitPath != "" {
		if _, err := os.Stat(unitPath); err == nil {
			info.Installed = true
		}
	}
	if out, err := exec.Command("systemctl", "--user", "is-enabled", systemdUnitName).Output(); err == nil {
		state := strings.TrimSpace(string(out))
		info.Enabled = state == "enabled" || state == "static"
	}
	if out, err := exec.Command("systemctl", "--user", "is-active", systemdUnitName).Output(); err == nil {
		info.Active = strings.TrimSpace(string(out)) == "active"
	}
	return info
}

func installSystemd(exePath string, configFile string, startNow bool) error {
	st := systemdStatus()
	if !st.Supported {
		return fmt.Errorf("cannot install systemd user service: %s", st.Reason)
	}
	unitPath, err := systemdUnitPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
		return fmt.Errorf("failed to create systemd user dir: %w", err)
	}
	logPath := sys.DaemonLogPath()
	if logPath != "" {
		_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
	}
	unit := RenderSystemdUnitWithLog(exePath, configFile, logPath)
	if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", unitPath, err)
	}
	if out, err := exec.Command("systemctl", "--user", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl daemon-reload failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	args := []string{"--user", "enable"}
	if startNow {
		// Stop standalone daemon first so systemd can bind ports 80/443 cleanly.
		_ = daemon.Kill()
		args = append(args, "--now")
	}
	args = append(args, systemdUnitName)
	if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl enable failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func uninstallSystemd() error {
	unitPath, err := systemdUnitPath()
	if err != nil {
		return err
	}
	_ = exec.Command("systemctl", "--user", "disable", "--now", systemdUnitName).Run()
	if err := os.Remove(unitPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove %s: %w", unitPath, err)
	}
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	return nil
}

func launchdPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist"), nil
}

func launchdStatus() Info {
	plistPath, _ := launchdPlistPath()
	info := Info{
		Manager:   "launchd",
		Supported: true,
		UnitPath:  plistPath,
	}
	if plistPath != "" {
		if _, err := os.Stat(plistPath); err == nil {
			info.Installed = true
			info.Enabled = true
		}
	}
	domainTarget := fmt.Sprintf("gui/%d/%s", os.Getuid(), launchdLabel)
	if err := exec.Command("launchctl", "print", domainTarget).Run(); err == nil {
		info.Active = true
	}
	return info
}

func installLaunchd(exePath string, configFile string, startNow bool) error {
	plistPath, err := launchdPlistPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return fmt.Errorf("failed to create LaunchAgents dir: %w", err)
	}
	plist := RenderLaunchdPlist(exePath, configFile, sys.DaemonLogPath())
	if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", plistPath, err)
	}
	if startNow {
		_ = daemon.Kill()
		guiDomain := "gui/" + strconv.Itoa(os.Getuid())
		_ = exec.Command("launchctl", "bootout", guiDomain, plistPath).Run()
		if out, err := exec.Command("launchctl", "bootstrap", guiDomain, plistPath).CombinedOutput(); err != nil {
			// Fallback to legacy launchctl load
			if out2, err2 := exec.Command("launchctl", "load", "-w", plistPath).CombinedOutput(); err2 != nil {
				return fmt.Errorf("launchctl failed: %w (%s / %s)", err, strings.TrimSpace(string(out)), strings.TrimSpace(string(out2)))
			}
		}
	}
	return nil
}

func uninstallLaunchd() error {
	plistPath, err := launchdPlistPath()
	if err != nil {
		return err
	}
	guiDomain := "gui/" + strconv.Itoa(os.Getuid())
	_ = exec.Command("launchctl", "bootout", guiDomain, plistPath).Run()
	_ = exec.Command("launchctl", "unload", "-w", plistPath).Run()
	if err := os.Remove(plistPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove %s: %w", plistPath, err)
	}
	return nil
}

func startLaunchd() error {
	plistPath, err := launchdPlistPath()
	if err != nil {
		return err
	}
	guiDomain := "gui/" + strconv.Itoa(os.Getuid())
	target := guiDomain + "/" + launchdLabel
	if err := exec.Command("launchctl", "kickstart", "-k", target).Run(); err == nil {
		return nil
	}
	if out, err := exec.Command("launchctl", "bootstrap", guiDomain, plistPath).CombinedOutput(); err != nil {
		if out2, err2 := exec.Command("launchctl", "load", "-w", plistPath).CombinedOutput(); err2 != nil {
			return fmt.Errorf("launchctl start failed: %w (%s / %s)", err, strings.TrimSpace(string(out)), strings.TrimSpace(string(out2)))
		}
	}
	return nil
}

func stopLaunchd() error {
	plistPath, err := launchdPlistPath()
	if err != nil {
		return err
	}
	guiDomain := "gui/" + strconv.Itoa(os.Getuid())
	if out, err := exec.Command("launchctl", "bootout", guiDomain, plistPath).CombinedOutput(); err != nil {
		if out2, err2 := exec.Command("launchctl", "unload", plistPath).CombinedOutput(); err2 != nil {
			return fmt.Errorf("launchctl stop failed: %w (%s / %s)", err, strings.TrimSpace(string(out)), strings.TrimSpace(string(out2)))
		}
	}
	return nil
}

func restartLaunchd() error {
	_ = stopLaunchd()
	return startLaunchd()
}
