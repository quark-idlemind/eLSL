package script

// Global constant chains: resolving a global initializer that names another
// global, in DEPENDENCY order, in one pass.
//
// eLSL lets a global initializer name a global declared later in the file
// (README.md, "Out of order globals"), and when every link of such a chain is a
// compile-time constant the whole chain folds away.  It did fold away -- but
// one LINK per iteration of Optimize's first fixpoint loop, because the two
// halves of the job live in different passes: CheckVars' propagation walk
// substitutes a global's value into its read sites only once that value is
// already a literal, and Rewrite is what turns the `1 + 1` the substitution
// leaves behind into that literal.  So each trip round the loop advanced the
// front by exactly one declaration, and a chain of 48 exhausted
// optimizeLoopLimit and got the compile REFUSED (C64).  Measured: n links cost
// n + 3 iterations, in EITHER declaration order -- the entry's claim that a
// forward-ordered chain converges in 3 regardless of length is wrong, and a
// forward-ordered 80-link chain was refused too.
//
// The fix is invisible in the output: nothing is reordered and no evaluation
// order changes.  The resolver below answers "what constant does this global's
// initializer denote", following references to other globals recursively and
// memoizing, so CheckVars' propagation walk gets the final value for every link
// on its first visit whatever order the declarations are in.  Declaration order
// then stops being what paces the loop.
//
// Why not reorder the globals in the tree (the other candidate): sorting
// globals so a dependency precedes its dependant is user-visible -- it changes
// the order initializers run in at script start, which is only sound if no
// initializer can observe another's effects -- and it has to be kept from
// fighting orderHoistedInits.  It also does not FIX this: a forward-ordered
// chain, which is what such a sort produces, takes n + 3 iterations too.
//
// Safety.  The resolver answers with a value only under exactly the conditions
// CheckVars' propagation already requires of a variable it inlines:
//
//   - Write == 1, so the initializer is the only store, and
//   - not $reference'd, so nothing outside the script observes the variable.
//
// Everything else is arithmetic the fold passes would have done anyway, one
// iteration later: it is constEval, the same evaluator, on the same tree shape.
// The substitution happens on a CLONE that is discarded, so a substitution that
// does not reduce (a `<1,2,3>.x` whose base came from a global, a $no_fold
// operand) cannot leave a form SL would refuse in the emitted tree -- the
// resolver simply answers nil and the old one-link-at-a-time path still runs.
//
// A FLOAT initializer is narrowed through foldFloatBoundary rather than
// constEval alone.  A float variable is a float32 SLOT, so the value the
// runtime holds there is the narrowed one (D46), and Rewrite's *VariableDecl
// arm does precisely this to the initializer in the tree; skipping it would
// propagate the un-narrowed double to the read sites.
//
// Cycles terminate.  A global under evaluation is marked busy, and a reference
// that reaches a busy global answers nil rather than recursing, so
// `integer a = b; integer b = a;` resolves to nothing here and is left for
// orderHoistedInits to diagnose (E3015), exactly as before.

// gcState is where a global sits in the dependency walk.  gcBusy is what makes
// a cycle terminate instead of recursing.
type gcState int

const (
	gcUnseen gcState = iota
	gcBusy
	gcDone
)

// globalConstResolver evaluates global variable initializers in dependency
// order.  One is built per CheckVars call, from the Read/Write counts CountVars
// has just refreshed; it caches nothing across passes because the tree it is
// describing changes underneath it.
type globalConstResolver struct {
	decl  map[*Source]*VariableDecl // the globals that may be inlined at all
	val   map[*Source]Expression    // memoized answers (nil = does not fold)
	state map[*Source]gcState
}

// newGlobalConstResolver collects the globals whose initializer is allowed to
// be propagated, and returns nil when there are none -- which is the common
// case and costs the caller a nil map lookup rather than a walk.
func newGlobalConstResolver(s *Script) *globalConstResolver {
	if s.Globals == nil {
		return nil
	}
	r := &globalConstResolver{
		decl:  map[*Source]*VariableDecl{},
		val:   map[*Source]Expression{},
		state: map[*Source]gcState{},
	}
	var order []*Source
	for _, g := range s.Globals.Globals {
		d, ok := g.(*VariableDecl)
		if !ok || d.Source == nil || d.Value == nil {
			continue
		}
		// The propagation guards, applied here so the resolver never follows a
		// reference CheckVars would refuse to inline: a global written anywhere
		// else does not hold its initializer's value, and a $reference'd one is
		// pinned.
		if d.Source.Write != 1 || d.Source.Referenced {
			continue
		}
		r.decl[d.Source] = d
		order = append(order, d.Source)
	}
	if len(r.decl) == 0 {
		return nil
	}
	// Answer for every global NOW, before the caller's walk starts replacing
	// reads, so that the answers describe one consistent tree.  The walk
	// substitutes into the initializers it has not reached yet -- that is the
	// whole point of it -- and an initializer it has already rewritten from
	// `v0 + 1` to `1 + 1` no longer mentions a global at all, so a resolver
	// asked afterwards would take the "nothing to resolve" exit and hand back
	// nil.  That is precisely the one-link-per-iteration behaviour C64 is
	// about, in a new place.  Priming in declaration order also makes the
	// answers independent of Go's map iteration order.
	for _, src := range order {
		r.value(src)
	}
	return r
}

