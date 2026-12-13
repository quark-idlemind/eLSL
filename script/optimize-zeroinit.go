package script

// CanonicalZeroInits spells every declaration that starts at its type's zero
// value in whichever of the two equivalent forms SL compiles smaller:
//
//	integer x = 0;      ->  integer x;
//	vector v;           ->  vector v = <0, 0, 0>;
//	rotation r;         ->  rotation r = <0, 0, 0, 1>;
//
// Measured in-world with slbench, 2026-12-12 (code bytes, per declaration):
//
//	                  local   global
//	integer  = 0        +4      +4    (bare is smaller)
//	vector   bare      +10      +8    (the literal is smaller)
//	rotation bare      +12     +12    (the literal is smaller)
//	float    = 0.0       0       0    (left as written)
//
// The two spellings hold the same value: an uninitialized integer is 0, an
// uninitialized vector is ZERO_VECTOR and an uninitialized rotation is
// ZERO_ROTATION, and a local declaration re-runs on re-entry whether or not it
// has an initializer (OptimizerSafety.md section 17, measured).  So the
// rewrite changes no value at any point.
//
// It runs on the final tree, after every pass that reads initializers, so the
// added literals are never counted by HoistConstants and no pass that treats a
// bare declaration differently from an initialized one (ElideDeadInits,
// SubstituteSingleUseTemps) sees the new spelling.
func (s *Script) CanonicalZeroInits() {
	defer s.TraceIn()()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		vd, ok := n.(*VariableDecl)
		if !ok || vd.Elided || vd.StructName != "" {
			return true
		}
		switch vd.Type {
		case INTEGER:
			if c, ok := vd.Value.(*IntConstant); ok && c.Val == 0 {
				vd.Value = nil
			}
		case VECTOR:
			if vd.Value == nil {
				yy := vd.yy
				v := &Vector{parent: vd, yy: yy}
				v.X, v.Y, v.Z = zeroInitInt(v, yy, 0), zeroInitInt(v, yy, 0), zeroInitInt(v, yy, 0)
				vd.Value = v
			}
		case QUATERNION:
			if vd.Value == nil {
				yy := vd.yy
				q := &Quaternion{parent: vd, yy: yy}
				q.X, q.Y, q.Z = zeroInitInt(q, yy, 0), zeroInitInt(q, yy, 0), zeroInitInt(q, yy, 0)
				q.S = zeroInitInt(q, yy, 1)
				vd.Value = q
			}
		}
		return true
	})
}

// zeroInitInt builds an integer literal component for CanonicalZeroInits,
// carrying the declaration's lexer and scope like every other synthesized node.
func zeroInitInt(parent Node, yy yySymType, val int32) *IntConstant {
	return &IntConstant{parent: parent, yy: yy, Val: val}
}
