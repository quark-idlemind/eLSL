package script

import (
	"fmt"
	"sort"
)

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
	// Every $init block, whoever owns it: the unnamed ones from s.Inits, the
	// named ones from the functions they were filed on.  Both are needed --
	// a script whose only $init is a named one has an empty s.Inits, and its
	// returns still have to be lowered before BasicChecks meets them.
	for _, init := range s.Inits {
		// init.Block is never nil: both grammar productions for $init end in a
		// `block`, and neither reduces without one -- every malformed spelling
		// ($init;, $init x;, an unclosed brace) is a syntax error at the '{'
		// and no Init node is built at all.  A guard here would be a line
		// nothing can ever execute.
		lowerOneInitReturn(init.Block)
	}
	for _, block := range s.namedInitBlocks() {
		lowerOneInitReturn(block)
	}
}

// namedInitBlocks returns the body of every named $init, which CollectInits
// filed on the function the $init names and nowhere else.
//
// Ordered by function name because returnsToJumps allocates its label names
// from a script-wide counter, so the order two blocks are lowered in decides
// what those labels are called.  Declaration order would do as well; sorting
// by name is what the old map-of-name-to-blocks did, and keeping it means this
// change cannot move a label number in anyone's output.
func (s *Script) namedInitBlocks() []*Block {
	if s.Globals == nil {
		return nil
	}
	var funcs []*Function
	for _, g := range s.Globals.Globals {
		if f, ok := g.(*Function); ok && f.Inits != nil {
			funcs = append(funcs, f)
		}
	}
	sort.Slice(funcs, func(i, j int) bool { return funcs[i].Name < funcs[j].Name })
	var blocks []*Block
	for _, f := range funcs {
		for _, st := range f.Inits.Statements {
			// Always a *Block -- CollectInits appends Init.Block and is the
			// only writer -- and checked rather than asserted so that a future
			// writer of Function.Inits gets a missed lowering rather than a
			// compiler panic.
			if b, ok := st.(*Block); ok {
				blocks = append(blocks, b)
			}
		}
	}
	return blocks
}

// lowerOneInitReturn applies LowerInitReturns' rules to one $init body.
func lowerOneInitReturn(block *Block) {
	bad := false
	block.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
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
			// Only $returnSwitch; a plain $switch (and $ifSwitch) is fine, and
			// any bare `return;` written inside one of those is reached by this
			// same walk and lowered normally.
			if t.Mode == RSWITCH {
				t.yy.Errorf(E4064, "$returnSwitch in a $init block: each case returns from state_entry, abandoning every later $init block and the rest of state_entry (use a plain $switch and let the block fall off its end)")
				bad = true
			}
		}
		return true
	})
	// Leave a block that has already been reported alone: the deferred
	// bailOnFailure stops the pipeline here, and rewriting a tree that is on
	// its way out only risks a second, confusing message.
	if bad {
		return
	}
	returnsToJumps(block, block.yy)
}

