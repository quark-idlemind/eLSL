package script

import "testing"

// shieldedFromStateCheck answers one question -- does this `state X;` sit under
// a construct SL's own state-change checker refuses to descend into -- and it
// answers it two ways.  Normally it reads the ancestor chain the walk carries.
// When the caller passes no chain it falls back to the parent pointers, which
// are current by the time either pass that calls it runs.
//
// The two paths must agree, and both must match the rule measured in-world on
// 2026-07-27 (see the table at the top of optimize-states.go): SL walks
// statement lists, bare blocks and BOTH branches of an if/else, and never
// descends into the body of an if-without-else or of a while/do/for.  One such
// ancestor anywhere on the path is enough, at any depth.
//
// The shapes live in an EVENT rather than a function on purpose:
// ShieldStateChanges runs before CheckStates on both pipeline paths and wraps
// every unshielded state change in a FUNCTION in `if (1) { ... }`, so by the
// time a test can look at the tree, no function shape is unshielded any more.
// An event is left exactly as written, and the predicate is purely structural
// -- it does not ask which kind of body it is in.
func TestShieldedFromStateCheck(t *testing.T) {
	for _, c := range []struct {
		name string
		body string
		want bool
	}{
		{"bare statement", `state two;`, false},
		{"bare block", `{ state two; }`, false},
		{"if without else", `if (g) { state two; }`, true},
		{"braceless if without else", `if (g) state two;`, true},
		{"then arm of an if/else", `if (g) { state two; } else { llOwnerSay("e"); }`, false},
		{"else arm of an if/else", `if (g) { llOwnerSay("e"); } else { state two; }`, false},
		{"while body", `while (g) { state two; }`, true},
		{"do body", `do { state two; } while (g);`, true},
		{"for body", `for (; g; ) { state two; }`, true},
		{"if-then inside an if/else", `if (g) { if (g) { state two; } } else { llOwnerSay("e"); }`, true},
		{"if/else inside a while", `while (g) { if (g) { state two; } else { llOwnerSay("e"); } }`, true},
		{"if/else inside a bare block", `{ if (g) { llOwnerSay("e"); } else { state two; } }`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := "integer g;\ndefault { state_entry() { " + c.body + " } }\n" +
				"state two { state_entry() { llOwnerSay(\"2\"); } }"
			r := parseWarn(t, src)

			var sw *SwitchState
			var chain []Node
			n := 0
			r.Script.Walk(SelfFirst, nil, func(nd Node, ch []Node, _ int) bool {
				if t, ok := nd.(*SwitchState); ok && t.Name == "two" {
					sw, chain, n = t, append([]Node{}, ch...), n+1
				}
				return true
			})
			if n != 1 {
				t.Fatalf("found %d state changes in the emitted tree, want 1", n)
			}
			if got := shieldedFromStateCheck(sw, chain); got != c.want {
				t.Errorf("walk-chain path: shielded = %v, want %v", got, c.want)
			}
			// The same question with no chain: the answer must come out of the
			// parent pointers unchanged.
			if got := shieldedFromStateCheck(sw, nil); got != c.want {
				t.Errorf("parent-pointer fallback: shielded = %v, want %v", got, c.want)
			}
		})
	}
}
