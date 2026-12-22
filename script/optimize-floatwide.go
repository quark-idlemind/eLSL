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
//     conversion (each measured in SL, V15);
//   - a user function's RETURN is not a float32 slot, and its width is not
//     the script's to choose: SL hands the caller either width (measured,
//     E-F5 and C109: `float third() { return 1.0 / 3; }` gives
//     third() * 3.0 == 1.0; S28: a tiny `return a + 1.0;` came back narrow),
//     an integer-typed return included.  Under keep-precision a return expression therefore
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
// and floatSubstOK lets a store go where its value stays in range (S32).  The
// rounding a fold MODELS (foldFloatBoundary and the rest at a store) is the
// same in both modes.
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

// floatSubstOK is the guard of an optimization that would drop a float32 store
// of e, or add one: a substitution, an inline's argument temp, a list-element
// fold.  Under `#pragma keep-precision` the store must not be able to change
// e at all (floatSubstSafe).  By default (S29) it may change e's last bits,
// and nothing more (floatStoreInRange, S32): a store of a run-time double past
// float32's range makes it an infinity, a denormal or zero in SL, so dropping
// that store turns SL's Infinity into a finite number (S32 s32a).
func floatSubstOK(lex *yyLex, e Expression) bool {
	if floatSubstSafe(e) {
		return true
	}
	return !lex.keepPrecision() && floatStoreInRange(e)
}

// f32StoreMax bounds the magnitudes a float32 store rounds to a finite value.
// The store rounds to an infinity from 2^128 - 2^103, halfway between
// math.MaxFloat32 (2^128 - 2^104) and 2^128; this stops 2^102 short of that, a
// margin of 2^-26 relative that the few float64 roundings floatMag makes in a
// bound cannot use up.
const f32StoreMax = math.MaxFloat32 + 0x1p102

// floatStoreInRange reports whether a float32 store of e's value changes it in
// its last bits at most (S32), assuming the run-time floats e reads have sane
// magnitudes (saneLeaf): the value, if finite, is below f32StoreMax in
// magnitude, so it cannot overflow to an infinity, and it cannot underflow, so
// it is zero, at least 2^-126 (the least normal float32), or an exact multiple
// of 2^-149 (then the store keeps it: a denormal that is a float32 already).
//
// An infinity or a NaN that e reads passes through e the same with or without
// the store, and a store leaves an infinity or a NaN as it is, so only finite
// operands are bounded.  floatMag does the bounding; e is refused where it
// cannot bound it.
func floatStoreInRange(e Expression) bool {
	m, ok := floatMag(e, saneLeaf)
	return ok && m.storeInRange()
}

// fmag is what floatMag knows of a float expression's finite values v:
//
//	hi    |v| <= hi
//	lo    |v| >= lo unless v is 0
//	nz    v is never 0
//	grid  v is an integer multiple of grid, a power of two (0 when unknown)
//	f32   v is a float32, so also a multiple of its own float32 ulp
//	sane  v is computed from a saneLeaf, so a sum that nearly cancels is
//	      taken to be 0 or sane itself (magSum)
//
// The grid survives float64 rounding: a value on grid g rounds to a double whose
// ulp is g or coarser, or does not round at all, so the double is on grid g as
// well.  That is what lets a sum of float32 values pass: each is a multiple of
// 2^-149, so any sum or difference of them is, and a tiny one is an exact
// float32 denormal that a store keeps.
type fmag struct {
	hi, lo, grid  float64
	nz, f32, sane bool
}

// f32Leaf is a float32 value of unknown magnitude: a float variable, a
// built-in's result, a component read.  Every float32 is a multiple of 2^-149.
var f32Leaf = fmag{hi: math.MaxFloat32, lo: 0x1p-149, grid: 0x1p-149, f32: true}

