package script

import (
	"math/bits"
	"strings"
)

// cloneExpr returns a shallow copy of a constant expression node so that
// each use-site gets its own distinct node.  This prevents the hoist pass
// from treating a shared node (still reachable through the *Const parent
// chain) as already-visited-and-skipped.
func cloneExpr(e Expression) Expression {
	switch v := e.(type) {
	case *IntConstant:
		c := *v
		return &c
	case *FloatConstant:
		c := *v
		return &c
	case *StringConstant:
		c := *v
		return &c
	case *Vector:
		return &Vector{yy: v.yy, X: cloneExpr(v.X), Y: cloneExpr(v.Y), Z: cloneExpr(v.Z)}
	case *Quaternion:
		return &Quaternion{yy: v.yy, X: cloneExpr(v.X), Y: cloneExpr(v.Y), Z: cloneExpr(v.Z), S: cloneExpr(v.S)}
	}
	return e
}

func (s *Script) ExpandConst() {
	defer s.TraceIn()()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *LValue:
			if t.Source == nil {
				// Source can legitimately be nil here for two reasons:
				// 1. Field accessors (r.x, v.y, etc.) are not scope entries.
				// 2. Forward references to globals not yet seen in this pass.
				// BasicChecks runs after ExpandConst and will catch any
				// genuinely undefined LValues.
				return true
			}
			switch v := t.Source.Node.(type) {
			case *Const:
				Replace(t, cloneExpr(v.Value))
			}
		}
		return true
	})
}

func (s *Script) OptimizeConstSlice() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	reparent(s)
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		call, ok := n.(*Call)
		if !ok || len(call.Parameters) == 0 {
			return true
		}

		value := getConstValue(call.Parameters[0])
		if value == nil {
			return true
		}

		yy := n.YYp()
		switch call.Name {
		case "llList2String",
			"llList2Key",
			"llList2Integer",
			"llList2Float",
			"llList2Vector",
			"llList2Quaternion":
			cList, ok := value.(*List)
			if !ok {
				yy.Errorf("%s called with constant %v", call.Name, value.GetType())
				return false
			}
			index, ok := getIndex(call.Name, call.Parameters[1], len(cList.Exprs))
			if !ok {
				return true
			}
			if Replace(call, cList.Exprs[index]) {
				changed = true
				reparent(call.Parent())
				return false
			}
		case "llList2List":
			cList, ok := value.(*List)
			if !ok {
				yy.Errorf("%s called with constant %v", call.Name, value.GetType())
				return false
			}
			start, stop, ok := getIndicies(call.Name, call.Parameters[1], call.Parameters[2], len(cList.Exprs))
			if !ok {
				return true
			}
			if Replace(call, &List{
				parent: call.parent,
				yy:     cList.yy,
				Exprs:  cList.Exprs[start : stop+1],
			}) {
				changed = true
				reparent(call.Parent())
				return false
			}
		case "llGetSubString":
			sc, ok := value.(*StringConstant)
			if !ok {
				yy.Errorf("%s called with constant %v", call.Name, value.GetType())
				return false
			}
			start, stop, ok := getIndicies(call.Name, call.Parameters[1], call.Parameters[2], len(sc.Val))
			if !ok {
				return true
			}
			if Replace(call, &StringConstant{
				parent: call.parent,
				yy:     sc.yy,
				Val:    sc.Val[start : stop+1],
			}) {
				changed = true
				reparent(call.Parent())
				return false
			}
		case "llSubStringIndex":
			source, ok := value.(*StringConstant)
			if !ok {
				return true
			}
			pattern, ok := getConstValue(call.Parameters[1]).(*StringConstant)
			if !ok {
				return true
			}
			if Replace(call, &IntConstant{
				parent: call.parent,
				yy:     source.yy,
				Val:    int32(strings.Index(source.Val, pattern.Val)),
			}) {
				changed = true
				reparent(call.Parent())
				return false
			}

			if _, ok := value.(*StringConstant); !ok {
				yy.Errorf("%s called with constant %v", call.Name, value.GetType())
				return false
			}
		default:
			return true
		}
		return true
	})
	s.Sweep()
}

func getConstValue(e Expression) Expression {
	switch p0 := e.(type) {
	case *LValue:
		switch v := p0.Source.Node.(type) {
		case *Const:
			return v.Value
		// Why is this here?
		case *VariableDecl:
			return nil
		}
	case *List:
		return p0
	case *StringConstant:
		return p0
	}
	return nil
}

