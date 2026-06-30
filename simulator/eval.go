package simulator

import (
	"fmt"
	"strings"

	"github.com/quark-idlemind/elsl/script"
)

// decodeLSLString turns the raw text of a string literal (which lslparse keeps
// verbatim for re-emission) into its runtime value by applying LSL's escape
// rules: \n -> newline, \t -> FOUR SPACES (an LSL quirk), and every other
// \<c> -> <c> (the backslash is dropped), so \" -> " and \\ -> \.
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

// eval evaluates an expression and returns its value.
func (s *Sim) eval(expr script.Expression, env *Env) Value {
	if expr == nil {
		return Value{}
	}
	switch n := expr.(type) {
	case *script.IntConstant:
		return IntVal(n.Val)

	case *script.FloatConstant:
		return FloatVal(n.Val)

	case *script.StringConstant:
		return StringVal(decodeLSLString(n.Val))

	case *script.StringLiteral:
		return StringVal(decodeLSLString(n.Val))

	case *script.LValue:
		if n.Expr != nil {
			return s.eval(n.Expr, env)
		}
		v, ok := env.Get(n.Name)
		if !ok {
			// Could be a builtin constant not yet defined -- return zero
			return ZeroValue(n.Type)
		}
		return v

	case *script.Vector:
		x := s.eval(n.X, env).ToFloat().fval
		y := s.eval(n.Y, env).ToFloat().fval
		z := s.eval(n.Z, env).ToFloat().fval
		return VectorVal(x, y, z)

	case *script.Quaternion:
		x := s.eval(n.X, env).ToFloat().fval
		y := s.eval(n.Y, env).ToFloat().fval
		z := s.eval(n.Z, env).ToFloat().fval
		sv := s.eval(n.S, env).ToFloat().fval
		return RotationVal(x, y, z, sv)

	case *script.List:
		vals := make([]Value, len(n.Exprs))
		for i, e := range n.Exprs {
			vals[i] = s.eval(e, env)
		}
		return ListVal(vals)

	case *script.CompoundExpression:
		return s.eval(n.Expr, env)

	case *script.ExprList:
		var v Value
		for _, e := range n.Exprs {
			v = s.eval(e, env)
		}
		return v

	case *script.Typecast:
		v := s.eval(n.Value, env)
		return v.Cast(n.Type)

	case *script.Prefix:
		return s.evalPrefix(n, env)

	case *script.Postfix:
		return s.evalPostfix(n, env)

	case *script.Binop:
		return s.evalBinop(n, env)

	case *script.Call:
		return s.evalCall(n, env)

	case *script.Slice:
		// Slice nodes should have been expanded by the optimizer into
		// ll* calls; handle defensively.
		panic(fmt.Sprintf("unexpected Slice node in eval: %v", n))

	default:
		panic(fmt.Sprintf("eval: unhandled expression type %T: %v", expr, expr))
	}
}

func (s *Sim) evalPrefix(n *script.Prefix, env *Env) Value {
	switch n.Op {
	case '-':
		v := s.eval(n.Right, env)
		switch v.kind {
		case KInt:
			return IntVal(-v.ival)
		case KFloat:
			return FloatVal(-v.fval)
		case KVector:
			return VectorVal(-v.vval[0], -v.vval[1], -v.vval[2])
		case KRotation:
			return RotationVal(-v.rval[0], -v.rval[1], -v.rval[2], -v.rval[3])
		}
		return v
	case '!':
		v := s.eval(n.Right, env)
		if v.IsTrue() {
			return IntVal(0)
		}
		return IntVal(1)
	case '~':
		v := s.eval(n.Right, env)
		return IntVal(^v.ToInt().ival)
	case script.INC_OP:
		return s.modifyLValue(n.Right, env, func(v Value) Value {
			if v.kind == KFloat {
				return FloatVal(v.fval + 1)
			}
			return IntVal(v.ival + 1)
		})
	case script.DEC_OP:
		return s.modifyLValue(n.Right, env, func(v Value) Value {
			if v.kind == KFloat {
				return FloatVal(v.fval - 1)
			}
			return IntVal(v.ival - 1)
		})
	}
	panic(fmt.Sprintf("evalPrefix: unhandled op %v", n.Op))
}

