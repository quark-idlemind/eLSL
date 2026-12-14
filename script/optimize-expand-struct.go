package script

import (
	"fmt"
	"strings"
)

// backfillLValue resolves an LValue the parser left unbound because it named
// a global declared later in the file: it sets Source and, if unset, Type from
// the declaration the completed global scope now holds.  An LValue that is
// already bound, or names something other than a variable, is left alone.
// Passes that run before BasicChecks binds forward references (ExpandLen,
// ResolveStructArrayRefs) call it on the operands whose type they need.
func backfillLValue(lv *LValue) {
	if lv == nil || lv.Source != nil {
		return
	}
	src := lv.yy.lookupForward(lv.Name)
	if src == nil {
		return
	}
	switch src.Node.(type) {
	case *Variable, *VariableDecl:
		lv.Source = src
		if lv.Type == 0 {
			lv.Type = src.Node.GetType()
		}
	}
}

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
		src := lval.Source
		if src == nil {
			src = yy.lookupForward(lval.Name)
		}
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
		case *Slice:
			// Struct-array slice reads/writes and singleton RHS values may
			// reference globals declared later in the file; backfill their
			// LValue sources before ExpandStructs inspects them.
			if lv, ok := t.LHS.(*LValue); ok {
				backfillLValue(lv)
			}
			if lv, ok := t.Value.(*LValue); ok {
				backfillLValue(lv)
			}
		case *StructFindBind:
			// IndexTarget and EntryTarget may be forward-declared globals;
			// backfill them before checkStructFindBindTypes validates them.
			backfillLValue(t.IndexTarget)
			backfillLValue(t.EntryTarget)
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
	// declared holds every local declaration the walk has finished.  The walk
	// is post-order, so it finishes a declaration only after its initializer
	// and after every statement above it: a local missing from here is not
	// yet in scope at the node being visited (C106, C119).
	declared := map[*VariableDecl]bool{}
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if vd, ok := n.(*VariableDecl); ok {
			declared[vd] = true
			return true
		}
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
		src := lval.yy.lookupForward(lval.Name)
		if src == nil {
			// A dotted Name is the `A.B.C` production: the parser reads the
			// leftmost pair as a stencil-instance member, one flat identifier.
			// When no such member exists the other reading is A.B.C = (A.B).C,
			// where A is an ordinary variable -- a struct singleton whose field
			// B is a vector or rotation, which is what resolveNestedFieldRef
			// builds.  Only a *variable* base is retried: leaving a stencil
			// instance (or anything else) to the message below keeps the
			// has-no-member and undefined-instance reports where they are.
			if base, fname, dotted := strings.Cut(lval.Name, "."); dotted {
				// Not lookupForward: the A.B.C production never looked A
				// up, so an A declared above this use is a local that is
				// in scope.  One declared below it is not, and the search
				// goes on outward past it.
				if bsrc := lookupDeclared(&lval.yy, base, declared); bsrc != nil {
					switch bsrc.Node.(type) {
					case *Variable, *VariableDecl:
						// The new base is spliced into b rather than Replaced,
						// so its parent pointer is this pass's to schedule.
						resolveNestedFieldRef(b, bsrc, base, fname, field)
						s.needsReparent = true
						return true
					}
				}
			}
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
				lval.yy.Errorf(E1015, "%s: not a variable, is %s%s", member, userKind(mn), declaredWhere(mn))
			}
			return true
		case *Const:
			// A $const the parser could not substitute: one declared later in
			// the file, or a stencil instance's const formal (`Inst.v.y`,
			// which only exists once ExpandStencils has run).  Substitute the
			// value, as ExpandConst does for one declared first, and resolve
			// the component on the constant -- the same path `V.y` takes
			// when V is declared above it (CodeReview G5.17).  The value is
			// substituted, never the name, so no identifier that is absent
			// from the output can be emitted.
			b.Left = cloneExpr(v.Value)
			b.Left.SetParent(b)
			s.needsReparent = true
			resolveConstFieldRef(b, field)
			return true
		default:
			lval.yy.Errorf(E1017, "%s: not a variable, is %s%s", lval.Name, userKind(v), declaredWhere(v))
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
				lval.yy.Errorf(E2006, "invalid type %v in %s.%s", lval.Type, lval.yy.nanName(lval.Name, lval.Source), field.Name)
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
	s.reparentIfNeeded()
}

// lookupDeclared is yy.Lookup for a name the parser never looked up, given
// the set of local declarations already complete at the point of use: a local
// not in declared is declared below the use, so it is passed over and the
// search goes on outward.  A parameter and a global-scope name are always
// visible.
func lookupDeclared(yy *yySymType, name string, declared map[*VariableDecl]bool) *Source {
	for sc := yy.scope; sc != nil; sc = sc.parent {
		src := sc.Lookup(name)
		if src == nil {
			continue
		}
		if vd, ok := src.Node.(*VariableDecl); ok && src.Scope != nil && src.Scope.parent != nil && !declared[vd] {
			continue
		}
		yy.lex.addRef(src.Uid, Location{File: yy.file, Line: yy.line, Column: yy.column})
		return src
	}
	return nil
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
	if validComponentName(t, name) {
		return
	}
	// The component name is an identifier in a name position, so it may be the
	// `$NaN` alias -- `v.$NaN` on a base whose type was not known at parse time
	// lands here rather than in the grammar's E0018/E0019 (U18).
	shown := yy.nanName(name, yy.Lookup(name))
	switch t {
	case VECTOR:
		yy.Errorf(E3012, "vector element must be x, y, or z, not %s", shown)
	case QUATERNION:
		yy.Errorf(E3013, "rotation element must be x, y, z, or s, not %s", shown)
	}
}

// validComponentName is checkComponentName's question without the report, for
// the caller that has to know the answer before it decides what to build.
// Anything that is not VECTOR or QUATERNION has no components at all, so it
// answers false -- badFieldBase, not checkComponentName, is that base's report.
func validComponentName(t KeyWord, name string) bool {
	switch t {
	case VECTOR:
		return name == "x" || name == "y" || name == "z"
	case QUATERNION:
		return name == "x" || name == "y" || name == "z" || name == "s"
	}
	return false
}

