package sys

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// FirefoxTrustInfo summarizes whether Firefox is installed and trusts the OS root CA store.
type FirefoxTrustInfo struct {
	Installed  bool
	Trusted    bool
	PolicyPath string
	Detail     string
}

// CheckFirefoxTrust inspects whether Firefox is installed and configured to trust system root CAs.
func CheckFirefoxTrust() FirefoxTrustInfo {
	info := FirefoxTrustInfo{
		PolicyPath: defaultFirefoxPolicyPath(),
	}

	if !isFirefoxInstalled() {
		return info
	}
	info.Installed = true

	// 1. Check enterprise policy files (works for apt, tarball, and Ubuntu Snap Firefox).
	for _, p := range candidateFirefoxPolicyPaths() {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if policyHasImportEnterpriseRoots(data) {
			info.Trusted = true
			info.PolicyPath = p
			info.Detail = "Enabled via " + p
			return info
		}
	}

	// 2. Check Firefox user profiles' prefs.js for security.enterprise_roots.enabled = true.
	if profileHasEnterpriseRootsEnabled() {
		info.Trusted = true
		info.Detail = "Enabled in Firefox profile (security.enterprise_roots.enabled = true)"
		return info
	}

	info.Detail = fmt.Sprintf("Firefox uses its own cert store by default; write ImportEnterpriseRoots policy to %s (then restart Firefox).", info.PolicyPath)
	return info
}

// MergeFirefoxPolicy merges Certificates.ImportEnterpriseRoots = true into an existing policies.json payload
// without clobbering other policies.
func MergeFirefoxPolicy(existing []byte) ([]byte, error) {
	root := make(map[string]any)
	trimmed := bytes.TrimSpace(existing)
	if len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &root); err != nil {
			return nil, fmt.Errorf("failed to parse existing Firefox policies.json: %w", err)
		}
	}

	policies, ok := root["policies"].(map[string]any)
	if !ok || policies == nil {
		policies = make(map[string]any)
		root["policies"] = policies
	}

	certs, ok := policies["Certificates"].(map[string]any)
	if !ok || certs == nil {
		certs = make(map[string]any)
		policies["Certificates"] = certs
	}
	certs["ImportEnterpriseRoots"] = true

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// FirefoxPolicyInstallCommand builds an *exec.Cmd that safely installs the merged policies.json via sudo.
func FirefoxPolicyInstallCommand(policyPath string) (*exec.Cmd, error) {
	if policyPath == "" {
		policyPath = defaultFirefoxPolicyPath()
	}
	existing, _ := os.ReadFile(policyPath)
	merged, err := MergeFirefoxPolicy(existing)
	if err != nil {
		return nil, err
	}
	script := `mkdir -p "$(dirname "$1")" && printf '%s' "$2" > "$1" && chmod 644 "$1"`
	return exec.Command("sudo", "sh", "-c", script, "--", policyPath, string(merged)), nil
}

func policyHasImportEnterpriseRoots(data []byte) bool {
	var parsed struct {
		Policies struct {
			Certificates struct {
				ImportEnterpriseRoots bool `json:"ImportEnterpriseRoots"`
			} `json:"Certificates"`
		} `json:"policies"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return false
	}
	return parsed.Policies.Certificates.ImportEnterpriseRoots
}

func defaultFirefoxPolicyPath() string {
	if runtime.GOOS == "darwin" {
		return "/Applications/Firefox.app/Contents/Resources/distribution/policies.json"
	}
	return "/etc/firefox/policies/policies.json"
}

func candidateFirefoxPolicyPaths() []string {
	if runtime.GOOS == "darwin" {
		return []string{
			"/Applications/Firefox.app/Contents/Resources/distribution/policies.json",
		}
	}
	return []string{
		"/etc/firefox/policies/policies.json",
		"/usr/lib/firefox/distribution/policies.json",
		"/usr/lib/firefox-esr/distribution/policies.json",
	}
}

func isFirefoxInstalled() bool {
	if runtime.GOOS == "darwin" {
		if _, err := os.Stat("/Applications/Firefox.app"); err == nil {
			return true
		}
		return false
	}
	for _, bin := range []string{"firefox", "firefox-esr"} {
		if _, err := exec.LookPath(bin); err == nil {
			return true
		}
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		"/snap/bin/firefox",
		filepath.Join(home, ".mozilla", "firefox"),
		filepath.Join(home, "snap", "firefox", "common", ".mozilla", "firefox"),
	} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func profileHasEnterpriseRootsEnabled() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	var globs []string
	if runtime.GOOS == "darwin" {
		globs = []string{
			filepath.Join(home, "Library", "Application Support", "Firefox", "Profiles", "*", "prefs.js"),
		}
	} else {
		globs = []string{
			filepath.Join(home, ".mozilla", "firefox", "*", "prefs.js"),
			filepath.Join(home, "snap", "firefox", "common", ".mozilla", "firefox", "*", "prefs.js"),
		}
	}
	for _, pattern := range globs {
		matches, _ := filepath.Glob(pattern)
		for _, m := range matches {
			data, rErr := os.ReadFile(m)
			if rErr != nil {
				continue
			}
			if strings.Contains(string(data), `user_pref("security.enterprise_roots.enabled", true);`) {
				return true
			}
		}
	}
	return false
}