func (s *Script) CheckInit() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.Globals == nil {
		return
	}
	defer func() {
		s.Inits = nil
	}()
	var blocks []Statement
	globals := s.Globals.Globals
	for _, init := range s.Inits {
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
		used := collectScriptNames(s)
		initFlag := "__init_called"
		for i := 1; used[initFlag] || s.yy.Lookup(initFlag) != nil; i++ {
			initFlag = fmt.Sprintf("__init_called_%d", i)
		}
		v := &VariableDecl{
			yy:   s.yy,
			Type: INTEGER,
			Name: initFlag,
		}
		s.yy.addIdentifier(v.Type, v.Name, v)
		v.SetParent(s.Globals) // a new node, and nothing reparents it (I17)
		globals = append(globals, v)
		i := &If{
			yy: s.yy,
			Expr: &Binop{
				yy:   s.yy,
				Op:   EQ,
				Left: s.yy.newLValue(initFlag),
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
							Left: s.yy.newLValue(initFlag),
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
		// reparent(se) below fixes what se holds, not se itself (I17).
		se.SetParent(def.Events)
	}
	se.Body.Statements = append(blocks, se.Body.Statements...)
	reparent(se)
}

// negatedGlobalLiteral reports whether e is a leading minus over a scalar
// numeric literal -- `-3`, `-1.5` -- which SL's grammar for a global
// initializer ACCEPTS, so HoistNonConstGlobalInits has no reason to fold it and
// no reason to hoist it.
//
// Measured in live SL, file scope, one form per script: `integer g = -12345;`
// compiles and reads back as -12345, and so do the unsigned spellings
// (`4294967295` -> -1, `2147483648` -> INT_MIN).  What that grammar refuses is
// a PARENTHESIS or any arithmetic anywhere in the initializer, which is why
// this is a shape test on one node and not a call to a constant evaluator.
//
// Without it the `--noopt` half of P1/U1 stopped at the door of a global.  The
// parser no longer folds `-3`, but a `*Prefix` is not `isConstant`, so the
// initializer took the constEval arm below, arrived back as `IntConstant{-3}`,
// and printed as the `4294967293` that IntConstant.String gives a negative
// value -- the exact symptom the unit exists to remove, restored one pass
// later.  Changing that printer instead would reverse C69's measured byte and
// is a separate task (OptimizerSafety section 20).
//
// SCALARS ONLY, and deliberately so.  A leading minus over a VECTOR or a
// rotation, and a minus on an ELEMENT of a global list, are separate rows of
// that grammar and have not been measured the same way; they keep folding, so
// `list L = [-1, -2.5];` still emits its elements folded.  In the OPTIMIZED
// path nothing reaches here anyway: FoldNegatedLiterals has already folded
// every written negation at the top of Translate.
func negatedGlobalLiteral(e Expression) bool {
	p, ok := e.(*Prefix)
	if !ok || p.Op != '-' {
		return false
	}
	switch p.Right.(type) {
	case *IntConstant, *FloatConstant:
		return true
	}
	return false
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
	// No `s.Inits == nil` guard: it used to mean "CollectInits has not run"
	// (which left a nil MAP, and appending to one panics), and a nil slice is
	// now the ordinary state of a script with no unnamed $init.  Both callers
	// are the line before CheckInit in a pipeline that ran CollectInits during
	// Translate, so there is nothing left for the guard to catch.
	if s.Globals == nil {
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
		if negatedGlobalLiteral(decl.Value) {
			continue
		}
		if v := constEval(decl.Value); v != nil && isConstant(v) {
			// constEval may hand back a fresh node (no parent) or one
			// from inside the old initializer (its old parent); either
			// way it is decl's now, and nothing marks the tree dirty on
			// this arm (I17).
			decl.Value = v
			v.SetParent(decl)
			continue
		}
		if v := constListChain(decl.Value); v != nil {
			decl.Value = v
			reparent(decl)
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
	s.Inits = append([]*Init{init}, s.Inits...)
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
			// A self-reference (`integer a = a + 1;`) cannot get here: a
			// global is in scope only from the end of its declaration, so
			// BasicChecks refuses it as undefined (C119).  Were one ever
			// synthesized, it is not a forward reference and is left alone.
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

	hasSE := make([]bool, len(stmts))
	for i := range stmts {
		hasSE[i] = hasSideEffect(initExpr(stmts[i]))
	}

	reportForward := func(i, j int) {
		decls[i].yy.Errorf(E3014, "global initializer for %s reads %s, which is declared later; move %s above it (initializers with side effects are not reordered)", decls[i].Name, decls[j].Name, decls[j].Name)
	}

	for i := range stmts {
		if !hasSE[i] {
			continue
		}
		for j := i + 1; j < len(stmts); j++ {
			if deps[i][j] {
				reportForward(i, j)
				return stmts
			}
		}
	}

	// Stable topological order: repeatedly take the earliest-declared
	// initializer whose dependencies are all assigned.
	done := make([]bool, len(stmts))
	order := make([]int, 0, len(stmts))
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
			order = append(order, i)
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

	// Refuse if topological order inverted any pair where either initializer
	// has side effects (e.g. a pure initializer reading a later side-effecting
	// initializer pulls that side effect ahead of earlier initializers).
	for p := 0; p < len(order); p++ {
		for q := p + 1; q < len(order); q++ {
			if order[p] > order[q] && (hasSE[order[p]] || hasSE[order[q]]) {
				for i := range stmts {
					for j := i + 1; j < len(stmts); j++ {
						if deps[i][j] {
							reportForward(i, j)
							return stmts
						}
					}
				}
			}
		}
	}
	return out
}

// CollectInits moves Init blocks out of Globals and gives each one exactly one
// owner: an unnamed $init goes to s.Inits, a named `$init f` goes to f.Inits on
// the function it names, and neither is filed in both places.
//
// That is a rule about the SHAPE of the tree, not about this pass.  Every block
// here is reachable from the root, so a block filed twice is a block the walk
// finds twice, and a walk-driven pass applies its rewrite once per visit: a
// named $init used to be filed under its name in the old s.Inits map AND
// appended to f.Inits, so HoistSliceAssignIndices captured its side-effecting
// slice index into TWO temps and called the index expression twice, while the
// same body written as an unnamed $init was rewritten once (C38).  Nothing
// about that was specific to the pass that noticed; the next walk-driven pass
// added between CollectInits and CheckInit would have inherited it, which is
// why the fix is one owner rather than a visited-set in the pass.
//
// The function is the right owner for a named block, and not merely a place to
// put it: elision reaches a named $init only through a call to the function
// (optimize-elide.go, the *Call arm), so `$init f` runs exactly when f is
// reachable.  An unnamed $init has no such anchor, and s.Inits is its home
// until CheckInit splices everything into state_entry.
func (s *Script) CollectInits() {
	defer s.TraceIn()()
	s.Inits = nil
	if s.Globals == nil {
		return
	}
	var globals []Node
	for _, node := range s.Globals.Globals {
		switch t := node.(type) {
		case *Init:
			if t.Name == "" {
				s.Inits = append(s.Inits, t)
				break
			}
			// Neither arm below has a function to hand the block to, so the
			// orphan is filed with the unnamed blocks instead -- ONE owner
			// still, just not the one it asked for.  Filed rather than dropped
			// so that the passes after this one can still diagnose what is
			// INSIDE it: `$init typo { return 1; }` reports the bad name here
			// and the illegal return in LowerInitReturns, and dropping the
			// block would hold the second message back until the name was
			// fixed.  Both arms set lex.fatal, so nothing reaches state_entry
			// from here; were that ever to change, running an unattachable
			// block at init time is what this spelling already asks for.
			src := t.yy.Lookup(t.Name)
			if src == nil {
				t.yy.Errorf(E4038, "$init for unknown function %s", t.Name)
				s.Inits = append(s.Inits, t)
				break
			}
			f, ok := src.Node.(*Function)
			if !ok {
				t.yy.Errorf(E4039, "$init for non-function function %s", t.Name)
				s.Inits = append(s.Inits, t)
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
