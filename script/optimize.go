package script

import "fmt"

// Optmizations to be done:
//		(x+1) == (x+1) should also always be true
//
//	string strReplace(string str, string search, string replace) {
//	    return llDumpList2String(llParseStringKeepNulls(str, [search], []), replace);
//	}

var bail = struct{ failed bool }{true}

// bailOnFailure panics if there was a fatal error and expects Optimize to
// recover the panic.  Functions calling bailOnFailure must be called from
// Optimize.
func (s *Script) bailOnFailure() {
	if !s.yy.lex.fatal {
		s.CheckYY()
	}
	if s.yy.lex.fatal {
		panic(bail)
	}
}

func (s *Script) TraceIn() func() {
	return s.yy.lex.TraceIn(1)
}

var maxloop1, maxloop2, tloop int

func (s *Script) Translate() (okay bool) {
	defer s.TraceIn()()
	defer func() {
		switch r := recover(); r {
		case bail:
			okay = false
		case nil:
		default:
			panic(r)
		}
	}()

	s.ExpandAlias()
	s.ExpandPragmas()
	s.ExpandForSimple()
	s.ExpandConst() // Expand all constants
	s.ExpandLen()
	s.ExpandRange() // Expand all range statements

	// These all should only need to be done once.
	s.CollectInits()
	reparent(s)
	s.BasicChecks()
	s.SetTypes() // Set up the types of all of our slices
	s.ResolveMaps()
	reparent(s)
	s.ExpandSwitchAndSlice() // Expand all switch and slicestatements
	s.CheckSources()         // Make sure relevant Source fields are filled
	s.CheckSwitchesAndSlices()
	s.FixBreaks()    // Create lables for breaks (which are the same as jumps)
	s.FixContinues() // Create labels for continues
	s.Inline()       // inline any needed function
	reparent(s)
	return true
}

func (s *Script) Optimize() {
	defer s.TraceIn()()
	defer func() {
		switch r := recover(); r {
		case bail:
		case nil:
		default:
			panic(r)
		}
	}()

	if false {
		fmt.Printf("Input:\n%v\n", s)
		defer func() {
			fmt.Printf("Output:\n%v\n", s)
			fmt.Printf("Elides:\n")
			for _, em := range s.Elided {
				if em.Elided() {
					fmt.Printf("%s\n", em.Message)
				}
			}
		}()
	}

	s.FixNot()  // change if(!str) into if (str == "")
	s.FixBool() // change if(!str) into if (str == "")
	s.CheckReturnTypes()

	// Initial pass at removing unreachable code.
	s.WalkStates(nil)

	// Now loop over optmization steps until we no longer are changing
	// anything.
	cnt := 0
	s.changed = true
	for s.changed {
		cnt++
		if cnt > 50 {
			panic("looping")
		}
		s.changed = false
		s.Optimize1()
		s.OptimizeMath()
		s.OptimizeConstSlice()
		s.OptimizeCalls()
		s.CheckUndefined()
		s.FoldWriteChains()
		s.FoldGlobalWriteChains()
		s.CheckVars()
		s.CheckErrors()
		if s.lexer.pragmas["auto-inline"] {
			s.AutoInline() // experimental: inline functions called exactly once
		}
	}
	loops := cnt
	if cnt > maxloop1 {
		maxloop1 = cnt
		// fmt.Printf("maxloop1 is now %d\n", maxloop1)
	}
	s.CheckInit()
	s.changed = true
	// We need a second round of optimizations after we have
	// handled all the init functions.
	cnt = 0
	for s.changed {
		cnt++
		if cnt > 50 {
			panic("looping")
		}

		s.changed = false
		s.Optimize1()
		s.OptimizeMath()
		// s.OptimizeConstSlice()
		// s.OptimizeCalls()
		// s.CheckUndefined()
		s.CheckErrors()
		// s.CheckVars()
		if s.lexer.pragmas["elide-assignments"] {
			s.ElideUnusedAssignments()
		}
	}
	s.WalkStates(nil)
	s.CheckVars()
	s.HoistConstants()
	// s.FixTypecasts()
	loops += cnt
	if loops > tloop {
		tloop = loops
		// fmt.Printf("tloop is now %d\n", tloop)
	}
	if cnt > maxloop2 {
		maxloop2 = cnt
		// fmt.Printf("maxloop2 is now %d\n", maxloop2)
	}
	// s.Inline()
	// s.FixNot()
	// s.FixBool()
	// s.Revive()
	s.CheckReturns()
	if !s.lexer.pragmas["no-map"] {
		s.AddBuiltins()
	}
	s.Simplify()
	reparent(s)
}
