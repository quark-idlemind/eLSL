package simulator

import (
	"fmt"
	"strings"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator/lsl"
)

// Kind is the runtime type tag for a Value.
type Kind int

const (
	KInt      = Kind(script.INTEGER)
	KFloat    = Kind(script.FLOAT)
	KString   = Kind(script.STRING)
	KKey      = Kind(script.LLKEY)
	KList     = Kind(script.LIST)
	KVector   = Kind(script.VECTOR)
	KRotation = Kind(script.QUATERNION)
)

// Value is a discriminated union for all LSL runtime types.
type Value struct {
	kind Kind
	ival int32
	fval float64
	sval string
	lval []Value
	vval [3]float64 // x, y, z
	rval [4]float64 // x, y, z, s

	// null marks the NULL a string, key or list local holds when a jump skipped
	// its declaration (D61, defineSkipped).  It is copied like any value; most
	// uses of it halt the script (checkNullOperand, IsTrue, mustNotBeNull).
	null bool
}

// f32 rounds a float64 to the nearest IEEE-754 single-precision value (kept
// in a float64 for storage).  An LSL float -- and every component of an LSL
// vector or rotation -- is STORED as a 32-bit float in Second Life, but
// Mono evaluates float ARITHMETIC at double precision on its evaluation
// stack, narrowing only when a value is written into a float32 slot
// (assignment, list element, vector component, call argument, (string)
// conversion; NOT a user function's float return, E-F5) -- D46, bit-proven
// in-world 2026-07-09.  FloatVal
// (narrowing) therefore models a STORE, while WideFloatVal carries an
// expression intermediate at full double precision.
func f32(v float64) float64 { return float64(float32(v)) }

func IntVal(v int32) Value     { return Value{kind: KInt, ival: v} }
func FloatVal(v float64) Value { return Value{kind: KFloat, fval: f32(v)} }

// WideFloatVal is FloatVal WITHOUT the float32 narrowing: the value of a
// float expression intermediate on Mono's evaluation stack.
func WideFloatVal(v float64) Value { return Value{kind: KFloat, fval: v} }
func StringVal(v string) Value     { return Value{kind: KString, sval: v} }
func KeyVal(v string) Value        { return Value{kind: KKey, sval: v} }
func ListVal(v []Value) Value {
	if v == nil {
		v = []Value{}
	}
	return Value{kind: KList, lval: v}
}
func VectorVal(x, y, z float64) Value {
	return Value{kind: KVector, vval: [3]float64{f32(x), f32(y), f32(z)}}
}
func RotationVal(x, y, z, s float64) Value {
	return Value{kind: KRotation, rval: [4]float64{f32(x), f32(y), f32(z), f32(s)}}
}

func (v Value) Kind() Kind { return v.kind }

func (v Value) IVal() int32      { return v.ival }
func (v Value) FVal() float64    { return v.fval }
func (v Value) SVal() string     { return v.sval }
func (v Value) LVal() []Value    { return v.lval }
func (v Value) VVal() [3]float64 { return v.vval }
func (v Value) RVal() [4]float64 { return v.rval }

// IsTrue returns the LSL boolean interpretation of a value.
func (v Value) IsTrue() bool {
	switch v.kind {
	case KInt:
		return v.ival != 0
	case KFloat:
		return v.fval != 0
	case KString:
		return v.null || v.sval != ""
	case KKey:
		v.mustNotBeNull()
		return isValidNonNullUUID(v.sval)
	case KList:
		v.mustNotBeNull()
		return len(v.lval) != 0
	case KVector:
		return v.vval != [3]float64{}
	case KRotation:
		return v.rval != [4]float64{0, 0, 0, 1}
	}
	return false
}

// mustNotBeNull halts the script if v is NULL.
func (v Value) mustNotBeNull() {
	if v.null {
		panic(nullReference)
	}
}

// isValidNonNullUUID reports whether s is a syntactically valid UUID
// (8-4-4-4-12 hex digits) and not NULL_KEY.  SL's "if (key)" truthiness test
// requires both.
func isValidNonNullUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !isHexDigit(byte(c)) {
				return false
			}
		}
	}
	return s != NullKey
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// ZeroValue returns the LSL zero value for the given script type.
func ZeroValue(kw script.KeyWord) Value {
	switch kw {
	case script.INTEGER:
		return IntVal(0)
	case script.FLOAT:
		return FloatVal(0)
	case script.STRING:
		return StringVal("")
	case script.LLKEY:
		// An uninitialized key is the EMPTY string, not NULL_KEY (verified
		// live 2026-07-01, sl_bench/verify-sim-review.lsl P1: llStringLength
		// ((string)k) == 0 and (k == NULL_KEY) == 0).
		return KeyVal("")
	case script.LIST:
		return ListVal(nil)
	case script.VECTOR:
		return VectorVal(0, 0, 0)
	case script.QUATERNION:
		return RotationVal(0, 0, 0, 1)
	default:
		return IntVal(0)
	}
}

