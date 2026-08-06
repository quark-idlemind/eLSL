package script_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// ctlDefs is a two-builtin definitions set, so these tests say what they mean
// whatever upstream ships this week -- same reasoning as deprecated_test.go.
func ctlDefs() *definitions.Definitions {
	return &definitions.Definitions{
		Functions: map[string]definitions.Function{
			"llOwnerSay": {Return: "void", Arguments: []map[string]definitions.Type{
				{"msg": {Type: "string"}},
			}},
			"llStringLength": {Return: "integer", Arguments: []map[string]definitions.Type{
				{"src": {Type: "string"}},
			}},
		},
		Events: map[string]definitions.Event{"state_entry": {}},
	}
}

func runCtl(t *testing.T, pragmas []string, src string) ([]string, script.Result) {
	t.Helper()
	p := script.New(nil)
	p.Definitions = ctlDefs()
	p.Pragmas = pragmas
	var out bytes.Buffer
	r := p.Parse(&out, "ctl.lsl", []byte(src))
	for _, e := range r.Errors {
		t.Fatalf("unexpected error: %v", e)
	}
	return r.Warnings, r
}

func hasWarn(warns []string, want string) bool {
	for _, w := range warns {
		if strings.Contains(w, want) {
			return true
		}
	}
	return false
}

// TestControlByteInLiteralWarns covers the U2 lint.  Second Life accepts every
// one of these bytes and round-trips it (measured in world 2026-08-05), so the
// only correct response is a warning: the assertions below all say "warned",
// never "refused".
func TestControlByteInLiteralWarns(t *testing.T) {
	warns, _ := runCtl(t, nil, "default { state_entry() { llOwnerSay(\"A\x0fB\"); } }")
	if len(warns) != 1 {
		t.Fatalf("warnings = %q, want exactly 1", warns)
	}
	for _, want := range []string{"W9205", "ctl.lsl:1", "0x0F", "(SI)", "$char(15)", "no-warn"} {
		if !strings.Contains(warns[0], want) {
			t.Errorf("warning %q does not mention %q", warns[0], want)
		}
	}

	// The value is not changed, only reported.  A lint that silently dropped or
	// rewrote the byte would be the bug this is meant to expose.
	_, r := runCtl(t, nil, "default { state_entry() { llOwnerSay(\"A\x0fB\"); } }")
	if got := r.Script.String(); !strings.Contains(got, "A\x0fB") {
		t.Errorf("emitted %q, want the 0x0F byte untouched", got)
	}
}

// TestControlByteDELAndBoundaries pins exactly which bytes are in scope: all of
// C0 except tab and newline, plus DEL, and nothing at or above 0x20 otherwise.
func TestControlByteDELAndBoundaries(t *testing.T) {
	for _, c := range []struct {
		name string
		src  string
		want int
	}{
		{"DEL", "\x7f", 1},
		{"SOH", "\x01", 1},
		{"US", "\x1f", 1},
		{"ESC", "\x1b", 1},
		{"tab exempt", "\t", 0},
		{"space", " ", 0},
		{"high byte", "\xc3\xa9", 0}, // e-acute: legal UTF-8, goes to the grid intact
	} {
		src := "default { state_entry() { llOwnerSay(\"x" + c.src + "y\"); } }"
		warns, _ := runCtl(t, nil, src)
		if len(warns) != c.want {
			t.Errorf("%s: warnings = %q, want %d", c.name, warns, c.want)
		}
	}

	// A newline inside a literal is what a multi-line string is made of.
	warns, _ := runCtl(t, nil, "default { state_entry() { llOwnerSay(\"x\ny\"); } }")
	if len(warns) != 0 {
		t.Errorf("raw newline: warnings = %q, want none", warns)
	}
}

// TestControlByteCollapsedPerFile covers the reason the warning is bearable at
// all: the corpus idiom uses one control byte as a separator hundreds of times
// in a script, and one warning line per occurrence would be unreadable.  One
// line per file per byte value, carrying the count, is what distinguishes a
// paste (1) from a design (644, the corpus record).
func TestControlByteCollapsedPerFile(t *testing.T) {
	src := "default { state_entry() {\n" +
		"llOwnerSay(\"a\x01b\");\n" +
		"llOwnerSay(\"c\x01d\");\n" +
		"llOwnerSay(\"e\x01f\");\n" +
		"llOwnerSay(\"g\x02h\");\n} }"
	warns, _ := runCtl(t, nil, src)
	if len(warns) != 2 {
		t.Fatalf("warnings = %q, want 2 (one per byte value, not one per byte)", warns)
	}
	if !hasWarn(warns, "(3 in this file, first here)") || !hasWarn(warns, "ctl.lsl:2") {
		t.Errorf("0x01 warning should count 3 and point at the first, got %q", warns)
	}
	if !hasWarn(warns, "0x02") || hasWarn(warns, "(1 in this file") {
		t.Errorf("a lone byte should carry no count, got %q", warns)
	}
}

