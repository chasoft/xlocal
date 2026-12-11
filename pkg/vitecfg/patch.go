package vitecfg

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"
)

// PatchResult describes the outcome of computing an allowedHosts update.
type PatchResult struct {
	FilePath       string
	HostEntry      string
	AlreadyAllowed bool
	Reason         string
	Changed        bool
	OldContent     string
	NewContent     string
}

// HostEntryFor returns either the exact host ("anh.go") or wildcard suffix (".go").
func HostEntryFor(host string, wildcard bool) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if !wildcard {
		return h
	}
	if idx := strings.LastIndex(h, "."); idx != -1 {
		return h[idx:]
	}
	return h
}

// PlanFile reads path and computes the updated config content without writing to disk.
func PlanFile(path string, hostEntry string) (PatchResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return PatchResult{}, fmt.Errorf("failed to read %s: %w", path, err)
	}
	res, err := PatchContent(string(raw), hostEntry)
	if err != nil {
		return res, err
	}
	res.FilePath = path
	return res, nil
}

// ApplyResult writes a planned PatchResult back to disk, preserving original permissions.
func ApplyResult(res PatchResult) error {
	if !res.Changed || res.FilePath == "" {
		return nil
	}
	perm := os.FileMode(0o644)
	if info, err := os.Stat(res.FilePath); err == nil {
		perm = info.Mode().Perm()
	}
	return os.WriteFile(res.FilePath, []byte(res.NewContent), perm)
}

// PatchContent updates JS/TS Vite or Astro config source to allow hostEntry in server.allowedHosts.
func PatchContent(src string, hostEntry string) (PatchResult, error) {
	hostEntry = strings.ToLower(strings.TrimSpace(hostEntry))
	res := PatchResult{
		HostEntry:  hostEntry,
		OldContent: src,
		NewContent: src,
	}
	if hostEntry == "" {
		return res, errors.New("host entry cannot be empty")
	}

	toks := tokenize(src)
	rootStart, rootEnd, ok := findRootConfigObject(toks)
	if !ok {
		return res, errors.New("could not locate an object literal in the exported Vite/Astro config")
	}

	quote := detectQuoteStyle(src)
	indentUnit := detectIndentUnit(src)

	// 1. Look for top-level `server: { ... }` inside the root config object.
	serverObjStart, serverObjEnd, hasServer := findObjectProperty(toks, rootStart, rootEnd, "server")

	// Also check if Astro config already has `vite: { server: { allowedHosts: ... } }` when top-level `server` is absent.
	if !hasServer {
		if viteStart, viteEnd, hasVite := findObjectProperty(toks, rootStart, rootEnd, "vite"); hasVite {
			if vsStart, vsEnd, hasVS := findObjectProperty(toks, viteStart, viteEnd, "server"); hasVS {
				if valStart, valEnd, hasAH := findPropertyValue(toks, vsStart, vsEnd, "allowedHosts"); hasAH {
					return patchAllowedHostsValue(src, toks, valStart, valEnd, hostEntry, quote, indentUnit, res)
				}
			}
		}
	}

	if hasServer {
		// 2. Inside `server: { ... }`, look for `allowedHosts`.
		if valStart, valEnd, hasAH := findPropertyValue(toks, serverObjStart, serverObjEnd, "allowedHosts"); hasAH {
			return patchAllowedHostsValue(src, toks, valStart, valEnd, hostEntry, quote, indentUnit, res)
		}

		// 3. `server: { ... }` exists, but no `allowedHosts` property yet.
		updated := insertIntoObject(src, toks[serverObjStart].start, toks[serverObjEnd].start,
			fmt.Sprintf("allowedHosts: [%s%s%s]", quote, hostEntry, quote), indentUnit)
		res.Changed = true
		res.NewContent = updated
		res.Reason = fmt.Sprintf("Added allowedHosts: [%s%s%s] inside existing server block", quote, hostEntry, quote)
		return res, nil
	}

	// 4. No `server:` block yet — insert `server: { allowedHosts: [...] }` inside root config object.
	updated := insertServerBlock(src, toks[rootStart].start, toks[rootEnd].start, hostEntry, quote, indentUnit)
	res.Changed = true
	res.NewContent = updated
	res.Reason = fmt.Sprintf("Added server.allowedHosts: [%s%s%s]", quote, hostEntry, quote)
	return res, nil
}

