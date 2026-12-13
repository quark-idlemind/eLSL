package script

import "fmt"

// breakSurvived is the panic value the two *Break arms of sweep raise.  It is a
// TYPE rather than the string "break" they used to raise, and the difference is
// not cosmetic: nothing in this package recovers it, so it arrives at Optimize's
// `default:` arm and is re-raised as a genuine crash (see rethrow).  A raw
// string cannot be told apart from an unrelated panic carrying the same text,
// which is the exact confusion [[T6]] was about, and a value that prints what
// went wrong beats a stack trace over the word "break".
//
// Reaching either arm is a COMPILER BUG, and the loud crash is the right
// outcome for one -- a control-flow node that should not exist by this point has
// no correct handling, only a report.
//
// # Why it cannot be reached
//
// WalkStates runs only from Optimize, and lex.go runs Optimize only after
// Translate returned true.  Translate calls FixBreaks, which walks the whole
// tree from the Script root and, for each *Break, either replaces it with a jump
// to the innermost enclosing loop's label or reports E4040; a failed Replace
// reports E7035.  Every diagnostic path sets lex.fatal, so a *Break that
// FixBreaks could not rewrite bails out of Translate and Optimize never runs.
//
// Nothing mints one afterwards.  A *Break has two constructors: the grammar's
// `$break` production, long past by then, and Clone -- whose callers between
// FixBreaks and here (inlineForced, and AutoInline inside the loop) clone
// function bodies FixBreaks has already been over.
//
// Nothing hides one from that walk either.  The only generated Walk methods that
// refuse to descend belong to Function (Elided, which no pass sets before
// Optimize, and Body == nil, which the grammar cannot produce), VariableDecl,
// AStatement, Binop, CompoundExpression and NoFold -- and a *Break is a
// Statement, so none of the last four can contain one.
//
// Measured as well as argued: an instrumented build that reports instead of
// panicking reaches neither arm once, over the whole ./script suite or over all
// 1844 files of the src.lsl corpus.
type breakSurvived struct{ at yySymType }

// Error makes the crash say what happened.  Go prints a panic value's Error()
// when it has one, so this is the message a reader meets, rather than "break".
func (b breakSurvived) Error() string {
	return fmt.Sprintf("internal error: %s:%d:%d: a $break reached the reachability "+
		"sweep; FixBreaks rewrites or reports every one, so this is a compiler bug",
		b.at.file, b.at.line, b.at.column)
}

type walker struct {
	funcs  map[string]*Function
	states map[string]*State
	fn     func(Node)
}

func (s *Script) WalkStates(fn func(Node)) {
	defer s.TraceIn()()
	if s.States == nil {
		return
	}
	// New epoch -- everything's reached field still holds the previous
	// epoch's value, so isReached() is automatically false on entry.
	s.lexer.reachEpoch++

	// fn is the sweep's observation hook: sweep calls it for every node it
	// reaches, before marking it.  Assigning it here is the whole of the
	// producer end -- the consumer end in sweep was already written, so for as
	// long as this line was missing WalkStates took a callback that read as a
	// working one and dropped it.  All three call sites in Optimize pass nil, so
	// wiring it changes nothing they do; what it buys is the "which nodes did
	// the sweep reach" question, which T15 and C63 each had to answer by
	// patching the compiler because the parameter did not work.
	w := &walker{
		funcs:  map[string]*Function{},
		states: map[string]*State{},
		fn:     fn,
	}

	if globals := s.Globals; globals != nil {
		for _, global := range globals.Globals {
			if f, ok := global.(*Function); ok {
				w.funcs[f.Name] = f
			}
		}
	}
	if states := s.States; states != nil {
		for _, state := range states.States {
			w.states[state.Name] = state
		}
	}

	n, ok := w.states["default"]
	if !ok {
		return
	}
	n.Walk(SelfFirst, nil, w.sweep) // sweep marks it; pre-marking would stop the walk

	// The unnamed $init blocks.  They always run, so anything they call is
	// reached.  A NAMED $init is not here -- it hangs off the function it
	// names and is reached through a call to that function, in the *Call arm
	// of sweep below, which is what makes `$init f` live exactly when f is.
	for _, init := range s.Inits {
		init.Walk(SelfFirst, nil, w.sweep)
	}

	// A global variable's initializer is a call site, and it is one that
	// survives into the emitted script: HoistNonConstGlobalInits turns every
	// non-constant global initializer into an assignment in state_entry, but it
	// runs long after this sweep.  Without this walk a function called only from
	// a global initializer is unreached here and elided, while the hoisted call
	// to it is emitted anyway -- a script that calls a function it does not
	// define, with exit status 0.  An initializer that is already constant has
	// no call in it, so walking every one costs nothing; a global that has been
	// elided is skipped, because its initializer is dropped rather than hoisted
	// (the same test HoistNonConstGlobalInits makes).
	if globals := s.Globals; globals != nil {
		for _, global := range globals.Globals {
			decl, ok := global.(*VariableDecl)
			if !ok || decl.Value == nil || decl.IsElided() {
				continue
			}
			decl.Value.Walk(SelfFirst, nil, w.sweep)
		}
	}

	if globals := s.Globals; globals != nil {
		var nodes []Node
		for _, global := range globals.Globals {
			if f, ok := global.(*Function); ok {
				if isReached(f) {
					nodes = append(nodes, f)
				} else if f.Name == "_getPrimNames" {
					// The synthesized $getPrimNames helper is kept even when
					// the reachability sweep did not mark it -- e.g. when
					// re-compiling already-lowered output where the generating
					// "$init { _getPrimNames(); }" call is gone.  Preserve its
					// body as-is: because the function is unreached, the
					// dead-statement sweep below would otherwise try to Replace
					// the whole body Block with a NoStatement, which a Function
					// cannot accept (an internal "Replace ... failed" error).
					nodes = append(nodes, f)
					delete(w.funcs, f.Name) // preserve body as-is
				} else if f.Source != nil && f.Source.Referenced {
					nodes = append(nodes, f)
					delete(w.funcs, f.Name) // preserve body as-is
				} else {
					f.yy.lex.Trace("Elide function %s", f.Name)
					delete(w.funcs, f.Name)
				}
			} else {
				nodes = append(nodes, global)
			}
		}
		globals.Globals = nodes
	}
	if states := s.States; states != nil {
		var nodes []*State
		for _, state := range states.States {
			if isReached(state) {
				nodes = append(nodes, state)
			} else {
				state.yy.lex.Trace("Elide statement")
				delete(w.states, state.Name)
			}
		}
		states.States = nodes
	}
	for _, n := range w.funcs {
		n.Walk(SelfFirst, nil, elideUnreached)
	}
	for _, n := range w.states {
		n.Walk(SelfFirst, nil, elideUnreached)
	}
}

