package script

import (
	"fmt"
	"strings"
)

// ExpandStencils lowers $stencil declarations and instantiations
// (Documentation/Stencil-Design.md).  A stencil is a named, parameterized
// bundle of top-level declarations whose per-instance symbols carry a
// leading-dot marker (".Chan"); an instantiation `newDialog(Magic);` stamps
// one deep clone of the body in which every marked symbol becomes the flat
// global identifier "Magic.Chan" and every const formal reference is
// replaced by its bound constant.  The stamped clone is spliced into the
// globals at the instantiation point and flows through every later lowering
// and check exactly as if it had been written by hand; the declaration node
// itself is removed and is never emitted.
//
// Ordering is strict (v1): a stencil must be declared before it is
// instantiated, and an instantiation must precede any use of its members.
// This pass runs first in Translate, so no other pass ever sees a Stencil
// or StencilInstantiation node.
func (s *Script) ExpandStencils() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.Globals == nil {
		return
	}

	stencils := map[string]*Stencil{}
	bad := map[string]bool{}       // stencils whose definition check failed
	instances := map[string]bool{} // successfully stamped instance names
	changed := false
	var out []Node
	for _, g := range s.Globals.Globals {
		switch t := g.(type) {
		case *Stencil:
			// The parser's addIdentifier already rejected duplicate
			// stencil names; last one wins here without further noise.
			if !checkStencil(t) {
				bad[t.Name] = true
			}
			stencils[t.Name] = t
			changed = true // declarations are dropped from the output
		case *StencilInstantiation:
			changed = true
			st, ok := stencils[t.Stencil]
			if !ok {
				t.yy.Errorf(E4042, "%s is not a stencil declared above this instantiation", t.Stencil)
				break
			}
			if bad[t.Stencil] {
				break // definition errors already reported
			}
			if stamped := s.stampStencil(st, t); stamped != nil {
				out = append(out, stamped...)
				instances[t.Name] = true
			}
		default:
			out = append(out, g)
		}
	}
	if changed {
		s.Globals.Globals = out
		s.needsReparent = true
		s.reparentIfNeeded()
	}
	s.Instances = instances
}

// CheckInstanceUses enforces the instance-name reservation and member-call
// rules that need the full instance set: an instance name is reserved at
// EVERY scope (the instantiation-time Lookup only sees globals, so a local
// `integer Magic;` or a label `@Magic` must be caught here), a bare instance
// name is not an expression, and a dotted call must name a stamped member
// function.
//
// Runs after ResolveFieldRefs: until then a pending member reference
// (Magic.Chan) is still a deferred Binop holding a bare `Magic` LValue,
// which this pass would misreport.  After resolution any surviving bare
// instance LValue is a genuine misuse.
func (s *Script) CheckInstanceUses() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	instances := s.Instances
	if len(instances) == 0 {
		return
	}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *VariableDecl:
			if instances[t.Name] {
				t.yy.Errorf(E1026, "%s is a stencil instance; it cannot be redeclared", t.Name)
			}
		case *Variable:
			if instances[t.Name] {
				t.yy.Errorf(E1027, "%s is a stencil instance; it cannot be redeclared", t.Name)
			}
		case *Const:
			// A local $const used to shadow the instance name silently
			// (CodeReview G5.20.1); a global one is refused at the
			// instantiation (E1036).
			if instances[t.Name] {
				t.yy.Errorf(E1060, "%s is a stencil instance; it cannot be redeclared", t.Name)
			}
		case *Label:
			if instances[t.Name] {
				t.yy.Errorf(E1028, "%s is a stencil instance; it cannot be a label", t.Name)
			}
		case *LValue:
			if instances[t.Name] {
				t.yy.Errorf(E1029, "%s is a stencil instance, not a variable", t.Name)
			}
		case *Call:
			if instances[t.Name] {
				t.yy.Errorf(E1030, "%s is a stencil instance, not a function", t.Name)
				return true
			}
			if i := strings.IndexByte(t.Name, '.'); i > 0 && instances[t.Name[:i]] {
				src := t.yy.Lookup(t.Name)
				if src == nil {
					t.yy.Errorf(E1031, "%s has no member %s", t.Name[:i], t.Name[i:])
				} else if _, ok := src.Node.(*Function); !ok {
					t.yy.Errorf(E1032, "%s is not a function", t.Name)
				}
			}
		}
		return true
	})
}

