package elslc

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// P3: --pp prints the parsed program, and the parser never sees a directive.
// These tests pin the two halves of the fix: the #pragma lines a script gives
// come back at the top of the --pp output, so the output recompiles to the same
// program; and every other directive whose effect the output has baked in is
// reported, once per kind, instead of being lost without a word.

// pragmaLine matches one `#pragma` line, for stripping them from a source.
var pragmaLine = regexp.MustCompile(`(?m)^#pragma .*\n`)

// compileFile runs elslc over path with extra flags and returns stdout, failing
// the test on a non-zero exit.
func compileFile(t *testing.T, path string, flags ...string) string {
	t.Helper()
	code, stdout, stderr := runArgs(t, append(flags, path)...)
	if code != 0 {
		t.Fatalf("elslc %v %s: exit %d, stderr = %q, stdout = %q", flags, path, code, stderr, stdout)
	}
	return stdout
}

// writeNamed writes src into dir/name and returns the path.
func writeNamed(t *testing.T, dir, name, src string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

// warningCode matches the code of one `// warning:` line.
var warningCode = regexp.MustCompile(`^// warning: (W\d+):`)

// splitWarnings separates elslc's `// warning:` lines from the rest of its
// output, returning the rest and the warnings' codes in order.
func splitWarnings(out string) (rest, codes string) {
	var b, c strings.Builder
	for _, line := range strings.SplitAfter(out, "\n") {
		if m := warningCode.FindStringSubmatch(line); m != nil {
			c.WriteString(m[1] + " ")
			continue
		}
		b.WriteString(line)
	}
	return b.String(), c.String()
}

// TestRunPPRoundTripsPragmas: for each pragma that changes what the compiler
// does, `elslc --pp f > g; elslc g` must emit exactly what `elslc f` does.
//
// Each case is also checked to DEPEND on its pragma -- the same source with the
// #pragma lines removed compiles to something else -- so a case cannot pass
// merely because its pragma happens to do nothing to it.  That is what made the
// defect silent: before the fix the --pp output was that stripped source.
func TestRunPPRoundTripsPragmas(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, tc := range []struct{ name, src string }{
		{"auto-inline", `#pragma auto-inline
integer sq(integer x) { return x * x; }
default { touch_start(integer n) { llOwnerSay((string)sq(n)); } }
`},
		{"escapes", `#pragma escapes
default { state_entry() { llOwnerSay("a\x41b"); } }
`},
		{"no-optimize", `#pragma no-optimize
integer unused = 3;
default { state_entry() { llOwnerSay((string)(1 + 2)); } }
`},
		{"no-elide", `#pragma no-elide
integer unused = 3;
default { state_entry() { llOwnerSay("x"); } }
`},
		{"full-float", `#pragma full-float
default { state_entry() { llOwnerSay((string)1.23456789); } }
`},
		{"shrink-names", `#pragma shrink-names
integer counter;
bump(integer amount) { counter = counter + amount; }
default { touch_start(integer n) { bump(n); llOwnerSay((string)counter); } }
`},
		{"unused-params", `#pragma unused-params
integer counter;
bump(integer amount, integer ignored) { counter = counter + amount; llOwnerSay((string)counter); }
default { touch_start(integer n) { bump(n, 2); bump(n + 1, 3); } }
`},
		{"merge-vars", `#pragma merge-vars
default { touch_start(integer n) {
    if (n) { integer a = n * 2; llOwnerSay((string)a); llOwnerSay((string)a); }
    else { integer b = n * 3; llOwnerSay((string)b); llOwnerSay((string)b); }
} }
`},
		// The hoist threshold is 14 uses of one float constant.
		{"hoist", "#pragma hoist\ndefault { touch_start(integer n) {\n" +
			strings.Repeat("    llOwnerSay((string)(n * 1.2345));\n", 14) + "} }\n"},
		{"two pragmas on one line, then a disable", `#pragma auto-inline escapes
#pragma -escapes
integer sq(integer x) { return x * x; }
default { touch_start(integer n) { llOwnerSay((string)sq(n) + "\x41"); } }
`},
		{"pragma in an included file", `#include "inc.elsl"
default { touch_start(integer n) { llOwnerSay((string)sq(n)); } }
`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeNamed(t, dir, "inc.elsl", "#pragma auto-inline\ninteger sq(integer x) { return x * x; }\n")
			f := writeNamed(t, dir, "f.elsl", tc.src)
			pp := compileFile(t, f, "--pp")
			g := writeNamed(t, dir, "g.elsl", pp)

			// A warning cites its file and line, which are not the same in
			// f and g, so warnings are compared by code alone.
			want, wantW := splitWarnings(compileFile(t, f))
			got, gotW := splitWarnings(compileFile(t, g))
			if gotW != wantW {
				t.Errorf("--pp output draws warnings %q, the source %q", gotW, wantW)
			}
			if got != want {
				t.Errorf("--pp output does not recompile to the same program\n"+
					"--pp output:\n%s\nelslc f:\n%s\nelslc g:\n%s", pp, want, got)
			}
			if strings.Contains(pp, "#pragma pretty-print") {
				t.Errorf("--pp wrote back pretty-print itself:\n%s", pp)
			}

			// Negative control: the case must depend on its pragma.  For the
			// include case the pragma lives in the included file.
			stripped := pragmaLine.ReplaceAllString(tc.src, "")
			if strings.Contains(tc.src, "#include") {
				writeNamed(t, dir, "inc.elsl", "integer sq(integer x) { return x * x; }\n")
				stripped = tc.src
			}
			s := writeNamed(t, dir, "s.elsl", stripped)
			if code, out, _ := runArgs(t, s); code == 0 {
				if got, _ := splitWarnings(out); got == want {
					t.Errorf("the case does not depend on its pragma; without it the compile is the same:\n%s", got)
				}
			}
		})
	}
}