func (s *Sim) evalPostfix(n *script.Postfix, env *Env) Value {
	old := s.eval(n.Left, env)
	switch n.Op {
	case script.INC_OP:
		s.modifyLValue(n.Left, env, func(v Value) Value {
			if v.kind == KFloat {
				return FloatVal(v.fval + 1)
			}
			return IntVal(v.ival + 1)
		})
	case script.DEC_OP:
		s.modifyLValue(n.Left, env, func(v Value) Value {
			if v.kind == KFloat {
				return FloatVal(v.fval - 1)
			}
			return IntVal(v.ival - 1)
		})
	}
	return old // postfix returns the old value
}

// modifyLValue applies fn to the current value of an lvalue, stores the result, and returns it.
func (s *Sim) modifyLValue(lhs script.Expression, env *Env, fn func(Value) Value) Value {
	switch l := lhs.(type) {
	case *script.LValue:
		if l.Expr != nil {
			// Inliner substitution overlays an Expr on the original LValue.
			return s.modifyLValue(l.Expr, env, fn)
		}
		ptr := env.GetPtr(l.Name)
		if ptr == nil {
			panic(fmt.Sprintf("undefined variable: %s", l.Name))
		}
		nv := fn(*ptr)
		*ptr = nv
		return nv
	case *script.Binop:
		if l.Op == '.' {
			varName := lvalueName(l.Left)
			field := lvalueName(l.Right)
			ptr := env.GetPtr(varName)
			if ptr == nil {
				panic(fmt.Sprintf("undefined variable: %s", varName))
			}
			cur := ptr.GetField(field)
			nv := fn(cur)
			*ptr = ptr.WithField(field, nv)
			return nv
		}
	}
	panic(fmt.Sprintf("modifyLValue: unhandled lvalue type %T", lhs))
}

// lvalueName extracts the variable name from an LValue, following the Expr
// indirection that the inline-substitution pass uses to overlay parameter
// references with their argument expressions.
func lvalueName(expr script.Expression) string {
	if lv, ok := expr.(*script.LValue); ok {
		if lv.Expr != nil {
			return lvalueName(lv.Expr)
		}
		return lv.Name
	}
	panic(fmt.Sprintf("expected LValue, got %T", expr))
}

func (s *Sim) evalBinop(n *script.Binop, env *Env) Value {
	// Handle assignment operators first (don't pre-evaluate left)
	switch n.Op {
	case '=':
		rval := s.eval(n.Right, env)
		s.assignTo(n.Left, rval, env)
		return rval

	case script.ADD_ASSIGN, script.SUB_ASSIGN, script.MUL_ASSIGN,
		script.DIV_ASSIGN, script.MOD_ASSIGN, script.OR_ASSIGN,
		script.AND_ASSIGN, script.XOR_ASSIGN,
		script.LSHIFT_ASSIGN, script.RSHIFT_ASSIGN:
		rval := s.eval(n.Right, env)
		cur := s.evalLValue(n.Left, env)
		result := applyArith(compoundOp(n.Op), cur, rval)
		s.assignTo(n.Left, result, env)
		return result

	case '.':
		// field access: v.x
		lv := s.eval(n.Left, env)
		field := lvalueName(n.Right)
		return lv.GetField(field)
	}

	// Normal binary operator.  SL/Mono evaluates a binary expression's RIGHT
	// operand before its LEFT operand (verified in-world: mark(1) + mark(2)
	// traces "21").  This applies to all non-assignment operators, including
	// && and || -- LSL does not short-circuit, so both sides are always
	// evaluated, right side first.  Only the evaluation order changes here;
	// applyArith still receives the operands in (left, right) position so
	// non-commutative results (-, /, %, shifts, comparisons) are unchanged.
	rv := s.eval(n.Right, env)
	lv := s.eval(n.Left, env)
	return applyArith(n.Op, lv, rv)
}

// evalLValue reads the current value of an lvalue expression without modifying it.
func (s *Sim) evalLValue(lhs script.Expression, env *Env) Value {
	switch l := lhs.(type) {
	case *script.LValue:
		return env.MustGet(l.Name)
	case *script.Binop:
		if l.Op == '.' {
			v := s.eval(l.Left, env)
			return v.GetField(lvalueName(l.Right))
		}
	}
	return s.eval(lhs, env)
}

