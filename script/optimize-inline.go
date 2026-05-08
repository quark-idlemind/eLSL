package script

import (
	"fmt"
	"math"
	"math/big"
	"strings"
)

var varIndex = 0

func nextVar() string {
	varIndex++
	return fmt.Sprintf("__v_%05d", varIndex)
}

func ResetVars() {
	varIndex = 0
}

// getConstFloat extracts a float64 from an integer or float constant expression.
func getConstFloat(e Expression) (float64, bool) {
	c := constEval(e)
	if c == nil {
		return 0, false
	}
	switch t := c.(type) {
	case *FloatConstant:
		return t.Val, true
	case *IntConstant:
		return float64(t.Val), true
	}
	return 0, false
}

// getConstString extracts a string from a string constant expression.
func getConstString(e Expression) (string, bool) {
	c := constEval(e)
	if c == nil {
		return "", false
	}
	s, ok := c.(*StringConstant)
	if !ok {
		return "", false
	}
	return s.Val, true
}

func mkFloat(call *Call, val float64) *FloatConstant {
	return &FloatConstant{parent: call.parent, yy: call.yy, Val: val}
}

func mkInt(call *Call, val int32) *IntConstant {
	return &IntConstant{parent: call.parent, yy: call.yy, Val: val}
}

func mkString(call *Call, val string) *StringConstant {
	return &StringConstant{parent: call.parent, yy: call.yy, Val: val}
}

func (s *Script) OptimizeCalls() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	s.reparentIfNeeded()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		call, ok := n.(*Call)
		if !ok || len(call.Parameters) == 0 {
			return true
		}
		switch call.Name {
		case "llGetSubString", "llList2List":
			// Replace "llGetSubstring(s, 0, -1)" with "s"
			// Replace "llList2List(a, 0, -1)" with "a"
			if len(call.Parameters) != 3 {
				break
			}
			var stop int
			start, ok := getIntConstant(call.Parameters[1])
			if ok {
				stop, _ = getIntConstant(call.Parameters[2])
			}
			if start != 0 || stop != -1 {
				break
			}
			Replace(n, call.Parameters[0])
			changed = true
		case "llStringLength":
			if len(call.Parameters) != 1 {
				break
			}
			s, ok := getConstString(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkInt(call, int32(len(s))))
			changed = true

		// Math: integer -> integer
		case "llAbs":
			if len(call.Parameters) != 1 {
				break
			}
			n, ok := getIntConstant(call.Parameters[0])
			if !ok {
				break
			}
			if n < 0 {
				n = -n
			}
			Replace(call, mkInt(call, int32(n)))
			changed = true

		// Math: float -> float
		case "llFabs":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkFloat(call, math.Abs(f)))
			changed = true
		case "llSqrt":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkFloat(call, math.Sqrt(f)))
			changed = true
		case "llSin":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkFloat(call, math.Sin(f)))
			changed = true
		case "llCos":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkFloat(call, math.Cos(f)))
			changed = true
		case "llTan":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkFloat(call, math.Tan(f)))
			changed = true
		case "llAsin":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkFloat(call, math.Asin(f)))
			changed = true
		case "llLog":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkFloat(call, math.Log(f)))
			changed = true
		case "llLog10":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkFloat(call, math.Log10(f)))
			changed = true

		// Math: float -> integer
		case "llFloor":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkInt(call, int32(math.Floor(f))))
			changed = true
		case "llCeil":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkInt(call, int32(math.Ceil(f))))
			changed = true
		case "llRound":
			if len(call.Parameters) != 1 {
				break
			}
			f, ok := getConstFloat(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkInt(call, int32(math.Round(f))))
			changed = true

		// Math: two floats -> float
		case "llPow":
			if len(call.Parameters) != 2 {
				break
			}
			base, ok1 := getConstFloat(call.Parameters[0])
			exp, ok2 := getConstFloat(call.Parameters[1])
			if !ok1 || !ok2 {
				break
			}
			Replace(call, mkFloat(call, math.Pow(base, exp)))
			changed = true
		case "llAtan2":
			if len(call.Parameters) != 2 {
				break
			}
			y, ok1 := getConstFloat(call.Parameters[0])
			x, ok2 := getConstFloat(call.Parameters[1])
			if !ok1 || !ok2 {
				break
			}
			Replace(call, mkFloat(call, math.Atan2(y, x)))
			changed = true

		// Math: three integers -> integer (modular exponentiation)
		case "llModPow":
			if len(call.Parameters) != 3 {
				break
			}
			base, ok1 := getIntConstant(call.Parameters[0])
			exp, ok2 := getIntConstant(call.Parameters[1])
			mod, ok3 := getIntConstant(call.Parameters[2])
			if !ok1 || !ok2 || !ok3 || mod == 0 {
				break
			}
			b := new(big.Int).SetInt64(int64(base))
			e := new(big.Int).SetInt64(int64(exp))
			m := new(big.Int).SetInt64(int64(mod))
			result := new(big.Int).Exp(b, e, m)
			Replace(call, mkInt(call, int32(result.Int64())))
			changed = true

		// String: string -> string
		case "llToLower":
			if len(call.Parameters) != 1 {
				break
			}
			s, ok := getConstString(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkString(call, strings.ToLower(s)))
			changed = true
		case "llToUpper":
			if len(call.Parameters) != 1 {
				break
			}
			s, ok := getConstString(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkString(call, strings.ToUpper(s)))
			changed = true

		// String: insert/delete
		case "llInsertString":
			if len(call.Parameters) != 3 {
				break
			}
			dst, ok1 := getConstString(call.Parameters[0])
			pos, ok2 := getIntConstant(call.Parameters[1])
			src, ok3 := getConstString(call.Parameters[2])
			if !ok1 || !ok2 || !ok3 {
				break
			}
			if pos < 0 {
				pos = 0
			}
			if pos > len(dst) {
				pos = len(dst)
			}
			Replace(call, mkString(call, dst[:pos]+src+dst[pos:]))
			changed = true
		case "llDeleteSubString":
			if len(call.Parameters) != 3 {
				break
			}
			s, ok1 := getConstString(call.Parameters[0])
			start, ok2 := getIntConstant(call.Parameters[1])
			end, ok3 := getIntConstant(call.Parameters[2])
			if !ok1 || !ok2 || !ok3 {
				break
			}
			n := len(s)
			if start < 0 {
				start += n
			}
			if end < 0 {
				end += n
			}
			if start < 0 {
				start = 0
			}
			if end >= n {
				end = n - 1
			}
			if start > end || start >= n || end < 0 {
				break
			}
			Replace(call, mkString(call, s[:start]+s[end+1:]))
			changed = true

		// Character conversion
		case "llChar":
			if len(call.Parameters) != 1 {
				break
			}
			n, ok := getIntConstant(call.Parameters[0])
			if !ok {
				break
			}
			Replace(call, mkString(call, string(rune(n))))
			changed = true
		case "llOrd":
			if len(call.Parameters) != 2 {
				break
			}
			s, ok1 := getConstString(call.Parameters[0])
			pos, ok2 := getIntConstant(call.Parameters[1])
			if !ok1 || !ok2 {
				break
			}
			runes := []rune(s)
			if pos < 0 || pos >= len(runes) {
				Replace(call, mkInt(call, 0))
				changed = true
				break
			}
			Replace(call, mkInt(call, int32(runes[pos])))
			changed = true
		}
		return true
	})
	s.Sweep()
}