// TestRunPPPragmaSelection pins which pragmas are written back and how:
// every one the SOURCE gave, in source order, except pretty-print and the
// positional no-warn; and none given by -P on the command line.
func TestRunPPPragmaSelection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, `#pragma show-inlines auto-inline
#pragma no-warn
#pragma escapes
#pragma -no-warn
#pragma pretty-print
default { state_entry() { llOwnerSay("hi"); } }
`)
	code, stdout, stderr := runArgs(t, "-P", "shrink-names", "--pp", src)
	if code != 0 {
		t.Fatalf("exit %d, stderr = %q", code, stderr)
	}
	const want = "#pragma show-inlines\n#pragma auto-inline\n#pragma escapes\ndefault {"
	if !strings.HasPrefix(stdout, want) {
		t.Errorf("--pp output starts\n%s\nwant it to start\n%s", stdout, want)
	}
	for _, bad := range []string{"pretty-print", "no-warn", "shrink-names"} {
		if strings.Contains(stdout, bad) {
			t.Errorf("--pp wrote back %s:\n%s", bad, stdout)
		}
	}
	if strings.Contains(stdout, "warning:") {
		t.Errorf("a script with no preprocessor directive drew a warning:\n%s", stdout)
	}
}

// TestRunPPWarnsLostDirectives: each preprocessor feature whose effect the
// --pp output bakes in is reported once, however many times it was used, and
// the warning is a comment, so the output still compiles.
func TestRunPPWarnsLostDirectives(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	writeNamed(t, dir, "h.elsl", "integer helper() { return 1; }\n")
	for _, tc := range []struct{ name, src, code string }{
		{"include", `#include "h.elsl"
default { state_entry() { llOwnerSay((string)helper()); } }
`, "W9209"},
		{"define", `#define WIDTH 7
#define HEIGHT 8
default { state_entry() { llOwnerSay((string)(WIDTH * HEIGHT + WIDTH)); } }
`, "W9210"},
		{"conditional", `#ifndef GUARD
#define GUARD
#endif
#ifdef NOTSET
integer g = 1;
#else
integer g = 2;
#endif
default { state_entry() { llOwnerSay((string)g); } }
`, "W9211"},
		{"repeat", `default { state_entry() {
#repeat 2
    llOwnerSay("x");
#endrepeat
} }
`, "W9212"},
		{"escapes after code", `integer g = 1;
#pragma escapes
default { state_entry() { llOwnerSay("\x41" + (string)g); } }
`, "W9213"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := writeNamed(t, dir, strings.ReplaceAll(tc.name, " ", "-")+".elsl", tc.src)
			pp := compileFile(t, f, "--pp")
			if n := strings.Count(pp, tc.code+":"); n != 1 {
				t.Errorf("want exactly one %s, got %d:\n%s", tc.code, n, pp)
			}
			if n := strings.Count(pp, "// warning: W92"); n != 1 {
				t.Errorf("want exactly one warning, got %d:\n%s", n, pp)
			}
			// The ordinary compile is not a --pp one and says nothing.
			if out := compileFile(t, f); strings.Contains(out, tc.code) {
				t.Errorf("an ordinary compile reported %s:\n%s", tc.code, out)
			}
			// The output is still a program, warning and all.
			compileFile(t, writeNamed(t, t.TempDir(), "g.elsl", pp))
		})
	}
}
