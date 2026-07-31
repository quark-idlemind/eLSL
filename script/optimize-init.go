package script

import "sort"

// LowerInitReturns gives `return` inside a $init block the only meaning it can
// have, and refuses the two return-like forms that have none.
//
// CheckInit splices every $init block into state_entry, ahead of the other $init
// blocks and ahead of the user's own state_entry statements.  So a `return`
// there cannot mean "return from state_entry" -- that would silently drop every
// later initializer, which is never what the author of one block among several
// is asking for.  It means what a return inside a void $inline function body
// means once that body is spliced into its caller: leave THIS block.  It is
// lowered exactly the same way, by returnsToJumps -- a jump to a label at the
// end of the block -- so the statements after it in that block are skipped and
// everything after the block still runs.
//
// Three forms are refused instead of lowered:
//
//   - `return expr;`  a $init block yields no value to anything, exactly as an
//     event handler does not and a void function does not; BasicChecks refuses
//     both of those, and this is the same condition one context further out.
//   - `$return;`      only ever valid inside a void $inline function, where it
//     means "return from the CALLER"; a $init block is not a function at all
//     and has no caller to return from.
//   - `$returnSwitch` its whole point is that each case returns from the
//     enclosing function or event, and here that event is state_entry.  It
//     cannot be lowered the way a plain `return;` is: ExpandSwitchAndSlice,
//     which turns it into those bare returns, runs AFTER this pass, so the
//     returns it synthesizes are never seen here and abandon the entire event
//     -- every later $init block and the user's own state_entry body silently
//     skipped (T7).  Lowering it would mean running this pass a second time
//     after the expansion; the maintainer's ruling is that $returnSwitch is
//     simply not allowed here, and a plain $switch says the same thing with no
//     mechanism at all.
//
// This runs BEFORE BasicChecks, and that is deliberate.  BasicChecks type-checks
// a Return against the enclosing Function or Event it is tracking, and a $init
// block is neither -- a Return that reached it dereferenced a nil Function and
// crashed the compiler (M2).  Lowering first means no Return or IReturn is left
// inside a $init block for BasicChecks to meet, and a diagnostic raised here
// bails out of Translate before BasicChecks runs at all.  Neither depends on an
// error having already been reported, which is what made the old crash so easy
// to miss: it was invisible in any script that already had a diagnostic.
func (s *Script) LowerInitReturns() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if len(s.Inits) == 0 {
		return
	}
	// s.Inits is a map, and returnsToJumps allocates a label name from a
	// counter -- so walk the keys in a fixed order or the emitted label
	// numbers depend on Go's map iteration order.
	names := make([]string, 0, len(s.Inits))
	for name := range s.Inits {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, init := range s.Inits[name] {
			// init.Block is never nil: both grammar productions for $init end
			// in a `block`, and neither reduces without one -- every malformed
			// spelling ($init;, $init x;, an unclosed brace) is a syntax error
			// at the '{' and no Init node is built at all.  A guard here would
			// be a line nothing can ever execute.
			bad := false
			init.Block.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
				switch t := n.(type) {
				case *Return:
					if t.Expr != nil {
						t.yy.Errorf(E3023, "a $init block cannot return a value (%v); a plain `return;` leaves the block", t.Expr.GetType())
						bad = true
					}
				case *IReturn:
					t.yy.Errorf(E4063, "$return in a $init block: $return is only valid in a void $inline function (a plain `return;` leaves the block)")
					bad = true
				case *Switch:
					// Only $returnSwitch; a plain $switch (and $ifSwitch) is
					// fine, and any bare `return;` written inside one of those
					// is reached by this same walk and lowered normally.
					if t.Mode == RSWITCH {
						t.yy.Errorf(E4064, "$returnSwitch in a $init block: each case returns from state_entry, abandoning every later $init block and the rest of state_entry (use a plain $switch and let the block fall off its end)")
						bad = true
					}
				}
				return true
			})
			// Leave a block that has already been reported alone: the deferred
			// bailOnFailure stops the pipeline here, and rewriting a tree that
			// is on its way out only risks a second, confusing message.
			if bad {
				continue
			}
			returnsToJumps(init.Block, init.Block.yy)
		}
	}
}

