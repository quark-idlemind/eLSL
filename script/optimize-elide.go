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
	markReached(n)
	n.Walk(DepthFirst, nil, w.sweep)

	// The unnamed $init blocks.  They always run, so anything they call is
	// reached.  A NAMED $init is not here -- it hangs off the function it
	// names and is reached through a call to that function, in the *Call arm
	// of sweep below, which is what makes `$init f` live exactly when f is.
	for _, init := range s.Inits {
		init.Walk(DepthFirst, nil, w.sweep)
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
			decl.Value.Walk(DepthFirst, nil, w.sweep)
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
		n.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if st, ok := n.(Statement); ok && !isReached(st) {
				st.YYp().lex.Trace("Elide statement")
				Replace(n, &NoStatement{yy: n.YY()})
			}
			return true
		})
	}
	for _, n := range w.states {
		n.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if st, ok := n.(Statement); ok && !isReached(st) {
				st.YYp().lex.Trace("Elide statement")
				Replace(n, &NoStatement{yy: n.YY()})
			}
			return true
		})
	}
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
				s.Walk(DepthFirst, nil, w.sweep)
			} else if isLabel(s, t.Name) {
				found = true
			}
		}
		if b.braceless {
			w.walkUnbracedExit(b)
		}
	case *Block:
		elide := false
		for i, sn := range t.Statements {
			markReached(sn)
			if hasUnscopedLabel(sn) {
				elide = false
			}
			if elide {
				t.yy.lex.Trace("Elide statement")
				t.Statements[i] = &NoStatement{yy: sn.YY()}
				continue
			}
			switch st := sn.(type) {
			case *Break:
				// Unreachable; see breakSurvived.
				panic(breakSurvived{at: st.yy})
			case *Jump:
				elide = true
			case *Return:
				elide = true
				if st.Expr != nil {
					st.Expr.Walk(DepthFirst, nil, w.sweep)
				}
			case *SwitchState:
				// Deliberately NOT terminating: see SweepBlock.  Treating it as
				// terminating elides the `return` after a state change, and SL's
				// syntactic all-paths-return check then rejects the function.
			case *Block:
				st.Walk(DepthFirst, nil, w.sweep)
				elide = st.returns
			case *AStatement:
				// A block is normally found inside of an AStatement
				sn.Walk(DepthFirst, nil, w.sweep)
				if sb, ok := st.Node.(*Block); ok {
					elide = sb.returns
				}
			default:
				sn.Walk(DepthFirst, nil, w.sweep)
			}
		}
		t.returns = elide
		return false
	case *Return:
		if t.Expr != nil {
			t.Expr.Walk(DepthFirst, nil, w.sweep)
		}
	case *Call:
		if f, ok := w.funcs[t.Name]; ok {
			f.Walk(DepthFirst, nil, w.sweep)
			if f.Inits != nil {
				f.Inits.Walk(DepthFirst, nil, w.sweep)
			}
		}
	case *SwitchState:
		if state, ok := w.states[t.Name]; ok {
			state.Walk(DepthFirst, nil, w.sweep)
		}
	case *If:
		// Reachability marking only: walk the branch(es) that can execute.
		// Constant-if folding -- pure and side-effecting alike -- is owned by
		// Optimize1, which runs after this pass (in the optimize loop); folding
		// here too just duplicated a subset of that logic.  The walk conditions
		// below are unchanged, so which branches are marked reachable (and thus
		// which functions/states survive elision) is identical to before.
		t.Expr.Walk(DepthFirst, nil, w.sweep)
		if !isFalse(t.Expr) || hasUnscopedLabel(t.Body) {
			t.Body.Walk(DepthFirst, nil, w.sweep)
		}
		if !isTrue(t.Expr) || hasUnscopedLabel(t.Else) {
			if t.Else != nil {
				t.Else.Walk(DepthFirst, nil, w.sweep)
			}
		}
	case *Do:
		t.Expr.Walk(DepthFirst, nil, w.sweep)
		if !isFalse(t.Expr) || hasUnscopedLabel(t.Body) {
			t.Body.Walk(DepthFirst, nil, w.sweep)
		}
	case *For:
		if t.Expr1 != nil {
			t.Expr1.Walk(DepthFirst, nil, w.sweep)
		}
		if t.Expr2 != nil {
			t.Expr2.Walk(DepthFirst, nil, w.sweep)
			if isFalse(t.Expr2) && !hasUnscopedLabel(t.Body) {
				break
			}
		}
		if t.Expr3 != nil {
			t.Expr3.Walk(DepthFirst, nil, w.sweep)
		}
		t.Body.Walk(DepthFirst, nil, w.sweep)
	case *While:
		t.Body.Walk(DepthFirst, nil, w.sweep)
		t.Expr.Walk(DepthFirst, nil, w.sweep)
	}
	return false
}

// walkUnbracedExit is WalkStates' counterpart to sweepUnbracedExit: when a
// jump lands inside a braceless body (e.g. `jump L; if (n) @L; after();`),
// mark enclosing braceless blocks and compound statements reached and walk
// statements that follow the construct in the enclosing block.
func (w *walker) walkUnbracedExit(b *Block) {
	var cur Node = b
	for {
		if blk, ok := cur.(*Block); ok {
			if !blk.braceless {
				return
			}
			markReached(blk)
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
					st.Walk(DepthFirst, nil, w.sweep)
				} else if Node(st) == cur {
					found = true
				}
			}
			if !p.braceless {
				return
			}
		case *If:
			markReached(p)
			if p.Expr != nil {
				p.Expr.Walk(DepthFirst, nil, w.sweep)
			}
		case *While:
			markReached(p)
			if p.Expr != nil {
				p.Expr.Walk(DepthFirst, nil, w.sweep)
			}
			if p.Body != nil {
				p.Body.Walk(DepthFirst, nil, w.sweep)
			}
		case *Do:
			markReached(p)
			if p.Expr != nil {
				p.Expr.Walk(DepthFirst, nil, w.sweep)
			}
			if p.Body != nil {
				p.Body.Walk(DepthFirst, nil, w.sweep)
			}
		case *For:
			markReached(p)
			if p.Expr1 != nil {
				p.Expr1.Walk(DepthFirst, nil, w.sweep)
			}
			if p.Expr2 != nil {
				p.Expr2.Walk(DepthFirst, nil, w.sweep)
			}
			if p.Expr3 != nil {
				p.Expr3.Walk(DepthFirst, nil, w.sweep)
			}
			if p.Body != nil {
				p.Body.Walk(DepthFirst, nil, w.sweep)
			}
		default:
			return
		}
		cur = parent
	}
}
