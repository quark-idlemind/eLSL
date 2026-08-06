package script

import "strconv"

// CheckStateAfterCall warns where a call to a state-changing function is
// followed by code that still runs.
//
// This is the surprising half of the function-level state-change rule.  A state
// change inside a function does NOT stop everything: it ends that function,
// yields the return type's zero value, and the CALLER carries on.  The switch
// happens when the event handler finishes.  So:
//
//	f() { ...; if (x) { state next; } ... }
//	default { state_entry() { f(); llOwnerSay("this still runs"); } }
//
// prints the message AFTER `state next;` has been requested.  Anyone reading
// `state next;` as "stop here" -- which is what it means in an event -- gets
// this wrong, and the rule is obscure enough that it had to be corrected in
// this project's own divergence ledger.
//
// Only warns when something actually follows the call.  A call in TAIL position
// has nothing after it, so there is no surprise and no warning -- and that is
// also exactly the case auto-inline is now free to inline, since the two forms
// then behave identically (see autoInTailPosition).  One condition decides
// both, which is not a coincidence: the code that would be skipped by inlining
// is the same code that surprisingly runs without it.
//
// Runs late, after inlining, so a call that WAS inlined is gone and cannot
// warn.  Independent of the auto-inline pragma: with it off nothing inlines and
// every non-tail call warns, which is right, because the behaviour is the same
// either way.
func (s *Script) CheckStateAfterCall() {
	defer s.TraceIn()()
	if s == nil || s.lexer == nil {
		return
	}
	// Both helpers walk Parent() chains, so the tree must be reparented first.
	// Without this they fail to find the enclosing body and report "not tail"
	// conservatively -- which reads as a false warning on correct code.
	s.reparentIfNeeded()
	// Which user functions change state?  Computed once; changesState walks a
	// body, and a script can call the same function many times.
	changes := map[string]bool{}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if f, ok := n.(*Function); ok && f.Body != nil && changesState(f) {
			changes[f.Name] = true
		}
		return true
	})
	if len(changes) == 0 {
		return
	}
	seen := map[string]bool{}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok || !changes[c.Name] || autoInTailPosition(c) {
			return true
		}
		if s.lexer.warnSuppressed(c.yy.file, c.yy.line) {
			return true
		}
		key := c.Name + "@" + c.yy.file + ":" + strconv.Itoa(c.yy.line)
		if seen[key] {
			return true
		}
		seen[key] = true
		s.lexer.Warnf(W9204, "%s:%d: code after this call to %s() still runs: a state "+
			"change inside a function ends only that function, and the switch "+
			"happens when the event handler finishes",
			c.yy.file, c.yy.line, c.Name)
		return true
	})
}