func (s *Script) CheckInit() {
	defer s.TraceIn()()
	if s.Globals == nil {
		return
	}
	defer func() {
		s.Inits = nil
	}()
	var blocks []Statement
	globals := s.Globals.Globals
	for _, init := range s.Inits[""] {
		blocks = append(blocks, init.Block)
	}
	for _, g := range globals {
		if el, ok := g.(Elider); ok && el.IsElided() {
			continue
		}
		if f, ok := g.(*Function); ok {
			if f.Inits != nil {
				blocks = append(blocks, f.Inits.Statements...)
				// Init blocks are now owned by state_entry; clearing
				// keeps each subtree single-parent so reparent stays
				// localized.
				f.Inits = nil
			}
		}
	}

	// If we can reenter the default state then we have to make sure the
	// init functions are only called once.
	if len(blocks) > 0 && s.defaultReentry() {
		v := &VariableDecl{
			yy:   s.yy,
			Type: INTEGER,
			Name: "__init_called",
		}
		s.yy.addIdentifier(v.Type, v.Name, v)
		globals = append(globals, v)
		i := &If{
			yy: s.yy,
			Expr: &Binop{
				yy:   s.yy,
				Op:   EQ,
				Left: s.yy.newLValue("__init_called"),
				Right: &IntConstant{
					yy:  s.yy,
					Val: 0,
				},
			},
			Body: &Block{
				yy: s.yy,
				Statements: append([]Statement{
					&AStatement{
						yy: s.yy,
						Node: &Binop{
							yy:   s.yy,
							Op:   '=',
							Left: s.yy.newLValue("__init_called"),
							Right: &IntConstant{
								yy:  s.yy,
								Val: 1,
							},
						},
					}}, blocks...),
			},
		}
		reparent(i)
		blocks = []Statement{i}
	}
	s.Globals.Globals = globals
	if len(blocks) == 0 || s.States == nil {
		return
	}
	s.changed = true
	var def *State
	for _, s := range s.States.States {
		if s.Name == "default" {
			def = s
			break
		}
	}
	if def == nil || def.Events == nil {
		return
	}
	var se *Event
	for _, e := range def.Events.Events {
		if e.Name == "state_entry" {
			se = e
			break
		}
	}
	if se == nil {
		se = &Event{
			yy:   s.States.yy,
			Name: "state_entry",
			Body: &Block{
				yy: s.States.yy,
			},
		}
		def.Events.Events = append(def.Events.Events, se)
	}
	se.Body.Statements = append(blocks, se.Body.Statements...)
	reparent(se)
}

// HoistNonConstGlobalInits moves every global variable initializer that is
// not a compile-time constant into an unnamed $init block, so
//
//	string g = "a" + llChar(9) + "b";
//
// declares g and assigns it at init time (with the once-only guard and
// state_entry injection CheckInit already provides).  The synthesized block
// is placed BEFORE any user $init blocks, in DEPENDENCY order (see
// orderHoistedInits; declaration order when nothing depends on anything), so
// user init code sees the values.  In the optimized path this runs after the
// first optimize loop -- anything still non-constant there is genuinely
// runtime -- and in the no-optimize path Translate calls it with the
// initializers unfolded, where the same test hoists any non-literal
// initializer (which standard LSL could not compile anyway).
func (s *Script) HoistNonConstGlobalInits() {
	defer s.TraceIn()()
	if s.Globals == nil || s.Inits == nil {
		return
	}
	var hoisted []Statement
	var decls []*VariableDecl
	for _, g := range s.Globals.Globals {
		decl, ok := g.(*VariableDecl)
		if !ok || decl.Value == nil {
			continue
		}
		if e, isElider := g.(Elider); isElider && e.IsElided() {
			continue
		}
		if isConstant(decl.Value) {
			continue
		}
		if v := constEval(decl.Value); v != nil && isConstant(v) {
			decl.Value = v
			continue
		}
		hoisted = append(hoisted, &AStatement{
			yy: decl.yy,
			Node: &Binop{
				yy:    decl.yy,
				Op:    '=',
				Left:  decl.yy.newLValue(decl.Name),
				Right: decl.Value,
			},
		})
		decls = append(decls, decl)
		decl.Value = nil
	}
	if hoisted == nil {
		return
	}
	hoisted = orderHoistedInits(hoisted, decls)
	init := &Init{
		yy: s.yy,
		Block: &Block{
			yy:         s.yy,
			Statements: hoisted,
		},
	}
	reparent(init)
	s.Inits[""] = append([]*Init{init}, s.Inits[""]...)
	s.changed = true
	s.needsReparent = true
}

