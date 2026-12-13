package script

import (
	"fmt"
	"strings"
)

// decodeLSLString turns the raw text of a string literal (which the parser
// keeps verbatim for re-emission) into its runtime value, applying LSL's escape
// rules: \n -> newline, \t -> FOUR SPACES (an LSL quirk), and every other
// \<c> -> <c> (the backslash is dropped), so \" -> " and \\ -> \.  This must
// match the simulator's decoder so folded results equal runtime results.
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

// encodeLSLString is the inverse used when a fold produces a new string literal:
// it escapes the characters that must not appear raw in source ("\\ and \n).
// Other characters (including spaces produced by a decoded \t) stay literal.
//
// A CR passes through RAW, and must: LSL's \r decodes to the letter 'r', so
// writing the escape would be a miscompile, while the raw byte is what SL
// itself keeps inside a literal and what elslc's own lexer now reads back
// (C56).  The raw byte is the only spelling of a CR that round-trips.
func encodeLSLString(s string) string {
	if !strings.ContainsAny(s, "\"\\\n") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		case '\n':
			b.WriteString("\\n")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// stringLiteralSafe reports whether a fold may turn the value s into a string
// literal.  It refuses a tab (U+0009) or a carriage return (U+000D), for two
// different reasons now that C56 has measured what SL does with each:
//
//   - TAB cannot be spelled at all.  SL's compiler turns a raw 0x09 in a
//     literal into FOUR SPACES, and \t into the same four spaces, so no literal
//     carries the character -- re-measured by the C56 probe alongside the CR
//     reading.  Folding llChar(9) into a literal emits the WRONG BYTES.
//   - CR can now be spelled, as the raw byte: SL keeps a raw 0x0D in a literal
//     and so does the lexer here, so encodeLSLString would round-trip it.  The
//     refusal is kept anyway, as policy rather than necessity.  The optimizer
//     PRESERVING an invisible byte the author wrote is required; INVENTING one
//     -- writing a 0x0D into generated source that no editor will show and the
//     next tool to touch the file may quietly convert -- buys nothing but a few
//     bytes over the runtime llChar(13) it would replace, and the runtime form
//     is correct.  If this is ever relaxed, the only thing it turns on is the
//     fold; nothing downstream depends on literals being CR-free.
//
// A fold that would produce such a literal (e.g. llChar(9)/llChar(13), or a
// concatenation/slice of a string that contains a tab or CR) is suppressed so
// the value is computed at runtime instead, where it is correct.  See
// project_optimizer_string_tab_cr_miscompile.
func stringLiteralSafe(s string) bool {
	return !strings.ContainsAny(s, "\t\r")
}

func (x *yyLex) nextVar() string {
	x.varIndex++
	return fmt.Sprintf("__v_%05d", x.varIndex)
}

// getConstFloat extracts a float64 from a constant float argument expression.
// Callers are builtin-call folds, and a builtin's float parameter is a
// float32 slot: SL narrows the argument at the call (D46), so the extracted
// value is the float32-narrowed one -- including for a constant float TREE
// the scalar folder left unfolded because its double value is not
// float32-exact.
func getConstFloat(e Expression) (float64, bool) {
	c := constEval(e)
	if c == nil {
		if e != nil && e.GetType() == FLOAT {
			return narrowFloatArg(e)
		}
		return 0, false
	}
	switch t := c.(type) {
	case *FloatConstant:
		return t.Val, true
	case *IntConstant:
		return f32Store(float64(t.Val)), true
	}
	return 0, false
}

// getConstString extracts a string from a string constant expression.
func getConstString(e Expression) (string, bool) {
	c := constEval(e)
	if c == nil {
		return "", false
	}
	s, ok := c.(*StringConstant)
	if !ok {
		return "", false
	}
	// Callers compute on the string's VALUE (length, case, substrings), so
	// hand back the decoded form, not the raw escaped source text.
	return decodeLSLString(s.Val), true
}

func mkFloat(call *Call, val float64) *FloatConstant {
	return &FloatConstant{parent: call.parent, yy: call.yy, Val: val}
}

func mkFloat32(call *Call, val float32) *FloatConstant {
	return &FloatConstant{parent: call.parent, yy: call.yy, Val: float64(val)}
}

// replaceFloatFold replaces call with a FloatConstant of val, unless val is
// NaN or +/-Infinity, in which case it bails and leaves call in source form:
// LSL has no token for non-finite floats, so folding one would emit
// unparseable output (Report2 E1).
func replaceFloatFold(call *Call, val float64) bool {
	if nonFiniteAsFloat32(val) {
		return false
	}
	// A builtin's return value passes through a float32 slot; narrow the
	// folded result the same way (D46, and the FloatConstant invariant that
	// every AST float constant is float32-exact).
	return Replace(call, mkFloat(call, f32Store(val)))
}

// replaceFloat32Fold is replaceFloatFold for a float32-precision result.
func replaceFloat32Fold(call *Call, val float32) bool {
	if nonFiniteAsFloat32(float64(val)) {
		return false
	}
	return Replace(call, mkFloat32(call, val))
}

// getConstFloat32s extracts the components of a constant vector (n = 3) or
// rotation (n = 4) argument, as the float32 values its slots hold.
func getConstFloat32s(e Expression, n int) ([]float32, bool) {
	var comps []Expression
	switch t := constEval(e).(type) {
	case *Vector:
		comps = []Expression{t.X, t.Y, t.Z}
	case *Quaternion:
		comps = []Expression{t.X, t.Y, t.Z, t.S}
	}
	if len(comps) != n {
		return nil, false
	}
	out := make([]float32, n)
	for i, c := range comps {
		f, ok := getConstFloat(c)
		if !ok {
			return nil, false
		}
		out[i] = float32(f)
	}
	return out, true
}

// replaceVectorFold replaces call with the constant vector <x, y, z>, unless
// a component has no literal (NaN or infinite); see replaceFloatFold.
func replaceVectorFold(call *Call, x, y, z float32) bool {
	for _, f := range []float32{x, y, z} {
		if nonFiniteAsFloat32(float64(f)) {
			return false
		}
	}
	return Replace(call, &Vector{yy: call.yy,
		X: mkFloat32(call, x), Y: mkFloat32(call, y), Z: mkFloat32(call, z)})
}

// replaceRotationFold is replaceVectorFold for a rotation <x, y, z, s>.
func replaceRotationFold(call *Call, x, y, z, s float32) bool {
	for _, f := range []float32{x, y, z, s} {
		if nonFiniteAsFloat32(float64(f)) {
			return false
		}
	}
	return Replace(call, &Quaternion{yy: call.yy,
		X: mkFloat32(call, x), Y: mkFloat32(call, y), Z: mkFloat32(call, z), S: mkFloat32(call, s)})
}

func mkInt(call *Call, val int32) *IntConstant {
	return &IntConstant{parent: call.parent, yy: call.yy, Val: val}
}

func mkString(call *Call, val string) *StringConstant {
	// val is a real string value; re-escape it so the stored literal re-emits
	// (and re-decodes) correctly.
	return &StringConstant{parent: call.parent, yy: call.yy, Val: encodeLSLString(val)}
}

// foldToString replaces call with the constant string val, but only if a
// literal is an acceptable spelling of val.  If val contains a tab or CR the
// fold is suppressed (returns false, leaving call intact) so the value is
// computed at runtime, where it is correct: folding a tab would silently turn
// it into four spaces, and folding a CR would write an invisible byte nobody
// asked for.  See stringLiteralSafe, which states which of those is
// correctness and which is policy.
func foldToString(call *Call, val string) bool {
	if !stringLiteralSafe(val) {
		return false
	}
	return Replace(call, mkString(call, val))
}
