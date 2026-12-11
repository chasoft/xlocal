package prefs

import (
	"os"
	"strings"

	"github.com/adrg/xdg"
	"github.com/go-yaml/yaml"

	"github.com/peterldowns/localias/pkg/domain"
)

// Prefs stores user-level CLI/TUI preferences separately from localias.yaml
// so team-shared .localias.yaml files stay clean.
type Prefs struct {
	DefaultSuffix string `yaml:"default_suffix,omitempty"`
}

// Path returns the default preferences file path under XDG_CONFIG_HOME.
func Path() (string, error) {
	return xdg.ConfigFile("localias-prefs.yaml")
}

// Load reads user preferences from disk, honoring LOCALIAS_SUFFIX if set.
func Load() Prefs {
	var p Prefs
	if path, err := Path(); err == nil {
		if loaded, lErr := LoadFrom(path); lErr == nil {
			p = loaded
		}
	}
	if envSuffix := strings.TrimSpace(os.Getenv("LOCALIAS_SUFFIX")); envSuffix != "" {
		p.DefaultSuffix = NormalizeSuffix(envSuffix)
	}
	return p
}

// LoadFrom reads preferences from a specific YAML path.
func LoadFrom(path string) (Prefs, error) {
	var p Prefs
	data, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := yaml.Unmarshal(data, &p); err != nil {
		return p, err
	}
	if p.DefaultSuffix != "" {
		p.DefaultSuffix = NormalizeSuffix(p.DefaultSuffix)
	}
	return p, nil
}

// SaveTo writes preferences to a specific YAML path.
func SaveTo(path string, p Prefs) error {
	if p.DefaultSuffix != "" {
		p.DefaultSuffix = NormalizeSuffix(p.DefaultSuffix)
	}
	data, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// SaveDefaultSuffix updates the user's preferred suffix on disk.
func SaveDefaultSuffix(suffix string) error {
	norm := NormalizeSuffix(suffix)
	if norm == "" {
		return nil
	}
	path, err := Path()
	if err != nil {
		return err
	}
	p, _ := LoadFrom(path)
	p.DefaultSuffix = norm
	return SaveTo(path, p)
}

// EffectiveDefaultSuffix returns the best default suffix using:
// 1. LOCALIAS_SUFFIX / saved localias-prefs.yaml
// 2. Most common suffix already used in aliases
// 3. ".test" fallback
func EffectiveDefaultSuffix(existingAliases []string) string {
	p := Load()
	if p.DefaultSuffix != "" {
		return p.DefaultSuffix
	}
	if inferred := InferSuffixFromAliases(existingAliases); inferred != "" {
		return inferred
	}
	return ".test"
}

// InferSuffixFromAliases picks the most frequently used suffix among existing aliases.
func InferSuffixFromAliases(aliases []string) string {
	counts := make(map[string]int)
	best := ""
	bestCount := 0
	for _, raw := range aliases {
		host := domain.Host(raw)
		idx := strings.LastIndex(host, ".")
		if idx == -1 {
			continue
		}
		suffix := host[idx:]
		counts[suffix]++
		if counts[suffix] > bestCount {
			best = suffix
			bestCount = counts[suffix]
		}
	}
	return best
}

// NormalizeSuffix ensures a suffix is lowercase and starts with a dot (e.g. "go" -> ".go").
func NormalizeSuffix(s string) string {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return ""
	}
	if !strings.HasPrefix(trimmed, ".") {
		return "." + trimmed
	}
	return trimmed
}
