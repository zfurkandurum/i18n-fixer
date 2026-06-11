package scanner

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/zfurkandurum/i18n-fixer/internal/types"
)

// Engine-level exclusion heuristics, applied to every framework preset. They
// strip tokens that are structurally never user-facing translatable text
// (locale codes, MIME types, colors, UUIDs, date/time format patterns, code
// identifiers, CSS/icon class lists) while deliberately preserving human words
// ("Search", "Close", "Today") and sentences.
var (
	reLocaleCode  = regexp.MustCompile(`^[a-z]{2}([-_][A-Za-z]{2,4})?$`)
	reMimeType    = regexp.MustCompile(`^[a-z]+/[a-z0-9.+-]+$`)
	reHexColor    = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)
	reUUID        = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	reDateFmtChar = regexp.MustCompile(`^[yMdHhmsaZ0-9:/.,'\- ]+$`)
	reDateFmtTok  = regexp.MustCompile(`HH|hh|mm|ss|yyyy|yy|MMM|MM|dd`)
	reLowerToken  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	reCamelCase   = regexp.MustCompile(`^[a-z]+[A-Z][a-zA-Z0-9]*$`)
	reSnakeCase   = regexp.MustCompile(`^[a-zA-Z]+(_[a-zA-Z0-9]+)+$`)
	reClassList   = regexp.MustCompile(`^[a-z][a-z0-9-]*( [a-z][a-z0-9-]*)*$`)
)

// ScanHardcoded scans a source file for hardcoded user-facing strings.
//
// Scanning is whole-file (not line-by-line): the full source is matched in one
// pass so that a pattern whose gap between the callee and the string literal
// spans a newline still matches. This is essential for real-world formatting,
// where a formatter wraps the literal onto its own line —
//
//	AppText.body(
//	  'Scan to track service progress',
//	)
//
// — which line-by-line scanning silently misses (the `AppText.body(` line has
// no quote, the `'Scan...'` line has no callee). The cross-callee whitespace
// `[\s]*` in the patterns matches newlines, so the wrapped form is caught.
//
// Full-line comments and `i18n-ignore` lines are blanked (content removed, the
// newline kept) before matching, so comment text never yields findings while
// reported line numbers stay aligned with the original file. Matches are
// de-duplicated by their starting offset so overlapping patterns (e.g. a
// preset `Text(` rule and the universal capitalized-callee rule both matching
// the same literal) report a finding only once.
func ScanHardcoded(filePath string, patterns []*regexp.Regexp, exclusions []*regexp.Regexp) []types.HardcodedString {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}

	text, lineStarts := sanitizeForScan(string(data))

	var results []types.HardcodedString
	seen := make(map[int]bool)

	for _, pattern := range patterns {
		matches := pattern.FindAllStringSubmatchIndex(text, -1)
		for _, match := range matches {
			strIdx := pattern.SubexpIndex("str")
			if strIdx < 0 || strIdx*2+1 >= len(match) {
				continue
			}

			start := match[strIdx*2]
			end := match[strIdx*2+1]
			if start < 0 || end < 0 {
				continue
			}

			str := text[start:end]

			// Reject captures that span lines. A real UI literal is single-line;
			// a multi-line capture means a stray apostrophe (e.g. "Pool's")
			// mis-paired the quotes and swallowed unrelated source. Guards every
			// preset pattern (which use [^'"]) under whole-file scanning.
			if strings.IndexByte(str, '\n') >= 0 || strings.IndexByte(str, '\r') >= 0 {
				continue
			}

			if shouldExclude(str, exclusions) {
				continue
			}

			// De-dupe: the same literal at the same position must not be
			// reported twice when several patterns overlap on it.
			if seen[start] {
				continue
			}
			seen[start] = true

			line, col := offsetToLineCol(lineStarts, start)
			results = append(results, types.HardcodedString{
				Value:   str,
				File:    filePath,
				Line:    line,
				Column:  col,
				Context: lineText(text, lineStarts, line),
			})
		}
	}

	// Stable order: matches were collected pattern-by-pattern; sort by position
	// so output is deterministic regardless of pattern ordering.
	sort.Slice(results, func(i, j int) bool {
		if results[i].Line != results[j].Line {
			return results[i].Line < results[j].Line
		}
		return results[i].Column < results[j].Column
	})

	return results
}