// elideUnreached replaces a statement the sweep did not reach with a
// NoStatement, and does not descend into it: nothing under an unreached
// statement can be reached either.  The parent comes from the walk chain
// rather than Parent(), which is not guaranteed fresh here -- the sweep now
// leaves whole arms (`if (0) { ... }`) unreached, where it used to reach
// everything and this replaced almost nothing.
func elideUnreached(n Node, chain []Node, _ int) bool {
	st, ok := n.(Statement)
	if !ok || isReached(st) || len(chain) == 0 {
		return true
	}
	st.YYp().lex.Trace("Elide statement")
	n.SetParent(chain[len(chain)-1])
	Replace(n, &NoStatement{yy: n.YY()})
	return false
}

func isLabel(n Node, name string) bool {
	if label, ok := n.(*Label); ok && label.Name == name {
		return true
	}
	return false
}

func (w *walker) sweep(n Node, chain []Node, _ int) bool {
	if isReached(n) {
		return false
	}
	if w.fn != nil {
		w.fn(n)
	}
	markReached(n)
	switch t := n.(type) {
	default:
		return true
	case *Break:
		// Unreachable; see breakSurvived for the proof and for why this is a
		// panic rather than a diagnostic.
		panic(breakSurvived{at: t.yy})
	case *Jump:
		target := t.yy.Lookup(t.Name)
		if target == nil {
			// Labels created by FixBreaks/FixContinues are inserted
			// after CheckSources and are not registered in scope.
			// Their targets are always reachable via normal loop
			// execution, so not following these jumps is correct.
			break
		}
		b, ok := target.Node.Parent().(*Block)
		if !ok {
			t.yy.Errorf(E7015, "Label %s not in a block", t.Name)
			break
		}
		found := false
		// Now walk all the statements after us.
		for _, s := range b.Statements {
			if found {
				s.Walk(SelfFirst, nil, w.sweep)
			} else if isLabel(s, t.Name) {
				found = true
			}
		}
		if b.braceless {
			w.walkUnbracedExit(b)
		}
	case *Block:
		// The walk is SelfFirst, so this arm runs BEFORE the statements are
		// visited and decides which of them are.  Each statement that can
		// execute is walked through sweep, which marks it and applies its own
		// arm (a *Jump follows its target, an *If walks only the arms that can
		// run, a *Call walks the callee).  It must not be marked first: sweep
		// stops at a node that is already reached, so a pre-marked statement
		// would never be descended into.  (With the former DepthFirst walk
		// every child had been swept before this arm ran, which is why the
		// pre-mark did no harm then -- and why no arm could prune anything;
		// CodeReview G7.1.1.)
		elide := false
		for i, sn := range t.Statements {
			if hasUnscopedLabel(sn) {
				elide = false
			}
			if elide {
				// A declaration that code after a later label still names
				// is kept, without its initializer (C105).
				if keepSkippedDecl(t, i) {
					continue
				}
				t.yy.lex.Trace("Elide statement")
				t.Statements[i] = &NoStatement{yy: sn.YY()}
				continue
			}
			sn.Walk(SelfFirst, nil, w.sweep)
			switch st := sn.(type) {
			case *Jump, *Return:
				elide = true
			case *SwitchState:
				// Deliberately NOT terminating: see SweepBlock.  Treating it as
				// terminating elides the `return` after a state change, and SL's
				// syntactic all-paths-return check then rejects the function.
			case *Block:
				elide = st.returns
			case *AStatement:
				// A block is normally found inside of an AStatement
				if sb, ok := st.Node.(*Block); ok {
					elide = sb.returns
				}
			}
		}
		t.returns = elide
		return false
	case *Return:
		if t.Expr != nil {
			t.Expr.Walk(SelfFirst, nil, w.sweep)
		}
	case *Call:
		if f, ok := w.funcs[t.Name]; ok {
			f.Walk(SelfFirst, nil, w.sweep)
			if f.Inits != nil {
				f.Inits.Walk(SelfFirst, nil, w.sweep)
			}
		}
		return true // the arguments are evaluated too
	case *SwitchState:
		if state, ok := w.states[t.Name]; ok {
			state.Walk(SelfFirst, nil, w.sweep)
		}
	case *If:
		// Reachability marking only: walk the branch(es) that can execute.
		// Constant-if folding -- pure and side-effecting alike -- is owned by
		// Optimize1, which runs after this pass (in the optimize loop); folding
		// here too just duplicated a subset of that logic.  The walk conditions
		// below are unchanged, so which branches are marked reachable (and thus
		// which functions/states survive elision) is identical to before.
		t.Expr.Walk(SelfFirst, nil, w.sweep)
		if !isFalse(t.Expr) || hasUnscopedLabel(t.Body) {
			t.Body.Walk(SelfFirst, nil, w.sweep)
		}
		if !isTrue(t.Expr) || hasUnscopedLabel(t.Else) {
			if t.Else != nil {
				t.Else.Walk(SelfFirst, nil, w.sweep)
			}
		}
	case *Do:
		// The body of a do-while runs at least once, whatever the condition
		// (CodeReview G7.1.2).
		t.Body.Walk(SelfFirst, nil, w.sweep)
		t.Expr.Walk(SelfFirst, nil, w.sweep)
	case *For:
		if t.Expr1 != nil {
			t.Expr1.Walk(SelfFirst, nil, w.sweep)
		}
		if t.Expr2 != nil {
			t.Expr2.Walk(SelfFirst, nil, w.sweep)
			if isFalse(t.Expr2) && !hasUnscopedLabel(t.Body) {
				break
			}
		}
		if t.Expr3 != nil {
			t.Expr3.Walk(SelfFirst, nil, w.sweep)
		}
		t.Body.Walk(SelfFirst, nil, w.sweep)
	case *While:
		t.Expr.Walk(SelfFirst, nil, w.sweep)
		if !isFalse(t.Expr) || hasUnscopedLabel(t.Body) {
			t.Body.Walk(SelfFirst, nil, w.sweep)
		}
	}
	return false
}

