package script

// AddLLOwnerSayPrefix prepends prefix to the argument of every llOwnerSay call.
// This is used by automated systems that need to be able to identify which
// statements in chat.txt come from which script.
//
// prefix is a RUNTIME string value, not LSL source: it is escaped on the way
// into the literal, so a prefix containing a quote or a backslash arrives at
// chat intact instead of corrupting the emitted program.
//
// It runs outside Optimize, after the front end has finished, so the two
// lowerings a new `+` node needs are applied here rather than being left for a
// pass that will never run again:
//
//   - the operand is cast to string when `"..." + operand` is not a legal LSL
//     `+` (an implicit key-to-string concat, which the SL compiler rejects --
//     see coerceStringConcat), and
//   - the literal is written in source form.
//
// Note that the concatenation is NOT constant-folded: the caller has already
// had its output optimized, so `llOwnerSay("p" + "x")` reaches SL as a runtime
// concat.  That is a size cost, not a correctness one.
func (s *Script) AddLLOwnerSayPrefix(prefix string) {
	defer s.bailOnFailure()
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Call:
			if t.Name != "llOwnerSay" {
				return false
			}
			// Not a guard against a shape the front end rejects: this
			// function runs on a tree that may already be fatal (a wrong
			// arity is E2008, and the walk still runs), so without it
			// llOwnerSay() with no argument indexes past the end.
			if len(t.Parameters) != 1 {
				return false
			}
			arg := t.Parameters[0]
			right := arg
			if allowedOps[[3]KeyWord{'+', STRING, arg.GetType()}] == 0 {
				// Same lowering coerceStringConcat performs, and required for
				// the same reason: LSL has no implicit key-to-string
				// conversion, so the cast has to appear in the emitted source.
				right = &Typecast{yy: arg.YY(), Type: STRING, Value: arg}
			}
			Replace(arg, &Binop{
				yy:    t.yy,
				Op:    '+',
				Left:  &StringConstant{yy: t.yy, Val: encodeLSLString(prefix)},
				Right: right,
			})
			return false
		default:
			return true
		}
	})
}
