package script

import "fmt"

// $Inf and $NaN: spellings for the two float values LSL can hold and standard
// LSL cannot write down.
//
// They are spelled with a leading '$' because they are eLSL extensions, and
// with their conventional capitalisation rather than the lower case most other
// eLSL keywords use, because they name VALUES and not syntax: the reader is
// meant to see the IEEE names.  Standard mode never sees either -- getIdentifier
// refuses every '$' word before it gets this far -- and the emitted LSL never
// contains either spelling, so --std output is unaffected.
//
// # $Inf
//
// A plain float literal token.  Nothing downstream needs to know it came from
// `$Inf`: FloatConstant prints an infinity as the overflowing decimal literal
// `1e3000` in every position (types.go, FloatConstant.String) -- a cast is a
// syntax error in a global initializer and merely dearer in a body (C46).
//
// The literal was re-measured in world for this change: `float P = 1e3000;` and
// `float N = -1e3000;` compile as globals and read back "Infinity" and
// "-Infinity" (slprobe, Haut Quai, 2026-08-06).  That is the assumption the
// whole of $Inf rests on, and it holds.
//
// `-$Inf` needs nothing: the grammar's unary-minus fold over a FloatConstant
// negates the value, and IEEE negation of an infinity is exact.
//
// # $NaN
//
// NaN has no literal spelling anywhere in LSL, so there is nothing for
// FloatConstant to print in a global initializer -- which is what
// CheckGlobalInitLiterals refuses with E3034, and must go on refusing for a
// hand-written `(float)"nan"` (T26: the text SL gets back is a syntax error at
// exit 0).
//
// So `$NaN` is not a literal at all.  It is an ALIAS for one synthesized global
// (MAINTAINER, 2026-08-06):
//
//	float __NaN = $no_fold((float)"nan");     // prepended to the globals
//
// and every `$NaN` in the source is a read of that global.  HoistNonConstGlobalInits
// then does the rest of the work, because a non-constant global initializer is
// exactly what it exists to move:
//
//	float g = $NaN;          float __NaN;
//	                    ->   float g;
//	                         default { state_entry() {
//	                             __NaN = (float)"nan";
//	                             g = __NaN;
//	                             ...
//
// Three properties make that work, and each is load-bearing:
//
//   - The $no_fold barrier.  Without it constEval folds `(float)"nan"` to a NaN
//     FloatConstant, the folder propagates that into every reader, and a global
//     initialized from `$NaN` becomes exactly the NaN literal E3034 exists to
//     refuse.  Measured before this change: `float N = (float)"nan"; float g = N;`
//     reports E3034 against g.  NoFold is opaque to all six constant evaluators
//     (optimize-nofold.go), so `__NaN` never has a compile-time value and every
//     read of it survives to runtime.
//
//   - Declaration order.  The decl is PREPENDED, so it is the first hoisted
//     initializer and no user initializer that reads it is a forward reference.
//     That matters beyond tidiness: orderHoistedInits reorders only when it can
//     prove reordering invisible, and refuses (E3014) when a forward reference
//     crosses an initializer with side effects.  Appending would have made every
//     `$NaN` in a global a forward reference and put that refusal one ordinary
//     script away, reported against a name the author never wrote.
//
//   - Costing nothing when unused.  The decl is built only when `$NaN` is
//     actually lexed, so a script that does not mention it is byte-identical in
//     every mode -- including --noopt, which has no elision to fall back on.
//     When it IS mentioned but the use is elided, ordinary global elision takes
//     the decl and its assignment away.
//
// Re-entering `default` re-runs the assignment.  That is harmless: the value
// cannot change, and CheckInit's __init_called guard already covers the case
// where re-entry matters.
const (
	infKeyword = "$Inf"
	nanKeyword = "$NaN"

	// nanGlobalName is the global `$NaN` reads.  It has to be a legal LSL
	// identifier because it is emitted verbatim -- there is no internal-name
	// rewriting for identifiers, as `__init_called` (optimize-init.go) has always
	// shown.  Being spellable is why a script that uses $NaN may not also declare
	// or assign it: see CheckNaNGlobal.
	nanGlobalName = "__NaN"
)

