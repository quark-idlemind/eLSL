package script

// TailRecursion rewrites self-tail-calls into a loop.  A call to the enclosing
// function f in tail position -- the whole expression of a `return f(...)`, or a
// `f(...)` statement that is the last thing f does on its path -- is replaced by
// reassigning f's parameters to the call arguments and jumping back to a label
// at the top of the body.  This turns unbounded recursion into a loop that
// reuses one stack frame, with identical observable behaviour (arguments are
// still evaluated once, left to right).
//
// The transform is sound but conservative: a self-call it cannot prove is in
// tail position is left as an ordinary recursive call.  It is not gated by a
// pragma because it never changes results and only reduces stack usage.
func (s *Script) TailRecursion() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		f, ok := g.(*Function)
		if !ok || f.Body == nil || f.Inlined {
			continue
		}
		if s.tailRecOne(f) {
			s.changed = true
			s.needsReparent = true
		}
	}
}

// tailRecOne rewrites every self-tail-call in f.  Returns true if it changed f.
func (s *Script) tailRecOne(f *Function) bool {
	type tailCall struct {
		stmt Statement // the *Return or *AStatement holding the call
		call *Call
	}
	var calls []tailCall
	f.Body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok || c.Name != f.Name {
			return true
		}
		if len(c.Parameters) != len(f.Parameters) {
			return true
		}
		switch p := c.Parent().(type) {
		case *Return:
			// return f(...): a return's expression is always a tail position.
			if f.Return != 0 && Node(p.Expr) == Node(c) {
				calls = append(calls, tailCall{p, c})
			}
		case *AStatement:
			// f(...); discarding the result is a tail call only when nothing
			// runs after it before f returns.
			if f.Return == 0 && Node(p.Node) == Node(c) && isTailPosition(p, f) {
				calls = append(calls, tailCall{p, c})
			}
		}
		return true
	})
	if len(calls) == 0 {
		return false
	}

	// One shared label at the top of the body.  A label that is ALREADY the
	// first statement of the body is reused rather than stacked on top of:
	// entering at a label in position 0 and entering at a fresh label prepended
	// ahead of it are the same point in the same scope, so the rewrite is
	// identical and one label shorter.
	//
	// This is not hypothetical.  Since the pass runs inside the fixpoint loops
	// (C49) and inside the $used round (S20), one function can be rewritten on
	// more than one iteration -- loop 1 rewrites a tail call, then $used
	// resolution deletes a trailing guard and exposes a second one -- and before
	// this each firing minted its own label:
	//
	//	f(integer n) { @ L_00002; @ L_00001; ... jump L_00001; ... jump L_00002; }
	//
	// which is correct but pays for a label nobody needs.
	yy := f.Body.yy
	var labelNode *Label
	if len(f.Body.Statements) > 0 {
		labelNode, _ = f.Body.Statements[0].(*Label)
	}
	if labelNode == nil {
		label := yy.lex.nextLabel()
		labelNode = &Label{yy: yy, Name: label}
		labelNode.Source = yy.scope.Add(&yy, 0, label, labelNode)
		f.Body.Statements = append([]Statement{labelNode}, f.Body.Statements...)
	}

	for _, tc := range calls {
		repl := s.tailReassign(f, tc.call, tc.stmt.YY())
		repl = append(repl, &Jump{yy: tc.stmt.YY(), Name: labelNode.Name})
		spliceStatement(tc.stmt, repl)
	}

	reparent(f.Body)
	return true
}

// TerminateFallThroughFunctions appends an unreachable `return <zero>;` to any
// value-returning function whose body can fall off the end BY SL'S RECKONING.
//
// Second Life's compiler applies a purely SYNTACTIC "all code paths return a
// value" check and does not know that a backward jump never falls through.
// TailRecursion turns `return f(...)` into a parameter reassignment plus a jump
// to the top of the body, which leaves exactly that shape -- and SL then
// REJECTS the script at upload ("Not all code paths return a value"), so the
// output is not merely slower, it is unusable.
//
// The question is "can control reach the closing brace", not "is the last
// statement a jump", and stmtTerminates already answers it in SL's terms:
// jumps do not count, and an if terminates only with an else and two
// terminating arms.  Testing the last statement alone missed every shape where
// the jump ends a BRANCH rather than the body --
//
//	integer f(integer n, integer acc) {
//	    if (n > 0) return f(n - 1, acc + n);
//	    else       return acc;
//	}
//
// whose tail call is rewritten inside the `if`, leaving the body ending in an
// `if`/`else` with one jump-terminated arm.  Confirmed against the real SL
// front end: the source compiles clean and the emitted text does not.
//
// Only a jump can produce a body that elslc itself accepts yet SL rejects --
// CheckReturns refuses a genuine fall-through up front (see returns()) -- so in
// practice this fires exactly on the constructs elslc synthesizes, plus a
// hand-written `jump`/loop shape that SL would have refused in the source too,
// where appending the terminator makes the output MORE acceptable than its
// input.  A function ending in an ordinary `return` terminates, so nothing is
// appended and there is no size cost.
//
// This has to run after every elision pass: added any earlier, the terminator
// is (correctly) identified as unreachable and swept back out.
func (s *Script) TerminateFallThroughFunctions() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		f, ok := g.(*Function)
		if !ok || f.Return == 0 || f.Body == nil {
			continue
		}
		if stmtTerminates(f.Body) {
			continue
		}
		yy := f.Body.yy
		f.Body.Statements = append(f.Body.Statements,
			&Return{yy: yy, Expr: zeroExprForType(f.Return, yy)})
		reparent(f.Body)
	}
}

