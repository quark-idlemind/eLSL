package script

// Pretty-print mode (--pp / #pragma pretty-print) reformats the input instead
// of translating it: optimize() returns before Translate, so no eLSL lowering
// runs and nothing is folded.  That is what makes --pp faithful -- and it is
// also what makes this check necessary.
//
// The emitter was written for POST-Translate trees, where every eLSL
// declaration has already been lowered away.  Fourteen declaration nodes
// therefore have `String() string { return "" }` (Struct, Alias, Stencil,
// Consts, the $noSideEffect family, ...), and Function.String() returns "" for
// an $inline function because inlineForced() would normally have substituted
// every call site.  Print such a tree without translating it and the
// declarations silently vanish while their uses remain: a $struct type prints
// as `list`, a `$struct Item{...}` literal survives referring to an undeclared
// Item, and calls to an $inline function are emitted with no function to call.
// The result is neither the input nor valid output.
//
// So --pp refuses the declarations it can SEE cannot be rendered.  That is a
// narrower promise than it sounds, and the limits are worth stating because the
// gaps are real:
//
//   - The check reaches a node only through Globals or a Walk.  A $event
//     declaration is consumed at parse time and is in neither, so it is still
//     dropped here; see unprintable's *EventDecl arm, which cannot fire.
//   - It is keyed on nodes that print as NOTHING.  A node that prints the WRONG
//     THING is invisible to it -- $switch emits the literal text "Switch
//     statement was found", a string slice emits `/* s[1:3] */` where an
//     expression belongs, and $continue emits `jump NO_LABEL;`.
//
// What covers the rest is verify-output, which pretty-print forces on (see
// verifyOutputEnabled): the emitted text is re-parsed in the input's own
// language, so anything dropped or mangled fails the compile instead of
// shipping at exit 0.  This check earns its place by giving the good message --
// "$struct Item has no source form the pretty-printer can emit" at the
// declaration -- where the re-parse can only report the damage downstream.
//
// The alternative to both -- teaching every eLSL node to print its own source
// form -- is a real feature and the right eventual fix; until then a clear error
// beats silent corruption.  --noopt still compiles these scripts unoptimized.

