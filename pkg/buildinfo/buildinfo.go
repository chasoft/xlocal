package buildinfo

import (
	"fmt"
	"strings"
)

// Version and Commit are populated at build time via ldflags.
var (
	Version = "v0.9.0"  //nolint:gochecknoglobals
	Commit  = "unknown" //nolint:gochecknoglobals
)

// Short returns the human-facing version for the TUI and CLI, falling back to
// "dev" when the binary was built without ldflags.
func Short() string {
	v := strings.TrimSpace(Version)
	if v == "" || v == "unknown" {
		return "dev"
	}
	return v
}

// String returns the full version+commit identifier used by `xlocal --version`.
func String() string {
	return fmt.Sprintf("%s+commit.%s", Short(), Commit)
}
