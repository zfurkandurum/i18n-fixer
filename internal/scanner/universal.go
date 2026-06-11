package scanner

import "path/filepath"

// Universal, framework-agnostic hardcoded-string detectors.
//
// These run for EVERY preset, appended to that preset's own patterns, so the
// tool finds untranslated UI text "no matter what code comes in" — a custom
// Flutter widget, a React component, a Swift/Kotlin view, an HTML/Vue/Angular
// template — without each framework needing to enumerate its widgets.
//
// Design: every universal pattern requires the captured string to START with an
// uppercase letter. That single constraint does most of the noise control:
//   - It targets human-readable labels and sentences ("Save", "Welcome back",
//     "No results found.") which are conventionally capitalized.
//   - It skips the lowercase-callee calls typical of non-UI code — logging,
//     formatting, parsing (fmt.Errorf, errors.New, console.log, JSON.parse) —
//     because their callee/package segment is lowercase, and skips lowercase
//     code-identifier string arguments.
// The captured run also forbids newlines ([^'"\n]) so a stray apostrophe in one
// string cannot mis-pair quotes and swallow many lines. The shared
// shouldExclude heuristics and a repo's .i18n-fixer.json ignore list filter
// whatever slips through.

// universalCodePatternStrs apply to EVERY scanned file regardless of language.
// They are deliberately code-safe: they cannot match ordinary comparison /
// generic syntax found in source files.
var universalCodePatternStrs = []string{
	// (1) Capitalized callee invoked with a leading string literal. Matches a
	// constructor/factory/component whose name (or PascalCase method) starts
	// uppercase — covering Dart `AppText.body('Scan…')` / `Text('Hello')`,
	// JS/TS `Button('Save')` / `MyComponent('Welcome')`, Swift/Kotlin
	// `Text("Hi")`, C# `new Label("Hi")` (the `Label(` segment), etc. The
	// cross-paren `[\s]*` matches newlines, so formatter-wrapped calls match.
	`\b[A-Z][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)?\([\s]*['"](?P<str>[A-Z][^'"\n]{2,})['"]`,

	// (3) Common UI string attributes in template/JSX `=` form:
	//   title="Save Changes", placeholder="Email", aria-label="Close"
	// Uses `=` (not `:`), so it never collides with code named-arguments.
	`(?:title|alt|placeholder|label|aria-label|tooltip|heading|caption)\s*=\s*['"](?P<str>[A-Z][^'"\n]{2,})['"]`,
}

// universalMarkupPatternStrs apply ONLY to template/markup files. The text-node
// rule is intentionally excluded from code files: in languages with arrow
// functions and generics (`=> ValueListenableBuilder<bool>(`), the `>` … `<`
// sequence would false-match an identifier as if it were tag text.
var universalMarkupPatternStrs = []string{
	// (2) JSX / HTML / Vue / Angular text node between tags:
	//   <button>Save Changes</button>, <p>Welcome back</p>
	// The captured run excludes <, >, {, } and newlines, so it stays inside a
	// single text node and ignores interpolation ({value}, {{ value }}).
	`>[\s]*(?P<str>[A-Z][^<>{}\n]*[A-Za-z.!?)])[\s]*<`,
}

// universalCodePatterns / universalMarkupPatterns are the compiled forms, built
// once at package init.
var universalCodePatterns = CompilePatterns(universalCodePatternStrs)
var universalMarkupPatterns = CompilePatterns(universalMarkupPatternStrs)

// markupExts are file types whose text-node content is user-facing markup, so
// the text-node detector (universalMarkupPatterns) is safe and useful there.
var markupExts = map[string]bool{
	".html": true, ".htm": true, ".xhtml": true,
	".vue": true, ".svelte": true, ".astro": true,
	".jsx": true, ".tsx": true,
	".erb": true, ".php": true,
	".hbs": true, ".handlebars": true, ".mustache": true,
	".twig": true, ".ejs": true, ".njk": true, ".liquid": true,
}

// isMarkupFile reports whether a path's extension is a template/markup format
// that should also be scanned with the text-node detector.
func isMarkupFile(path string) bool {
	return markupExts[filepath.Ext(path)]
}