// unprintable names the source construct n stands for, or "" if the emitter can
// render n faithfully.  Keyed on the nodes whose String() is empty; NoStatement
// and ElidedNode are deliberately absent, being internal placeholders that are
// SUPPOSED to render as nothing.
//
// Two arms are BELT AND BRACES: they are entries in the enumeration of
// empty-String() nodes, and neither can fire today.  They are kept so the
// enumeration stays complete -- delete one and the next reader comparing this
// switch against types.go puts it back -- but nothing depends on them, and a
// test that thought it was exercising one would be testing nothing.  Each says
// why below.
func unprintable(n Node) string {
	switch t := n.(type) {
	case *Struct:
		return "$struct " + t.Name
	case *Alias:
		return "$alias"
	case *Consts:
		// BELT AND BRACES: unreachable.  No grammar action ever builds a
		// *Consts -- the only `&Consts{}` in the tree is Clone's, and there is
		// nothing to clone.  A `$const ( ... )` group reports its child *Const
		// nodes instead.
		return "$const"
	case *Const:
		// A $const declaration prints as nothing -- or, under -v, as a comment.
		// Neither is the source that was read, so it is reported here.
		//
		// This used to say that the parser substitutes a $const into its uses
		// and folds the value there.  It does neither any more: P1/U3 made the
		// USE keep its name (an *LValue whose Source is the *Const, substituted
		// by ExpandConst, which --pp returns before reaching) and P1/U4 made the
		// DECLARATION keep the expression the author wrote.  So both halves of
		// what a printer needs are in the tree and this arm is all that is left
		// between --pp and a $const: giving Const.String() a source form, and
		// dropping this arm with it, is P2's job.
		//
		// There is no exemption for an internal *Const here: report() already
		// drops everything from a `$`-named internal file, which is every
		// *Const the built-in imports declare, and the five builtinConstants
		// (SEPARATOR and friends) are added straight to the scope and never
		// enter the tree at all.  One place decides what is internal.
		return "$const " + t.Name
	case *EventDecl:
		// BELT AND BRACES: unreachable, and unlike *Consts this one is covering
		// a REAL drop -- `$event e(integer n);` does vanish from --pp output.
		// It cannot fire for two independent reasons: an EventDecl is consumed
		// at parse time into the lexer's event table, so it is in neither
		// Globals nor any Walk (it declares EmptyWalk); and newEvent stamps
		// every event, built-in and user-written alike, with the pseudo-file
		// "$internal events$", which report() exempts.
		//
		// Making it fire therefore means giving user $event declarations their
		// real source position -- a change to newEvent that also moves E1050's
		// position and feeds adoptEvents, i.e. blast radius well outside --pp,
		// bought for a better message.  It is not needed for correctness: with
		// verify-output forced on, the drop fails the compile at the handler,
		// naming the user's own file and line (E1039 unknown event).  The right
		// fix is the one the file header names -- teach EventDecl.String() to
		// emit `$event e(integer n);`, after which --pp HANDLES $event rather
		// than refusing it, and this arm goes away instead of coming alive.
		return "$event"
	case *Init:
		// Init.String() is unconditionally "": CollectInits is meant to have
		// moved the block out of Globals and spliced it into state_entry, and
		// that runs in Translate, which --pp does not.  Untranslated it prints
		// as nothing, so the whole block -- user CODE, not a declaration --
		// disappears at exit 0.
		return "$init"
	case *Stencil:
		return "$stencil " + t.Name
	case *StencilInstantiation:
		return "a $stencil instantiation"
	case *IdempotentDecl:
		return "$idempotent"
	case *DeprecatedDecl:
		return "$deprecated"
	case *NoSideEffectDecl:
		return "$noSideEffect"
	case *HasSideEffectDecl:
		return "$hasSideEffect"
	case *ReferenceDecl:
		return "$reference"
	case *Function:
		if t.Inlined {
			return "$inline " + t.Name + "()"
		}
	case *LValue:
		// `$NaN` is a read of a global elslc declares (nonfinite.go), and the
		// declaration is added by Translate, which --pp does not run.  So the
		// LValue prints as the bare name `__NaN` with nothing declaring it and
		// the --pp output does not compile -- which showed up, before this arm
		// existed, as the verify-output guard's "internal error: generated code
		// failed to re-parse: __NaN: undefined".  A construct --pp cannot render
		// is refused here rather than emitted broken; that is what this pass is
		// for.
		//
		// Gated on the script having actually used `$NaN`: `__NaN` is otherwise
		// an ordinary identifier a script is entitled to use, and --pp prints
		// that one perfectly well.
		if t.Name == nanGlobalName && t.yy.lex != nil && t.yy.lex.nanDecl != nil {
			return nanKeyword
		}
	}
	return ""
}

// CheckPrettyPrintable reports every construct in s that --pp cannot emit.  One
// error per construct, at its own position, so a script using several is fixed
// in one pass rather than one recompile at a time.
func (s *Script) CheckPrettyPrintable() {
	defer s.TraceIn()()
	seen := map[Node]bool{}
	report := func(n Node) {
		if n == nil || seen[n] {
			return
		}
		seen[n] = true
		yy := n.YYp()
		// Internal sources (paths beginning with "$", e.g. the "$side effects$"
		// table of builtin annotations) are injected into every parse and are
		// full of $noSideEffect declarations.  They are not the user's text and
		// never reach the output, so they are not the user's problem -- the same
		// exemption standard() makes at lex.go.
		if len(yy.file) > 0 && yy.file[0] == '$' {
			return
		}
		if what := unprintable(n); what != "" {
			yy.Errorf(E4065, "%s has no source form the pretty-printer can emit; "+
				"use --noopt to compile it without optimizing", what)
		}
	}

	// Scan the global list directly BEFORE walking.  Walk cannot reach several
	// of these: Struct, Stencil, StencilInstantiation and EventDecl declare
	// EmptyWalk, so their generated Walk is `func(...) {}` and never calls the
	// visitor even on themselves (types_generated.go).  A Walk-only check
	// silently passes the very constructs most in need of catching.
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			report(g)
		}
	}
	// Then walk for anything nested -- a $const inside a function body, an
	// $inline declared away from global scope.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		report(n)
		return true
	})
}
