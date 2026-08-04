package script

import "fmt"

// ResolveStructArrayRefs fills in the StructName of the struct-array
// expressions the parser deliberately leaves unresolved: arr[i].field
// (a StructFieldRef with a non-nil Index) and $find(arr, Field: value)
// (a StructFind, including the one inside a two-target StructFindBind).
//
// The parser cannot resolve these at parse time without rejecting a perfectly
// legal forward reference: a function or handler may use a struct-array global
// that is declared later in the file, and that global is not yet in scope while
// the body is being parsed.  Ordinary identifier references already defer
// resolution to BasicChecks for exactly this reason; these two eLSL constructs
// additionally need the struct type metadata to lower correctly, so they get
// their own resolution step here -- run after parsing, once every global is in
// scope, and before ExpandStructs consumes StructName.
func (s *Script) ResolveStructArrayRefs() {
	defer s.TraceIn()()
	defer s.bailOnFailure()

	resolve := func(yy yySymType, lval *LValue) (string, bool) {
		src := yy.Lookup(lval.Name)
		if src == nil {
			yy.Errorf(E1011, "%s: undefined", lval.Name)
			return "", false
		}
		structName, isArray := structNodeInfo(src.Node)
		if structName == "" || !isArray {
			yy.Errorf(E4008, "%s: not a struct array variable", lval.Name)
			return "", false
		}
		// Backfill the backing LValue's source/type so later passes see a
		// fully-resolved reference, mirroring a normal (backward) reference.
		lval.Source = src
		if lval.Type == 0 {
			lval.Type = src.Node.GetType()
		}
		return structName, true
	}

	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *StructFieldRef:
			// Only the array form (Index != nil) is parser-deferred; the
			// singleton var.field form already carries its StructName.
			if t.StructName == "" && t.Index != nil && t.Var != nil {
				if name, ok := resolve(t.yy, t.Var); ok {
					t.StructName = name
				}
			}
		case *StructFind:
			if t.StructName == "" && t.Array != nil {
				if name, ok := resolve(t.yy, t.Array); ok {
					t.StructName = name
				}
			}
		}
		return true
	})
}

// ResolveFieldRefs resolves the deferred `var.field` accesses the parser could
// not type at parse time: `identifier PERIOD identifier` dispatches on the
// variable's type (vector/rotation component vs struct field), which is unknown
// for a global declared later in the file.  Those are parked as a Binop '.'
// with a type-0 Right LValue (the only Binop '.' shape the parser leaves
// untyped; the resolved vector/rotation ones carry a FLOAT Right).
//
// Runs after parsing -- every global is now in scope -- and before
// ExpandStructs, so a `var.field` that resolves to a struct singleton becomes a
// StructFieldRef that ExpandStructs then lowers.  Vector/rotation components
// stay as the Binop '.' the grammar would have built directly.
func (s *Script) ResolveFieldRefs() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		b, ok := n.(*Binop)
		if !ok || b.Op != '.' {
			return true
		}
		field, ok := b.Right.(*LValue)
		if !ok || field.Type != 0 {
			return true // resolved component access (FLOAT Right), not deferred
		}
		lval, ok := b.Left.(*LValue)
		if !ok {
			resolveConstFieldRef(b, field)
			return true
		}
		src := lval.yy.Lookup(lval.Name)
		if src == nil {
			lval.yy.Errorf(E1012, "%s: undefined", lval.Name)
			return true
		}
		// Only a variable can carry a field.  Mirror newLValue's parse-time
		// kind rules: a name that resolves to a $const, a function, etc. must
		// error here, exactly as the backward (declared-first) form does.
		// Dispatching on GetType() alone would let a vector-valued $const or a
		// vector-returning function slip through as a component access and
		// emit an identifier that does not exist in the output.
		switch v := src.Node.(type) {
		case *Variable, *VariableDecl:
		case *StencilInstantiation:
			// Instance-first A.B: Magic.Chan is a single flat identifier
			// (Documentation/Stencil-Design.md).  There is no fallback --
			// if B is not a member of the instance the error names it.
			member := lval.Name + "." + field.Name
			msrc := lval.yy.Lookup(member)
			if msrc == nil {
				lval.yy.Errorf(E1013, "%s has no member .%s", lval.Name, field.Name)
				return true
			}
			switch mn := msrc.Node.(type) {
			case *Variable, *VariableDecl:
				Replace(b, &LValue{
					yy:     lval.yy,
					Type:   msrc.Node.GetType(),
					Name:   member,
					Source: msrc,
				})
			case *Const:
				// An instance constant (a const formal): substitute its
				// value exactly as a parse-time const reference would.
				Replace(b, cloneExpr(mn.Value))
			case *Function:
				lval.yy.Errorf(E1014, "%s is a function; it must be called", member)
			default:
				lval.yy.Errorf(E1015, "%s: not a variable, is %T", member, mn)
			}
			return true
		case *Const:
			lval.yy.Errorf(E1016, "%s: not a variable %v", lval.Name, v.Value.GetType())
			return true
		default:
			lval.yy.Errorf(E1017, "%s: not a variable, is %T %v", lval.Name, v, v)
			return true
		}
		lval.Source = src
		if lval.Type == 0 {
			lval.Type = src.Node.GetType()
		}
		switch lval.Type {
		case VECTOR, QUATERNION:
			checkComponentName(&field.yy, lval.Type, field.Name)
			field.Type = FLOAT
		case LIST:
			// Struct singleton field var.Field (an array would have parsed as
			// var[i].Field); error if it is a plain list, not a struct.
			structName, isArray := structNodeInfo(src.Node)
			if structName == "" || isArray {
				lval.yy.Errorf(E2006, "invalid type %v in %s.%s", lval.Type, lval.Name, field.Name)
				return true
			}
			Replace(b, &StructFieldRef{
				yy:         b.yy,
				Var:        lval,
				Field:      field.Name,
				StructName: structName,
			})
		default:
			badFieldBase(&lval.yy, lval.Type, lval.Name, field.Name)
		}
		return true
	})
}

