package simulator

import (
	"github.com/quark-idlemind/elsl/script"
)

// collectUnscopedLabels records any label reachable in the current block's
// scope: direct *script.Label statements and labels inside braceless
// control-flow bodies (which do not open a new scope in LSL).
func collectUnscopedLabels(n script.Node, idx int, labelIdx *map[string]int) {
	if n == nil {
		return
	}
	if st, ok := n.(script.Statement); ok {
		if inner, ok2 := unwrapStmt(st); ok2 {
			n = inner
		}
	}
	switch t := n.(type) {
	case *script.Label:
		if *labelIdx == nil {
			*labelIdx = make(map[string]int)
		}
		(*labelIdx)[t.Name] = idx
	case *script.Block:
		if !t.IsBraceless() {
			return
		}
		for _, s := range t.Statements {
			collectUnscopedLabels(s, idx, labelIdx)
		}
	case *script.If:
		collectUnscopedLabels(t.Body, idx, labelIdx)
		collectUnscopedLabels(t.Else, idx, labelIdx)
	case *script.While:
		collectUnscopedLabels(t.Body, idx, labelIdx)
	case *script.Do:
		collectUnscopedLabels(t.Body, idx, labelIdx)
	case *script.For:
		collectUnscopedLabels(t.Body, idx, labelIdx)
	}
}

func containsUnscopedLabel(n script.Node, name string) bool {
	if n == nil {
		return false
	}
	if st, ok := n.(script.Statement); ok {
		if inner, ok2 := unwrapStmt(st); ok2 {
			n = inner
		}
	}
	switch t := n.(type) {
	case *script.Label:
		return t.Name == name
	case *script.Block:
		if !t.IsBraceless() {
			return false
		}
		for _, s := range t.Statements {
			if containsUnscopedLabel(s, name) {
				return true
			}
		}
	case *script.If:
		return containsUnscopedLabel(t.Body, name) || containsUnscopedLabel(t.Else, name)
	case *script.While:
		return containsUnscopedLabel(t.Body, name)
	case *script.Do:
		return containsUnscopedLabel(t.Body, name)
	case *script.For:
		return containsUnscopedLabel(t.Body, name)
	}
	return false
}

// execJumpTarget enters a compound statement directly at an unscoped label
// inside its braceless body, then runs any remaining loop iterations normally.
func (s *Sim) execJumpTarget(n script.Node, label string, env *Env) {
	if n == nil {
		return
	}
	if st, ok := n.(script.Statement); ok {
		if inner, ok2 := unwrapStmt(st); ok2 {
			n = inner
		}
	}
	switch t := n.(type) {
	case *script.Label:
		// Reached the label itself (no-op).
	case *script.Block:
		for i, st := range t.Statements {
			if containsUnscopedLabel(st, label) {
				s.execJumpTarget(st, label, env)
				for _, rem := range t.Statements[i+1:] {
					s.execStmt(rem, env)
				}
				return
			}
		}
	case *script.If:
		if containsUnscopedLabel(t.Body, label) {
			s.execJumpTarget(t.Body, label, env)
		} else if containsUnscopedLabel(t.Else, label) {
			s.execJumpTarget(t.Else, label, env)
		}
	case *script.While:
		s.execLoop(t.Label, func() {
			s.execJumpTarget(t.Body, label, env)
			for {
				s.checkAbort()
				cond := s.eval(t.Expr, env)
				if !cond.IsTrue() {
					break
				}
				s.execNode(t.Body, env)
				s.graceCheckpoint()
			}
		})
	case *script.Do:
		s.execLoop(t.Label, func() {
			s.execJumpTarget(t.Body, label, env)
			for {
				s.checkAbort()
				cond := s.eval(t.Expr, env)
				if !cond.IsTrue() {
					break
				}
				s.execNode(t.Body, env)
				s.graceCheckpoint()
			}
		})
	case *script.For:
		loopEnv := NewEnv(env)
		s.execLoop(t.Label, func() {
			s.execJumpTarget(t.Body, label, loopEnv)
			if t.Expr3 != nil {
				s.eval(t.Expr3, loopEnv)
			}
			for {
				s.checkAbort()
				if t.Expr2 != nil {
					cond := s.eval(t.Expr2, loopEnv)
					if !cond.IsTrue() {
						break
					}
				}
				s.execNode(t.Body, loopEnv)
				s.graceCheckpoint()
				if t.Expr3 != nil {
					s.eval(t.Expr3, loopEnv)
				}
			}
		})
	}
}