// orderHoistedInits returns the hoisted global assignments in an order where a
// global is assigned before any initializer that reads it.  stmts and decls are
// parallel and in declaration order.
//
// Hoisted initializers used to run in declaration order alone, so
//
//	string a = "X" + b;             // b is still ""
//	string b = (string)llGetOwner();
//
// silently gave a == "X" -- no error, no warning, a wrong value at runtime, and
// the README's "declaration order does not matter" invites exactly this.  Only
// HOISTED globals need ordering: one whose initializer folded to a constant is
// emitted as a real LSL global initializer and is set before state_entry runs,
// and one with no initializer is zero, so neither can be read too early.
//
// Reordering is not free -- it also moves any side effects the initializers
// have -- so it is done only when it is provably invisible:
//
//   - Declaration order already satisfies every dependency (the overwhelmingly
//     common case): nothing moves.
//   - Otherwise, if every hoisted initializer is side-effect free, the order is
//     the stable topological one: each step emits the earliest-declared
//     initializer whose dependencies are all assigned, so nothing moves that a
//     dependency does not force.
//   - Otherwise elslc refuses to guess: reordering a call whose effects the
//     script can observe is a behaviour change, and running it in declaration
//     order is the bug this function exists to fix.  Both are wrong, so it
//     reports the forward reference and lets the author order the two
//     declarations.
//
// A dependency CYCLE (`a` reads `b` and `b` reads `a`) has no valid order at
// all and is always an error.
//
// Limitation, deliberately not chased here: a dependency that runs through a
// function call (`integer a = f();` where f reads a later global) is invisible
// to this analysis, which looks only at the names an initializer names
// directly.  Catching that needs a call graph of global reads.
// initExpr returns the initializer expression inside a hoisted assignment, the
// `expr` of the `name = expr;` statement built above.  It never returns nil for
// a statement this file synthesized; the guard is for callers of a future shape.
func initExpr(st Statement) Node {
	if as, ok := st.(*AStatement); ok {
		if b, ok := as.Node.(*Binop); ok && b.Right != nil {
			return b.Right
		}
	}
	return st
}

func orderHoistedInits(stmts []Statement, decls []*VariableDecl) []Statement {
	if len(stmts) < 2 {
		return stmts
	}
	pos := make(map[string]int, len(decls))
	for i, d := range decls {
		pos[d.Name] = i
	}

	// deps[i] is the set of hoisted globals that initializer i reads.  Only the
	// initializer expression is examined, never the assignment elslc wrapped it
	// in: that assignment names the target and is itself a side effect.
	deps := make([]map[int]bool, len(decls))
	forward := false
	for i := range decls {
		deps[i] = map[int]bool{}
		initExpr(stmts[i]).Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			lv, ok := n.(*LValue)
			if !ok {
				return true
			}
			// A self-reference (`integer a = a + 1;`) reads the default value
			// and always has; it is not a forward reference and is left alone.
			if j, isHoisted := pos[lv.Name]; isHoisted && j != i {
				deps[i][j] = true
				if j > i {
					forward = true
				}
			}
			return true
		})
	}
	if !forward {
		return stmts // declaration order already works
	}

	for i := range stmts {
		if !hasSideEffect(initExpr(stmts[i])) {
			continue
		}
		for j := range deps[i] {
			if j > i {
				decls[i].yy.Errorf(E3014, "global initializer for %s reads %s, which is declared later; move %s above it (initializers with side effects are not reordered)", decls[i].Name, decls[j].Name, decls[j].Name)
				return stmts
			}
		}
	}

	// Stable topological order: repeatedly take the earliest-declared
	// initializer whose dependencies are all assigned.
	done := make([]bool, len(stmts))
	out := make([]Statement, 0, len(stmts))
	for len(out) < len(stmts) {
		progress := false
		for i := range stmts {
			if done[i] {
				continue
			}
			ready := true
			for j := range deps[i] {
				if !done[j] {
					ready = false
					break
				}
			}
			if !ready {
				continue
			}
			done[i] = true
			out = append(out, stmts[i])
			progress = true
		}
		if !progress {
			// Everything left is in, or waits on, a cycle.
			for i := range stmts {
				if !done[i] {
					decls[i].yy.Errorf(E3015, "global initializer for %s is part of a dependency cycle", decls[i].Name)
					break
				}
			}
			return stmts
		}
	}
	return out
}

// CollectInits moves Init blocks out of Globals and into s.Inits
func (s *Script) CollectInits() {
	defer s.TraceIn()()
	s.Inits = map[string][]*Init{}
	if s.Globals == nil {
		return
	}
	var globals []Node
	for _, node := range s.Globals.Globals {
		switch t := node.(type) {
		case *Init:
			s.Inits[t.Name] = append(s.Inits[t.Name], t)
			if t.Name == "" {
				break
			}
			src := t.yy.Lookup(t.Name)
			if src == nil {
				t.yy.Errorf(E4038, "$init for unknown function %s", t.Name)
				break
			}
			f, ok := src.Node.(*Function)
			if !ok {
				t.yy.Errorf(E4039, "$init for non-function function %s", t.Name)
				break
			}
			if f.Inits == nil {
				f.Inits = &StatementList{
					yy:     t.yy,
					parent: t.parent,
				}
			}
			f.Inits.Statements = append(f.Inits.Statements, t.Block)
		default:
			globals = append(globals, node)
		}
	}
	s.Globals.Globals = globals
}
