package script

import (
	"fmt"
	"math"
)

// defaultReentry returns true if another state switches back to the default
// state.
func (s *Script) defaultReentry() (found bool) {
	defer s.TraceIn()()
	type Found struct{}
	defer func() {
		if r := recover(); r != nil {
			if _, found = r.(Found); !found {
				panic(r)
			}
		}
	}()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *SwitchState:
			if t.Name == "default" {
				panic(Found{})
			}
		}
		return true
	})
	return false
}

// checkCharZero reports every compile-time request for character zero in the
// tree rooted at n -- `llChar(0)` or `$char(0)`, in either spelling and with any
// argument the front end can already see is zero.
//
// The request is futile rather than wrong: SL's llChar(0) returns the empty
// string, not a one-character NUL (verified in world 2026-07-30, all three legs
// agreeing byte for byte), so the fold that used to erase it emitted the RIGHT
// bytes.  What the author lost was any sign that the NUL they asked for did not
// arrive -- invisible in the source, in the emitted text and at runtime -- so
// the answer is a diagnostic, not a wider no-fold guard.  The lexer already
// refuses the escape spelling: `\u0000` is "escape yields NUL (U+0000), which
// an LSL string cannot hold".  This closes the other two spellings.
//
// Only a constant zero is refused.  llChar(n) for a runtime n is legal LSL that
// returns "" when n happens to be 0, and must keep compiling and running.
//
// This is a FRONT-END check by design: it runs from Translate, so it fires
// identically with the optimizer on, under --noopt and under --std.  A zero the
// OPTIMIZER later derives (an inlined argument, a folded expression) is left to
// the fold, which is correct there -- a check that only fires with the optimizer
// on is the shape C13 is filed for.
func checkCharZero(n Node) {
	n.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok || len(c.Parameters) != 1 {
			return true
		}
		if c.Name != "llChar" && c.Name != "$char" {
			return true
		}
		if v, ok := getIntConstant(c.Parameters[0]); ok && v == 0 {
			c.yy.Errorf(E3026, "%s(0) asks for character zero, which an LSL "+
				"string cannot hold: it yields the empty string, not a "+
				"one-character NUL -- write \"\" if an empty string is what "+
				"you want", c.Name)
		}
		return true
	})
}

// CheckCharZero is the whole-script pass form of checkCharZero.  It runs from
// Translate BEFORE ExpandLen, which is what folds $char, and before any
// optimization, which is what folds llChar.
//
// It does not see a $const initializer, which is folded by the PARSER
// (grammar.y's `assignment` production calls constEval, so `$const NUL =
// llChar(0);' has become "" before any pass runs).  That case is covered by a
// checkCharZero call in the production itself, which is why this is a plain
// function and not only a method.
//
// Reporting from constEvalCall would have covered both in one place and is
// wrong: it also fires for a zero the OPTIMIZER derived by substituting an
// inlined argument, which --noopt cannot see, and a diagnostic that depends on
// the optimizer is the C13 shape.  See LowerCharZero for what happens to those.
func (s *Script) CheckCharZero() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	checkCharZero(s)
}

// LowerCharZero replaces a llChar(0) the COMPILER produced with the "" it is
// equal to.  Only inlining makes one: it substitutes a constant argument into
// the callee body, so
//
//	$inline string f(integer n) { return llChar(n); }   ... f(0)
//
// leaves a literal llChar(0) in the tree from source that named no zero at all
// and is rightly not refused.  With the optimizer on foldConstCall then folds
// it away; with the optimizer off nothing does, and the emitted text is a
// script elslc's own front end now rejects -- reported by verify-output as an
// internal error, and hit by anyone who recompiles the output.  A compiler that
// emits what it will not read back is the S4 shape, so the no-optimize path
// lowers it instead.
//
// Safe because SL agrees the two are the same value: llChar(0) IS "" there
// (verified in world 2026-07-30).  This is a lowering of GENERATED code, not a
// reinstatement of the fold C14 removed -- a zero written in the source was
// refused by CheckCharZero long before this runs.
func (s *Script) LowerCharZero() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		lowerCharZero(n)
		return true
	})
}

// lowerCharZero is LowerCharZero's walk body, shared with lowerSealedBody.
func lowerCharZero(n Node) {
	c, ok := n.(*Call)
	if !ok || c.Name != "llChar" || len(c.Parameters) != 1 {
		return
	}
	// unwrapInlineExpr, because the substituted argument is still an LValue
	// carrying the caller's expression in .Expr: that is what PRINTS as 0
	// in the emitted text, and printing is what this pass is about.
	// checkCharZero deliberately does NOT unwrap -- see its comment.
	if v, ok := getIntConstant(unwrapInlineExpr(c.Parameters[0])); ok && v == 0 {
		Replace(c, mkString(c, ""))
	}
}

// CheckYY is the tree invariant behind verify-tree: every node has a lexer and
// a scope, and -- unless a pass has marked the tree dirty -- every node's
// Parent() is the node that actually holds it.
//
// The parent half is I17.  Parent pointers are repaired lazily: a pass that
// moves nodes may leave the repair to the next reader by setting
// needsReparent, and a reader calls reparentIfNeeded first (see "A pass that
// reads Parent() repairs a dirty tree first" in
// Documentation/OptimizerSafety.md).  What that protocol cannot survive is a
// pass that moves a node, does NOT set the flag, and leaves the old parent in
// place: the next Replace through it patches the node the child USED to belong
// to and the live tree is unchanged -- a silent miscompile, not a crash.  So a
// dirty tree is accepted as it is (the flag is the promise that it will be
// repaired before anyone reads it), and a clean one must be exactly what
// reparent would make it.  The comparison is the same one reparent makes, so
// it costs a pointer compare per node on a walk this function makes anyway.
//
// The parent half runs only under verify-tree -- `-P verify-tree`, and the
// whole test suite, which forces it on -- and not at the coarse points of an
// ordinary compile.  A stale parent is a hazard, not yet a wrong program: most
// are repaired by the next full reparent before anything reads them, and
// refusing a user's script over one would trade a possible miss for a certain
// failure.  The suite is where they are caught, after every pass.
func (s *Script) CheckYY() {
	// Must not call s.bailOnFailure()
	checkParents := !s.needsReparent && s.lexer != nil && s.lexer.verifyTreeEnabled()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		if n.YYp().lex == nil {
			s.yy.Errorf(E7005, "Missing lex in %T", n)
		}
		if n.YYp().scope == nil {
			s.yy.Errorf(E7006, "Missing scope in %T", n)
		}
		if sn, ok := n.(*Sealed); ok {
			// A `${ }$` block's pins, wherever the tree is checked: so a
			// pass that rewrote one is named under -P verify-tree.
			s.CheckSealed(sn, false)
		}
		if checkParents && len(chain) > 0 && n.Parent() != chain[len(chain)-1] {
			// At the node, when it can say where it is: the error is the
			// pass's, but the position is what finds the construct.
			yy := &s.yy
			if n.YYp().lex != nil {
				yy = n.YYp()
			}
			yy.Errorf(E7045, "%T %.60q has parent %T, but is in %T",
				n, n.String(), n.Parent(), chain[len(chain)-1])
		}
		return true
	})
}

// castAllowed reports whether Second Life accepts (to)expr for an expr of
// type from.  Anything casts to string and to list; integer, float and string
// cast among themselves; key, vector and rotation each cast from themselves
// and from string, and nothing else casts to them.  Every other cast is `Type
// mismatch` at upload (A-small), so it is refused here, at the author's source.
func castAllowed(to, from KeyWord) bool {
	switch to {
	case STRING, LIST:
		return true
	case INTEGER, FLOAT:
		return from == INTEGER || from == FLOAT || from == STRING
	case LLKEY, VECTOR, QUATERNION:
		return from == to || from == STRING
	}
	return true
}

// CheckCasts refuses the casts Second Life answers `Type mismatch` (A-small).
//
// It runs after ExpandSwitchAndSlice, not in BasicChecks: until the eLSL
// lowerings have run an operand's type is only a guess -- `"" + L[i]` reads as
// a LIST (string + list) until the slice becomes llList2String -- and a check
// on the guess refuses valid eLSL.  It runs before the optimizer, so what it
// sees is the author's casts plus whatever the lowerings made; a lowering that
// made an illegal one is a bug SL would refuse as well.
func (s *Script) CheckCasts() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*Typecast)
		if !ok || t.Value == nil {
			return true
		}
		if from := t.Value.GetType(); from != 0 && !castAllowed(t.Type, from) {
			t.yy.Errorf(E2031, "(%v) cast of %v: type mismatch", t.Type, from)
		}
		return true
	})
}