// value returns the compile-time constant src's initializer denotes, or nil if
// it does not denote one.  The result is a node the caller must clone before
// putting it in the tree; it belongs either to the initializer or to a
// throwaway copy of it.
func (r *globalConstResolver) value(src *Source) Expression {
	if r == nil || src == nil {
		return nil
	}
	d := r.decl[src]
	if d == nil {
		return nil
	}
	switch r.state[src] {
	case gcDone:
		return r.val[src]
	case gcBusy:
		// A reference back into a global still being evaluated: this is a
		// dependency cycle, and there is no constant to give.
		return nil
	}
	r.state[src] = gcBusy
	v := r.eval(d)
	r.state[src] = gcDone
	r.val[src] = v
	return v
}

// coerceGlobalSlot narrows an integer constant stored in a FLOAT global slot
// to the float32 value SL actually holds there (D46).
func coerceGlobalSlot(typ KeyWord, val Expression) Expression {
	if typ == FLOAT {
		if ic, ok := val.(*IntConstant); ok {
			return floatSlotConst(ic)
		}
	}
	return val
}

// eval computes d's constant value on a throwaway copy of its initializer.
func (r *globalConstResolver) eval(d *VariableDecl) Expression {
	// Already a literal: this is the value CheckVars propagates today, and
	// answering with the node itself keeps that path allocation-free (after
	// narrowing integer constants stored in a float global slot).
	if isConstant(d.Value) {
		return coerceGlobalSlot(d.Type, d.Value)
	}
	// Nothing to resolve.  Whatever constEval would make of this initializer,
	// Rewrite makes of it in the tree in the same iteration, so there is no
	// chain to shorten and no reason to copy anything.
	if !r.mentions(d.Value) {
		return nil
	}
	// The copy needs a parent for Replace() to write through, including when
	// the whole initializer is the reference (`integer a = b;`).
	holder := &CompoundExpression{yy: d.Value.YY(), Expr: d.Value.Clone().(Expression)}
	holder.Expr.SetParent(holder)
	reparent(holder)
	r.substitute(holder)
	e := holder.Expr
	if isConstant(e) {
		return coerceGlobalSlot(d.Type, e)
	}
	if d.Type == FLOAT {
		// The store into a float32 slot narrows; see the file comment (D46).
		if fc := foldFloatBoundary(e); fc != nil {
			return fc
		}
	}
	if d.Type == LIST {
		// constEval cannot answer for a list: its *Binop arm keeps an Int,
		// Float, String, Vector or Rotation and drops everything else, so the
		// `[1, 2] + [3]` a substituted chain leaves behind comes back nil even
		// though foldBinop has just built the whole list.  constListChain is
		// the evaluator that does answer for this shape, and it is the same one
		// CheckInit already trusts to decide whether a list-valued global
		// initializer is a compile-time constant (optimize-init.go), so nothing
		// new is being called constant here.  Without it a chain of list
		// globals kept advancing one link per iteration of the optimize loop --
		// C79, the residual C64 left.
		//
		// The result is a *List LITERAL, which is what CheckVars' propagation
		// wants: the multi-read guard it applies to a list value (do not
		// duplicate a literal at N sites) is keyed on that type, so a resolved
		// chain read more than once is held back exactly as a written-out
		// literal is.  What the literal PRINTS as is not decided here --
		// RewriteListLiterals lowers it to `(list)a + b + ...` on the way out,
		// as it does for every other list literal.
		if l := constListChain(e); l != nil {
			reparent(l)
			return l
		}
	}
	return coerceGlobalSlot(d.Type, constEval(e))
}

// mentions reports whether e reads any global the resolver is willing to
// inline.
func (r *globalConstResolver) mentions(e Expression) bool {
	found := false
	e.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		if lv, ok := n.(*LValue); ok && lv.Source != nil && r.decl[lv.Source] != nil {
			found = true
			return false
		}
		return true
	})
	return found
}

// substitute replaces every read of a resolvable global inside holder with that
// global's constant value.  holder is a copy; nothing here touches the script.
func (r *globalConstResolver) substitute(holder *CompoundExpression) {
	var targets []*LValue
	holder.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		lv, ok := n.(*LValue)
		if !ok || len(chain) == 0 {
			return true
		}
		// A field accessor (the `x` of `v.x`) is not a scope entry and has no
		// Source; a write target is not a read.
		if lv.Source == nil || isLValue(lv) || r.decl[lv.Source] == nil {
			return true
		}
		targets = append(targets, lv)
		// Do not descend: a target inside a target would be replaced through a
		// parent that the outer replacement has already detached.
		return false
	})
	for _, lv := range targets {
		v := r.value(lv.Source)
		if v == nil {
			continue
		}
		replaceKeyAware(lv, v.Clone().(Expression))
	}
}