// Naming `$NaN` in a diagnostic (C68, U18).
//
// `$NaN` is an alias, so a diagnostic raised against the substituted read would
// otherwise quote `__NaN`, a name the source does not contain: "consts must be
// constants: __NaN is a variable", "call of non-function __NaN", "jump target
// __NaN is not a label".
//
// The question "is this thing the alias?" is decided by IDENTITY and never by
// matching the text `__NaN`, because the two are not the same question.  The
// script may contain that name for reasons of its own -- a global the author
// declared (which is exactly what E1043 and E1058 report), a string literal, an
// #include path, a directory in the path of the file being compiled -- and
// every one of those must be quoted back the way it was written.  Identity also
// makes the answer independent of WHEN the message was formatted, which matters
// because errors raised during the parse are formatted before the rest of the
// file has been read.
//
// There is exactly one thing to compare against: `$NaN` builds one
// *VariableDecl (x.nanDecl) with one *Source, and every `$NaN` in the source
// binds to it.  So a name is the alias iff it resolves to that Source, and a
// name the author wrote never does.
//
// Each site that reports an identifier or an expression asks for the spelling
// itself, with nanName or nanExpr below; nothing rewrites a formatted message.
// E1058 and E4066 are unaffected: they name both spellings on purpose, as
// deliberate literals, and are not reporting a resolved node at all.

// isNaNAlias reports whether src is the Source of the global `$NaN` aliases.
// False in a script that never wrote `$NaN`, where `__NaN` is an ordinary
// identifier -- the gate CheckNaNGlobal applies, and what keeps elslc idempotent
// on its own output.
func (x *yyLex) isNaNAlias(src *Source) bool {
	return x != nil && x.nanDecl != nil && src != nil && src == x.nanDecl.Source
}

// nanName answers the name a diagnostic should PRINT for an identifier that
// resolved to src: `$NaN` when that is the alias, and the name the author wrote
// otherwise.
//
// src is whatever the reporting site already has -- the Source it looked the
// name up in, or a node's own -- so the rule is "a reference that RESOLVES to
// the alias is spelled `$NaN`".  A name that resolves anywhere else, or nowhere,
// is printed verbatim: a global the author declared, a local that shadows, a
// label, a state, a field.
func (x *yyLex) nanName(name string, src *Source) string {
	if x.isNaNAlias(src) {
		return nanKeyword
	}
	return name
}

// nanName is the yySymType spelling of yyLex.nanName, for the many sites that
// hold a node's yy rather than the lexer.
func (yy *yySymType) nanName(name string, src *Source) string {
	if yy == nil {
		return name
	}
	return yy.lex.nanName(name, src)
}

// nanExpr wraps a node a diagnostic prints with %v -- an expression, or the
// statement one sits in -- so that a read of the `$NaN` global inside it is
// spelled the way the author wrote it.
//
// It has to work on the whole subtree, not just on a bare LValue, because the
// messages that print an expression print all of it: "consts must be constants:
// $NaN + 1.0 is a float expression".  Only the leaves know which reads are the
// alias.
type nanExpr struct {
	e Node
	x *yyLex
}

// nanExpr answers the wrapper for e.  Method and type share a name deliberately:
// the call sites read as `yy.nanExpr(e)` and there is nothing else to call it.
func (yy *yySymType) nanExpr(e Node) nanExpr {
	if yy == nil {
		return nanExpr{e: e}
	}
	return nanExpr{e: e, x: yy.lex}
}

// String renders the expression with the alias's reads renamed.
//
// The rename is done in place and undone immediately, rather than on a clone,
// because String() is the EMITTER's as well: a clone prints from a subtree with
// no parent, and this must render exactly what the unclonded expression would
// have.  The swap spans one String() call and is undone by defer.
func (n nanExpr) String() string {
	if n.e == nil {
		return "<nil>"
	}
	defer n.x.spellNaN(n.e)()
	return n.e.String()
}

// spellNaN renames every read of the `$NaN` global within n to `$NaN`, and
// answers the function that puts the emitted names back.  Nothing outside a
// diagnostic's String() may see the tree in between.
func (x *yyLex) spellNaN(n Node) func() {
	if x == nil || x.nanDecl == nil || n == nil {
		return func() {}
	}
	var swapped []*LValue
	n.Walk(SelfFirst, nil, func(m Node, _ []Node, _ int) bool {
		if lv, ok := m.(*LValue); ok && x.isNaNAlias(lv.Source) {
			lv.Name = nanKeyword
			swapped = append(swapped, lv)
		}
		return true
	})
	if len(swapped) == 0 {
		return func() {}
	}
	return func() {
		for _, lv := range swapped {
			lv.Name = nanGlobalName
		}
	}
}