// execBlock executes all statements in a block, handling local labels for jumps.
func (s *Sim) execBlock(b *script.Block, env *Env) {
	if b == nil {
		return
	}
	stmts := b.Statements
	// Build label -> index map for this block
	var labelIdx map[string]int
	for i, stmt := range stmts {
		collectUnscopedLabels(stmt, i, &labelIdx)
	}

	// A block with no labels in it has nothing to catch.  Every jumpSignal
	// raised under it belongs to some enclosing block, and the loop below
	// would recover it only to panic with it again -- so it is left alone
	// and propagates by itself.
	//
	// Worth the branch twice over.  Most blocks have no labels, so this is
	// one deferred closure per statement that most scripts no longer pay
	// for at all.  And a panic that has to travel a long way pays for each
	// of those closures on the way out: recovering and re-panicking is not
	// free, and the cost grows with the number of times it happens, so a
	// deep unwind was quadratic in the depth.  Measured at 4096 frames of
	// recursion: 6.5 seconds before, 0.1 after.
	if labelIdx == nil {
		for _, stmt := range stmts {
			s.execStmt(stmt, env)
		}
		return
	}

	i := 0
	jumpInto := ""
	for i < len(stmts) {
		stmt := stmts[i]
		i++
		target := jumpInto
		jumpInto = ""

		caught := false
		var jumpLabel string
		func() {
			defer func() {
				if s.overflow {
					return // see maxCallDepth
				}
				if r := recover(); r != nil {
					if js, ok := r.(jumpSignal); ok {
						caught = true
						jumpLabel = js.label
						return
					}
					panic(r)
				}
			}()
			if target != "" {
				s.execJumpTarget(stmt, target, env)
			} else {
				s.execStmt(stmt, env)
			}
		}()

		if caught {
			if idx, found := labelIdx[jumpLabel]; found {
				// The block's own declarations at or after the label are out
				// of scope again until they re-run: a name there means the
				// outer variable, and `integer x = x + 1;` re-executed must
				// read the OUTER x again, not the value its last pass left
				// in this scope (C106).
				for _, st := range stmts[idx:] {
					if d, ok := unwrapStmt(st); ok {
						if vd, ok := d.(*script.VariableDecl); ok {
							env.Forget(vd.Name)
						}
					}
				}
				// The declarations a forward jump stepped over are in scope at
				// the label, though their initializers never ran (D61).
				if idx > i {
					s.defineSkipped(stmts[i:idx], env)
				}
				i = idx // re-execute from label (or enter braceless body at label)
				if l, ok := unwrapStmt(stmts[idx]); !ok || l == nil {
					jumpInto = jumpLabel
				} else if _, isLbl := l.(*script.Label); !isLbl {
					jumpInto = jumpLabel
				}
			} else {
				panic(jumpSignal{jumpLabel}) // propagate to outer block
			}
		}
	}
}

// nullReference is the halt SL gives a script that uses the NULL held by a
// string, key or list local whose declaration a jump skipped (Value.null).
const nullReference = "System.NullReferenceException: String must not be null"

// defineSkipped brings into scope the locals declared by stmts, which a
// forward jump has just stepped over.  A local lives in the scope from its
// declaration on, and the jump's label is inside it, so the statements after
// the label use variables whose declarations never ran.
//
// Measured in SL (2026-12-22, jump2.probe and null.probe in sl_bench/simdiff):
// a local is a slot of the call, not of the scope.  A declaration run earlier
// in the same call -- on the loop's last pass, say -- left its variable there,
// and skipping it now leaves the variable as it was.  In a slot no declaration
// has filled, every byte is zero: 0, 0.0, <0,0,0>, <0,0,0,0>, and NULL for a
// string, a key or a list.
func (s *Sim) defineSkipped(stmts []script.Statement, env *Env) {
	for _, st := range stmts {
		inner, ok := unwrapStmt(st)
		if !ok {
			continue
		}
		d, ok := inner.(*script.VariableDecl)
		if !ok || d.IsElided() {
			continue
		}
		if _, defined := env.vars[d.Name]; defined {
			continue // an earlier pass through this scope already ran it
		}
		if slot, ok := env.slots[d]; ok {
			env.vars[d.Name] = slot
			continue
		}
		switch k := Kind(d.Type); k {
		case KString, KKey, KList:
			env.DefineLocal(d, Value{kind: k, null: true})
		case KRotation:
			env.DefineLocal(d, RotationVal(0, 0, 0, 0))
		default:
			env.DefineLocal(d, ZeroValue(d.Type))
		}
	}
}

