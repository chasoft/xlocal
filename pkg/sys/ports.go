package sys

import (
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PortListener describes a process currently listening on a TCP port.
type PortListener struct {
	Port    int
	Address string
	Process string
	PID     int
}

// PortConflict describes a non-xlocal listener occupying port 80 or 443.
type PortConflict struct {
	Port    int
	Process string
	PID     int
}

var (
	ssUsersRe  = regexp.MustCompile(`users:\(\("([^"]+)",pid=(\d+)`)
	ignoredDev = map[string]bool{
		"xlocal":          true,
		"sshd":            true,
		"cupsd":           true,
		"systemd-resolve": true,
		"dnsmasq":         true,
		"avahi-daemon":    true,
		"docker-proxy":    false, // keep docker-proxy: often a local dev container!
	}
)

// ListeningPorts inspects local TCP listening sockets via ss (Linux) or lsof (macOS/fallback).
func ListeningPorts() ([]PortListener, error) {
	if runtime.GOOS == "linux" {
		if ssBin, err := exec.LookPath("ss"); err == nil {
			out, err := exec.Command(ssBin, "-ltnp").CombinedOutput()
			if err == nil {
				return parseSSOutput(string(out)), nil
			}
			// Fallback without -p if restricted
			out, err = exec.Command(ssBin, "-ltn").CombinedOutput()
			if err == nil {
				return parseSSOutput(string(out)), nil
			}
		}
	}
	if lsofBin, err := exec.LookPath("lsof"); err == nil {
		out, err := exec.Command(lsofBin, "-nP", "-iTCP", "-sTCP:LISTEN").CombinedOutput()
		if err == nil || len(out) > 0 {
			return parseLsofOutput(string(out)), nil
		}
	}
	return nil, nil
}

// parseSSOutput parses output from `ss -ltnp` or `ss -ltn`.
func parseSSOutput(output string) []PortListener {
	var result []PortListener
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "State") || strings.HasPrefix(line, "Netid") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		// Standard `ss -ltnp` columns:
		// State Recv-Q Send-Q Local_Address:Port Peer_Address:Port [Process]
		localAddr := fields[3]
		if fields[0] == "tcp" && len(fields) >= 5 {
			localAddr = fields[4]
		}
		addr, port, ok := splitHostPortLoose(localAddr)
		if !ok || port <= 0 {
			continue
		}
		listener := PortListener{
			Port:    port,
			Address: addr,
		}
		if m := ssUsersRe.FindStringSubmatch(line); len(m) == 3 {
			listener.Process = m[1]
			if pid, err := strconv.Atoi(m[2]); err == nil {
				listener.PID = pid
			}
		}
		result = append(result, listener)
	}
	return dedupeListeners(result)
}

// parseLsofOutput parses output from `lsof -nP -iTCP -sTCP:LISTEN`.
func parseLsofOutput(output string) []PortListener {
	var result []PortListener
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "COMMAND") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 9 {
			continue
		}
		proc := fields[0]
		pid, _ := strconv.Atoi(fields[1])
		// Find the token before "(LISTEN)" or containing ":"
		addrToken := fields[8]
		for i := len(fields) - 1; i >= 7; i-- {
			if fields[i] == "(LISTEN)" && i > 0 {
				addrToken = fields[i-1]
				break
			}
		}
		addr, port, ok := splitHostPortLoose(addrToken)
		if !ok || port <= 0 {
			continue
		}
		result = append(result, PortListener{
			Port:    port,
			Address: addr,
			Process: proc,
			PID:     pid,
		})
	}
	return dedupeListeners(result)
}

func splitHostPortLoose(s string) (string, int, bool) {
	// Strip zone IDs like %lo or %eth0
	idx := strings.LastIndex(s, ":")
	if idx == -1 || idx == len(s)-1 {
		return "", 0, false
	}
	host := strings.Trim(s[:idx], "[]")
	portStr := s[idx+1:]
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return "", 0, false
	}
	return host, port, true
}

func dedupeListeners(in []PortListener) []PortListener {
	byPort := make(map[int]PortListener, len(in))
	for _, l := range in {
		existing, ok := byPort[l.Port]
		if !ok || (existing.Process == "" && l.Process != "") {
			byPort[l.Port] = l
		}
	}
	out := make([]PortListener, 0, len(byPort))
	for _, l := range byPort {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Port < out[j].Port
	})
	return out
}

// DevPorts returns currently listening non-privileged ports likely to be local dev servers.
func DevPorts() []PortListener {
	all, err := ListeningPorts()
	if err != nil {
		return nil
	}
	var dev []PortListener
	for _, l := range all {
		if l.Port < 1024 || l.Port >= 60000 {
			continue
		}
		if ignoredDev[strings.ToLower(l.Process)] {
			continue
		}
		dev = append(dev, l)
	}
	return dev
}

// ListenerForPort returns the listener info for a specific TCP port, if known.
func ListenerForPort(port int) (PortListener, bool) {
	all, err := ListeningPorts()
	if err != nil {
		return PortListener{}, false
	}
	for _, l := range all {
		if l.Port == port {
			return l, true
		}
	}
	return PortListener{}, false
}

// CheckPrivilegedPorts checks whether ports 80 or 443 are occupied by something other than xlocal.
func CheckPrivilegedPorts(daemonPID int) []PortConflict {
	all, _ := ListeningPorts()
	byPort := make(map[int]PortListener, len(all))
	for _, l := range all {
		if l.Port == 80 || l.Port == 443 {
			byPort[l.Port] = l
		}
	}

	var conflicts []PortConflict
	for _, port := range []int{80, 443} {
		l, found := byPort[port]
		if found {
			if daemonPID > 0 && l.PID == daemonPID {
				continue
			}
			if strings.EqualFold(l.Process, "xlocal") {
				continue
			}
			// If daemon or OS service is running and ss couldn't read PID (no root), assume xlocal owns 80/443
			if daemonPID != 0 && l.PID == 0 && l.Process == "" {
				continue
			}
			conflicts = append(conflicts, PortConflict{
				Port:    port,
				Process: l.Process,
				PID:     l.PID,
			})
			continue
		}
		// Fallback probe if ss/lsof wasn't available
		if daemonPID == 0 && IsPortOpen(port, 150*time.Millisecond) {
			conflicts = append(conflicts, PortConflict{
				Port:    port,
				Process: "unknown process",
			})
		}
	}
	return conflicts
}

// IsPortOpen checks whether a local TCP server is accepting connections on 127.0.0.1 or ::1.
func IsPortOpen(port int, timeout time.Duration) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	portStr := strconv.Itoa(port)
	for _, host := range []string{"127.0.0.1", "[::1]"} {
		conn, err := net.DialTimeout("tcp", host+":"+portStr, timeout)
		if err == nil {
			_ = conn.Close()
			return true
		}
	}
	return false
}