// stencilMemberSets returns the names declared by the stencil: the const
// formals and the top-level body members (both in ".Name" marker form).
func stencilMemberSets(st *Stencil) (formals, members map[string]bool) {
	formals = map[string]bool{}
	members = map[string]bool{}
	for _, f := range st.Formals {
		formals[f.Name] = true
	}
	for _, g := range st.Body.Globals {
		switch t := g.(type) {
		case *VariableDecl:
			members[t.Name] = true
		case *Function:
			members[t.Name] = true
		case *Const:
			members[t.Name] = true
		}
	}
	return formals, members
}

// checkStencil validates a stencil definition once, independent of any
// instantiation, and reports every problem at the stencil's own source
// lines.  Returns false when the definition is unusable.
func checkStencil(st *Stencil) (ok bool) {
	ok = true
	bad := func(yy *yySymType, code int, format string, args ...interface{}) {
		yy.Errorf(-code, format, args...)
		ok = false
	}

	formals, members := stencilMemberSets(st)
	for _, f := range st.Formals {
		if members[f.Name] {
			bad(&f.yy, E1033, "stencil member %s redeclares the formal of the same name", f.Name)
		}
		if f.Default != nil {
			if b := stencilBadBinop(f.Default); b != nil {
				bad(&b.yy, E4078, "%v %v %v: invalid type combination in the default for stencil formal %s", b.Left.GetType(), b.Op, b.Right.GetType(), f.Name)
			} else if v := stencilConstValue(f.Default, f.Type); v == nil {
				if src, isCast := illegalKeyCast(f.Default); isCast {
					bad(&f.yy, E4067, "default for stencil formal %s casts %v to key; LSL casts to key only from string", f.Name, src)
				} else if why := stencilFloatFault(f.Default); why != "" {
					bad(&f.yy, E4070, "default for stencil formal %s faults at runtime in SL: %s", f.Name, why)
				} else {
					bad(&f.yy, E4043, "default for stencil formal %s must be a compile-time constant", f.Name)
				}
			} else if stencilCoerce(v, f, &f.yy, E4077, "default") == nil {
				// The type check used to wait for an instantiation that used
				// the default (E4060), so a mistyped default compiled cleanly
				// whenever every instantiation passed an argument or there
				// was none (CodeReview G5.20.2).
				ok = false
			}
		}
	}

	// Only per-instance members may be declared at the top level of the
	// body (v1: unmarked declarations are reserved for a possible future
	// "shared" meaning; everything else is rejected outright).
	for _, g := range st.Body.Globals {
		switch t := g.(type) {
		case *VariableDecl:
			if !strings.HasPrefix(t.Name, ".") {
				bad(&t.yy, E4044, "unmarked declaration %s in a stencil body (members are declared as .%s)", t.Name, t.Name)
			}
		case *Function:
			if !strings.HasPrefix(t.Name, ".") {
				bad(&t.yy, E4045, "unmarked function %s in a stencil body (members are declared as .%s)", t.Name, t.Name)
			}
		case *Const:
			if !strings.HasPrefix(t.Name, ".") {
				bad(&t.yy, E4046, "unmarked $const %s in a stencil body (members are declared as .%s)", t.Name, t.Name)
			}
		case *Comment:
		case *Stencil:
			bad(&t.yy, E4047, "a stencil may not declare another stencil")
		case *StencilInstantiation:
			bad(&t.yy, E4048, "a stencil may not instantiate a stencil")
		default:
			// U17's survey counted ten user-facing "%T" diagnostics and did
			// not include this one; it is an eleventh, of exactly the same
			// shape.  "*script.Init" was defended as naming "the construct
			// the author wrote" -- which is the right goal and the wrong
			// spelling: the author wrote "$init", not "*script.Init".
			bad(g.YYp(), E4049, "%s is not allowed in a stencil body", userKind(g))
		}
	}

	// Marked names are only meaningful for top-level members: reject
	// marked locals, parameters, and labels, reject writes to (const)
	// formals, and require every marked reference to name a declared
	// member or formal.
	topLevel := map[*VariableDecl]bool{}
	for _, g := range st.Body.Globals {
		if d, ok := g.(*VariableDecl); ok {
			topLevel[d] = true
		}
	}
	st.Body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Variable:
			if strings.HasPrefix(t.Name, ".") {
				bad(&t.yy, E4050, "a function parameter cannot be a stencil member: %s", t.Name)
			}
		case *VariableDecl:
			// Ask whether THIS declaration is a top-level member, not whether
			// its name is one: a local named like an existing member (`.x`
			// inside a member function beside a top-level `.x`) passed the
			// name test and was stamped as a disconnected local while `.x`
			// went on reading the member (CodeReview G5.18).
			if strings.HasPrefix(t.Name, ".") && !topLevel[t] {
				bad(&t.yy, E4051, "a local variable cannot be a stencil member: %s", t.Name)
			}
		case *Label:
			if strings.HasPrefix(t.Name, ".") {
				bad(&t.yy, E4052, "a label cannot be a stencil member: %s", t.Name)
			}
		case *Jump:
			if strings.HasPrefix(t.Name, ".") {
				bad(&t.yy, E4053, "a jump target cannot be a stencil member: %s", t.Name)
			}
		case *LValue:
			if strings.HasPrefix(t.Name, ".") && !members[t.Name] && !formals[t.Name] {
				bad(&t.yy, E1034, "stencil %s has no member %s", st.Name, t.Name)
			}
		case *Call:
			if strings.HasPrefix(t.Name, ".") && !members[t.Name] {
				bad(&t.yy, E1035, "stencil %s has no member %s", st.Name, t.Name)
			}
		case *Binop:
			if assignment[t.Op] {
				if lv, ok := unwrapExpr(t.Left).(*LValue); ok && formals[lv.Name] {
					bad(&lv.yy, E4054, "cannot assign to stencil formal %s (formals are constants)", lv.Name)
				}
			}
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				if lv, ok := unwrapExpr(t.Right).(*LValue); ok && formals[lv.Name] {
					bad(&lv.yy, E4055, "cannot assign to stencil formal %s (formals are constants)", lv.Name)
				}
			}
		case *Postfix:
			if lv, ok := unwrapExpr(t.Left).(*LValue); ok && formals[lv.Name] {
				bad(&lv.yy, E4056, "cannot assign to stencil formal %s (formals are constants)", lv.Name)
			}
		}
		return true
	})
	return ok
}