// assignTo stores val into the lvalue.
func (s *Sim) assignTo(lhs script.Expression, val Value, env *Env) {
	switch l := lhs.(type) {
	case *script.LValue:
		if l.Expr != nil {
			// Inliner substitution overlays an Expr on the original LValue.
			// Follow the chain to reach the actual variable.
			s.assignTo(l.Expr, val, env)
			return
		}
		ptr := env.GetPtr(l.Name)
		if ptr == nil {
			panic(fmt.Sprintf("undefined variable: %s", l.Name))
		}
		// Storing into a typed slot promotes int -> float (e.g. float d; d = 5;).
		*ptr = coerce(val, ptr.kind)
	case *script.Binop:
		if l.Op == '.' {
			varName := lvalueName(l.Left)
			field := lvalueName(l.Right)
			ptr := env.GetPtr(varName)
			if ptr == nil {
				panic(fmt.Sprintf("undefined variable: %s", varName))
			}
			*ptr = ptr.WithField(field, val)
			return
		}
		panic(fmt.Sprintf("assignTo: unhandled Binop op %v", l.Op))
	default:
		panic(fmt.Sprintf("assignTo: unhandled lvalue type %T", lhs))
	}
}

// compoundOp converts a compound assignment operator to the underlying arithmetic op.
func compoundOp(op script.KeyWord) script.KeyWord {
	switch op {
	case script.ADD_ASSIGN:
		return '+'
	case script.SUB_ASSIGN:
		return '-'
	case script.MUL_ASSIGN:
		return '*'
	case script.DIV_ASSIGN:
		return '/'
	case script.MOD_ASSIGN:
		return '%'
	case script.OR_ASSIGN:
		return '|'
	case script.AND_ASSIGN:
		return '&'
	case script.XOR_ASSIGN:
		return '^'
	case script.LSHIFT_ASSIGN:
		return script.SHIFT_LEFT
	case script.RSHIFT_ASSIGN:
		return script.SHIFT_RIGHT
	}
	return op
}

// applyArith applies a binary arithmetic/logical operator to two values.
func applyArith(op script.KeyWord, lv, rv Value) Value {
	switch op {
	case script.NEQ:
		// The optimizer rewrites llGetListLength(x) -> (x != []).
		// Detect the pattern and return the actual length.
		if lv.kind == KList && rv.kind == KList && len(rv.lval) == 0 {
			return IntVal(int32(len(lv.lval)))
		}
		return boolVal(!valEqual(lv, rv))
	case script.EQ:
		return boolVal(valEqual(lv, rv))
	case script.BOOLEAN_AND:
		return boolVal(lv.IsTrue() && rv.IsTrue())
	case script.BOOLEAN_OR:
		return boolVal(lv.IsTrue() || rv.IsTrue())
	}

	// Non-list + list: prepend lv to the list (LSL: x + [a,b] = [x,a,b]).
	// A list-left operand (list + list, list + elem) is concatenation and
	// must fall through to listOp; only a genuine NON-list left lands here.
	if op == '+' && lv.kind != KList && rv.kind == KList {
		result := make([]Value, 0, 1+len(rv.lval))
		result = append(result, lv)
		result = append(result, rv.lval...)
		return ListVal(result)
	}

	// Numeric / aggregate ops depend on type combination
	switch lv.kind {
	case KInt:
		switch rv.kind {
		case KInt:
			return intIntOp(op, lv.ival, rv.ival)
		case KFloat:
			return floatFloatOp(op, float64(lv.ival), rv.fval)
		}
	case KFloat:
		switch rv.kind {
		case KInt:
			return floatFloatOp(op, lv.fval, float64(rv.ival))
		case KFloat:
			return floatFloatOp(op, lv.fval, rv.fval)
		}
	case KString:
		switch rv.kind {
		case KString, KKey:
			return stringStringOp(op, lv.sval, rv.sval)
		}
	case KKey:
		switch rv.kind {
		case KString, KKey:
			return stringStringOp(op, lv.sval, rv.sval)
		}
	case KList:
		return listOp(op, lv, rv)
	case KVector:
		return vectorOp(op, lv, rv)
	case KRotation:
		return rotationOp(op, lv, rv)
	}
	panic(fmt.Sprintf("applyArith: unhandled op %v on %v, %v", op, lv.kind, rv.kind))
}