func (s *Script) FindElides() {
	defer s.TraceIn()()
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		e, ok := g.(Elider)
		if !ok || !e.IsElided() {
			continue
		}
		s.elide(g, "global varible")
	}
}

func (s *Script) Revive() {
	defer s.TraceIn()()
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *LValue:
			if t.Source != nil && t.Source.IsElided() {
				t.Source.Elide(false)
			}
		}
		return true
	})
}

func (s *Script) Inline() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok {
			return true
		}
		src := c.yy.Lookup(c.Name)
		if src == nil {
			// This is probably a call to an ll function.
			return true
		}
		if c.Source == nil {
			c.Source = src
		}
		f, ok := src.Node.(*Function)
		if !ok {
			c.yy.Errorf("%s() is not a function", c.Name)
			return true
		}
		if !f.Inlined {
			return true
		}
		if f.Body == nil {
			f.yy.Errorf("function body for %s is nil?!", c.Name)
			return true
		}

		if len(f.Parameters) != len(c.Parameters) {
			c.yy.Errorf("Call has %d parameters, %s has %d", len(c.Parameters), c.Name, len(f.Parameters))
			return true
		}

		block := f.Body.Clone().(*Block)
		reparent(block)

		params := map[*Variable]Expression{}
		for i, p := range f.Parameters {
			cp := c.Parameters[i]
			if !checkTypesInline(p.GetType(), cp.GetType()) {
				c.yy.Errorf("%s parameter %d is %v not %v", c.Name, i, p.GetType(), cp.GetType())
			}
			params[p] = cp
		}
		remap := map[*Variable]string{}
		block.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
			lval, ok := n.(*LValue)
			if !ok {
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
			_, complex := p.(*Binop)

			switch t := lval.Parent().(type) {
			case *Call:
			case *If:
			case *Binop:
				if hasSideEffect(t) && remap[v] == "" {
					remap[v] = nextVar()
				}
			default:

				if complex && remap[v] == "" {
					remap[v] = nextVar()
				}
			}
			if false {
				switch p.(type) {
				case *Binop:
					if remap[v] == "" {
						remap[v] = nextVar()
					}
				}
			}

			return true
		})
		srcs := map[*Variable]*Source{}
		for k, v := range remap {
			_ = k.Name
			_ = v
			// We need to add a variable decleration for v and
			// assign it the value of p.  Future references to k
			// should be switched to v.
			vd := &VariableDecl{
				yy:    k.YY(),
				Type:  k.GetType(),
				Name:  v,
				Value: params[k],
			}
			if vd.yy.lex == nil {
				panic("nil lex")
			}
			src := block.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)
			srcs[k] = src
			vd.Source = src
			block.Statements = append([]Statement{&AStatement{
				yy:   vd.yy,
				Node: vd,
			}}, block.Statements...)
		}
		reparent(block)

		// After cloning we need to walk down the chain and
		// replace all of our expressions.  We probably have to
		// introduce temporary variables if a value is used
		// more than once.
		block.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
			e, ok := n.(*LValue)
			if !ok {
				return true
			}
			if e.Source.Node == nil {
				// This is likely the result of an undefined varible.
				return true
			}
			switch t := e.Source.Node.(type) {
			case *Variable:
				if p := params[t]; p != nil {
					if v := remap[t]; v != "" {
						e.Expr = &LValue{
							yy:     p.YY(),
							Type:   t.Type,
							Name:   v,
							Source: srcs[t],
						}
					} else {
						e.Expr = wrapExpr(p)
					}
				}
				reparent(e)
			case *VariableDecl:
			default:
				e.yy.Errorf("parameter is of wrong type: %T", t)
			}
			return true
		})

		var label string
		parent := c.Parent()

		// If we are not returning anything then we must be
		// a statement.
		if f.Return == 0 {
			as, ok := parent.(*AStatement)
			if !ok {
				c.yy.Errorf("using void function %s() as an expression", c.Name)
				return true
			}
			if len(f.Body.Statements) == 0 {
				as.Node = nil
				return true
			}
			if Replace(as, block) {
				parent = as.Parent()
			} else {
				as.Node = block
			}

			block.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
				r, ok := n.(*Return)
				if !ok {
					return true
				}
				if len(chain) == 0 {
					r.yy.Errorf("Function has no body, just a return?")
					return true
				}
				if len(chain) > 1 {
					if label == "" {
						label = nextLabel()
						block.Statements = append(block.Statements, &Label{
							parent: r.parent,
							yy:     r.yy,
							Name:   label,
						})
					}
					if !Replace(r, &Jump{
						parent: r.parent,
						yy:     r.yy,
						Name:   label,
					}) {
						r.yy.Errorf("inline function %s() has an embedded return", c.Name)
					}
					return true
				}
				b, ok := chain[0].(*Block)
				if !ok {
					r.yy.Errorf("inline function %s() has a return @ %d %v", c.Name, len(chain), chain[0])
					return true
				}
				if b.Statements[len(b.Statements)-1] != r {
					r.yy.Errorf("return not at end of inline function %s()", c.Name)
					return true
				}
				if r.Expr == nil {
					b.Statements = b.Statements[:len(b.Statements)-1]
					return true
				}
				b.Statements[len(b.Statements)-1] = &AStatement{yy: n.YY(), Node: r.Expr}
				return true
			})
			return true
		}
		if len(block.Statements) != 1 {
			block.yy.Errorf("inline function %s() must be a single return statement", c.Name)
			return true
		}
		r, ok := block.Statements[0].(*Return)
		if !ok {
			block.yy.Errorf("inline function %s() must be a single return statement", c.Name)
			return true
		}
		switch t := parent.(type) {
		case *CompoundExpression:
			// Just replace the *Call in the compound statement to
			// our clone.
			t.Expr = r.Expr
		case *VariableDecl:
			t.Value = r.Expr
		case *Binop:
			switch n {
			case t.Right:
				t.Right = wrapExpr(r.Expr)
			case t.Left:
				t.Left = wrapExpr(r.Expr)
			default:
				t.yy.Errorf("could not find us in the binop")
			}
		case *AStatement:
			t.Node = r.Expr
		case *Call:
			for i, p := range t.Parameters {
				if p == n {
					t.Parameters[i] = r.Expr
					return true
				}
			}
			t.yy.Errorf("Could not find us in the parameters")
		case *If:
			t.Expr = r.Expr
		case *Return:
			t.Expr = r.Expr
		case *Prefix:
			t.Right = &CompoundExpression{
				yy:   r.yy,
				Expr: r.Expr,
			}
		case *Typecast:
			t.Value = r.Expr
		default:
			c.yy.Errorf("call to function %s() must be enclosed in ()'s (%T)", c.Name, parent)
		}
		return true
	})
}
