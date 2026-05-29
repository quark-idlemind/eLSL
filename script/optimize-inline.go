package script

import (
	"fmt"
	"strings"
)

// decodeLSLString turns the raw text of a string literal (which the parser
// keeps verbatim for re-emission) into its runtime value, applying LSL's escape
// rules: \n -> newline, \t -> FOUR SPACES (an LSL quirk), and every other
// \<c> -> <c> (the backslash is dropped), so \" -> " and \\ -> \.  This must
// match the simulator's decoder so folded results equal runtime results.
func decodeLSLString(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteString("    ")
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// encodeLSLString is the inverse used when a fold produces a new string literal:
// it escapes the characters that must not appear raw in source ("\\, \n, \r).
// Other characters (including spaces produced by a decoded \t) stay literal.
func encodeLSLString(s string) string {
	if !strings.ContainsAny(s, "\"\\\n\r") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		case '\n':
			b.WriteString("\\n")
		case '\r':
			b.WriteString("\\r")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func (x *yyLex) nextVar() string {
	x.varIndex++
	return fmt.Sprintf("__v_%05d", x.varIndex)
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
	// Callers compute on the string's VALUE (length, case, substrings), so
	// hand back the decoded form, not the raw escaped source text.
	return decodeLSLString(s.Val), true
}

func mkFloat(call *Call, val float64) *FloatConstant {
	return &FloatConstant{parent: call.parent, yy: call.yy, Val: val}
}

func mkFloat32(call *Call, val float32) *FloatConstant {
	return &FloatConstant{parent: call.parent, yy: call.yy, Val: float64(val)}
}

func mkInt(call *Call, val int32) *IntConstant {
	return &IntConstant{parent: call.parent, yy: call.yy, Val: val}
}

func mkString(call *Call, val string) *StringConstant {
	// val is a real string value; re-escape it so the stored literal re-emits
	// (and re-decodes) correctly.
	return &StringConstant{parent: call.parent, yy: call.yy, Val: encodeLSLString(val)}
}

func mkVector(call *Call, x, y, z float32) *Vector {
	return &Vector{
		parent: call.parent,
		yy:     call.yy,
		X:      mkFloat32(call, x),
		Y:      mkFloat32(call, y),
		Z:      mkFloat32(call, z),
	}
}

func mkQuaternion(call *Call, x, y, z, s float32) *Quaternion {
	return &Quaternion{
		parent: call.parent,
		yy:     call.yy,
		X:      mkFloat32(call, x),
		Y:      mkFloat32(call, y),
		Z:      mkFloat32(call, z),
		S:      mkFloat32(call, s),
	}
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
		// Any parameter whose argument has side effects must be bound to a
		// temp variable so the argument is evaluated exactly once.  Without
		// this:
		//   - If the parameter is used multiple times in the body, the
		//     argument's side effect runs multiple times (e.g. `twice(bump())`
		//     where twice returns `x + x` would call bump() twice).
		//   - If the parameter is unused, the side effect is dropped
		//     entirely.
		// For void inline functions the downstream VariableDecl initialization
		// in the block preserves the call.  For value-returning inlines the
		// body must remain a single return statement, so we can't insert temps
		// there — skip the inline and let the regular call mechanism run.
		if f.Return == 0 {
			for v, p := range params {
				if hasSideEffect(p) {
					remap[v] = c.yy.lex.nextVar()
				}
			}
		} else {
			for _, p := range params {
				if hasSideEffect(p) {
					return true
				}
			}
		}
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
					remap[v] = c.yy.lex.nextVar()
				}
			default:

				if complex && remap[v] == "" {
					remap[v] = c.yy.lex.nextVar()
				}
			}
			if false {
				switch p.(type) {
				case *Binop:
					if remap[v] == "" {
						remap[v] = c.yy.lex.nextVar()
					}
				}
			}

			return true
		})
		srcs := map[*Variable]*Source{}
		for k, v := range remap {
			_ = k.Name
			_ = v
			// We need to add a variable declaration for v and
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
			// Use block.Statements rather than f.Body.Statements: even when
			// the original function body is empty, the parameter-temp pass
			// above may have prepended VariableDecl statements that hold
			// side-effectful argument expressions.  Dropping the call would
			// lose those side effects.
			if len(block.Statements) == 0 {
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
						label = r.yy.lex.nextLabel()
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