func (s *Script) BasicChecks() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	var f *Function
	var e *Event
	s.Walk(WalkBoth, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Event:
			if m == SelfFirst {
				e = t
			} else {
				e = nil
			}
		case *Function:
			if m == SelfFirst {
				f = t
			} else {
				f = nil
			}
		case *VariableDecl:
			if t.Type == 0 && t.Value != nil {
				if _, ok := t.Parent().(*AStatement); !ok {
					n.YYp().Errorf(E3001, "%s := %v may not be used as an expression", t.Name, t.Value)
				}
				t.Type = t.Value.GetType()
			}
		case *LValue:
			// Make sure we have a type for this LValue
			// as it may be referenced by *Return
			if m == SelfFirst || t.isField() {
				return true
			}
			// A global, too, is in scope only from the end of its
			// declaration: SL refuses `integer x = x;` at global scope
			// (measured, C119).  The parser now leaves that x unbound, but a
			// pass before this one that needed its type (ResolveFieldRefs for
			// `vector v = <v.x, 0, 0>;`, backfillLValue for a slice or $len)
			// bound it by name; unbind it, and the late bind below refuses it.
			if t.Source != nil && inOwnDecl(chain, t.Source) {
				t.Source = nil
			}
			if t.Source == nil {
				// Only a global-scope name may be used before its
				// declaration: lookupForward skips a local, which the
				// parser would have bound had it been declared above this
				// use (C119).
				src := t.yy.lookupForward(t.Name)
				// The name in a variable's own initializer is resolved
				// before the variable is in scope (C106), so an x in
				// `integer x = x;` that found no outer x at parse time has
				// nothing to bind to: SL says "Name not defined within
				// scope".  lookupForward already passes over a local; this
				// is what refuses a GLOBAL's name in its own initializer.
				if src != nil && inOwnDecl(chain, src) {
					src = nil
				}
				if src != nil && src.Node != nil {
					// Late bind of a forward reference.  Mirror newLValue's
					// parse-time kind rules: only a variable may bind.  A
					// $const is substituted by value, exactly as ExpandConst
					// (which has already run, and skips nil-Source LValues)
					// did for the backward form.  Anything else (a function or
					// state name used bare) must error -- binding it would
					// emit an identifier that does not exist in the output.
					switch v := src.Node.(type) {
					case *Variable, *VariableDecl:
					case *Const:
						Replace(t, cloneExpr(v.Value))
						return true
					default:
						t.yy.Errorf(E1004, "%s: not a variable, is %s%s", t.Name, userKind(v), declaredWhere(v))
						return true
					}
				}
				t.Source = src
			}
			if t.Source == nil {
				t.yy.Errorf(E1005, "%s: undefined", n)
				return true
			}
			if t.Source.Node == nil {
				t.yy.Errorf(E7007, "%s: nil node", n)
				return true
			}
			if t.Type == 0 {
				t.Type = t.Source.Node.GetType()
			}
		case *IReturn:
			switch {
			case f == nil:
				n.YYp().Errorf(E4002, "$return in event handler %s: $return is only valid in a void $inline function", e.Name)
			case !f.Inlined:
				n.YYp().Errorf(E4003, "$return in non-inlined function %s(): $return is only valid in a void $inline function (use a plain return)", f.Name)
			case f.Return != 0:
				n.YYp().Errorf(E4004, "$return in value-returning $inline function %s() (returns %v): $return is only valid in a void $inline function (use `return expr;`)", f.Name, f.Return)
			default:
			}
		case *Return:
			if m == SelfFirst {
				return true
			}
			var ret KeyWord
			if t.Expr != nil {
				ret = t.Expr.GetType()
				if ret == 0 {
					// No userKind here: the "%T" this replaced sat directly in
					// front of the expression's own text, so the kind word
					// would only say again what the "%v" already shows.  What
					// the author is missing is what to DO, which is the tail.
					n.YYp().Errorf(E3002, "void expression %v has no value to return", t.Expr)
				}
			}
			// A single-element list read (`return L[i];`) is polymorphic:
			// ExpandSwitchAndSlice infers its element type from f.Return and
			// lowers it to llList2<T>(L, i), after which CheckReturnTypes
			// validates the lowered return.
			isListElemSlice := false
			if f != nil && f.Return != 0 {
				if sl, ok := t.Expr.(*Slice); ok && sl.Value == nil && sl.GetType() == LIST && sl.Start == sl.Stop {
					isListElemSlice = true
				}
			}
			switch {
			case e != nil && ret != 0:
				n.YYp().Errorf(E3003, "event handler %s has a %v return", e.Name, ret)
			case e != nil:
			case !isListElemSlice && !checkTypes(f.Return, ret):
				n.YYp().Errorf(E3004, "%v %s() has %v return", f.Return, f.Name, ret)
			}
		case *Switch:
			// $returnSwitch makes each case return from the enclosing
			// function/event, so it only makes sense where a bare `return;`
			// does: an event handler or a void function.  In a value-returning
			// function each case would need to supply the value itself, which
			// the construct does not express -- catch it here with a clear
			// message rather than letting the synthesized bare returns reach
			// CheckReturnTypes, whose wording would blame a lowering for what
			// is really a misuse of the construct.
			if m == SelfFirst && t.Mode == RSWITCH && f != nil && f.Return != 0 {
				t.yy.Errorf(E4005, "$returnSwitch is not valid in a value-returning function; use $switch")
			}
			var cases []*Case

		Cases:
			for _, c := range t.Cases {
				if !c.isDefault && len(c.Exprs) == 0 {
					// `$case:` parses (expressionlist admits the empty
					// list) but names no value.  It used to be taken for
					// the default arm, silently; Case.isDefault says it is
					// a different arm, so refuse it.
					c.yy.Errorf(E3040, "$case with no value; the default arm is written $default:")
					continue
				}
				if c.isDefault {
					if t.Default != nil {
						c.yy.Errorf(E3005, "two default cases")
					}
					t.Default = c
					continue
				}
				cases = append(cases, c)
				if t.Expr == nil {
					for _, e := range c.Exprs {
						if isTrue(e) {
							t.Default = nil
							break Cases
						}
					}
				}
			}
			t.Cases = cases
		case *State:
		}
		return true
	})
}

func (s *Script) CheckSwitchesAndSlices() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch n.(type) {
		case *Switch:
			n.YYp().Errorf(E7008, "unexpanded switch")
		case *Slice:
			n.YYp().Errorf(E7009, "unexpanded slice")
		}
		return true
	})
}

// zeroFloat and oneFloat create fresh FloatConstant nodes for use as AST
// children. The Zero/OneFloat globals must not be used directly as AST
// children: they are singletons, so sharing them across Quaternion/Vector
// nodes leaves stale parent pointers after reparent(), causing Replace()
// to fail when Optimize1 tries to fold them.
func zeroFloat(yy yySymType) *FloatConstant { return &FloatConstant{yy: yy, Val: 0} }
func oneFloat(yy yySymType) *FloatConstant  { return &FloatConstant{yy: yy, Val: 1.0} }

// toBoolCoerces reports whether ToBool has a coercion for an operand of type t
// -- the four types eLSL extends `&&`, `||` and `!` to.  It is the membership
// test for ToBool's arms below and MUST agree with them: the lowering asks
// ToBool, the standard-mode refusal and the unary operand check ask this, and a
// type in one and not the other is either a refusal of code eLSL compiles or a
// silent acceptance of code SL will not take.
//
// float and key are absent from both, deliberately.  A float has an obvious
// comparison form and is still refused, because a key has none -- SL's truth
// for a key is "a valid non-null UUID", measured, and neither `k != NULL_KEY`
// nor `k != ""` expresses it -- and the two operators agreeing on which types
// they take is worth more than the one extra cell.  Adding a float arm is a
// deliberate widening of the extension and belongs to whoever maintains it.
func toBoolCoerces(t KeyWord) bool {
	switch t {
	case STRING, LIST, VECTOR, QUATERNION:
		return true
	}
	return false
}