// saneLeaf is a float32 run-time value as the default optimizer assumes it to
// be: zero, or between 2^-60 and 2^60 in magnitude (about 8.7e-19 to 1.2e18).
// It is an assumption, not a fact -- a variable can hold any float32 -- made
// for the same reason the default ignores a float's last bits (S29): a script
// whose values come within a few products of float32's limits is as rare as
// one that relies on a Math Error, and refusing every `x * y` and `x * 0.5`
// for its sake cost real scripts their substitutions (S32's corpus run).  A
// constant is still bounded by its value, so `a * 1e30` and `t * 1e-30` keep
// their stores.  A float32 of at least 2^-60 is a multiple of 2^-83, its ulp
// there.  `#pragma keep-precision` does not use this; it asks floatSubstSafe.
var saneLeaf = fmag{hi: 0x1p60, lo: 0x1p-60, grid: 0x1p-83, f32: true, sane: true}

// intLeaf is an integer of unknown value, converted exactly to float.
var intLeaf = fmag{hi: 0x1p31, lo: 1, grid: 1}

// lowBit is the largest power of two that v (finite, nonzero) is a multiple of.
func lowBit(v float64) float64 {
	frac, exp := math.Frexp(math.Abs(v)) // v = frac * 2^exp, frac in [0.5, 1)
	m := uint64(frac * (1 << 53))        // exact: frac has at most 53 bits
	tz := 0
	for m&1 == 0 {
		m >>= 1
		tz++
	}
	return math.Ldexp(1, exp-53+tz)
}

// constMag is the fmag of the single value v.
func constMag(v float64) fmag {
	if v == 0 {
		return fmag{hi: 0, lo: math.Inf(1), grid: math.Inf(1), f32: true}
	}
	a := math.Abs(v)
	return fmag{hi: a, lo: a, grid: lowBit(v), nz: true, f32: f32Exact(v)}
}

// gridAbove is the grid of m's values that exceed x > 0 in magnitude.  A
// float32 above x has at least x's float32 exponent, so its ulp is at least
// 2^(exponent - 23).
func (m fmag) gridAbove(x float64) float64 {
	if !m.f32 {
		return m.grid
	}
	_, exp := math.Frexp(x) // x = frac * 2^exp, frac in [0.5, 1)
	return math.Max(m.grid, math.Ldexp(1, exp-1-23))
}

// floatMag bounds the values of the float or integer expression e for
// floatStoreInRange.  ok is false where it cannot: a user function's result
// (which may be any double), a vector product, an assignment that is not a
// plain `=`, and anything else not listed.  The leaves are float32 values of
// unknown magnitude (leaf: f32Leaf for every float32, saneLeaf for the
// default's assumption), integers (intLeaf) and constants; `-`, parentheses
// and a no-op (float) cast keep the bounds, and `+`, `-`, `*` and `/` combine
// them.
func floatMag(e Expression, leaf fmag) (fmag, bool) {
	if !isConstant(e) {
		if c := constEval(e); c != nil && isConstant(c) {
			return floatMag(c, leaf)
		}
	}
	if e.GetType() == INTEGER {
		if ic, ok := e.(*IntConstant); ok {
			return constMag(float64(ic.Val)), true
		}
		// An integer expression's value is an int32, whatever it computes.
		return intLeaf, true
	}
	if e.GetType() != FLOAT {
		return fmag{}, false
	}
	switch t := e.(type) {
	case *FloatConstant:
		return constMag(t.Val), true
	case *LValue:
		if t.Expr != nil {
			return floatMag(t.Expr, leaf)
		}
		return leaf, true
	case *Call:
		if t.Expr != nil {
			return floatMag(t.Expr, leaf)
		}
		if fn := t.GetFunction(); fn != nil && fn.Body == nil {
			return leaf, true // a built-in's float result is float32
		}
		return fmag{}, false
	case *CompoundExpression:
		return floatMag(t.Expr, leaf)
	case *Postfix:
		// `f++` and `f--` hand on the old value, which was stored.
		return leaf, true
	case *Prefix:
		switch t.Op {
		case '-':
			return floatMag(t.Right, leaf)
		case INC_OP, DEC_OP:
			// For a local or a parameter the value is f + 1.0 unrounded (S31).
			return magSum(leaf, constMag(1)), true
		}
		return fmag{}, false
	case *Typecast:
		switch t.Value.GetType() {
		case FLOAT, INTEGER:
			return floatMag(t.Value, leaf) // a no-op cast, or an exact conversion
		case STRING:
			return leaf, true // parses to float32
		}
		return fmag{}, false
	case *Binop:
		switch t.Op {
		case '.':
			if isVariableBase(t.Left) {
				return leaf, true // a component is float32
			}
			return fmag{}, false
		case '=':
			// The value of `(a = r)` is r for a local or a parameter, and the
			// float32 stored for a global or a component (S31).
			if lv, ok := t.Left.(*LValue); ok && lv.Expr == nil && !isGlobalVar(lv) {
				return floatMag(t.Right, leaf)
			}
			return leaf, true
		case '+', '-', '*', '/':
		default:
			return fmag{}, false
		}
		if !isScalarNum(t.Left) || !isScalarNum(t.Right) {
			return fmag{}, false // a vector or rotation operand
		}
		a, ok := floatMag(t.Left, leaf)
		if !ok {
			return fmag{}, false
		}
		b, ok := floatMag(t.Right, leaf)
		if !ok {
			return fmag{}, false
		}
		return magBinop(t.Op, a, b)
	}
	return fmag{}, false
}

