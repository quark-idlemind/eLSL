package script

func (s *Script) CheckSideEfects() {
	defer s.TraceIn()()
	if s.Globals == nil {
		return
	}

	// Classify to a fixpoint rather than in one declaration-order pass.  A
	// call to a function not yet classified counts as an effect, so a single
	// pass locked `a() { b(); }` as HasSideEffect whenever b was declared
	// after a, even when b turned out pure -- and the verdict is never
	// revisited (CodeReview G7.N1).  Each round settles every function whose
	// verdict no longer depends on an unknown callee: pure if it has no
	// effect even counting unknown calls as effects, impure if it has one
	// even counting them as pure.  What is left when a round settles nothing
	// calls only itself or others like it through otherwise pure bodies;
	// that recursion may never end (and an unbounded one exhausts the stack),
	// so those are HasSideEffect, the conservative answer the single pass
	// gave them.
	var pending []*Function
	for _, n := range s.Globals.Globals {
		f, ok := n.(*Function)
		if !ok || f.Source == nil || f.Body == nil || f.Source.SideEffect != SideEffectUnknown {
			continue
		}
		pending = append(pending, f)
	}
	for changed := true; changed && len(pending) > 0; {
		changed = false
		rest := pending[:0]
		for _, f := range pending {
			switch {
			case !sideEffectOf(f.Body, true):
				f.Source.SideEffect = NoSideEffect
				changed = true
			case sideEffectOf(f.Body, false):
				f.Source.SideEffect = HasSideEffect
				changed = true
			default:
				rest = append(rest, f)
			}
		}
		pending = rest
	}
	for _, f := range pending {
		f.Source.SideEffect = HasSideEffect
	}
}
