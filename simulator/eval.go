package simulator

import (
	"fmt"
	"math"
	"strings"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/lslmath"
)

// decodeLSLString turns the raw text of a string literal (which elslc keeps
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
			// A list element is a float32 store: narrow wide intermediates.
			vals[i] = narrowStore(s.eval(e, env))
		}
		return ListVal(vals)

	case *script.CompoundExpression:
		return s.eval(n.Expr, env)

	case *script.NoFold:
		// $no_fold is a compile-time barrier only: it stops elslc folding the
		// value, and carries no runtime meaning.  Evaluating it must be exactly
		// evaluating what it wraps, or the dual run would disagree with itself --
		// the RESULT harness runs the same source optimized and unoptimized, and
		// a $no_fold that changed a value would show up there rather than as a
		// fold difference.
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
			// Negation is exact; a wide intermediate stays wide.
			return WideFloatVal(-v.fval)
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
	case script.INC_OP, script.DEC_OP:
		// `++c` stores the float32 and its value is the unrounded sum, like
		// `(c += 1)`: see assignValue.
		var wide Value
		s.modifyLValue(n.Right, env, func(v Value) Value {
			wide = incDec(n.Op, v)
			return narrowStore(wide)
		})
		return s.assignValue(n.Right, wide, env)
	}
	panic(fmt.Sprintf("evalPrefix: unhandled op %v", n.Op))
}

// incDec is v + 1 (INC_OP) or v - 1 (DEC_OP), a float one not yet narrowed.
func incDec(op script.KeyWord, v Value) Value {
	d := int32(1)
	if op == script.DEC_OP {
		d = -1
	}
	if v.kind == KFloat {
		return WideFloatVal(v.fval + float64(d))
	}
	return IntVal(v.ival + d)
}

