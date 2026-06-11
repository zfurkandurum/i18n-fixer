package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanHardcodedReact(t *testing.T) {
	patterns := CompilePatterns([]string{
		`>[\s]*(?P<str>[A-Z][a-zA-Z0-9 ,.!?'\-]{2,})[\s]*<`,
		`(?:placeholder|title|alt|aria-label|label)=['"](?P<str>[^'"]{2,})['"]`,
	})
	exclusions := CompilePatterns([]string{
		`^https?://`,
		`^[/#.]`,
		`className=`,
	})

	results := ScanHardcoded(filepath.Join(testdataDir(), "sample_react.tsx"), patterns, exclusions)

	if len(results) == 0 {
		t.Error("expected to find hardcoded strings")
	}

	// Should find strings like "Please enter your email address", "Loading data, please wait..."
	found := false
	for _, r := range results {
		if r.Value == "Type here..." {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected to find hardcoded placeholder 'Type here...'")
	}
}

func TestScanHardcodedDartEnumsAndReturns(t *testing.T) {
	// Patterns mirroring the flutter-easy-localization preset additions:
	// arrow-syntax switch arms, return statements, throw/Exception, and the
	// extended named-parameter list (label, subtitle, helperText, etc.).
	patterns := CompilePatterns([]string{
		`Text\([\s]*['"](?P<str>[^'"]{2,})['"]`,
		`label:[\s]*['"](?P<str>[^'"]{2,})['"]`,
		`subtitle:[\s]*['"](?P<str>[^'"]{2,})['"]`,
		`helperText:[\s]*['"](?P<str>[^'"]{2,})['"]`,
		`errorText:[\s]*['"](?P<str>[^'"]{2,})['"]`,
		`placeholder:[\s]*['"](?P<str>[^'"]{2,})['"]`,
		`actionText:[\s]*['"](?P<str>[^'"]{2,})['"]`,
		`description:[\s]*['"](?P<str>[^'"]{2,})['"]`,
		`text:[\s]*['"](?P<str>[^'"]{2,})['"]`,
		`=>[\s]*['"](?P<str>[^'"]{2,})['"]`,
		`return[\s]+['"](?P<str>[^'"]{2,})['"]`,
		`throw[\s]+['"](?P<str>[^'"]{2,})['"]`,
		`Exception\([\s]*['"](?P<str>[^'"]{2,})['"]`,
	})
	exclusions := CompilePatterns([]string{
		`^https?://`,
		`^assets/`,
		`^[0-9.,]+$`,
		`^\s*$`,
		`^[a-z_]+$`,
		`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z0-9_]+)+$`,
	})

	results := ScanHardcoded(
		filepath.Join(testdataDir(), "sample_dart_enums.dart"),
		patterns, exclusions,
	)

	// Every flagged string must start with FOUND_; nothing OK_ should escape.
	for _, r := range results {
		if !startsWith(r.Value, "FOUND_") {
			t.Errorf("unexpected hardcoded match %q at line %d (must start with FOUND_)", r.Value, r.Line)
		}
	}

	// Ensure each expected hit IS present.
	want := []string{
		"FOUND_To Do",
		"FOUND_In Progress",
		"FOUND_All done",
		"FOUND_New info",
		"FOUND_Heads up",
		"FOUND_Something failed",
		"FOUND_Bad input",
		"FOUND_Hello world",
		"FOUND_Enter your name",
		"FOUND_Invalid email",
		"FOUND_e.g. Jane Doe",
		"FOUND_All Items",
		"FOUND_Last seen today",
		"FOUND_Add Entry",
		"FOUND_Brief explanation",
		"FOUND_Submit now",
	}
	for _, w := range want {
		hit := false
		for _, r := range results {
			if r.Value == w {
				hit = true
				break
			}
		}
		if !hit {
			t.Errorf("expected to detect %q but did not (results: %d)", w, len(results))
		}
	}
}

func startsWith(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

// TestUniversalCodePatternsSkipDartGenerics guards against a regression where
// the JSX/HTML text-node detector (a markup-only pattern) false-matched Dart
// arrow functions returning a generic widget — `=> ValueListenableBuilder<bool>(`
// has a `>` (from `=>`) followed by an identifier followed by `<`, which looks
// like tag text. The text-node pattern must NOT be in the code-file pattern set.
func TestUniversalCodePatternsSkipDartGenerics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.dart")
	content := "Widget build(BuildContext context) =>\n" +
		"    ValueListenableBuilder<bool>(\n" +
		"      valueListenable: _notifier,\n" +
		"      builder: (_, __, ___) => StreamBuilder<int>(),\n" +
		"    );\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	results := ScanHardcoded(path, universalCodePatterns, nil)
	for _, r := range results {
		t.Errorf("unexpected match %q (Dart generics must not be flagged by code patterns)", r.Value)
	}
}

// TestScanHardcodedWholeFileUniversal exercises the two headline improvements
// together: (1) whole-file scanning, so a formatter-wrapped widget literal on
// its own line is detected, and (2) the engine-level universal detectors, so a
// custom widget like AppText.body('…') is flagged without any preset enumerating
// it. The fixture mirrors real Flutter formatting from poolapp.mobil.
func TestScanHardcodedWholeFileUniversal(t *testing.T) {
	// Realistic project exclusions (mirrors flutter-easy-localization preset):
	// already-translated dotted keys and asset/url paths must not be flagged.
	exclusions := CompilePatterns([]string{
		`^https?://`,
		`^assets/`,
		`^[a-z_]+$`,
		`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z0-9_]+)+$`,
	})

	results := ScanHardcoded(
		filepath.Join(testdataDir(), "sample_dart_wrapped.dart"),
		universalCodePatterns, exclusions,
	)

	// Nothing OK_ may escape.
	for _, r := range results {
		if !startsWith(r.Value, "FOUND_") {
			t.Errorf("unexpected hardcoded match %q at line %d (must start with FOUND_)", r.Value, r.Line)
		}
	}

	// Each wrapped/custom-widget literal must be detected.
	want := []string{
		"FOUND_Scan to track service progress", // wrapped AppText.body(...)
		"FOUND_Share with Customer",            // wrapped Text(...)
		"FOUND_Welcome back",                   // single-line AppText.h1(...)
	}
	for _, w := range want {
		hit := false
		for _, r := range results {
			if r.Value == w {
				hit = true
				break
			}
		}
		if !hit {
			t.Errorf("expected to detect %q but did not (results: %d)", w, len(results))
		}
	}
}

// TestScanHardcodedSkipsComments verifies full-line comments are not scanned —
// doc/comment text (e.g. a `/// Returns "Today"` Dartdoc) must not be flagged.
func TestScanHardcodedSkipsComments(t *testing.T) {
	patterns := CompilePatterns([]string{`['"](?P<str>[A-Z][^'"]{2,})['"]`})
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.dart")
	content := "/// Returns \"Today\", \"Yesterday\".\nfinal label = Text('Real Label');\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	results := ScanHardcoded(path, patterns, nil)
	for _, r := range results {
		if r.Value == "Today" || r.Value == "Yesterday" {
			t.Errorf("comment string %q must be skipped", r.Value)
		}
	}
	found := false
	for _, r := range results {
		if r.Value == "Real Label" {
			found = true
		}
	}
	if !found {
		t.Error("expected non-comment 'Real Label' to be detected")
	}
}

func TestShouldExclude(t *testing.T) {
	exclusions := CompilePatterns([]string{
		`^https?://`,
		`^[0-9.,]+$`,
	})

	tests := []struct {
		str      string
		expected bool
	}{
		{"https://example.com", true},
		{"123.45", true},
		{"Hello World", false},
		{"a", true},  // too short
		{"42", true}, // no letters
		{"", true},   // empty
	}

	for _, tt := range tests {
		t.Run(tt.str, func(t *testing.T) {
			got := shouldExclude(tt.str, exclusions)
			if got != tt.expected {
				t.Errorf("shouldExclude(%q) = %v, want %v", tt.str, got, tt.expected)
			}
		})
	}
}

// TestShouldExcludeHeuristics exercises the engine-level heuristics that apply
// to every framework preset: structurally non-translatable tokens are dropped
// while real human-facing words and sentences are preserved.
func TestShouldExcludeHeuristics(t *testing.T) {
	cases := []struct {
		str     string
		exclude bool
	}{
		// Excluded: locale codes, MIME, colors, date formats, code identifiers,
		// CSS/icon class lists.
		{"en", true},
		{"pt-BR", true},
		{"image/jpeg", true},
		{"#1a2b3c", true},
		{"#fff", true},
		{"HH:mm", true},
		{"MMM d, y", true},
		{"yyyy-MM-dd", true},
		{"workerLinks", true},
		{"pastDue", true},
		{"expiring_soon", true},
		{"pi pi-building", true},
		{"quality--warn", true},
		{"warning", true},          // lowercase enum/status code
		{"android", true},          // lowercase platform code
		{"var(--p-red-500)", true}, // CSS custom property
		{"$_private", true},        // Dart private-var interpolation
		// Preserved: real user-facing words and sentences.
		{"Search", false},
		{"Close", false},
		{"Today", false},
		{"No results found.", false},
		{"May", false}, // date-ish chars but no format token
		{"Day", false},
	}
	for _, c := range cases {
		t.Run(c.str, func(t *testing.T) {
			if got := shouldExclude(c.str, nil); got != c.exclude {
				t.Errorf("shouldExclude(%q) = %v, want %v", c.str, got, c.exclude)
			}
		})
	}
}
