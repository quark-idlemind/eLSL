package script

// ClearSourceText drops the source spelling every literal node carries out of
// the parse (IntConstant.Text, FloatConstant.Text, StringConstant.Text).
//
// It is the FIRST thing Translate does -- before FoldNegatedLiterals, which
// Translate's comment calls "before everything else", and therefore before any
// pass, check or lowering exists that could observe a spelling.  That ordering
// is the whole safety argument for the feature, and it is worth stating as an
// invariant rather than as a habit:
//
//	After Translate has begun, no node carries a source spelling.
//
// Two things follow, and neither depends on anyone remembering a rule:
//
//   - The COMPILER cannot move a byte.  Both the default pipeline and --noopt
//     run Translate, so both see exactly the tree they saw before this feature
//     existed.  --pp returns before Translate (see lex.go, the
//     `pragmas["pretty-print"]` block in optimize()) and so keeps every
//     spelling.  There is no mode flag to get wrong, and no third path.
//   - A FOLD CANNOT LEAVE A STALE SPELLING.  If Text survived into Optimize,
//     `a * 2` folding to `4` on a node that still spelled itself `0x2` would
//     emit the wrong number -- and every pass that builds a fresh constant
//     would have to remember not to copy the field.  Clearing here means the
//     field is empty everywhere a fold can reach, so there is nothing to copy
//     and nothing to invalidate.  See Documentation/OptimizerSafety.md.
//
// It walks rather than clearing at the assignment sites because a spelling can
// reach a node the parser did not build: `Prefix{'-', IntConstant}` is one
// node's Text under another node, and nothing says a future production may not
// clone a literal.  A walk answers for the tree that exists.
func (s *Script) ClearSourceText() {
	defer s.TraceIn()()
	drop := func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *IntConstant:
			t.Text = ""
		case *FloatConstant:
			t.Text = ""
		case *StringConstant:
			t.Text = ""
		}
		return true
	}
	s.Walk(DepthFirst, nil, drop)

	// A $stencil declaration is INVISIBLE to the walk above: Stencil,
	// StencilFormal and StencilInstantiation are EmptyWalk nodes, and the
	// generated `func (*Stencil) Walk(...) {}` does not even call wf on the node
	// itself.  That is deliberate -- generic passes must stay out of an
	// unstamped body, whose marked identifiers are not resolvable (see
	// Stencil's doc comment) -- and this pass is the exception, because
	// ExpandStencils CLONES the body into the emitted program.  Left out, a
	// stencil that wrote `llFrand(0x7000000)` emitted the hex into the
	// OPTIMIZED build; test-stencil caught it.
	//
	// Reaching in explicitly rather than adding a walk mode: the exemption is
	// one pass wide, and a mode that ignored EmptyWalk would be available to
	// every pass that should not have it.
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		switch t := g.(type) {
		case *Stencil:
			for _, f := range t.Formals {
				if f != nil && f.Default != nil {
					f.Default.Walk(DepthFirst, nil, drop)
				}
			}
			if t.Body != nil {
				t.Body.Walk(DepthFirst, nil, drop)
			}
		case *StencilInstantiation:
			if t.Args != nil {
				t.Args.Walk(DepthFirst, nil, drop)
			}
		}
	}
}
