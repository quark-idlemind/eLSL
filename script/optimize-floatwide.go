package script

import "math"

// SL's float evaluation model (bit-proven in-world 2026-07-09, D46 in
// explore/lslsim-divergences.md):
//
//   - float LITERALS are float32 (the LSL compiler emits ldc.r4);
//   - float ARITHMETIC (+ - * /) runs at DOUBLE precision on the Mono
//     evaluation stack -- intermediates are NOT rounded per-op;
//   - narrowing to float32 happens ONLY when a value is written into a
//     float32 slot: variable assignment/initialization, list elements,
//     vector/rotation components, call arguments, and the (string)
//     conversion (its helper takes a float32 parameter);
//   - a user function's RETURN is not a float32 slot, and its width is not
//     the script's to choose: Linden's CIL returns the float64 from a float32
//     method with no conv.r4, and Mono hands the caller either width (E-F5,
//     C109: `float third() { return 1.0 / 3; }` gives third() * 3.0 == 1.0;
//     S28: a tiny `return a + 1.0;` came back narrow), an integer-typed
//     return included.  Under keep-precision a return expression therefore
//     folds only to a float32-exact value (foldFloatReturn);
//   - an explicit (float) cast of a float expression is a NO-OP (it does
//     not narrow), and (float)intExpr converts to an EXACT double;
//   - comparisons operate on the double values.
//
// Consequence for constant folding (the rule under `#pragma keep-precision`;
// the default follows): a folded float value can only be MATERIALIZED as a source literal when the fold result is exactly
// representable in float32 (the literal will be narrowed by SL's compiler)
// or when the fold terminates at one of the narrowing boundaries above
// (where SL itself would narrow).  A partial fold inside a live expression
// whose double value is not float32-exact must stay in source form --
// there is no LSL literal that reproduces the double.  FloatConstant.Binop
// therefore folds arithmetic in float64 but only materializes float32-exact
// results; foldFloatBoundary below performs the full-tree double-precision
// fold at the narrowing boundaries.
//
// By default (S29) elslc does not keep the last bits of a value that is not
// float32-exact: f32Rounds lets a fold round one to float32 where SL would not,
// and floatSubstOK waives the store-dropping guards.  The rounding a fold
// MODELS (foldFloatBoundary and the rest at a store) is the same in both modes.
//
// Invariant: every FloatConstant in the AST has a float32-exact Val.

// f32Exact reports whether v survives a float32 round-trip unchanged, i.e.
// whether a source literal of value v denotes exactly v.
func f32Exact(v float64) bool { return float64(float32(v)) == v }

// f32Store narrows v exactly the way SL narrows a value stored into a
// float32 slot.
func f32Store(v float64) float64 { return float64(float32(v)) }

// f32Rounds reports whether a fold may materialize the double v, which is not
// float32-exact, as the float literal f32Store(v) -- a literal SL's compiler
// narrows -- in a position where SL itself would keep the double: inside live
// arithmetic, or in a return.
//
// Only by default (S29): under `#pragma keep-precision` (lex.keepPrecision) the
// fold is refused, which is the D46 rule.  And even by default the rounding
// must change only the last bits: v must round to a NORMAL float32.  An overflow
// to an infinity, or an underflow to a denormal or to zero, changes the value
// itself (`1e30 * 1e30 / 1e30` is 1e30 in SL), and stays in source form.
func f32Rounds(lex *yyLex, v float64) bool {
	if lex.keepPrecision() {
		return false
	}
	n := math.Abs(f32Store(v))
	return !math.IsInf(n, 0) && !math.IsNaN(n) && n >= 0x1p-126
}

// floatSubstOK is floatSubstSafe as the guard of an optimization that would
// drop a float32 store, or add one: a substitution, a kept assignment, an
// inline's argument temp, a list-element fold.  The guard is there only to keep
// the last bits of a value that is not float32-exact, so it applies only under
// `#pragma keep-precision` (S29); by default everything passes.
func floatSubstOK(lex *yyLex, e Expression) bool {
	return !lex.keepPrecision() || floatSubstSafe(e)
}

