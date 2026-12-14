package vitecfg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ProjectHint summarizes auto-detected settings for a project directory.
type ProjectHint struct {
	Dir        string
	Slug       string
	Framework  string
	Port       int
	PortSource string
	Configs    []ConfigFile
}

var (
	nonSlugRe    = regexp.MustCompile(`[^a-z0-9-]+`)
	multiDashRe  = regexp.MustCompile(`-+`)
	serverPortRe = regexp.MustCompile(`(?m)\bport\s*:\s*(\d{2,5})\b`)
	cliPortRe    = regexp.MustCompile(`(?:--port|-p)(?:=|\s+)(\d{2,5})\b`)
	envPortRe    = regexp.MustCompile(`\bPORT=(\d{2,5})\b`)
)

// InspectProject inspects a project directory to suggest a hostname slug, dev port,
// and any detected Vite/Astro config files.
func InspectProject(dir string) ProjectHint {
	abs, err := ExpandPath(dir)
	if err != nil {
		abs = dir
	}

	hint := ProjectHint{
		Dir:  abs,
		Slug: Slugify(filepath.Base(abs)),
	}

	configs, _ := Detect(abs)
	hint.Configs = configs

	if len(configs) > 0 {
		hint.Framework = string(configs[0].Kind)
		// Check for explicit `port: N` inside the detected config file.
		if data, rErr := os.ReadFile(configs[0].Path); rErr == nil {
			if p := extractConfigPort(string(data)); p > 0 {
				hint.Port = p
				hint.PortSource = configs[0].RelPath
			}
		}
	}

	// Inspect package.json for explicit dev script port or framework defaults.
	if pkgData, rErr := os.ReadFile(filepath.Join(abs, "package.json")); rErr == nil {
		var pkg struct {
			Scripts         map[string]string `json:"scripts"`
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal(pkgData, &pkg) == nil {
			if hint.Port == 0 {
				if devScript := pkg.Scripts["dev"]; devScript != "" {
					if p := extractScriptPort(devScript); p > 0 {
						hint.Port = p
						hint.PortSource = "package.json (scripts.dev)"
					}
				}
			}
			hasDep := func(name string) bool {
				_, a := pkg.Dependencies[name]
				_, b := pkg.DevDependencies[name]
				return a || b
			}
			if hint.Framework == "" {
				switch {
				case hasDep("astro"):
					hint.Framework = "astro"
				case hasDep("vite") || hasDep("@sveltejs/kit"):
					hint.Framework = "vite"
				case hasDep("next"):
					hint.Framework = "next"
				case hasDep("nuxt"):
					hint.Framework = "nuxt"
				}
			}
		}
	}

	// Framework default port fallback.
	if hint.Port == 0 {
		switch hint.Framework {
		case "astro":
			hint.Port = 4321
			hint.PortSource = "Astro default"
		case "vite":
			hint.Port = 5173
			hint.PortSource = "Vite default"
		case "next", "nuxt":
			hint.Port = 3000
			hint.PortSource = hint.Framework + " default"
		}
	}

	return hint
}

// Slugify converts a directory name into a clean lowercase hostname label (max 63 chars per RFC 1035).
func Slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, "_", "-")
	s = nonSlugRe.ReplaceAllString(s, "-")
	s = multiDashRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 63 {
		s = strings.TrimRight(s[:63], "-")
	}
	if s == "" {
		return "app"
	}
	return s
}

func extractConfigPort(src string) int {
	toks := tokenize(src)
	rootStart, rootEnd, ok := findRootConfigObject(toks)
	if !ok {
		return 0
	}
	serverStart, serverEnd, hasServer := findObjectProperty(toks, rootStart, rootEnd, "server")
	if !hasServer {
		return 0
	}
	sub := src[toks[serverStart].start:toks[serverEnd].end]
	if m := serverPortRe.FindStringSubmatch(sub); len(m) == 2 {
		if p, err := strconv.Atoi(m[1]); err == nil && p >= 1 && p <= 65535 {
			return p
		}
	}
	return 0
}

func extractScriptPort(script string) int {
	for _, re := range []*regexp.Regexp{cliPortRe, envPortRe} {
		if m := re.FindStringSubmatch(script); len(m) == 2 {
			if p, err := strconv.Atoi(m[1]); err == nil && p >= 1 && p <= 65535 {
				return p
			}
		}
	}
	return 0
}