// isTailPosition reports whether statement stmt is the last thing function f
// executes on its path: walking up, stmt must always be the last statement of
// its block or a branch of an if, until it reaches f's body.  Any loop, switch,
// or non-final position breaks tail-ness.
func isTailPosition(stmt Node, f *Function) bool {
	cur := stmt
	for {
		switch p := cur.Parent().(type) {
		case *Block:
			n := len(p.Statements)
			if n == 0 || Node(p.Statements[n-1]) != cur {
				return false
			}
			cur = p
		case *If:
			if cur != Node(p.Body) && cur != Node(p.Else) {
				return false
			}
			cur = p
		case *Function:
			return p == f
		default:
			return false
		}
	}
}

// tailReassign builds the statements that reassign f's parameters to call's
// arguments for a tail call.  Arguments are evaluated and assigned in order; a
// temporary is introduced only when an in-order assignment would clobber a
// parameter that a later argument still needs (e.g. swap(a, b) -> swap(b, a)).
func (s *Script) tailReassign(f *Function, call *Call, yy yySymType) []Statement {
	params := f.Parameters
	args := call.Parameters

	// Hazard: some args[i] reads a parameter params[j] that an earlier
	// assignment (j < i) has already overwritten.
	hazard := false
	for i := range args {
		for j := 0; j < i && !hazard; j++ {
			if exprRefsParam(args[i], params[j]) {
				hazard = true
			}
		}
	}

	var stmts []Statement
	if !hazard {
		for i, p := range params {
			if isParamRef(args[i], p) {
				continue // p = p is a no-op
			}
			stmts = append(stmts, paramAssign(p, args[i], yy))
		}
		return stmts
	}

	// Parallel assignment via temps: capture every argument first (old
	// parameter values), then write the parameters.
	names := make([]string, len(params))
	srcs := make([]*Source, len(params))
	for i, p := range params {
		name := yy.lex.nextVar() + "_" + p.Name
		vd := &VariableDecl{yy: yy, Type: p.Type, Name: name, Value: args[i]}
		vd.Source = f.Body.yy.scope.Add(&vd.yy, vd.Type, name, vd)
		names[i] = name
		srcs[i] = vd.Source
		stmts = append(stmts, &AStatement{yy: yy, Node: vd})
	}
	for i, p := range params {
		tmp := &LValue{yy: yy, Type: p.Type, Name: names[i], Source: srcs[i]}
		stmts = append(stmts, &AStatement{yy: yy, Node: &Binop{
			yy:    yy,
			Op:    '=',
			Left:  &LValue{yy: yy, Type: p.Type, Name: p.Name, Source: p.Source},
			Right: tmp,
		}})
	}
	return stmts
}

// paramAssign builds "param = value;".
func paramAssign(p *Variable, value Expression, yy yySymType) Statement {
	return &AStatement{yy: yy, Node: &Binop{
		yy:    yy,
		Op:    '=',
		Left:  &LValue{yy: yy, Type: p.Type, Name: p.Name, Source: p.Source},
		Right: value,
	}}
}

// isParamRef reports whether e is exactly a bare reference to parameter p.
func isParamRef(e Expression, p *Variable) bool {
	lv, ok := e.(*LValue)
	return ok && lv.Expr == nil && lv.Source != nil && lv.Source.Node == Node(p)
}

// exprRefsParam reports whether e reads parameter p anywhere.
func exprRefsParam(e Expression, p *Variable) bool {
	found := false
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		if lv, ok := n.(*LValue); ok && lv.Source != nil && lv.Source.Node == Node(p) {
			found = true
			return false
		}
		return true
	})
	return found
}

// spliceStatement replaces stmt with repl in stmt's parent block.  When stmt is
// the bare body/branch of an if (not directly in a block) it is wrapped in a
// fresh block holding repl.
func spliceStatement(stmt Statement, repl []Statement) {
	if b, ok := stmt.Parent().(*Block); ok {
		for i, st := range b.Statements {
			if st == stmt {
				tail := append([]Statement{}, b.Statements[i+1:]...)
				b.Statements = append(b.Statements[:i], repl...)
				b.Statements = append(b.Statements, tail...)
				reparent(b)
				return
			}
		}
	}
	wrap := &Block{yy: stmt.YY(), Statements: repl}
	if !Replace(stmt, wrap) {
		stmt.YYp().Errorf(E7025, "tail-recursion: could not splice replacement")
		return
	}
	reparent(wrap)
}
