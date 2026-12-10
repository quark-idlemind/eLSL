package script

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
)

// Review G7 (CodeReview.md "### Group 7") findings that need a Go test: the
// WalkStates internals (G7.1), the shrink-names index overflow (G7.10), and
// the optimized-only leg of the unbraced-label jump (G7.4.1), whose RESULT
// case cannot get past the printer defect G7.4.2 in the no-optimize leg.

// g7WalkReached parses src WITHOUT optimizing, runs WalkStates once, and
// reports whether a call to callee was reached and whether the function
// callee survived the sweep.
func g7WalkReached(t *testing.T, src, callee string) (reached, kept bool) {
	t.Helper()
	lex := newLexer(io.Discard, "review_g7.lsl", []byte(src), nil)
	if code := lex.parse(); code != 0 || len(lex.errors) != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	lex.script.WalkStates(func(n Node) {
		if c, ok := n.(*Call); ok && c.Name == callee {
			reached = true
		}
	})
	for _, g := range lex.script.Globals.Globals {
		if f, ok := g.(*Function); ok && f.Name == callee {
			kept = true
		}
	}
	return reached, kept
}

// G7.1.1 -- CONFIRMED (missed optimization, not a miscompile).  Because the
// walk is DepthFirst, sweep(*If) runs after its Body has already been walked,
// so the isFalse guard cannot stop a call in a constant-false arm from being
// reached; dead() survives this WalkStates run.  Later folding plus a later
// WalkStates still removes it end to end.
func TestReviewG7_WalkStatesPrunesConstantFalseIf(t *testing.T) {
	t.Skip("CONFIRMED G7.1.1: DepthFirst walk reaches calls inside if (0) arms; WalkStates keeps dead()")
	src := `dead() { llOwnerSay("dead"); }
default { state_entry() { if (0) dead(); llOwnerSay("x"); } }
`
	reached, kept := g7WalkReached(t, src, "dead")
	if reached || kept {
		t.Errorf("call in constant-false if arm: reached=%v kept=%v, want both false", reached, kept)
	}
}

// G7.1.2 -- LATENT (REFUTED as a live bug).  `do { live(); } while (0);`
// runs its body once.  The inverted isFalse guard in sweep's *Do arm would
// skip it, but the DepthFirst walk visits the body first, so live() is
// reached today.  Regression guard for a switch to SelfFirst.
func TestReviewG7_WalkStatesDoWhileFalseBodyReached(t *testing.T) {
	src := `live() { llOwnerSay("live"); }
default { state_entry() { do { live(); } while (0); } }
`
	reached, kept := g7WalkReached(t, src, "live")
	if !reached || !kept {
		t.Errorf("do-while(0) body: reached=%v kept=%v, want both true", reached, kept)
	}
}

// G7.1.3 -- LATENT (REFUTED as a live bug).  sweep's *Block arm sets elide
// on a *Jump without following the target, but the DepthFirst child walk has
// already called sweep on the *Jump itself, whose top-level arm does follow
// it.  A function reached only after the label is kept.  The jump is
// unconditional, so the code after the label is reachable ONLY through the
// jump target (audit: a conditional jump let fall-through reach it).
func TestReviewG7_WalkStatesFollowsJumpInBlock(t *testing.T) {
	src := `live() { llOwnerSay("live"); }
default { state_entry() { jump L; llOwnerSay("a"); @L; live(); } }
`
	reached, kept := g7WalkReached(t, src, "live")
	if !reached || !kept {
		t.Errorf("code after jump target: reached=%v kept=%v, want both true", reached, kept)
	}
}

// G7.4.1 -- CONFIRMED.  The optimized compile of a jump to a label that is
// the unbraced body of an if deletes the label and everything after it,
// leaving a dangling `jump L;`.  Under the suite's forced verify-output this
// surfaces as an internal re-parse error; the CLI (no verify-output) exits 0.
func TestReviewG7_JumpToUnbracedIfLabelOptimized(t *testing.T) {
	t.Skip("CONFIRMED G7.4.1: Sweep drops `if (n) @L;` and the code after it; optimized output is a dangling `jump L;`")
	for _, kw := range []string{"if", "while"} {
		src := fmt.Sprintf(`helper() { llOwnerSay("helper"); }
default { state_entry() {
  integer n = llGetStartParameter();
  jump L;
  llOwnerSay("skipped");
  %s (n) @L;
  helper();
}}
`, kw)
		var out bytes.Buffer
		r := New(nil).Parse(&out, "review_g7_"+kw+".lsl", []byte(src))
		if len(r.Errors) != 0 {
			t.Errorf("%s: errors: %v", kw, r.Errors)
			continue
		}
		got := r.Script.String()
		if !strings.Contains(got, `llOwnerSay("helper")`) && !strings.Contains(got, "helper()") {
			t.Errorf("%s: code after the label was deleted:\n%s", kw, got)
		}
	}
}

