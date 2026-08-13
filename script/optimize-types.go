package script

import (
	"fmt"
	"strings"
)

// eventSignature renders the declared signature of an event as an author would
// write it -- `listen(integer channel, string name, key id, string msg)' -- for
// the diagnostic that says a handler does not match it.
func eventSignature(name string, params []*Variable) string {
	var b strings.Builder
	b.WriteString(name)
	b.WriteByte('(')
	for i, p := range params {
		if i > 0 {
			b.WriteString(", ")
		}
		if p == nil {
			b.WriteString("?")
			continue
		}
		fmt.Fprintf(&b, "%v", p)
	}
	b.WriteByte(')')
	return b.String()
}

func (s *Script) SetTypes() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			src := t.yy.Lookup(t.Name)
			if src == nil {
				t.yy.Errorf(E1037, "%s: undefined", t.Name)
				return true
			}
			f, ok := src.Node.(*Function)
			if !ok {
				t.yy.Errorf(E1038, "call of non-function %s", t.yy.nanName(t.Name, src))
				return true
			}
			// EVERY arity mismatch, not just too-many-or-exactly-zero.  The
			// narrow form
			//
			//	tooFew := len(t.Parameters) < len(f.Parameters) && len(t.Parameters) == 0
			//	if len(t.Parameters) > len(f.Parameters) || tooFew {
			//
			// let `f(1, 2)` for a three-parameter f through this pass on
			// purpose, "so the simulator zero-fill branch is reachable"
			// (a239d18).  That is not a reason a COMPILER may accept the call:
			// SL refuses it, and reaching a simulator branch is not worth
			// carrying invalid input further down a pipeline.
			//
			// What it cost was a window.  SetTypes is the FIRST arity gate;
			// CheckAsWritten (optimize-check.go, E2002) is the last, and it
			// bails before Optimize, so the shape was diagnosed either way and
			// there was never a user-visible bug.  But between the two sit ten
			// passes of Translate, and each one that consumes a call's
			// arguments had to defend itself: inlineForced does, via
			// checkInlineCall, because a $inline body binds parameters to
			// arguments positionally and a short argument list would index off
			// the end.  Every pass added in that window would owe the same
			// guard.  Closing the gate here is one comparison and the window
			// shuts.
			//
			// E2002 stays where it is.  It is no longer the diagnostic for a
			// call the AUTHOR wrote -- test-call-arity-partial pins which code
			// each shape now gets -- but it still covers a call the compiler
			// renames after this pass has run (llListReplaceList ->
			// llDeleteSubList and the rest; see
			// TestCheckUndefinedSynthesizedCall), where the substituted builtin
			// comes from the definitions FILE and its arity is data, not
			// something this pass ever saw.
			if len(t.Parameters) != len(f.Parameters) {
				t.yy.Errorf(E2008, "%s takes %d parameters, passed %d", t.Name, len(f.Parameters), len(t.Parameters))
				return true
			}
		case *Event:
			e := t.yy.Lookup(t.Name)
			if e == nil {
				t.yy.Errorf(E1039, "unknown event %s", t.Name)
				break
			}
			ed, ok := e.Node.(*EventDecl)
			if !ok {
				t.yy.Errorf(E2009, "invalid event %s", t.Name)
				break
			}
			gotparams, wantparams := t.Parameters, ed.Parameters
			if len(gotparams) != len(wantparams) {
				t.yy.Errorf(E2010, "event %s requires %d parameters, got %d", t.Name, len(wantparams), len(gotparams))
				break
			}
			for i, g := range gotparams {
				w := wantparams[i]
				if g == nil || w == nil {
					continue
				}
				// An event signature is matched EXACTLY.  checkTypes is the
				// expression rule -- key and string convert freely there, and
				// an integer widens to a float -- and it is the wrong rule
				// here: Second Life recognises a handler by its name AND its
				// parameter types, so `listen(integer, string, string, key)'
				// is not a type mismatch to SL, it is not `listen' at all and
				// the answer is `Syntax error'.  Compare the types themselves.
				if w.Type == g.GetType() {
					continue
				}
				// One report per handler: the parameter SL would choke on
				// first, with the whole correct signature beside it, which is
				// what an author who swapped two parameters needs to see.
				t.yy.Errorf(E2011, "event %s parameter %d must be `%v', not `%v'; the signature is %s",
					t.Name, i+1, w, g, eventSignature(t.Name, wantparams))
				break
			}
		}
		return true
	})
}
