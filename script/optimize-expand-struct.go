package script

// ExpandStructs lowers all $struct declarations, variables, literals, and
// field references into plain LSL list operations.  It runs after ExpandLen
// and before BasicChecks / SetTypes so that subsequent passes see only
// standard LSL constructs.
func (s *Script) ExpandStructs() {
	defer s.TraceIn()()
	defer s.bailOnFailure()

	// Build the Structs map from Globals.
	s.Structs = make(map[string]*Struct)
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if st, ok := g.(*Struct); ok {
				s.Structs[st.Name] = st
			}
		}
	}
	if len(s.Structs) == 0 {
		return
	}

	s.reparentIfNeeded()

	// Scale struct array slice indices to flat-list coordinates before any
	// VariableDecl lowering clears the StructName / IsArray fields.
	s.scaleStructArraySlices()

	// Loop until the tree is fully lowered.  Expanding a compound-assign
	// creates new StructFieldRef nodes that need another pass.
	for {
		anyChange := false

		s.Walk(WalkBoth, nil, func(n Node, chain []Node, m int) bool {
			switch m {
			case SelfFirst:
				// Handle VariableDecl before its children are walked.
				// Returning false skips children (and the DepthFirst call).
				vd, ok := n.(*VariableDecl)
				if !ok || vd.StructName == "" {
					return true
				}
				if s.lowerStructVarDecl(vd) {
					anyChange = true
					s.needsReparent = true
				}
				return false

			case DepthFirst, LeafNode:
				switch t := n.(type) {
				case *StructLiteral:
					// Standalone literal (e.g., RHS of list +=).
					if t.StructName == "" {
						t.yy.Errorf("$struct literal without type name")
						return true
					}
					lowered := s.buildStructList(t)
					if lowered != nil {
						Replace(t, lowered)
						anyChange = true
					}
				case *Binop:
					ref, isRef := t.Left.(*StructFieldRef)
					if !isRef {
						return true
					}
					switch {
					case t.Op == '=':
						if s.lowerStructWrite(t, ref) {
							anyChange = true
						}
					case assignment[t.Op]:
						if s.expandStructCompoundAssign(t, ref) {
							anyChange = true
						}
					}
				case *StructFieldRef:
					// Skip if we are the LHS of a write or compound-assign.
					parent := t.Parent()
					if b, ok := parent.(*Binop); ok && b.Left == t {
						if b.Op == '=' || assignment[b.Op] {
							return true
						}
					}
					if s.lowerStructRead(t) {
						anyChange = true
					}
				}
			}
			return true
		})

		if !anyChange {
			break
		}
		s.reparentIfNeeded()
	}
}

// lowerStructVarDecl converts a struct-typed VariableDecl to a plain list
// variable.  Returns true if any change was made.
func (s *Script) lowerStructVarDecl(v *VariableDecl) bool {
	st := s.Structs[v.StructName]
	if st == nil {
		v.yy.Errorf("unknown struct type %q", v.StructName)
		v.StructName = ""
		return true
	}

	if v.IsArray {
		if v.Value == nil {
			// No init: start with an empty list.
			v.Value = &List{yy: v.yy}
		} else if initList, ok := v.Value.(*List); ok {
			// List of StructLiterals -> one flat list.
			var exprs []Expression
			for _, elem := range initList.Exprs {
				sl, ok := elem.(*StructLiteral)
				if !ok {
					v.yy.Errorf("struct array initializer must contain struct literals")
					continue
				}
				if sl.StructName == "" {
					sl.StructName = v.StructName
				}
				if sl.StructName != v.StructName {
					sl.yy.Errorf("struct type mismatch: expected %q, got %q", v.StructName, sl.StructName)
					continue
				}
				flat := s.buildStructList(sl)
				if flat != nil {
					exprs = append(exprs, flat.Exprs...)
				}
			}
			v.Value = &List{yy: v.yy, Exprs: exprs}
		}
	} else {
		// Singleton.
		if v.Value == nil {
			// No init: zero-valued list.
			v.Value = s.zeroStructList(st, v.yy)
		} else if sl, ok := v.Value.(*StructLiteral); ok {
			if sl.StructName == "" {
				sl.StructName = v.StructName
			}
			if sl.StructName != v.StructName {
				sl.yy.Errorf("struct type mismatch: expected %q, got %q", v.StructName, sl.StructName)
			}
			flat := s.buildStructList(sl)
			if flat != nil {
				v.Value = flat
			}
		}
	}

	v.StructName = "" // mark as lowered
	return true
}

