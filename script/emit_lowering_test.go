package script_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// emit runs src through lslparse with the given pragmas and returns the
// emitted LSL.
func emit(t *testing.T, pragmas []string, src string) string {
	t.Helper()
	pp := script.New(nil)
	pp.Pragmas = pragmas
	var output bytes.Buffer
	r := pp.Parse(&output, "emit_lowering_test", []byte(src))
	if r.Fatal || r.Script == nil {
		t.Fatalf("pragmas %v: parse failed: %v %s", pragmas, r.Errors, output.String())
	}
	for _, e := range r.Errors {
		t.Errorf("pragmas %v: %v", pragmas, e)
	}
	return r.Script.String()
}

// parse is emit's tolerant sibling: it returns the emitted source and the
// error text, without failing the test, for cases that are SUPPOSED to be
// rejected.
func parse(pragmas []string, src string) (out string, errs string) {
	pp := script.New(nil)
	pp.Pragmas = pragmas
	var buf bytes.Buffer
	r := pp.Parse(&buf, "emit_lowering_test", []byte(src))
	for _, e := range r.Errors {
		errs += e.Message + "\n"
	}
	if r.Script != nil {
		out = r.Script.String()
	}
	return out, errs + buf.String()
}

// concatSrc exercises the implicit string conversion on both sides of the '+'
// and for several operand types.  The operands are parameters, not literals:
// with constants the optimized path folds the whole concatenation to a string
// and there is no cast left to look for, which would make the test vacuous.
const concatSrc = `show(integer cnt, float f, vector v) {
    llOwnerSay("i=" + cnt);
    llOwnerSay("f=" + f);
    llOwnerSay("v=" + v);
    llOwnerSay(cnt + "=i");
}
default { state_entry() { show(7, 2.5, <1,2,3>); } }`

// TestStringConcatRejectedInStandardMode: the implicit conversion is an eLSL
// EXTENSION -- LSL requires an explicit (string) cast -- so standard mode has
// to refuse it. It is a SEMANTIC extension rather than a syntactic one, so the
// lexer's $-keyword and #-directive gates never see it; without an explicit
// check it sailed through --std and --pp.
func TestStringConcatRejectedInStandardMode(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pragmas []string
	}{
		{"standard", []string{"standard"}},
		{"pretty-print", []string{"standard", "no-optimize"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := parse(tc.pragmas, concatSrc)
			if !strings.Contains(errs, "eLSL extension") {
				t.Errorf("standard mode accepted an implicit string conversion; errors were:\n%s", errs)
			}
		})
	}
}

// TestStringConcatCoercionAllModes covers a lowering that is REQUIRED rather
// than optimizing: eLSL allows `"n=" + count`, LSL does not, so the (string)
// cast has to be materialized in the emitted source.  It used to be performed
// only by CheckUndefined, which runs from Optimize() -- so --noopt emitted a
// bare `"n=" + count` that the Second Life compiler rejects with
// "Type mismatch".  (Same hazard class that once dropped $init.)
//
// The test-case format cannot express this: its OUTPUT section is compared for
// the optimized run only, and its RESULT run executes the tree, where the
// missing cast is invisible.
func TestStringConcatCoercionAllModes(t *testing.T) {
	const src = concatSrc
	for _, tc := range []struct {
		name    string
		pragmas []string
	}{
		{"optimized", nil},
		{"no-optimize", []string{"no-optimize"}},
		// standard / pretty-print are covered by
		// TestStringConcatRejectedInStandardMode: there the construct must be
		// REFUSED, not lowered.
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := emit(t, tc.pragmas, src)
			// Every non-string operand must carry an explicit cast in the
			// emitted source, on whichever side of the '+' it appears.
			for _, want := range []string{
				`"i=" + (string)cnt`,
				`"f=" + (string)f`,
				`"v=" + (string)v`,
				`(string)cnt + "=i"`,
			} {
				if !strings.Contains(got, want) {
					t.Errorf("missing materialized cast %q; SL rejects an uncast"+
						" concatenation with \"Type mismatch\"\n%s", want, got)
				}
			}
		})
	}
}

// TestTailRecursionTerminatesValueFunction covers SL's purely SYNTACTIC
// "all code paths return a value" check.  TailRecursion turns `return f(...)`
// into a parameter reassignment plus a backward jump, leaving a value-returning
// body whose last statement is `jump`.  SL does not know the jump never falls
// through and REJECTS the upload, so the script is unusable -- lslsim runs it
// happily, which is why the existing RESULT tests never noticed.
func TestTailRecursionTerminatesValueFunction(t *testing.T) {
	for _, tc := range []struct {
		name, src, wantReturn string
	}{
		{
			name: "integer",
			src: `integer sum(integer n, integer acc) {
    if (n <= 0) return acc;
    return sum(n - 1, acc + n);
}
default { state_entry() { llOwnerSay((string)sum(5, 0)); } }`,
			wantReturn: "return 0;",
		},
		{
			name: "list",
			src: `list build(integer n, list acc) {
    if (n <= 0) return acc;
    return build(n - 1, acc + [n]);
}
default { state_entry() { llOwnerSay(llList2CSV(build(3, []))); } }`,
			wantReturn: "return [];",
		},
		{
			name: "string",
			src: `string rep(integer n, string acc) {
    if (n <= 0) return acc;
    return rep(n - 1, acc + "x");
}
default { state_entry() { llOwnerSay(rep(3, "")); } }`,
			wantReturn: `return "";`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := emit(t, nil, tc.src)
			if !strings.Contains(got, "jump ") {
				t.Fatalf("tail recursion was not converted to a loop:\n%s", got)
			}
			if !strings.Contains(got, tc.wantReturn) {
				t.Errorf("value-returning body ends in a jump with no %q;"+
					" SL rejects this with \"Not all code paths return a value\"\n%s",
					tc.wantReturn, got)
			}
		})
	}
}

