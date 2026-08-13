package script

import (
	"bytes"
	"strings"
	"testing"
)

// MergeVars and ReorderDecls run at the very bottom of Optimize, immediately
// above the re-parse guard and ShrinkNames, and that placement is T20's answer
// to the maintainer's ruling that merge-vars belongs close to last.  They used
// to run thirteen passes further up, before HoistConstants and Simplify.
//
// Nothing pinned the placement, and it cannot be pinned by a case file that
// merely checks a merge happens: the merge happens at either position for any
// input both positions can see.  What separates the two positions is what the
// pass is SHOWN, so these tests hand it an input that only the late position
// can act on.
//
// Both passes decline a function body outright when hasJump() finds a Jump in
// it, because a jump can enter a scope without executing its declaration.  A
// `$break` is a jump, and the passes that turn a break into ordinary control
// flow -- Simplify lowering the loop's break label, then JumpToReturn -- sit
// BETWEEN the old position and the new one.  So a body whose only jump is such
// a break is declined from the old position and accepted from the new one, and
// that difference is visible in the emitted text with no defect involved.
//
// The third test pins the follow-up pass rather than the position: what stands
// under MergeVars has to be CountVars and not the CheckVars that used to, and
// the reason is a conflict with HoistConstants that only exists at the new
// position.  See the call site in optimize.go.

// mergeVarsBreakOnly has two sibling-scope locals of the same type that
// MergeVars can put in one slot, and one jump: a `$break` whose loop is the
// last statement of the body.  Simplify and JumpToReturn between them remove
// that jump, so MergeVars sees it only from the old position.
const mergeVarsBreakOnly = `#pragma enhanced merge-vars
f(integer n) {
    if (n > 0) {
        integer a = n + 1;
        llOwnerSay((string)a);
    } else {
        integer b = n + 2;
        llOwnerSay((string)b);
    }
    while (n) {
        llOwnerSay("x");
        $break;
    }
}
default { state_entry() { f(1); } }`

// reorderDeclsBreakOnly is the same shape for ReorderDecls: a rarely-read
// declaration ahead of a heavily-read one (so the pass has something to
// promote), plus the same break-only jump.
const reorderDeclsBreakOnly = `#pragma enhanced reorder-decls
f(integer n) {
    integer rare = n + 1;
    integer often = n + 2;
    llOwnerSay((string)(often + often + often + often + often +
                        often + often + often + often + often + rare));
    while (n) {
        llOwnerSay("x");
        $break;
    }
}
default { state_entry() { f(1); } }`

// hoistUnderMergeVars has enough uses of one float constant to cross
// HoistConstants' threshold, with merge-vars also on so that MergeVars' own
// follow-up pass runs.  _new_float keeps g non-constant, so the `g * 1.5`
// products are not folded away before the hoist pass counts them.
const hoistUnderMergeVars = `#pragma enhanced hoist merge-vars
float g;
default {
    state_entry() {
        g = _new_float(1.0);
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
        llOwnerSay((string)(g * 1.5));
    }
}`

func compileForOrder(t *testing.T, src string) string {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "passorder_test.lsl", []byte(src))
	if r.Fatal || r.Script == nil {
		t.Fatalf("compile failed: %v %s", r.Errors, out.String())
	}
	for _, e := range r.Errors {
		t.Errorf("%v", e)
	}
	return r.Script.String()
}

// TestMergeVarsRunsAfterTheJumpsAreGone fails if MergeVars is moved back above
// Simplify/JumpToReturn: from there the `$break` is still a Jump, hasJump()
// declines the body, and no __ZZ slot is created.
func TestMergeVarsRunsAfterTheJumpsAreGone(t *testing.T) {
	got := compileForOrder(t, mergeVarsBreakOnly)
	if strings.Contains(got, "jump ") {
		t.Fatalf("the tail passes left a jump in the body, so this test cannot "+
			"tell the two positions apart:\n%s", got)
	}
	if !strings.Contains(got, "__ZZ") {
		t.Errorf("MergeVars declined a body whose only jump was a $break the tail "+
			"passes had already removed, so it ran BEFORE them -- it must run "+
			"below JumpToReturn.  Emitted:\n%s", got)
	}
}

