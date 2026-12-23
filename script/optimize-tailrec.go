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
			if f.Return != 0 && Node(p.Expr) == Node(c) && !tailParamShadowed(p, f) {
				calls = append(calls, tailCall{p, c})
			}
		case *AStatement:
			// f(...); discarding the result is a tail call only when nothing
			// runs after it before f returns.
			if f.Return == 0 && Node(p.Node) == Node(c) && isTailPosition(p, f) && !tailParamShadowed(p, f) {
				calls = append(calls, tailCall{p, c})
			}
		}
		return true
	})
	if len(calls) == 0 {
		return false
	}
	// The next call would find its locals zeroed; the next pass of a loop finds
	// this pass's values in them.  That shows where a jump skips a declaration.
	if skippedLocalRead(f.Body) != nil {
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

// tailParamShadowed reports whether any parameter of f is shadowed by a local
// VariableDecl in scope at stmt.  Rewriting a tail call at stmt emits `p = ...`
// assignments inside stmt's enclosing block; if a local named p is declared in
// that block (or an enclosing block) ahead of stmt, the assignment would write
// the shadowing local instead of parameter p.
func tailParamShadowed(stmt Statement, f *Function) bool {
	if len(f.Parameters) == 0 {
		return false
	}
	paramNames := make(map[string]bool, len(f.Parameters))
	for _, p := range f.Parameters {
		paramNames[p.Name] = true
	}
	for cur := Node(stmt); cur != nil && cur != Node(f); cur = cur.Parent() {
		blk, ok := cur.Parent().(*Block)
		if !ok {
			continue
		}
		for _, st := range blk.Statements {
			if Node(st) == cur {
				break
			}
			as, ok := st.(*AStatement)
			if !ok {
				continue
			}
			if vd, ok := as.Node.(*VariableDecl); ok && paramNames[vd.Name] {
				return true
			}
		}
	}
	return false
}

// tailReassign builds the statements that reassign f's parameters to call's
// arguments for a tail call.  Arguments are evaluated and assigned one at a
// time whenever an order exists in which no assignment clobbers a parameter a
// later argument still needs; otherwise every argument is captured in a
// temporary first and the parameters are written afterwards.
//
// The order is not always source order -- see tailReassignOrder for the graph
// and tailArgMovable for what has to be true of the arguments before this pass
// is allowed to depart from source order.
func (s *Script) tailReassign(f *Function, call *Call, yy yySymType) []Statement {
	params := f.Parameters
	args := call.Parameters

	var stmts []Statement
	if order := tailReassignOrder(params, args); order != nil && tailOrderAllowed(order, args) {
		for _, i := range order {
			p := params[i]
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

// tailReassignOrder returns an order in which f's parameters can be assigned
// directly from the tail call's arguments, or nil when no such order exists.
//
// The constraint is one edge per read: if args[i] reads params[j] then params[j]
// must still hold its old value when args[i] is evaluated, so assignment i has
// to come before assignment j.  i == j is not an edge -- `n = n - 1` reads the
// parameter it writes, in one statement, which is exactly what an assignment
// does.  Kahn's algorithm over that graph, always taking the lowest index still
// available, returns SOURCE ORDER whenever source order is legal, so every call
// that needed no reorder before this existed is emitted unchanged.
//
// A cycle is a genuine parallel assignment -- `f(b, a)` -- and there is no
// sequential order for it; nil sends the caller to the temporaries.
func tailReassignOrder(params []*Variable, args []Expression) []int {
	n := len(params)
	if n != len(args) {
		return nil
	}
	// after[i] lists the assignments that must follow assignment i; indeg[j]
	// counts how many must precede assignment j.
	after := make([][]int, n)
	indeg := make([]int, n)
	for i := range args {
		for j := 0; j < n; j++ {
			if i != j && exprRefsParam(args[i], params[j]) {
				after[i] = append(after[i], j)
				indeg[j]++
			}
		}
	}
	done := make([]bool, n)
	order := make([]int, 0, n)
	for len(order) < n {
		pick := -1
		for i := 0; i < n; i++ {
			if !done[i] && indeg[i] == 0 {
				pick = i
				break
			}
		}
		if pick < 0 {
			return nil
		}
		done[pick] = true
		order = append(order, pick)
		for _, j := range after[pick] {
			indeg[j]--
		}
	}
	return order
}

// tailOrderAllowed reports whether the assignments may be emitted in this
// order.  Source order is always allowed; any other order needs every argument
// to be movable.
//
// WHAT THIS PASS PROMISES ABOUT EVALUATION ORDER, and why it is not simply
// "side-effect-free" (S22).
//
// Reordering the assignments reorders ARGUMENT EVALUATION, and SL evaluates
// call arguments left to right (measured).  Three separate things make
// "hasSideEffect says no" the wrong licence to depart from that:
//
//  1. Side-effect-free is not cannot-throw.  `f(x / y, y / x)` faults in one
//     argument or the other depending purely on which is evaluated first.  This
//     one is now covered -- C76 taught hasSideEffect about divMayFault, so it
//     answers YES for `x / y` -- but it is covered by accident, from a change
//     made for dead-statement elimination, and the guard here should not depend
//     on that staying true.
//
//  2. NoSideEffect is not "the same value whenever you evaluate it".  llFrand,
//     llGetTime and llGetPos are all NoSideEffect and all depend on WHEN they
//     run; optimize-cse.go says so in as many words, for exactly this reason.
//     Two such calls whose relative order swaps can return swapped values, and
//     llFrand advances a sequence, which is a write the table does not model.
//
//  3. TailRecursion is the first pass of iteration 1, before CheckSideEfects,
//     so it must not call hasSideEffect at all (OptimizerSafety.md section 2).
//
// So the licence is a conservative whitelist instead, which is the pattern that
// document prescribes for a pre-CheckSideEfects pass.  Under it an argument
// reads memory and computes; it cannot write, cannot call, and cannot fault.
// That leaves NOTHING an observer can use to tell one order from another: the
// only writes in the emitted sequence are the parameter assignments themselves,
// and those are what the topological order is about.  The argument is not
// "reordering these is probably fine", it is that there is no observable event
// left to reorder.
//
// Everything else -- a call of any kind, an assignment or ++/-- inside an
// argument, a divisor not provably non-zero -- keeps the temporaries, which
// evaluate left to right exactly as before.
func tailOrderAllowed(order []int, args []Expression) bool {
	sourceOrder := true
	for i, j := range order {
		if i != j {
			sourceOrder = false
			break
		}
	}
	if sourceOrder {
		return true
	}
	for _, a := range args {
		if !tailArgMovable(a) {
			return false
		}
	}
	return true
}

// tailArgMovable reports whether evaluating e can be moved past another
// argument's evaluation and past a parameter assignment without changing what
// anything observes: reads and pure operators only.  Anything not enumerated --
// a Call, a Postfix, a Slice, an assignment -- is rejected.  See
// tailOrderAllowed for why this is a whitelist and not hasSideEffect.
func tailArgMovable(e Expression) bool {
	switch t := e.(type) {
	case nil:
		return true
	case *IntConstant, *FloatConstant, *StringConstant, *StringLiteral:
		return true
	case *LValue:
		// A plain variable read.  Expr is non-nil only after an inline
		// expansion has substituted an expression for the name.
		return tailArgMovable(t.Expr)
	case *CompoundExpression:
		return tailArgMovable(t.Expr)
	case *Typecast:
		return tailArgMovable(t.Value)
	case *Vector:
		return tailArgMovable(t.X) && tailArgMovable(t.Y) && tailArgMovable(t.Z)
	case *Quaternion:
		return tailArgMovable(t.X) && tailArgMovable(t.Y) &&
			tailArgMovable(t.Z) && tailArgMovable(t.S)
	case *List:
		for _, x := range t.Exprs {
			if !tailArgMovable(x) {
				return false
			}
		}
		return true
	case *Prefix:
		if t.Op == INC_OP || t.Op == DEC_OP {
			return false
		}
		return tailArgMovable(t.Right)
	case *Binop:
		if assignment[t.Op] || divMayFault(t) {
			return false
		}
		return tailArgMovable(t.Left) && tailArgMovable(t.Right)
	}
	return false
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