// G7.10 -- CONFIRMED.  shrinkIdxToName handles only 1- and 2-character
// names; index 2756 (52 + 52*52) indexes shrinkAlphabet[52] and panics.
func TestReviewG7_ShrinkIdxToNameBeyondTwoChars(t *testing.T) {
	t.Skip("CONFIRMED G7.10: shrinkIdxToName(2756) panics: index out of range [52] with length 52")
	seen := map[string]int{}
	for idx := 0; idx < 2756+52*52*2; idx++ {
		var name string
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("shrinkIdxToName(%d) panicked: %v", idx, p)
				}
			}()
			name = shrinkIdxToName(idx)
		}()
		if prev, dup := seen[name]; dup {
			t.Fatalf("shrinkIdxToName(%d) = %q, same as index %d", idx, name, prev)
		}
		seen[name] = idx
	}
}

// G7.10, end to end -- CONFIRMED.  A script with 2,800 globals under
// #pragma shrink-names crashes the compiler.
func TestReviewG7_ShrinkNamesManyGlobals(t *testing.T) {
	t.Skip("CONFIRMED G7.10: shrink-names over 2,800 globals panics in ShrinkNames")
	const n = 2800
	var src strings.Builder
	src.WriteString("#pragma shrink-names\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&src, "integer gvar%d;\n", i)
	}
	src.WriteString("default { state_entry() {\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&src, "gvar%d = llGetStartParameter() + %d;\n", i, i)
	}
	src.WriteString("llOwnerSay((string)(gvar0")
	for i := 1; i < n; i++ {
		fmt.Fprintf(&src, " + gvar%d", i)
	}
	src.WriteString("));\n} }\n")

	var r Result
	func() {
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("compiler panicked: %v", p)
			}
		}()
		var out bytes.Buffer
		r = New(nil).Parse(&out, "review_g7_shrink.lsl", []byte(src.String()))
	}()
	if len(r.Errors) != 0 {
		t.Fatalf("errors: %v", r.Errors[:min(3, len(r.Errors))])
	}
}

// G7.N1 -- CONFIRMED as described (optimization note, not a bug).
// CheckSideEfects is one declaration-order pass that never revisits a
// verdict: a() calls b() declared after it, b is still SideEffectUnknown
// when a is classified, so a is locked HasSideEffect although b turns out
// NoSideEffect.  Practical reach is small: hasSideEffect counts any
// *Return or *VariableDecl as an effect, so value-returning functions are
// never pure whatever the order.
func TestReviewG7_CheckSideEffectsDeclarationOrder(t *testing.T) {
	t.Skip("CONFIRMED G7.N1: a() calling later-declared pure b() is locked HasSideEffect")
	src := `a(integer x) { b(x); }
b(integer x) { x + 1; }
default { state_entry() { a(llGetStartParameter()); } }
`
	lex := newLexer(io.Discard, "review_g7_side.lsl", []byte(src), nil)
	if code := lex.parse(); code != 0 || len(lex.errors) != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	effects := func() map[string]SideEffect {
		m := map[string]SideEffect{}
		for _, g := range lex.script.Globals.Globals {
			if f, ok := g.(*Function); ok && f.Source != nil {
				m[f.Name] = f.Source.SideEffect
			}
		}
		return m
	}
	lex.script.CheckSources() // resolve Call.Source, as the pipeline does first
	lex.script.CheckSideEfects()
	lex.script.CheckSideEfects() // the optimize loop runs it repeatedly
	got := effects()
	if got["b"] != NoSideEffect {
		t.Fatalf("fixture: b = %v, want NoSideEffect", got["b"])
	}
	if got["a"] != NoSideEffect {
		t.Errorf("a = %v (b = %v), want NoSideEffect", got["a"], got["b"])
	}
}