// TestReorderDeclsRunsAfterTheJumpsAreGone is the same observation for
// ReorderDecls, which moved down with MergeVars so the two keep cooperating
// (ReorderDecls sorts the declarations MergeVars creates, by the frequencies
// merging produces).  It fails if ReorderDecls is moved back above Simplify.
func TestReorderDeclsRunsAfterTheJumpsAreGone(t *testing.T) {
	got := compileForOrder(t, reorderDeclsBreakOnly)
	if strings.Contains(got, "jump ") {
		t.Fatalf("the tail passes left a jump in the body, so this test cannot "+
			"tell the two positions apart:\n%s", got)
	}
	rare := strings.Index(got, "integer rare")
	often := strings.Index(got, "integer often")
	if rare < 0 || often < 0 {
		t.Fatalf("both declarations should survive:\n%s", got)
	}
	if often > rare {
		t.Errorf("ReorderDecls declined a body whose only jump was a $break the "+
			"tail passes had already removed, so it ran BEFORE them -- it must "+
			"run below JumpToReturn, beside MergeVars.  Emitted:\n%s", got)
	}
}

// TestHoistSurvivesTheMergeVarsFollowUp pins the follow-up pass under
// MergeVars.  CheckVars is not a check: it propagates a write-once constant
// variable to its read sites and elides the declaration, which is exactly what
// HoistConstants just did in reverse.  At the old position that did not matter
// because HoistConstants ran later; at the new one a CheckVars here silently
// un-hoists every _K_* global.  CountVars refreshes the counts, which is all
// the follow-up was ever needed for.
func TestHoistSurvivesTheMergeVarsFollowUp(t *testing.T) {
	got := compileForOrder(t, hoistUnderMergeVars)
	if !strings.Contains(got, "_K_") {
		t.Errorf("the hoisted constant global is gone: a pass below "+
			"HoistConstants propagated it back to its read sites.  The follow-up "+
			"under MergeVars must be CountVars, not CheckVars.  Emitted:\n%s", got)
	}
}

// TestBlockDeclaresAsksTheStatements pins WHICH question blockDeclares asks.
// Three call sites now share it -- FlattenBlocks' splice, Simplify's unwrap and
// Optimize1's one-level merge -- and one of them used to ask the other form,
// `len(b.yy.scope.Identifiers) == 0`, on the stated grounds that the scope
// count was the more precise of the two.  It is not: the two disagree in two
// directions and only one of them is safe.
//
// This is the unsafe direction, and it is the one the scope count gets wrong: a
// block that holds a live declaration STATEMENT whose scope entry is missing.
// The scope count calls that block empty and merges it into its parent, which
// widens the declaration's scope and can emit `redeclaration of ...`.
// blockDeclares looks at the statements and refuses.  (The other direction --
// a scope entry outliving an ELIDED declaration -- is the common one, 429 of
// 4039 blocks over the two corpora, and there the scope count merely refuses a
// safe splice; see optimize-const.go.)
func TestBlockDeclaresAsksTheStatements(t *testing.T) {
	b := &Block{}
	b.yy.scope = &Scope{Identifiers: map[string]*Source{}}
	b.Statements = []Statement{
		&AStatement{Node: &VariableDecl{Type: INTEGER, Name: "x"}},
	}
	if len(b.yy.scope.Identifiers) != 0 {
		t.Fatal("the fixture needs an EMPTY scope for the two forms to differ")
	}
	if !blockDeclares(b) {
		t.Error("blockDeclares must answer from the statements: a block holding a " +
			"VariableDecl declares, whatever its scope map says.  Answering from " +
			"len(yy.scope.Identifiers) instead merges this block into its parent " +
			"and widens x's scope.")
	}
}