// TestVectorFoldNeverEmitsNil guards the all-or-nothing contract on folded
// vector and rotation constants.
//
// FloatConstant.Binop returns nil for a result that is not float32-exact,
// meaning "this has no literal spelling, leave the expression in source form";
// doBinop honours that by rebuilding the unfolded Binop. Vector.Binop and
// Quaternion.Binop used to store that nil straight into a component and return
// a non-nil aggregate, which defeated the fallback and printed Go's "<nil>"
// into the generated LSL:
//
//	<0.1, 0.2, 0.3> * 3   ->   <<nil>, <nil>, 0.90000004>
//
// "<<nil>" lexes as "<<", which surfaced as the very confusing
// "internal error: generated code failed to re-parse: syntax error:
// unexpected SHIFT_LEFT" — i.e. lslparse could not compile the script at all.
func TestVectorFoldNeverEmitsNil(t *testing.T) {
	// Components that are not exactly representable in float32 are the
	// trigger; 0.5/0.25/0.125 fold cleanly and must keep doing so.
	for _, expr := range []string{
		"<0.1, 0.2, 0.3> * 3",
		"<0.1, 0.2, 0.3> * 3.0",
		"<0.1, 0.2, 0.3> / 3",
		"<0.1, 0.2, 0.3> + <1, 1, 1>",
		"<0.1, 0.2, 0.3> - <0.1, 0.1, 0.1>",
		"<0.1, 2, 3> * 3",
		"<1, 0.2, 3> * 3",
		"<0.5, 0.25, 0.125> * 2",
		"<1, 2, 3> * 3",
		"<0.1, 0.2, 0.3, 0.4> * 3",
		"<0.1, 0.2, 0.3, 0.4> + <0.1, 0.1, 0.1, 0.1>",
	} {
		t.Run(expr, func(t *testing.T) {
			src := "default { state_entry() { llOwnerSay((string)(" + expr + ")); } }"
			got := emit(t, nil, src)
			if strings.Contains(got, "<nil>") {
				t.Errorf("emitted a nil component into the generated LSL:\n%s", got)
			}
		})
	}
}

// TestStandardModeKeepsCode guards against `--std` deleting the script.
//
// "standard" mode is a FRONT-END restriction -- it refuses the eLSL
// enhancements -- it does not mean "skip translation" and does not disable
// optimization. Translate() used to return early for it, skipping the setup
// (scope/reference/type resolution) that the optimizer depends on, while
// lex.go still ran Optimize() because that is gated only on "no-optimize".
// The liveness passes then saw no live references and elided EVERYTHING:
// `lslparse --std foo.lsl` emitted `default { state_entry() { } }` for
// ordinary valid standard LSL. It compiled, so nothing complained; the script
// just did nothing. `--pp` escaped only because it implies --noopt.
func TestStandardModeKeepsCode(t *testing.T) {
	const src = `integer g = 5;
show(integer c) { llOwnerSay("v=" + (string)c); }
default {
    state_entry() {
        llOwnerSay("direct");
        show(7);
        llOwnerSay((string)g);
    }
}`
	got := emit(t, []string{"standard"}, src)
	for _, want := range []string{`llOwnerSay("direct")`, "show(7)", "show(integer c)"} {
		if !strings.Contains(got, want) {
			t.Errorf("--std deleted %q from the script:\n%s", want, got)
		}
	}
	// ...and optimization must still happen in standard mode: the global read
	// folds to its constant value.
	if !strings.Contains(got, `llOwnerSay("5")`) {
		t.Errorf("--std stopped optimizing (expected the global read to fold):\n%s", got)
	}
}

// TestStandardModeRejectsELSL is the companion guard: whatever else changes,
// --std must keep refusing the eLSL enhancements. That is its entire purpose.
func TestStandardModeRejectsELSL(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"dollar-keyword", "$const N = 5;\ndefault { state_entry() { llOwnerSay((string)N); } }",
			"$ keywords not allowed"},
		{"hash-directive", "#pragma hoist\ndefault { state_entry() { llOwnerSay(\"x\"); } }",
			"# directives not allowed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pp := script.New(nil)
			pp.Pragmas = []string{"standard"}
			var out bytes.Buffer
			r := pp.Parse(&out, "std_reject", []byte(tc.src))
			all := out.String()
			for _, e := range r.Errors {
				all += e.Message
			}
			if !strings.Contains(all, tc.want) {
				t.Errorf("--std accepted an eLSL enhancement; wanted %q, got: %s", tc.want, all)
			}
		})
	}
}

// TestVoidTailRecursionUnterminated is the companion guard: a void function
// needs no terminator, so the fix above must not add bytes there.
func TestVoidTailRecursionUnterminated(t *testing.T) {
	const src = `countDown(integer n) {
    if (n <= 0) return;
    llOwnerSay((string)n);
    countDown(n - 1);
}
default { state_entry() { countDown(3); } }`
	got := emit(t, nil, src)
	if strings.Contains(got, "return 0;") {
		t.Errorf("added a needless terminator to a void function:\n%s", got)
	}
}
