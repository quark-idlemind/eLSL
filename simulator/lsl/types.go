package lsl

import (
	"fmt"
	"math"
	"strconv"
	"strings"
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

// AsInteger converts an LSL value (any of the LSL types) to Integer.
func AsInteger(v any) Integer {
	switch x := v.(type) {
	case Integer:
		return x
	case Float:
		return Integer(x)
	case String:
		s := strings.TrimSpace(string(x))
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			n, err := strconv.ParseInt(s[2:], 16, 64)
			if err == nil {
				return Integer(n)
			}
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err == nil {
			return Integer(n)
		}
		f, err := strconv.ParseFloat(s, 64)
		if err == nil {
			return Integer(f)
		}
		return 0
	case Key:
		return 0
	}
	return 0
}

// AsFloat converts an LSL value to Float.
func AsFloat(v any) Float {
	switch x := v.(type) {
	case Integer:
		return Float(x)
	case Float:
		return x
	case String:
		f, err := strconv.ParseFloat(strings.TrimSpace(string(x)), 32)
		if err != nil {
			return 0
		}
		return Float(f)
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

func parseVector(s string) Vector {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		s = s[1 : len(s)-1]
		parts := strings.SplitN(s, ",", 3)
		if len(parts) == 3 {
			x, _ := strconv.ParseFloat(strings.TrimSpace(parts[0]), 32)
			y, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 32)
			z, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 32)
			return Vector{Float(x), Float(y), Float(z)}
		}
	}
	return Vector{}
}

func parseQuaternion(s string) Quaternion {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		s = s[1 : len(s)-1]
		parts := strings.SplitN(s, ",", 4)
		if len(parts) == 4 {
			x, _ := strconv.ParseFloat(strings.TrimSpace(parts[0]), 32)
			y, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 32)
			z, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 32)
			sv, _ := strconv.ParseFloat(strings.TrimSpace(parts[3]), 32)
			return Quaternion{Float(x), Float(y), Float(z), Float(sv)}
		}
	}
	return Quaternion{S: 1}
}

func formatFloat(f Float) string {
	if math.IsInf(float64(f), 1) {
		return "Infinity"
	}
	if math.IsInf(float64(f), -1) {
		return "-Infinity"
	}
	if math.IsNaN(float64(f)) {
		return "NaN"
	}
	return strconv.FormatFloat(float64(f), 'f', 6, 32)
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