// floatSlotConst converts an integer constant that OCCUPIES a float32 slot
// into the FloatConstant the runtime actually holds there.
//
// A slot is a store, and a store narrows (D46).  `float y = 16777217;` holds
// 16777216.0, not 16777217.0 -- 2^24+1 has no float32 spelling.  Every place
// the compiler restores float type to an integer constant sitting in a float
// slot (a float variable's value, a vector or rotation component, a stencil's
// float formal) is therefore a narrowing point, and carrying the exact int32
// double past it makes the optimizer fold to an answer the runtime never
// produces.  That was M6: the run of `f32Store` calls added for D46 covered
// the arithmetic paths and missed the int-constant-into-a-float-slot paths.
//
// This is the STORE rule and ONLY the store rule.  A (float) CAST is not a
// store: `(float)16777217 - 16777216.0` really is 1.0, in-world and in the
// simulator, and constTypecast deliberately declines to fold a cast whose
// value is not float32-exact for exactly that reason.  Narrowing a non-store
// would be the same bug pointing the other way.
//
// It also restores this file's invariant -- every FloatConstant in the AST has
// a float32-exact Val -- for these conversions, which is what lets the rest of
// the folder treat a FloatConstant as a value SL can hold.
func floatSlotConst(ic *IntConstant) *FloatConstant {
	return &FloatConstant{yy: ic.yy, Val: f32Store(float64(ic.Val))}
}

// floatFault says WHY a wide evaluation produced no value.  The two reasons
// are different facts about the source and a caller that reports the refusal
// must not confuse them: "this is not a compile-time constant" is false of
// `1.0 / 0.0`, which is perfectly constant and is instead a fault SL raises
// when the division runs (C77).  Only the stencil path asks; every other
// caller wants the value or nothing and uses evalFloatWide.
type floatFault int

const (
	floatOK        floatFault = iota // e evaluated; the value is good
	floatNotConst                    // e is not a compile-time float constant
	floatMathError                   // e IS constant, and SL faults evaluating it
)

// evalFloatWide evaluates a compile-time-constant float expression tree at
// double precision -- exactly how Mono runs it on the evaluation stack.
// It returns ok=false when the tree is not a compile-time float constant
// or would raise a runtime math error (float division by zero / NaN
// result), in which case the caller must leave the source form alone.
//
// Integer-typed operands must already be folded to IntConstant (integer
// subexpressions use int32 wraparound arithmetic, which the regular folder
// handles); they convert to double EXACTLY, matching Mono's int->F
// promotion.  An explicit (float) cast of an integer constant is likewise
// an exact double -- NOT a float32 narrowing (bit-proven: the old
// `16777217.0 == (float)16777217` LIVE=0 result).
func evalFloatWide(e Expression) (float64, bool) {
	v, fault, _ := evalFloatWideFault(e)
	return v, fault == floatOK
}

// evalFloatWideFault is evalFloatWide's body, plus which of the two refusals
// it made and -- for a fault -- the words a diagnostic prints for it ("divide
// by 0", "NaN result").  The distinction costs nothing to carry and is the
// only way a caller can report the honest message; see floatFault.
func evalFloatWideFault(e Expression) (float64, floatFault, string) {
	switch t := e.(type) {
	case *FloatConstant:
		return t.Val, floatOK, ""
	case *IntConstant:
		return float64(t.Val), floatOK, ""
	case *CompoundExpression:
		return evalFloatWideFault(t.Expr)
	case *Prefix:
		if t.Op != '-' {
			return 0, floatNotConst, ""
		}
		v, fault, why := evalFloatWideFault(t.Right)
		if fault != floatOK {
			return 0, fault, why
		}
		return -v, floatOK, ""
	case *Typecast:
		if t.Type != FLOAT {
			return 0, floatNotConst, ""
		}
		switch inner := t.Value.(type) {
		case *IntConstant:
			// (float)intConst mid-expression: exact double.
			return float64(inner.Val), floatOK, ""
		case *StringConstant:
			// (float)"..." parses at runtime to a float32.  Decoded Val to
			// match constTypecast's StringConstant->FLOAT fold.
			return f32Store(convertFloat(decodeLSLString(inner.Val))), floatOK, ""
		default:
			// (float) of a float expression is a no-op.
			if t.Value.GetType() == FLOAT {
				return evalFloatWideFault(t.Value)
			}
		}
		return 0, floatNotConst, ""
	case *Binop:
		if t.GetType() != FLOAT {
			return 0, floatNotConst, ""
		}
		a, fault, why := evalFloatWideFault(t.Left)
		if fault != floatOK {
			return 0, fault, why
		}
		b, fault, why := evalFloatWideFault(t.Right)
		if fault != floatOK {
			return 0, fault, why
		}
		switch t.Op {
		case '+':
			return a + b, floatOK, ""
		case '-':
			return a - b, floatOK, ""
		case '*':
			return a * b, floatOK, ""
		case '/':
			// SL raises a runtime Math Error when a float division's
			// divisor is zero or the result is NaN; keep the source form
			// so the error still happens (Report2 E5 / Round 133).
			if b == 0 {
				return 0, floatMathError, "divide by 0"
			}
			r := a / b
			if r != r { // NaN
				return 0, floatMathError, "NaN result"
			}
			return r, floatOK, ""
		}
		return 0, floatNotConst, ""
	}
	return 0, floatNotConst, ""
}

