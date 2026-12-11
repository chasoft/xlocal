package vitecfg

import (
	"fmt"
	"strings"
)

// FormatPreview returns a compact, readable line-by-line diff preview between oldContent and newContent.
func FormatPreview(oldContent string, newContent string) string {
	if oldContent == newContent {
		return "(no changes)"
	}

	oldLines := strings.Split(oldContent, "\n")
	newLines := strings.Split(newContent, "\n")

	// Find common prefix and suffix to isolate the changed hunk cleanly.
	prefix := 0
	for prefix < len(oldLines) && prefix < len(newLines) && oldLines[prefix] == newLines[prefix] {
		prefix++
	}

	oldEnd := len(oldLines)
	newEnd := len(newLines)
	for oldEnd > prefix && newEnd > prefix && oldLines[oldEnd-1] == newLines[newEnd-1] {
		oldEnd--
		newEnd--
	}

	const ctx = 2
	ctxStart := prefix - ctx
	if ctxStart < 0 {
		ctxStart = 0
	}
	ctxEndNew := newEnd + ctx
	if ctxEndNew > len(newLines) {
		ctxEndNew = len(newLines)
	}

	var b strings.Builder
	for i := ctxStart; i < prefix; i++ {
		fmt.Fprintf(&b, "  %3d | %s\n", i+1, oldLines[i])
	}
	for i := prefix; i < oldEnd; i++ {
		fmt.Fprintf(&b, "- %3d | %s\n", i+1, oldLines[i])
	}
	for i := prefix; i < newEnd; i++ {
		fmt.Fprintf(&b, "+ %3d | %s\n", i+1, newLines[i])
	}
	for i := newEnd; i < ctxEndNew; i++ {
		fmt.Fprintf(&b, "  %3d | %s\n", i+1, newLines[i])
	}
	return strings.TrimRight(b.String(), "\n")
}