// walkUnbracedExit is WalkStates' counterpart to sweepUnbracedExit: when a
// jump lands inside a braceless body (e.g. `jump L; if (n) @L; after();`),
// sweep the enclosing braceless blocks and compound statements and walk the
// statements that follow the construct in the enclosing block.
//
// Each enclosing construct is swept as a whole, as if entered from the top.
// That over-approximates -- it also reaches statements before the label and
// the other arm of an if -- which is the safe direction for a reachability
// sweep, and it is what a loop needs anyway: once the jump lands in a loop
// body, the condition is tested again and the whole body can run.  Merely
// marking them, as this did while the walk was DepthFirst, would now stop the
// SelfFirst walk at them and leave their label unreached.
func (w *walker) walkUnbracedExit(b *Block) {
	var cur Node = b
	for {
		if blk, ok := cur.(*Block); ok {
			if !blk.braceless {
				return
			}
			blk.Walk(SelfFirst, nil, w.sweep)
		}
		parent := cur.Parent()
		if parent == nil {
			return
		}
		switch p := parent.(type) {
		case *Block:
			found := false
			for _, st := range p.Statements {
				if found {
					st.Walk(SelfFirst, nil, w.sweep)
				} else if Node(st) == cur {
					found = true
				}
			}
			if !p.braceless {
				return
			}
		case *If, *While, *Do, *For:
			p.Walk(SelfFirst, nil, w.sweep)
		default:
			return
		}
		cur = parent
	}
}
