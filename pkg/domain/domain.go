package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// AdvisoryLevel indicates how safe a chosen local alias suffix is.
type AdvisoryLevel int

const (
	AdvisoryOK AdvisoryLevel = iota
	AdvisoryWarn
	AdvisoryDanger
)

func (l AdvisoryLevel) String() string {
	switch l {
	case AdvisoryOK:
		return "ok"
	case AdvisoryWarn:
		return "warn"
	case AdvisoryDanger:
		return "danger"
	default:
		return "unknown"
	}
}

// Assessment describes the parsed alias and any suffix/TLD guidance.
type Assessment struct {
	Raw     string
	Host    string
	Scheme  string
	Suffix  string
	Level   AdvisoryLevel
	Summary string
	Detail  string
}

// SuffixOption is a suggested TLD/suffix shown in guided prompts.
type SuffixOption struct {
	Suffix      string
	Label       string
	Description string
}

// RecommendedSuffixes returns safe local-dev suffixes in preferred order.
func RecommendedSuffixes() []SuffixOption {
	return []SuffixOption{
		{
			Suffix:      ".test",
			Label:       ".test (Recommended)",
			Description: "RFC 6761 reserved — will never become a real TLD",
		},
		{
			Suffix:      ".localhost",
			Label:       ".localhost",
			Description: "RFC 6761 reserved — always points to loopback",
		},
		{
			Suffix:      ".internal",
			Label:       ".internal",
			Description: "ICANN reserved for private/internal networks",
		},
		{
			Suffix:      ".go",
			Label:       ".go",
			Description: "Short custom suffix (not a real TLD)",
		},
	}
}

var (
	hostLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

	reservedSafeSuffixes = map[string]bool{
		".test":      true,
		".localhost": true,
		".internal":  true,
		".example":   true,
		".invalid":   true,
	}

	// Google / browser HSTS-preloaded real TLDs that force HTTPS and can collide.
	hstsPreloadSuffixes = map[string]bool{
		".dev":  true,
		".app":  true,
		".page": true,
		".new":  true,
		".foo":  true,
		".zip":  true,
		".mov":  true,
	}

	// Common public TLDs where overriding locally can conflict with real sites/cookies/HSTS.
	commonPublicSuffixes = map[string]bool{
		".com":   true,
		".org":   true,
		".net":   true,
		".io":    true,
		".co":    true,
		".ai":    true,
		".me":    true,
		".pw":    true,
		".sh":    true,
		".gg":    true,
		".xyz":   true,
		".cloud": true,
		".site":  true,
		".edu":   true,
		".gov":   true,
	}
)

// Parse splits an alias string into its scheme ("https" or "http") and lowercase host.
func Parse(raw string) (string, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", errors.New("alias cannot be empty")
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return "", "", errors.New("alias cannot contain whitespace")
	}

	scheme := "https"
	rest := trimmed
	if idx := strings.Index(rest, "://"); idx != -1 {
		s := strings.ToLower(rest[:idx])
		if s != "http" && s != "https" {
			return "", "", fmt.Errorf("unsupported scheme %q (use http:// or https://)", s)
		}
		scheme = s
		rest = rest[idx+3:]
	}

	rest = strings.TrimSuffix(rest, "/")
	if strings.Contains(rest, "/") {
		return "", "", errors.New("alias must be a hostname without a path")
	}
	if strings.Contains(rest, ":") {
		return "", "", errors.New("alias must not include a port (enter the port separately)")
	}

	host := strings.ToLower(rest)
	if host == "" {
		return "", "", errors.New("hostname cannot be empty")
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return "", "", errors.New("hostname cannot start or end with a dot")
	}
	if len(host) > 253 {
		return "", "", errors.New("hostname is too long")
	}

	labels := strings.Split(host, ".")
	for _, label := range labels {
		if !hostLabelRe.MatchString(label) {
			return "", "", fmt.Errorf("invalid hostname label %q (use lowercase letters, digits, and hyphens)", label)
		}
	}

	return scheme, host, nil
}

// ValidateAlias checks whether raw is a syntactically valid localias alias.
func ValidateAlias(raw string) error {
	_, _, err := Parse(raw)
	return err
}

// NormalizeAlias returns the canonical alias string stored in localias.yaml.
// Secure (https) aliases omit the scheme prefix; http-only aliases keep "http://".
func NormalizeAlias(raw string, secure bool) (string, error) {
	_, host, err := Parse(raw)
	if err != nil {
		return "", err
	}
	if !secure {
		return "http://" + host, nil
	}
	return host, nil
}

// DisplayURL returns the full URL (including scheme) for display or opening in a browser.
func DisplayURL(alias string) string {
	scheme, host, err := Parse(alias)
	if err != nil {
		return alias
	}
	return scheme + "://" + host
}

// Host extracts the bare hostname from an alias, falling back to raw if invalid.
func Host(alias string) string {
	_, host, err := Parse(alias)
	if err != nil {
		return alias
	}
	return host
}

// Inspect validates and evaluates an alias for suffix/TLD caveats on the given GOOS.
func Inspect(raw string, goOS string) Assessment {
	scheme, host, err := Parse(raw)
	if err != nil {
		return Assessment{
			Raw:     raw,
			Level:   AdvisoryDanger,
			Summary: "Invalid alias",
			Detail:  err.Error(),
		}
	}

	suffix := ""
	if idx := strings.LastIndex(host, "."); idx != -1 {
		suffix = host[idx:]
	}

	base := Assessment{
		Raw:    raw,
		Host:   host,
		Scheme: scheme,
		Suffix: suffix,
		Level:  AdvisoryOK,
	}

	switch {
	case suffix == "":
		base.Level = AdvisoryWarn
		base.Summary = "Bare hostname without a suffix"
		base.Detail = "Bare names work, but a suffix like .test or .go avoids browser search-bar confusion."
	case reservedSafeSuffixes[suffix]:
		base.Level = AdvisoryOK
		base.Summary = fmt.Sprintf("%s is a reserved local suffix", suffix)
		base.Detail = "Safe choice — reserved so it will never collide with a public TLD."
	case hstsPreloadSuffixes[suffix]:
		base.Level = AdvisoryDanger
		base.Summary = fmt.Sprintf("Avoid %s — real HSTS-preloaded TLD", suffix)
		base.Detail = fmt.Sprintf("%s is a real TLD with forced HTTPS (HSTS preload). Prefer .test, .localhost, .internal, or a custom suffix like .go.", suffix)
	case suffix == ".local":
		if goOS == "linux" {
			base.Level = AdvisoryWarn
			base.Summary = ".local can conflict with Avahi/mDNS on Linux"
			base.Detail = "Lookups can be slow or flaky on Linux unless you specifically want LAN mDNS broadcasting. Consider .test or .go instead."
		} else {
			base.Level = AdvisoryOK
			base.Summary = ".local broadcasts over mDNS to your LAN"
			base.Detail = "Handy for testing from a phone on the same Wi-Fi (you may need to accept the local cert on other devices)."
		}
	case commonPublicSuffixes[suffix]:
		base.Level = AdvisoryWarn
		base.Summary = fmt.Sprintf("%s is a public TLD", suffix)
		base.Detail = "Overriding a real domain can leak cookies or trigger HSTS errors. Prefer .test, .localhost, .internal, or a non-public suffix."
	default:
		base.Level = AdvisoryOK
		base.Summary = fmt.Sprintf("Custom suffix %s looks good", suffix)
		base.Detail = "Not a reserved TLD, so double-check it doesn't match a real site you visit."
	}

	return base
}
