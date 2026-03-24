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
	KInt      Kind = iota
	KFloat
	KString
	KKey
	KList
	KVector
	KRotation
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

func IntVal(v int32) Value    { return Value{kind: KInt, ival: v} }
func FloatVal(v float64) Value { return Value{kind: KFloat, fval: v} }
func StringVal(v string) Value { return Value{kind: KString, sval: v} }
func KeyVal(v string) Value    { return Value{kind: KKey, sval: v} }
func ListVal(v []Value) Value {
	if v == nil {
		v = []Value{}
	}
	return Value{kind: KList, lval: v}
}
func VectorVal(x, y, z float64) Value {
	return Value{kind: KVector, vval: [3]float64{x, y, z}}
}
func RotationVal(x, y, z, s float64) Value {
	return Value{kind: KRotation, rval: [4]float64{x, y, z, s}}
}

func (v Value) Kind() Kind { return v.kind }

func (v Value) IVal() int32    { return v.ival }
func (v Value) FVal() float64  { return v.fval }
func (v Value) SVal() string   { return v.sval }
func (v Value) LVal() []Value  { return v.lval }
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

// KindFromKeyWord converts a script.KeyWord type to a Kind.
func KindFromKeyWord(kw script.KeyWord) Kind {
	switch kw {
	case script.FLOAT:
		return KFloat
	case script.STRING:
		return KString
	case script.LLKEY:
		return KKey
	case script.LIST:
		return KList
	case script.VECTOR:
		return KVector
	case script.QUATERNION:
		return KRotation
	default:
		return KInt
	}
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

func (v Value) ToInt() Value {
	switch v.kind {
	case KInt:
		return v
	case KFloat:
		return IntVal(int32(v.fval))
	case KString, KKey:
		s := strings.TrimSpace(v.sval)
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			n, err := strconv.ParseInt(s[2:], 16, 64)
			if err != nil {
				return IntVal(0)
			}
			return IntVal(int32(n))
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err == nil {
			return IntVal(int32(n))
		}
		f, err := strconv.ParseFloat(s, 64)
		if err == nil {
			return IntVal(int32(f))
		}
		return IntVal(0)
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
		f, err := strconv.ParseFloat(strings.TrimSpace(v.sval), 64)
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
				x, _ := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
				y, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
				z, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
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
				x, _ := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
				y, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
				z, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
				sv, _ := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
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
	f := fv.ToFloat().fval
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
		var parts []string
		for _, e := range v.lval {
			parts = append(parts, e.String())
		}
		return strings.Join(parts, ", ")
	case KVector:
		return fmt.Sprintf("<%s, %s, %s>",
			formatFloat(v.vval[0]), formatFloat(v.vval[1]), formatFloat(v.vval[2]))
	case KRotation:
		return fmt.Sprintf("<%s, %s, %s, %s>",
			formatFloat(v.rval[0]), formatFloat(v.rval[1]),
			formatFloat(v.rval[2]), formatFloat(v.rval[3]))
	}
	return ""
}

func formatFloat(f float64) string {
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	if math.IsNaN(f) {
		return "NaN"
	}
	// Use float32 precision like LSL
	s := strconv.FormatFloat(float64(float32(f)), 'f', 6, 32)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		if strings.HasSuffix(s, ".") {
			s += "0"
		}
	}
	return s
}