// stencilBadBinop returns the first operator in a stencil default or argument
// that LSL has no operation for, by the rule BasicChecks applies (allowedOps,
// less the two eLSL extensions it lowers rather than refuses).  ExpandStencils
// evaluates these expressions long before BasicChecks runs, and the evaluator
// is not a type checker: `1.0 + <1, 2, 3>` used to fold to a vector
// (CodeReview G2.16), and now that it declines, the author should hear what is
// wrong rather than "must be a compile-time constant".  An operand whose type
// is not known yet is not judged.
func stencilBadBinop(e Expression) *Binop {
	var bad *Binop
	e.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		b, ok := n.(*Binop)
		if bad != nil || !ok || b.Left == nil || b.Right == nil || b.Op == '.' || assignment[b.Op] {
			return true
		}
		lt, rt := b.Left.GetType(), b.Right.GetType()
		if lt == 0 || rt == 0 || allowedOps[[3]KeyWord{b.Op, lt, rt}] != 0 {
			return true
		}
		if stringConcatExtension(b) != nil || boolBinopExtension(b) != nil {
			return true
		}
		bad = b
		return true
	})
	return bad
}

// stencilConstValue evaluates e to the constant a formal of type typ is
// bound to, or nil.
func stencilConstValue(e Expression, typ KeyWord) Expression {
	if c := constEval(e); c != nil {
		return c
	}
	// No isConstant fallback: constEval's own first line is `if isConstant(e)
	// { return e }`, so a third branch asking the same question is dead.  The
	// two steps above are the whole rule -- fold it, else materialize it at
	// the slot.
	return stencilSlotFold(e, typ)
}

// stencilSlotFold materializes a constant that constEval declines to fold,
// using the formal's DECLARED type (C55).
//
// A $const accepts any constant expression and keeps it in source form, since
// a $const is not a slot and folding one at a non-float32-exact value would
// narrow where SL does not (isConstExpr).  A stencil formal is the other case:
// it is a declared slot, and its value is SUBSTITUTED into the body, where a
// member read of a component -- `.base.z` -- must find a literal vector to fold
// against (resolveConstFieldRef; the base of a component access cannot be an
// expression).  So a formal has to be bound to a literal, and its declared type
// says which narrowing produces one: a float formal and every component of a
// vector, rotation or list formal is a float32 store, which is exactly where SL
// itself narrows (D46), so foldFloatBoundary yields the value the runtime would
// hold there.  stencilCoerce already treats a float formal as that slot.
//
// Returns nil when the constant has no literal spelling in the formal's type --
// `(vector)"<1,2,3>"`, whose string parse is a runtime conversion -- and the
// caller reports it.
//
// It is RECURSIVE through stencilNarrowSlots, so a vector nested in a list
// formal is materialized as a vector rather than handed to foldContainer
// unnarrowed, which used to decline the whole container -- a colour palette,
// `list .cols = [<210.0/255.0, 180.0/255.0, 140.0/255.0>]`, being the shape
// that did not work (C73).
func stencilSlotFold(e Expression, typ KeyWord) Expression {
	// A $const argument is a NAME here since P1/U3 -- the parser used to
	// substitute the value as it parsed -- and what has to be materialized is
	// the value.  constEval, which the caller tried first, cannot do this job:
	// it declines exactly the values this fold exists for (a component with no
	// float32 literal), so a const bound to a container formal was refused
	// outright without this.  Also reached from stencilNarrowSlots, so a const
	// reference nested one level inside an unfolded container arrives here too.
	e = constDeref(e)
	switch typ {
	case FLOAT:
		if fc := foldFloatBoundary(e); fc != nil {
			return fc
		}
	case VECTOR:
		if v, ok := unwrapExpr(e).(*Vector); ok {
			return foldContainer(v.yy, stencilNarrowSlots([]Expression{v.X, v.Y, v.Z}, FLOAT), VECTOR)
		}
	case QUATERNION:
		if q, ok := unwrapExpr(e).(*Quaternion); ok {
			return foldContainer(q.yy, stencilNarrowSlots([]Expression{q.X, q.Y, q.Z, q.S}, FLOAT), QUATERNION)
		}
	case LIST:
		if l, ok := unwrapExpr(e).(*List); ok {
			return stencilFoldList(l.yy, stencilNarrowSlots(l.Exprs, 0))
		}
	case LLKEY:
		// There is nothing to materialize -- a key has no components, so the
		// cast substitutes as written -- only the two tests stencilKeyCast
		// makes.
		if tc := stencilKeyCast(e); tc != nil {
			return tc
		}
	}
	return nil
}