// buildStructList converts a StructLiteral into a *List whose elements are
// the field values in declaration order (missing fields use zero values).
func (s *Script) buildStructList(sl *StructLiteral) *List {
	st := s.Structs[sl.StructName]
	if st == nil {
		sl.yy.Errorf("unknown struct type %q", sl.StructName)
		return &List{yy: sl.yy}
	}

	// Build map of user-supplied values.
	supplied := make(map[string]Expression, len(sl.Names))
	for i, nameNode := range sl.Names {
		name := nameNode.Val
		found := false
		for _, f := range st.Fields {
			if f.Name == name {
				found = true
				break
			}
		}
		if !found {
			sl.yy.Errorf("struct %s has no field %q", st.Name, name)
			continue
		}
		supplied[name] = sl.Values[i]
	}

	// Assemble values in declaration order.
	exprs := make([]Expression, len(st.Fields))
	for i, f := range st.Fields {
		if v, ok := supplied[f.Name]; ok {
			exprs[i] = v
		} else {
			exprs[i] = zeroExprFor(f.Type, sl.yy)
		}
	}
	return &List{yy: sl.yy, Exprs: exprs}
}

// zeroStructList returns a *List of zero values for each field in st.
func (s *Script) zeroStructList(st *Struct, yy yySymType) *List {
	exprs := make([]Expression, len(st.Fields))
	for i, f := range st.Fields {
		exprs[i] = zeroExprFor(f.Type, yy)
	}
	return &List{yy: yy, Exprs: exprs}
}

// zeroExprFor returns the zero-value expression for the given LSL type.
func zeroExprFor(t KeyWord, yy yySymType) Expression {
	switch t {
	case INTEGER:
		return &IntConstant{yy: yy}
	case FLOAT:
		return &FloatConstant{yy: yy}
	case STRING:
		return &StringConstant{yy: yy}
	case LLKEY:
		return &Typecast{yy: yy, Type: LLKEY, Value: &StringConstant{yy: yy}}
	case VECTOR:
		z := &FloatConstant{yy: yy}
		return &Vector{yy: yy, X: z, Y: z, Z: z}
	case QUATERNION:
		z := &FloatConstant{yy: yy}
		return &Quaternion{yy: yy, X: z, Y: z, Z: z, S: &FloatConstant{yy: yy, Val: 1.0}}
	default:
		return &IntConstant{yy: yy}
	}
}

// llList2FuncName returns the llList2X function name for a given LSL type.
func llList2FuncName(t KeyWord) string {
	switch t {
	case INTEGER:
		return "llList2Integer"
	case FLOAT:
		return "llList2Float"
	case STRING:
		return "llList2String"
	case LLKEY:
		return "llList2Key"
	case VECTOR:
		return "llList2Vector"
	case QUATERNION:
		return "llList2Rot"
	default:
		return "llList2String"
	}
}

// structFieldInfo looks up the field in st and returns its index and type.
func structFieldInfo(st *Struct, fieldName string, yy yySymType) (int, KeyWord, bool) {
	for i, f := range st.Fields {
		if f.Name == fieldName {
			return i, f.Type, true
		}
	}
	yy.Errorf("struct %s has no field %q", st.Name, fieldName)
	return 0, 0, false
}

// structIndexNotTrivial reports whether the struct array index expression is
// anything other than a clearly side-effect-free read of a constant or local
// variable.  ExpandStructs runs before CheckSideEfects, so the global
// hasSideEffect helper underreports side effects for unresolved Calls.  A
// conservative whitelist is safer: only allow constants and LValues.  Anything
// else (Call, Binop, Prefix on an LValue, etc.) is rejected and the user must
// hoist the index manually.
func structIndexNotTrivial(e Expression) bool {
	switch t := e.(type) {
	case *IntConstant, *FloatConstant:
		return false
	case *LValue:
		return false
	case *CompoundExpression:
		return structIndexNotTrivial(t.Expr)
	}
	return true
}