func patchAllowedHostsValue(
	src string,
	toks []token,
	valStart int,
	valEnd int,
	hostEntry string,
	quote string,
	indentUnit string,
	res PatchResult,
) (PatchResult, error) {
	first := toks[valStart]
	if first.kind == tokIdent && first.text == "true" {
		res.AlreadyAllowed = true
		res.Reason = "allowedHosts is already set to true (all hosts allowed)"
		return res, nil
	}

	if first.kind != tokPunct || first.text != "[" {
		return res, fmt.Errorf("existing allowedHosts is not an array literal (found %q) — update manually", first.text)
	}

	closeIdx := matchDelim(toks, valStart, "[", "]")
	if closeIdx == -1 || closeIdx > valEnd {
		return res, errors.New("unclosed allowedHosts array")
	}

	// Collect existing string entries in the array.
	var existing []string
	var lastElemEnd int
	for i := valStart + 1; i < closeIdx; i++ {
		if toks[i].kind == tokString {
			val := unquoteJS(toks[i].text)
			existing = append(existing, val)
			lastElemEnd = toks[i].end
		}
	}

	for _, ex := range existing {
		if hostCoveredBy(hostEntry, ex) {
			res.AlreadyAllowed = true
			res.Reason = fmt.Sprintf("Already allowed by %q in allowedHosts", ex)
			return res, nil
		}
	}

	arrOpenByte := toks[valStart].start
	arrCloseByte := toks[closeIdx].start
	arraySlice := src[arrOpenByte : arrCloseByte+1]
	quoted := quote + hostEntry + quote

	var updated string
	switch {
	case len(existing) == 0:
		// Empty array: [] or [\n]
		updated = src[:arrOpenByte+1] + quoted + src[arrCloseByte:]
	case strings.Contains(arraySlice, "\n"):
		// Multi-line array: preserve element indentation.
		elemIndent := lineIndentAt(src, toks[valStart+1].start)
		if elemIndent == "" {
			elemIndent = lineIndentAt(src, arrOpenByte) + indentUnit
		}
		// Check whether there is already a trailing comma after lastElemEnd before arrCloseByte.
		between := src[lastElemEnd:arrCloseByte]
		insertPos := lastElemEnd
		insertion := ",\n" + elemIndent + quoted
		if commaIdx := strings.Index(between, ","); commaIdx != -1 {
			insertPos = lastElemEnd + commaIdx + 1
			insertion = "\n" + elemIndent + quoted + ","
		}
		updated = src[:insertPos] + insertion + src[insertPos:]
	default:
		// Single-line array: ['a.test'] or ['a.test',]
		between := src[lastElemEnd:arrCloseByte]
		if commaIdx := strings.Index(between, ","); commaIdx != -1 {
			insertPos := lastElemEnd + commaIdx + 1
			updated = src[:insertPos] + " " + quoted + src[insertPos:]
		} else {
			updated = src[:lastElemEnd] + ", " + quoted + src[lastElemEnd:]
		}
	}

	res.Changed = true
	res.NewContent = updated
	res.Reason = fmt.Sprintf("Appended %s to server.allowedHosts", quoted)
	return res, nil
}

func hostCoveredBy(target string, existing string) bool {
	t := strings.ToLower(strings.TrimSpace(target))
	e := strings.ToLower(strings.TrimSpace(existing))
	if t == e {
		return true
	}
	// In Vite, leading dot ".go" matches any "*.go" (including "anh.go").
	if strings.HasPrefix(e, ".") && strings.HasSuffix(t, e) {
		return true
	}
	return false
}

func insertIntoObject(src string, openBrace int, closeBrace int, propText string, indentUnit string) string {
	inner := src[openBrace+1 : closeBrace]
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" {
		if strings.Contains(inner, "\n") {
			baseIndent := lineIndentAt(src, openBrace)
			propIndent := baseIndent + indentUnit
			return src[:openBrace+1] + "\n" + propIndent + propText + ",\n" + baseIndent + src[closeBrace:]
		}
		return src[:openBrace+1] + " " + propText + " " + src[closeBrace:]
	}

	if !strings.Contains(inner, "\n") {
		return src[:openBrace+1] + " " + propText + "," + src[openBrace+1:]
	}

	// Multi-line object: insert right after the first newline following `{`.
	nlIdx := strings.Index(inner, "\n")
	insertPos := openBrace + 1 + nlIdx + 1
	propIndent := detectFirstChildIndent(src, insertPos, closeBrace)
	if propIndent == "" {
		propIndent = lineIndentAt(src, openBrace) + indentUnit
	}
	return src[:insertPos] + propIndent + propText + ",\n" + src[insertPos:]
}

