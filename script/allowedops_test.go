package script

import (
	"fmt"
	"testing"
)

// TestAssignOpResultIsLHSType pins the one rule every assignment row in
// allowedOps must obey: the value of an assignment IS the variable it assigned
// to, so the result type is the type of the LEFT operand -- with one
// exception SL measures, `integer *= float`, which SL types float.  Any other
// row that says otherwise is a typo, and it bites in both directions -- elslc
// refuses valid code and accepts code SL will not compile.
//
// {DIV_ASSIGN, VECTOR, QUATERNION} said QUATERNION, so
//
//	vector w = (v /= r);      was refused ("vector initialized with rotation")
//	rotation q = (v /= r);    was accepted and emitted
//
// while SL compiles and runs the first and refuses the second (both probed
// in-world 2026-07-27).  The MUL_ASSIGN row three lines away had it right,
// which is what a typo looks like.
//
// This is a table test, not a language test: it needs no oracle, because the
// rule follows from what an assignment is.
func TestAssignOpResultIsLHSType(t *testing.T) {
	checked := 0
	for key, result := range allowedOps {
		op, lhs := key[0], key[1]
		if op != '=' && !assignment[op] {
			continue
		}
		checked++
		if key == [3]KeyWord{MUL_ASSIGN, INTEGER, FLOAT} {
			// The one row SL itself breaks the rule for: it types `i *= f`
			// float, measured (S31 follow-up; intmulfloat.go).
			if result != FLOAT {
				t.Errorf("allowedOps[*= integer float] = %v, want float (measured in SL)", opName(result))
			}
			continue
		}
		if result != lhs {
			t.Errorf("allowedOps[%v %v %v] = %v, want %v (an assignment yields its left operand's type)",
				opName(op), opName(lhs), opName(key[2]), opName(result), opName(lhs))
		}
	}
	if checked == 0 {
		t.Fatal("no assignment rows found in allowedOps -- has the table moved?")
	}
}

// opName renders a KeyWord for the messages above.  keyWordName covers the
// named tokens; the single-character operators (like '=') are not in it.
func opName(k KeyWord) string {
	if k == 0 {
		return "none"
	}
	if name, ok := keyWordName[k]; ok {
		return name
	}
	if k < 256 {
		return string(rune(k))
	}
	return fmt.Sprintf("KeyWord(%d)", int(k))
}
