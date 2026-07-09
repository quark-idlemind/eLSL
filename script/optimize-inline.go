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
// it escapes the characters that must not appear raw in source ("\\, \n, \r).
// Other characters (including spaces produced by a decoded \t) stay literal.
func encodeLSLString(s string) string {
	if !strings.ContainsAny(s, "\"\\\n\r") {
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
		case '\r':
			b.WriteString("\\r")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// stringLiteralSafe reports whether s can be emitted as an LSL string literal
// and read back unchanged.  It CANNOT if s contains a tab (U+0009) or carriage
// return (U+000D): LSL has no escape that yields those characters -- \t decodes
// to four spaces, \r drops to a plain 'r' -- and the lexer rewrites a raw tab to
// \t and a raw CR to \n on the way back in.  A fold that would produce such a
// literal (e.g. llChar(9)/llChar(13), or a concatenation/slice of a string that
// contains a tab or CR) must be suppressed so the value is computed at runtime
// instead, where it is correct.  See project_optimizer_string_tab_cr_miscompile.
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

func mkInt(call *Call, val int32) *IntConstant {
	return &IntConstant{parent: call.parent, yy: call.yy, Val: val}
}

func mkString(call *Call, val string) *StringConstant {
	// val is a real string value; re-escape it so the stored literal re-emits
	// (and re-decodes) correctly.
	return &StringConstant{parent: call.parent, yy: call.yy, Val: encodeLSLString(val)}
}

// foldToString replaces call with the constant string val, but only if val can
// round-trip as an LSL string literal.  If val contains a tab or CR (which no
// LSL escape can represent -- see stringLiteralSafe), the fold is suppressed
// (returns false, leaving call intact) so the value is computed at runtime,
// where it is correct.  Folding it would silently turn tabs into four spaces
// and CRs into 'r' (e.g. llChar(9)/llChar(13)).
func foldToString(call *Call, val string) bool {
	if !stringLiteralSafe(val) {
		return false
	}
	return Replace(call, mkString(call, val))
}

func mkQuaternion(call *Call, x, y, z, s float32) *Quaternion {
	return &Quaternion{
		parent: call.parent,
		yy:     call.yy,
		X:      mkFloat32(call, x),
		Y:      mkFloat32(call, y),
		Z:      mkFloat32(call, z),
		S:      mkFloat32(call, s),
	}
}

func (s *Script) FindElides() {
	defer s.TraceIn()()
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		e, ok := g.(Elider)
		if !ok || !e.IsElided() {
			continue
		}
		s.elide(g, "global varible")
	}
}

func (s *Script) Revive() {
	defer s.TraceIn()()
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *LValue:
			if t.Source != nil && t.Source.IsElided() {
				t.Source.Elide(false)
			}
		}
		return true
	})
}