// stencilKeyCast returns e as the `(key)` cast a formal may be bound to, or
// nil.
//
// constTypecast deliberately leaves `(key)"..."` unfolded: a bare string would
// drop the key tag that type-strict list ops rely on.  So the cast itself is
// the bound value, and there are two tests to make: the operand is constant,
// AND the cast is one LSL has (keyCastLegal).  isConstExpr answers the first
// question only, and a cast that does not exist is not made acceptable by
// having a constant operand: `(key)1` used to be accepted here and was then
// emitted verbatim into every stamp, where SL's own compiler rejects it (C74).
func stencilKeyCast(e Expression) *Typecast {
	if tc, ok := unwrapExpr(e).(*Typecast); ok && tc.Type == LLKEY &&
		keyCastLegal(tc) && isConstExpr(tc) {
		return tc
	}
	return nil
}

// stencilFoldList rebuilds the value of a LIST formal from elements each
// already materialized at its own slot, or returns nil for an element that has
// no such value.
//
// It is foldContainer's list case with one element rule widened: a legal
// `(key)"..."` cast stands as itself, which foldContainer cannot allow because
// its gate is `isConstant` and `isConstant` declines every *Typecast (the arm
// is commented out in types_util.go).  That predicate is consulted by every
// pass in the compiler and widening it to admit casts is a far larger change
// than this one question needs -- so the stencil path carries its own element
// rule and leaves isConstant alone (C77).
//
// Widening it here is safe in the one way that matters: the AST this produces
// already exists.  `$const L = [(key)"...", 1];` is accepted today and
// ExpandConst substitutes that same List-holding-a-Typecast at every use of L,
// so no pass downstream meets a shape it does not already meet.  What the
// stencil adds is that the value is materialized into every instantiation --
// which is exactly why the cast has to be checked (keyCastLegal) rather than
// merely constant, and why the check is the same one the top-level key arm
// makes.  The two ends of that arm disagreed before this: `d(M, (key)"...")`
// bound and `d(M, [(key)"...", 1])` did not.
//
// Every other element rule is unchanged and still comes from isConstant, which
// is why a list cannot hold a list and why `[(vector)"<1,2,3>"]` is still
// refused.
func stencilFoldList(yy yySymType, elems []Expression) Expression {
	folded := make([]Expression, len(elems))
	for i, e := range elems {
		v := constEval(e)
		if v == nil {
			// constEval folds no cast to key at all (constTypecast has no
			// LLKEY target arm), so a key element reaches here unfolded and
			// stencilListElem is what decides it.
			v = e
		}
		if !stencilListElem(v) {
			return nil
		}
		if tc := stencilKeyCast(v); tc != nil {
			// The cast is the argument's OWN node, not a fold of it, and
			// reparent below would claim a node that may still be a $const's
			// value shared with every other use of that const (C73).
			v = cloneExpr(tc)
		}
		folded[i] = v
	}
	n := &List{yy: yy, Exprs: folded}
	reparent(n)
	return n
}

// stencilListElem reports whether v may stand as an element of a list formal's
// value: isConstant's rules, plus a legal constant cast to key.
func stencilListElem(v Expression) bool {
	if v == nil || v.GetType() == LIST {
		return false // isConstant's rule, and LSL's: a list holds no list
	}
	return isConstant(v) || stencilKeyCast(v) != nil
}