// constFloatFault reports the runtime math error a constant float expression
// would raise, or "" when e is not a constant float tree or holds no fault.
//
// It answers the question "is the refusal about constancy, or about a value SL
// cannot produce?", which foldFloatBoundary's bare nil cannot: the caller
// reporting the refusal is otherwise obliged to say "not a compile-time
// constant" about `1.0 / 0.0`, which is false and sends the author looking for
// the wrong mistake (C77).  It does not change what is accepted -- a fault is
// still a refusal, and must be, since the source form is what reproduces the
// runtime error (Round 133).
func constFloatFault(e Expression) string {
	if e == nil || e.GetType() != FLOAT {
		return ""
	}
	_, fault, why := evalFloatWideFault(e)
	if fault != floatMathError {
		return ""
	}
	return why
}

// foldFloatBoundary folds a constant float expression that sits at a
// narrowing boundary (variable init/assignment RHS, call argument, list
// element, vector/rotation component -- NOT a return value, see
// foldFloatReturn): the whole tree is
// evaluated at double precision and the result narrowed to float32, which
// is exactly what SL's runtime does when the value reaches that store.
// Returns nil when e is not a foldable constant float tree, is already a
// constant, or is a NaN.
//
// An INFINITY folds (S21).  The narrowing IS the model: SL evaluates the tree
// at double precision and converts to float32 at the store, and a double that
// overflows the float32 range becomes an infinity there -- so `1e30 * 1e30`
// stored into a float slot is +Infinity in world, and folding it to the
// literal that denotes +Infinity reproduces exactly that.  The two values this
// admits, +Infinity and -Infinity, both have a source spelling in every
// position (`1e3000` and `((float)-1e3000)`, T26/C46/C71), so materializing
// one is a round trip: elslc's own lexer reads that text back as the same
// infinity, and SL's compiler saturates it to the same infinity.  Verified in
// world against the unfolded form, byte for byte, through (string),
// llList2CSV and llDumpList2String, at both signs.
//
// NaN still refuses, and must.  There is no NaN literal in any position --
// only a `(float)"nan"` cast, which is not a literal and is a syntax error in
// a global initializer, which is what CheckGlobalInitLiterals (E3034) reports.
// It is reachable here: `inf - inf` and `inf + -inf` are constant float trees
// whose double value is NaN, and neither is a division, so evalFloatWide
// hands them back as ordinary values rather than as a math fault.
func foldFloatBoundary(e Expression) *FloatConstant {
	if e == nil || isConstant(e) || e.GetType() != FLOAT {
		return nil
	}
	v, ok := evalFloatWide(e)
	if !ok {
		return nil
	}
	v = f32Store(v)
	if math.IsNaN(v) {
		return nil
	}
	return &FloatConstant{yy: e.YY(), Val: v}
}

