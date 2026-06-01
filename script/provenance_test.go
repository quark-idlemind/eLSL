package script

import (
	"bytes"
	"strings"
	"testing"
)

// TestProvenanceInit checks that the post-parse InitProvenance pass stamps
// line-emitting nodes with their source origin (file, line, function, name).
func TestProvenanceInit(t *testing.T) {
	// Line numbers matter below; keep this layout in sync with the asserts.
	src := "#pragma provenance\n" + // 1
		"#pragma no-optimize\n" + // 2
		"integer g;\n" + // 3
		"foo() {\n" + // 4
		"integer x;\n" + // 5
		"x = 1;\n" + // 6
		"}\n" + // 7
		"default {\n" + // 8
		"state_entry() {\n" + // 9
		"llOwnerSay(\"hi\");\n" + // 10
		"}\n" + // 11
		"}\n" // 12

	var out bytes.Buffer
	r := New(nil).Parse(&out, "test.lsl", []byte(src))
	if len(r.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %v", r.Errors)
	}

	type vkey struct{ fn, name string }
	vars := map[vkey]Provenance{}
	funcs := map[string]Provenance{}
	r.Script.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch v := n.(type) {
		case *VariableDecl:
			if len(v.Provenance) == 1 {
				vars[vkey{v.Provenance[0].Function, v.Provenance[0].Name}] = v.Provenance[0]
			}
		case *Function:
			if len(v.Provenance) == 1 {
				funcs[v.Provenance[0].Function] = v.Provenance[0]
			}
		case *Event:
			if len(v.Provenance) == 1 {
				funcs[v.Provenance[0].Function] = v.Provenance[0]
			}
		}
		return true
	})

	// Local x in foo: function "foo", name "x", main file (""), line 5.
	if p, ok := vars[vkey{"foo", "x"}]; !ok {
		t.Errorf("no provenance for local x in foo; vars=%v", vars)
	} else {
		if p.File != "" {
			t.Errorf("x.File = %q, want \"\"", p.File)
		}
		if p.Line != 5 {
			t.Errorf("x.Line = %d, want 5", p.Line)
		}
	}

	// Global g: no enclosing function, line 3.
	if p, ok := vars[vkey{"", "g"}]; !ok {
		t.Errorf("no provenance for global g; vars=%v", vars)
	} else if p.Line != 3 {
		t.Errorf("g.Line = %d, want 3", p.Line)
	}

	// The function and the event are stamped with their own names.
	if p, ok := funcs["foo"]; !ok {
		t.Errorf("function foo not stamped; funcs=%v", funcs)
	} else if p.Line != 4 {
		t.Errorf("foo.Line = %d, want 4", p.Line)
	}
	if _, ok := funcs["state_entry"]; !ok {
		t.Errorf("event state_entry not stamped; funcs=%v", funcs)
	}
}

// TestProvenancePrint checks that the String() methods emit the provenance
// comments under #pragma provenance.  It uses substring checks (not a full
// OUTPUT compare) because #pragma no-optimize emits many empty ";" statements
// that are irrelevant here.
func TestProvenancePrint(t *testing.T) {
	src := "#pragma provenance\n" + // 1
		"#pragma no-optimize\n" + // 2
		"integer glob;\n" + // 3
		"foo(integer a) {\n" + // 4
		"integer x;\n" + // 5
		"x = a + 1;\n" + // 6
		"if (x > 2) {\n" + // 7
		"glob = x;\n" + // 8
		"}\n" + // 9
		"}\n" + // 10
		"default {\n" + // 11
		"state_entry() {\n" + // 12
		"llOwnerSay(\"a\\nb\");\n" + // 13 (escaped newline stays one line)
		"}\n" + // 14
		"}\n" // 15

	var out bytes.Buffer
	r := New(nil).Parse(&out, "test.lsl", []byte(src))
	if len(r.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %v", r.Errors)
	}
	got := r.Script.String()

	want := []string{
		"integer glob; //# :3::glob",                 // global: empty function, has name
		"foo(integer a) { //# :4:foo",                // function header line (block's "{")
		"integer x; //# :5:foo:x",                    // local decl: function + name
		"x = a + 1; //# :6:foo",                      // statement in foo
		"glob = x; //# :8:foo",                       // statement inside the if body
		"state_entry() { //# :12:state_entry",        // event header line
		"llOwnerSay(\"a\\nb\"); //# :13:state_entry", // escaped multi-line string -> one line
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing annotated line:\n  want substring: %q\n--- got ---\n%s", w, got)
			break
		}
	}
}

func mustParseProv(t *testing.T, src string) string {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "test.lsl", []byte(src))
	if len(r.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %v", r.Errors)
	}
	return r.Script.String()
}

// TestProvenanceForcedInline checks that a forced (`inline`) function inlined
// during Translate still reports the callee as the origin -- the pre-Translate
// stamp is carried into the cloned body by Clone.
func TestProvenanceForcedInline(t *testing.T) {
	src := "#pragma enhanced provenance\n" + // 1
		"inline say(string s) {\n" + // 2
		"llOwnerSay(s);\n" + // 3
		"}\n" + // 4
		"default {\n" + // 5
		"state_entry() {\n" + // 6
		"say(\"hi\");\n" + // 7
		"}\n" + // 8
		"}\n" // 9
	got := mustParseProv(t, src)
	if !strings.Contains(got, "llOwnerSay(\"hi\"); //# :3:say") {
		t.Errorf("inlined line should name the callee (say:3):\n%s", got)
	}
}

// TestProvenanceMergeVars checks that a merge-vars slot lists every merged
// variable's origin.
func TestProvenanceMergeVars(t *testing.T) {
	src := "#pragma enhanced provenance merge-vars\n" + // 1
		"foo(integer a) {\n" + // 2
		"{\n" + // 3
		"integer x;\n" + // 4
		"x = a + 1;\n" + // 5
		"llOwnerSay((string)x);\n" + // 6
		"llOwnerSay((string)x);\n" + // 7
		"}\n" + // 8
		"{\n" + // 9
		"integer found;\n" + // 10
		"found = a + 2;\n" + // 11
		"llOwnerSay((string)found);\n" + // 12
		"llOwnerSay((string)found);\n" + // 13
		"}\n" + // 14
		"}\n" + // 15
		"default { state_entry() { foo(llGetUnixTime()); } }\n" // 16
	got := mustParseProv(t, src)
	if !strings.Contains(got, "//# :4:foo:x, :10:foo:found") {
		t.Errorf("merge-vars slot should list both merged origins (x:4, found:10):\n%s", got)
	}
}