func boolVal(b bool) Value {
	if b {
		return IntVal(1)
	}
	return IntVal(0)
}

func valEqual(a, b Value) bool {
	if a.kind != b.kind {
		// int/float comparison
		if (a.kind == KInt || a.kind == KFloat) && (b.kind == KInt || b.kind == KFloat) {
			return a.ToFloat().fval == b.ToFloat().fval
		}
		if (a.kind == KString || a.kind == KKey) && (b.kind == KString || b.kind == KKey) {
			return a.sval == b.sval
		}
		return false
	}
	switch a.kind {
	case KInt:
		return a.ival == b.ival
	case KFloat:
		return a.fval == b.fval
	case KString, KKey:
		return a.sval == b.sval
	case KList:
		return len(a.lval) == len(b.lval) // LSL list == compares lengths
	case KVector:
		return a.vval == b.vval
	case KRotation:
		return a.rval == b.rval
	}
	return false
}

func intIntOp(op script.KeyWord, a, b int32) Value {
	switch op {
	case '+':
		return IntVal(a + b)
	case '-':
		return IntVal(a - b)
	case '*':
		return IntVal(a * b)
	case '/':
		if b == 0 {
			panic("integer divide by zero")
		}
		return IntVal(a / b)
	case '%':
		if b == 0 {
			panic("integer modulo by zero")
		}
		return IntVal(a % b)
	case '|':
		return IntVal(a | b)
	case '&':
		return IntVal(a & b)
	case '^':
		return IntVal(a ^ b)
	case script.SHIFT_LEFT:
		// Mono masks shift counts to 5 bits: 1 << 33 == 1 << 1 == 2,
		// 1 << -1 == 1 << 31 == -2147483648.
		return IntVal(a << (uint32(b) & 31))
	case script.SHIFT_RIGHT:
		return IntVal(a >> (uint32(b) & 31))
	case '<':
		return boolVal(a < b)
	case '>':
		return boolVal(a > b)
	case script.LEQ:
		return boolVal(a <= b)
	case script.GEQ:
		return boolVal(a >= b)
	}
	panic(fmt.Sprintf("intIntOp: unhandled op %v", op))
}

func floatFloatOp(op script.KeyWord, a, b float64) Value {
	// LSL floats are single precision.  Round the operands to float32 and let
	// Go evaluate in float32 so each operation rounds once, to nearest float32,
	// exactly as SL's Mono runtime does.  This matters most for '/' (a float64
	// divide rounded afterwards can double-round) and for an int operand wider
	// than 24 bits, which SL converts to float32 before the operation.
	x, y := float32(a), float32(b)
	switch op {
	case '+':
		return FloatVal(float64(x + y))
	case '-':
		return FloatVal(float64(x - y))
	case '*':
		return FloatVal(float64(x * y))
	case '/':
		// SL raises a runtime Math Error when a float division's divisor is
		// zero OR the result is NaN (0/0, inf/inf, or a NaN operand). A result
		// of Infinity is fine (inf/2.0, 2.0/1e-40). (D24, in-world Round 133.)
		if y == 0 {
			panic(fmt.Sprintf("Math Error"))
		}
		z := x / y
		if z != z { // NaN
			panic(fmt.Sprintf("Math Error"))
		}
		return FloatVal(float64(z))
	case '%':
		return FloatVal(float64(int32(x) % int32(y)))
	case '<':
		return boolVal(x < y)
	case '>':
		return boolVal(x > y)
	case script.LEQ:
		return boolVal(x <= y)
	case script.GEQ:
		return boolVal(x >= y)
	}
	panic(fmt.Sprintf("floatFloatOp: unhandled op %v", op))
}

func stringStringOp(op script.KeyWord, a, b string) Value {
	switch op {
	case '+':
		return StringVal(a + b)
	case '<':
		return boolVal(a < b)
	case '>':
		return boolVal(a > b)
	case script.LEQ:
		return boolVal(a <= b)
	case script.GEQ:
		return boolVal(a >= b)
	}
	panic(fmt.Sprintf("stringStringOp: unhandled op %v", op))
}

