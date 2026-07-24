package script

import (
	"io"
	"strings"
	"testing"
)

// parseWarn compiles src (with optional extra pragmas) and returns the
// Result, failing the test on a fatal parse error unless wantFatal.
func parseWarn(t *testing.T, src string, pragmas ...string) Result {
	t.Helper()
	p := New(nil)
	p.Pragmas = pragmas
	r := p.Parse(io.Discard, "test", []byte(src))
	if r.Fatal || r.Script == nil {
		for _, e := range r.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	return r
}

const warnSrc = `
old() {
    $warn("old is deprecated");
    llOwnerSay("old");
}
unused() {
    $warn("unused is deprecated");
    llOwnerSay("unused");
}
default {
    state_entry() {
        old();
        old();
    }
}`

func TestWarnReachable(t *testing.T) {
	r := parseWarn(t, warnSrc)
	if len(r.Warnings) != 1 {
		t.Fatalf("warnings = %q, want exactly 1", r.Warnings)
	}
	if !strings.Contains(r.Warnings[0], "old is deprecated") {
		t.Errorf("warning %q missing message", r.Warnings[0])
	}
	if !strings.Contains(r.Warnings[0], "test:3") {
		t.Errorf("warning %q missing file:line", r.Warnings[0])
	}
	if out := r.Script.String(); strings.Contains(out, "$warn") {
		t.Errorf("$warn leaked into output:\n%s", out)
	}
}

func TestWarnNoOptFiresAll(t *testing.T) {
	r := parseWarn(t, warnSrc, "no-optimize")
	if len(r.Warnings) != 2 {
		t.Fatalf("no-optimize warnings = %q, want 2", r.Warnings)
	}
	if out := r.Script.String(); strings.Contains(out, "$warn") {
		t.Errorf("$warn leaked into no-optimize output:\n%s", out)
	}
}

func TestWarnInlinedDedup(t *testing.T) {
	src := `
$inline tiny() {
    $warn("tiny is deprecated");
    llOwnerSay("t");
}
default {
    state_entry() {
        tiny();
        tiny();
    }
}`
	r := parseWarn(t, src)
	if len(r.Warnings) != 1 {
		t.Fatalf("inlined warnings = %q, want 1 (deduped)", r.Warnings)
	}
}