// structOffsetExpr returns the list index expression for a field access.
// For singletons: constant fieldIdx.
// For arrays:     N * index + fieldIdx.
func structOffsetExpr(N, fieldIdx int, index Expression, yy yySymType) Expression {
	kIdx := &IntConstant{yy: yy, Val: int32(fieldIdx)}
	if index == nil {
		return kIdx
	}
	// N * index + fieldIdx
	mul := &Binop{
		yy:    yy,
		Op:    '*',
		Left:  &IntConstant{yy: yy, Val: int32(N)},
		Right: index,
	}
	if fieldIdx == 0 {
		return mul
	}
	return &Binop{
		yy:    yy,
		Op:    '+',
		Left:  mul,
		Right: kIdx,
	}
}

// lowerStructRead replaces a StructFieldRef read with an llList2X call.
func (s *Script) lowerStructRead(ref *StructFieldRef) bool {
	st := s.Structs[ref.StructName]
	if st == nil {
		ref.yy.Errorf("unknown struct type %q", ref.StructName)
		return false
	}
	idx, ftype, ok := structFieldInfo(st, ref.Field, ref.yy)
	if !ok {
		return false
	}
	if ref.Index == nil && ref.Var != nil {
		// Verify singleton context.
		src := ref.yy.Lookup(ref.Var.Name)
		if src != nil {
			if _, isArray := structNodeInfo(src.Node); isArray {
				ref.yy.Errorf("use var[i].%s for array struct %s", ref.Field, ref.Var.Name)
				return false
			}
		}
	}
	offset := structOffsetExpr(len(st.Fields), idx, ref.Index, ref.yy)
	call := &Call{
		yy:         ref.yy,
		Return:     ftype,
		Name:       llList2FuncName(ftype),
		Parameters: []Expression{ref.Var, offset},
	}
	Replace(ref, call)
	return true
}

// lowerStructWrite replaces `StructFieldRef = rhs` with
// `var = llListReplaceList(var, [rhs], offset, offset)`.
func (s *Script) lowerStructWrite(b *Binop, ref *StructFieldRef) bool {
	st := s.Structs[ref.StructName]
	if st == nil {
		ref.yy.Errorf("unknown struct type %q", ref.StructName)
		return false
	}
	idx, _, ok := structFieldInfo(st, ref.Field, ref.yy)
	if !ok {
		return false
	}
	// The offset expression is used in both index slots of
	// llListReplaceList.  If the user-provided index has side effects,
	// evaluating the offset twice runs them twice.  Refuse to lower —
	// the user can hoist the side-effectful index manually.  ExpandStructs
	// runs before CheckSideEfects so user-function side effects aren't
	// known yet; treat any non-trivial index as potentially side-effectful.
	if ref.Index != nil && structIndexNotTrivial(ref.Index) {
		ref.yy.Errorf("struct array index with side effects: hoist `%v` into a local variable before the assignment", ref.Index)
		return false
	}
	offset := structOffsetExpr(len(st.Fields), idx, ref.Index, b.yy)
	newNode := &Binop{
		yy:   b.yy,
		Op:   '=',
		Left: ref.Var,
		Right: &Call{
			yy:     b.yy,
			Return: LIST,
			Name:   "llListReplaceList",
			Parameters: []Expression{
				ref.Var,
				&List{yy: b.yy, Exprs: []Expression{b.Right}},
				offset,
				offset,
			},
		},
	}
	Replace(b, newNode)
	return true
}