func listOp(op script.KeyWord, lv, rv Value) Value {
	switch op {
	case '+':
		var result []Value
		result = append(result, lv.lval...)
		if rv.kind == KList {
			result = append(result, rv.lval...)
		} else {
			result = append(result, rv)
		}
		return ListVal(result)
	case '-':
		// list subtraction: remove occurrences of rv from lv
		return lv
	case script.EQ:
		// The optimizer rewrites llGetListLength(x) -> (x != []).
		// Comparing against an empty list returns the length-as-boolean (0 = empty).
		if len(rv.lval) == 0 {
			return boolVal(len(lv.lval) == 0)
		}
		return boolVal(len(lv.lval) == len(rv.lval))
	case script.NEQ:
		// The optimizer rewrites llGetListLength(x) -> (x != []).
		// Return the actual length so integer arithmetic works correctly.
		if len(rv.lval) == 0 {
			return IntVal(int32(len(lv.lval)))
		}
		return boolVal(len(lv.lval) != len(rv.lval))
	}
	panic(fmt.Sprintf("listOp: unhandled op %v", op))
}

func vectorOp(op script.KeyWord, lv, rv Value) Value {
	// All vector arithmetic is single precision in SL.  Work in float32 so each
	// component multiply/divide/sum rounds once to float32 (the VectorVal /
	// FloatVal constructors also round, but computing in float32 first avoids
	// double-rounding and matches SL's per-operation rounding for division and
	// the multi-term dot/cross products).
	a := [3]float32{float32(lv.vval[0]), float32(lv.vval[1]), float32(lv.vval[2])}
	switch op {
	case '+':
		if rv.kind == KVector {
			b := [3]float32{float32(rv.vval[0]), float32(rv.vval[1]), float32(rv.vval[2])}
			return VectorVal(float64(a[0]+b[0]), float64(a[1]+b[1]), float64(a[2]+b[2]))
		}
	case '-':
		if rv.kind == KVector {
			b := [3]float32{float32(rv.vval[0]), float32(rv.vval[1]), float32(rv.vval[2])}
			return VectorVal(float64(a[0]-b[0]), float64(a[1]-b[1]), float64(a[2]-b[2]))
		}
	case '*':
		switch rv.kind {
		case KFloat:
			f := float32(rv.fval)
			return VectorVal(float64(a[0]*f), float64(a[1]*f), float64(a[2]*f))
		case KInt:
			f := float32(rv.ival)
			return VectorVal(float64(a[0]*f), float64(a[1]*f), float64(a[2]*f))
		case KVector:
			// dot product
			b := [3]float32{float32(rv.vval[0]), float32(rv.vval[1]), float32(rv.vval[2])}
			return FloatVal(float64(a[0]*b[0] + a[1]*b[1] + a[2]*b[2]))
		case KRotation:
			// vector * rotation
			return vectorRotate(lv, rv)
		}
	case '/':
		switch rv.kind {
		case KFloat:
			f := float32(rv.fval)
			return VectorVal(float64(a[0]/f), float64(a[1]/f), float64(a[2]/f))
		case KInt:
			f := float32(rv.ival)
			return VectorVal(float64(a[0]/f), float64(a[1]/f), float64(a[2]/f))
		case KRotation:
			// vector / rotation = vector * conjugate
			return vectorRotate(lv, rotConjugate(rv))
		}
	case '%':
		if rv.kind == KVector {
			// cross product
			b := [3]float32{float32(rv.vval[0]), float32(rv.vval[1]), float32(rv.vval[2])}
			return VectorVal(
				float64(a[1]*b[2]-a[2]*b[1]),
				float64(a[2]*b[0]-a[0]*b[2]),
				float64(a[0]*b[1]-a[1]*b[0]))
		}
	case script.EQ:
		if rv.kind == KVector {
			return boolVal(lv.vval == rv.vval)
		}
	case script.NEQ:
		if rv.kind == KVector {
			return boolVal(lv.vval != rv.vval)
		}
	}
	panic(fmt.Sprintf("vectorOp: unhandled op %v with rhs kind %v", op, rv.kind))
}