// isNaNRead reports whether e is the WHOLE expression and is a read of the
// `$NaN` global -- not a leaf somewhere inside one.  An LValue whose Expr has
// been filled in by inline expansion is not a plain read and does not count: it
// prints as the expansion, not as a name.
func (yy *yySymType) isNaNRead(e Node) bool {
	if yy == nil || yy.lex == nil {
		return false
	}
	lv, ok := e.(*LValue)
	return ok && lv.Expr == nil && yy.lex.isNaNAlias(lv.Source)
}

// nanConstHint answers the clause E0008 and E0009 append when the initializer
// they refused is a bare `$NaN` (C67).  Empty for everything else.
//
// Without it the message states a rule and not a reason: "consts must be
// constants: $NaN is a variable" is true of the lowering and tells an author who
// wrote what looks like a constant neither why it was refused nor what to write
// instead.  The reason is SPELLING, and it is the fact that predicts the
// behaviour: `$const OK = $Inf;` compiles, because an infinity HAS a literal
// form (`1e3000`) and a $const expands to the literal, while NaN has none in any
// position -- which is the same fact E3034 reports from the other side -- so
// there is nothing for the expansion to be.  The remedy is a `float`, global or
// local, where the initializer is hoisted into state_entry instead of expanded.
//
// Only the bare read gets this.  In a compound initializer -- `$NaN + 1.0`,
// `<$NaN, 0.0, 0.0>`, `llGetTime() + $NaN` -- the `$NaN` may not be the only
// reason the expression is not constant, and naming one cause authoritatively
// would be wrong on the shapes where it is not the cause at all.  Those keep the
// unadorned message, which already quotes the expression back with `$NaN` in it.
func (yy *yySymType) nanConstHint(name string, e Expression) string {
	if !yy.isNaNRead(e) {
		return ""
	}
	return fmt.Sprintf(" -- LSL has no NaN literal for a $const to expand to; write float %s = %s; instead", name, nanKeyword)
}

// nanToken answers a `$NaN` with the identifier token for the global it aliases,
// building that global on the first mention.
//
// The declaration is added to the ROOT scope here, during the lex, rather than
// later from a pass.  The parser is one token ahead of its reductions, so the
// scope entry is in place before any reduction can call newLValue for this
// token: the LValue binds normally, with its type and its Source, and every
// later pass sees an ordinary read of an ordinary global.  Binding it afterwards
// would mean patching up LValues that had already been built untyped and
// unreferenced, and the reference counts elision reads are accumulated by the
// binding.
func (x *yyLex) nanToken() *token {
	if x.nanDecl == nil {
		root := x.scope
		for root.parent != nil {
			root = root.parent
		}
		// A global of this name that the author declared ABOVE the first $NaN.
		// (Below it, the ordinary redeclaration check E1043 catches the same
		// collision from the other side, and a local or parameter anywhere is
		// caught by CheckNaNGlobal.)  Refused rather than aliased: silently
		// pointing $NaN at somebody else's variable is the one outcome that must
		// not happen.
		if src := root.Lookup(nanGlobalName); src != nil {
			return &token{kind: bad, err: nanKeyword + ": " + nanGlobalName + " is already declared"}
		}
		yy := yySymType{
			lex:    x,
			scope:  root,
			file:   x.path,
			line:   x.line,
			column: x.col,
		}
		decl := &VariableDecl{
			Type: FLOAT,
			Name: nanGlobalName,
			Value: &NoFold{
				yy: yy,
				Expr: &Typecast{
					yy:    yy,
					Type:  FLOAT,
					Value: &StringConstant{yy: yy, Val: "nan"},
				},
			},
		}
		// Scope.add fills in decl.yy and decl.Source.
		root.add(&yy, FLOAT, nanGlobalName, decl, false)
		x.nanDecl = decl
	}
	return &token{kind: IDENTIFIER, s: nanGlobalName}
}

