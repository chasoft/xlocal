package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/adrg/xdg"
	"github.com/caddyserver/caddy/v2/caddyconfig"
	"github.com/caddyserver/caddy/v2/caddyconfig/httpcaddyfile"
	"github.com/go-yaml/yaml"
)

type Config struct {
	Path    string
	Entries []Entry
}

// PathRoute maps a URL path prefix (e.g. "/api/*" or "/") to a local port.
type PathRoute struct {
	Path string
	Port int
}

type Entry struct {
	Alias  string
	Port   int
	Routes []PathRoute
}

// IsMultiRoute returns true if this alias uses path-based routing to multiple services.
func (entry Entry) IsMultiRoute() bool {
	return len(entry.Routes) > 0
}

// PrimaryPort returns the main port for this alias (either Port, the "/" route, or the first route).
func (entry Entry) PrimaryPort() int {
	if !entry.IsMultiRoute() {
		return entry.Port
	}
	for _, r := range entry.Routes {
		if r.Path == "/" || r.Path == "/*" {
			return r.Port
		}
	}
	return entry.Routes[0].Port
}

// Ports returns all unique ports referenced by this alias.
func (entry Entry) Ports() []int {
	if !entry.IsMultiRoute() {
		if entry.Port == 0 {
			return nil
		}
		return []int{entry.Port}
	}
	seen := make(map[int]bool, len(entry.Routes))
	ports := make([]int, 0, len(entry.Routes))
	for _, r := range entry.Routes {
		if r.Port > 0 && !seen[r.Port] {
			seen[r.Port] = true
			ports = append(ports, r.Port)
		}
	}
	return ports
}

// TargetSummary returns a compact string describing target port(s) (e.g. "3512" or "/ -> 5173, /api/* -> 8080").
func (entry Entry) TargetSummary() string {
	if !entry.IsMultiRoute() {
		return strconv.Itoa(entry.Port)
	}
	parts := make([]string, 0, len(entry.Routes))
	for _, r := range entry.Routes {
		parts = append(parts, fmt.Sprintf("%s -> %d", r.Path, r.Port))
	}
	return strings.Join(parts, ", ")
}

// TargetDisplay returns a display string for the TUI (e.g. "localhost:3512" or "/ -> :5173, /api/* -> :8080").
func (entry Entry) TargetDisplay() string {
	if !entry.IsMultiRoute() {
		return fmt.Sprintf("localhost:%d", entry.Port)
	}
	parts := make([]string, 0, len(entry.Routes))
	for _, r := range entry.Routes {
		parts = append(parts, fmt.Sprintf("%s -> :%d", r.Path, r.Port))
	}
	return strings.Join(parts, ", ")
}

