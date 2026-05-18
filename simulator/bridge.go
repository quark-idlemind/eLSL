package simulator

import "github.com/quark-idlemind/lslsim/lsl"

// Type conversion helpers between simulator Value and the lsl package types.

func toLSLInt(args []Value, i int) lsl.Integer {
	return lsl.Integer(iarg(args, i))
}

func toLSLFloat(args []Value, i int) lsl.Float {
	return lsl.Float(farg(args, i))
}

func toLSLString(args []Value, i int) lsl.String {
	return lsl.String(sarg(args, i))
}

func toLSLList(args []Value, i int) lsl.List {
	return valsToLSL(larg(args, i))
}

func toLSLVec(args []Value, i int) lsl.Vector {
	v := varg(args, i)
	return lsl.Vector{X: lsl.Float(v[0]), Y: lsl.Float(v[1]), Z: lsl.Float(v[2])}
}

func toLSLRot(args []Value, i int) lsl.Quaternion {
	r := rarg(args, i)
	return lsl.Quaternion{X: lsl.Float(r[0]), Y: lsl.Float(r[1]), Z: lsl.Float(r[2]), S: lsl.Float(r[3])}
}

func valsToLSL(vals []Value) lsl.List {
	out := make(lsl.List, len(vals))
	for i, v := range vals {
		out[i] = valToLSL(v)
	}
	return out
}

func valToLSL(v Value) any {
	switch v.kind {
	case KInt:
		return lsl.Integer(v.ival)
	case KFloat:
		return lsl.Float(float32(v.fval))
	case KString:
		return lsl.String(v.sval)
	case KKey:
		return lsl.Key(v.sval)
	case KVector:
		return lsl.Vector{X: lsl.Float(v.vval[0]), Y: lsl.Float(v.vval[1]), Z: lsl.Float(v.vval[2])}
	case KRotation:
		return lsl.Quaternion{X: lsl.Float(v.rval[0]), Y: lsl.Float(v.rval[1]), Z: lsl.Float(v.rval[2]), S: lsl.Float(v.rval[3])}
	}
	return lsl.Integer(0)
}

func lslToVal(a any) Value {
	switch x := a.(type) {
	case lsl.Integer:
		return IntVal(int32(x))
	case lsl.Float:
		return FloatVal(float64(x))
	case lsl.String:
		return StringVal(string(x))
	case lsl.Key:
		return KeyVal(string(x))
	case lsl.Vector:
		return VectorVal(float64(x.X), float64(x.Y), float64(x.Z))
	case lsl.Quaternion:
		return RotationVal(float64(x.X), float64(x.Y), float64(x.Z), float64(x.S))
	}
	return Value{}
}

func lslListToVals(l lsl.List) []Value {
	out := make([]Value, len(l))
	for i, a := range l {
		out[i] = lslToVal(a)
	}
	return out
}

func fromLSLInt(i lsl.Integer) Value     { return IntVal(int32(i)) }
func fromLSLFloat(f lsl.Float) Value     { return FloatVal(float64(f)) }
func fromLSLString(s lsl.String) Value   { return StringVal(string(s)) }
func fromLSLKey(k lsl.Key) Value         { return KeyVal(string(k)) }
func fromLSLList(l lsl.List) Value       { return ListVal(lslListToVals(l)) }
func fromLSLVec(v lsl.Vector) Value      { return VectorVal(float64(v.X), float64(v.Y), float64(v.Z)) }
func fromLSLRot(q lsl.Quaternion) Value  { return RotationVal(float64(q.X), float64(q.Y), float64(q.Z), float64(q.S)) }