func ToBool(n Expression) Expression {
	yy := n.YY()
	switch n.GetType() {
	case STRING:
		return &CompoundExpression{
			yy: yy,
			Expr: &Binop{
				yy:   yy,
				Op:   NEQ,
				Left: n,
				Right: &StringConstant{
					yy: yy,
				},
			},
		}
	case LIST:
		// We probably don't need this as later we will optimize the
		// empty list back out.
		return &CompoundExpression{
			yy: yy,
			Expr: &Binop{
				yy:   yy,
				Op:   NEQ,
				Left: n,
				Right: &List{
					yy: yy,
				},
			},
		}
	case VECTOR:
		v := &CompoundExpression{
			yy: yy,
			Expr: &Binop{
				yy:   yy,
				Op:   NEQ,
				Left: n,
				Right: &Vector{
					yy: yy,
					X:  zeroFloat(yy),
					Y:  zeroFloat(yy),
					Z:  zeroFloat(yy),
				},
			},
		}
		return v
	case QUATERNION:
		return &CompoundExpression{
			yy: yy,
			Expr: &Binop{
				yy:   yy,
				Op:   NEQ,
				Left: n,
				Right: &Quaternion{
					yy: yy,
					X:  zeroFloat(yy),
					Y:  zeroFloat(yy),
					Z:  zeroFloat(yy),
					S:  oneFloat(yy),
				},
			},
		}
	default:
		return nil
	}
}

func (s *Script) CheckSources() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		var src *Source
		switch t := n.(type) {
		case *Call:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *EventDecl:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *Label:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *Variable:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *VariableDecl:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *Function:
			if t.Source == nil {
				t.yy.Errorf(E7010, "Function %s has no source", t.Name)
			}
			return true
		default:
			return true
		}
		if src == nil {
			n.YYp().Errorf(E7011, "Failed to find source for %v", n)
		}
		return true
	})
}

func (s *Script) CheckReturns() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.checkReturns(false)
}

// CheckStandardReturns enforces Second Life's syntactic return check
// (stmtTerminates, which does not count while/for/do loop bodies or jumps)
// under #pragma standard.  It runs in Translate on the source as written,
// before optimizations such as tail-recursion elimination or dead-code
// elision can rewrite or drop functions.
func (s *Script) CheckStandardReturns() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.checkReturns(true)
}

func (s *Script) checkReturns(standard bool) {
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		f, ok := g.(*Function)
		if !ok || f.Return == 0 || f.Body == nil {
			continue
		}
		okRet := returns(f.Body)
		if standard {
			okRet = stmtTerminates(f.Body)
		}
		if !okRet {
			f.yy.Errorf(E3006, "%s: missing return statement", f.Name)
		}
	}
}

// CheckReturnTypes is an INTERNAL ASSERTION, not a user-facing check.  The
// identical checkTypes(f.Return, ret) test is applied to the tree as parsed by
// BasicChecks, from inside Translate, and bailOnFailure stops the pipeline
// there -- so a source-level `integer f() { return "s"; }` is always reported
// by BasicChecks' wording ("integer f() has string return") and never reaches
// this pass.
//
// What this pass covers is the tree AFTER Translate's lowerings and the whole
// optimize loop: inlining, struct expansion, switch expansion.  A lowering that
// produces a bad return is a defect this compiler has actually shipped --
// auto-inline once dropped a callee's implicit return coercion, so
// `$inline float half() { return 1; }` used as `half() / 2` became integer
// division -- and $returnSwitch's synthesized bare returns are another shape of
// it (caught earlier now, by E4005; see the note there).  This is the net for
// that class, which is why it runs at the top of Optimize() rather than with
// the other source checks, and why its message is phrased as a compiler bug.
func (s *Script) CheckReturnTypes() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}

	// Look for invalid return types
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		f, ok := n.(*Function)
		if !ok {
			return true
		}
		f.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
			r, ok := n.(*Return)
			if !ok {
				return true
			}
			var rt KeyWord
			if r.Expr != nil {
				rt = r.Expr.GetType()
			}
			// Each return is checked against the DECLARED type, using the
			// same implicit-conversion rule SL applies everywhere else
			// (checkTypes).  Comparing with != rejected `float f() {
			// return 0; }`, which SL accepts -- and which elslc itself
			// emits, so its own output would not re-parse.  Comparing the
			// returns to EACH OTHER additionally rejected a function whose
			// returns were both legal but differently typed
			// (`if (c) return 1; return 2.5;`).
			if !checkTypes(f.Return, rt) {
				r.yy.Errorf(E7046, "internal error: a lowering gave %s() a %v return, declared %v", f.Name, rt, f.Return)
			}
			return false
		})
		return false
	})
}

func (s *Script) CheckErrors() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.checkErrorsIn(s)
}

// checkErrorsIn is CheckErrors on the subtree n; UnsealBlocks asks it of each
// `${ }$` block, which CheckErrors could not see.
func (s *Script) checkErrorsIn(n Node) {
	n.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if c, ok := n.(*Call); ok && c.Name == "$error" {
			c.yy.Errorf(E9999, "%s", c.Parameters[0].(*StringConstant).Val)
		}
		return true
	})
}

// CheckWarns collects every $warn() directive that survived dead-code
// elimination, records its message for emission as a comment ahead of the
// generated code, and removes the directive from the tree.  Duplicate
// messages (e.g. from inlined clones) are recorded once.  In the optimized
// path this runs after $used resolution, so a $warn inside an unused
// guarded feature stays silent; under #pragma no-optimize nothing is
// elided, so every $warn fires (Translate calls this directly there).
func (s *Script) CheckWarns() {
	defer s.TraceIn()()
	s.checkWarnsIn(s, map[string]bool{})
}

// checkWarnsIn is CheckWarns on the subtree n; see checkErrorsIn.
func (s *Script) checkWarnsIn(n Node, seen map[string]bool) {
	n.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		st, ok := n.(*AStatement)
		if !ok {
			return true
		}
		c, ok := st.Node.(*Call)
		if !ok || c.Name != "$warn" {
			return true
		}
		msg := fmt.Sprintf("%s:%d: %s", c.yy.file, c.yy.line, c.Parameters[0].(*StringConstant).Val)
		if !seen[msg] {
			seen[msg] = true
			s.lexer.Warnf(W9201, "%s", msg)
		}
		// EmptyStatement (prints ";"), NOT NoStatement (prints nothing).  As the
		// sole BRACELESS body of an if/while/for, a statement that prints
		// nothing leaves a dangling header that captures whatever follows:
		//
		//	if (g) $warn("dep");        ->  if (g)
		//	llOwnerSay("reached");          llOwnerSay("reached");
		//
		// which SL compiles happily -- so `reached` became conditional and was
		// LOST, and the loop form ran the next statement twice.  A null
		// statement keeps the shape correct.
		//
		// It is not always free: `if (g) $warn("dep");` emits `if (g) { }`,
		// an empty branch the elision passes do not currently remove.  A few
		// bytes of dead branch is the right trade against silently moving a
		// statement into or out of a conditional.
		Replace(n, &EmptyStatement{yy: n.YY()})
		return true
	})
}

// RejectErrorsNoOpt rejects every $error() directive when optimization is
// disabled.  $error is an assertion for code the optimizer must prove
// unreachable (it fires only for a call that survives dead-code elimination);
// with no optimizer to fold the guarding branch away it cannot work as
// intended, so using it under #pragma no-optimize is itself an error.  Without
// this the raw $error(...) node leaks into the emitted LSL and trips the
// standard-mode re-parse guard with a confusing internal error instead.
func (s *Script) RejectErrorsNoOpt() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if c, ok := n.(*Call); ok && c.Name == "$error" {
			c.yy.Errorf(E4006, "$error requires optimization; it cannot be used under #pragma no-optimize")
		}
		return true
	})
}

// CheckGlobalConstants reports any global VariableDecl whose initializer
// did not fold to a compile-time constant.  Initializers are stored
// as-is by the parser and reduced by the optimizer (foldConstCall,
// constEval, CheckVars constant propagation, ...); anything that
// survives those passes is genuinely non-constant.
func (s *Script) CheckGlobalConstants() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		decl, ok := g.(*VariableDecl)
		if !ok {
			continue
		}
		if e, isElider := g.(Elider); isElider && e.IsElided() {
			continue
		}
		if decl.Value == nil {
			continue // uninitialized -- defaulted at runtime
		}
		if isConstant(decl.Value) {
			continue
		}
		// constEval handles a few shapes (Prefix, CompoundExpression,
		// Binop, Typecast, vector field access) that isConstant rejects.
		if v := constEval(decl.Value); v != nil && isConstant(v) {
			decl.Value = v
			continue
		}
		decl.Value.YYp().Errorf(E3007, "%s not assigned constant value", decl.Name)
	}
}