// Cast converts v to the given LSL type.
func (v Value) Cast(kw script.KeyWord) Value {
	if v.null {
		switch {
		case v.kind != KList && (kw == script.STRING || kw == script.LLKEY):
			return Value{kind: Kind(kw), null: true}
		case kw != script.LIST:
			panic(nullReference)
		}
	}
	switch kw {
	case script.INTEGER:
		return v.ToInt()
	case script.FLOAT:
		return v.ToFloat()
	case script.STRING:
		return StringVal(v.String())
	case script.LLKEY:
		return KeyVal(v.String())
	case script.LIST:
		if v.kind == KList {
			return v
		}
		return ListVal([]Value{v})
	case script.VECTOR:
		return v.ToVector()
	case script.QUATERNION:
		return v.ToRotation()
	}
	return v
}

// coerce applies the implicit conversions LSL performs when a value is
// stored into a slot of the given runtime kind: at assignment, declaration
// init, parameter binding, and return.  Besides int->float promotion, LSL
// also implicitly converts string<->key at those points -- the runtime type
// matters because list elements keep their type and llListFindList is
// type-strict (probed in-world, Fix-Plan.md item 2.17).  Every other type
// mismatch is rejected at compile time, so values of any other kind are
// returned unchanged.
func coerce(v Value, target Kind) Value {
	if target == KFloat && v.kind == KInt {
		// int -> float32 slot: exact double conversion, then the store
		// narrowing below.
		v = v.ToFloat()
	}
	if target == KFloat && v.kind == KFloat {
		// Every coerce site is a float32 STORE (assignment, declaration
		// init, parameter binding; NOT a float return, see callFunction):
		// narrow a wide expression intermediate exactly as SL does (D46).
		return FloatVal(v.fval)
	}
	if target == KInt && v.kind == KFloat {
		// A float result stored into an integer slot: only reachable through
		// `integer i; i *= f;` (SL's one integer/float compound assign).  SL
		// computes (integer)(f * i), truncating toward zero -- ToInt does exactly
		// that (and saturates on overflow, per SLFloatToInt).
		return v.ToInt()
	}
	if target == KKey && v.kind == KString || target == KString && v.kind == KKey {
		v.kind = target
	}
	return v
}

func (v Value) ToInt() Value {
	switch v.kind {
	case KInt:
		return v
	case KFloat:
		// Go's out-of-range float->int32 conversion is implementation-
		// defined (clamps on amd64); SL saturates to INT_MIN instead
		// (Report2 E9 / Report3, sl_bench/verify-int32max-float.lsl).
		return IntVal(int32(lsl.SLFloatToInt(lsl.Float(v.fval))))
	case KString, KKey:
		return IntVal(lsl.ParseLSLInt(v.sval))
	}
	return IntVal(0)
}

func (v Value) ToFloat() Value {
	switch v.kind {
	case KFloat:
		// (float) of a float is a NO-OP -- it does NOT narrow a wide
		// intermediate (bit-proven, D46 boundary-semantics addendum).
		return v
	case KInt:
		// int -> float mid-expression is an EXACT double (the bit-proven
		// reason `16777217.0 == (float)16777217` is FALSE in-world); the
		// narrowing happens at a store (coerce), not here.
		return WideFloatVal(float64(v.ival))
	case KString, KKey:
		// ParseLSLFloat rounds to float32 (SL's cast is single precision);
		// FloatVal then stores it unchanged.
		return FloatVal(float64(lsl.ParseLSLFloat(v.sval)))
	}
	return FloatVal(0)
}

func (v Value) ToVector() Value {
	if v.kind == KVector {
		return v
	}
	if v.kind == KString || v.kind == KKey {
		// The strict-prefix cast grammar lives in lsl.AsVector (see
		// lsl.parseComponents for the in-world-verified rules).
		w := lsl.AsVector(lsl.String(v.sval))
		return VectorVal(float64(w.X), float64(w.Y), float64(w.Z))
	}
	return VectorVal(0, 0, 0)
}