// foldFloatAssign folds the constant right side of the float assignment b
// (`a = e`) at the store, as foldFloatBoundary does, when that does not change
// the assignment's own value beyond what the mode allows.  Where the value is
// rounded anyway (assignValueNarrows: discarded, stored, or the target is a
// global or a component) the fold models SL exactly and is always made.  For a
// local or a parameter whose value is used, SL keeps the double (V15, S31), so
// the fold is made only where a return's would be (foldFloatReturn): the double
// is float32-exact, or by default (S29) it rounds to a normal float32
// (f32Rounds).  An overflow to an infinity or an underflow to zero is not a
// last-bits change: `if (a = 1e-30 * 1e-30)` is true in SL and stays as
// written, where the store fold would emit `if (a = 0)`.
func foldFloatAssign(lex *yyLex, b *Binop) *FloatConstant {
	fc := foldFloatBoundary(b.Right)
	if fc == nil || assignValueNarrows(b) {
		return fc
	}
	if v, ok := evalFloatWide(b.Right); ok && (f32Exact(v) || f32Rounds(lex, v)) {
		return fc
	}
	return nil
}

// foldFloatReturn folds a constant float expression returned from a function.
// A return is not a float32 store: SL may hand the caller the double value of
// the returned expression (E-F5, C109), or the float32 one (S28) -- which, is
// Mono's JIT's business, not the script's.  And a literal is float32 in SL --
// its compiler narrows every float literal -- so the only values a folded
// return can carry at both widths are the float32-exact ones.  `return 0.5 +
// 0.25;` folds to `return 0.75;`; `return 1.0 / 3;` stays as written, since
// `0.33333334` would hand the caller a different number than SL may compute.
//
// An infinity folds only when the double IS one (`-((float)-1e3000)`): a
// finite double such as 1e30 * 1e30 is not an infinity until something
// narrows it, and a return does not, so f32Exact refuses it.  A NaN has no
// literal at all.
//
// That is the rule under `#pragma keep-precision`.  By default (S29) the return
// folds like a store, to f32Store(v), when f32Rounds allows it: SL may hand the
// caller either width anyway (S28), and the literal is the smaller code.
func foldFloatReturn(lex *yyLex, e Expression) *FloatConstant {
	if e == nil || isConstant(e) || e.GetType() != FLOAT {
		return nil
	}
	v, ok := evalFloatWide(e)
	if !ok || math.IsNaN(v) || !(f32Exact(v) || f32Rounds(lex, v)) {
		return nil
	}
	return &FloatConstant{yy: e.YY(), Val: f32Store(v)}
}

// roundLiveFloatOperands folds a constant float operand of b whose double
// value is not float32-exact -- `1.0 / 3` in `x * (1.0 / 3)` -- to the float
// literal it rounds to, when b's other operand is not constant.  It returns
// true when it changed b.
//
// SL keeps that double (D46), and no literal denotes it, so under `#pragma
// keep-precision` the operand stays in source form, as FloatConstant.Binop
// leaves it.  By default (S29) its last bits are not kept: the literal is the
// smaller code, one constant load in place of the tree.  f32Rounds says when
// the rounding changes only the last bits.
//
// It asks this of the operator that CONSUMES the constant, not of the constant
// trees themselves, so that a fold which models SL exactly keeps doing so: a
// tree whose consumer is a store (foldFloatBoundary), a comparison with a
// constant on the other side (mathBinop's wide comparison) or a larger
// constant tree is not rounded here, since rounding it would change a value
// those folds get right and save nothing.  A plain `=` is a store and is left
// to foldFloatBoundary.
func roundLiveFloatOperands(b *Binop) bool {
	if b.Op == '=' || b.yy.lex.keepPrecision() {
		return false
	}
	constTree := func(e Expression) bool {
		if e == nil || e.GetType() != FLOAT {
			return false
		}
		_, ok := evalFloatWide(e)
		return ok
	}
	changed := false
	for _, p := range []*Expression{&b.Left, &b.Right} {
		other := b.Right
		if p == &b.Right {
			other = b.Left
		}
		if constTree(other) || (other != nil && isConstant(other)) {
			continue
		}
		// Round under a unary minus or parentheses, which keep their place:
		// `x * -(1.0 / 3)` becomes `x * -0.33333334`, and a negative literal
		// in that position would print as the larger `((float)-0.33333334)`.
		for {
			if pr, ok := (*p).(*Prefix); ok && pr.Op == '-' {
				p = &pr.Right
			} else if ce, ok := (*p).(*CompoundExpression); ok {
				p = &ce.Expr
			} else {
				break
			}
		}
		e := *p
		if isConstant(e) || !constTree(e) {
			continue
		}
		v, _ := evalFloatWide(e)
		if math.IsNaN(v) || !f32Rounds(b.yy.lex, v) {
			continue
		}
		*p = &FloatConstant{yy: e.YY(), Val: f32Store(v)}
		changed = true
	}
	if changed {
		reparent(b)
	}
	return changed
}