// newCallEnv is the outermost scope of a call of the function or event handler
// with this body.
func (s *Sim) newCallEnv(body *script.Block) *Env {
	env := NewEnv(s.globals)
	if s.hasJump(body) {
		env.slots = map[*script.VariableDecl]*Value{}
	}
	return env
}

// hasJump reports whether body contains a jump.
func (s *Sim) hasJump(body *script.Block) bool {
	if body == nil {
		return false
	}
	has, ok := s.jumps[body]
	if !ok {
		body.Walk(script.SelfFirst, nil, func(n script.Node, _ []script.Node, _ int) bool {
			if _, ok := n.(*script.Jump); ok {
				has = true
			}
			return !has
		})
		if s.jumps == nil {
			s.jumps = map[*script.Block]bool{}
		}
		s.jumps[body] = has
	}
	return has
}

// execLoop runs a loop body, treating a jumpSignal whose label matches the
// loop's own break label as a normal loop exit (an LSL "break").  A loop's
// break target lives only in the loop node's Label field until the optimizer's
// Simplify pass lowers it into a real Label node after the loop; in the
// unoptimized execution path that lowering never runs, so there is no Label
// node for execBlock to catch and the break would otherwise propagate out and
// crash.  Catching it here is correct in both paths: the break label is freshly
// generated and unique to this loop, so a matching jumpSignal can only be this
// loop's break.  Continue is already handled by the in-body Label node that
// FixContinues inserts (during Translate, so it exists even unoptimized), and
// any non-matching signal is re-panicked to propagate outward.
func (s *Sim) execLoop(breakLabel string, body func()) {
	defer func() {
		if s.overflow {
			return // see maxCallDepth
		}
		if r := recover(); r != nil {
			if js, ok := r.(jumpSignal); ok && breakLabel != "" && js.label == breakLabel {
				return
			}
			panic(r)
		}
	}()
	body()
}

// unwrapStmt strips the AStatement wrapper, returns (inner, ok).
func unwrapStmt(stmt script.Statement) (script.Node, bool) {
	switch s := stmt.(type) {
	case *script.AStatement:
		if s.Node == nil {
			return nil, false
		}
		return s.Node, true
	default:
		return stmt, true
	}
}

// checkAbort raises abortSignal if the run has been given up on.  See Abort
// for why the interpreter is asked at all, and what the atomic load costs
// when nobody ever calls it.
//
// Two places ask: every statement, and every turn of a loop.  The second is
// not covered by the first, and that is the whole point of it -- `while
// (TRUE);' and `for (;;);' have no statements in them, and are exactly the
// scripts somebody needs to be able to stop.
func (s *Sim) checkAbort() {
	if s.abort.Load() {
		panic(abortSignal{})
	}
	// llResetOtherScript from another script restarts this one where it
	// stands, as llResetScript would (a busy loop is cut short: D75).
	if s.resetReq.Load() && !s.resetGrace && s.takeReset(nil) {
		panic(resetSignal{})
	}
	// A take waiting to capture a busy handler is served here (D81).
	if s.takeReq.Load() > 0 && s.inCall == 0 {
		s.serveTake()
	}
}

