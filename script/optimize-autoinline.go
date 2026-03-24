package script

// AutoInline inlines user-defined functions that are called exactly once.
// It is enabled by the "auto-inline" pragma and is experimental.
//
// Functions with multiple return paths are inlined using a result variable
// and a jump to a trailing label, which may increase bytecode size when the
// function body is large.  The pragma exists so the trade-off can be
// evaluated per-script.
func (s *Script) AutoInline() {
	defer s.bailOnFailure()
	reparent(s)

	// Phase 1: count call sites for each user-defined function.
	callCount := map[string]int{}
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok {
			return true
		}
		src := c.yy.Lookup(c.Name)
		if src == nil {
			return true // built-in
		}
		if _, ok := src.Node.(*Function); !ok {
			return true
		}
		callCount[c.Name]++
		return true
	})

	// Phase 2: collect (call, function) pairs for single-call functions.
	type candidate struct {
		call *Call
		fn   *Function
	}
	var candidates []candidate
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok {
			return true
		}
		if callCount[c.Name] != 1 {
			return true
		}
		src := c.yy.Lookup(c.Name)
		if src == nil {
			return true
		}
		f, ok := src.Node.(*Function)
		if !ok || f.Inlined || f.Body == nil {
			return true
		}
		if autoIsRecursive(f) {
			return true
		}
		candidates = append(candidates, candidate{c, f})
		return true
	})

	// Phase 3: inline each candidate.
	for _, cand := range candidates {
		if s.autoInlineOne(cand.call, cand.fn) {
			s.changed = true
			reparent(s)
		}
	}
}

// autoIsRecursive reports whether f directly calls itself.
func autoIsRecursive(f *Function) bool {
	found := false
	f.Body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		if c, ok := n.(*Call); ok && c.Name == f.Name {
			found = true
			return false
		}
		return true
	})
	return found
}

// autoFindEnclosingStmt walks up the parent chain from n and returns the
// immediate Statement child of a Block, together with that Block and the
// index of the statement in its Statements slice.
func autoFindEnclosingStmt(n Node) (Statement, *Block, int) {
	cur := n
	for cur != nil {
		p := cur.Parent()
		if b, ok := p.(*Block); ok {
			for i, s := range b.Statements {
				if Node(s) == cur {
					return s, b, i
				}
			}
		}
		cur = p
	}
	return nil, nil, -1
}

// autoInsertBefore inserts stmts into b.Statements immediately before idx.
func autoInsertBefore(b *Block, idx int, stmts []Statement) {
	tail := make([]Statement, len(b.Statements)-idx)
	copy(tail, b.Statements[idx:])
	b.Statements = append(b.Statements[:idx], stmts...)
	b.Statements = append(b.Statements, tail...)
}

