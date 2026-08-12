package script

import (
	"reflect"
	"testing"
)

// One non-constant `$const` initializer earns one message.
//
// The grammar action for `$const A = e;` folds e, and when the fold yields
// nothing it makes the const a name for the expression itself -- which is legal
// only if the expression is constant, so the action asks isConstExpr and
// reports E0008 (E0009 for the `?=` form) when it is not.  It then handed that
// same node to newConst, which asked isConstExpr again and reported E3022 about
// it: one mistake, two messages, at two positions, the second saying strictly
// less than the first (C53).  Every one of the 57 corpus files that reported
// E0008 reported E3022 with it, so the pair was what a user actually saw.
//
// This cannot be a test_cases case: `ERROR:` lines are substring assertions
// (script/Testing.md), and "consts must be constants" is a substring of BOTH
// messages, so a case asserting it stays green with the duplicate fully
// restored.  Counting is the point, so the check is in Go -- the same shape
// structonce_test.go takes for the struct diagnostics U15 deduplicated, and
// diagCounts is shared with it.
//
// The counts are per DIAGNOSTIC CODE, not per line of output: an input can
// legitimately produce more than one message, and the last two cases are
// exactly that.

func TestConstDiagnosticsReportedOnce(t *testing.T) {
	const tail = "\ndefault { state_entry() { llOwnerSay(\"x\"); } }"

	for _, tt := range []struct {
		name string
		src  string
		want map[int]int
	}{{
		// C53's repro.  E0008 stands at the initializer and names it; E3022
		// stood at the const's own name and said only that something was
		// wrong.
		name: "a call initializer reports at the initializer only",
		src:  "$const A = llGetTime();" + tail,
		want: map[int]int{E0008: 1},
	}, {
		// The `?=` form is a separate production with its own copy of the
		// check, so it had its own copy of the duplicate and needs its own
		// case: a fix applied to one action alone passes the case above.
		name: "the ?= form reports at the initializer only",
		src:  "$const A ?= llGetTime();" + tail,
		want: map[int]int{E0009: 1},
	}, {
		// The other side of the rule, and the guard against over-suppression.
		// Two bad initializers are two lines the author has to edit, so both
		// report: a fix that made the ACTION defer to the record -- rather
		// than newConst, which is the site with nothing to add -- would print
		// one message here and send them round the compile loop twice.
		//
		// It does NOT discriminate the record's key.  Keying it globally
		// instead of per initializer node passes every case in this table,
		// because the only reader of the record is E3022 and no input reaches
		// E3022 at all today (see reportedNonConst).  The key is chosen for
		// the reader that a later change adds, not for a count this test can
		// see.
		name: "two bad consts each report",
		src:  "$const A = llGetTime();\n$const B = llFrand(1.0);" + tail,
		want: map[int]int{E0008: 2},
	}, {
		// Both forms in one file, for the same reason: the two actions record
		// into one map, and neither may consume the other's entry.
		name: "the two forms do not consume each other",
		src:  "$const A = llGetTime();\n$const B ?= llFrand(1.0);" + tail,
		want: map[int]int{E0008: 1, E0009: 1},
	}, {
		// A write is not a constant however constant its right side looks, and
		// it reaches the same pair of sites as a call does.
		name: "an assignment initializer reports once",
		src:  "integer g;\n$const A = (g = 1);" + tail,
		want: map[int]int{E0008: 1},
	}, {
		// A DIFFERENT diagnostic about the same initializer is not touched:
		// `[1, [2]]` is refused by the grammar for the nested list (E0016) and
		// by the const rule for not being constant, and both are the author's
		// to fix.  Suppression is of the second COPY, not of the second
		// message.
		name: "an unrelated diagnostic about the same initializer survives",
		src:  "$const L = [1, [2]];" + tail,
		want: map[int]int{E0016: 1, E0008: 1},
	}, {
		// The $NaN clause rides on E0008 (C67), so it is the same one message,
		// with the remedy appended.
		name: "a $NaN const keeps its one message and its hint",
		src:  "$const BAD = $NaN;" + tail,
		want: map[int]int{E0008: 1},
	}, {
		// The control.  A constant expression with no literal spelling is a
		// perfectly good const and says nothing at all -- without this,
		// "reports once" would be satisfied by a compiler that reported
		// everything once, including what it should accept.
		name: "an unfoldable but constant initializer reports nothing",
		src:  "$const A = 512.0 / 303.0;\n$const K = (key)\"abc\";" + tail,
		want: map[int]int{},
	}} {
		t.Run(tt.name, func(t *testing.T) {
			// Both modes.  The refusal happens in the grammar action, ahead of
			// the optimizer, so -O off must not change the count either.
			for _, mode := range []struct {
				name    string
				pragmas []string
			}{
				{"default", nil},
				{"no-optimize", []string{"no-optimize"}},
			} {
				got := diagCounts(t, tt.src, mode.pragmas...)
				for code, want := range tt.want {
					if got[code] != want {
						t.Errorf("%s: E%d reported %d times, want %d (all codes: %v)",
							mode.name, code, got[code], want, got)
					}
				}
				for code, n := range got {
					if _, ok := tt.want[code]; !ok {
						t.Errorf("%s: unexpected E%d, reported %d times", mode.name, code, n)
					}
				}
			}
		})
	}
}

// TestExpressionNodesAreComparable pins the invariant nonConstInits rests on.
// It is keyed by Expression, and Go panics at run time -- "hash of unhashable
// type" -- if a key's dynamic type is a struct holding a slice, a map or a
// func.  Every AST node is used through a pointer today, so every key is a
// pointer and comparing them is comparing identities, which is what the record
// means.  A node type introduced as a VALUE would turn a compile that was only
// going to fail into a crash, so the invariant is asserted rather than assumed.
func TestExpressionNodesAreComparable(t *testing.T) {
	iface := reflect.TypeOf((*Expression)(nil)).Elem()
	all := reflect.TypeOf(AllTypes{})
	found := 0
	for i := 0; i < all.NumField(); i++ {
		ft := all.Field(i).Type
		if !ft.Implements(iface) {
			continue
		}
		found++
		if ft.Kind() != reflect.Ptr {
			t.Errorf("%s implements Expression as a %s, not a pointer: "+
				"map[Expression]bool in scope.go can panic on it", all.Field(i).Name, ft.Kind())
		}
	}
	// AllTypes is generated from types.go, so a rename or a change of shape
	// there could leave this walking nothing and passing for the wrong reason.
	if found < 10 {
		t.Errorf("only %d Expression implementors found in AllTypes; the walk has stopped seeing them", found)
	}
}
