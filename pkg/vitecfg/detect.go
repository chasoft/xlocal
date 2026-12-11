package vitecfg

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Kind identifies the framework config format.
type Kind string

const (
	KindVite  Kind = "vite"
	KindAstro Kind = "astro"
)

// ConfigFile represents a discovered Vite or Astro configuration file.
type ConfigFile struct {
	Path    string
	RelPath string
	Kind    Kind
}

var (
	astroNames = []string{
		"astro.config.mjs",
		"astro.config.ts",
		"astro.config.mts",
		"astro.config.js",
		"astro.config.cjs",
	}
	viteNames = []string{
		"vite.config.ts",
		"vite.config.mts",
		"vite.config.js",
		"vite.config.mjs",
		"vite.config.cjs",
	}
	skipDirs = map[string]bool{
		".git":         true,
		"node_modules": true,
		"dist":         true,
		"build":        true,
		".next":        true,
		".nuxt":        true,
		".svelte-kit":  true,
		".astro":       true,
		"vendor":       true,
		"target":       true,
		".cache":       true,
	}
)

// ExpandPath resolves ~ and converts path to an absolute clean path.
func ExpandPath(p string) (string, error) {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		trimmed = "."
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if trimmed == "~" {
			trimmed = home
		} else {
			trimmed = filepath.Join(home, trimmed[2:])
		}
	}
	return filepath.Abs(trimmed)
}

// Detect finds Vite or Astro config files in targetPath (file or repo directory).
// Direct root configs are checked first; if none are found, it searches subdirectories up to depth 3.
func Detect(targetPath string) ([]ConfigFile, error) {
	abs, err := ExpandPath(targetPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("cannot access %s: %w", abs, err)
	}

	if !info.IsDir() {
		kind, ok := classifyFilename(filepath.Base(abs))
		if !ok {
			return nil, fmt.Errorf("%s is not a recognized Vite or Astro config file", abs)
		}
		return []ConfigFile{{
			Path:    abs,
			RelPath: filepath.Base(abs),
			Kind:    kind,
		}}, nil
	}

	// Check root directory first (Astro prioritized over Vite if both exist,
	// since Astro manages Vite's server.allowedHosts at top level).
	var found []ConfigFile
	for _, name := range astroNames {
		p := filepath.Join(abs, name)
		if st, sErr := os.Stat(p); sErr == nil && !st.IsDir() {
			found = append(found, ConfigFile{Path: p, RelPath: name, Kind: KindAstro})
		}
	}
	for _, name := range viteNames {
		p := filepath.Join(abs, name)
		if st, sErr := os.Stat(p); sErr == nil && !st.IsDir() {
			found = append(found, ConfigFile{Path: p, RelPath: name, Kind: KindVite})
		}
	}
	if len(found) > 0 {
		return found, nil
	}

	// Fallback: search monorepo subdirectories up to depth 3.
	const maxDepth = 3
	err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == abs {
			return nil
		}
		rel, rErr := filepath.Rel(abs, path)
		if rErr != nil {
			return nil
		}
		depth := strings.Count(rel, string(filepath.Separator)) + 1
		if d.IsDir() {
			if skipDirs[d.Name()] || depth > maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if kind, ok := classifyFilename(d.Name()); ok {
			found = append(found, ConfigFile{
				Path:    path,
				RelPath: rel,
				Kind:    kind,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(found, func(i, j int) bool {
		if found[i].RelPath != found[j].RelPath {
			return found[i].RelPath < found[j].RelPath
		}
		return found[i].Kind < found[j].Kind
	})
	return found, nil
}

func classifyFilename(name string) (Kind, bool) {
	for _, n := range astroNames {
		if name == n {
			return KindAstro, true
		}
	}
	for _, n := range viteNames {
		if name == n {
			return KindVite, true
		}
	}
	return "", false
}