// checkComponentName rejects a component name the base type does not have.
// Both bases ResolveFieldRefs can meet -- a variable and a substituted constant
// -- ask this same question, so it lives here rather than being spelled twice:
// a diagnostic code names ONE origin (see diagnostics.go), and duplicating the
// test would need duplicate codes for the identical mistake.
//
// t is VECTOR or QUATERNION; anything else has no components and is
// badFieldBase's business.
func checkComponentName(yy *yySymType, t KeyWord, name string) {
	switch t {
	case VECTOR:
		if name != "x" && name != "y" && name != "z" {
			yy.Errorf(E3012, "vector element must be x, y, or z, not %s", name)
		}
	case QUATERNION:
		if name != "x" && name != "y" && name != "z" && name != "s" {
			yy.Errorf(E3013, "rotation element must be x, y, z, or s, not %s", name)
		}
	}
}

// badFieldBase reports `base.field` on a type that has no such field.  base is
// how the base should be named back to the author: the variable's name where
// there is one, and the substituted value's own text where there is not.
func badFieldBase(yy *yySymType, t KeyWord, base, field string) {
	yy.Errorf(E2007, "invalid type %v in %s.%s", t, base, field)
}

// resolveConstFieldRef resolves a deferred `X.field` whose base X is no longer
// an LValue by the time ResolveFieldRefs runs.  One shape reaches it: a stencil
// const formal used as a vector or rotation component.
//
//	$stencil st(vector .base = <1.0, 2.0, 3.0>) {
//	    float .get() { return .base.z; }
//	}
//
// `.base` is not in scope inside the stencil body, so the parser parks
// `.base.z` as the deferred Binop '.' this pass resolves -- and stampStencil
// substitutes the BOUND CONSTANT for the formal before the pass runs, so the
// Left operand is a *Vector, not an *LValue.
//
// Handing the node back untouched (which is what this used to do) emits
// `<1.0, 2.0, 3.0>.z`, which is not LSL: a component access needs an
// addressable base, and Second Life's own parser refuses `<1,2,3>.x` outright.
// With the optimizer on, constant folding collapsed the same node later and hid
// it, so valid eLSL compiled by default and failed under --noopt (C16).  This is
// the fourth site in the "a substituted field base must stay an lvalue" family;
// the other three synthesize a temp because their base is an arbitrary
// expression, but a stencil argument and a stencil default are both required to
// be constants (E4058, E4043), so folding the component out is enough here.
//
// The fold is constEval's, not a private copy, so the value this emits under
// --noopt is bit-for-bit the one the optimizer produces for the same node --
// including the float32 slot narrowing a vector component carries.  constEval
// declining is not "leave it alone": it means the component name or the base
// type is wrong, and saying so here is what keeps `.base.w` reporting E3012
// rather than letting the bare `w` LValue survive to CheckUndefined as
// "w: undefined".
func resolveConstFieldRef(b *Binop, field *LValue) {
	if c := constEval(b); c != nil {
		Replace(b, cloneExpr(c))
		return
	}
	base := constEval(b.Left)
	if base == nil {
		base = b.Left
	}
	switch base.(type) {
	case *Vector:
		checkComponentName(&field.yy, VECTOR, field.Name)
	case *Quaternion:
		checkComponentName(&field.yy, QUATERNION, field.Name)
	default:
		badFieldBase(&field.yy, b.Left.GetType(), fmt.Sprint(b.Left), field.Name)
	}
}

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
	// Nothing declared AND nothing spelled: there is neither lowering to do nor
	// anything to say.  The question has to be "does this script USE struct
	// syntax", not "does it DECLARE a struct" -- see usesStructSyntax.
	if len(s.Structs) == 0 && !s.usesStructSyntax() {
		return
	}

	s.reparentIfNeeded()

	// Check $find two-target bind types before any lowering clears the
	// EntryTarget's StructName (lowerStructVarDecl runs in the same pass as
	// lowerStructFindBind, and may visit the EntryTarget's declaration first).
	s.checkStructFindBindTypes()

	// Capture side-effecting struct array indices in temps before any
	// lowering duplicates them (write / compound write / singleton extract).
	s.hoistStructArrayIndices()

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
						t.yy.Errorf(E4009, "$struct literal without type name")
						return true
					}
					lowered := s.buildStructList(t, false)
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
				case *StructFind:
					// Skip if owned by a StructFindBind; that statement's own
					// lowering handles its embedded StructFind directly.
					if _, ok := t.Parent().(*StructFindBind); ok {
						return true
					}
					if s.lowerStructFind(t) {
						anyChange = true
					}
				case *StructFindBind:
					if s.lowerStructFindBind(t) {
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

// usesStructSyntax reports whether the script spells any $struct construct:
// a struct-typed declaration or parameter, a struct literal, a field
// reference, or either form of $find.
//
// This is the presence question ExpandStructs' entry guard has to ask.  Asking
// instead whether any struct was DECLARED conflated "nothing to lower" with
// "nothing to say".  Every one of these constructs is REPORTED from inside this
// pass when it names a type that does not exist -- E4010 (declaration), E4014
// (literal), E4016 / E4019 (field read / write), E4027 / E4031 ($find) -- and a
// script that uses struct syntax while declaring no struct at all has an empty
// s.Structs, so the old guard switched those diagnostics off along with the
// lowering and let `arr[0].X`, which is not LSL, reach the emitted script.
//
// Deliberately an OVER-APPROXIMATION.  A struct-typed PARAMETER (*Variable) is
// counted even though the pass has no lowering and no check for one, so that
// adding a check there later cannot silently fall behind this guard the way the
// original did.  Running the pass with nothing to do costs a walk that finds
// nothing; not running it emits a broken script.
func (s *Script) usesStructSyntax() bool {
	found := false
	// SelfFirst, not DepthFirst: only the pre-order modes consult the walk
	// function's return value, so this is the mode in which returning false
	// actually prunes the subtree once the answer is known.
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *VariableDecl:
			found = found || t.StructName != ""
		case *Variable:
			found = found || t.StructName != ""
		case *StructLiteral, *StructFieldRef, *StructFind, *StructFindBind:
			found = true
		}
		return !found
	})
	return found
}