func (s *Sim) evalPostfix(n *script.Postfix, env *Env) Value {
	old := s.eval(n.Left, env)
	switch n.Op {
	case script.INC_OP, script.DEC_OP:
		s.modifyLValue(n.Left, env, func(v Value) Value {
			return narrowStore(incDec(n.Op, v))
		})
	}
	return old // postfix returns the old value, already a stored float32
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
		// The variable is narrowed to float32; the assignment's own value
		// depends on where it is stored (assignValue).
		rval := s.eval(n.Right, env)
		s.assignTo(n.Left, narrowStore(rval), env)
		switch n.Left.GetType() {
		case script.LLKEY:
			rval = coerce(rval, KKey)
		case script.STRING:
			rval = coerce(rval, KString)
		}
		return s.assignValue(n.Left, rval, env)

	case script.ADD_ASSIGN, script.SUB_ASSIGN, script.MUL_ASSIGN,
		script.DIV_ASSIGN, script.MOD_ASSIGN, script.OR_ASSIGN,
		script.AND_ASSIGN, script.XOR_ASSIGN,
		script.LSHIFT_ASSIGN, script.RSHIFT_ASSIGN:
		rval := s.eval(n.Right, env)
		cur := s.evalLValue(n.Left, env)
		result := applyArith(compoundOp(n.Op), cur, rval)
		s.assignTo(n.Left, narrowStore(result), env)
		if script.ClassifyIntMulFloat(n) == script.IntMulFloatRet {
			// `return (i *= f);` from a float function: the caller gets NaN,
			// measured in SL in every one of 4200 readings (S31 follow-up),
			// also through a (float) cast or a unary minus.  Every other use
			// of this value stops the method on entry (checkInvalidIL), and a
			// discarded one is never read.
			return Value{kind: KFloat, fval: math.NaN()}
		}
		return s.assignValue(n.Left, result, env)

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

// assignValue is the value of an assignment expression -- `(a = e)`, `(a += e)`,
// `++a`, `--a` -- whose target lhs has just been given wide, the unrounded
// result, narrowed to float32 by the store.
//
// The VARIABLE always holds float32.  The VALUE depends on the target.  Both
// rules were MEASURED in SL with run-time values, 100 of 100 readings in 3 of
// 3 runs per form (V15 v15a cases 37-39; S31 s31a, LOCAL/inworld-tasks):
//
//   - a local variable or a parameter: the unrounded double.  `(a = big +
//     one) - 16777216.0` is 1.0 while a reads 0.0, and so are `(c += x)`,
//     `(c -= x)`, `++c` and `--c`, and `(a = n)` for an integer n = 16777217
//     (the exact double of n).
//   - a global variable, or a vector or rotation component (local or global):
//     the float32 the target now holds.  `(G = big + one)`, `(G += x)`,
//     `++G`, `--G`, `(G = n)`, `(v.x = e)`, `(v.y += x)`, `++v.z`, `(v.x =
//     n)`, the same on a global vector, and `(q.s = e)`, `(q.x += x)`,
//     `++q.y` on a local and a global rotation all read 0.0.
//
// Not measured, only read from the lslcomp port of an old Linden compiler,
// which may differ from the one SL runs: why.  It emits `<e>; dup; stloc` (or
// `starg`) for a local or a parameter, so the copy left on the stack is the one
// from before the store, and `stfld` followed by `ldfld` of the same field for a
// global or a component.
//
// A postfix `c++` is not here: its value is the old one, already float32
// (measured, s31a case 31).
//
// Only a float target changes anything.  For any other target the value is
// what the caller passed, which it has already coerced for a key or a string.
func (s *Sim) assignValue(lhs script.Expression, wide Value, env *Env) Value {
	if wide.kind != KFloat && wide.kind != KInt {
		return wide
	}
	if l, ok := lhs.(*script.LValue); ok {
		if l.Expr != nil {
			// Inliner substitution overlays an Expr on the original LValue.
			return s.assignValue(l.Expr, wide, env)
		}
		ptr := env.GetPtr(l.Name)
		if ptr == nil || ptr.kind != KFloat {
			return narrowStore(wide)
		}
		if ptr == s.globals.GetPtr(l.Name) {
			return *ptr // a global: the rounded value
		}
		if wide.kind == KInt {
			return wide.ToFloat()
		}
		return wide // a local or a parameter: the unrounded value
	}
	return s.evalLValue(lhs, env) // a component: the rounded value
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
	if lv.null || rv.null {
		checkNullOperand(op, lv, rv)
	}
	switch op {
	case script.NEQ:
		// list != list returns the DIFFERENCE in lengths, not a boolean
		// (verified live 2026-07-01, sl_bench/verify-sim-review.lsl P2:
		// [1,2,3] != [5] is 2 and [5] != [1,2,3] is -2).  The optimizer's
		// llGetListLength(x) -> (x != []) rewrite is the rv-empty case.
		if lv.kind == KList && rv.kind == KList {
			return IntVal(int32(len(lv.lval)) - int32(len(rv.lval)))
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
		result = append(result, narrowStore(lv))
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
		case KVector:
			// integer * vector scales it, as vector * integer does (D64).
			if op == '*' {
				return vectorOp(op, rv, lv)
			}
		}
	case KFloat:
		switch rv.kind {
		case KInt:
			return floatFloatOp(op, lv.fval, float64(rv.ival))
		case KFloat:
			return floatFloatOp(op, lv.fval, rv.fval)
		case KVector:
			// float * vector scales it, as vector * float does (D64).
			if op == '*' {
				return vectorOp(op, rv, lv)
			}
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

// checkNullOperand halts the script where SL does for an operand that is NULL
// (Value.null; measured, null.probe).  Any use of a NULL list does.  A NULL
// string or key can be compared -- it equals only another NULL -- and be put in
// a list, but not concatenated.
func checkNullOperand(op script.KeyWord, lv, rv Value) {
	switch {
	case lv.null && lv.kind == KList, rv.null && rv.kind == KList:
		panic(nullReference)
	case op == '+' && lv.kind != KList && rv.kind != KList:
		panic(nullReference)
	}
}

// checkNullArgs halts the script where a library call of SL does for a NULL
// argument: at once for a string, a key or a list, and for a NULL element of a
// list unless the function only counts or types the elements (null.probe).
func checkNullArgs(fn string, args []Value) {
	for _, a := range args {
		a.mustNotBeNull()
		if a.kind != KList || fn == "llGetListLength" || fn == "llGetListEntryType" {
			continue
		}
		for _, e := range a.lval {
			e.mustNotBeNull()
		}
	}
}

func boolVal(b bool) Value {
	if b {
		return IntVal(1)
	}
	return IntVal(0)
}

func valEqual(a, b Value) bool {
	if a.null || b.null {
		return a.null == b.null
	}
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
		// SL halts the script with "Math Error" for a division by zero only.
		// INT_MIN / -1 wraps to INT_MIN and INT_MIN % -1 is 0, and the script
		// runs on (measured 2026-12-13); Go's int32 division does the same
		// without a panic.
		if b == 0 {
			panic("Math Error")
		}
		return IntVal(a / b)
	case '%':
		if b == 0 {
			panic("Math Error")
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
	// Mono evaluates float arithmetic at DOUBLE precision on the eval stack;
	// values narrow to float32 only when STORED (assignment, list element,
	// vector component, argument, (string); not a user function's return,
	// E-F5) -- D46, bit-proven
	// in-world 2026-07-09 via the fbits probes (per-op float32 was 1-6 ulps
	// off real SL on cancellation expressions).  Operands here are either
	// already-narrow stored floats (widening is value-preserving) or wide
	// intermediates; either way the operation itself runs wide, and the
	// narrowing happens at the consuming store (coerce/FloatVal), matching
	// SL exactly.  Comparisons also run on the doubles.
	switch op {
	case '+':
		return WideFloatVal(a + b)
	case '-':
		return WideFloatVal(a - b)
	case '*':
		return WideFloatVal(a * b)
	case '/':
		// SL raises a runtime Math Error when a float division's divisor is
		// zero OR the result is NaN (0/0, inf/inf, or a NaN operand). A result
		// of Infinity is fine (inf/2.0, 2.0/1e-40). (D24, in-world Round 133.)
		if b == 0 {
			panic(fmt.Sprintf("Math Error"))
		}
		z := a / b
		if z != z { // NaN
			panic(fmt.Sprintf("Math Error"))
		}
		return WideFloatVal(z)
	case '%':
		// Float % is integer modulo in this simulator's model; keep the
		// historical float32-based truncation.
		return FloatVal(float64(int32(float32(a)) % int32(float32(b))))
	case '<':
		return boolVal(a < b)
	case '>':
		return boolVal(a > b)
	case script.LEQ:
		// SL's <= and >= are !(a > b) and !(a < b): TRUE with a NaN
		// operand, unlike IEEE (A-F4, lslmath.FloatLE).
		return boolVal(lslmath.FloatLE(a, b))
	case script.GEQ:
		return boolVal(lslmath.FloatGE(a, b))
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
			// Appending a scalar is a float32 store for a wide float.
			result = append(result, narrowStore(rv))
		}
		return ListVal(result)
	case '-':
		// list subtraction: remove occurrences of rv from lv
		return lv
	case script.EQ:
		// list == list compares lengths only.
		return boolVal(len(lv.lval) == len(rv.lval))
	case script.NEQ:
		// list != list is the difference in lengths (see applyArith, which
		// normally intercepts EQ/NEQ before listOp is reached).
		return IntVal(int32(len(lv.lval)) - int32(len(rv.lval)))
	}
	panic(fmt.Sprintf("listOp: unhandled op %v", op))
}

func vectorOp(op script.KeyWord, lv, rv Value) Value {
	// Vector components are STORED as float32 (vval holds the narrowed
	// values), but the operator bodies -- like all Mono float arithmetic --
	// compute at double precision and narrow at the result's component
	// stores (the VectorVal/FloatVal constructors).  For single-op
	// components (+ - * /) this is indistinguishable from per-op float32;
	// for the multi-term dot/cross products it follows the bit-proven D46
	// model (wide expression, one narrowing at the store).
	a := lv.vval
	switch op {
	case '+':
		if rv.kind == KVector {
			b := rv.vval
			return VectorVal(a[0]+b[0], a[1]+b[1], a[2]+b[2])
		}
	case '-':
		if rv.kind == KVector {
			b := rv.vval
			return VectorVal(a[0]-b[0], a[1]-b[1], a[2]-b[2])
		}
	case '*':
		switch rv.kind {
		case KFloat:
			f := f32(rv.fval) // a float parameter in SL: narrowed on the way in
			return VectorVal(a[0]*f, a[1]*f, a[2]*f)
		case KInt:
			f := float64(rv.ival)
			return VectorVal(a[0]*f, a[1]*f, a[2]*f)
		case KVector:
			// dot product: a wide multiply-add chain that stays wide until it is stored.
			b := rv.vval
			return WideFloatVal(rotSum(false, a[0], b[0], a[1], b[1], a[2], b[2]))
		case KRotation:
			// vector * rotation
			return vectorRotate(lv, rv)
		}
	case '/':
		switch rv.kind {
		case KFloat, KInt:
			// SL computes v / f as v * (1/f) with a float32 reciprocal
			// (A-F3; see lslmath.VectorDivisor), and a zero divisor is a
			// Math Error, as it is for a float divided by zero (D65).  The
			// divisor is the narrowed float32 SL holds; whether a NaN
			// divisor also faults has not been measured, so it does not.
			f := float32(rv.ToFloat().fval)
			if f == 0 {
				panic("Math Error")
			}
			r := float64(lslmath.VectorDivisor(f))
			return VectorVal(a[0]*r, a[1]*r, a[2]*r)
		case KRotation:
			return vectorUnrotate(lv, rv)
		}
	case '%':
		if rv.kind == KVector {
			// cross product: every step in float32.
			b := rv.vval
			return VectorVal(
				f32(a[1]*b[2])-f32(a[2]*b[1]),
				f32(a[2]*b[0])-f32(a[0]*b[2]),
				f32(a[0]*b[1])-f32(a[1]*b[0]))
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
			// Component-wise; wide add, narrowed at the component stores
			// (see vectorOp).
			return RotationVal(
				lv.rval[0]+rv.rval[0],
				lv.rval[1]+rv.rval[1],
				lv.rval[2]+rv.rval[2],
				lv.rval[3]+rv.rval[3],
			)
		}
	case '-':
		if rv.kind == KRotation {
			return RotationVal(
				lv.rval[0]-rv.rval[0],
				lv.rval[1]-rv.rval[1],
				lv.rval[2]-rv.rval[2],
				lv.rval[3]-rv.rval[3],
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
			return rotMulSingle(rotConjugate(rv), lv)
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
	// Wide (double) multiply-add chains, narrowed at the component stores
	// (see vectorOp / D46).
	ax, ay, az, as_ := a.rval[0], a.rval[1], a.rval[2], a.rval[3]
	bx, by, bz, bs := b.rval[0], b.rval[1], b.rval[2], b.rval[3]
	return RotationVal(
		as_*bx+ax*bs+ay*bz-az*by,
		as_*by-ax*bz+ay*bs+az*bx,
		as_*bz+ax*by-ay*bx+az*bs,
		as_*bs-ax*bx-ay*by-az*bz,
	)
}

func rotConjugate(r Value) Value {
	return RotationVal(-r.rval[0], -r.rval[1], -r.rval[2], r.rval[3])
}

// rotSum adds up products left to right; single narrows every step to float32.  The
// conversions also keep the compiler from fusing a multiply with an add.
func rotSum(single bool, t ...float64) float64 {
	v := 0.0
	for i := 0; i < len(t); i += 2 {
		p := float64(t[i] * t[i+1])
		if single {
			p = f32(p)
		}
		if i == 0 {
			v = p
			continue
		}
		v = float64(v + p)
		if single {
			v = f32(v)
		}
	}
	return v
}

// rotMulSingle is the Hamilton product with every step in float32, which is how
// SL divides rotations.
func rotMulSingle(p, q Value) Value {
	px, py, pz, ps := p.rval[0], p.rval[1], p.rval[2], p.rval[3]
	qx, qy, qz, qs := q.rval[0], q.rval[1], q.rval[2], q.rval[3]
	return RotationVal(
		rotSum(true, ps, qx, px, qs, py, qz, -pz, qy),
		rotSum(true, ps, qy, py, qs, pz, qx, -px, qz),
		rotSum(true, ps, qz, pz, qs, px, qy, -py, qx),
		rotSum(true, ps, qs, -px, qx, -py, qy, -pz, qz))
}

// turnVector is r (v,0) r^-1 as SL computes it, checked bit for bit: a product
// in double with one narrowing at the end, a quotient in float32 throughout.
func turnVector(v [3]float64, r [4]float64, single bool) Value {
	x, y, z, w := r[0], r[1], r[2], r[3]
	a, b, c := v[0], v[1], v[2]
	rw := rotSum(single, -x, a, -y, b, -z, c)
	rx := rotSum(single, w, a, y, c, -z, b)
	ry := rotSum(single, w, b, z, a, -x, c)
	rz := rotSum(single, w, c, x, b, -y, a)
	return VectorVal(
		rotSum(single, -rw, x, rx, w, -ry, z, rz, y),
		rotSum(single, -rw, y, ry, w, -rz, x, rx, z),
		rotSum(single, -rw, z, rz, w, -rx, y, ry, x))
}

// vectorRotate never yields -0.0, which SL's product does not; its quotient does.
func vectorRotate(v, r Value) Value {
	t := turnVector(v.vval, r.rval, false).vval
	return VectorVal(t[0]+0.0, t[1]+0.0, t[2]+0.0)
}
func vectorUnrotate(v, r Value) Value { return turnVector(v.vval, rotConjugate(r).rval, true) }

// narrowStore models writing v into a float32 slot: a wide float expression
// intermediate narrows; every other kind is unchanged (vector/rotation/list
// values already narrowed their float payloads at construction).
func narrowStore(v Value) Value {
	if v.kind == KFloat {
		return FloatVal(v.fval)
	}
	return v
}

func (s *Sim) evalCall(n *script.Call, env *Env) Value {
	if n.Expr != nil {
		return s.eval(n.Expr, env)
	}
	// Evaluate arguments.  An argument is stored into the callee's
	// parameter slot, so a wide float intermediate narrows here (user
	// functions also coerce at parameter binding; builtins rely on this).
	args := make([]Value, len(n.Parameters))
	for i, p := range n.Parameters {
		args[i] = narrowStore(s.eval(p, env))
	}
	// User-defined function?
	if fn, ok := s.funcs[n.Name]; ok {
		return s.callFunction(fn, args)
	}
	// Builtin?
	if bf, ok := s.builtins[n.Name]; ok {
		checkNullArgs(n.Name, args)
		r := s.callBuiltin(n.Name, bf, args)
		if s.resetGrace && n.Name != "llSleep" {
			// One library call after a cut-short sleep, then the reset (D77).
			s.resetCheckpoint()
		}
		return r
	}
	// Unknown -- warn (once: not again when a resumed handler is replayed)
	// and return zero
	if s.replay == nil {
		fmt.Fprintf(s.Out, "[sim] unimplemented: %s\n", n.Name)
	}
	return ZeroValue(n.Return)
}