// AddNaNGlobal puts the $NaN global into the globals list, first, if the script
// used $NaN.  See the file comment for why first.
//
// Called at the top of Translate, so both the optimized and the --noopt path get
// it (both run Translate, and both run HoistNonConstGlobalInits afterwards), and
// so that every later pass sees a script whose globals are complete.  --pp
// returns before Translate and therefore before this, which is correct for a
// formatter: it prints what it read.
func (s *Script) AddNaNGlobal() {
	defer s.TraceIn()()
	if s.lexer == nil || s.lexer.nanDecl == nil || s.lexer.nanAdded {
		return
	}
	// initScope always creates Globals, but a script with none must still
	// get the declaration: returning here left every $NaN reading a global
	// that was never declared (G4.7).
	if s.Globals == nil {
		s.Globals = &GlobalList{yy: s.yy}
	}
	s.lexer.nanAdded = true
	s.Globals.Globals = append([]Node{s.lexer.nanDecl}, s.Globals.Globals...)
	s.needsReparent = true
	s.changed = true
}

// CheckNaNGlobal enforces the two rules that make `$NaN` mean one thing, and it
// enforces them ONLY in a script that used `$NaN`.
//
//   - Nothing else may DECLARE the name.  A global of that name is already
//     refused by the ordinary redeclaration check, but a LOCAL or a PARAMETER is
//     not: `_addIdentifier` looks only at the scope being added to, so
//     `float __NaN;` inside a function would SHADOW the global and make every
//     `$NaN` in that function read an uninitialized local -- silently, and with
//     the right type.  That is the failure mode of this feature that no test of
//     the feature itself would catch.
//
//   - Nothing may ASSIGN to it.  `$NaN` is a constant to its reader, and the
//     alias makes the variable behind it spellable, so `__NaN = 0;` would compile
//     and quietly turn every later `$NaN` into zero.  The global is written once,
//     by the initializer this feature synthesizes, and by nothing else.
//
// The "only in a script that used $NaN" gate is what keeps elslc idempotent.  Its
// OWN OUTPUT declares `float __NaN;` and assigns it in state_entry, and that
// output contains no `$NaN` -- there is no `$` left in emitted LSL at all -- so
// on a recompile the name is an ordinary global and both rules stand down.
// Reserving the name unconditionally instead made elslc reject the script elslc
// had just written, which the suite's verify-output guard turns into a failure of
// every test that uses the feature.  It also has the better user-facing property:
// a standard LSL script that happens to use `__NaN` is untouched.
//
// The gate is a property of the whole script, not of a position in it, so this
// runs in Translate where the parse is complete.  Doing it at declaration time
// would depend on whether the declaration came before or after the first `$NaN`.
//
// Being in Translate is also what makes the assignment rule expressible: it is
// ahead of HoistNonConstGlobalInits, so the only assignment to the name that can
// exist yet is one the author wrote.
func (s *Script) CheckNaNGlobal() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.lexer == nil || s.lexer.nanDecl == nil {
		return
	}
	ours := Node(s.lexer.nanDecl)
	named := func(e Expression) bool {
		lv, ok := e.(*LValue)
		return ok && lv.Name == nanGlobalName
	}
	badWrite := func(n Node) {
		n.YYp().Errorf(E4066, "%s cannot be assigned: it holds the value %s reads", nanGlobalName, nanKeyword)
	}
	badDecl := func(n Node) {
		n.YYp().Errorf(E1058, "%s is declared here and is the global %s reads; rename it, or the %s in this script would read this one instead", nanGlobalName, nanKeyword, nanKeyword)
	}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *VariableDecl:
			if t.Name == nanGlobalName && n != ours {
				badDecl(t)
			}
		case *Variable:
			if t.Name == nanGlobalName {
				badDecl(t)
			}
		case *Const:
			// A $const shadows like a local does: `$const __NaN = 42.0;`
			// made every $NaN in its scope read 42 (CodeReview G4.2.2).
			if t.Name == nanGlobalName {
				badDecl(t)
			}
		case *Range:
			// `for __NaN = $range(L)` writes the value target on every pass
			// (CodeReview G4.2.1).  The index target I must be an integer,
			// so a float __NaN there is already refused by the type check.
			if t.Target != nil && named(t.Target) {
				badWrite(t)
			}
		case *Binop:
			if assignment[t.Op] && t.Left != nil && named(t.Left) {
				badWrite(t)
			}
		case *Prefix:
			if (t.Op == INC_OP || t.Op == DEC_OP) && t.Right != nil && named(t.Right) {
				badWrite(t)
			}
		case *Postfix:
			if (t.Op == INC_OP || t.Op == DEC_OP) && t.Left != nil && named(t.Left) {
				badWrite(t)
			}
		}
		return true
	})
}