// expandStructCompoundAssign rewrites `StructFieldRef OP= rhs` into
// `StructFieldRef = StructFieldRef OP rhs` so subsequent passes lower it
// via lowerStructRead (for the RHS clone) and lowerStructWrite (for the LHS).
func (s *Script) expandStructCompoundAssign(b *Binop, ref *StructFieldRef) bool {
	var baseOp KeyWord
	switch b.Op {
	case ADD_ASSIGN:
		baseOp = '+'
	case SUB_ASSIGN:
		baseOp = '-'
	case MUL_ASSIGN:
		baseOp = '*'
	case DIV_ASSIGN:
		baseOp = '/'
	case MOD_ASSIGN:
		baseOp = '%'
	default:
		// AND_ASSIGN, OR_ASSIGN, etc. are already expanded by the grammar.
		return false
	}
	// The compound expansion duplicates `ref` (including its Index) on
	// both sides of the new assignment.  If the index has side effects,
	// this evaluates them multiple times.  Refuse to expand.  See
	// lowerStructWrite for why hasSideEffect can't be trusted here.
	if ref.Index != nil && structIndexNotTrivial(ref.Index) {
		ref.yy.Errorf("struct array index with side effects: hoist `%v` into a local variable before the compound assignment", ref.Index)
		return false
	}
	rhs := &Binop{
		yy:    b.yy,
		Op:    baseOp,
		Left:  ref.Clone().(*StructFieldRef),
		Right: b.Right,
	}
	newNode := &Binop{
		yy:    b.yy,
		Op:    '=',
		Left:  ref,
		Right: rhs,
	}
	Replace(b, newNode)
	return true
}

// scaleStructArraySlices rewrites read-only Slice nodes whose LHS is a struct
// array variable so that the Start/Stop indices refer to flat-list positions
// rather than struct-element positions.
//
// This must run before lowerStructVarDecl clears the StructName/IsArray fields
// on VariableDecl nodes; once those fields are cleared we can no longer tell
// which list variables were struct arrays.
//
// Only read slices (Value == nil) are scaled; write slices on struct arrays
// are not supported.
func (s *Script) scaleStructArraySlices() {
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		sl, ok := n.(*Slice)
		if !ok || sl.Value != nil {
			return true
		}
		lv, ok := sl.LHS.(*LValue)
		if !ok || lv.Source == nil {
			return true
		}
		structName, isArray := structNodeInfo(lv.Source.Node)
		if !isArray || structName == "" {
			return true
		}
		st := s.Structs[structName]
		if st == nil {
			return true
		}
		N := len(st.Fields)
		if N <= 1 {
			return true
		}

		origStart := sl.Start
		origStop := sl.Stop
		isSingle := (origStart == origStop) // pointer equality: grammar sets both to same node

		// Singleton element extraction (arr[i]) duplicates the index expression
		// across the start and stop slots of the lowered llList2List call.
		// If the index has side effects, this evaluates them twice.  Reject —
		// the user can hoist into a local variable.  Same conservative
		// whitelist as struct array assignment (see structIndexNotTrivial).
		if isSingle && structIndexNotTrivial(origStart) {
			sl.yy.Errorf("struct array index with side effects: hoist `%v` into a local variable before the element extraction", origStart)
			return true
		}

		// Scale start: origStart * N
		sl.Start = structIdxScale(origStart, N, sl.yy)

		if isSingle {
			// pairs[i] -> llList2List(pairs, i*N, i*N + N-1)
			sl.Stop = &Binop{
				yy:    sl.yy,
				Op:    '+',
				Left:  structIdxScale(origStart.Clone().(Expression), N, sl.yy),
				Right: &IntConstant{yy: sl.yy, Val: int32(N - 1)},
			}
		} else {
			// pairs[i:j] -> llList2List(pairs, i*N, (j+1)*N - 1)
			sl.Stop = &Binop{
				yy: sl.yy,
				Op: '-',
				Left: &Binop{
					yy: sl.yy,
					Op: '*',
					Left: &Binop{
						yy:    sl.yy,
						Op:    '+',
						Left:  origStop,
						Right: &IntConstant{yy: sl.yy, Val: 1},
					},
					Right: &IntConstant{yy: sl.yy, Val: int32(N)},
				},
				Right: &IntConstant{yy: sl.yy, Val: 1},
			}
		}
		s.needsReparent = true
		return true
	})
}

// structIdxScale returns expr * N, or expr itself when N == 1.
func structIdxScale(expr Expression, N int, yy yySymType) Expression {
	if N == 1 {
		return expr
	}
	return &Binop{
		yy:    yy,
		Op:    '*',
		Left:  expr,
		Right: &IntConstant{yy: yy, Val: int32(N)},
	}
}