// TestBackslashControlByteWarns covers U3.  Measured in world 2026-08-05:
// "A\<0x0F>B" compiles in SL to the three bytes 41 0F 42 -- the backslash is
// DROPPED and the control byte kept -- and llStringLength returns 3.  elslc
// already agrees on the value; what it did not do was say that the backslash is
// doing nothing.
func TestBackslashControlByteWarns(t *testing.T) {
	src := "default { state_entry() { llOwnerSay((string)llStringLength(\"A\\\x0fB\")); } }"
	warns, r := runCtl(t, nil, src)
	if len(warns) != 1 {
		t.Fatalf("warnings = %q, want exactly 1", warns)
	}
	for _, want := range []string{"W9206", "backslash", "0x0F", "$char(15)"} {
		if !strings.Contains(warns[0], want) {
			t.Errorf("warning %q does not mention %q", warns[0], want)
		}
	}
	// The fold has to agree with Second Life, which counts three characters.
	if got := r.Script.String(); !strings.Contains(got, "llOwnerSay(\"3\")") {
		t.Errorf("emitted %q, want the length folded to 3 as SL computes it", got)
	}
}

// TestControlByteEscapeSpellingIsQuiet: under #pragma escapes the author wrote
// the byte VISIBLY.  Warning about the spelling the message itself recommends
// would be self-defeating.
func TestControlByteEscapeSpellingIsQuiet(t *testing.T) {
	warns, r := runCtl(t, []string{"escapes"},
		`default { state_entry() { llOwnerSay("A\x0fB"); } }`)
	if len(warns) != 0 {
		t.Errorf("\\x0f under #pragma escapes: warnings = %q, want none", warns)
	}
	if got := r.Script.String(); !strings.Contains(got, "A\x0fB") {
		t.Errorf("emitted %q, want the escape to still produce the byte", got)
	}
}

// TestControlByteInRawString: a backtick string exists so that a tab or newline
// can be written literally, which is why those two are exempt everywhere.  It is
// not a licence for the invisible bytes, which look no different there.
func TestControlByteInRawString(t *testing.T) {
	warns, _ := runCtl(t, nil, "default { state_entry() { llOwnerSay(`A\x0fB`); } }")
	if len(warns) != 1 || !strings.Contains(warns[0], "0x0F") {
		t.Errorf("backtick string: warnings = %q, want one naming 0x0F", warns)
	}
	warns, _ = runCtl(t, nil, "default { state_entry() { llOwnerSay(`A\tB`); } }")
	if len(warns) != 0 {
		t.Errorf("tab in a backtick string: warnings = %q, want none", warns)
	}
}

// TestNoWarnRegion covers the per-site opt-out.  It is positional: what it
// suppresses is decided by where it appears, not by a global switch, so the
// same call warns above the region and below it and is silent inside.
func TestNoWarnRegion(t *testing.T) {
	src := "default { state_entry() {\n" +
		"llOwnerSay(\"a\x01b\");\n" +
		"#pragma no-warn\n" +
		"llOwnerSay(\"c\x02d\");\n" +
		"#pragma -no-warn\n" +
		"llOwnerSay(\"e\x03f\");\n} }"
	warns, _ := runCtl(t, nil, src)
	if len(warns) != 2 {
		t.Fatalf("warnings = %q, want 2 -- the middle literal is inside the region", warns)
	}
	if hasWarn(warns, "0x02") {
		t.Errorf("the byte inside #pragma no-warn warned anyway: %q", warns)
	}
	if !hasWarn(warns, "0x01") || !hasWarn(warns, "0x03") {
		t.Errorf("a byte outside the region must still warn: %q", warns)
	}

	// An unclosed region runs to the end of the file.
	warns, _ = runCtl(t, nil, "#pragma no-warn\ndefault { state_entry() {\n"+
		"llOwnerSay(\"a\x01b\");\nllOwnerSay(\"c\x02d\");\n} }")
	if len(warns) != 0 {
		t.Errorf("unclosed region: warnings = %q, want none", warns)
	}

	// From the command line there is no position to anchor to, so it is the
	// whole compile.
	warns, _ = runCtl(t, []string{"no-warn"},
		"default { state_entry() { llOwnerSay(\"a\x01b\"); } }")
	if len(warns) != 0 {
		t.Errorf("--pragma no-warn: warnings = %q, want none", warns)
	}
}

// TestNoWarnDoesNotSilenceDollarWarn: $warn is the author asking to be told.
// Suppressing it would not be suppression, it would be losing the message.
func TestNoWarnDoesNotSilenceDollarWarn(t *testing.T) {
	src := "#pragma enhanced\n#pragma no-warn\n" +
		"default { state_entry() {\n$warn(\"mine\");\nllOwnerSay(\"a\x01b\");\n} }"
	warns, _ := runCtl(t, nil, src)
	if len(warns) != 1 || !strings.Contains(warns[0], "mine") {
		t.Fatalf("warnings = %q, want only the $warn text", warns)
	}
}