func getIndicies(name string, e1, e2 Expression, limit int) (int, int, bool) {
	start, ok := getIndex(name, e1, limit)
	if !ok {
		return 0, 0, false
	}
	stop, ok := getIndex(name, e2, limit)
	if !ok {
		return 0, 0, false
	}
	if start > stop {
		e1.YYp().Errorf("%s start %d > stop %d", name, start, stop)
		return 0, 0, false
	}
	return start, stop, true
}
func getIndex(name string, e Expression, limit int) (int, bool) {
	index, ok := getConstInt(e)
	if !ok {
		return 0, false
	}
	if index < 0 {
		index = limit + index
	}
	if index < 0 || index >= limit {
		e.YYp().Errorf("%s index %d out of range", name, index)
		return 0, false
	}
	return index, true
}

func getConstInt(e Expression) (int, bool) {
	c, ok := e.(*IntConstant)
	if !ok {
		return 0, false
	}
	return int(c.Val), true
}

// isBoolContext reports whether n is used directly as a boolean condition
// (i.e., it is the test expression of an if/while/do-while or the middle
// expression of a for statement).
func isBoolContext(n Node) bool {
	p := n.Parent()
	switch t := p.(type) {
	case *If:
		return Expression(t.Expr) == n.(Expression)
	case *While:
		return Expression(t.Expr) == n.(Expression)
	case *Do:
		return Expression(t.Expr) == n.(Expression)
	case *For:
		return Expression(t.Expr2) == n.(Expression)
	}
	return false
}

