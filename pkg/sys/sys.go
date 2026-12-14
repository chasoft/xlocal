package sys

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/adrg/xdg"
	"github.com/alessio/shellescape"
	"golang.org/x/term"

	"github.com/chasoft/xlocal/pkg/wsl"
)

// EnvInfo summarizes the current OS and xlocal binary environment.
type EnvInfo struct {
	OS             string
	Arch           string
	IsWSL          bool
	IsRoot         bool
	ExecutablePath string
}

// DetectEnv returns information about the current runtime environment.
func DetectEnv() EnvInfo {
	exe, err := os.Executable()
	if err == nil {
		if resolved, rErr := filepath.EvalSymlinks(exe); rErr == nil {
			exe = resolved
		}
	}
	isWSL := false
	if runtime.GOOS == "linux" {
		isWSL = detectWSL()
	}
	return EnvInfo{
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		IsWSL:          isWSL,
		IsRoot:         os.Geteuid() == 0,
		ExecutablePath: exe,
	}
}

func detectWSL() bool {
	// Fast check without spawning a shell first; fall back to pkg/wsl.
	if data, err := os.ReadFile("/proc/version"); err == nil {
		lower := strings.ToLower(string(data))
		if strings.Contains(lower, "microsoft") || strings.Contains(lower, "wsl") {
			return true
		}
		return false
	}
	return wsl.IsWSL()
}

// IsTTY returns true when both stdin and stdout are attached to an interactive terminal.
func IsTTY() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

// NeedsSetcap reports whether Linux cap_net_bind_service is needed for binding 80/443.
func NeedsSetcap(env EnvInfo) bool {
	return env.OS == "linux" && !env.IsRoot
}

// HasBindCapability checks whether binaryPath has cap_net_bind_service enabled.
// Returns (ok, rawDetail, err).
func HasBindCapability(binaryPath string) (bool, string, error) {
	if runtime.GOOS != "linux" {
		return true, "not required on " + runtime.GOOS, nil
	}
	if os.Geteuid() == 0 {
		return true, "running as root", nil
	}
	if binaryPath == "" {
		return false, "", errors.New("could not determine executable path")
	}

	getcapBin := findAdminBinary("getcap")
	if getcapBin == "" {
		return false, "getcap not found", errors.New("getcap command not found (install libcap2-bin)")
	}

	out, err := exec.Command(getcapBin, binaryPath).CombinedOutput()
	if err != nil {
		return false, strings.TrimSpace(string(out)), fmt.Errorf("getcap failed: %w", err)
	}
	raw := strings.TrimSpace(string(out))
	return parseGetcapOutput(raw), raw, nil
}

func parseGetcapOutput(output string) bool {
	lower := strings.ToLower(output)
	if !strings.Contains(lower, "cap_net_bind_service") {
		return false
	}
	// Handle formats like:
	//   /usr/local/bin/xlocal cap_net_bind_service=ep
	//   /usr/local/bin/xlocal = cap_net_bind_service+ep
	//   /usr/local/bin/xlocal cap_net_bind_service=eip
	idx := strings.Index(lower, "cap_net_bind_service")
	rest := lower[idx+len("cap_net_bind_service"):]
	// Cut at whitespace or comma
	for i, r := range rest {
		if r == ' ' || r == '\t' || r == ',' || r == '\n' {
			rest = rest[:i]
			break
		}
	}
	return strings.Contains(rest, "e") && strings.Contains(rest, "p")
}

// SetcapCommand returns an *exec.Cmd that grants cap_net_bind_service via sudo.
func SetcapCommand(binaryPath string) *exec.Cmd {
	setcapBin := findAdminBinary("setcap")
	if setcapBin == "" {
		setcapBin = "setcap"
	}
	return exec.Command("sudo", setcapBin, "cap_net_bind_service=+ep", binaryPath)
}

// SetcapCommandString returns the human-readable shell command for setting capabilities.
func SetcapCommandString(binaryPath string) string {
	return fmt.Sprintf("sudo setcap 'cap_net_bind_service=+ep' %s", shellescape.Quote(binaryPath))
}

// findAdminBinary searches PATH and common sbin directories for system utilities like getcap/setcap.
func findAdminBinary(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, dir := range []string{"/usr/sbin", "/sbin", "/usr/local/sbin"} {
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// RootCertPath returns the path to Caddy's xlocal local root CA certificate.
func RootCertPath(caddyStatePath string) string {
	return filepath.Join(caddyStatePath, "pki", "authorities", "local", "root.crt")
}

// RootCertExists returns true if the xlocal root CA file exists on disk.
func RootCertExists(caddyStatePath string) bool {
	info, err := os.Stat(RootCertPath(caddyStatePath))
	return err == nil && !info.IsDir()
}

// DaemonLogPath returns the path to the xlocal daemon log file.
func DaemonLogPath() string {
	p, err := xdg.StateFile("xlocal/daemon.log")
	if err != nil {
		return ""
	}
	return p
}

// ReadTailLogs returns up to maxLines from the end of the daemon log file.
func ReadTailLogs(maxLines int) (string, error) {
	path := DaemonLogPath()
	if path == "" {
		return "", errors.New("could not resolve daemon log path")
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "(no daemon logs yet — start the proxy to generate logs)", nil
		}
		return "", err
	}
	defer f.Close()

	// Cap read to the trailing 256KB so large log files stay fast and bounded in memory.
	const maxReadBytes int64 = 256 * 1024
	truncatedHead := false
	if info, sErr := f.Stat(); sErr == nil && info.Size() > maxReadBytes {
		if _, seekErr := f.Seek(info.Size()-maxReadBytes, io.SeekStart); seekErr == nil {
			truncatedHead = true
		}
	}

	data, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return "(daemon log is empty)", nil
	}
	if truncatedHead {
		if nl := bytes.IndexByte(data, '\n'); nl != -1 {
			data = data[nl+1:]
		}
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	// Allow long log lines (up to 512KB)
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
	lines := make([]string, 0, maxLines)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n"), nil
}

// OpenBrowser opens url in the user's default browser.
func OpenBrowser(url string) error {
	env := DetectEnv()
	var cmd *exec.Cmd
	switch {
	case env.IsWSL:
		if _, err := exec.LookPath("wslview"); err == nil {
			cmd = exec.Command("wslview", url)
		} else {
			cmd = exec.Command("cmd.exe", "/c", "start", "", url)
		}
	case env.OS == "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// SelfCommand builds an *exec.Cmd targeting the current xlocal binary with optional --configfile.
func SelfCommand(configFile string, args ...string) *exec.Cmd {
	exe, err := os.Executable()
	if err != nil {
		exe = "xlocal"
	}
	fullArgs := make([]string, 0, len(args)+2)
	if configFile != "" {
		fullArgs = append(fullArgs, "--configfile", configFile)
	}
	fullArgs = append(fullArgs, args...)
	return exec.Command(exe, fullArgs...)
}