// keyCastLegal reports whether LSL has the cast to key that tc performs.
//
// LSL casts to key from string, and from key itself; from nothing else.  That
// was established locally rather than assumed: LOCAL/type-matrix/slcheck, which
// wraps the SL front end (lslcomp), accepts `(key)a` for a string and a key
// operand and rejects it for integer, float, vector, rotation and list.
//
// elslc has no cast-legality check of its own anywhere, so a hand-written
// `(key)1` in ordinary code still passes through untouched; that gap is wider
// than stencils and is not fixed here.  A stencil formal is the one place worth
// closing on its own, because the value is materialized into every
// instantiation, so one bad cast is emitted N times.
func keyCastLegal(tc *Typecast) bool {
	if tc.Value == nil {
		return false // no operand to cast; constTypecast guards the same way
	}
	switch tc.Value.GetType() {
	case STRING, LLKEY:
		return true
	}
	return false
}

// stencilFloatFault returns the runtime math error that is the only thing
// standing between e and a bound value, or "" when the refusal is about
// something else.
//
// Both refusals arrive at the caller as one nil from stencilConstValue, and
// "must be a compile-time constant" is FALSE of `1.0 / 0.0`: it is a constant,
// and it is a fault -- SL raises a Math Error when the division runs, which is
// why the value is refused and why it must stay refused (Round 133).  A $const
// of the same text reports "divide by 0" (E9101) and that is the honest answer
// here too (C77).
//
// isConstExpr gates it because that is the $const rule Stencil-Design.md 3.3
// promises a formal obeys: when it holds, the argument IS constant as a whole
// and the fault inside it is the entire story.  When it does not -- `<1.0/0.0,
// x, 0>` -- the argument is genuinely non-constant as well, and leading with
// the division would send the author past the variable that is the real
// problem.
//
// The walk is what finds a fault below the top level: a formal is refused for a
// component or element that faults just as much as for a scalar that does, and
// `<1.0/0.0, 0.0, 0.0>` gets the same misleading message today.
func stencilFloatFault(e Expression) string {
	if e == nil || !isConstExpr(e) {
		return ""
	}
	why := ""
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		// The first fault wins and the rest of the walk is a formality:
		// returning false only prunes THIS node's children, and the walk
		// carries on with its siblings, so without the guard a clean sibling
		// visited afterwards would erase the answer.
		if why != "" {
			return false
		}
		if x, ok := n.(Expression); ok {
			why = constFloatFault(x)
		}
		return why == ""
	})
	return why
}

// illegalKeyCast returns the type a cast to key converts FROM, when e contains
// a cast to key that LSL cannot perform.  It exists so that the refusal reads
// as what it is: "must be a compile-time constant" is false of `(key)1`, which
// is perfectly constant and merely not a cast, and it sends the author looking
// for the wrong mistake.
//
// It looks below the top level for the same reason stencilFloatFault does, and
// C77's list end is why it now has to: `[(key)"..."]` binds, so `[(key)1]` is
// the neighbouring mistake, and answering it with "not a compile-time constant"
// repeats exactly the complaint this function was added to fix.  The first bad
// cast wins; there is nothing to choose between two of them.
func illegalKeyCast(e Expression) (KeyWord, bool) {
	if e == nil {
		return 0, false
	}
	var from KeyWord
	found := false
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false // a pruned node's SIBLINGS are still visited
		}
		x, ok := n.(Expression)
		if !ok {
			return true
		}
		tc, ok := unwrapExpr(x).(*Typecast)
		if !ok || tc.Type != LLKEY || tc.Value == nil || keyCastLegal(tc) {
			return true
		}
		from, found = tc.Value.GetType(), true
		return false
	})
	return from, found
}

// stencilNarrowSlots materializes each element of a container formal at the
// slot that element is, and leaves the rest for foldContainer's constEval.
//
// slot is the declared type shared by every element -- FLOAT for a vector or
// rotation component, which is a float32 store -- or 0 for a list, whose
// elements each carry their own type and are dispatched on it.  Elements go
// back through stencilSlotFold rather than straight to foldFloatBoundary, and
// that is the whole of the recursion: a *Vector element of a list re-enters
// the VECTOR arm and comes back a literal, where before it reached
// foldContainer's constEval unnarrowed and killed the container (C73).
// Rewrite's *Vector/*Quaternion/*List arms get the same recursion for free
// from the Walk they sit in; this is a flat loop, so it recurses itself.
//
// Depth is bounded by the value's own nesting, and a list may not contain a
// list (isConstant), so the recursion is two levels in practice.
//
// The originals are not touched: an argument may be a $const's own value node,
// shared with every other use of that const.  An element that needs no
// narrowing is COPIED rather than passed through, because foldContainer
// reparents everything it is handed, and a shared node must not end up with a
// Parent pointing at a container that is not in the AST.  cloneExpr copies
// constants and returns anything else unchanged, which is exactly the set that
// reaches reparent as a leaf.
func stencilNarrowSlots(elems []Expression, slot KeyWord) []Expression {
	out := make([]Expression, len(elems))
	for i, e := range elems {
		typ := slot
		if typ == 0 {
			typ = e.GetType()
		}
		if v := stencilSlotFold(e, typ); v != nil {
			out[i] = v
			continue
		}
		out[i] = cloneExpr(e)
	}
	return out
}