// lowerStructVarDecl converts a struct-typed VariableDecl to a plain list
// variable.  Returns true if any change was made.
func (s *Script) lowerStructVarDecl(v *VariableDecl) bool {
	st := s.Structs[v.StructName]
	if st == nil {
		v.yy.Errorf(E4010, "unknown struct type %q", v.StructName)
		v.StructName = ""
		return true
	}

	// Global variable initializers must be plain constant list literals --
	// SL's compiler rejects a `(key)"..."` (or any other) Typecast inside a
	// global `list` initializer, even though the identical expression is
	// fine in a local declaration or a runtime assignment/append.  So the
	// field-type cast (buildStructList) is skipped for a global's own
	// initializer; it still applies to local declarations and to
	// standalone struct literals (e.g. `arr += $struct T{...}`), which
	// lower into runtime list values.
	_, isGlobal := v.Parent().(*GlobalList)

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
					v.yy.Errorf(E4011, "struct array initializer must contain struct literals")
					continue
				}
				if sl.StructName == "" {
					sl.StructName = v.StructName
				}
				if sl.StructName != v.StructName {
					sl.yy.Errorf(E4012, "struct type mismatch: expected %q, got %q", v.StructName, sl.StructName)
					continue
				}
				flat := s.buildStructList(sl, isGlobal)
				if flat != nil {
					exprs = append(exprs, flat.Exprs...)
				}
			}
			v.Value = &List{yy: v.yy, Exprs: exprs}
		}
	} else {
		// Singleton.
		if v.Value == nil {
			if v.IsPointer {
				// struct N *v; -> empty list ([] means "no entry").
				v.Value = &List{yy: v.yy}
			} else {
				// No init: zero-valued list.
				v.Value = s.zeroStructList(st, v.yy, isGlobal)
			}
		} else if sl, ok := v.Value.(*StructLiteral); ok {
			if sl.StructName == "" {
				sl.StructName = v.StructName
			}
			if sl.StructName != v.StructName {
				sl.yy.Errorf(E4013, "struct type mismatch: expected %q, got %q", v.StructName, sl.StructName)
			}
			flat := s.buildStructList(sl, isGlobal)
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
// isGlobal is true when the resulting list becomes a global VariableDecl's
// own initializer, where SL's compiler rejects Typecast expressions (see
// the isGlobal comment in lowerStructVarDecl); field-type casts and
// LLKEY zero-values are skipped in that case.
func (s *Script) buildStructList(sl *StructLiteral, isGlobal bool) *List {
	st := s.Structs[sl.StructName]
	if st == nil {
		sl.yy.Errorf(E4014, "unknown struct type %q", sl.StructName)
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
			sl.yy.Errorf(E4015, "struct %s has no field %q", st.Name, name)
			continue
		}
		supplied[name] = sl.Values[i]
	}

	// Assemble values in declaration order.
	exprs := make([]Expression, len(st.Fields))
	for i, f := range st.Fields {
		if v, ok := supplied[f.Name]; ok {
			if inlineNeedsCast(v.GetType(), f.Type) {
				// (key)<-string and string<-(key) casts have no dedicated
				// constant node type, so the Typecast survives unfolded --
				// which is rejected inside a global list initializer (see
				// the isGlobal comment above).  int<->float casts always
				// fold to a plain numeric constant via constTypecast, so
				// they're safe in globals too.
				if !(isGlobal && (f.Type == LLKEY || f.Type == STRING)) {
					v = &Typecast{yy: sl.yy, Type: f.Type, Value: v}
				}
			}
			exprs[i] = v
		} else {
			exprs[i] = zeroStructFieldExpr(f.Type, sl.yy, isGlobal)
		}
	}
	return &List{yy: sl.yy, Exprs: exprs}
}

// zeroStructList returns a *List of zero values for each field in st.
func (s *Script) zeroStructList(st *Struct, yy yySymType, isGlobal bool) *List {
	exprs := make([]Expression, len(st.Fields))
	for i, f := range st.Fields {
		exprs[i] = zeroStructFieldExpr(f.Type, yy, isGlobal)
	}
	return &List{yy: yy, Exprs: exprs}
}

// zeroStructFieldExpr returns the zero-value expression for a struct field
// of type t, for use as an element of a *List.  SL's compiler rejects a
// `(key)"..."` Typecast inside a global `list` initializer (see the
// isGlobal comment in lowerStructVarDecl), so a global's `key` field falls
// back to a plain empty string -- the same runtime list representation
// llListReplaceList/the struct-write paths already produce when a key value
// is later stored into the field.
func zeroStructFieldExpr(t KeyWord, yy yySymType, isGlobal bool) Expression {
	if isGlobal && t == LLKEY {
		return &StringConstant{yy: yy}
	}
	return zeroExprFor(t, yy)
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
func structFieldInfo(st *Struct, fieldName string, yy yySymType, code int) (int, KeyWord, bool) {
	for i, f := range st.Fields {
		if f.Name == fieldName {
			return i, f.Type, true
		}
	}
	yy.Errorf(-code, "struct %s has no field %q", st.Name, fieldName)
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
	//
	// index is an arbitrary user expression becoming the RIGHT operand of '*',
	// so it needs its own parentheses unless it already prints as a primary:
	// `arr[k - 1].X` must emit `N * (k - 1)`, not `N * k - 1`.
	mul := &Binop{
		yy:    yy,
		Op:    '*',
		Left:  &IntConstant{yy: yy, Val: int32(N)},
		Right: parenOperand(index, '*', true),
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

// hoistStructArrayIndices captures the array index of a struct field write
// (arr[i].X = v), compound write (arr[i].X += v), or singleton extraction
// ($struct Point p = arr[i]) into a synthesized integer temp when that index
// may have a side effect.  Each of those lowerings duplicates the index --
// across the two llListReplaceList / llList2List slots, and (for compound)
// across the cloned LHS/RHS -- so a side-effecting index such as arr[next()].X
// would otherwise run next() more than once.  A pure "simple math" index
// (indexIsSimpleMath, e.g. i + 1) is left alone; duplicating its evaluation is
// harmless.  Runs at the start of ExpandStructs, before any struct lowering.
// Jobs are collected in a read-only walk and applied afterward to avoid
// mutating a block's statement list while it is being walked.
func (s *Script) hoistStructArrayIndices() {
	defer s.TraceIn()()
	type job struct {
		block *Block
		stmt  Statement
		ref   *StructFieldRef // set for write / compound write
		slice *Slice          // set for singleton extraction
		index Expression
	}
	var jobs []job
	consider := func(owner Node, idx Expression, ref *StructFieldRef, sl *Slice) {
		if idx == nil || indexIsSimpleMath(idx) || idx.GetType() != INTEGER {
			return
		}
		block, stmt := sliceEnclosingStmt(owner)
		if block == nil {
			return // cannot hoist here; the lowering keeps its error fallback
		}
		jobs = append(jobs, job{block, stmt, ref, sl, idx})
	}
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *StructFieldRef:
			// Only an assignment / compound-assignment LHS duplicates the
			// index; a plain read lowers it once.
			if t.Index == nil {
				return true
			}
			if b, ok := t.Parent().(*Binop); ok && b.Left == Node(t) &&
				(b.Op == '=' || assignment[b.Op]) {
				consider(t, t.Index, t, nil)
			}
		case *Slice:
			// A single-index struct-array slice duplicates the index across
			// the lowered list-call start/stop slots -- both for singleton
			// extraction (arr[i], Value==nil, -> llList2List) and single-element
			// write (arr[i] = e, Value!=nil, -> llListReplaceList).  A range
			// keeps distinct bounds and is handled (or rejected) elsewhere.
			if t.Start != t.Stop {
				return true
			}
			lv, ok := t.LHS.(*LValue)
			if !ok || lv.Source == nil {
				return true
			}
			if _, isArray := structNodeInfo(lv.Source.Node); !isArray {
				return true
			}
			consider(t, t.Start, nil, t)
		}
		return true
	})
	for _, j := range jobs {
		if j.ref != nil {
			src := declareIndexTemp(j.block, j.stmt, j.ref.yy, j.index)
			j.ref.Index = mkIndexLV(j.ref.yy, src)
		} else {
			src := declareIndexTemp(j.block, j.stmt, j.slice.yy, j.index)
			lv := mkIndexLV(j.slice.yy, src)
			j.slice.Start = lv
			j.slice.Stop = lv
		}
	}
	if len(jobs) > 0 {
		s.changed = true
		s.needsReparent = true
		s.reparentIfNeeded()
	}
}

// lowerStructRead replaces a StructFieldRef read with an llList2X call.
func (s *Script) lowerStructRead(ref *StructFieldRef) bool {
	st := s.Structs[ref.StructName]
	if st == nil {
		ref.yy.Errorf(E4016, "unknown struct type %q", ref.StructName)
		return false
	}
	idx, ftype, ok := structFieldInfo(st, ref.Field, ref.yy, E4017)
	if !ok {
		return false
	}
	if ref.Index == nil && ref.Var != nil {
		// Verify singleton context.
		src := ref.yy.Lookup(ref.Var.Name)
		if src != nil {
			if _, isArray := structNodeInfo(src.Node); isArray {
				ref.yy.Errorf(E4018, "use var[i].%s for array struct %s", ref.Field, ref.Var.Name)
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
		ref.yy.Errorf(E4019, "unknown struct type %q", ref.StructName)
		return false
	}
	idx, _, ok := structFieldInfo(st, ref.Field, ref.yy, E4020)
	if !ok {
		return false
	}
	// The offset expression is used in both index slots of llListReplaceList.
	// A side-effecting index would run twice; hoistStructArrayIndices captures
	// such an index into a temp earlier in ExpandStructs, so a non-simple-math
	// index only reaches here when it could not be hoisted -- error rather
	// than double-evaluate.  A pure simple-math index is left duplicated
	// (harmless).
	if ref.Index != nil && !indexIsSimpleMath(ref.Index) {
		ref.yy.Errorf(E4021, "struct array index with side effects: hoist `%v` into a local variable before the assignment", ref.Index)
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
	// The compound expansion duplicates `ref` (including its Index) on both
	// sides of the new assignment.  hoistStructArrayIndices captures a
	// side-effecting index into a temp earlier; a non-simple-math index only
	// reaches here when it could not be hoisted, so error rather than
	// duplicate.  A pure simple-math index is left duplicated (harmless).
	if ref.Index != nil && !indexIsSimpleMath(ref.Index) {
		ref.yy.Errorf(E4022, "struct array index with side effects: hoist `%v` into a local variable before the compound assignment", ref.Index)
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
		if !ok {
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

		origStart := sl.Start
		origStop := sl.Stop
		isSingle := (origStart == origStop) // pointer equality: grammar sets both to same node

		// --- Assignment target: arr[i] = v or arr[i:j] = sub ---
		//
		// Without this branch a struct-array write falls through to the generic
		// list lowering (llListReplaceList with the RAW, unscaled indices),
		// silently corrupting the list -- a read at the same struct index no
		// longer round-trips.  Range writes are rejected outright; single-
		// element writes are supported only for a same-type struct value.
		if sl.Value != nil {
			if !isSingle {
				// arr[i:j] = sub: the RHS length need not match the range, so
				// there is no safe flat-list lowering.  Documented as
				// unsupported (README Limitations); reject rather than miscompile.
				sl.yy.Errorf(E4023, "range assignment to a struct array (`%v[i:j] = ...`) is not supported; assign elements individually", lv)
				return true
			}
			// arr[i] = rhs is supported only when rhs is a struct value of the
			// SAME type -- not a struct array, not a different struct type, not
			// a plain list.  Anything else is rejected rather than miscompiled.
			rName, rArray, rIsStruct := rhsStructInfo(sl.Value)
			if !rIsStruct || rArray || rName != structName {
				sl.yy.Errorf(E4024, "struct-array element assignment `%v[i] = ...` requires a single %q struct value; assign fields individually (`%v[i].Field = ...`) otherwise", lv, structName, lv)
				return true
			}
			// A side-effecting index would be duplicated across the two
			// llListReplaceList slots; require simple math (mirrors the read
			// and field-write paths, which hoist or reject such indices).
			if !indexIsSimpleMath(origStart) {
				sl.yy.Errorf(E4025, "struct array index with side effects: hoist `%v` into a local variable before the element assignment", origStart)
				return true
			}
			if N > 1 {
				// arr[i] = rhs -> llListReplaceList(arr, rhs, i*N, i*N + N-1).
				sl.Start = structIdxScale(origStart, N, sl.yy)
				sl.Stop = &Binop{
					yy:    sl.yy,
					Op:    '+',
					Left:  structIdxScale(origStart.Clone().(Expression), N, sl.yy),
					Right: &IntConstant{yy: sl.yy, Val: int32(N - 1)},
				}
				s.needsReparent = true
			}
			// N == 1: a single-field struct occupies one slot, so the raw index
			// is already correct; leave Start/Stop unchanged.
			return true
		}

		// --- Read slice: arr[i] or arr[i:j] ---
		if N <= 1 {
			return true
		}

		// Singleton element extraction (arr[i]) duplicates the index expression
		// across the start and stop slots of the lowered llList2List call.
		// hoistStructArrayIndices captures a side-effecting index into a temp
		// earlier; a non-simple-math index only reaches here when it could not
		// be hoisted, so error rather than double-evaluate.  A pure simple-math
		// index is left duplicated (harmless).
		if isSingle && !indexIsSimpleMath(origStart) {
			sl.yy.Errorf(E4026, "struct array index with side effects: hoist `%v` into a local variable before the element extraction", origStart)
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
			// pairs[i:j] -> llList2List(pairs, i*N, (j+1)*N - 1).  The (j+1)
			// subexpression is wrapped in a CompoundExpression so the
			// parentheses are a real node: it is the left operand of a '*',
			// and a bare `j + 1 * N - 1` would (in unoptimized output, where
			// the tree is not constant-folded away) reparse as
			// `j + (1*N) - 1` and compute the wrong Stop index.  Binop.String
			// would now parenthesize it anyway; this keeps the tree explicit.
			sl.Stop = &Binop{
				yy: sl.yy,
				Op: '-',
				Left: &Binop{
					yy: sl.yy,
					Op: '*',
					Left: &CompoundExpression{
						yy: sl.yy,
						Expr: &Binop{
							yy: sl.yy,
							Op: '+',
							// The OUTER CompoundExpression only protects the
							// `+ 1` from the surrounding `* N - 1`; origStop is
							// still spliced in as a bare operand of that '+',
							// so an end index whose own operator binds looser
							// than '+' re-associates: `pts[0 : b | c]` emitted
							// `(b | c + 1) * 2 - 1`, i.e. b | (c+1).  The START
							// index is already guarded; this is its twin.
							Left:  parenOperand(origStop, '+', false),
							Right: &IntConstant{yy: sl.yy, Val: 1},
						},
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

// rhsStructInfo reports the struct type of an assignment right-hand side, used
// to validate a struct-array element write (`arr[i] = rhs`).  It recognizes a
// struct literal (`$struct T{...}`) and a reference to a struct-typed variable;
// any other expression is reported as not-a-struct so the caller can reject it.
// Runs before ExpandStructs lowers literals/variables, so the type info is
// still present on the nodes.
func rhsStructInfo(e Expression) (name string, isArray, isStruct bool) {
	switch t := e.(type) {
	case *StructLiteral:
		return t.StructName, false, true
	case *LValue:
		if t.Source != nil {
			if n, a := structNodeInfo(t.Source.Node); n != "" {
				return n, a, true
			}
		}
	}
	return "", false, false
}

// structIdxScale returns expr * N, or expr itself when N == 1.
func structIdxScale(expr Expression, N int, yy yySymType) Expression {
	if N == 1 {
		return expr
	}
	return &Binop{
		yy: yy,
		Op: '*',
		// '*' binds tighter than the additive operators, so an index like
		// `a - b` has to keep its grouping: `arr[a - b]` scaled without
		// parentheses printed `a - b * 2` and addressed the wrong element
		// (silently -- SL accepts it).  The sibling STOP path already wrapped
		// its expression; the start did not.
		Left:  parenOperand(expr, '*', false),
		Right: &IntConstant{yy: yy, Val: int32(N)},
	}
}

// idxMinusField returns tmp - fieldIdx, or tmp itself when fieldIdx == 0.
// tmp is consumed by this call (used directly as the Left operand); callers
// needing the value more than once must pass a fresh node each time.
func idxMinusField(tmp Expression, fieldIdx int, yy yySymType) Expression {
	if fieldIdx == 0 {
		return tmp
	}
	return &Binop{
		yy:    yy,
		Op:    '-',
		Left:  tmp,
		Right: &IntConstant{yy: yy, Val: int32(fieldIdx)},
	}
}

// findEntryHelperName is the shared generated helper used to lower the
// expression form of $find.  Its signature is:
//
//	list __find_entry__(list a, list test, integer start, integer stride)
//
// It returns the N-element (stride) entry containing the match, or [] if
// test is not found.
const findEntryHelperName = "__find_entry__"

// ensureFindEntryHelper returns the shared $find expression-form helper
// function, creating and appending it to the script's globals the first
// time it is needed.  The helper is a plain LSL function operating on flat
// lists -- it knows nothing about struct types -- so one instance serves
// every $find expression in the script regardless of which struct/field is
// being searched.
func (s *Script) ensureFindEntryHelper(yy yySymType) *Function {
	for _, g := range s.Globals.Globals {
		if f, ok := g.(*Function); ok && f.Name == findEntryHelperName {
			return f
		}
	}

	lex := s.lexer
	root := yy.scope
	for root.parent != nil {
		root = root.parent
	}

	// Create a new scope, parented at the root, for the helper's parameters
	// and locals.
	savedScope := lex.scope
	lex.scope = root
	fnScope := lex.newScope()
	lex.scope = savedScope

	fyy := yySymType{lex: lex, scope: fnScope, file: yy.file, line: yy.line}

	aVar := &Variable{Type: LIST, Name: "a"}
	testVar := &Variable{Type: LIST, Name: "test"}
	startVar := &Variable{Type: INTEGER, Name: "start"}
	strideVar := &Variable{Type: INTEGER, Name: "stride"}
	for _, v := range []*Variable{aVar, testVar, startVar, strideVar} {
		fnScope.Add(&fyy, v.Type, v.Name, v)
	}

	aRef := func() *LValue { return &LValue{yy: fyy, Type: LIST, Name: "a", Source: aVar.Source} }
	testRef := func() *LValue { return &LValue{yy: fyy, Type: LIST, Name: "test", Source: testVar.Source} }
	startRef := func() *LValue { return &LValue{yy: fyy, Type: INTEGER, Name: "start", Source: startVar.Source} }
	strideRef := func() *LValue { return &LValue{yy: fyy, Type: INTEGER, Name: "stride", Source: strideVar.Source} }

	pDecl := &VariableDecl{
		yy:   fyy,
		Type: INTEGER,
		Name: "p",
		Value: &Call{
			yy:     fyy,
			Return: INTEGER,
			Name:   "llListFindStrided",
			Parameters: []Expression{
				aRef(),
				testRef(),
				startRef(),
				&IntConstant{yy: fyy, Val: -1},
				strideRef(),
			},
		},
	}
	fnScope.Add(&fyy, pDecl.Type, pDecl.Name, pDecl)
	pRef := func() *LValue { return &LValue{yy: fyy, Type: INTEGER, Name: "p", Source: pDecl.Source} }

	body := &Block{
		yy: fyy,
		Statements: []Statement{
			&AStatement{yy: fyy, Node: pDecl},
			&If{
				yy:   fyy,
				Expr: &Binop{yy: fyy, Op: '<', Left: pRef(), Right: &IntConstant{yy: fyy, Val: 0}},
				Body: &Block{yy: fyy, Statements: []Statement{
					&Return{yy: fyy, Expr: &List{yy: fyy}},
				}},
			},
			&AStatement{yy: fyy, Node: &Binop{
				yy:    fyy,
				Op:    KeyWord(SUB_ASSIGN),
				Left:  pRef(),
				Right: startRef(),
			}},
			&Return{
				yy: fyy,
				Expr: &Call{
					yy:     fyy,
					Return: LIST,
					Name:   "llList2List",
					Parameters: []Expression{
						aRef(),
						pRef(),
						&Binop{
							yy: fyy,
							Op: '-',
							Left: &Binop{
								yy:    fyy,
								Op:    '+',
								Left:  pRef(),
								Right: strideRef(),
							},
							Right: &IntConstant{yy: fyy, Val: 1},
						},
					},
				},
			},
		},
	}

	f := &Function{
		yy:         fyy,
		Name:       findEntryHelperName,
		Return:     LIST,
		Parameters: []*Variable{aVar, testVar, startVar, strideVar},
		Body:       body,
	}
	root.Add(&fyy, LIST, findEntryHelperName, f)

	s.Globals.Globals = append(s.Globals.Globals, f)
	s.needsReparent = true
	return f
}

// lowerStructFind replaces a $find(arr, Field: value) expression with a call
// to the shared __find_entry__ helper (see ensureFindEntryHelper).
func (s *Script) lowerStructFind(f *StructFind) bool {
	st := s.Structs[f.StructName]
	if st == nil {
		f.yy.Errorf(E4027, "unknown struct type %q", f.StructName)
		return false
	}
	fieldIdx, fieldType, ok := structFieldInfo(st, f.Field, f.yy, E4028)
	if !ok {
		return false
	}
	N := len(st.Fields)

	helper := s.ensureFindEntryHelper(f.yy)

	call := &Call{
		yy:     f.yy,
		Return: LIST,
		Name:   helper.Name,
		Parameters: []Expression{
			f.Array,
			&List{yy: f.yy, Exprs: []Expression{
				&Typecast{yy: f.yy, Type: fieldType, Value: f.Value},
			}},
			&IntConstant{yy: f.yy, Val: int32(fieldIdx)},
			&IntConstant{yy: f.yy, Val: int32(N)},
		},
	}
	Replace(f, call)
	return true
}

// checkStructFindBindTypes validates the targets of every two-target
// "idx, e = $find(arr, Field: value);" statement before lowering begins.
//
//   - IndexTarget (if not discarded) must be `integer`.
//   - EntryTarget (if not discarded) must not be declared as a pointer to a
//     DIFFERENT struct type than the array's element type.  Both
//     `$struct Person *e` and a plain `list e` are valid; only a mismatched
//     `$struct OtherType *e` is rejected.  Without this check, both struct
//     pointer types lower to plain `list`, so the generic type checker can't
//     tell them apart -- field accesses on EntryTarget would silently read
//     the wrong field offsets (a miscompile, not a compile error).
func (s *Script) checkStructFindBindTypes() {
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		b, ok := n.(*StructFindBind)
		if !ok {
			return true
		}
		if b.IndexTarget != nil && b.IndexTarget.GetType() != INTEGER {
			b.IndexTarget.YYp().Errorf(E4029, "$find index target must be `integer`, got `%v`", b.IndexTarget.GetType())
		}
		if b.EntryTarget != nil {
			if src := b.EntryTarget.Source; src != nil {
				if vd, ok := src.Node.(*VariableDecl); ok && vd.StructName != "" && vd.StructName != b.Find.StructName {
					b.EntryTarget.YYp().Errorf(E4030, "$find entry target must be `$struct %s *` or `list`, got `$struct %s *`", b.Find.StructName, vd.StructName)
				}
			}
		}
		return true
	})
}

// lowerStructFindBind lowers the two-target "idx, e = $find(arr, Field: value);"
// statement into inline statements that call llListFindStrided exactly once.
// Either target may be nil (a $_/_ discard), in which case its assignment is
// simply not emitted.
func (s *Script) lowerStructFindBind(b *StructFindBind) bool {
	find := b.Find
	st := s.Structs[find.StructName]
	if st == nil {
		find.yy.Errorf(E4031, "unknown struct type %q", find.StructName)
		return false
	}
	fieldIdx, fieldType, ok := structFieldInfo(st, find.Field, find.yy, E4032)
	if !ok {
		return false
	}
	N := len(st.Fields)

	block, stmt := sliceEnclosingStmt(b)
	if block == nil {
		b.yy.Errorf(E4033, "$find two-target statement must appear in a block")
		return false
	}

	yy := b.yy

	findCall := &Call{
		yy:     yy,
		Return: INTEGER,
		Name:   "llListFindStrided",
		Parameters: []Expression{
			find.Array.Clone().(Expression),
			&List{yy: yy, Exprs: []Expression{
				&Typecast{yy: yy, Type: fieldType, Value: find.Value},
			}},
			&IntConstant{yy: yy, Val: int32(fieldIdx)},
			&IntConstant{yy: yy, Val: -1},
			&IntConstant{yy: yy, Val: int32(N)},
		},
	}

	if b.IndexTarget == nil && b.EntryTarget == nil {
		declareIndexTemp(block, stmt, yy, findCall)
		Replace(b, &EmptyStatement{yy: yy})
		return true
	}

	// flatIdx reads the raw (unstrided) result of llListFindStrided: -1 when
	// not found, else the flat list index of the matched field.  When
	// IndexTarget is present it IS the call's destination, so no separate
	// temp is needed -- llListFindStrided's -1 already doubles as the
	// not-found value for IndexTarget.
	var preStmt Statement
	var flatIdx func() Expression
	if b.IndexTarget != nil {
		preStmt = &AStatement{yy: yy, Node: &Binop{
			yy: yy, Op: '=',
			Left:  b.IndexTarget.Clone().(*LValue),
			Right: findCall,
		}}
		flatIdx = func() Expression { return b.IndexTarget.Clone().(Expression) }
	} else {
		tmpSrc := declareIndexTemp(block, stmt, yy, findCall)
		flatIdx = func() Expression { return mkIndexLV(yy, tmpSrc) }
	}

	var thenStmts, elseStmts []Statement
	if b.EntryTarget != nil {
		thenStmts = append(thenStmts, &AStatement{yy: yy, Node: &Binop{
			yy:    yy,
			Op:    '=',
			Left:  b.EntryTarget.Clone().(*LValue),
			Right: &List{yy: yy},
		}})
		// Computed first in elseStmts, while flatIdx still holds the flat
		// (unstrided) index -- the IndexTarget rewrite below overwrites it.
		elseStmts = append(elseStmts, &AStatement{yy: yy, Node: &Binop{
			yy:   yy,
			Op:   '=',
			Left: b.EntryTarget.Clone().(*LValue),
			Right: &Call{
				yy:     yy,
				Return: LIST,
				Name:   "llList2List",
				Parameters: []Expression{
					find.Array.Clone().(Expression),
					idxMinusField(flatIdx(), fieldIdx, yy),
					&Binop{
						yy: yy,
						Op: '-',
						Left: &Binop{
							yy:    yy,
							Op:    '+',
							Left:  idxMinusField(flatIdx(), fieldIdx, yy),
							Right: &IntConstant{yy: yy, Val: int32(N)},
						},
						Right: &IntConstant{yy: yy, Val: 1},
					},
				},
			},
		}})
	}
	if b.IndexTarget != nil {
		// Not-found case: llListFindStrided already left -1 in IndexTarget.
		// Found case: rewrite the flat index in place as the strided ordinal.
		elseStmts = append(elseStmts, &AStatement{yy: yy, Node: &Binop{
			yy:   yy,
			Op:   '=',
			Left: b.IndexTarget.Clone().(*LValue),
			Right: &Binop{
				yy: yy,
				Op: '/',
				// idxMinusField yields `idx - fieldIdx` for any field past the
				// first, and '-' binds looser than '/': without parentheses
				// `(idx - fieldIdx) / N` PRINTS as `idx - fieldIdx / N`, so a
				// $find on a non-first field returned a bogus index (SL accepts
				// it silently).  Field 0 emits a bare `idx / N` and was fine,
				// which is why this hid.
				Left:  parenOperand(idxMinusField(flatIdx(), fieldIdx, yy), '/', false),
				Right: &IntConstant{yy: yy, Val: int32(N)},
			},
		}})
	}

	var ifStmt *If
	if len(thenStmts) == 0 {
		// Nothing to do in the not-found case (no EntryTarget to clear, and
		// IndexTarget already holds the call's -1 sentinel).  Emit
		// `if (idx >= 0) { found }` rather than an empty then-block with an
		// else, which is smaller and is what the unoptimized lowering ships.
		ifStmt = &If{
			yy:   yy,
			Expr: &Binop{yy: yy, Op: GEQ, Left: flatIdx(), Right: &IntConstant{yy: yy, Val: 0}},
			Body: &Block{yy: yy, Statements: elseStmts},
		}
	} else {
		ifStmt = &If{
			yy:   yy,
			Expr: &Binop{yy: yy, Op: '<', Left: flatIdx(), Right: &IntConstant{yy: yy, Val: 0}},
			Body: &Block{yy: yy, Statements: thenStmts},
			Else: &Block{yy: yy, Statements: elseStmts},
		}
	}

	if preStmt != nil {
		Replace(b, &Block{yy: yy, Statements: []Statement{preStmt, ifStmt}})
	} else {
		Replace(b, ifStmt)
	}
	return true
}
