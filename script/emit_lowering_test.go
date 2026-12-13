package script_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// emit runs src through elslc with the given pragmas and returns the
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
// check it sailed through --std.
//
// Both cases are standard mode; the second pins that adding no-optimize does
// not open a hole in it.  It is no longer the --pp case: --pp does not imply
// "standard", because it pretty-prints eLSL, which may use extensions.
func TestStringConcatRejectedInStandardMode(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pragmas []string
	}{
		{"standard", []string{"standard"}},
		{"standard+no-optimize", []string{"standard", "no-optimize"}},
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
// through and REJECTS the upload, so the script is unusable -- elslsim runs it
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

// lastStatementOfFirstFunction returns the final statement of the first
// function in emitted, i.e. the last non-blank line before the `}` that closes
// it at indent 0.  The tail-recursion terminator has to be the LAST thing in
// the body -- `strings.Contains` would also be satisfied by a `return 0;` the
// user wrote in the middle of it.
func lastStatementOfFirstFunction(t *testing.T, emitted string) string {
	t.Helper()
	lines := strings.Split(emitted, "\n")
	for i, line := range lines {
		if line != "}" {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if s := strings.TrimSpace(lines[j]); s != "" {
				return s
			}
		}
	}
	t.Fatalf("no function close brace in:\n%s", emitted)
	return ""
}

// TestTailRecursionTerminatesBranchedBody covers the shapes where the tail call
// is rewritten inside a BRANCH, so the jump ends an arm rather than the body.
//
// The first version of the terminator pass only looked at the body's last
// statement, which is the `if` in every case below -- so nothing was appended
// and SL still refused the emitted script with "Not all code paths return a
// value", while the source compiled clean.  Verified against the real SL front
// end before and after.
func TestTailRecursionTerminatesBranchedBody(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
	}{
		{
			// The body ends in an if/else: the then-arm becomes a jump, the
			// else-arm returns.  SL sees one arm that does not return.
			name: "braced if/else",
			src: `string g(integer n, string s) {
    if (n <= 0) {
        return s;
    } else {
        return g(n - 1, s + "x");
    }
}
default { state_entry() { llOwnerSay(g(3, "")); } }`,
			want: `return "";`,
		},
		{
			// UnwrapTerminatingElse unwraps `else return acc;` after the
			// jump-ended then-arm so the function body ends in `return acc;`
			// directly -- SL accepts it without a dummy `return 0;`.
			name: "unbraced if/else",
			src: `integer f(integer n, integer acc) {
    if (n > 0)
        return f(n - 1, acc + n);
    else
        return acc;
}
default { state_entry() { llOwnerSay((string)f(5, 0)); } }`,
			want: "return acc;",
		},
		{
			// A jump-ended loop body: SL does not reason about `while (1)`
			// either, so the terminator belongs after the loop.  This shape's
			// own SOURCE is refused by SL, so appending it makes the output
			// strictly more acceptable than its input.
			name: "jump inside while(1)",
			src: `integer f(integer n, integer acc) {
    while (1) {
        if (n <= 0) return acc;
        return f(n - 1, acc + n);
    }
}
default { state_entry() { llOwnerSay((string)f(5, 0)); } }`,
			want: "return 0;",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := emit(t, nil, tc.src)
			if !strings.Contains(got, "jump ") {
				t.Fatalf("tail recursion was not converted to a loop:\n%s", got)
			}
			if last := lastStatementOfFirstFunction(t, got); last != tc.want {
				t.Errorf("function body ends %q, want %q;"+
					" SL rejects a value-returning body it believes can fall"+
					" through with \"Not all code paths return a value\"\n%s",
					last, tc.want, got)
			}
		})
	}
}

// TestNoTerminatorWhenBodyAlreadyReturns is the other half of the contract: the
// pass must stay quiet for an ordinary function, or every script in the corpus
// grows a dead return.
func TestNoTerminatorWhenBodyAlreadyReturns(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"plain return", `integer f() { return 1; }
default { state_entry() { llOwnerSay((string)f()); } }`},
		{"both arms return", `integer f(integer c) { if (c) { return 1; } else { return 2; } }
default { state_entry() { llOwnerSay((string)f(1)); } }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := emit(t, nil, tc.src)
			if strings.Contains(got, "jump ") {
				t.Fatalf("unexpected loop conversion, test no longer covers its case:\n%s", got)
			}
			if n := strings.Count(got, "return"); n != strings.Count(tc.src, "return") {
				t.Errorf("terminator added to a body that already returns on every"+
					" path (%d returns emitted):\n%s", n, got)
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
// unexpected SHIFT_LEFT" — i.e. elslc could not compile the script at all.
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
		// rotation * scalar is not valid LSL (real SL rejects it), so it is no
		// longer a fold path.  Cover the 4-component (rotation) aggregate two
		// ways: a NON-float32-exact rotation add, which DECLINES to fold (0.1+0.1
		// is not f32-exact) and is emitted in source form; and a float32-exact
		// rotation add, which DOES materialize a folded *Quaternion -- the only
		// remaining way to exercise a successful foldedQuaternion, and the case
		// that would actually emit a nil component if the all-or-nothing contract
		// were broken.
		"<0.1, 0.2, 0.3, 0.4> + <0.1, 0.1, 0.1, 0.1>",
		"<0.5, 0.25, 0.125, 0.0625> + <0.5, 0.25, 0.125, 0.0625>",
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
// `elslc --std foo.lsl` emitted `default { state_entry() { } }` for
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
