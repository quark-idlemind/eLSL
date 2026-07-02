package lsl

import (
	"fmt"
	"math"
)

type (
	Float   float32
	Integer int32
	String  string
	Key     string
	List    []any
	Vector  struct {
		X Float
		Y Float
		Z Float
	}
	Quaternion struct {
		X Float
		Y Float
		Z Float
		S Float
	}
	Rotation = Quaternion
)

// SLFloatToInt converts f to an Integer the way SL's Mono VM does for
// (integer) casts and llFloor/llCeil/llRound: NaN or any value outside the
// int32 range yields INT_MIN (-2147483648).  Go's out-of-range float->int
// conversion is implementation-defined (and on amd64 clamps to the type's
// max/min instead, e.g. yielding 2147483647 for 2^31), so it must not be
// used directly for these conversions (mirrors lslparse's slFloatToInt,
// Report2 E9 / Report3, sl_bench/verify-int32max-float.lsl).
func SLFloatToInt(f Float) Integer {
	g := float64(f)
	if math.IsNaN(g) || g < -2147483648 || g >= 2147483648 {
		return -2147483648
	}
	return Integer(g)
}

// AsInteger converts an LSL value (any of the LSL types) to Integer.  String
// values prefix-parse like (integer)"..." in SL (see ParseLSLInt); Key values
// do not convert (UNPROBED but matches current sim behavior, Fix-Plan.md 2.10).
func AsInteger(v any) Integer {
	switch x := v.(type) {
	case Integer:
		return x
	case Float:
		return SLFloatToInt(x)
	case String:
		return Integer(ParseLSLInt(string(x)))
	case Key:
		return 0
	}
	return 0
}

// AsFloat converts an LSL value to Float.  String values prefix-parse like
// (float)"..." in SL (see ParseLSLFloat); Key values do not convert.
func AsFloat(v any) Float {
	switch x := v.(type) {
	case Integer:
		return Float(x)
	case Float:
		return x
	case String:
		return Float(ParseLSLFloat(string(x)))
	case Key:
		return 0
	}
	return 0
}

// AsString converts an LSL value to its string representation.
func AsString(v any) String {
	switch x := v.(type) {
	case Integer:
		return String(fmt.Sprintf("%d", x))
	case Float:
		return String(formatFloat(x))
	case String:
		return x
	case Key:
		return String(x)
	case Vector:
		return String(fmt.Sprintf("<%s, %s, %s>",
			formatFloat(x.X), formatFloat(x.Y), formatFloat(x.Z)))
	case Quaternion:
		return String(fmt.Sprintf("<%s, %s, %s, %s>",
			formatFloat(x.X), formatFloat(x.Y), formatFloat(x.Z), formatFloat(x.S)))
	}
	return ""
}

// AsKey converts an LSL value to Key (via string representation).
func AsKey(v any) Key {
	return Key(AsString(v))
}

// AsVector converts an LSL value to Vector.
func AsVector(v any) Vector {
	switch x := v.(type) {
	case Vector:
		return x
	case String:
		return parseVector(string(x))
	case Key:
		return parseVector(string(x))
	}
	return Vector{}
}

// AsQuaternion converts an LSL value to Quaternion.
func AsQuaternion(v any) Quaternion {
	switch x := v.(type) {
	case Quaternion:
		return x
	case String:
		return parseQuaternion(string(x))
	case Key:
		return parseQuaternion(string(x))
	}
	return Quaternion{S: 1}
}

// parseComponents parses the "<f,f,..." prefix grammar shared by SL's
// (vector) and (rotation) string casts (verified live 2026-07-01,
// sl_bench/verify-sim-review{,2,3}.lsl P4, P7-P12):
//   - the '<' must be the FIRST character (no leading whitespace: "  <1,2,3>"
//     is ZERO);
//   - each component parses like (float)"..." (leading whitespace, sign,
//     inf/nan, 0x hex, and exponents are all accepted: "<0x10,2,3>" is
//     <16,2,3> and "<1, 2,3>" is fine);
//   - the character immediately after each parsed component must be the ','
//     separator -- whitespace BEFORE a comma is malformed ("<1 ,2,3>" is
//     ZERO);
//   - everything after the last component is ignored: no closing '>' is
//     required and trailing junk is accepted ("<1,2,3", "<1,2,3>junk", and
//     "<1,2,3,4,5>"-as-rotation all parse).
//
// Any malformed component fails the whole cast (ok=false); the callers
// substitute ZERO_VECTOR / the identity rotation.
func parseComponents(s string, n int) ([4]float32, bool) {
	var out [4]float32
	if len(s) == 0 || s[0] != '<' {
		return out, false
	}
	i := 1
	for k := 0; k < n; k++ {
		v, used, ok := ParseLSLFloatPrefix(s[i:])
		if !ok {
			return [4]float32{}, false
		}
		out[k] = v
		i += used
		if k < n-1 {
			if i >= len(s) || s[i] != ',' {
				return [4]float32{}, false
			}
			i++
		}
	}
	return out, true
}

func parseVector(s string) Vector {
	c, ok := parseComponents(s, 3)
	if !ok {
		return Vector{}
	}
	return Vector{Float(c[0]), Float(c[1]), Float(c[2])}
}

func parseQuaternion(s string) Quaternion {
	c, ok := parseComponents(s, 4)
	if !ok {
		return Quaternion{S: 1}
	}
	return Quaternion{Float(c[0]), Float(c[1]), Float(c[2]), Float(c[3])}
}

// formatFloat formats f for list/string conversion (llList2String,
// llDumpList2String, etc) using SL's G7 rule -- see FormatFloatPrec.  Vector
// and Quaternion components use this same 6-decimal form (probed in-world:
// llList2String([<1.0,2.0,3.0>],0) == "<1.000000, 2.000000, 3.000000>"),
// unlike the (string) cast of a vector which uses 5 decimals.
func formatFloat(f Float) string {
	return FormatFloatPrec(float64(f), 6)
}

// lslIdx converts an LSL index (possibly negative) to a Go index.
// Negative indices count from the end of a sequence of length n.
func lslIdx(i Integer, n int) int {
	idx := int(i)
	if idx < 0 {
		idx = n + idx
	}
	return idx
}