// foldComponent folds one arithmetic operation on a vector/rotation COMPONENT
// at double precision and narrows the result to float32.
//
// A component is itself a float32 slot (see the boundary list above), so the
// narrowing is exactly what SL's runtime does when the result is written
// there, and the narrowed value is float32-exact by construction -- the
// FloatConstant invariant is preserved rather than bypassed.
//
// This is why a component fold can succeed where the same arithmetic in a live
// scalar expression must stay in source form.  There the double intermediate
// survives into further arithmetic and has no literal spelling; here SL would
// have narrowed it before anything else could observe it.  Verified: SL and
// the folded form agree bit-for-bit on <0.1, 0.2, 0.3> * 3, which
// FloatConstant.Binop declines because two of the three components are not
// float32-exact as doubles.
//
// Returns nil -- meaning "leave it in source form" -- for a non-arithmetic
// operator, for a division whose divisor is zero (an SL runtime math error,
// which the source form reproduces), and for a result that is not finite as a
// float32 (LSL has no Inf/NaN literal).
func foldComponent(a Expression, op KeyWord, b Expression) Expression {
	av, ok := evalFloatWide(a)
	if !ok {
		return nil
	}
	bv, ok := evalFloatWide(b)
	if !ok {
		return nil
	}
	var v float64
	switch op {
	case '+':
		v = av + bv
	case '-':
		v = av - bv
	case '*':
		v = av * bv
	case '/':
		// Same rule as evalFloatWide's '/': SL raises a runtime Math Error
		// when the divisor is zero or the result is NaN, and the source form
		// reproduces that.  The NaN arm is unreachable today -- both operands
		// are finite constants and a zero divisor is already excluded -- but
		// the two paths answer the same question and must not drift apart.
		if bv == 0 {
			return nil
		}
		v = av / bv
		if v != v { // NaN
			return nil
		}
	default:
		return nil
	}
	if v = f32Store(v); nonFiniteAsFloat32(v) {
		return nil
	}
	return &FloatConstant{yy: a.YY(), Val: v}
}

// narrowFloatArg folds a constant float argument expression for a builtin
// fold: SL narrows the argument into the callee's float32 parameter slot,
// so the folded builtin must see the narrowed value.
func narrowFloatArg(e Expression) (float64, bool) {
	v, ok := evalFloatWide(e)
	if !ok {
		return 0, false
	}
	return f32Store(v), true
}

