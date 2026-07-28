package script

// CheckStates validates every `state X;` against the two rules Second Life
// enforces at upload, both VERIFIED IN-WORLD 2026-07-27 (the scripts below were
// written straight into a script slot, bypassing lslcomp, and never ran; the
// same scripts with the fault removed compiled and ran):
//
//   - The target must be a state the script DEFINES.  `state nosuchstate;`
//     does not compile in SL.  elslc used to emit it verbatim, so the author
//     found out at upload time -- exactly the case a renamed or deleted state
//     leaves behind.
//
//   - A state change may not appear in a global FUNCTION: SL says "Global
//     functions can't change state".  Only event handlers may change state.
//
// Both are reported here rather than left to SL because elslc reporting
// success on a script SL refuses is the worst kind of "compiled fine".
//
// Runs LATE -- at the end of Optimize, and at the end of Translate on the
// no-optimize path -- deliberately.  A `$inline` function containing a state
// change is legal and useful: it is eLSL's way around SL's restriction, since
// the call site is replaced by the body and the emitted code has no function
// left to complain about.  Checking before inlining would refuse that pattern;
// checking the final tree asks the only question that matters, which is what
// the EMITTED script does.  For the same reason a state change in dead code,
// already swept away, is not reported.
func (s *Script) CheckStates() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil {
		return
	}

	defined := map[string]bool{}
	for _, st := range s.States.States {
		defined[st.Name] = true
	}

	check := func(body *Block, inFunction bool) {
		if body == nil {
			return
		}
		body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			sw, ok := n.(*SwitchState)
			if !ok {
				return true
			}
			if inFunction {
				sw.yy.Errorf("state %s: a global function may not change state (mark the function $inline if it must)", sw.Name)
				return true
			}
			if !defined[sw.Name] {
				sw.yy.Errorf("state %s is not defined", sw.Name)
			}
			return true
		})
	}

	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			check(t.Body, true)
			return false
		case *Event:
			check(t.Body, false)
			return false
		}
		return true
	})
}