// resolveNestedFieldRef resolves `A.B.C` where A is an ordinary variable, the
// reading the parser does NOT take: its A.B.C production assumes A.B is a
// stencil-instance member (a single flat identifier), and ResolveFieldRefs only
// gets here when no member of that name exists.
//
//	$struct S { V vector }
//	$struct S s;
//	... s.V.x ...
//
// The base A.B becomes the StructFieldRef the two-part form would have built,
// so `b` is left as the same Binop '.' a plain `v.x` parses to -- with a base
// that is not yet addressable.  expandStructFieldComponents gives it a variable
// base later, once ExpandStructs knows the field's type.
//
// The two non-struct bases are reported here rather than left to fall out
// somewhere later as a confusing type error: a vector/rotation A makes A.B a
// float, which has no components, and any other A has no fields at all.
func resolveNestedFieldRef(b *Binop, bsrc *Source, base, fname string, comp *LValue) {
	bt := bsrc.Node.GetType()
	switch bt {
	case VECTOR, QUATERNION:
		checkComponentName(&comp.yy, bt, fname)
		badFieldBase(&comp.yy, FLOAT, base+"."+fname, comp.Name)
	case LIST:
		structName, isArray := structNodeInfo(bsrc.Node)
		if structName == "" || isArray {
			// A plain list has no fields; a struct ARRAY needs an index, and
			// arr[i].F.C has no production at all, so this is the singleton
			// spelling of an array variable.
			badFieldBase(&comp.yy, bt, base, fname)
			return
		}
		blv := &LValue{yy: comp.yy, Type: bt, Name: base, Source: bsrc}
		b.Left = &StructFieldRef{
			yy:         b.yy,
			Var:        blv,
			Field:      fname,
			StructName: structName,
		}
		// A component is always a float; whether this FIELD has components at
		// all is expandStructFieldComponents' check, which needs the struct
		// declaration ExpandStructs has not collected yet.
		comp.Type = FLOAT
	default:
		badFieldBase(&comp.yy, bt, base, fname)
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
// be constants (E4058, E4043) that stencilSlotFold has already materialized as
// literals, so folding the component out is enough here.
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
	s.startStructBounds()

	// Check $find two-target bind types before any lowering clears the
	// EntryTarget's StructName (lowerStructVarDecl runs in the same pass as
	// lowerStructFindBind, and may visit the EntryTarget's declaration first).
	s.checkStructFindBindTypes()

	// Capture side-effecting struct array indices in temps before any
	// lowering duplicates them (write / compound write / singleton extract).
	s.hoistStructArrayIndices()

	// Give `s.V.x` a variable base, before lowerStructRead turns `s.V` into
	// the llList2Vector call a component cannot be taken of.
	s.expandStructFieldComponents()

	// Scale struct array slice indices to flat-list coordinates before any
	// VariableDecl lowering clears the StructName / IsArray fields.
	s.scaleStructArraySlices()

	// A lowering that REPORTS instead of lowering returns false and leaves its
	// node in the tree, deliberately: nothing else below knows how to lower it,
	// and the pass bails at the end anyway.  But the loop re-walks, so the next
	// iteration finds that same node and says the same thing again -- once per
	// iteration remaining, which is a fact about the rest of the file and not
	// about the mistake.  Two unrelated compound assignments ahead of a bad
	// field name turned two copies of its message into three (C32).
	//
	// reported is the memory that makes each of these come out once.  It is
	// keyed by NODE rather than by (position, message) on purpose: two $stencil
	// instances stamp two copies of one mistake and each copy is a real one, so
	// what the author sees is the stencil's position twice -- exactly what every
	// other diagnostic in a stencil body already prints.
	//
	// NOT shared with expandStructFieldComponents' `refused` map, which is the
	// same shape over a different set.  That one records "do not retry", and its
	// members include nodes that declined WITHOUT reporting precisely so that
	// lowerStructRead here reports them; one map for both would swallow those.
	reported := map[Node]bool{}
	var findEntryHelper *Function

	// lowerOnce runs one lowering attempt on n and reports whether it changed
	// the tree.  An attempt that reported is not made again.  The error count is
	// what separates "declined and said so" from the several arms that decline
	// SILENTLY -- a compound operator the grammar already expanded, a field type
	// that has no ++ at all -- which must stay retryable, since another arm is
	// expected to lower or report those on a later visit.
	lowerOnce := func(n Node, lower func() bool) bool {
		if reported[n] {
			return false
		}
		before := len(s.yy.lex.errors)
		if lower() {
			return true
		}
		if len(s.yy.lex.errors) != before {
			reported[n] = true
		}
		return false
	}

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
				if lowerOnce(vd, func() bool { return s.lowerStructVarDecl(vd) }) {
					anyChange = true
					s.needsReparent = true
				}
				return false

			case DepthFirst, LeafNode:
				switch t := n.(type) {
				case *StructLiteral:
					if lowerOnce(t, func() bool {
						// Standalone literal (e.g., RHS of list +=).
						//
						// A nameless literal is the braced SHORT form,
						// which the grammar admits nowhere but a var-decl
						// initializer -- expression context takes
						// struct_named_literal, which always carries a
						// name -- and lowerStructVarDecl fills the name in
						// from the declaration before this loop can reach
						// the literal.  That is now true on ALL of its
						// paths including the E4010 one (U13 --
						// nameShortFormLiterals), and nothing else builds
						// a nameless literal, Clone copying StructName.
						//
						// So this cannot fire, and E4009 -- "$struct
						// literal without type name", which used to be
						// what an unknown struct type's orphaned
						// initializer got -- is RETIRED rather than left
						// dark.  Declining is the right answer if the
						// impossible happens: the literal survives the
						// pass un-lowered and the output re-parse rejects
						// it, which is a compiler bug reported as one,
						// rather than a message telling an author their
						// literal has no name when they wrote the name on
						// the line above.
						if t.StructName == "" {
							return false
						}
						lowered := s.buildStructList(t, false)
						if lowered == nil {
							return false
						}
						Replace(t, lowered)
						return true
					}) {
						anyChange = true
					}
				case *Binop:
					ref, isRef := t.Left.(*StructFieldRef)
					if !isRef {
						return true
					}
					switch {
					case t.Op == '=':
						if lowerOnce(t, func() bool { return s.lowerStructWrite(t, ref) }) {
							anyChange = true
						}
					case assignment[t.Op]:
						if lowerOnce(t, func() bool { return s.expandStructCompoundAssign(t, ref) }) {
							anyChange = true
						}
					}
				case *Prefix, *Postfix:
					// `s.N++` and its three siblings.  The operand is a WRITE
					// (structWriteOp), so the *StructFieldRef arm below left it
					// alone: a field read lowers to a CALL and SL will no more
					// increment one than take a component of it, so what the
					// plain read path emitted was `++llList2Integer(s, 0)`,
					// which SL refuses (C29).
					//
					// Declining leaves the read to be lowered here rather than
					// on the next iteration, because the arm below will decline
					// again -- and an un-lowered StructFieldRef reaches the
					// output.  lowerStructRead is where the type and field
					// errors are reported, and where a field type that has no
					// ++ at all gets the call whose type checkUnaryOperand can
					// name (E3025).
					op, ref, isIncDec := structIncDecOperand(n)
					if !isIncDec {
						return true
					}
					if lowerOnce(n, func() bool {
						return s.lowerStructIncDec(n, op, ref) || s.lowerStructRead(ref)
					}) {
						anyChange = true
						s.needsReparent = true
					}
				case *StructFieldRef:
					// Skip if we are written through: the parent handles the
					// write (Binop) or the ++ / -- (Prefix, Postfix).
					if structWritesThrough(t) {
						return true
					}
					if lowerOnce(t, func() bool { return s.lowerStructRead(t) }) {
						anyChange = true
					}
				case *StructFind:
					// Skip if owned by a StructFindBind; that statement's own
					// lowering handles its embedded StructFind directly.
					if _, ok := t.Parent().(*StructFindBind); ok {
						return true
					}
					if lowerOnce(t, func() bool { return s.lowerStructFind(t, &findEntryHelper) }) {
						anyChange = true
					}
				case *StructFindBind:
					if lowerOnce(t, func() bool { return s.lowerStructFindBind(t) }) {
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

// reportedUnknownStruct records name as a struct type known not to exist, and
// reports whether it had ALREADY been recorded.
//
// One misspelt or undeclared type name is resolved independently by the
// declaration, by any literal in its initializer, by every field read and
// write through it and by either form of $find, and each of those six sites
// asked the question and answered it out loud.  So `$struct Unknown []pts = {
// $struct Unknown{X: 1} };` plus one read printed the same sentence three
// times at three different positions, inviting the author to hunt for two more
// mistakes that do not exist (U15).  C32 had already removed the re-walk that
// multiplied each of those three; this removes the three.
//
// The line drawn is between a place the author must EDIT and a place that is
// merely a consequence:
//
//   - a DECLARATION (E4010) always reports.  Two declarations naming the same
//     absent type are two lines to fix, and staying quiet about the second
//     would send the author round the loop twice.
//   - a USE -- literal, read, write, either $find -- reports only if the type
//     name has not been reported yet.  Fixing the declaration fixes every one
//     of them, so a second message adds a position and no information.
//
// A use still reports when it is the FIRST site to see the name, which is what
// keeps a struct-typed PARAMETER diagnosed: the pass has no check of its own
// for a parameter's type name, so there is no declaration message to defer to.
//
// Suppression can never silence a compile: nothing is suppressed until
// something has been reported, so lex.fatal is already set and the pass still
// bails rather than emitting the un-lowered eLSL.
func (s *Script) reportedUnknownStruct(name string) bool {
	if s.badStructs == nil {
		s.badStructs = map[string]bool{}
	}
	seen := s.badStructs[name]
	s.badStructs[name] = true
	return seen
}

// nameShortFormLiterals copies v's declared struct type onto every short-form
// literal in its initializer that does not already carry a name.
//
// The short form `{X: 1}` is admitted by the grammar in one place only, a
// struct variable declaration's initializer, and it is the declaration that
// says what type it is.  The lowering arms below do this as a step of building
// the list; this exists for the arm that never gets that far, where naming the
// literal is the difference between one message and two (see the E4010 arm).
//
// A literal that already names a type keeps it: `$struct A v = $struct B{...}`
// is a type MISMATCH, which is a different message (E4012/E4013), and on the
// unknown-type path it is the second unknown name and reports on its own.
func (s *Script) nameShortFormLiterals(v *VariableDecl) {
	name := func(e Expression) {
		if sl, ok := e.(*StructLiteral); ok && sl.StructName == "" {
			sl.StructName = v.StructName
		}
	}
	switch t := v.Value.(type) {
	case *StructLiteral:
		name(t)
	case *List:
		// The array form: `$struct T []a = { {X: 1}, {X: 2} };` is a List of
		// one literal per element, and each of them is short-form.
		for _, e := range t.Exprs {
			name(e)
		}
	}
}

// lowerStructVarDecl converts a struct-typed VariableDecl to a plain list
// variable.  Returns true if any change was made.
func (s *Script) lowerStructVarDecl(v *VariableDecl) bool {
	st := s.Structs[v.StructName]
	if st == nil {
		s.reportedUnknownStruct(v.StructName)
		v.yy.Errorf(E4010, "unknown struct type %q", v.StructName)
		// Clearing StructName marks the declaration lowered, which leaves any
		// short-form initializer standing: the next walk no longer sees a
		// struct-typed declaration, so it descends into the children it
		// skipped before.  A short form has no type name of its own -- it
		// takes the declaration's, exactly as the arms below give it one --
		// and an unnamed literal reaching the walk was reported as "$struct
		// literal without type name", which contradicts what the author
		// wrote: they DID name a type, and the type is what does not exist
		// (U13).  Name it here too, on the failing path as on the succeeding
		// ones, and the literal's own resolution of the name is then a USE
		// that badStructs (recorded just above) keeps quiet.
		s.nameShortFormLiterals(v)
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
		if !s.reportedUnknownStruct(sl.StructName) {
			sl.yy.Errorf(E4014, "unknown struct type %q", sl.StructName)
		}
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
		// A second value for the same field used to overwrite the first,
		// which then vanished along with any side effect it had
		// (CodeReview G5.15).  The declaration refuses a duplicate field
		// name (E1003); so does the literal.
		if _, dup := supplied[name]; dup {
			sl.yy.Errorf(E4076, "duplicate field %s in struct %s literal", name, st.Name)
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
		// One node per SLOT.  A single &FloatConstant{} stored into X, Y and
		// Z would be one node with three parents and one .parent field, so
		// whichever pass rewrote or reparented one component would silently
		// move the other two ("One node, one parent", OptimizerSafety.md).
		return &Vector{yy: yy, X: &FloatConstant{yy: yy}, Y: &FloatConstant{yy: yy}, Z: &FloatConstant{yy: yy}}
	case QUATERNION:
		return &Quaternion{yy: yy, X: &FloatConstant{yy: yy}, Y: &FloatConstant{yy: yy},
			Z: &FloatConstant{yy: yy}, S: &FloatConstant{yy: yy, Val: 1.0}}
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
// (arr[i].X = v), compound write (arr[i].X += v), component write
// (arr[i].V.x = f, and the ++ / -- forms), or singleton extraction
// ($struct Point p = arr[i]) into a synthesized integer temp when that index
// may have a side effect.  Each of those lowerings duplicates the index --
// across the two llListReplaceList / llList2List slots, (for compound) across
// the cloned LHS/RHS, and (for a component write) across the read and the
// write-back, which are two separate statements -- so a side-effecting index
// such as arr[next()].X would otherwise run next() more than once.  A pure
// "simple math" index (indexIsSimpleMath, e.g. i + 1) is left alone;
// duplicating its evaluation is harmless.  Runs at the start of ExpandStructs,
// before any struct lowering.
// Jobs are collected in a read-only walk and applied afterward to avoid
// mutating a block's statement list while it is being walked.
//
// THE ORDER AGAINST expandStructFieldComponents, which is the one thing the
// component-write arm turns on.  This pass runs FIRST, and must: the component
// write lowers to `read the field / set the component / write the field back`,
// and the write-back holds a CLONE of the whole StructFieldRef, index and all.
// Capturing the index afterwards would be capturing two copies of it into two
// temps -- `arr[i++].V.x = 1.0` incrementing i twice -- and no later pass can
// tell the copies came from one source expression.  Capture first, and the
// clone is a clone of a temp read.
//
// The placement that follows from running first is that the index temp lands
// AHEAD of the right-hand side, which SL evaluates before the store.  That is
// the order `arr[i].F = e` (no component) already has, because the same hoist
// puts the same temp in the same place, so the two spellings agree; it is a
// question about this pass as a whole rather than about the component arm, and
// changing it here alone would make them disagree.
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
		if structCompRepeatsEval(owner) {
			// The temp goes in front of the enclosing STATEMENT, and in a loop
			// condition or a for clause that statement is the LOOP: the index
			// would be evaluated once, before the first iteration, and every
			// iteration would then address the entry it happened to name.
			//
			//	for (i = 0; i < 2; arr[next()].N = 7) i++;
			//
			// hoisted `integer __v_00001 = next();` above the for and wrote
			// entry 0 twice -- silently, since the emitted LSL is valid.  This
			// is the same question expandStructFieldComponents asks with
			// structCompRepeatsEval before hoisting a component read, asked of
			// the index; there is no placement that answers it, so refuse.
			//
			// Name the access the way the author spelled it.  A Slice prints
			// itself commented out, because it must never reach the output as
			// code, and a message is the one place that is wrong.
			what := fmt.Sprint(owner)
			if sl != nil {
				what = fmt.Sprintf("%v[%v]", sl.LHS, sl.Start)
			}
			owner.YYp().Errorf(E3032,
				"%s: the array index `%v` may have a side effect, and it has to be evaluated exactly once into a local -- but this is a loop condition or a for clause, where that local would be evaluated once for the whole loop; move it into the loop body and index with a local integer assigned there",
				what, idx)
			// Then capture it anyway, and do NOT return.  Every lowering
			// downstream refuses an index it can see was not captured
			// (E4021 / E4022 / E4025 / E4026), so returning here would report
			// the same mistake a second time in vaguer words.  The capture is
			// error RECOVERY: Errorf is fatal, s.bailOnFailure ends the pass
			// and nothing is emitted, so the misplaced temp is never anyone's
			// answer.  A future that makes this diagnostic non-fatal has to
			// return here instead.
		}
		// Same shape of answer, for the position C39 names: the test of a
		// $case that is not the first one, where the local would be declared
		// in front of the whole dispatch and would run even when an earlier
		// case matched.  Reported here and then captured anyway, for the
		// reason the paragraph above gives -- the downstream lowerings would
		// otherwise repeat it as E4021 / E4022 / E4025 / E4026.
		refuseCaseTestHoist(owner, idx)
		block, stmt := sliceEnclosingStmt(owner)
		if block == nil {
			return // cannot hoist here; the lowering keeps its error fallback
		}
		jobs = append(jobs, job{block, stmt, ref, sl, idx})
	}
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *StructFieldRef:
			// Only a WRITE duplicates the index; a plain read lowers it once,
			// and so does a component read, whose temp initializer holds the
			// one and only copy of the ref.
			if t.Index == nil {
				return true
			}
			// Look through a component access: in `arr[i].V.x = e` the ref is
			// the base of the '.' and the assignment is the '.'s parent, but
			// it is still the ref -- and its index -- that gets duplicated.
			child := Node(t)
			if c, ok := t.Parent().(*Binop); ok && c.Op == '.' && c.Left == child {
				child = c
			}
			if structWritesThrough(child) {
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

// expandStructFieldComponents gives every `structvar.Field.component` a
// variable base.
//
//	$struct S { V vector }
//	$struct S s;
//	llOwnerSay((string)s.V.x);
//
// `s.V` lowers to llList2Vector(s, 0), and a CALL cannot be the base of a
// component access any more than a literal can -- Second Life's own parser
// refuses llGetPos().y.  Nothing can be folded out either, the way C16's
// substituted constant base could be, so the only rewrite available is the one
// the author would otherwise write by hand: assign the field to a local and
// take the component of THAT.
//
//	vector __v_00001 = llList2Vector(s, 0);
//	llOwnerSay((string)__v_00001.x);
//
// Runs before the lowering loop, while `s.V` is still a StructFieldRef: the
// temp's initializer is that same node, so lowerStructRead lowers it in place
// one step later and the call ends up where it is addressable.
//
// A temp is only sound where it does not move WHEN the field is read or change
// HOW MANY TIMES.  Four positions fail that test and are refused (E3027) rather
// than rewritten, each naming the hand-written remedy, which the author can
// place where the compiler may not:
//
//   - a loop condition or for-post clause, where the enclosing statement runs
//     once and the clause runs once per iteration (structCompRepeatsEval);
//   - a global initializer or any other position with no enclosing block to
//     declare the temp in (sliceEnclosingStmt);
//   - after something impure in the same statement, which the hoist would jump
//     ahead of (structCompCrossesImpurity).  The read itself is pure, so this
//     only matters when the earlier work can write the struct variable, but in
//     Translate -- before CheckSideEfects -- indexIsSimpleMath's syntactic
//     purity is the only trustworthy test;
//   - an assignment that is not a statement of its own, because the write's
//     read-modify-write needs three statements (rewriteStructCompWrite).
//
// One node is rewritten per iteration, re-walking each time, because a rewrite
// moves nodes (a hoisted RHS carries its own `s.V.x` into a new statement) and
// a job list collected up front would hold stale positions.  A node that cannot
// be rewritten is recorded so the loop still terminates.
func (s *Script) expandStructFieldComponents() {
	defer s.TraceIn()()
	refused := map[Node]bool{}
	for {
		var target *Binop
		s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
			if target != nil {
				return true
			}
			b, ok := n.(*Binop)
			if !ok || b.Op != '.' || refused[b] {
				return true
			}
			if _, ok := b.Left.(*StructFieldRef); ok {
				target = b
			}
			return true
		})
		if target == nil {
			return
		}
		if !s.expandOneStructFieldComponent(target) {
			refused[target] = true
			continue
		}
		s.changed = true
		s.needsReparent = true
		s.reparentIfNeeded()
	}
}

// expandOneStructFieldComponent rewrites a single `structvar.Field.component`.
// Returns false when it did not change the tree -- either because it reported
// the refusal itself, or because the node is malformed in a way ExpandStructs'
// own lowering reports (an unknown struct type or field name), which it must be
// left in place to do.
func (s *Script) expandOneStructFieldComponent(b *Binop) bool {
	ref := b.Left.(*StructFieldRef)
	comp, ok := b.Right.(*LValue)
	if !ok {
		return false
	}
	st := s.Structs[ref.StructName]
	if st == nil {
		return false // lowerStructRead reports the unknown type
	}
	ftype := KeyWord(0)
	for _, f := range st.Fields {
		if f.Name == ref.Field {
			ftype = f.Type
		}
	}
	if ftype == 0 {
		return false // lowerStructRead reports the unknown field
	}
	if !validComponentName(ftype, comp.Name) {
		// Either the component name is wrong for a vector/rotation field, or
		// the field has no components at all.
		if ftype == VECTOR || ftype == QUATERNION {
			checkComponentName(&comp.yy, ftype, comp.Name)
		} else {
			badFieldBase(&comp.yy, ftype, ref.String(), comp.Name)
		}
		return false
	}

	if op, isWrite := structWriteOp(b); isWrite {
		return s.rewriteStructCompWrite(b, ref, ftype, op)
	}

	if structCompRepeatsEval(b) {
		return refuseStructComp(ref, comp, false, "in a loop condition or a for-post clause, which runs once per iteration while the temp would be evaluated once")
	}
	if structCompIndexMoves(b, ref) {
		return refuseStructArrayCompIndex(ref, comp)
	}
	if structCompCrossesImpurity(b) {
		return refuseStructComp(ref, comp, false, "after something in the same statement that may have a side effect, which the temp would be evaluated before")
	}
	block, anchor := sliceEnclosingStmt(b)
	if block == nil {
		return refuseStructComp(ref, comp, false, "here: there is no enclosing block to declare it in")
	}
	src := declareTempBefore(block, anchor, b.yy, ftype, ref)
	b.Left = &LValue{yy: b.yy, Type: ftype, Name: src.Name, Source: src}
	return true
}

// structCompCrossesImpurity reports whether hoisting the field read at b to the
// front of its enclosing statement would jump it ahead of something that may
// have a side effect.  The read itself is pure, so this only matters when that
// something can write the struct variable -- but in Translate, before
// CheckSideEfects, indexIsSimpleMath's syntactic purity is the only test that
// can be trusted (see its comment), so a call of any kind counts.
//
// conflictsBeforePosition does the walk; the loop in front of it is the one arm
// this caller needs and the inliner deliberately does not have.  A vector or
// rotation LITERAL is that walk's unmodeled `default`, answered by refusing --
// which would refuse `<s.V.x, s.V.y, s.V.z>`, the shape a struct of vectors is
// most often spelled with.  Not knowing the order between the components is not
// the same as being unable to answer: if NO component is impure, no order can
// put an impure one first.  Ask that question, then hand the walk the outermost
// literal, whose own parent order IS modeled.  The inliner keeps its pessimism,
// which test-inline-conflict-parents pins as the coverage for that arm; moving a
// whole inlined body is a larger move than hoisting one pure read, and widening
// it is a separate question from this one.
func structCompCrossesImpurity(b *Binop) bool {
	impure := func(q Expression) bool { return !indexIsSimpleMath(q) }
	from := Node(b)
	for {
		var siblings []Expression
		switch p := from.Parent().(type) {
		case *Vector:
			siblings = []Expression{p.X, p.Y, p.Z}
		case *Quaternion:
			siblings = []Expression{p.X, p.Y, p.Z, p.S}
		default:
			return conflictsBeforePosition(from, impure)
		}
		for _, q := range siblings {
			if q != nil && Node(q) != from && impure(q) {
				return true
			}
		}
		from = from.Parent()
	}
}

// structCompIndexMoves reports whether hoisting the field READ at b out to the
// front of its statement would move a side effect in the ARRAY INDEX ahead of
// work that SL evaluates first.
//
// This is the mirror of structCompCrossesImpurity, and the one question the
// singleton spelling never has to ask.  `s.V` is pure, so the only hazard there
// is something impure standing BEFORE it.  `arr[i++].V` is not pure: hoisting
// it is what makes the i++ run first, and an operand SL would have evaluated
// earlier then sees the bumped i.  The temp evaluates the index exactly ONCE
// either way -- that part was never in doubt -- so the question here is only
// about order, and only for an index that is not syntactically pure.
//
// The test is "is anything at all evaluated before this position", deliberately
// coarser than structCompCrossesImpurity's "anything IMPURE": a pure sibling is
// exactly what an impure index disturbs, so purity does not excuse it here.
// conflictsBeforePosition supplies SL's orders -- call arguments left to right,
// binary operands right to left -- so `(string)i + (string)arr[i++].V.x`, whose
// right operand SL runs first, is accepted, and the same expression with the
// operands swapped is refused.
func structCompIndexMoves(b *Binop, ref *StructFieldRef) bool {
	if ref.Index == nil || indexIsSimpleMath(ref.Index) {
		return false
	}
	return conflictsBeforePosition(b, func(Expression) bool { return true })
}

// refuseStructArrayCompIndex reports the one refusal the ARRAY spelling of a
// struct field component adds to the singleton's: an index that may have a side
// effect, where the lowering cannot both keep it to one evaluation and leave it
// where the author put it.  Two callers reach it -- a READ whose hoist would
// carry the index past something evaluated before it, and a WRITE whose index
// hoistStructArrayIndices could not capture -- and the remedy is the same one
// for both, which is why it is one report: name the index and say to make it a
// local.  Always returns false, so a caller can `return` it.
func refuseStructArrayCompIndex(ref *StructFieldRef, comp *LValue) bool {
	comp.yy.Errorf(E3028,
		"%v.%s: the array index `%v` may have a side effect, and lowering a component of a struct field needs the index evaluated exactly once, ahead of the rest of the statement; assign `%v` to a local integer first and index with that",
		ref, comp.Name, ref.Index, ref.Index)
	return false
}

// structWriteOp reports whether n is WRITTEN THROUGH by its parent, and returns
// the node that does the writing.  Three shapes qualify: the left operand of an
// assignment or a compound assignment, and the operand of a ++ or --.
//
// The ++ and -- forms are here because leaving them out is not "unsupported",
// it is silent: `s.V.x++` took the plain read path, incremented the temp and
// dropped it on the floor -- valid-looking eLSL that compiled to a no-op, and
// C23's one hole.  Asking the question in ONE place is what keeps the two
// callers -- hoistStructArrayIndices, which must capture an index the
// write-back is about to clone, and expandOneStructFieldComponent, which must
// take the read-modify-write path -- from disagreeing about which shapes write.
func structWriteOp(n Node) (Node, bool) {
	switch p := n.Parent().(type) {
	case *Binop:
		if Node(p.Left) == n && (p.Op == '=' || assignment[p.Op]) {
			return p, true
		}
	case *Prefix:
		if Node(p.Right) == n && (p.Op == INC_OP || p.Op == DEC_OP) {
			return p, true
		}
	case *Postfix:
		if Node(p.Left) == n && (p.Op == INC_OP || p.Op == DEC_OP) {
			return p, true
		}
	}
	return nil, false
}

// structWritesThrough is structWriteOp's question without the answer, for the
// caller that only needs to know whether the index is about to be duplicated.
func structWritesThrough(n Node) bool {
	_, ok := structWriteOp(n)
	return ok
}

// structIncDecOperand is structWriteOp read from the other end: given the ++ or
// -- itself, it answers with the operator token and the struct field being
// written.  Anything else -- a `!`, a `~`, a unary minus, an operand that is not
// a field reference -- is not this lowering's business and answers false.
func structIncDecOperand(n Node) (KeyWord, *StructFieldRef, bool) {
	var op KeyWord
	var operand Expression
	switch t := n.(type) {
	case *Prefix:
		op, operand = t.Op, t.Right
	case *Postfix:
		op, operand = t.Op, t.Left
	default:
		return 0, nil, false
	}
	if op != INC_OP && op != DEC_OP {
		return 0, nil, false
	}
	ref, ok := operand.(*StructFieldRef)
	if !ok {
		return 0, nil, false
	}
	return op, ref, true
}

// lowerStructIncDec rewrites `s.N++` -- a ++ or -- applied to a WHOLE struct
// field, in either position, on either spelling -- into the compound assignment
// the field's list representation requires:
//
//	s.N++;      ->  s.N += 1;   ->  s = llListReplaceList(s, [llList2Integer(s, 0) + 1], 0, 0);
//
// The rewrite is deliberately into eLSL rather than straight into the lowered
// form: expandStructCompoundAssign and lowerStructWrite already know how to turn
// `s.N += 1` into the read-modify-write, index arithmetic and all, and the
// pass's loop runs them on the next iteration.  It is also exactly the
// workaround the author would otherwise write by hand.
//
// This is a whole-field write, so unlike rewriteStructCompWrite it needs no
// temp and no second statement: the result is one expression, which is why a
// `for` post clause is served here and refused there.  What it cannot serve is a
// position that uses the ++'s VALUE, because the expression it becomes has the
// value of the whole list (E3031).
//
// Only integer and float are rewritten.  Every other type SL refuses to ++ at
// all -- string, key, vector, rotation and list all answer "ERROR : Type
// mismatch", measured 2026-08-04 -- and the message an author wants for those is
// checkUnaryOperand's, which needs the lowered read to have a type to name.  So
// they decline here and are lowered normally, and E3025 reports them.  Declining
// is also the answer for a struct type or field name that does not exist, which
// lowerStructRead reports (E4016 / E4017).
func (s *Script) lowerStructIncDec(n Node, op KeyWord, ref *StructFieldRef) bool {
	st := s.Structs[ref.StructName]
	if st == nil {
		return false
	}
	ftype := KeyWord(0)
	for _, f := range st.Fields {
		if f.Name == ref.Field {
			ftype = f.Type
		}
	}
	if ftype != INTEGER && ftype != FLOAT {
		return false
	}
	if !incDecValueUnused(n) {
		yy := n.YYp()
		yy.Errorf(E3031,
			"%v: a struct field's %s cannot be used for its value, because the field is a list element and the %s lowers to `%v = %v %c 1`, whose value is the whole list; read %v into a local variable, use and %s that, and assign it back to %v",
			n, op, op, ref, ref, incDecSign(op), ref, incDecVerb(op), ref)
		return false
	}
	assignOp := KeyWord(ADD_ASSIGN)
	if op == DEC_OP {
		assignOp = KeyWord(SUB_ASSIGN)
	}
	yy := *n.YYp()
	Replace(n, &Binop{
		yy:    yy,
		Op:    assignOp,
		Left:  ref,
		Right: &IntConstant{yy: yy, Val: 1},
	})
	s.needsReparent = true
	return true
}

// incDecSign is the binary operator ++ and -- stand for, for a message that
// spells out the assignment the lowering performs.
func incDecSign(op KeyWord) rune {
	if op == DEC_OP {
		return '-'
	}
	return '+'
}

// incDecValueUnused reports whether the ++ or -- at n is evaluated for its
// effect alone, which is the only case lowerStructIncDec can serve: what it
// leaves behind is an assignment to the backing LIST, so any use of the value
// would see the list rather than the field.
//
// Three positions qualify.  A statement of its own is the obvious one; a `for`
// init clause and a `for` post clause are the two places LSL puts a bare
// expression whose value it then throws away.  A loop CONDITION is not among
// them -- its value is the loop's test -- and neither is any operand position.
//
// Both intervening nodes are stepped through.  A for clause holds an ExprList
// even when it holds one expression, which is the same step autoForClauseSlot
// takes to answer the same question about a void call; and `(s.N++);` is a
// statement whose value is discarded just as much as `s.N++;` is.
func incDecValueUnused(n Node) bool {
	for {
		switch p := n.Parent().(type) {
		case *AStatement:
			return true
		case *For:
			return Node(p.Expr1) == n || Node(p.Expr3) == n
		case *ExprList, *CompoundExpression:
			n = p
		default:
			return false
		}
	}
}

// rewriteStructCompWrite lowers `s.V.x = e` (and the compound and ++/-- forms)
// into the read-modify-write the field's list representation requires:
//
//	vector __v = s.V;
//	__v.x = e;
//	s.V = __v;
//
// The write-back is what makes this different from the read case, and it is why
// the write must be a statement of its own: the rewrite spans three statements,
// so a write that is an OPERAND -- `f(s.V.x = 1.0)`, `f(s.V.x++)` -- or a for
// clause, which holds an expression and not a statement, has nowhere to put
// them and is refused (E3027).
//
// A right-hand side that is not syntactically pure is captured FIRST, in a
// float temp of its own.  SL evaluates an assignment's right-hand side before
// the store, so an `e` that writes s must be able to see its own effect in the
// value written back; capturing `s.V` before running `e` would silently discard
// it.  The component slot is a float, so a float temp is exactly the coercion
// the assignment itself would perform.  A pure `e` needs none of this and gets
// the two-statement form, as does ++ / --, which has no right-hand side at all.
//
// The ARRAY spelling adds nothing here: hoistStructArrayIndices has already
// captured a side-effecting index into a temp, precisely because the ref is
// about to be cloned into the write-back, so ref.Index is a pure read by the
// time this runs.  The check below is the assertion of that, not a second
// hoist -- if it ever fires, the capture is what needs fixing.
func (s *Script) rewriteStructCompWrite(b *Binop, ref *StructFieldRef, ftype KeyWord, op Node) bool {
	comp := b.Right.(*LValue)
	as, ok := op.Parent().(*AStatement)
	if !ok {
		// Name the operator the author wrote; the two shapes reach this the
		// same way but "the assignment" is not what `f(s.V.x++)` has.
		what := "the assignment"
		if _, isAssign := op.(*Binop); !isAssign {
			what = "the ++ or --"
		}
		return refuseStructComp(ref, comp, true, "where "+what+" is not a statement of its own -- its value is used, or it is a for clause -- because the read-modify-write it lowers to needs three statements")
	}
	block, anchor := sliceEnclosingStmt(op)
	if block == nil || anchor != Statement(as) {
		return refuseStructComp(ref, comp, true, "here: there is no enclosing block to declare it in")
	}
	if ref.Index != nil && !indexIsSimpleMath(ref.Index) {
		// The index could not be captured (no block, or not an integer, so
		// hoistStructArrayIndices left it for the lowering to report).  The
		// write-back would run it a second time; refuse instead.
		return refuseStructArrayCompIndex(ref, comp)
	}
	if w, isAssign := op.(*Binop); isAssign && !indexIsSimpleMath(w.Right) {
		rsrc := declareTempBefore(block, anchor, w.yy, FLOAT, w.Right)
		w.Right = &LValue{yy: w.yy, Type: FLOAT, Name: rsrc.Name, Source: rsrc}
	}
	if s.boundsCheckOn() {
		// The write-back checks this index; see structBoundsState.unchecked.
		s.lexer.structBounds.unchecked[ref] = true
	}
	src := declareTempBefore(block, anchor, b.yy, ftype, ref)
	tmp := func() *LValue {
		return &LValue{yy: b.yy, Type: ftype, Name: src.Name, Source: src}
	}
	b.Left = tmp()
	insertStmtAfter(block, anchor, &AStatement{yy: b.yy, Node: &Binop{
		yy:    b.yy,
		Op:    '=',
		Left:  ref.Clone().(*StructFieldRef),
		Right: tmp(),
	}})
	return true
}

// structCompRepeatsEval reports whether hoisting out to the enclosing statement
// would change how many times the hoisted expression runs.  A loop condition
// and a for-post clause run once per iteration; the statement they belong to
// runs once, so a temp declared in front of it is pinned at the entry value.
// (A BARE loop body is not one of these -- sliceEnclosingStmt gives it a block
// of its own, inside the loop, where the temp is re-evaluated correctly.)
func structCompRepeatsEval(n Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		p := cur.Parent()
		if p == nil {
			return false
		}
		switch t := p.(type) {
		case *While:
			if Node(t.Expr) == cur {
				return true
			}
		case *Do:
			if Node(t.Expr) == cur {
				return true
			}
		case *For:
			if Node(t.Expr2) == cur || Node(t.Expr3) == cur {
				return true
			}
		case *Block:
			return false
		}
	}
	return false
}

// refuseStructComp reports the one position-dependent refusal this lowering
// has, naming the remedy the author can apply where the compiler cannot: the
// hand-written temp.  A write needs the write-back spelled out too -- "assign
// it to a local" alone would silently drop the assignment -- so the remedy
// varies with `write` while the report stays at a single origin.  Always
// returns false, so a caller can `return` it.
func refuseStructComp(ref *StructFieldRef, comp *LValue, write bool, why string) bool {
	remedy := fmt.Sprintf("assign %v to a local variable first and use that variable's .%s",
		ref, comp.Name)
	if write {
		remedy = fmt.Sprintf("read %v into a local variable, set its .%s, and assign the local back to %v",
			ref, comp.Name, ref)
	}
	comp.yy.Errorf(E3027,
		"%v.%s: a component of a struct field needs a variable base, and one cannot be synthesized %s; %s",
		ref, comp.Name, why, remedy)
	return false
}

// lowerStructRead replaces a StructFieldRef read with an llList2X call.
func (s *Script) lowerStructRead(ref *StructFieldRef) bool {
	st := s.Structs[ref.StructName]
	if st == nil {
		if !s.reportedUnknownStruct(ref.StructName) {
			ref.yy.Errorf(E4016, "unknown struct type %q", ref.StructName)
		}
		return false
	}
	idx, ftype, ok := structFieldInfo(st, ref.Field, ref.yy, E4017)
	if !ok {
		return false
	}
	if ref.Index == nil && ref.Var != nil {
		// Verify singleton context.
		//
		// REACHED, and pinned -- test-struct-lowering-guards, "singleton
		// field syntax on a name the block redeclares as an array".  It
		// looks unbuildable, and C34 filed it as dark on that reading:
		// every site that BUILDS a nil-Index StructFieldRef does ask this
		// same structNodeInfo question and refuse an array first, in
		// grammar.y's `identifier PERIOD identifier` (E0017), in
		// ResolveFieldRefs (E2006) and in resolveNestedFieldRef (E2007).
		//
		// What those three answer is "is the name the PARSER saw an
		// array".  What makes this pass look up a DIFFERENT variable
		// under that name is a local array declared LATER in the same
		// block, shadowing the global singleton the parse resolved.
		// That is the pinned case, and it is now the only one.
		//
		// There used to be a second route.  $alias rewrote the name in an
		// LValue, a Variable and a VariableDecl without rewriting the
		// scope table they were registered in, so
		//
		//	$struct P one = { X: 1, Y: 2 };
		//	$struct P []many;
		//	$alias one = many;
		//	... one.X   ->  E4018: use var[i].X for array struct many
		//
		// arrived here with the tree saying `many` and the scope table
		// still saying `one`.  C36 closed it from both ends: that input is
		// now refused at the alias (E1055, two declarations would end up
		// named `many`), and ExpandAlias moves a renamed declaration's
		// scope entry with it, so the tree and yy.Lookup no longer
		// disagree for any alias that is accepted.
		//
		// It is the LOOKUP that has to be believed, not ref.StructName:
		// the field ref still carries the singleton's struct type, which
		// is why the offset arithmetic below would otherwise read element
		// zero of the array and say nothing.
		src := ref.yy.Lookup(ref.Var.Name)
		if src != nil {
			if _, isArray := structNodeInfo(src.Node); isArray {
				ref.yy.Errorf(E4018, "use var[i].%s for array struct %s", ref.Field, ref.Var.Name)
				return false
			}
		}
	}
	var params []Expression
	if ref.Index != nil && s.boundsCheckOn() && !s.lexer.structBounds.unchecked[ref] {
		// #pragma bounds-check: llList2X(__struct_get__(arr, k, N, ...), f).
		params = []Expression{
			s.boundsGetCall(ref.yy, ref.Var, ref.Index, len(st.Fields)),
			&IntConstant{yy: ref.yy, Val: int32(idx)},
		}
	} else {
		params = []Expression{ref.Var, structOffsetExpr(len(st.Fields), idx, ref.Index, ref.yy)}
	}
	call := &Call{
		yy:         ref.yy,
		Return:     ftype,
		Name:       llList2FuncName(ftype),
		Parameters: params,
	}
	Replace(ref, call)
	return true
}

// rhsMayMutateVar reports whether evaluating rhs can mutate target (either
// directly via an assignment / ++ / -- / slice write / struct field write on
// target, or indirectly via a user function call reachable from rhs that writes
// target when target is a global or unresolved).  Builtins (Function.Body ==
// nil) cannot mutate user variables, and user functions that never touch target
// need no temp.  When true, lowering `target.F = rhs` directly to
// `target = llListReplaceList(target, [rhs], off, off)` would read argument 0
// (`target`) before `rhs` runs and overwrite `rhs`'s mutations to sibling
// fields with the stale copy.
func rhsMayMutateVar(rhs Expression, target *LValue) bool {
	if rhs == nil || target == nil {
		return false
	}
	targetIsGlobal := target.Source == nil || isGlobalVar(target)
	targetName := target.Name
	writesTarget := func(e Expression) bool {
		switch lhs := e.(type) {
		case *LValue:
			return lhs.Name == targetName
		case *StructFieldRef:
			return lhs.Var != nil && lhs.Var.Name == targetName
		case *Binop:
			if lhs.Op == '.' {
				if lv, ok := lhs.Left.(*LValue); ok {
					return lv.Name == targetName
				}
			}
		}
		return false
	}
	visited := map[*Function]bool{}
	var nodeMutates func(root Node) bool
	nodeMutates = func(root Node) bool {
		mayMutate := false
		root.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if mayMutate {
				return false
			}
			switch t := n.(type) {
			case *Call:
				if targetIsGlobal {
					src := t.Source
					if src == nil {
						src = t.yy.Lookup(t.Name)
					}
					if src == nil {
						mayMutate = true
						return false
					}
					if fn, ok := src.Node.(*Function); ok && fn.Body != nil {
						if !visited[fn] {
							visited[fn] = true
							if nodeMutates(fn.Body) {
								mayMutate = true
								return false
							}
						}
					}
				}
			case *Binop:
				if assignment[t.Op] && writesTarget(t.Left) {
					mayMutate = true
					return false
				}
			case *Postfix:
				if writesTarget(t.Left) {
					mayMutate = true
					return false
				}
			case *Prefix:
				if (t.Op == INC_OP || t.Op == DEC_OP) && writesTarget(t.Right) {
					mayMutate = true
					return false
				}
			case *Slice:
				if t.Value != nil {
					if lv, ok := t.LHS.(*LValue); ok && lv.Name == targetName {
						mayMutate = true
						return false
					}
				}
			case *Range:
				if (t.Target != nil && t.Target.Name == targetName) ||
					(t.I != nil && t.I.Name == targetName) {
					mayMutate = true
					return false
				}
			case *StructFindBind:
				if (t.EntryTarget != nil && t.EntryTarget.Name == targetName) ||
					(t.IndexTarget != nil && t.IndexTarget.Name == targetName) {
					mayMutate = true
					return false
				}
			}
			return true
		})
		return mayMutate
	}
	return nodeMutates(rhs)
}

// structFieldAccepts reports whether v may be stored in, or searched for in,
// a field of type ftype: the rule is plain assignment's (allowedOps for `=`),
// so an integer goes into a float field and a string into a key field, and
// nothing else crosses types.  The lowerings wrap the value in a cast to the
// field's type, and an explicit cast converts anything, so without this check
// `s.f = "3.14"` and `$find(arr, id: "42")` compiled with no diagnostic where
// the same assignment to a plain variable is E2005 (CodeReview G5.13).  A
// value whose type is not known yet is left to the later checks.
func structFieldAccepts(ftype KeyWord, v Expression) bool {
	vt := v.GetType()
	if ftype == 0 || vt == 0 {
		return true
	}
	return allowedOps[[3]KeyWord{'=', ftype, vt}] != 0
}

// lowerStructWrite replaces `StructFieldRef = rhs` with
// `var = llListReplaceList(var, [rhs], offset, offset)`.
func (s *Script) lowerStructWrite(b *Binop, ref *StructFieldRef) bool {
	st := s.Structs[ref.StructName]
	if st == nil {
		if !s.reportedUnknownStruct(ref.StructName) {
			ref.yy.Errorf(E4019, "unknown struct type %q", ref.StructName)
		}
		return false
	}
	idx, ftype, ok := structFieldInfo(st, ref.Field, ref.yy, E4020)
	if !ok {
		return false
	}
	// A float field is a float32 slot, and a write to a slot is a STORE -- the
	// rule M6 established and the in-world table confirmed for every storage
	// class, list element included.  Without the cast the backing list holds an
	// INTEGER element in a field the author declared float, so the value's width
	// is decided by whoever reads it rather than by the declaration: llList2Float
	// converts and gets the right number, but llList2CSV, llList2String,
	// llDumpList2String and llGetListEntryType all see an integer, and a struct
	// IS a list variable in eLSL, so all four are reachable.
	//
	// The struct-LITERAL path already does this (lowerStructVarDecl casts each
	// initializer to its field's type), so before this the same field had one
	// width when written by `$struct S{A: 1}` and another when written by
	// `s.A = 1`.  Only FLOAT is coerced here: a `key` field is deliberately
	// stored as a plain string on this path and the global zero is chosen to
	// match it (see zeroStructFieldExpr), and changing that is a separate
	// decision with a separate in-world question behind it.
	//
	// That decision is made: a key field takes a key and a string field a
	// string, as a struct literal's does (buildStructList, same
	// inlineNeedsCast), so `p.Id = s` stores a key entry and `p.Name = k` a
	// string one.  The entry's type is what llListFindStrided compares, so
	// the unconverted store made `$find(arr, Id: k)` miss it (C114).  The
	// zero of a GLOBAL key field stays a plain string -- that is the global
	// initializer's own rule, not this path's.
	rhs := b.Right
	if !structFieldAccepts(ftype, rhs) {
		b.yy.Errorf(E4073, "%v field %s = %v: invalid type combination", ftype, ref.Field, rhs.GetType())
		return false
	}
	if ftype == FLOAT && rhs.GetType() != FLOAT || inlineNeedsCast(rhs.GetType(), ftype) {
		rhs = &Typecast{yy: b.yy, Type: ftype, Value: rhs}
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
	// LSL evaluates llListReplaceList's arguments left-to-right, so argument 0
	// (ref.Var) is snapshotted BEFORE argument 1 ([rhs]) runs.  If evaluating
	// rhs can mutate ref.Var (e.g. a call writing a sibling field of the same
	// global struct), hoisting rhs into a local temp before the assignment
	// runs rhs first so argument 0 reads the updated struct.
	if rhsMayMutateVar(rhs, ref.Var) && !structCompRepeatsEval(b) && laterCaseTest(b) == nil {
		if tmpType := rhs.GetType(); tmpType != 0 && tmpType != LIST {
			if block, anchor := sliceEnclosingStmt(b); block != nil {
				rsrc := declareTempBefore(block, anchor, b.yy, tmpType, rhs)
				rhs = &LValue{yy: b.yy, Type: tmpType, Name: rsrc.Name, Source: rsrc}
				s.needsReparent = true
			}
		}
	}
	if ref.Index != nil && s.boundsCheckOn() {
		// #pragma bounds-check: arr = __struct_set__(arr, [rhs], k, N, f, 1, ...).
		// The arguments run in the order the unchecked call's do -- the array,
		// then rhs, then the index -- and the index is a pure read by now.
		Replace(b, s.boundsSetAssign(b.yy, ref.Var,
			&List{yy: b.yy, Exprs: []Expression{rhs}}, ref.Index, len(st.Fields), idx, 1))
		return true
	}
	offset := structOffsetExpr(len(st.Fields), idx, ref.Index, b.yy)
	// One node per slot: the variable is both the assignment target and the
	// call's first argument, and the offset fills both index slots, so the
	// straightforward spelling would give one node two or three parents and a
	// single .parent field ("One node, one parent", OptimizerSafety.md).  The
	// copies are compile-time only -- the emitted text is unchanged, and the
	// double EVALUATION of a duplicated index is the separate question the
	// E4021 refusal above already settled.
	newNode := &Binop{
		yy:   b.yy,
		Op:   '=',
		Left: ref.Var,
		Right: &Call{
			yy:     b.yy,
			Return: LIST,
			Name:   "llListReplaceList",
			Parameters: []Expression{
				dupForSlot(ref.Var),
				&List{yy: b.yy, Exprs: []Expression{rhs}},
				offset,
				dupForSlot(offset),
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
	case AND_ASSIGN:
		baseOp = '&'
	case OR_ASSIGN:
		baseOp = '|'
	case XOR_ASSIGN:
		baseOp = '^'
	case LSHIFT_ASSIGN:
		baseOp = SHIFT_LEFT
	case RSHIFT_ASSIGN:
		baseOp = SHIFT_RIGHT
	default:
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
	read := ref.Clone().(*StructFieldRef)
	if s.boundsCheckOn() {
		// The write checks this index; see structBoundsState.unchecked.
		s.lexer.structBounds.unchecked[read] = true
	}
	rhs := &Binop{
		yy:    b.yy,
		Op:    baseOp,
		Left:  read,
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
	// #pragma bounds-check replaces a single-element access with a call to a
	// checking helper.  Replacing the node being walked is left until the walk
	// is over; a job reads sl.Value only then, so an inner access in the value
	// (`arr[i] = arr[j]`), visited and queued first, is already replaced.
	type boundsJob struct {
		sl *Slice
		lv *LValue
		N  int
	}
	var checked []boundsJob
	defer func() {
		for _, j := range checked {
			if j.sl.Value != nil {
				Replace(j.sl, s.boundsSetAssign(j.sl.yy, j.lv, j.sl.Value, j.sl.Start, j.N, 0, j.N))
			} else {
				Replace(j.sl, s.boundsGetCall(j.sl.yy, j.lv, j.sl.Start, j.N))
			}
		}
	}()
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
			if s.boundsCheckOn() {
				checked = append(checked, boundsJob{sl, lv, N})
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
		if isSingle && s.boundsCheckOn() {
			// Checked: the helper takes the index once.  A range read is not
			// checked; llList2List clamps it, and it cannot break the array.
			checked = append(checked, boundsJob{sl, lv, N})
			return true
		}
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

// structIdxScale returns expr * N, the flat-list offset of struct element expr
// in an array of N-field structs.
//
// N > 1 is the CALLER'S contract, and it is enforced rather than assumed: all
// four call sites are in scaleStructArraySlices, where N is `len(st.Fields)`,
// computed once and never reassigned, and both paths guard it -- the write path
// enters under `if N > 1`, the read path returns early under `if N <= 1`.  A
// stride-1 struct array needs no scaling at all (the element index IS the flat
// index), so those callers skip the call rather than passing 1 for this
// function to undo.  It used to open `if N == 1 { return expr }`; that was a
// second, unreachable copy of the decision the callers had already made.
func structIdxScale(expr Expression, N int, yy yySymType) Expression {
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
// being searched.  The helper is cached by pointer rather than looked up by
// name so a user function or global named __find_entry__ is never hijacked
// or collided with.
func (s *Script) ensureFindEntryHelper(yy yySymType, cached **Function) *Function {
	if *cached != nil {
		return *cached
	}

	lex := s.lexer
	root := yy.scope
	for root.parent != nil {
		root = root.parent
	}

	used := collectScriptNames(s)
	name := findEntryHelperName
	for i := 1; used[name] || root.Lookup(name) != nil; i++ {
		name = fmt.Sprintf("%s_%d", findEntryHelperName, i)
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
		Name:       name,
		Return:     LIST,
		Parameters: []*Variable{aVar, testVar, startVar, strideVar},
		Body:       body,
	}
	root.Add(&fyy, LIST, name, f)

	s.Globals.Globals = append(s.Globals.Globals, f)
	s.needsReparent = true
	*cached = f
	return f
}

// lowerStructFind replaces a $find(arr, Field: value) expression with a call
// to the shared __find_entry__ helper (see ensureFindEntryHelper).
func (s *Script) lowerStructFind(f *StructFind, cached **Function) bool {
	st := s.Structs[f.StructName]
	if st == nil {
		if !s.reportedUnknownStruct(f.StructName) {
			f.yy.Errorf(E4027, "unknown struct type %q", f.StructName)
		}
		return false
	}
	fieldIdx, fieldType, ok := structFieldInfo(st, f.Field, f.yy, E4028)
	if !ok {
		return false
	}
	if !structFieldAccepts(fieldType, f.Value) {
		f.yy.Errorf(E4074, "$find %v field %s: %v: invalid type combination", fieldType, f.Field, f.Value.GetType())
		return false
	}
	N := len(st.Fields)

	helper := s.ensureFindEntryHelper(f.yy, cached)

	call := &Call{
		yy:     f.yy,
		Return: LIST,
		Name:   helper.Name,
		Source: helper.Source,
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
				if structName, _ := structNodeInfo(src.Node); structName != "" && structName != b.Find.StructName {
					b.EntryTarget.YYp().Errorf(E4030, "$find entry target must be `$struct %s *` or `list`, got `$struct %s *`", b.Find.StructName, structName)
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
		if !s.reportedUnknownStruct(find.StructName) {
			find.yy.Errorf(E4031, "unknown struct type %q", find.StructName)
		}
		return false
	}
	fieldIdx, fieldType, ok := structFieldInfo(st, find.Field, find.yy, E4032)
	if !ok {
		return false
	}
	if !structFieldAccepts(fieldType, find.Value) {
		find.yy.Errorf(E4075, "$find %v field %s: %v: invalid type combination", fieldType, find.Field, find.Value.GetType())
		return false
	}
	N := len(st.Fields)

	// DARK, and deliberately kept.  sliceEnclosingStmt answers nil four
	// ways: it walks off the top of the tree, it meets a container whose
	// child on the path is not a Statement, it cannot Replace a bare
	// loop/if body with a Block, or it meets a StatementList that is not a
	// $switch case body.  A StructFindBind can produce none of them.  It is
	// a Statement, so the second is out on the path's first step; the only
	// statement containers that are not Blocks are the Body and Else slots
	// of If/For/While/Do, which the parser has already braced (blockBody)
	// and which sliceBareBody wraps anyway, and a $switch case's
	// StatementList, which the helper now wraps in a Block of its own
	// rather than walking past.  At global scope the production does not
	// parse.
	//
	// That last one used to be walked past, and it is why C35 was a
	// miscompile rather than a diagnostic: the helper answered with a block
	// OUTSIDE the switch, so the temp declared below ran whether or not the
	// case matched, and a $find hoisted out of a case searched the array as
	// it stood BEFORE the case's own appends.  The fix wraps instead of
	// refusing, which keeps this branch dark on purpose: refusing would
	// turn every hoisting $switch case -- including one that MATCHES -- into
	// an error for a script that has a well-defined meaning.
	//
	// Measured, not assumed: zero hits with a probe at this line across the
	// test suite, 415 corpus scripts in six modes, and a battery of twelve
	// hand-written shapes (braceless if / else / while / do / for, an
	// else-if chain, a $switch case both braced and bare, $default, $init,
	// $inline, and an if nested in a bare for body).  The probe fires when
	// the test below is inverted, so it is instrumentation that can speak.
	//
	// It stays because it is not optional.  block is dereferenced just
	// below (declareIndexTemp), so deleting the test is a nil dereference,
	// and returning false silently would leave an un-lowered StructFindBind
	// in the emitted script -- unlike a fold, declining here is not safe.
	//
	// What would make it live: a new statement container that holds a
	// Statement outside a Block without being one sliceEnclosingStmt knows,
	// or this pass moving after CollectInits, whose Function.Inits is a
	// StatementList hanging off a Function rather than off a Case.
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