// stencilCoerce adapts a constant argument to the formal's declared type:
// an integer constant is promoted for a float formal and a string constant
// is accepted for a key formal; anything else must match exactly.
func stencilCoerce(v Expression, f *StencilFormal, yy *yySymType, code int, what string) Expression {
	t := v.GetType()
	if t == f.Type {
		return v
	}
	switch f.Type {
	case FLOAT:
		// A float formal is a float32 slot: an instantiation folds it away, so
		// what it folds to must be what a float would hold (floatSlotConst).
		if ic, ok := v.(*IntConstant); ok {
			return floatSlotConst(ic)
		}
	case LLKEY:
		if sc, ok := v.(*StringConstant); ok {
			return sc
		}
	}
	yy.Errorf(-code, "stencil formal %s is %v; the %s is %v", f.Name, f.Type, what, t)
	return nil
}

// scopeInStencil reports whether sc or an ancestor is a $stencil
// declaration's scope -- i.e. sc belongs to the (unstamped) stencil body.
func scopeInStencil(sc *Scope) bool {
	for ; sc != nil; sc = sc.parent {
		if sc.stencil {
			return true
		}
	}
	return false
}

// stencilInstance returns the $stencil instantiation whose stamp sc belongs
// to, or nil when sc is not inside one.  Nil-receiver safe: a yySymType built
// by hand (several tests, and a few synthesised nodes) carries no scope.
func (sc *Scope) stencilInstance() *StencilInstantiation {
	for ; sc != nil; sc = sc.parent {
		if sc.instance != nil {
			return sc.instance
		}
	}
	return nil
}

// stencilNoted attaches the instance attribution to msg's FIRST line.
//
// `st(A); st(B);` clones the body twice and each clone carries whatever fault
// the body has, so two nodes really are wrong and two reports are honest --
// but a clone keeps the STENCIL's position, so without this the author reads
// the same file:line:col twice with nothing telling the copies apart and no
// reason given for there being two, and a third instance makes it three (C33).
//
// The FIRST line, not the end: a few messages are deliberately multi-line --
// E2005 prints the offending statement under its headline -- and a note
// appended to the whole thing would sit on a line of its own under that,
// attached to nothing.
func stencilNoted(msg string, inst *StencilInstantiation) string {
	note := stencilInstanceNote(inst)
	if note == "" {
		return msg
	}
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		return msg[:i] + note + msg[i:]
	}
	return msg + note
}

// stencilInstanceNote is the attribution itself, or "" when there is no
// instance to name.
//
// It gives the stencil, the instance and the instantiation site, because the
// remedy is at one end of that pair or the other and which end depends on the
// fault: a name that does not exist is a mistake in the stencil's TEXT, at the
// position the diagnostic already carries, and is identical in every instance;
// a formal that folds to a bad value -- `100 / .base` under `st(B, 0)` -- is a
// mistake in the ARGUMENT, at the instantiation, and belongs to that instance
// alone.  The two are indistinguishable from the printed position, which is
// the same for both, so the note supplies the other end either way.
//
// The wording is the one Stencil-Design.md 4.5 specified and v1 never
// implemented.  It names the stencil as well as the instance because the
// position the message carries is inside a body the author may not have open:
// a stencil reached through $include puts the two ends of the pair in two
// different files.
func stencilInstanceNote(inst *StencilInstantiation) string {
	if inst == nil {
		return ""
	}
	yy := inst.yy
	if yy.line == 0 || isInternalName(yy.file) {
		return fmt.Sprintf("; in stencil %s, instantiated as %s", inst.Stencil, inst.Name)
	}
	if yy.file == "" {
		return fmt.Sprintf("; in stencil %s, instantiated as %s at line %d",
			inst.Stencil, inst.Name, yy.line)
	}
	return fmt.Sprintf("; in stencil %s, instantiated as %s at %s:%d",
		inst.Stencil, inst.Name, yy.file, yy.line)
}