func (v Value) ToRotation() Value {
	if v.kind == KRotation {
		return v
	}
	if v.kind == KString || v.kind == KKey {
		w := lsl.AsQuaternion(lsl.String(v.sval))
		return RotationVal(float64(w.X), float64(w.Y), float64(w.Z), float64(w.S))
	}
	return RotationVal(0, 0, 0, 1)
}

// GetField reads a component field (x/y/z/s) from a vector or rotation.
func (v Value) GetField(field string) Value {
	switch v.kind {
	case KVector:
		switch field {
		case "x":
			return FloatVal(v.vval[0])
		case "y":
			return FloatVal(v.vval[1])
		case "z":
			return FloatVal(v.vval[2])
		}
	case KRotation:
		switch field {
		case "x":
			return FloatVal(v.rval[0])
		case "y":
			return FloatVal(v.rval[1])
		case "z":
			return FloatVal(v.rval[2])
		case "s":
			return FloatVal(v.rval[3])
		}
	}
	panic(fmt.Sprintf("no field %s on %v", field, v.kind))
}

// WithField returns a copy of v with the named field replaced by fv.
func (v Value) WithField(field string, fv Value) Value {
	f := f32(fv.ToFloat().fval)
	switch v.kind {
	case KVector:
		nv := v
		switch field {
		case "x":
			nv.vval[0] = f
		case "y":
			nv.vval[1] = f
		case "z":
			nv.vval[2] = f
		default:
			panic(fmt.Sprintf("no field %s on vector", field))
		}
		return nv
	case KRotation:
		nv := v
		switch field {
		case "x":
			nv.rval[0] = f
		case "y":
			nv.rval[1] = f
		case "z":
			nv.rval[2] = f
		case "s":
			nv.rval[3] = f
		default:
			panic(fmt.Sprintf("no field %s on rotation", field))
		}
		return nv
	}
	panic(fmt.Sprintf("cannot set field %s on kind %v", field, v.kind))
}

// String returns the LSL string representation of a value.
func (v Value) String() string {
	switch v.kind {
	case KInt:
		return fmt.Sprintf("%d", v.ival)
	case KFloat:
		// The (string) conversion narrows FIRST (its helper takes a float32
		// parameter -- bit-proven, D46), then formats.
		return formatFloat(f32(v.fval))
	case KString:
		return v.sval
	case KKey:
		return v.sval
	case KList:
		// LSL's (string) cast concatenates element strings with NO separator.
		var parts []string
		for _, e := range v.lval {
			parts = append(parts, e.listElementString())
		}
		return strings.Join(parts, "")
	case KVector:
		// Vector/rotation components stringify with 5 decimals (a lone float uses 6).
		return fmt.Sprintf("<%s, %s, %s>",
			formatFloatPrec(v.vval[0], 5), formatFloatPrec(v.vval[1], 5), formatFloatPrec(v.vval[2], 5))
	case KRotation:
		return fmt.Sprintf("<%s, %s, %s, %s>",
			formatFloatPrec(v.rval[0], 5), formatFloatPrec(v.rval[1], 5),
			formatFloatPrec(v.rval[2], 5), formatFloatPrec(v.rval[3], 5))
	}
	return ""
}

// listElementString renders a value as it appears INSIDE a (string)list cast,
// which is identical to String() except that vector and rotation elements use
// 6 decimals, not the bare-cast 5 (D2; verified live 2026-06-20,
// explore/exp-d2-verify.lsl: (string)[<1.0/3.0,2.0/3.0,0.0>] ==
// "<0.333333, 0.666667, 0.000000>" while bare (string)v == "<0.33333, ...>").
// This matches the 6-decimal form the list functions (llList2CSV,
// llDumpList2String, llList2String) already use.
func (v Value) listElementString() string {
	switch v.kind {
	case KVector:
		return fmt.Sprintf("<%s, %s, %s>",
			formatFloat(v.vval[0]), formatFloat(v.vval[1]), formatFloat(v.vval[2]))
	case KRotation:
		return fmt.Sprintf("<%s, %s, %s, %s>",
			formatFloat(v.rval[0]), formatFloat(v.rval[1]),
			formatFloat(v.rval[2]), formatFloat(v.rval[3]))
	}
	return v.String()
}

func formatFloat(f float64) string {
	return formatFloatPrec(f, 6)
}

// formatFloatPrec formats f the way Second Life's (string) cast does; see
// lsl.FormatFloatPrec for the full G7 explanation.
func formatFloatPrec(f float64, prec int) string {
	return lsl.FormatFloatPrec(f, prec)
}