// magBinop bounds `a op b` for op one of + - * /.
func magBinop(op KeyWord, a, b fmag) (fmag, bool) {
	switch {
	case op == '/' && b.hi == 0:
		return fmag{}, false // always a division by zero
	case (op == '+' || op == '-') && a.hi == 0:
		return b, true // 0 + b, or 0 - b, which is -b
	case (op == '+' || op == '-') && b.hi == 0:
		return a, true
	case op == '+' || op == '-':
		return magSum(a, b), true
	case a.hi == 0 || b.hi == 0:
		return constMag(0), true // a product or a quotient of zero
	case op == '*':
		return fmag{hi: a.hi * b.hi, lo: a.lo * b.lo, grid: a.grid * b.grid, nz: a.nz && b.nz, sane: a.sane || b.sane}, true
	}
	return fmag{hi: a.hi / b.lo, lo: a.lo / b.hi, nz: a.nz, sane: a.sane || b.sane}, true
}

// storeInRange is floatStoreInRange's test on the bounds alone.
func (m fmag) storeInRange() bool {
	return m.hi <= f32StoreMax && (m.lo >= 0x1p-126 || m.grid >= 0x1p-149)
}

// isScalarNum reports whether e is a float or an integer.
func isScalarNum(e Expression) bool {
	t := e.GetType()
	return t == FLOAT || t == INTEGER
}

// magSum bounds a sum or difference s of a and b.  Where one of them can be 0,
// s can be the other.  Otherwise, with M the larger of their lower bounds, s is
// at least M/2, or else both a and b exceed M/2 and nearly cancel, and then s
// is a nonzero multiple of their grid above M/2 -- for float32 operands, a
// float32 ulp at M/2, which is what keeps `x + 48.0` (2^-19 at least) from
// counting as a value that can underflow.
//
// Where a or b is sane, the default's assumption covers the cancelling case
// too: a run-time difference that nearly cancels is taken to be 0 or at least
// 2^-60, like the values it is computed from.  Without that, `x * 0.5 - (x *
// y) * 0.25` (whose operands are on no float32 grid) could not be bounded away
// from zero.  It assumes nothing about a value a constant scales down: `t *
// 1e-30` still has lo near 1e-48.
func magSum(a, b fmag) fmag {
	m := math.Max(a.lo, b.lo)
	cancel := math.Min(a.gridAbove(m/2), b.gridAbove(m/2))
	sane := a.sane || b.sane
	if sane {
		cancel = math.Max(cancel, 0x1p-60)
	}
	lo := math.Min(m/2, cancel)
	if !a.nz {
		lo = math.Min(lo, b.lo)
	}
	if !b.nz {
		lo = math.Min(lo, a.lo)
	}
	return fmag{hi: a.hi + b.hi, lo: lo, grid: math.Min(a.grid, b.grid), sane: sane}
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

// isVariableBase reports whether e, the base of a component access, is a
// variable once any inlining overlay is looked through.  Its component is then
// a float32.  A base that is an expression is not: the component of a literal
// `<a * b, 0, 0>` may be folded to a wide `a * b`.
func isVariableBase(e Expression) bool {
	_, ok := unwrapInlineExpr(e).(*LValue)
	return ok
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
			return isVariableBase(t.Left)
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