func rotationOp(op script.KeyWord, lv, rv Value) Value {
	switch op {
	case '+':
		if rv.kind == KRotation {
			// Component-wise, single precision (see vectorOp).
			return RotationVal(
				float64(float32(lv.rval[0])+float32(rv.rval[0])),
				float64(float32(lv.rval[1])+float32(rv.rval[1])),
				float64(float32(lv.rval[2])+float32(rv.rval[2])),
				float64(float32(lv.rval[3])+float32(rv.rval[3])),
			)
		}
	case '-':
		if rv.kind == KRotation {
			return RotationVal(
				float64(float32(lv.rval[0])-float32(rv.rval[0])),
				float64(float32(lv.rval[1])-float32(rv.rval[1])),
				float64(float32(lv.rval[2])-float32(rv.rval[2])),
				float64(float32(lv.rval[3])-float32(rv.rval[3])),
			)
		}
	case '*':
		if rv.kind == KRotation {
			// LSL rotation `a * b` composes as "apply a, then b", so that
			// v * (a*b) == (v*a)*b. With vectorRotate using r*v*conj(r), that
			// identity requires the Hamilton product with operands REVERSED:
			// a*b == b (x) a. (D23, in-world Round 130.)
			return rotMul(rv, lv)
		}
	case '/':
		if rv.kind == KRotation {
			// a / b = a * b^-1; under the reversed-operand convention that is
			// conj(b) (x) a.
			return rotMul(rotConjugate(rv), lv)
		}
	case script.EQ:
		if rv.kind == KRotation {
			return boolVal(lv.rval == rv.rval)
		}
	case script.NEQ:
		if rv.kind == KRotation {
			return boolVal(lv.rval != rv.rval)
		}
	}
	panic(fmt.Sprintf("rotationOp: unhandled op %v with rhs kind %v", op, rv.kind))
}

func rotMul(a, b Value) Value {
	// Single precision, per-operation rounding (see vectorOp).
	ax, ay, az, as_ := float32(a.rval[0]), float32(a.rval[1]), float32(a.rval[2]), float32(a.rval[3])
	bx, by, bz, bs := float32(b.rval[0]), float32(b.rval[1]), float32(b.rval[2]), float32(b.rval[3])
	return RotationVal(
		float64(as_*bx+ax*bs+ay*bz-az*by),
		float64(as_*by-ax*bz+ay*bs+az*bx),
		float64(as_*bz+ax*by-ay*bx+az*bs),
		float64(as_*bs-ax*bx-ay*by-az*bz),
	)
}

func rotConjugate(r Value) Value {
	return RotationVal(-r.rval[0], -r.rval[1], -r.rval[2], r.rval[3])
}

func vectorRotate(v, r Value) Value {
	// v * r  (apply rotation r to vector v). The correct LSL formula is
	// v' = r * (v,0) * r^-1 (rotate +X by +90 about Z -> +Y, in-world D22).
	// The previous code used r^-1 * v * r, which applies the INVERSE rotation
	// (+X -> -Y). The `/` (vector / rotation) path passes the conjugate of r
	// here, so it correctly yields the inverse rotation.
	vq := RotationVal(v.vval[0], v.vval[1], v.vval[2], 0)
	res := rotMul(rotMul(r, vq), rotConjugate(r))
	return VectorVal(res.rval[0], res.rval[1], res.rval[2])
}

func (s *Sim) evalCall(n *script.Call, env *Env) Value {
	if n.Expr != nil {
		return s.eval(n.Expr, env)
	}
	// Evaluate arguments
	args := make([]Value, len(n.Parameters))
	for i, p := range n.Parameters {
		args[i] = s.eval(p, env)
	}
	// User-defined function?
	if fn, ok := s.funcs[n.Name]; ok {
		return s.callFunction(fn, args)
	}
	// Builtin?
	if bf, ok := s.builtins[n.Name]; ok {
		return bf(s, args)
	}
	// Unknown -- warn and return zero
	fmt.Fprintf(s.Out, "[sim] unimplemented: %s\n", n.Name)
	return ZeroValue(n.Return)
}