// floatSubstSafe reports whether e's value is already float32-narrow, so
// that a float32 store of it changes nothing -- which is when substituting
// e for the store (an argument for its parameter, a variable's value for the
// variable) preserves SL's narrowing.  At a real call an argument is stored
// into the parameter's float32 slot (a RETURN may not be narrowed, E-F5), so
// direct inline substitution of an argument is only safe when its value is
// already float32-narrow at every use:
//   - a plain float variable (loads widen the same stored float32),
//   - a FloatConstant (float32-exact by invariant),
//   - a call to a float-returning BUILTIN (not a user function, whose
//     return may not be narrowed),
//   - a (float)"string" cast (parses to float32),
//   - a float32-exact integer constant (the inserted (float) cast is an
//     exact double equal to its float32 narrowing),
//   - unary minus / parens / a no-op (float) cast of any of the above.
//
// Anything else (arithmetic, (float) of a wide int, ...) evaluates WIDE at
// the substituted site where SL would have narrowed -- the inliner must
// capture it in a temp variable instead.
func floatSubstSafe(e Expression) bool {
	// An expression that fully constant-folds is safe: constEval's float
	// folds only materialize float32-exact steps (tof's f32Exact gate), so
	// a successful fold is bit-identical whether it is narrowed at the call
	// boundary or not.
	//
	// A constant is NOT short-circuited here, and that is the point: constEval
	// hands a constant straight back, so this test used to answer "safe" for
	// every literal before the switch below could apply the per-kind rule --
	// and an INTEGER literal is not narrow.  `sub(16777217)` substituted
	// verbatim evaluates a cast, and a cast is not a store (case 42, live SL):
	// it keeps the exact double the deleted float32 parameter slot would have
	// rounded off.  So a literal falls through to the switch (M6).
	//
	// With that carve-out the fold is belt and braces and is currently never
	// taken: constant folding runs ahead of the inliner in the fixpoint loop,
	// so an argument constEval could fold has already BEEN folded and arrives
	// as a literal.  Measured, not assumed -- instrumented, it fires zero times
	// across the test suite and the 415-script corpus.  Kept because it states
	// the rule, and because failing it is the conservative direction: a false
	// answer only costs a temp variable, never correctness.
	if !isConstant(e) {
		if c := constEval(e); c != nil && isConstant(c) {
			return floatSubstSafe(c)
		}
	}
	switch t := e.(type) {
	case *LValue:
		if t.Expr != nil {
			return floatSubstSafe(t.Expr)
		}
		return t.GetType() == FLOAT
	case *FloatConstant:
		return true
	case *IntConstant:
		return f32Exact(float64(t.Val))
	case *Call:
		if t.Expr != nil {
			return floatSubstSafe(t.Expr)
		}
		// A BUILTIN's float result is float32.  A user function's is not:
		// SL may not narrow a returned float (E-F5, C109, S28), so `f()` can be
		// a double that a store would round.  A call that does not resolve
		// is taken to be the latter, the safe direction.
		fn := t.GetFunction()
		return t.GetType() == FLOAT && fn != nil && fn.Body == nil
	case *CompoundExpression:
		return floatSubstSafe(t.Expr)
	case *Prefix:
		return t.Op == '-' && floatSubstSafe(t.Right)
	case *Binop:
		// A component read of a vector/rotation VARIABLE (v.x) loads an
		// already-narrow float32 component -- as safe to substitute as a
		// plain variable read.
		if t.Op == '.' {
			if base, ok := t.Left.(*LValue); ok && base.Expr == nil {
				return true
			}
		}
		return false
	case *Typecast:
		if t.Type != FLOAT {
			return false
		}
		switch inner := t.Value.(type) {
		case *StringConstant:
			return true
		case *IntConstant:
			return f32Exact(float64(inner.Val))
		default:
			if t.Value.GetType() == FLOAT {
				return floatSubstSafe(t.Value)
			}
		}
		return false
	}
	return false
}

// floatConsumerNarrows reports whether the value produced at position n
// flows DIRECTLY into a float32 narrowing boundary -- a (string) cast, a
// call argument, a plain assignment/initializer, a list element, a
// vector/rotation component, or a discarded expression statement (NOT a
// return, which SL may not narrow -- E-F5)
// -- looking up through parentheses, unary minus (exact) and no-op (float)
// casts.  When it does, splicing a wide float expression there is
// equivalent to SL's call-boundary narrowing, because the same narrowing
// happens at that consumer anyway; when it does not (the value feeds live
// arithmetic or a comparison), the difference is observable (D46).
// (integer) casts count as NOT narrowing: whether SL narrows before the
// int truncation is unverified (see slFloatToIntWide).
// blockStmtEmpty reports whether stmt contributes no code: an elided
// AStatement (Node == nil), an EmptyStatement, or a bare Block all of whose
// statements are themselves empty.
func blockStmtEmpty(stmt Statement) bool {
	switch t := stmt.(type) {
	case *EmptyStatement:
		return true
	case *AStatement:
		if t.Node == nil {
			return true
		}
		if b, ok := t.Node.(*Block); ok {
			return blockAllEmpty(b)
		}
	case *Block:
		return blockAllEmpty(t)
	}
	return false
}

func blockAllEmpty(b *Block) bool {
	for _, st := range b.Statements {
		if !blockStmtEmpty(st) {
			return false
		}
	}
	return true
}

// removeEmptyBlockStmts removes fully-empty nested bare blocks from b's
// statement list.  Returns true when it removed any.
func removeEmptyBlockStmts(b *Block) bool {
	changed := false
	out := b.Statements[:0]
	for _, st := range b.Statements {
		isBlock := false
		switch t := st.(type) {
		case *Block:
			isBlock = true
		case *AStatement:
			if _, ok := t.Node.(*Block); ok {
				isBlock = true
			}
		}
		if isBlock && blockStmtEmpty(st) {
			changed = true
			continue
		}
		out = append(out, st)
	}
	b.Statements = out
	return changed
}

