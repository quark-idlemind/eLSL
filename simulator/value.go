package simulator

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/quark-idlemind/elsl/script"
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
}

// f32 rounds a float64 to the nearest IEEE-754 single-precision value (kept in
// a float64 for storage).  An LSL float -- and every component of an LSL vector
// or rotation -- is a 32-bit float in Second Life, so all float values stored
// in a Value pass through here.  This makes the simulator's stored values, and
// therefore the +/-/* arithmetic built on them, round to single precision
// exactly as SL's Mono runtime does.
func f32(v float64) float64 { return float64(float32(v)) }

func IntVal(v int32) Value     { return Value{kind: KInt, ival: v} }
func FloatVal(v float64) Value { return Value{kind: KFloat, fval: f32(v)} }
func StringVal(v string) Value { return Value{kind: KString, sval: v} }
func KeyVal(v string) Value    { return Value{kind: KKey, sval: v} }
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
	case KString, KKey:
		return v.sval != ""
	case KList:
		return len(v.lval) != 0
	case KVector:
		return v.vval != [3]float64{}
	case KRotation:
		return v.rval != [4]float64{0, 0, 0, 1}
	}
	return false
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
		return KeyVal("00000000-0000-0000-0000-000000000000")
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

// coerce applies the implicit conversion LSL performs when a value is stored
// into a slot of the given runtime kind.  The only implicit promotion LSL does
// is integer -> float (e.g. `float f = 5;`, `f = 5;`, passing an int to a float
// parameter, or returning an int from a float function).  Every other type
// mismatch is rejected at compile time, so values of any other kind are
// returned unchanged.
func coerce(v Value, target Kind) Value {
	if target == KFloat && v.kind == KInt {
		return v.ToFloat()
	}
	return v
}

// parseLSLInt mimics LSL's (integer)"..." cast: skip leading whitespace, an
// optional sign, then either 0x-prefixed hex digits or decimal digits, stopping
// at the first character that isn't valid (so "12abc" -> 12).  No valid digits
// yields 0.  Unlike strconv, trailing junk is tolerated rather than an error.
func parseLSLInt(s string) int32 {
	s = strings.TrimSpace(s)
	i := 0
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	var n int64
	if i+1 < len(s) && s[i] == '0' && (s[i+1] == 'x' || s[i+1] == 'X') {
		j := i + 2
		for j < len(s) && isHexDigit(s[j]) {
			j++
		}
		if j > i+2 {
			n, _ = strconv.ParseInt(s[i+2:j], 16, 64)
		}
	} else {
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j > i {
			n, _ = strconv.ParseInt(s[i:j], 10, 64)
		}
	}
	if neg {
		n = -n
	}
	return int32(n)
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func (v Value) ToInt() Value {
	switch v.kind {
	case KInt:
		return v
	case KFloat:
		return IntVal(int32(v.fval))
	case KString, KKey:
		return IntVal(parseLSLInt(v.sval))
	}
	return IntVal(0)
}

func (v Value) ToFloat() Value {
	switch v.kind {
	case KFloat:
		return v
	case KInt:
		return FloatVal(float64(v.ival))
	case KString, KKey:
		// bitSize 32 so the parse rounds the decimal to the nearest float32
		// directly (SL's (float)"..." cast is single precision); FloatVal then
		// stores it unchanged.
		f, err := strconv.ParseFloat(strings.TrimSpace(v.sval), 32)
		if err != nil {
			return FloatVal(0)
		}
		return FloatVal(f)
	}
	return FloatVal(0)
}

func (v Value) ToVector() Value {
	if v.kind == KVector {
		return v
	}
	if v.kind == KString || v.kind == KKey {
		s := strings.TrimSpace(v.sval)
		if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
			s = s[1 : len(s)-1]
			parts := strings.SplitN(s, ",", 3)
			if len(parts) == 3 {
				x, _ := strconv.ParseFloat(strings.TrimSpace(parts[0]), 32)
				y, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 32)
				z, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 32)
				return VectorVal(x, y, z)
			}
		}
	}
	return VectorVal(0, 0, 0)
}

func (v Value) ToRotation() Value {
	if v.kind == KRotation {
		return v
	}
	if v.kind == KString || v.kind == KKey {
		s := strings.TrimSpace(v.sval)
		if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
			s = s[1 : len(s)-1]
			parts := strings.SplitN(s, ",", 4)
			if len(parts) == 4 {
				x, _ := strconv.ParseFloat(strings.TrimSpace(parts[0]), 32)
				y, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 32)
				z, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 32)
				sv, _ := strconv.ParseFloat(strings.TrimSpace(parts[3]), 32)
				return RotationVal(x, y, z, sv)
			}
		}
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
		return formatFloat(v.fval)
	case KString:
		return v.sval
	case KKey:
		return v.sval
	case KList:
		// LSL's (string) cast concatenates element strings with NO separator.
		var parts []string
		for _, e := range v.lval {
			parts = append(parts, e.String())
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

func formatFloat(f float64) string {
	return formatFloatPrec(f, 6)
}

// formatFloatPrec formats f the way Second Life's (string) cast does: with prec
// decimal places (6 for a lone float, 5 for a vector/rotation component) but
// only 7 significant digits of precision.  SL runs on Mono, whose
// float.ToString() keeps 7 significant digits (G7), so a value whose integer
// part already has 7+ digits is rounded there before the decimals are filled in
// -- e.g. (string)16777216.0 is "16777220.000000", not "16777216.000000", and
// (string)1234.56775 is "1234.568000".  We reproduce that by rounding to 7
// significant digits first, then formatting to prec decimal places.
func formatFloatPrec(f float64, prec int) string {
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	if math.IsNaN(f) {
		return "NaN"
	}
	g7, _ := strconv.ParseFloat(strconv.FormatFloat(float64(float32(f)), 'g', 7, 32), 64)
	return strconv.FormatFloat(g7, 'f', prec, 64)
}