// execStmt executes a single statement.
func (s *Sim) execStmt(stmt script.Statement, env *Env) {
	s.checkAbort()
	inner, ok := unwrapStmt(stmt)
	if !ok {
		return
	}
	switch n := inner.(type) {
	case *script.Block:
		s.execBlock(n, NewEnv(env))

	case *script.EmptyStatement, *script.NoStatement:
		// nothing

	case *script.VariableDecl:
		if n.IsElided() {
			return
		}
		var v Value
		if n.Value != nil {
			v = s.eval(n.Value, env)
		} else {
			v = ZeroValue(n.Type)
		}
		v = coerce(v, Kind(n.Type))
		env.DefineLocal(n, v)

	case *script.If:
		cond := s.eval(n.Expr, env)
		if cond.IsTrue() {
			s.execNode(n.Body, env)
		} else if n.Else != nil {
			s.execNode(n.Else, env)
		}

	case *script.While:
		s.execLoop(n.Label, func() {
			for {
				s.checkAbort()
				cond := s.eval(n.Expr, env)
				if !cond.IsTrue() {
					break
				}
				s.execNode(n.Body, env)
				s.graceCheckpoint()
			}
		})

	case *script.Do:
		s.execLoop(n.Label, func() {
			for {
				s.checkAbort()
				s.execNode(n.Body, env)
				s.graceCheckpoint()
				cond := s.eval(n.Expr, env)
				if !cond.IsTrue() {
					break
				}
			}
		})

	case *script.For:
		loopEnv := NewEnv(env)
		if n.Expr1 != nil {
			s.eval(n.Expr1, loopEnv)
		}
		s.execLoop(n.Label, func() {
			for {
				s.checkAbort()
				if n.Expr2 != nil {
					cond := s.eval(n.Expr2, loopEnv)
					if !cond.IsTrue() {
						break
					}
				}
				s.execNode(n.Body, loopEnv)
				s.graceCheckpoint()
				if n.Expr3 != nil {
					s.eval(n.Expr3, loopEnv)
				}
			}
		})

	case *script.Return:
		if n.Expr != nil {
			panic(returnSignal{s.eval(n.Expr, env)})
		}
		panic(returnSignal{})

	case *script.IReturn:
		panic(returnSignal{})

	case *script.Jump:
		s.graceCheckpoint()
		panic(jumpSignal{n.Name})

	case *script.Label:
		// no-op; handled by execBlock's label map

	case *script.SwitchState:
		s.graceCheckpoint()
		if s.callDepth > 0 {
			// Inside a function: record the change, then ABORT THE FUNCTION.
			// Measured in-world 2026-07-28 --
			//
			//	string f() { if (1) { llOwnerSay("f1"); state two; }
			//	             llOwnerSay("f2"); return "rvalue"; }
			//
			// prints f1 and NOT f2, and the call yields the type's zero value
			// ("Calling F: " with nothing after it).  The CALLER keeps running,
			// and the switch happens when the handler ends.  Unwinding stops at
			// the nearest function boundary, so an outer function continues too
			// (probed separately).  This used to fall through and keep
			// executing the function body, which ran f2 and returned "rvalue".
			//
			// A change to the state the script is ALREADY IN is ignored: it
			// does not replace a change a function left pending (measured
			// 2026-12-13, audit finding K2: `setthree(); settwo();` in state
			// two still ends in three).  The function is aborted all the same.
			if n.Name != s.state {
				s.pendingState, s.hasPending = n.Name, true
			}
			panic(returnSignal{})
		}
		panic(stateSignal{n.Name})

	case *script.Function:
		// function definition at statement level -- register it (a bodyless
		// prototype declares, never defines, so it must not shadow a builtin)
		if n.Body != nil {
			s.funcs[n.Name] = n
		}

	case *script.Const, *script.Consts, *script.Enum, *script.Init:
		// compile-time constructs; no runtime action

	case *script.Break:
		// optimized to Jump; handle as panic if somehow present
		s.graceCheckpoint()
		panic(jumpSignal{n.Label})

	case *script.Continue:
		s.graceCheckpoint()
		panic(jumpSignal{n.Label})

	default:
		// Expression statement
		if expr, ok := inner.(script.Expression); ok {
			s.eval(expr, env)
		}
	}
}

// execNode executes a node that may be a Block, AStatement, or other statement.
func (s *Sim) execNode(n script.Node, env *Env) {
	if n == nil {
		return
	}
	switch t := n.(type) {
	case *script.Block:
		s.execBlock(t, NewEnv(env))
	case script.Statement:
		s.execStmt(t, env)
	}
}