// assignValueNarrows reports whether the VALUE of the float assignment b
// (`a = e`) is float32, or is discarded or itself narrowed by a store, so that
// folding e at the store changes nothing.  Measured in SL (V15 v15a cases
// 37-39 and S31 s31a, 100 of 100 readings in 3 of 3 runs each):
//
//   - a LOCAL variable or a PARAMETER: the value of `(a = e)` is the
//     unrounded double, while a holds float32.  `(a = big + one) - 16777216.0`
//     is 1.0.  So the fold is exact only when nothing reads the value at its
//     own width: an expression statement, the first or third clause of a
//     `for`, or one of floatConsumerNarrows's stores (a chained `b = (a = e)`,
//     a call argument, a list element, ...).
//   - a GLOBAL variable, or a vector or rotation COMPONENT (local or global):
//     the value is the rounded float32 the target holds.  `(G = big + one) -
//     16777216.0` and `(v.x = big + one) - 16777216.0` are 0.0.  The fold is
//     exact wherever the value goes.
//
// Anything else -- live arithmetic, a comparison, a `return`, a condition --
// answers false for a local, the safe direction: the fold is then not made.
func assignValueNarrows(b *Binop) bool {
	switch l := b.Left.(type) {
	case *Binop:
		if l.Op == '.' {
			return true
		}
	case *LValue:
		if l.Expr == nil && isGlobalVar(l) {
			return true
		}
	}
	n := Node(b)
	for {
		if c, ok := n.Parent().(*CompoundExpression); ok {
			n = c
			continue
		}
		break
	}
	p := n.Parent()
	if l, ok := p.(*ExprList); ok {
		n, p = l, l.Parent()
	}
	if f, ok := p.(*For); ok {
		return n == Node(f.Expr1) || n == Node(f.Expr3)
	}
	return floatConsumerNarrows(b)
}

// assignValueIsRight reports whether the VALUE of the used float assignment b
// (`x = r`) may be replaced by r alone, as elideAssignments does when it drops
// the store, without changing that value beyond what the mode allows.  The
// split is assignValueNarrows's, measured in SL (S31 s31a):
//
//   - a LOCAL variable or a PARAMETER: the value of `(x = r)` is r unrounded,
//     so r is that value exactly, in every mode, whatever r is.
//   - a GLOBAL, or a vector or rotation COMPONENT: the value is r rounded to
//     float32, so r alone is the same value only when r is float32 already
//     (floatSubstSafe).  Otherwise dropping the store widens the value, which
//     `#pragma keep-precision` refuses.  By default it is a last-bits change
//     when r is a constant that rounds to a normal float32 (f32Rounds); any
//     other r may overflow to an infinity or underflow to zero at the store,
//     which is not a last-bits change, so it is refused in both modes.
//
// elideAssignments itself only ever asks about a local or a parameter today --
// it is run for those, and only for a plain variable target -- so the second
// arm is the rule for a future caller, not a path any input reaches.
func assignValueIsRight(lex *yyLex, b *Binop) bool {
	lv, ok := b.Left.(*LValue)
	if ok && lv.Expr == nil && !isGlobalVar(lv) {
		return true
	}
	if floatSubstSafe(b.Right) {
		return true
	}
	v, ok := evalFloatWide(b.Right)
	return ok && (f32Exact(v) || f32Rounds(lex, v))
}

func floatConsumerNarrows(n Node) bool {
	for n != nil {
		p := n.Parent()
		switch t := p.(type) {
		case *CompoundExpression:
			n = p
			continue
		case *Prefix:
			if t.Op == '-' {
				n = p
				continue
			}
			return false
		case *Typecast:
			if t.Type == FLOAT {
				n = p // no-op cast: the real consumer is above
				continue
			}
			return t.Type == STRING || t.Type == LIST
		case *Call:
			return true
		case *VariableDecl, *List, *Vector, *Quaternion:
			return true
		case *Binop:
			// Only the RHS of a plain assignment narrows; every other
			// Binop position is live arithmetic/comparison.
			return t.Op == '=' && Expression(t.Right) == n
		case *AStatement:
			return true // expression statement: value discarded
		}
		return false
	}
	return false
}