// CheckGlobalInitLiterals reports a global initializer holding a value that
// has no LSL literal spelling, which today means exactly one value: NaN.
//
// SL's grammar for a global initializer admits a literal, a name, a negated
// numeric literal, and an aggregate of those -- a cast is `ERROR : Syntax
// error` (measured, test-global-init-infinity).  An infinity survives that
// grammar because an overflowing decimal literal is one (FloatConstant.String
// prints infiniteFloatLiteral there), but no literal denotes a NaN, so a
// NaN-valued global cannot be emitted at all: printing the (float)"nan" cast
// gives the author bytes SL refuses at exit 0, which is the defect this pass
// exists to prevent (T26).
//
// Only a source-level cast can produce one -- constant folding refuses to
// produce a non-finite value (nonFiniteAsFloat32), and standard mode has
// already refused the cast with E5002 -- so this fires only for eLSL input
// like `float f = (float)"nan";`.
//
// `$NaN` does NOT reach here and must not: it is not a literal but a read of a
// global elslc assigns at init time (nonfinite.go), so the initializer this pass
// sees is an LValue and the NaN never exists at compile time at all.  That is
// what the remedy names -- the hand-written cast stays refused, because the text
// SL would get back is still a syntax error, and `$NaN` is the spelling that
// works.
//
// It runs after Translate and after Optimize (see yyLex.optimize), because the
// NaN only becomes visible once the initializer has been folded to a constant,
// and it must run on the --noopt path too: that path emits the same global.
// Unlike the passes Optimize drives it does NOT bailOnFailure: it is called
// from yyLex.optimize, outside the recover that turns a bail back into a
// reported error, so a bail here would escape as a panic.  Its caller tests
// lex.fatal on the next line instead.
func (s *Script) CheckGlobalInitLiterals() {
	defer s.TraceIn()()
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		decl, ok := g.(*VariableDecl)
		if !ok || decl.Value == nil {
			continue
		}
		if e, isElider := g.(Elider); isElider && e.IsElided() {
			continue
		}
		// One report per declaration: a `list L = [(float)"nan",
		// (float)"nan"];` has one thing wrong with it and one remedy.
		reported := false
		decl.Value.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			f, ok := n.(*FloatConstant)
			if reported || !ok || !math.IsNaN(f.Val) {
				return true
			}
			reported = true
			f.YYp().Errorf(E3034, "%s: NaN cannot be represented as a global initializer -- LSL has no NaN literal; write %s, which elslc assigns at state_entry", decl.Name, nanKeyword)
			return true
		})
	}
}

// blockTail returns a block's last statement that emits something, or nil if it
// has none.  Two kinds do not.  A NoStatement (its String() is "") is what
// dead-code elision leaves for an unreachable statement -- e.g. Sweep replacing
// the trailing `return 0` after an always-true `if` whose body returns.  An
// AStatement whose Node is nil is an elided one.  Such a placeholder can be the
// last element of a block yet contribute nothing to the emitted code, so the
// terminating-statement analyses must look past it: returns() (elslc's own
// return-path check) would otherwise reject a valid program (R1), and
// stmtTerminates() (the model of SL's syntactic all-paths-return check) would
// otherwise append a dead `return` that SL flags as unreachable code.  The
// statement grammar wraps each statement in an *AStatement, so unwrap before
// testing the node kind.
func blockTail(t *Block) Statement {
	for i := len(t.Statements) - 1; i >= 0; i-- {
		st := t.Statements[i]
		n := Node(st)
		if a, ok := st.(*AStatement); ok {
			if a.Node == nil {
				continue // elided; prints nothing
			}
			n = a.Node
		}
		if _, ok := n.(*NoStatement); ok {
			continue
		}
		return st
	}
	return nil
}

func returns(n Node) bool {
	if n == nil {
		return false
	}
	switch t := n.(type) {
	case *Return:
		return true
	case *Jump:
		// An unconditional jump transfers control away, so this path does not
		// fall off the end without returning.  Tail-recursion elimination turns
		// "return f(...)" into "<reassign params>; jump top", and a user goto
		// can do the same; either way the jump terminates the path here.
		//
		// NOTE this is the OPPOSITE of stmtTerminates (cilcost.go), and both
		// are correct: returns() models what actually happens at runtime, so
		// elslc does not reject a program that is fine; stmtTerminates
		// models SL's purely syntactic check, which does not follow jumps.  The
		// gap between them is real output SL refuses, and closing it is
		// TerminateFallThroughFunctions' whole job -- so keep the two separate.
		return true
	case *Block:
		if tail := blockTail(t); tail != nil {
			return returns(tail)
		}
		return false
	case *If:
		return returns(t.Body) && returns(t.Else)
	case *Do:
		// A do-while body runs at least once, so a body that returns returns.
		return returns(t.Body) && !loopBreaksOut(t.Body, t.Label)
	case *While:
		// A while body can run zero times: `while (x) { return 1; }` falls
		// off the end when x is 0, so a return in the body is a return on
		// every path only when the condition is a constant true and the body
		// is therefore entered.  Counting every while (G5.4) let the x form
		// through, and TerminateFallThroughFunctions then appended a `return
		// 0;` the author never wrote.  (Second Life refuses both forms -- its
		// check does not look at loops at all, see stmtTerminates -- and so
		// does #pragma standard; this is the eLSL rule, which accepts only
		// what cannot fall off the end at runtime.)
		return loopCondAlwaysTrue(t.Expr) && returns(t.Body) && !loopBreaksOut(t.Body, t.Label)
	case *For:
		// As *While: the body runs only if the condition holds on entry.
		return loopCondAlwaysTrue(t.Expr2) && returns(t.Body) && !loopBreaksOut(t.Body, t.Label)
	case *AStatement:
		return returns(t.Node)
	case *Sealed:
		return returns(t.body)
	}
	return false
}

// loopCondAlwaysTrue reports whether a while or for condition is a constant
// true, so that the loop body is certain to run.  (LSL has no `for (;;)`: the
// condition is required.)  A for condition may still be the one-element
// ExprList the parser builds for a clause.
func loopCondAlwaysTrue(cond Expression) bool {
	if el, ok := cond.(*ExprList); ok {
		return len(el.Exprs) == 1 && isTrue(el.Exprs[0])
	}
	return cond != nil && isTrue(cond)
}

// loopBreaksOut reports whether a loop body can leave the loop without
// returning: FixBreaks has by now turned each $break into a jump to the loop's
// Label, and returns() counts any jump as terminating its path -- right for a
// backward jump, wrong for one that lands just past the loop and so falls off
// the end of the function.
func loopBreaksOut(body Node, label string) bool {
	if label == "" || body == nil {
		return false
	}
	found := false
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if j, ok := n.(*Jump); ok && j.Name == label {
			found = true
		}
		return !found
	})
	return found
}

func checkTypes(dst, src KeyWord) bool {
	if dst == src {
		return true
	}
	// check for things we can auto-typecast
	switch dst {
	case FLOAT:
		switch src {
		case INTEGER:
		case CONST:
		default:
			return false
		}
		return true
	case INTEGER:
		switch src {
		case CONST:
		default:
			return false
		}
		return true
	case STRING:
		switch src {
		case LLKEY:
		default:
			return false
		}
		return true
	case LLKEY:
		return src == STRING
	}
	return false
}