func (s *Script) Optimize1() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	reparent(s)
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	// Turn  ``(a = 1);'' into ``a = 1;''
	// Look for duplicate states
	saw := map[string]bool{}
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *LValue:
			// This was: if isConstant(t.Expr)
			// But inlining non-numeric/non-string values
			// is probably not profitable unless they
			// are only used once.
			switch t.Expr.(type) {
			case *FloatConstant, *IntConstant, *StringConstant:
				if Replace(t, constEval(t.Expr)) {
					changed = true
					reparent(t.Parent())
				}
			}
		case *AStatement:
			if e, ok := t.Node.(Expression); ok && !hasSideEffect(e) {
				if Replace(t, &EmptyStatement{yy: t.yy}) {
					reparent(t.Parent())
					changed = true
					return false
				}
			}
			switch e := t.Node.(type) {
			case *CompoundExpression:
				changed = true
				t.Node = e.Expr
				reparent(t.Parent())
			case *Block:
				if Replace(t, e) {
					changed = true
					reparent(t.Parent())
				}
			case *Call:
				// If we are calling a function that has no side
				// effects there is no reason to call the
				// function.
				src := e.yy.Lookup(e.Name)
				if src == nil {
					break
				}
				f, ok := src.Node.(*Function)
				if !ok || f.Body == nil {
					break
				}
				if hasSideEffect(f.Body) {
					break
				}

				// At this point the function has no side effects,
				// the expressions passed as parameters might.
				b := &Block{
					yy:     e.yy,
					parent: t,
				}
				// Unlike booleans, LSL goes left to write when
				// processing parameters.
				for _, p := range e.Parameters {
					if hasSideEffect(p) {
						b.Statements = append(b.Statements, &AStatement{
							yy:     e.yy,
							parent: b,
							Node:   p,
						})
					}
				}
				Replace(t, b)
				reparent(t.Parent())
				changed = true
				return false
			case *VariableDecl:
			case *Enum:
				Replace(t, &EmptyStatement{yy: t.yy})
				t.Node = nil
				reparent(t.Parent())
			case *Binop:
				var n Node
				n, replace := trimBinop(e)
				if replace {
					t.Node = n
					changed = true
					reparent(t)
				}

			case *StringConstant:
				Replace(t, &EmptyStatement{yy: t.yy})
				t.Node = nil
				reparent(t.Parent())
			case *LValue:
				Replace(t, &EmptyStatement{yy: t.yy})
				t.Node = nil
				reparent(t.Parent())
			default:
			}
		case *CompoundExpression:
			// ((expr)) -> (expr)
			if ce, ok := t.Expr.(*CompoundExpression); ok {
				changed = true
				t.Expr = ce.Expr
				reparent(t.Parent())
			}
			// (constant) -> constant
			if isConstant(t.Expr) {
				Replace(t, constEval(t.Expr))
				changed = true
				return true
			}
			// (a) -> a
			switch et := t.Expr.(type) {
			case *LValue:
				changed = true
				Replace(t, et)
				reparent(t.Parent())
			case *Call:
				changed = true
				Replace(t, et)
				reparent(t.Parent())
			}
		case *State:
			// This is a new state so we have not seen any events yet.
			saw = map[string]bool{}
		case *Event:
			if saw[t.Name] {
				t.yy.Errorf("multiple declerations of state %s", t.Name)
			}
			saw[t.Name] = true
		case *Block:
			var ss []Statement
			for _, s := range t.Statements {
				switch b := s.(type) {
				case *EmptyStatement, *NoStatement:
					// Do not keep empty statements.
					changed = true
				case *Block:
					// If a sublock declares no variables then we
					// can merge it into our block.
					// This will only go one level deep.
					if len(b.yy.scope.Identifiers) == 0 {
						changed = true
						ss = append(ss, b.Statements...)
					} else {
						ss = append(ss, s)
					}
				default:
					ss = append(ss, s)
				}
			}
			// Remove jump X; @ X; pairs where no other jump in this
			// block targets X. These arise from $continue in simple
			// loop bodies and are no-ops.
			for i := 0; i+1 < len(ss); i++ {
				jmp, isJump := ss[i].(*Jump)
				if !isJump {
					continue
				}
				lbl, isLabel := ss[i+1].(*Label)
				if !isLabel || lbl.Name != jmp.Name {
					continue
				}
				count := 0
				for _, st := range ss {
					st.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
						if j, ok := n.(*Jump); ok && j.Name == jmp.Name {
							count++
						}
						return true
					})
				}
				if count == 1 {
					ss = append(ss[:i], ss[i+2:]...)
					changed = true
					i--
				}
			}
			t.Statements = ss
			reparent(t.Parent())
			// We cannot eliminate a scope that has variables
			if len(t.yy.scope.Identifiers) >= 0 {
				break
			}
			switch len(t.Statements) {
			case 0:
			case 1:
				// If we only have one statement and we are not
				// an Event block or Function block then we can
				// replace the block with the only statement in
				// it.
				switch t.Statements[0].(type) {
				case *If:
					// If statements may be in a block
					// to make else work properly.
				default:
					switch t.Parent().(type) {
					case *Event:
					case *Function:
					// case *Block:
					default:
						if Replace(t, t.Statements[0]) {
							reparent(t.Parent())
							changed = true
						}
					}
				}
			}
		case *Call:
			for i, p := range t.Parameters {
				for {
					switch t := p.(type) {
					case *CompoundExpression:
						// Turn a (expr) parameter into just the expr.
						if t.Expr != nil {
							changed = true
							p = t.Expr
							reparent(t.Parent())
							continue
						}
					case *LValue:
						if t.Expr != nil {
							changed = true
							p = t.Expr
							reparent(t.Parent())
							continue
						}
					}
					break
				}
				t.Parameters[i] = p
			}
			// llGetListLength(array) -> (array != [])
			if t.Name == "llGetListLength" && len(t.Parameters) == 1 {
				Replace(t, makeSafe(&Binop{
					parent: t.parent,
					yy:     t.yy,
					Left:   t.Parameters[0],
					Right: &List{
						parent: t.parent,
						yy:     t.yy,
					},
					Op: NEQ,
				}))
				s.changed = true
				return true
			}
			if t.Name == "llLinksetDataWrite" && len(t.Parameters) == 2 {
				if str, ok := t.Parameters[1].(*StringConstant); ok && str.Val == "" {
					t.Name = "llLinksetDataDelete"
					t.Parameters = t.Parameters[:1]
					s.changed = true
				}
			}
			if t.Name == "llLinksetDataWriteProtected" && len(t.Parameters) == 3 {
				if str, ok := t.Parameters[1].(*StringConstant); ok && str.Val == "" {
					t.Name = "llLinksetDataDeleteProtected"
					t.Parameters[1] = t.Parameters[2]
					t.Parameters = t.Parameters[:2]
					s.changed = true
				}
			}
		}
		return true
	})

	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *ExprList:
			if len(t.Exprs) == 1 {
				if Replace(t, t.Exprs[0]) {
					changed = true
					reparent(t.Parent())
				}

			}
		case *If:
			switch e := t.Expr.(type) {
			case *CompoundExpression:
				t.Expr = e.Expr
				changed = true
				reparent(t)
			case *LValue:
				if e.Expr != nil {
					if Replace(t.Expr, e.Expr) {
						changed = true
						reparent(t)
					}
				}
			}
			if isTrue(t.Expr) {
				t.Else = nil // The else will never be called.
				if hasSideEffect(t.Expr) {
					if Replace(t, &Block{
						yy: t.yy,
						Statements: []Statement{
							&AStatement{yy: t.yy, Node: t.Expr},
							t.Body.(Statement),
						},
					}) {
						changed = true
						reparent(t.Parent())
					}
				} else {
					if Replace(t, t.Body) {
						changed = true
						reparent(t.Parent())
					}
				}
				break
			}
			if isFalse(t.Expr) {
				switch {
				case t.Else != nil && hasSideEffect(t.Expr):
					if Replace(t, &Block{
						yy: t.yy,
						Statements: []Statement{
							&AStatement{yy: t.yy, Node: t.Expr},
							t.Else.(Statement),
						},
					}) {
						changed = true
						reparent(t.Parent())
					}
				case t.Else != nil:
					if Replace(t, t.Else) {
						changed = true
						reparent(t.Parent())
					}
				case hasSideEffect(t.Expr):
					Replace(t, &AStatement{yy: t.yy, Node: t.Expr})
					changed = true
					reparent(t.Parent())
				default:
					Replace(t, &EmptyStatement{yy: t.yy})
					changed = true
					reparent(t.Parent())
				}
				break
			}
			// If no aspect of the if statement has a side effect
			// then we can just remove it.
			if !hasSideEffect(t.Else) && !hasSideEffect(t.Body) {
				Replace(t, &AStatement{yy: t.yy, Node: t.Expr})
			}
		case *While:
			if isFalse(t.Expr) {
				if hasSideEffect(t.Expr) {
					Replace(t, &AStatement{yy: t.yy, Node: t.Expr})
				} else {
					Replace(t, &EmptyStatement{yy: t.yy})
				}
				changed = true
				reparent(t.Parent())
			}
		case *Typecast:
			if e := constTypecast(t); e != nil {
				if t.Type != FLOAT || e.GetType() != INTEGER {
					Replace(t, e)
					changed = true
				}
				break
			}
			if t.Type == t.Value.GetType() {
				Replace(t, t.Value)
				changed = true
				break
			}
		case *FloatConstant:
			// Normally we replace whole value floats with
			// integers as that is more efficient, however,
			// that does not work right in lists as those
			// will end up as ints and not floats in the list.
			if _, ok := t.Parent().(*List); ok {
				break
			}
			// _ListIndex places its parameter in a list.
			if p, ok := t.Parent().(*Call); ok && p.Name == "_ListIndex" {
				break
			}
			// A float directly inside (string)(...) must keep its float
			// type so that constTypecast produces "N.NNNNNN" rather than "N".
			if tc, ok := t.Parent().(*Typecast); ok && tc.Type == STRING {
				break
			}
			n := int32(t.Val)
			if float64(n) == t.Val {
				changed = true
				if _, ok := t.Parent().(*List); !ok {
					Replace(t, &IntConstant{Val: n})
					break
				}
				ic := &IntConstant{Val: n}
				Inherit(t, ic)
				Replace(t, &Typecast{
					yy:    t.yy,
					Type:  FLOAT,
					Value: ic,
				})
			}
		case *Binop:
			if e := constEval(t); e != nil && e != Expression(t) {
				if isConstant(e) {
					Replace(t, e)
					s.changed = true
					return true
				}
			}
			if isConstant(t.Right) && isConstant(t.Left) {
				e := doBinop(t.yy, t.Op, t.Left, t.Right)
				if isConstant(e) {
					Replace(t, e)
					return true
				}
			}
			switch t.Op {
			case '=':
				lr, rok := t.Right.(*LValue)
				ll, lok := t.Left.(*LValue)
				if rok && lok && lr.Name == ll.Name {
					Replace(t, t.Left)
					s.changed = true
				}
				return true
			case EQ:
				lr, rok := t.Right.(*LValue)
				ll, lok := t.Left.(*LValue)
				if rok && lok && lr.Name == ll.Name {
					Replace(t, &IntConstant{parent: lr.parent, yy: lr.yy, Val: 1})
					s.changed = true
					return true
				}
				if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
					// llStringLength(s) == 0  ->  s == ""
					if c, ok := t.Left.(*Call); ok && c.Name == "llStringLength" && len(c.Parameters) == 1 {
						Replace(t, &Binop{yy: t.yy, Op: EQ, Left: c.Parameters[0], Right: &StringConstant{yy: t.yy, Val: ""}})
						changed = true
						return true
					}
					// n == 0  ->  !n  (integer operand)
					if t.Left.GetType() == INTEGER {
						Replace(t, &Prefix{yy: t.yy, Op: '!', Right: t.Left})
						changed = true
						return true
					}
				}
				return true
			case NEQ:
				lr, rok := t.Right.(*LValue)
				ll, lok := t.Left.(*LValue)
				if rok && lok && lr.Name == ll.Name {
					Replace(t, &IntConstant{parent: lr.parent, yy: lr.yy, Val: 0})
					s.changed = true
					return true
				}
				if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
					// llStringLength(s) != 0  ->  s != ""
					if c, ok := t.Left.(*Call); ok && c.Name == "llStringLength" && len(c.Parameters) == 1 {
						Replace(t, &Binop{yy: t.yy, Op: NEQ, Left: c.Parameters[0], Right: &StringConstant{yy: t.yy, Val: ""}})
						changed = true
						return true
					}
					// n != 0  ->  n  (only safe in boolean context)
					if t.Left.GetType() == INTEGER && isBoolContext(t) {
						Replace(t, t.Left)
						changed = true
						return true
					}
				}
				return true
			case '>':
				// llStringLength(s) > 0  ->  s != ""
				if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
					if c, ok := t.Left.(*Call); ok && c.Name == "llStringLength" && len(c.Parameters) == 1 {
						Replace(t, &Binop{yy: t.yy, Op: NEQ, Left: c.Parameters[0], Right: &StringConstant{yy: t.yy, Val: ""}})
						changed = true
						return true
					}
				}
			case '*':
				if right, ok := t.Right.(NumericConstant); ok {
					switch v := right.(type) {
					case *IntConstant:
						switch v.Val {
						case 0:
							if !hasSideEffect(t.Left) {
								Replace(t, t.Right)
								s.changed = true
							}
						case 1:
							Replace(t, t.Left)
							s.changed = true
						}
					case *FloatConstant:
						if v.Val == 1 {
							Replace(t, t.Left)
							s.changed = true
						}
					}
				} else if left, ok := t.Left.(NumericConstant); ok {
					switch v := left.(type) {
					case *IntConstant:
						switch v.Val {
						case 0:
							if !hasSideEffect(t.Right) {
								Replace(t, t.Left)
								s.changed = true
							}
						case 1:
							Replace(t, t.Right)
							s.changed = true
						}
					case *FloatConstant:
						if v.Val == 1 {
							Replace(t, t.Left)
							s.changed = true
						}
					}
				}
			case '/':
				if right, ok := t.Right.(NumericConstant); ok {
					switch t.Left.GetType() {
					case FLOAT, VECTOR:
						// Invert division by a constant into
						// a multiplication.
						v := *right.Float()
						if v.Val == 0 {
							t.yy.Errorf("divide by 0")
							return true
						}
						if v.Val == 1 {
							Replace(t, t.Left)
							s.changed = true
							return true
						}
						v.Val = 1 / v.Val
						t.Op = '*'
						t.Right = &v
						s.changed = true
					case INTEGER:
						i, ok := right.(*IntConstant)
						if !ok {
							return true
						}
						if i.Val == 0 {
							t.yy.Errorf("divide by 0")
							return true
						}
						if i.Val == 1 {
							s.changed = true
							Replace(t, t.Left)
						}
						// convert interger power of 2 divides into
						// a right shift
						if (i.Val & (i.Val - 1)) != 0 {
							return true
						}
						pi := *i
						pi.Val = int32(bits.TrailingZeros32(uint32(i.Val)))
						t.Right = &pi
						t.Op = SHIFT_RIGHT
						if p, ok := t.Parent().(*Binop); ok {
							switch p.Op {
							case '+', '-', '*', '/', '%':
								Replace(t, &CompoundExpression{Expr: t})
							}
						}
						s.changed = true
					}
				} else if left, ok := t.Left.(NumericConstant); ok {
					if hasSideEffect(t.Right) {
						return true
					}
					if left.Float().Val == 0 {
						Replace(t, t.Left)
					}
				}
			}
		}
		return true
	})
	s.Sweep()
}

func trimBinop(b *Binop) (Expression, bool) {
	if !hasSideEffect(b) {
		return &IntConstant{yy: b.yy, Val: 0}, true
	}
	switch b.Op {
	case BOOLEAN_AND:
	case BOOLEAN_OR:
	default:
		return b, false
	}
	var changed bool
	if bb, ok := b.Right.(*Binop); ok {
		b.Right, ok = trimBinop(bb)
		changed = changed || ok
	}
	if bb, ok := b.Left.(*Binop); ok {
		b.Left, ok = trimBinop(bb)
		changed = changed || ok
	}
	if !hasSideEffect(b.Right) {
		return b.Left, true
	}
	if !hasSideEffect(b.Left) {
		return b.Right, true
	}
	return b, changed
}
