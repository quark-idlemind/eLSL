package script

import (
	"io"
	"testing"
)

// ExpandStructs lowers in a loop -- expanding a compound assignment creates new
// StructFieldRef nodes that need another pass -- and a lowering that REPORTS
// instead of lowering leaves its node in the tree, because nothing below knows
// how to lower it.  Before C32 the loop therefore found that node again on every
// remaining iteration and said the same thing again each time, so the number of
// copies of one message was a fact about the REST of the file: the two-line
// repro printed twice, and two unrelated `s.N += 1;` ahead of it made it three.
//
// This is the guard for that, and it cannot be a test_cases case: `ERROR:` lines
// are substring assertions (script/Testing.md), so a case that asserts "struct S
// has no field" is satisfied by the first copy and stays green with the defect
// fully restored.  Counting is the whole point here, so the check is in Go.
//
// Every diagnostic in the table is fatal, so what the defect cost was noise
// rather than correctness -- but a user reading five copies of one sentence at
// three positions goes looking for four more mistakes that do not exist.
//
// The counts are per DIAGNOSTIC CODE, not per line of output, because an input
// can legitimately produce more than one message.
//
// U15's second half has since landed too.  An absent struct type name used to be
// resolved independently by the declaration (E4010), by the literal in its
// initializer (E4014) and by the read (E4016), and each of those reported once --
// three sentences at three positions for one mistake.  Now a DECLARATION always
// reports it and a USE reports it only when no site has yet: fixing the
// declaration fixes every use, so a use's message adds a position and no
// information, while a second declaration is a second line to edit and still
// earns its own.  The last three cases in the table are that rule, in the three
// shapes that distinguish it from "report the first one and stop".

// diagCounts compiles src and returns how many times each diagnostic code was
// reported.
func diagCounts(t *testing.T, src string, pragmas ...string) map[int]int {
	t.Helper()
	p := New(nil)
	p.Pragmas = pragmas
	r := p.Parse(io.Discard, "test", []byte(src))
	got := map[int]int{}
	for _, e := range r.Errors {
		got[e.Code]++
	}
	return got
}

// TestUnknownStructRecoveryLowersTheLiteral is the other half of U13, and the
// half a diagnostic count cannot see.
//
// Silencing the second message would have been enough to make the counts
// above right, and would have left the short-form literal in the tree
// un-lowered: the pass would have declined it, on the grounds that it has no
// type name, forever.  That is only survivable because the compile has already
// failed and nothing is emitted -- take the E4010 away (fix the typo, keep the
// literal) and the same shape would reach the output as eLSL.
//
// So the recovery NAMES the literal from the declaration instead, which lowers
// it like any other, and this asserts the tree rather than the message: no
// StructLiteral survives ExpandStructs.
func TestUnknownStructRecoveryLowersTheLiteral(t *testing.T) {
	for _, src := range []string{
		"$struct Unknown v = {X: 1};\ndefault { state_entry() { llOwnerSay((string)v); } }",
		"$struct Unknown []a = { {X: 1}, {X: 2} };\ndefault { state_entry() { llOwnerSay((string)a); } }",
	} {
		p := New(nil)
		r := p.Parse(io.Discard, "test", []byte(src))
		if r.Script == nil {
			t.Fatalf("%s: no script", src)
		}
		var left int
		r.Script.Walk(WalkBoth, nil, func(n Node, chain []Node, m int) bool {
			if _, ok := n.(*StructLiteral); ok && m != SelfFirst {
				left++
			}
			return true
		})
		if left != 0 {
			t.Errorf("%s: %d StructLiteral(s) left un-lowered", src, left)
		}
	}
}