// stampStencil stamps one instance of st for inst and returns the global
// nodes to splice in at the instantiation point.  The clone is made fully
// independent of both the stencil and any other instance:
//
//   - every scope of the parse-time body gets a fresh copy per instance and
//     every cloned node's yy.scope is redirected to it, so no *Scope and no
//     *Source is ever shared between two instances (a shared Source would
//     alias their locals in every pass that tracks variables);
//   - declarations are re-registered in their fresh scopes (members under
//     their instance-qualified names, in the global scope);
//   - reference Sources are re-resolved from scratch.
func (s *Script) stampStencil(st *Stencil, inst *StencilInstantiation) []Node {
	lex := inst.yy.lex

	// The instance name must be free, and reserves globally.
	if src := inst.yy.Lookup(inst.Name); src != nil {
		inst.yy.Errorf(E1036, "cannot instantiate %s as %s: %s is already declared%s", st.Name, inst.Name, inst.Name, declaredAt(src.Node))
		return nil
	}

	// Bind the const formals.
	var args []Expression
	if inst.Args != nil {
		args = inst.Args.Exprs
	}
	if len(args) > len(st.Formals) {
		inst.yy.Errorf(E4057, "too many arguments for stencil %s (%d formals)", st.Name, len(st.Formals))
		return nil
	}
	values := map[string]Expression{} // ".base" -> bound constant
	for i, f := range st.Formals {
		var v Expression
		switch {
		case i < len(args):
			if b := stencilBadBinop(args[i]); b != nil {
				b.yy.Errorf(E4079, "%v %v %v: invalid type combination in the stencil argument for %s", b.Left.GetType(), b.Op, b.Right.GetType(), f.Name)
				return nil
			}
			if v = stencilConstValue(args[i], f.Type); v == nil {
				if src, isCast := illegalKeyCast(args[i]); isCast {
					args[i].YYp().Errorf(E4068, "stencil argument for %s casts %v to key; LSL casts to key only from string", f.Name, src)
				} else if why := stencilFloatFault(args[i]); why != "" {
					args[i].YYp().Errorf(E4071, "stencil argument for %s faults at runtime in SL: %s", f.Name, why)
				} else {
					args[i].YYp().Errorf(E4058, "stencil argument for %s must be a compile-time constant", f.Name)
				}
				return nil
			}
		case f.Default != nil:
			if v = stencilConstValue(f.Default, f.Type); v == nil {
				// Believed unreachable: checkStencil asks this exact question
				// of this exact default (E4043/E4067/E4070) and ExpandStencils'
				// bad[] gate skips every instantiation of a stencil whose check
				// failed.  The guard is here because that invariant is held at
				// a distance, in another function, and because what it protects
				// is not a diagnostic but a nil dereference: stencilCoerce's
				// first line is v.GetType().  Without it, a later change that
				// lets one bad definition through crashes the compiler instead
				// of reporting anything.
				//
				// One message, not the argument arm's three: the refinement
				// into "casts to key" and "faults at runtime" belongs at the
				// definition, where the fault is and where checkStencil already
				// makes it.  This one only has to be honest about what is
				// missing and never silent -- returning nil without reporting
				// would drop the instantiation and let the compile succeed with
				// the stamp's globals absent.
				inst.yy.Errorf(E4072, "default for stencil formal %s of %s must be a compile-time constant", f.Name, st.Name)
				return nil
			}
		default:
			inst.yy.Errorf(E4059, "missing argument for stencil formal %s of %s", f.Name, st.Name)
			return nil
		}
		if v = stencilCoerce(v, f, &inst.yy, E4060, "argument"); v == nil {
			return nil
		}
		values[f.Name] = v
	}

	inst.yy.addIdentifier(STENCIL, inst.Name, inst)

	body := st.Body.Clone().(*GlobalList)
	reparent(body)

	// Give the instance its own copy of the stencil's parse-time scope
	// tree.  Scopes above the stencil scope (the global scope and the
	// internal import scopes) are shared as-is; everything inside is
	// duplicated, empty, and refilled by the re-registrations below.
	scopeMap := map[*Scope]*Scope{}
	var mapScope func(sc *Scope) *Scope
	mapScope = func(sc *Scope) *Scope {
		if sc == nil || !scopeInStencil(sc) {
			return sc
		}
		if ns, ok := scopeMap[sc]; ok {
			return ns
		}
		ns := lex.freshScope(mapScope(sc.parent))
		// Mark every scope of the stamp, not just its root: a later pass may
		// re-parent a node under a different one of them, and the mark has to
		// survive that.  stencilInstance walks up, so marking the root alone
		// would in fact be enough -- but only while the chain stays intact.
		ns.instance = inst
		scopeMap[sc] = ns
		return ns
	}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		yyp := n.YYp()
		yyp.scope = mapScope(yyp.scope)
		return true
	})

	globalScope := inst.yy.scope
	for globalScope.parent != nil {
		globalScope = globalScope.parent
	}

	// Qualify and globally register the members.
	for _, g := range body.Globals {
		switch t := g.(type) {
		case *VariableDecl:
			t.Name = inst.Name + t.Name
			t.Source = nil
			globalScope.add(&t.yy, t.Type, t.Name, t, false)
		case *Function:
			t.Name = inst.Name + t.Name
			t.Source = nil
			globalScope.add(&t.yy, t.Return, t.Name, t, false)
		case *Const:
			t.Name = inst.Name + t.Name
			globalScope.add(&t.yy, CONST, t.Name, t, false)
		}
	}

	// Register the const formals as instance constants (Magic.base), so
	// code outside the stencil can read them like any other member.
	for _, f := range st.Formals {
		c := &Const{
			yy:    inst.yy,
			Name:  inst.Name + f.Name,
			Value: cloneExpr(values[f.Name]),
		}
		globalScope.add(&c.yy, CONST, c.Name, c, false)
	}

	// Qualify member references, collect formal references for
	// substitution, and re-register every local declaration, parameter,
	// and label in its fresh scope so each instance owns its Sources.
	//
	// A reference keeps the binding the PARSER gave it: parseSrc remembers the
	// clone's Source (shared with the stencil's own tree), and the re-resolve
	// below finds that declaration's restamped Source in the fresh copy of
	// the scope it was declared in.  Re-resolving a local by NAME through the
	// refilled scopes instead would see every declaration of the block at
	// once, so `integer x = x + 1;` bound the x being declared rather than the
	// outer x, and a use above a declaration bound the later local (C106,
	// C119).
	var formalRefs []*LValue
	parseSrc := map[*LValue]*Source{}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *LValue:
			if values[t.Name] != nil {
				formalRefs = append(formalRefs, t)
				return true
			}
			if strings.HasPrefix(t.Name, ".") {
				t.Name = inst.Name + t.Name
			}
			parseSrc[t] = t.Source
			t.Source = nil
		case *Call:
			if strings.HasPrefix(t.Name, ".") {
				t.Name = inst.Name + t.Name
			}
			t.Source = nil
		case *VariableDecl:
			if !strings.Contains(t.Name, ".") { // locals; members were done above
				t.Source = nil
				t.yy.scope.add(&t.yy, t.Type, t.Name, t, false)
			}
		case *Variable: // function parameters
			t.Source = nil
			t.yy.scope.add(&t.yy, t.Type, t.Name, t, true)
		case *Const:
			// A local $const inside a member function.  It lives in a scope
			// the stamp replaced with a fresh empty one, so without this its
			// uses resolved to nothing (E1005 "K: undefined"; CodeReview
			// G5.19.1).  Members were registered above.
			if !strings.Contains(t.Name, ".") {
				t.yy.scope.add(&t.yy, CONST, t.Name, t, false)
			}
		case *Used:
			// $used(.helper) names a member function, like a call does
			// (CodeReview G5.19.2).
			if strings.HasPrefix(t.Name, ".") {
				t.Name = inst.Name + t.Name
			}
		case *Label:
			t.Source = t.yy.scope.Add(&t.yy, 0, t.Name, t)
		}
		return true
	})

	// Substitute the bound constants for formal references.  Each site
	// gets its own clone; a Node must never appear twice in the AST.
	for _, lv := range formalRefs {
		Replace(lv, cloneExpr(values[lv.Name]))
	}

	// Re-resolve reference Sources through the fresh scopes.  A name that
	// does not resolve is left for CheckSources/CheckUndefined to report.  A
	// reference the parser bound to a local, a parameter or a local $const
	// takes the same declaration's restamped Source: a scope holds one
	// declaration per name, so the fresh copy of the scope it was declared in
	// names it.  Anything else -- a member, now qualified and registered at
	// global scope, a global, or a name the parser could not bind -- goes
	// through lookupForward, which finds only global-scope names and never a
	// local declared below the use.
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *LValue:
			if t.Source == nil {
				if old := parseSrc[t]; old != nil && scopeMap[old.Scope] != nil {
					t.Source = scopeMap[old.Scope].Identifiers[old.Name]
				}
				if t.Source == nil {
					t.Source = t.yy.lookupForward(t.Name)
				}
			}
		case *Call:
			if t.Source == nil {
				t.Source = t.yy.Lookup(t.Name)
			}
		}
		return true
	})

	return body.Globals
}