func insertServerBlock(src string, openBrace int, closeBrace int, hostEntry string, quote string, indentUnit string) string {
	inner := src[openBrace+1 : closeBrace]
	trimmed := strings.TrimSpace(inner)
	baseIndent := lineIndentAt(src, openBrace)
	inlineProp := fmt.Sprintf("server: { allowedHosts: [%s%s%s] }", quote, hostEntry, quote)

	if trimmed == "" {
		propIndent := baseIndent + indentUnit
		subIndent := propIndent + indentUnit
		block := fmt.Sprintf("\n%sserver: {\n%sallowedHosts: [%s%s%s],\n%s},\n%s",
			propIndent, subIndent, quote, hostEntry, quote, propIndent, baseIndent)
		return src[:openBrace+1] + block + src[closeBrace:]
	}

	if !strings.Contains(inner, "\n") {
		return src[:openBrace+1] + " " + inlineProp + "," + src[openBrace+1:]
	}

	nlIdx := strings.Index(inner, "\n")
	insertPos := openBrace + 1 + nlIdx + 1
	propIndent := detectFirstChildIndent(src, insertPos, closeBrace)
	if propIndent == "" {
		propIndent = baseIndent + indentUnit
	}
	subIndent := propIndent + indentUnit
	block := fmt.Sprintf("%sserver: {\n%sallowedHosts: [%s%s%s],\n%s},\n",
		propIndent, subIndent, quote, hostEntry, quote, propIndent)
	return src[:insertPos] + block + src[insertPos:]
}

// ── Minimal JS/TS Tokenizer & AST-lite Helpers ───────────────────────────────

type tokKind int

const (
	tokIdent tokKind = iota
	tokString
	tokPunct
	tokOther
)

type token struct {
	kind  tokKind
	text  string
	start int
	end   int
}