// allowedOps maps operations to result values or 0
// if the operation is not allowed.
// Unary operations have 0 as the third int.
//
// The unary rows -- the ones with 0 as the third int -- are Second Life's rule
// as measured live 2026-08-03 (C19), a matrix of seven types by seven
// prefix/postfix operators: SL takes `++`/`--` on integer and float, `~` and
// `!` on integer, and unary `-` on integer, float, vector and rotation, and
// answers "ERROR : Type mismatch" at the operator for every other combination.
// checkUnaryOperand is what consults them; before it existed the rows were
// dead, so every one of the 34 refused cells was printed as written.
//
// Two rows here are not reachable from the grammar and are kept only so the
// table stays a complete statement of the rule: there is no unary `+`, and `#n`
// (the mask operator) is built as `1 << n`, a *Binop.
var allowedOps = map[[3]KeyWord]KeyWord{
	[3]KeyWord{'!', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{'#', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{'%', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'%', VECTOR, VECTOR}:                VECTOR,
	[3]KeyWord{'&', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'*', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'*', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'*', FLOAT, VECTOR}:                 VECTOR,
	[3]KeyWord{'*', INTEGER, FLOAT}:                FLOAT,
	[3]KeyWord{'*', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'*', INTEGER, VECTOR}:               VECTOR,
	[3]KeyWord{'*', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'*', VECTOR, FLOAT}:                 VECTOR,
	[3]KeyWord{'*', VECTOR, INTEGER}:               VECTOR,
	[3]KeyWord{'*', VECTOR, QUATERNION}:            VECTOR,
	[3]KeyWord{'*', VECTOR, VECTOR}:                FLOAT, // dot product
	[3]KeyWord{'+', FLOAT, 0}:                      FLOAT,
	[3]KeyWord{'+', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'+', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'+', FLOAT, LIST}:                   LIST, // scalar prepend, like every other T+LIST
	[3]KeyWord{'+', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{'+', INTEGER, FLOAT}:                FLOAT,
	[3]KeyWord{'+', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'+', INTEGER, LIST}:                 LIST,
	[3]KeyWord{'+', LIST, FLOAT}:                   LIST,
	[3]KeyWord{'+', LIST, INTEGER}:                 LIST,
	[3]KeyWord{'+', LIST, LIST}:                    LIST,
	[3]KeyWord{'+', LIST, LLKEY}:                   LIST,
	[3]KeyWord{'+', LIST, QUATERNION}:              LIST,
	[3]KeyWord{'+', LIST, STRING}:                  LIST,
	[3]KeyWord{'+', LIST, VECTOR}:                  LIST,
	[3]KeyWord{'+', LLKEY, LIST}:                   LIST,
	[3]KeyWord{'+', QUATERNION, LIST}:              LIST,
	[3]KeyWord{'+', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'+', STRING, LIST}:                  LIST,
	[3]KeyWord{'+', STRING, STRING}:                STRING,
	[3]KeyWord{'+', VECTOR, LIST}:                  LIST,
	[3]KeyWord{'+', VECTOR, VECTOR}:                VECTOR,
	[3]KeyWord{'-', FLOAT, 0}:                      FLOAT,
	[3]KeyWord{'-', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'-', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'-', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{'-', INTEGER, FLOAT}:                FLOAT,
	[3]KeyWord{'-', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'-', QUATERNION, 0}:                 QUATERNION, // -r negates every component
	[3]KeyWord{'-', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'-', VECTOR, 0}:                     VECTOR, // -v negates every component
	[3]KeyWord{'-', VECTOR, VECTOR}:                VECTOR,
	[3]KeyWord{'.', QUATERNION, FLOAT}:             FLOAT,
	[3]KeyWord{'.', VECTOR, FLOAT}:                 FLOAT,
	[3]KeyWord{'/', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'/', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'/', INTEGER, FLOAT}:                FLOAT,
	[3]KeyWord{'/', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'/', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'/', VECTOR, FLOAT}:                 VECTOR,
	[3]KeyWord{'/', VECTOR, INTEGER}:               VECTOR,
	[3]KeyWord{'/', VECTOR, QUATERNION}:            VECTOR,
	[3]KeyWord{'<', FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{'<', FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{'<', INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{'<', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'=', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'=', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'=', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'=', LIST, LIST}:                    LIST,
	[3]KeyWord{'=', LLKEY, LLKEY}:                  LLKEY,
	[3]KeyWord{'=', LLKEY, STRING}:                 LLKEY,
	[3]KeyWord{'=', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'=', STRING, LLKEY}:                 STRING,
	[3]KeyWord{'=', STRING, STRING}:                STRING,
	[3]KeyWord{'=', VECTOR, VECTOR}:                VECTOR,
	[3]KeyWord{'>', FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{'>', FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{'>', INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{'>', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'^', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'|', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'~', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{ADD_ASSIGN, FLOAT, FLOAT}:           FLOAT,
	[3]KeyWord{ADD_ASSIGN, FLOAT, INTEGER}:         FLOAT,
	[3]KeyWord{ADD_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{ADD_ASSIGN, LIST, FLOAT}:            LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, INTEGER}:          LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, LIST}:             LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, LLKEY}:            LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, QUATERNION}:       LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, STRING}:           LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, VECTOR}:           LIST,
	[3]KeyWord{ADD_ASSIGN, QUATERNION, QUATERNION}: QUATERNION,
	[3]KeyWord{ADD_ASSIGN, STRING, STRING}:         STRING,
	[3]KeyWord{ADD_ASSIGN, VECTOR, VECTOR}:         VECTOR,
	[3]KeyWord{AND_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{BOOLEAN_AND, INTEGER, INTEGER}:      INTEGER,
	[3]KeyWord{BOOLEAN_OR, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{DEC_OP, FLOAT, 0}:                   FLOAT,
	[3]KeyWord{DEC_OP, INTEGER, 0}:                 INTEGER,
	[3]KeyWord{DIV_ASSIGN, FLOAT, FLOAT}:           FLOAT,
	[3]KeyWord{DIV_ASSIGN, FLOAT, INTEGER}:         FLOAT,
	[3]KeyWord{DIV_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{DIV_ASSIGN, QUATERNION, QUATERNION}: QUATERNION,
	[3]KeyWord{DIV_ASSIGN, VECTOR, FLOAT}:          VECTOR, // v /= scalar scales
	[3]KeyWord{DIV_ASSIGN, VECTOR, INTEGER}:        VECTOR,
	[3]KeyWord{DIV_ASSIGN, VECTOR, QUATERNION}:     VECTOR, // v /= r rotates v
	[3]KeyWord{EQ, FLOAT, FLOAT}:                   INTEGER,
	[3]KeyWord{EQ, FLOAT, INTEGER}:                 INTEGER,
	[3]KeyWord{EQ, INTEGER, FLOAT}:                 INTEGER,
	[3]KeyWord{EQ, INTEGER, INTEGER}:               INTEGER,
	[3]KeyWord{EQ, LIST, LIST}:                     INTEGER,
	[3]KeyWord{EQ, LLKEY, LLKEY}:                   INTEGER,
	[3]KeyWord{EQ, LLKEY, STRING}:                  INTEGER,
	[3]KeyWord{EQ, QUATERNION, QUATERNION}:         INTEGER,
	[3]KeyWord{EQ, STRING, LLKEY}:                  INTEGER,
	[3]KeyWord{EQ, STRING, STRING}:                 INTEGER,
	[3]KeyWord{EQ, VECTOR, VECTOR}:                 INTEGER,
	[3]KeyWord{GEQ, FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{GEQ, FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{GEQ, INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{GEQ, INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{INC_OP, FLOAT, 0}:                   FLOAT,
	[3]KeyWord{INC_OP, INTEGER, 0}:                 INTEGER,
	[3]KeyWord{LEQ, FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{LEQ, FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{LEQ, INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{LEQ, INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{LSHIFT_ASSIGN, INTEGER, INTEGER}:    INTEGER,
	[3]KeyWord{MOD_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{MOD_ASSIGN, VECTOR, VECTOR}:         VECTOR, // v %= v2 cross product
	[3]KeyWord{MUL_ASSIGN, FLOAT, FLOAT}:           FLOAT,
	[3]KeyWord{MUL_ASSIGN, FLOAT, INTEGER}:         FLOAT,
	[3]KeyWord{MUL_ASSIGN, INTEGER, FLOAT}:         FLOAT, // i *= f: i gets (integer)(f*i), but SL types the expression float (measured; see intmulfloat.go)
	[3]KeyWord{MUL_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{MUL_ASSIGN, QUATERNION, QUATERNION}: QUATERNION,
	[3]KeyWord{MUL_ASSIGN, VECTOR, FLOAT}:          VECTOR,
	[3]KeyWord{MUL_ASSIGN, VECTOR, INTEGER}:        VECTOR,
	[3]KeyWord{MUL_ASSIGN, VECTOR, QUATERNION}:     VECTOR,
	[3]KeyWord{NEQ, FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{NEQ, FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{NEQ, INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{NEQ, INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{NEQ, LIST, LIST}:                    INTEGER,
	[3]KeyWord{NEQ, LLKEY, LLKEY}:                  INTEGER,
	[3]KeyWord{NEQ, LLKEY, STRING}:                 INTEGER,
	[3]KeyWord{NEQ, QUATERNION, QUATERNION}:        INTEGER,
	[3]KeyWord{NEQ, STRING, LLKEY}:                 INTEGER,
	[3]KeyWord{NEQ, STRING, STRING}:                INTEGER,
	[3]KeyWord{NEQ, VECTOR, VECTOR}:                INTEGER,
	[3]KeyWord{OR_ASSIGN, INTEGER, INTEGER}:        INTEGER,
	[3]KeyWord{RSHIFT_ASSIGN, INTEGER, INTEGER}:    INTEGER,
	[3]KeyWord{SHIFT_LEFT, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{SHIFT_RIGHT, INTEGER, INTEGER}:      INTEGER,
	[3]KeyWord{SUB_ASSIGN, FLOAT, FLOAT}:           FLOAT,
	[3]KeyWord{SUB_ASSIGN, FLOAT, INTEGER}:         FLOAT,
	[3]KeyWord{SUB_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{SUB_ASSIGN, QUATERNION, QUATERNION}: QUATERNION,
	[3]KeyWord{SUB_ASSIGN, VECTOR, VECTOR}:         VECTOR,
	[3]KeyWord{XOR_ASSIGN, INTEGER, INTEGER}:       INTEGER,
}

// unaryOperandTypes names, for each unary operator, the operand types Second
// Life accepts -- the "requires ..." clause of checkUnaryOperand's message.
// allowedOps is the membership test; this map only supplies the wording, and
// the two have to agree.  An operator absent from here is not governed: `#` is
// lowered to a shift by the grammar and there is no unary `+`.
var unaryOperandTypes = map[KeyWord]string{
	INC_OP: "an integer or float",
	DEC_OP: "an integer or float",
	'~':    "an integer",
	'!':    "an integer",
	'-':    "an integer, float, vector or rotation",
}

// notPrefixLowered reports whether lowerNotPrefix has a comparison lowering for
// `!` on an operand of type t.  These four are eLSL's extension of `!` past
// SL's integer-only rule, and accepting them still emits legal LSL because the
// operand is rewritten into a comparison against the type's zero value --
// `s == ""`, `l == []`, `v == <0,0,0>`, `r == <0,0,0,1>`.
//
// float and key are deliberately absent.  A float HAS a comparison form, but
// `&&` and `||` refuse a float operand too -- ToBool has no FLOAT arm, so
// `f && 1` is "float && integer: invalid type combination" -- and `!` matching
// them is worth more than the extra cell.  A key's truth in SL is "a valid
// non-null UUID", measured, so no comparison expresses it at all.
//
// DEFENSIVE, and known to be: both paths into CheckUndefined lower these four
// first -- Rewrite in the optimize loop, LowerNotPrefixes in Translate's
// no-optimize block -- so a `!` on one of them should never arrive here, and
// deleting this guard does not turn any test red.  It stays because the failure
// it prevents is the worse kind: if a lowering is ever skipped (a Replace that
// does not take, a path added later that checks before it lowers) the result
// with the guard is a missed diagnostic, and without it a refusal of a working
// script.
func notPrefixLowered(t KeyWord) bool { return toBoolCoerces(t) }

// innerNotOfFloat reports whether t is the INNER `!` of the `!(!f)` pair that
// lowerNotPrefix rewrites WHOLE into `f != 0`.  That inner `!` never reaches the
// output, so refusing it refuses a form eLSL accepts and emits legal LSL for --
// `test-unary-operand-types: a double not of a float lowers instead of being
// refused` pins it.
//
// notPrefixLowered cannot answer this one, because it takes a TYPE and the
// answer here depends on the node: `!f` on its own has no lowering and is
// rightly refused, and only the enclosing `!` gives it one.
//
// Only CheckAsWritten has to ask.  Both transforming walks lower first, so by
// the time they check there is no inner `!` left to find -- which is exactly why
// the type-only guard was enough until a walk ran BEFORE the lowering.  The
// operand test mirrors lowerNotPrefix's first arm, unwrapExpr included, so the
// two agree about which pairs are lowered.
func innerNotOfFloat(t *Prefix) bool {
	if t.Op != '!' || t.Right == nil || t.Right.GetType() != FLOAT {
		return false
	}
	p := t.Parent()
	for {
		ce, ok := p.(*CompoundExpression)
		if !ok {
			break
		}
		p = ce.Parent()
	}
	outer, ok := p.(*Prefix)
	return ok && outer.Op == '!' && unwrapExpr(outer.Right) == Expression(t)
}

// checkUnaryOperand reports a unary operator applied to an operand type Second
// Life refuses.  Nothing consulted allowedOps' unary rows before this, so the
// expression was printed as written: elslc exited 0 and SL then answered
// "ERROR : Type mismatch" at the operator, with nothing in elslc's output to
// point at (C17, C19).
//
// It is deliberately the operand EXPRESSION's type, not the base variable's:
// `++v.x` is an increment of a float and SL accepts it, measured.
func checkUnaryOperand(yy *yySymType, op KeyWord, operand Expression) {
	want, governed := unaryOperandTypes[op]
	if !governed || operand == nil {
		return
	}
	t := operand.GetType()
	if t == 0 {
		// Void or not yet resolved.  The return-type and name checks say
		// something more useful about those than this message would.
		return
	}
	if allowedOps[[3]KeyWord{op, t, 0}] != 0 {
		return
	}
	if op == '!' && notPrefixLowered(t) {
		return
	}
	name := op.String()
	if op == '-' {
		// "- requires ..." reads as the binary operator; say which one.
		name = "unary -"
	}
	// Name a remedy where one exists.  For `++`/`--`/`~`/unary `-` there is
	// none to name: the operation has no meaning on the operand's type.
	hint := ""
	switch {
	case op == '!' && t == FLOAT:
		hint = fmt.Sprintf("; write (%v == 0.0) to test a float for zero", operand)
	case op == '!' && t == LLKEY:
		hint = fmt.Sprintf("; a key's truth is `a valid non-null UUID', which no comparison expresses"+
			" -- test it as `if (%v)' and swap the branches", operand)
	}
	// "a" is always right here: the only types that reach this point are
	// float, string, key, list, vector and rotation -- integer is accepted by
	// every operator in the map.
	yy.Errorf(E3025, "%s requires %s operand, not a %v%s", name, want, t, hint)
}

// CheckUndefined checks for undefined variables and functions as well as type
// mismatches.
// coerceStringConcat materializes eLSL's implicit conversion to string in a
// concatenation: `"n=" + count` becomes `"n=" + (string)count`.
//
// changed reports whether t was rewritten; handled reports whether this
// function took responsibility for t, so the caller must not also emit its
// generic "invalid type combination" error.
//
// LSL itself has no such conversion, so outside standard mode this is a
// REQUIRED lowering, not an optimization -- the cast has to appear in the
// emitted source or the SL compiler rejects it with "Type mismatch".  The only
// walk that performs it is CheckUndefined's, and CheckUndefined normally runs
// only from Optimize(), which #pragma no-optimize / --noopt skip -- so
// Translate's no-optimize block calls CheckUndefined directly, for this
// lowering as much as for the checks (see optimize.go).  --pp is the one path
// that still emits `"n=" + count` verbatim: it returns before Translate
// entirely, and is documented as a formatter that does not type-check.
//
// In STANDARD mode the implicit conversion is refused instead of lowered.
// Standard mode's whole purpose is to reject the eLSL enhancements, and this
// is one of them -- it just happens to be a semantic rather than a syntactic
// one, so the lexer's $-keyword and #-directive gates never see it.
func coerceStringConcat(t *Binop) (changed, handled bool) {
	other := stringConcatExtension(t)
	if other == nil {
		return false, false
	}
	lt := t.Left.GetType()
	if t.yy.lex != nil && t.yy.lex.standard() {
		// A FALLBACK, like fixBoolBinop's: CheckStandardCoercions refuses this
		// from Translate, over the tree as parsed, which is the refusal a --std
		// user gets.  This one can still fire on a Binop synthesized after that
		// check ran.
		refuseStringConcatExtension(&t.yy, other)
		return false, true
	}
	tc := &Typecast{parent: t, yy: other.YY(), Type: STRING, Value: other}
	other.SetParent(tc)
	if lt == STRING {
		t.Right = tc
	} else {
		t.Left = tc
	}
	return true, true
}

// stringConcatExtension returns the non-string operand of a `+` that eLSL
// converts to string implicitly, or nil when the node is not that shape --
// which includes `string + string`, whose allowedOps row makes it plain LSL.
// The membership test for the lowering AND for the standard-mode refusal, so
// that the two cannot disagree about which concatenations are an extension.
func stringConcatExtension(t *Binop) Expression {
	if t.Op != '+' || t.Left == nil || t.Right == nil {
		return nil
	}
	lt, rt := t.Left.GetType(), t.Right.GetType()
	if allowedOps[[3]KeyWord{t.Op, lt, rt}] != 0 {
		return nil
	}
	switch KeyWord(STRING) {
	case lt:
		return t.Right
	case rt:
		return t.Left
	}
	return nil
}

// refuseStringConcatExtension reports eLSL's implicit string conversion under
// #pragma standard.  The one E3008 origin; see refuseBoolExtension for why the
// diagnostic has to be raised from a single place.
func refuseStringConcatExtension(yy *yySymType, other Expression) {
	yy.Errorf(E3008, "implicit conversion of %v to string is an eLSL extension: "+
		"use an explicit (string) cast in standard mode", other.GetType())
}

// CheckAsWritten refuses, over the tree AS PARSED, everything CheckUndefined
// refuses about source the author wrote.  It runs from Translate, in every mode,
// and it is the same move C13 made for CheckStandardCoercions -- see
// Documentation/OptimizerSafety.md 6a-bis.
//
// CheckUndefined itself cannot be that check, because it runs from inside the
// optimize loop and so can only report on what the folds and the elision passes
// have left in front of it.  Three measured instances, all of them exit 0 by
// default and exit 1 under --noopt for a program Second Life refuses:
//
//	integer b = 1.0;		a fold narrows the initializer (C24)
//	g() { integer x = "s"; }	nobody calls g, so g is elided (C25)
//	float f = 1.5; ~f;		a dead expression statement is elided (6a-bis)
//
// SL type-checks all three -- dead code included, measured against C13 -- so the
// refusals are ones SL makes and elslc did not.  `integer b = 1.0;` and
// `integer b = 1.5;` are both "Type mismatch" in world, measured 2026-08-04,
// which is what settles the direction: --noopt was right.
//
// It is the DIAGNOSTIC half only.  CheckUndefined also performs two rewrites --
// the implicit `(string)` cast in a concatenation and the `_ListIndex`
// substitution -- and those must not happen here: the first is a required
// LOWERING whose place is the transforming walk (Optimize's loop, or Translate's
// no-optimize block), and doing either from a conformance check would make this
// pass one of the things it exists to run ahead of.  checkUndefinedNode's
// `lower` parameter is that split, and sharing the body is what keeps the two
// halves from drifting apart -- and keeps each diagnostic code at the one call
// site TestDiagnosticCodes requires.
//
// Running twice is harmless, and that is why this is an ADDITION rather than a
// move.  Every Errorf sets lex.fatal, bailOnFailure turns that into a bail, and
// lex.optimize() returns without calling Optimize when Translate fails -- so
// when this walk reports, the loop's CheckUndefined never runs, and when it does
// not report there is nothing to report twice.  A move instead would stop the
// loop's walk seeing what AutoInline and the other synthesizing passes build,
// which is a regression in the opposite direction and one the suite would not
// show.
//
// What it must NOT do is refuse an eLSL extension that a later pass lowers into
// legal LSL: the operands of `&&`, `||` and `!` (fixBoolBinop / fixNotPrefix)
// and the non-string side of a concatenation (coerceStringConcat) only look
// like integers and strings to these checks once that lowering has run.  That is
// the coupling 6a records -- "a new path that type-checks before it lowers
// reintroduces the bug in the opposite direction" -- and this IS such a path, so
// the three exemptions below are load-bearing, not defensive.  In standard mode
// there is no lowering and the extension is refused outright, but by
// CheckStandardCoercions, which has already run and named its own remedy.
func (s *Script) CheckAsWritten() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		return s.checkUndefinedNode(n, false)
	})
}

func (s *Script) CheckUndefined() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		return s.checkUndefinedNode(n, true)
	})
}

// checkUndefinedNode is the walk body shared by CheckUndefined and
// CheckAsWritten.
//
// lower says whether this walk may REWRITE what it finds.  It is true for
// CheckUndefined, which runs after the lowerings and is allowed to perform two
// of its own, and false for CheckAsWritten, which runs before them and must
// neither rewrite nor refuse what they will fix.  Nothing else differs: every
// diagnostic below is made by both walks, on purpose.
func (s *Script) checkUndefinedNode(n Node, lower bool) bool {
	if n.YYp().lex == nil {
		s.yy.Errorf(E7012, "%d: %T s has no lexor", n.YYp().line, n)
		return false
	}
	switch t := n.(type) {
	case *Call:
		src := t.yy.Lookup(t.Name)
		if src == nil {
			t.yy.Errorf(E1006, "%s: undefined", t.Name)
			return true
		}
		f, ok := src.Node.(*Function)
		if !ok {
			t.yy.Errorf(E1007, "call of non-function %s", t.Name)
			return true
		}
		if len(t.Parameters) != len(f.Parameters) {
			t.yy.Errorf(E2002, "%s takes %d parameters, passed %d", t.Name, len(f.Parameters), len(t.Parameters))
			return true
		}
		if t.Name == "_ListIndex" && len(t.Parameters) == 2 {
			// integer ListIndex(list array, any pattern);
			if !lower {
				// The substitution below is what decides which signature this
				// call is checked against, so a walk that may not perform it
				// has no business checking the arguments either.  The name and
				// arity checks above have already run, which is everything
				// there is to say about the call as the author wrote it.
				return true
			}
			t.Name = "llListFindList"
			pattern := t.Parameters[1]
			if _, ok := pattern.(*List); !ok {
				list := &List{
					parent: t,
					yy:     t.YY(),
					Exprs:  []Expression{pattern},
				}
				pattern.SetParent(list)
				t.Parameters[1] = list
				s.changed = true
			}
			// Now relook us up as llListFindList.
			src = t.yy.Lookup(t.Name)
			if src == nil {
				t.yy.Errorf(E1008, "%s: undefined", t.Name)
				return true
			}
			f, ok = src.Node.(*Function)
			if !ok {
				t.yy.Errorf(E1009, "call of non-function %s", t.Name)
				return true
			}
			t.Source = src
		}
		for i, g := range t.Parameters {
			w := f.Parameters[i]
			switch {
			case g == nil:
				t.yy.Errorf(E7013, "%s parameter %d is nil", t.Name, i)
			case w == nil:
				t.yy.Errorf(E7014, "%s function parameter %d is nil", f.Name, i)
			case w.Type == VOID:
				// A void can take on any value
			case !lower && g.GetType() == 0:
				// An argument with no type YET.  `llOwnerSay("i=" + cnt)` is
				// the common one: Binop.GetType is allowedOps' cell, and the
				// cell for `string + integer` is empty precisely because the
				// lowering has not run -- so the argument reads as void and
				// the honest-looking message would be
				// "llOwnerSay parameter `string msg' passed void".  The
				// transforming walk sees the (string) cast (depth-first: the
				// operand is coerced before its call is checked) and reports
				// the ones that really are untyped.
			case !checkTypes(w.Type, g.GetType()):
				t.yy.Errorf(E2003, "%s parameter `%v %s' passed %v %v", t.Name, w.Type, w.Name, g.GetType(), t.yy.nanExpr(g))
			}
		}
	case *VariableDecl:
		if t.Value != nil && t.Type != 0 {
			vt := t.Value.GetType()
			if vt != 0 && !checkTypes(t.Type, vt) {
				t.yy.Errorf(E2004, "%v initialized with %v: type mismatch", t.Type, vt)
			}
		}
	case *Binop:
		if t.Left == nil || t.Right == nil {
			return true
		}
		if assignment[t.Op] && isLiteralConstant(t.Left) {
			// A constant on the left of an assignment can only come from
			// substituting a named constant (PI, TRUE, ZERO_VECTOR, ...);
			// the grammar rejects a bare literal like `5 = 3` outright.
			// Report it clearly instead of letting "3.14159 = 4.0" fall
			// through to the re-parse safety net as an internal error.
			t.yy.Errorf(E3009, "cannot assign to a constant")
			return true
		}
		lt, rt := t.Left.GetType(), t.Right.GetType()
		if allowedOps[[3]KeyWord{t.Op, lt, rt}] == 0 {
			if !lower {
				// Both of these are eLSL extensions with a lowering that has
				// not run yet -- `"n=" + count` becomes `"n=" + (string)count`
				// and `s && 1` becomes `(s != "") && 1` -- and both are absent
				// from allowedOps precisely BECAUSE the lowered form is what
				// standard LSL accepts.  Refusing them here would reject valid
				// eLSL, which is the C12 failure in a new place.  Standard mode
				// does refuse them, from CheckStandardCoercions, which has
				// already run and says something more specific than E2005.
				if stringConcatExtension(t) != nil || boolBinopExtension(t) != nil {
					return true
				}
			} else if changed, handled := coerceStringConcat(t); handled {
				// In standard mode coerceStringConcat reports its own,
				// more specific error instead of rewriting; either way it
				// owns this node, so skip the generic message below.
				if changed {
					s.changed = true
				}
				return true
			}
			t.yy.Errorf(E2005, "%v %v %v: invalid type combination\n%v", lt, t.Op, rt, t.yy.nanExpr(t.Parent()))
		}
	case *Postfix:
		if (t.Op == INC_OP || t.Op == DEC_OP) && isLiteralConstant(t.Left) {
			t.yy.Errorf(E3010, "cannot %s a constant", incDecVerb(t.Op))
			return true
		}
		checkUnaryOperand(&t.yy, t.Op, t.Left)
	case *Prefix:
		if (t.Op == INC_OP || t.Op == DEC_OP) && isLiteralConstant(t.Right) {
			t.yy.Errorf(E3011, "cannot %s a constant", incDecVerb(t.Op))
			return true
		}
		if !lower && innerNotOfFloat(t) {
			// The one `!` lowering notPrefixLowered cannot express, because it
			// is decided by the node and not by the type -- see innerNotOfFloat.
			return true
		}
		checkUnaryOperand(&t.yy, t.Op, t.Right)
	}
	return true
}

// isLiteralConstant reports whether e is a bare constant literal node.  Such a
// node appears as an assignment or ++/-- target only when a named constant
// (PI, TRUE, ZERO_VECTOR, ...) has been substituted in a write position -- the
// grammar rejects a raw literal like `5 = 3` at parse time.
func isLiteralConstant(e Expression) bool {
	switch e.(type) {
	case *IntConstant, *FloatConstant, *StringConstant, *Vector, *Quaternion, *List:
		return true
	}
	return false
}

func incDecVerb(op KeyWord) string {
	if op == DEC_OP {
		return "decrement"
	}
	return "increment"
}

func isLValue(n Node) bool {
	if v, ok := n.(*VariableDecl); ok {
		return v.Value != nil
	}
	p := n.Parent()
	for p != nil {
		switch t := p.(type) {
		case *Binop:
			if assignment[t.Op] && t.Left == n {
				return true
			}
		}
		p = p.Parent()
	}
	return false
}

func notGlobal(n Node) bool {
	for n != nil {
		switch n.(type) {
		case *Function:
			return true
		case *Event:
			return true
		}
		n = n.Parent()
	}
	return false
}

// SharedNodes reports every AST node that is reachable through more than one
// slot, as "<type> <text>" strings, in the order the walk first meets the
// second reference.  An empty result means the tree really is a tree.
//
// A Node carries a single .parent pointer, so putting one node into two slots
// is a latent miscompile: whichever pass rewrites or reparents it through one
// use silently changes the other, and the damage surfaces far from the cause.
// One instance of that was found by hand (a shared *Node in two grammar slots);
// the literal constructors on yyLex (True, One, ZeroInt, ...) hand out a fresh
// node per call so lowering cannot reintroduce it.
//
// ONE sharing is deliberate and exempt: a one-index slice (`a[1]`) stores one
// node in both Slice.Start and Slice.Stop, because `Start == Stop` is how the
// tree says "one index, not a range" and several passes test that pointer
// identity (see the slice rule in grammar.y).  The exemption is exact -- one
// extra reference for the node a one-index *Slice holds -- so a node that is
// ALSO reachable from a third slot is still reported.
//
// This is a diagnostic for tests -- the test harness runs it over every case in
// test_cases -- not a pass: it allocates a set the size of the tree, and a
// violation is a compiler bug, never a user error.
func (s *Script) SharedNodes() []string {
	if s == nil {
		return nil
	}
	// The deliberate exemptions, counted rather than flagged, so a node in a
	// one-index slice AND somewhere else still gets reported once.
	allowed := map[Node]int{}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if sl, ok := n.(*Slice); ok && sl.Start != nil && sl.Start == sl.Stop {
			allowed[sl.Start]++
		}
		return true
	})
	seen := map[Node]bool{}
	var shared []string
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if n == nil {
			return true
		}
		if seen[n] {
			if allowed[n] > 0 {
				allowed[n]--
				return false // deliberate; do not walk it twice either
			}
			shared = append(shared, fmt.Sprintf("%T %v", n, n))
			return false // do not walk the shared subtree twice
		}
		seen[n] = true
		return true
	})
	return shared
}

// stmtIsEmpty reports whether st emits no executable code: a null statement, an
// elided one, or a block containing only those.
func stmtIsEmpty(n Node) bool {
	switch t := n.(type) {
	case nil:
		return true
	case *EmptyStatement, *NoStatement:
		return true
	case *Block:
		for _, st := range t.Statements {
			if !stmtIsEmpty(st) {
				return false
			}
		}
		return true
	case *AStatement:
		return t.Node == nil
	}
	return false
}

// ElideEmptyWarnBranches cleans up the `if` statements CheckWarns just emptied.
//
// A `$warn` becomes an EmptyStatement rather than nothing, because as the sole
// BRACELESS body of an if it would otherwise leave a dangling header that
// captures the next statement (see CheckWarns).  That is correct but leaves
// `if (g) { }` behind, and CheckWarns runs after the elision fixpoints, so
// nothing was left to clean it up.
//
// The rules themselves are cleanupIf's, shared with the optimize loop's Rewrite
// walk rather than written a second time here: an emptied branch is an emptied
// branch whichever pass emptied it, and the two copies this pass used to carry
// were the smaller set, so what it shipped was output a SECOND compile changed
// (C72).  cleanupIf carries the side-effect reasoning for each rule.
//
// Runs in the optimize path only.  Under #pragma no-optimize nothing is elided
// by design, and an empty branch there is honest output.
//
// The walk is DepthFirst -- children before parents -- and that ordering is the
// whole reason one walk is enough.  Emptying a branch can only empty the branch
// that CONTAINS it, never a sibling and never one already visited, so a nested
// `if (g) if (g) $warn(...)` collapses bottom-up in a single traversal: the
// inner `if` becomes an EmptyStatement while the outer one is still unvisited,
// and the outer then sees an empty body.  Visiting parents first (as this did)
// leaves `if (g) { }` behind, because the outer `if` is judged before the inner
// one has gone.  Iterating the pass to a fixpoint would also work but costs a
// full extra traversal per level of nesting to reach the same answer.
func (s *Script) ElideEmptyWarnBranches() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if t, ok := n.(*If); ok && cleanupIf(t) {
			s.changed = true
		}
		return true
	})
}

// arm64 review probe: unlike E1037, this case is different.
// I expect an error (E1037) will be reported here.

// inOwnDecl reports whether the declaration src names is one of the ancestors
// in chain -- that is, whether a reference with that chain stands inside the
// initializer of the very variable it would bind to.
func inOwnDecl(chain []Node, src *Source) bool {
	vd, ok := src.Node.(*VariableDecl)
	if !ok {
		return false
	}
	for _, anc := range chain {
		if anc == Node(vd) {
			return true
		}
	}
	return false
}