func TestStructDiagnosticsReportedOnce(t *testing.T) {
	const decl = "$struct S {\n    N integer\n}\n$struct S s;\n"

	for _, tt := range []struct {
		name string
		src  string
		want map[int]int
	}{{
		// C32's repro, verbatim.
		name: "read of a field the struct does not have",
		src:  decl + "default { state_entry() { llOwnerSay((string)s.Q); } }",
		want: map[int]int{E4017: 1},
	}, {
		// The same mistake with two unrelated compound assignments ahead of
		// it.  Each of those costs the loop an extra iteration, and before the
		// fix each extra iteration cost the user another copy of the message.
		// This is the case that separates "reported once" from "reported once
		// per iteration": without the fix it prints three times.
		name: "compound assignments ahead of the bad read do not multiply it",
		src: decl + `default { state_entry() {
			s.N += 1;
			s.N += 2;
			llOwnerSay((string)s.Q);
		} }`,
		want: map[int]int{E4017: 1},
	}, {
		name: "write to a field the struct does not have",
		src:  decl + "default { state_entry() { s.Q = 1; llOwnerSay(\"x\"); } }",
		want: map[int]int{E4020: 1},
	}, {
		name: "++ of a field the struct does not have",
		src:  decl + "default { state_entry() { s.Q++; llOwnerSay(\"x\"); } }",
		want: map[int]int{E4017: 1},
	}, {
		// Reported once even before C32, because lowerStructIncDec declines and
		// the read below it then succeeds, which changes the node's shape.  In
		// the table so that a rearrangement of that arm cannot quietly make it
		// repeat like its neighbours did.
		name: "++ used for its value",
		src:  decl + "default { state_entry() { llOwnerSay((string)(s.N++)); } }",
		want: map[int]int{E3031: 1},
	}, {
		name: "assignment through a struct array index with side effects",
		src: `$struct S {
    N integer
}
$struct S []a = { $struct S{N: 1} };
integer i;
integer z = (a[i++].N = 5);
default { state_entry() { llOwnerSay((string)z); } }`,
		want: map[int]int{E4021: 1},
	}, {
		name: "compound assignment through a struct array index with side effects",
		src: `$struct S {
    N integer
}
$struct S []a = { $struct S{N: 1} };
integer i;
integer z = (a[i++].N += 5);
default { state_entry() { llOwnerSay((string)z); } }`,
		want: map[int]int{E4022: 1},
	}, {
		// U15's repro.  Three sites resolve "Unknown" -- the declaration, the
		// literal in its initializer, and the read -- and all three used to say
		// so.  Before C32 the read's copy alone appeared three times, for five
		// lines in all; after C32, three; now one, at the declaration.
		name: "read of an array declared with an undeclared struct type",
		src: `#pragma enhanced
$struct P {
    X integer
    Y integer
}
$struct Unknown []pts = { $struct Unknown{X: 1} };
default { state_entry() { llOwnerSay((string)pts[0].X); } }`,
		want: map[int]int{E4010: 1},
	}, {
		// U13, the last site of that rule.  A declaration of an absent type
		// with a SHORT-FORM initializer used to add "$struct literal without
		// type name" (E4009, now retired) at the literal's position: the
		// recovery cleared the declaration's type name, which orphaned the
		// literal, so the author was told they had not named a type on the
		// line where they had.  The recovery names the literal from the
		// declaration now, so the literal's own resolution of "Unknown" is a
		// use, and defers.
		name: "a short-form initializer of an absent type adds nothing",
		src: `#pragma enhanced
$struct P {
    X integer
}
$struct Unknown v = {X: 1};
default { state_entry() { llOwnerSay((string)v); } }`,
		want: map[int]int{E4010: 1},
	}, {
		// The array form of the same declaration, which orphaned one literal
		// PER ELEMENT: two elements, two extra messages.  It is here because
		// the naming step has to walk the initializer list, not just test it
		// for being a literal, and a fix that handled the singleton alone
		// would leave this at three messages.
		name: "a short-form array initializer of an absent type adds nothing",
		src: `#pragma enhanced
$struct P {
    X integer
}
$struct Unknown []a = { {X: 1}, {X: 2} };
default { state_entry() { llOwnerSay((string)a); } }`,
		want: map[int]int{E4010: 1},
	}, {
		// The other side of that rule: with no declaration to defer to, the use
		// reports.  A struct-typed PARAMETER carries a type name the pass never
		// checks on its own, so lowerStructRead is the first site to resolve
		// "Unknown" here.  Without this case the fix above is indistinguishable
		// from deleting E4016's call site.
		name: "a use reports when no declaration reported first",
		src: `#pragma enhanced
$struct P {
    X integer
}
integer readIt($struct Unknown []pts) { return pts[0].X; }
default { state_entry() { llOwnerSay((string)readIt([1])); } }`,
		want: map[int]int{E4016: 1},
	}, {
		// TWO declarations of the same absent type are two lines the author has
		// to edit, so both report.  Suppression is of CONSEQUENCES, not of the
		// second occurrence of a string: keying it on the name alone would print
		// one message here and send them round the compile loop twice.
		name: "two declarations of one absent type each report",
		src: `#pragma enhanced
$struct P {
    X integer
}
$struct Unknown []a;
$struct Unknown []b;
default { state_entry() { llOwnerSay((string)(llGetListLength(a) + llGetListLength(b))); } }`,
		want: map[int]int{E4010: 2},
	}, {
		// Two DIFFERENT absent type names are two mistakes and keep their own
		// messages; the suppression is per name, not a global "said it once".
		name: "two different absent type names each report",
		src: `#pragma enhanced
$struct P {
    X integer
}
$struct Alpha []a;
$struct Beta []b;
default { state_entry() { llOwnerSay((string)(llGetListLength(a) + llGetListLength(b))); } }`,
		want: map[int]int{E4010: 2},
	}, {
		name: "$find on a field the struct does not have",
		src: `#pragma enhanced
$struct P {
    X integer
}
$struct P []u;
default { state_entry() { list e = $find(u, Q: 1); llOwnerSay((string)e); } }`,
		want: map[int]int{E4028: 1},
	}, {
		name: "two-target $find on a field the struct does not have",
		src: `#pragma enhanced
$struct P {
    X integer
}
$struct P []u;
default { state_entry() { integer i; list e; i, e = $find(u, Q: 1); llOwnerSay((string)i + (string)e); } }`,
		want: map[int]int{E4032: 1},
	}, {
		// Two mistakes in one statement.  Neither stops the other, and neither
		// multiplies the other: before the fix this printed four lines, the two
		// messages interleaved in loop-iteration order.
		name: "two different struct mistakes each report once",
		src:  decl + "default { state_entry() { llOwnerSay((string)s.Q); s.R = 1; } }",
		want: map[int]int{E4017: 1, E4020: 1},
	}, {
		// TWO, not one, and that is the right answer: `st(A); st(B);` stamps two
		// independent copies of the body, so there are two distinct bad nodes
		// that happen to share the stencil's source position.  Any other
		// diagnostic in a stencil body prints twice for the same reason -- an
		// undefined function in this same body does -- so suppressing by
		// (position, message) here would make struct diagnostics behave unlike
		// every other kind.  This is what fixes the count of ITERATIONS without
		// also hiding the count of INSTANCES: before the fix it printed four.
		name: "one mistake in a stencil stamped twice reports once per stamp",
		src: decl + `$stencil st(integer .base = 1) {
    integer .Chan;
    .Go() { llOwnerSay((string)s.Q); .Chan = .base; }
}
st(A);
st(B);
default { state_entry() { A__Go(); } }`,
		want: map[int]int{E4017: 2},
	}} {
		t.Run(tt.name, func(t *testing.T) {
			// Both modes: the loop that duplicated runs in Translate, ahead of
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