func tokenize(src string) []token {
	var toks []token
	n := len(src)
	i := 0
	for i < n {
		c := src[i]
		// Whitespace
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		// Single-line comment
		if c == '/' && i+1 < n && src[i+1] == '/' {
			i += 2
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		// Multi-line comment
		if c == '/' && i+1 < n && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			}
			continue
		}
		// String literal ('...', "...", `...`)
		if c == '\'' || c == '"' || c == '`' {
			start := i
			q := c
			i++
			for i < n {
				if src[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if src[i] == q {
					i++
					break
				}
				i++
			}
			toks = append(toks, token{kind: tokString, text: src[start:i], start: start, end: i})
			continue
		}
		// Arrow =>
		if c == '=' && i+1 < n && src[i+1] == '>' {
			toks = append(toks, token{kind: tokPunct, text: "=>", start: i, end: i + 2})
			i += 2
			continue
		}
		// Single-char punctuation
		if strings.ContainsRune("{}[]():,;=.", rune(c)) {
			toks = append(toks, token{kind: tokPunct, text: src[i : i+1], start: i, end: i + 1})
			i++
			continue
		}
		// Identifier
		if isIdentStart(c) {
			start := i
			i++
			for i < n && isIdentPart(src[i]) {
				i++
			}
			toks = append(toks, token{kind: tokIdent, text: src[start:i], start: start, end: i})
			continue
		}
		// Anything else (numbers, operators)
		start := i
		i++
		toks = append(toks, token{kind: tokOther, text: src[start:i], start: start, end: i})
	}
	return toks
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || unicode.IsLetter(rune(c))
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

// findRootConfigObject locates the `{` and `}` token indices of the exported Vite/Astro config object.
func findRootConfigObject(toks []token) (int, int, bool) {
	// Look for `export default ...`
	for i := 0; i+1 < len(toks); i++ {
		if toks[i].kind == tokIdent && toks[i].text == "export" &&
			toks[i+1].kind == tokIdent && toks[i+1].text == "default" {
			return resolveExportExpr(toks, i+2)
		}
	}
	// Look for `module.exports = ...`
	for i := 0; i+3 < len(toks); i++ {
		if toks[i].kind == tokIdent && toks[i].text == "module" &&
			toks[i+1].text == "." &&
			toks[i+2].kind == tokIdent && toks[i+2].text == "exports" &&
			toks[i+3].text == "=" {
			return resolveExportExpr(toks, i+4)
		}
	}
	return 0, 0, false
}

func resolveExportExpr(toks []token, idx int) (int, int, bool) {
	if idx >= len(toks) {
		return 0, 0, false
	}

	// Case 1: export default { ... }
	if toks[idx].kind == tokPunct && toks[idx].text == "{" {
		end := matchDelim(toks, idx, "{", "}")
		if end != -1 {
			return idx, end, true
		}
	}

	// Case 2: export default defineConfig(...) (or any wrapper call like mergeConfig / defineConfig)
	if toks[idx].kind == tokIdent && idx+1 < len(toks) && toks[idx+1].text == "(" {
		callEnd := matchDelim(toks, idx+1, "(", ")")
		if callEnd != -1 {
			return resolveExprInRange(toks, idx+2, callEnd)
		}
	}

	// Case 3: export default configVar
	if toks[idx].kind == tokIdent {
		return findVarObjectLiteral(toks, toks[idx].text, idx)
	}

	return 0, 0, false
}

func resolveExprInRange(toks []token, start int, end int) (int, int, bool) {
	if start >= end {
		return 0, 0, false
	}

	// Direct object: defineConfig({ ... })
	if toks[start].text == "{" {
		closeIdx := matchDelim(toks, start, "{", "}")
		if closeIdx != -1 && closeIdx < end {
			return start, closeIdx, true
		}
	}

	// Variable reference: defineConfig(config)
	if toks[start].kind == tokIdent && (start+1 == end || toks[start+1].text == "," || toks[start+1].text == ")" || toks[start+1].text == "as" || toks[start+1].text == "satisfies") {
		if s, e, ok := findVarObjectLiteral(toks, toks[start].text, start); ok {
			return s, e, true
		}
	}

	// Function callback: defineConfig(({ mode }) => ({ ... })) or defineConfig(() => { return { ... }; })
	for i := start; i < end; i++ {
		if toks[i].text == "=>" && i+1 < end {
			next := i + 1
			// Arrow returning parenthesized object: => ({ ... })
			if toks[next].text == "(" && next+1 < end && toks[next+1].text == "{" {
				closeIdx := matchDelim(toks, next+1, "{", "}")
				if closeIdx != -1 && closeIdx < end {
					return next + 1, closeIdx, true
				}
			}
			// Arrow with block body: => { ... return { ... }; }
			if toks[next].text == "{" {
				bodyEnd := matchDelim(toks, next, "{", "}")
				if bodyEnd != -1 && bodyEnd <= end {
					if s, e, ok := findReturnObject(toks, next+1, bodyEnd); ok {
						return s, e, true
					}
				}
			}
		}
		if toks[i].kind == tokIdent && toks[i].text == "function" {
			for j := i + 1; j < end; j++ {
				if toks[j].text == "{" {
					bodyEnd := matchDelim(toks, j, "{", "}")
					if bodyEnd != -1 && bodyEnd <= end {
						if s, e, ok := findReturnObject(toks, j+1, bodyEnd); ok {
							return s, e, true
						}
					}
					break
				}
			}
		}
	}
	return 0, 0, false
}

func findReturnObject(toks []token, start int, end int) (int, int, bool) {
	depth := 0
	for i := start; i < end; i++ {
		switch toks[i].text {
		case "{":
			depth++
		case "}":
			depth--
		case "return":
			if depth == 0 && i+1 < end {
				if toks[i+1].text == "{" {
					closeIdx := matchDelim(toks, i+1, "{", "}")
					if closeIdx != -1 && closeIdx < end {
						return i + 1, closeIdx, true
					}
				}
				if toks[i+1].text == "(" && i+2 < end && toks[i+2].text == "{" {
					closeIdx := matchDelim(toks, i+2, "{", "}")
					if closeIdx != -1 && closeIdx < end {
						return i + 2, closeIdx, true
					}
				}
			}
		}
	}
	return 0, 0, false
}

func findVarObjectLiteral(toks []token, varName string, before int) (int, int, bool) {
	for i := 0; i+2 < before; i++ {
		if toks[i].kind == tokIdent && (toks[i].text == "const" || toks[i].text == "let" || toks[i].text == "var") {
			if toks[i+1].kind == tokIdent && toks[i+1].text == varName {
				// Skip optional TypeScript type annotation `: UserConfig` until `=`
				for j := i + 2; j < before && toks[j].text != ";"; j++ {
					if toks[j].text == "=" && j+1 < before {
						if toks[j+1].text == "{" {
							closeIdx := matchDelim(toks, j+1, "{", "}")
							if closeIdx != -1 {
								return j + 1, closeIdx, true
							}
						}
						break
					}
				}
			}
		}
	}
	return 0, 0, false
}

// findObjectProperty finds a top-level property `name: { ... }` inside object tokens [objStart, objEnd].
func findObjectProperty(toks []token, objStart int, objEnd int, name string) (int, int, bool) {
	valStart, valEnd, ok := findPropertyValue(toks, objStart, objEnd, name)
	if !ok {
		return 0, 0, false
	}
	if toks[valStart].text != "{" {
		return 0, 0, false
	}
	closeIdx := matchDelim(toks, valStart, "{", "}")
	if closeIdx == -1 || closeIdx > valEnd {
		return 0, 0, false
	}
	return valStart, closeIdx, true
}

// findPropertyValue finds a direct child property `name: <expr>` inside object tokens [objStart, objEnd].
// Returns (valueStartTokIdx, valueEndTokIdx, ok).
func findPropertyValue(toks []token, objStart int, objEnd int, name string) (int, int, bool) {
	depth := 0
	for i := objStart + 1; i < objEnd; i++ {
		t := toks[i]
		switch t.text {
		case "{", "[", "(":
			depth++
			continue
		case "}", "]", ")":
			depth--
			continue
		}
		if depth != 0 {
			continue
		}
		keyMatch := (t.kind == tokIdent && t.text == name) || (t.kind == tokString && unquoteJS(t.text) == name)
		if keyMatch && i+2 < objEnd && toks[i+1].text == ":" {
			valStart := i + 2
			valEnd := findExprEnd(toks, valStart, objEnd)
			return valStart, valEnd, true
		}
	}
	return 0, 0, false
}

func findExprEnd(toks []token, start int, limit int) int {
	depth := 0
	for i := start; i < limit; i++ {
		switch toks[i].text {
		case "{", "[", "(":
			depth++
		case "}", "]", ")":
			if depth == 0 {
				return i - 1
			}
			depth--
		case ",":
			if depth == 0 {
				return i - 1
			}
		}
	}
	return limit - 1
}

func matchDelim(toks []token, openIdx int, openStr string, closeStr string) int {
	depth := 0
	for i := openIdx; i < len(toks); i++ {
		if toks[i].kind == tokPunct && toks[i].text == openStr {
			depth++
		} else if toks[i].kind == tokPunct && toks[i].text == closeStr {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func unquoteJS(s string) string {
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"' || s[0] == '`') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

func detectQuoteStyle(src string) string {
	single := strings.Count(src, "'")
	double := strings.Count(src, `"`)
	if double > single {
		return `"`
	}
	return "'"
}

func detectIndentUnit(src string) string {
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(line, "\t") {
			return "\t"
		}
		if strings.HasPrefix(line, "    ") {
			return "    "
		}
		if strings.HasPrefix(line, "  ") {
			return "  "
		}
	}
	return "  "
}

func lineIndentAt(src string, pos int) string {
	lineStart := strings.LastIndex(src[:pos], "\n") + 1
	end := lineStart
	for end < len(src) && (src[end] == ' ' || src[end] == '\t') {
		end++
	}
	return src[lineStart:end]
}

func detectFirstChildIndent(src string, start int, end int) string {
	sub := src[start:end]
	for _, line := range strings.Split(sub, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") {
			continue
		}
		i := 0
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		return line[:i]
	}
	return ""
}