// sanitizeForScan returns the source with full-line comments and i18n-ignore
// lines blanked out (their text removed, the line itself preserved as empty so
// the total line count — and thus every line number — is unchanged), together
// with the byte offset at which each line begins in the returned text.
func sanitizeForScan(src string) (string, []int) {
	lines := strings.Split(src, "\n")
	var b strings.Builder
	b.Grow(len(src))
	lineStarts := make([]int, 0, len(lines))

	for i, line := range lines {
		lineStarts = append(lineStarts, b.Len())
		if !shouldBlankLine(line) {
			b.WriteString(line)
		}
		if i < len(lines)-1 {
			b.WriteByte('\n')
		}
	}

	return b.String(), lineStarts
}

// shouldBlankLine reports whether a source line is a full-line comment or an
// i18n-ignore line and must be excluded from scanning. Trailing inline comments
// are deliberately left intact (handled like the original line-based scanner).
// Covers //, ///, /* and * (JS/TS/Dart/CSS), <!-- (HTML), and # (Python/Ruby/
// YAML/shell).
func shouldBlankLine(line string) bool {
	if strings.Contains(line, "i18n-ignore") {
		return true
	}
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "//") ||
		strings.HasPrefix(t, "*") ||
		strings.HasPrefix(t, "/*") ||
		strings.HasPrefix(t, "<!--") ||
		strings.HasPrefix(t, "#")
}

// offsetToLineCol maps a byte offset into 1-based (line, column) using the
// precomputed line-start offsets.
func offsetToLineCol(lineStarts []int, off int) (int, int) {
	// Largest i such that lineStarts[i] <= off.
	i := sort.Search(len(lineStarts), func(k int) bool { return lineStarts[k] > off }) - 1
	if i < 0 {
		i = 0
	}
	return i + 1, off - lineStarts[i] + 1
}

// lineText returns the trimmed text of a 1-based line, used as finding context.
func lineText(text string, lineStarts []int, line int) string {
	if line < 1 || line > len(lineStarts) {
		return ""
	}
	start := lineStarts[line-1]
	end := len(text)
	if line < len(lineStarts) {
		// lineStarts[line] points just past this line's trailing newline.
		end = lineStarts[line] - 1
		if end < start {
			end = start
		}
	}
	return strings.TrimSpace(text[start:end])
}

func shouldExclude(str string, exclusions []*regexp.Regexp) bool {
	// Built-in filters
	str = strings.TrimSpace(str)

	// Too short
	if len(str) < 2 {
		return true
	}

	// No letters
	hasLetter := false
	for _, r := range str {
		if unicode.IsLetter(r) {
			hasLetter = true
			break
		}
	}
	if !hasLetter {
		return true
	}

	// Dart/JS string interpolation: ${expr} or $variable
	if strings.Contains(str, "${") {
		return true
	}
	if idx := strings.Index(str, "$"); idx >= 0 {
		rest := []rune(str[idx+1:])
		if len(rest) > 0 && (unicode.IsLetter(rest[0]) || rest[0] == '_') {
			return true
		}
	}

	// ── Engine-level heuristics (apply to every preset) ──────────────────
	// Locale codes (en, pt-BR), MIME types, hex colors, UUIDs.
	if reLocaleCode.MatchString(str) ||
		reMimeType.MatchString(str) ||
		reHexColor.MatchString(str) ||
		reUUID.MatchString(str) {
		return true
	}
	// Date/time format patterns: only format chars AND a real format token
	// ("HH:mm", "MMM d, y", "yyyy-MM-dd"). Plain words like "May"/"Day" lack a
	// token and are preserved.
	if reDateFmtChar.MatchString(str) && reDateFmtTok.MatchString(str) {
		return true
	}
	// CSS custom properties: var(--token).
	if strings.HasPrefix(str, "var(") {
		return true
	}
	// Single-token code identifiers (no whitespace): all-lowercase enum codes
	// ("warning", "android"), camelCase ("workerLinks", "pastDue") or
	// snake_case ("expiring_soon"). Human UI labels are Capitalized or
	// multi-word and are preserved.
	if !strings.ContainsAny(str, " \t") &&
		(reLowerToken.MatchString(str) || reCamelCase.MatchString(str) || reSnakeCase.MatchString(str)) {
		return true
	}
	// CSS / icon class lists: all-lowercase tokens with at least one hyphen
	// ("pi pi-building", "quality--warn").
	if strings.Contains(str, "-") && reClassList.MatchString(str) {
		return true
	}

	// Check user-defined exclusion patterns
	for _, ex := range exclusions {
		if ex.MatchString(str) {
			return true
		}
	}

	return false
}