// autoInlineOne inlines function f at call site c.
// Returns true if inlining was performed.
func (s *Script) autoInlineOne(c *Call, f *Function) bool {
	yy := c.yy

	// Clone the function body.
	body := f.Body.Clone().(*Block)
	reparent(body)

	// Build parameter → expression map (same heuristic as Inline()).
	params := map[*Variable]Expression{}
	for i, p := range f.Parameters {
		if i < len(c.Parameters) {
			params[p] = c.Parameters[i]
		}
	}

	// Decide which parameters need a temporary variable.
	remap := map[*Variable]string{}
	body.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		lval, ok := n.(*LValue)
		if !ok {
			return true
		}
		if lval.Source == nil {
			return true
		}
		v, ok := lval.Source.Node.(*Variable)
		if !ok {
			return true
		}
		p := params[v]
		if p == nil {
			return true
		}
		_, isBinop := p.(*Binop)
		switch t := lval.Parent().(type) {
		case *Binop:
			if hasSideEffect(t) && remap[v] == "" {
				remap[v] = nextVar()
			}
		default:
			if isBinop && remap[v] == "" {
				remap[v] = nextVar()
			}
		}
		return true
	})

	// Create temp variables for remapped parameters and prepend to body.
	srcs := map[*Variable]*Source{}
	for k, varName := range remap {
		vd := &VariableDecl{
			yy:    k.YY(),
			Type:  k.GetType(),
			Name:  varName,
			Value: params[k],
		}
		src := body.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)
		srcs[k] = src
		vd.Source = src
		body.Statements = append([]Statement{&AStatement{yy: vd.yy, Node: vd}}, body.Statements...)
	}
	reparent(body)

	// Substitute parameters throughout the body.
	body.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		e, ok := n.(*LValue)
		if !ok {
			return true
		}
		if e.Source == nil || e.Source.Node == nil {
			return true
		}
		v, ok := e.Source.Node.(*Variable)
		if !ok {
			return true
		}
		p := params[v]
		if p == nil {
			return true
		}
		if varName := remap[v]; varName != "" {
			e.Expr = &LValue{yy: p.YY(), Type: v.Type, Name: varName, Source: srcs[v]}
		} else {
			e.Expr = wrapExpr(p)
		}
		reparent(e)
		return true
	})

	// --- Void function ---
	if f.Return == 0 {
		as, ok := c.Parent().(*AStatement)
		if !ok {
			return false // void function used as expression — skip
		}
		if len(body.Statements) == 0 {
			as.Node = nil
			return true
		}
		if !Replace(as, body) {
			as.Node = body
		}
		// Convert returns to jumps (same as existing Inline()).
		var label string
		body.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
			r, ok := n.(*Return)
			if !ok {
				return true
			}
			if len(chain) > 1 {
				if label == "" {
					label = nextLabel()
					body.Statements = append(body.Statements, &Label{yy: r.yy, Name: label})
				}
				Replace(r, &Jump{yy: r.yy, Name: label})
				return true
			}
			b, ok := chain[0].(*Block)
			if !ok || len(b.Statements) == 0 {
				return true
			}
			if b.Statements[len(b.Statements)-1] != r {
				return true
			}
			if r.Expr == nil {
				b.Statements = b.Statements[:len(b.Statements)-1]
			} else {
				b.Statements[len(b.Statements)-1] = &AStatement{yy: r.yy, Node: r.Expr}
			}
			return true
		})
		return true
	}

	// --- Value-returning function ---

	// Count return statements in the (already-remapped) body.
	returnCount := 0
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if _, ok := n.(*Return); ok {
			returnCount++
		}
		return true
	})
	if returnCount == 0 {
		return false
	}

	// Simple case: body is just a single return expression with no prefix
	// statements.  Replace the call directly with the return expression.
	if returnCount == 1 && len(body.Statements) == 1 {
		r, ok := body.Statements[0].(*Return)
		if ok {
			return autoSubstituteExpr(c, c.Parent(), r.Expr)
		}
	}

	// General case: multiple returns, or prefix statements from parameter
	// remapping.  Use a result variable + end label inserted into the
	// enclosing block.
	//
	// The generated code looks like:
	//
	//   integer __result;        // (or float, etc.)
	//   {                        // inlined body (each "return expr" becomes
	//       ...                  //   "__result = expr; jump __end_N;")
	//   }
	//   @__end_N;
	//   <original statement using __result instead of the call>

	_, encBlock, idx := autoFindEnclosingStmt(c)
	if encBlock == nil {
		return false // cannot find a block to insert into — skip
	}

	// Declare result variable in the enclosing block's scope.
	retVarName := nextVar()
	retDecl := &VariableDecl{yy: yy, Type: f.Return, Name: retVarName}
	retSrc := encBlock.yy.scope.Add(&retDecl.yy, f.Return, retVarName, retDecl)
	retDecl.Source = retSrc

	// Create the end label that all returns will jump to.  Register it in
	// the call-site scope so that Sweep's Lookup can find it and correctly
	// mark the code after the label as reachable.
	endLabel := nextLabel()
	endLabelNode := &Label{yy: yy, Name: endLabel}
	endLabelSrc := yy.scope.Add(&yy, 0, endLabel, endLabelNode)
	endLabelNode.Source = endLabelSrc

	// Replace every "return expr" in the body with "_v_N = expr; jump endLabel".
	// Collect returns first so we don't modify the tree while walking it.
	// Use the call-site yy for Jump so that Lookup uses the same scope chain
	// as the registration above.
	var returns []*Return
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if r, ok := n.(*Return); ok {
			returns = append(returns, r)
		}
		return true
	})
	for _, r := range returns {
		// Ensure the return lives directly in a Block so we can insert the
		// assignment before it.  If it's the bare body of an if/while/for
		// (e.g. "if (cond) return x;"), wrap it first.
		b, ok := r.Parent().(*Block)
		if !ok {
			wrap := &Block{yy: r.yy, Statements: []Statement{r}}
			Replace(r, wrap) // e.g. If.Body = wrap
			reparent(wrap)
			b = wrap
		}

		assign := &AStatement{yy: r.yy, Node: &Binop{
			yy:    r.yy,
			Op:    '=',
			Left:  &LValue{yy: yy, Type: f.Return, Name: retVarName, Source: retSrc},
			Right: r.Expr,
		}}
		// Find the Return's index in its parent block and insert before it.
		for i, s := range b.Statements {
			if s == r {
				b.Statements = append(b.Statements[:i+1], b.Statements[i:]...)
				b.Statements[i] = assign
				break
			}
		}
		Replace(r, &Jump{yy: yy, Name: endLabel})
	}

	// Insert the result variable declaration, the inlined body (as a nested
	// block), and the end label into the enclosing block before the original
	// statement.  Keeping the body as a nested Block means SweepBlock treats
	// it as a single non-terminal statement and continues to mark the code
	// after the label as reachable.  The registered label lets the Jump
	// inside the body find its target via Lookup and also sweep from there.
	autoInsertBefore(encBlock, idx, []Statement{
		&AStatement{yy: yy, Node: retDecl},
		body,
		endLabelNode,
	})

	// Replace the call expression with a reference to the result variable.
	Replace(c, &LValue{yy: yy, Type: f.Return, Name: retVarName, Source: retSrc})
	return true
}

// autoSubstituteExpr replaces the Call node c (held in parent) with expr.
// Returns false if the parent context is not one we can handle.
func autoSubstituteExpr(c *Call, parent Node, expr Expression) bool {
	switch t := parent.(type) {
	case *CompoundExpression:
		t.Expr = expr
	case *VariableDecl:
		t.Value = expr
	case *Binop:
		switch Node(c) {
		case t.Right:
			t.Right = wrapExpr(expr)
		case t.Left:
			t.Left = wrapExpr(expr)
		default:
			return false
		}
	case *AStatement:
		t.Node = expr
	case *Call:
		for i, p := range t.Parameters {
			if p == Node(c) {
				t.Parameters[i] = expr
				return true
			}
		}
		return false
	case *If:
		t.Expr = expr
	case *Return:
		t.Expr = expr
	case *Prefix:
		t.Right = &CompoundExpression{yy: expr.YY(), Expr: expr}
	case *Typecast:
		t.Value = expr
	default:
		return false
	}
	return true
}