// NormalizeRoutePath canonicalizes a path prefix for Caddy handle_path routing.
func NormalizeRoutePath(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" || p == "/" || p == "/*" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if !strings.HasSuffix(p, "*") {
		p = strings.TrimRight(p, "/") + "/*"
	}
	return p
}

// SetRoute adds or updates a single path route on an existing or new alias.
func (c *Config) SetRoute(alias string, routePath string, port int) bool {
	normPath := NormalizeRoutePath(routePath)
	for i, existing := range c.Entries {
		if existing.Alias != alias {
			continue
		}
		// Promote existing single-port entry to multi-route with "/" preserving its previous port.
		routes := existing.Routes
		if len(routes) == 0 && existing.Port > 0 {
			routes = []PathRoute{{Path: "/", Port: existing.Port}}
		}
		replaced := false
		for j, r := range routes {
			if NormalizeRoutePath(r.Path) == normPath {
				routes[j] = PathRoute{Path: normPath, Port: port}
				replaced = true
				break
			}
		}
		if !replaced {
			routes = append(routes, PathRoute{Path: normPath, Port: port})
		}
		c.Entries[i] = Entry{
			Alias:  alias,
			Routes: routes,
		}
		return true
	}

	c.Entries = append(c.Entries, Entry{
		Alias:  alias,
		Routes: []PathRoute{{Path: normPath, Port: port}},
	})
	return false
}

// Set will add or update the existing list of entries. If there is
// already an entry with the same upstream/alias, its downstream/port will be
// updated. If there is not already an entry with the same upstream/alias,
// the new entry will be added to the list.
//
// Returns `true` if an existing entry was updated, `false` if the entry
// was added.
func (c *Config) Set(d Entry) bool {
	for i, existing := range c.Entries {
		if existing.Alias == d.Alias {
			c.Entries[i] = d
			return true
		}
	}
	c.Entries = append(c.Entries, d)
	return false
}

// Import merges the entries from another config into the current one.
// It returns the entries that were added and updated.
func (c *Config) Import(other *Config) (added []Entry, updated []Entry) {
	for _, entry := range other.Entries {
		if c.Set(entry) {
			updated = append(updated, entry)
		} else {
			added = append(added, entry)
		}
	}
	return added, updated
}

// Remove removes all entries from the config that match
// any of the specified aliases.
func (c *Config) Remove(aliases ...string) []Entry {
	var removed []Entry
	previous := c.Entries
	c.Clear()
	for _, d := range previous {
		shouldRemove := false
		for _, alias := range aliases {
			if d.Alias == alias {
				shouldRemove = true
				break
			}
		}
		if shouldRemove {
			removed = append(removed, d)
		} else {
			c.Set(d)
		}
	}
	return removed
}

// Clear removes all entries from the config.
func (c *Config) Clear() []Entry {
	removed := c.Entries
	c.Entries = []Entry{}
	return removed
}

// Save writes the config to disk.
func (c *Config) Save() error {
	entries := yaml.MapSlice{}
	for _, d := range c.Entries {
		if d.IsMultiRoute() {
			routeMap := yaml.MapSlice{}
			for _, r := range d.Routes {
				routeMap = append(routeMap, yaml.MapItem{
					Key:   r.Path,
					Value: r.Port,
				})
			}
			entries = append(entries, yaml.MapItem{
				Key:   d.Alias,
				Value: routeMap,
			})
		} else {
			entries = append(entries, yaml.MapItem{
				Key:   d.Alias,
				Value: d.Port,
			})
		}
	}
	bytes := []byte(strings.TrimSpace(`
# localias config file syntax
#
# 	alias: port
#
# for example,
#
#   bareTLD: 9003 # serves over https and http
#   implicitly_secure.test: 9002 # serves over https and http
#   https://explicit_secure.test: 9000 # serves over https and http
#   http://explicit_insecure.test: 9001 # serves over http only
#
# multi-service path routing:
#
#   myapp.test:
#     /: 5173
#     /api/*: 8080
#
	`) + "\n")
	if len(entries) != 0 {
		entryBytes, err := yaml.Marshal(entries)
		if err != nil {
			return err
		}
		bytes = append(bytes, entryBytes...)
	}
	return os.WriteFile(c.Path, bytes, 0o644)
}

func (Config) CaddyStatePath() string {
	path, err := xdg.StateFile("localias/caddy")
	if err != nil {
		panic(err)
	}
	path, err = filepath.Abs(path)
	if err != nil {
		panic(err)
	}
	return path
}

func (c Config) Caddyfile() string {
	path := c.CaddyStatePath()
	global := fmt.Sprintf(strings.TrimSpace(`
{
	admin off
	persist_config off
	local_certs
	ocsp_stapling off
	storage file_system "%s"

	pki {
		ca local {
			name "Localias"
			root_cn "Localias Root"
			intermediate_cn "Localias Intermediate"
		}
	}

}
`), path)
	blocks := []string{global}
	for _, x := range c.Entries {
		blocks = append(blocks, x.Caddyfile())
	}
	// extra newline prevents "caddy fmt" warning in logs
	return strings.Join(blocks, "\n") + "\n"
}

func (c Config) CaddyJSON() ([]byte, []caddyconfig.Warning, error) {
	caddyfile := c.Caddyfile()
	cfgAdapter := caddyconfig.GetAdapter("caddyfile")
	if cfgAdapter == nil {
		return nil, nil, fmt.Errorf("failed to load caddyfile adapater")
	}
	cfgJSON, warnings, err := cfgAdapter.Adapt([]byte(caddyfile), map[string]any{
		"filename": "Caddyfile",
	})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse configuration: %w", err)
	}
	return cfgJSON, warnings, nil
}

func (entry Entry) String() string {
	if entry.IsMultiRoute() {
		return fmt.Sprintf("%s: %s", entry.Alias, entry.TargetSummary())
	}
	return fmt.Sprintf("%s: %d", entry.Alias, entry.Port)
}

func (entry Entry) Host() string {
	a, _ := httpcaddyfile.ParseAddress(entry.Alias)
	return a.Host
}

func (entry Entry) Caddyfile() string {
	tls := "# tls disabled"
	a, _ := httpcaddyfile.ParseAddress(entry.Alias)
	// If no scheme is given, default to https.
	if a.Scheme == "" {
		a.Scheme = "https"
	}
	if a.Scheme == "https" {
		tls = strings.TrimSpace(`
	tls {
		on_demand
		issuer internal {
			ca local
		}
	}
`)
	}

	if !entry.IsMultiRoute() {
		return fmt.Sprintf(strings.TrimSpace(`
%s {
	reverse_proxy localhost:%d
	%s
}
	`), entry.Alias, entry.Port, tls)
	}

	var specific []PathRoute
	var defaultRoute *PathRoute
	for _, r := range entry.Routes {
		norm := NormalizeRoutePath(r.Path)
		if norm == "/" {
			cp := PathRoute{Path: "/", Port: r.Port}
			defaultRoute = &cp
		} else {
			specific = append(specific, PathRoute{Path: norm, Port: r.Port})
		}
	}
	// Longer prefixes first so /api/v2/* takes precedence over /api/*
	sort.SliceStable(specific, func(i, j int) bool {
		return len(specific[i].Path) > len(specific[j].Path)
	})

	var handlers strings.Builder
	for _, r := range specific {
		fmt.Fprintf(&handlers, "\thandle_path %s {\n\t\treverse_proxy localhost:%d\n\t}\n", r.Path, r.Port)
	}
	if defaultRoute != nil {
		fmt.Fprintf(&handlers, "\thandle {\n\t\treverse_proxy localhost:%d\n\t}\n", defaultRoute.Port)
	}

	return fmt.Sprintf("%s {\n%s\t%s\n}", entry.Alias, handlers.String(), tls)
}
