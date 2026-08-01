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
// So --pp refuses what it cannot render, rather than quietly dropping it.  The
// alternative -- teaching every eLSL node to print its own source form -- is a
// real feature and the right eventual fix; until then a clear error beats
// silent corruption.  --noopt still compiles these scripts unoptimized.

// unprintable names the source construct n stands for, or "" if the emitter can
// render n faithfully.  Keyed on the nodes whose String() is empty; NoStatement
// and ElidedNode are deliberately absent, being internal placeholders that are
// SUPPOSED to render as nothing.
func unprintable(n Node) string {
	switch t := n.(type) {
	case *Struct:
		return "$struct " + t.Name
	case *Alias:
		return "$alias"
	case *Consts:
		return "$const"
	case *Const:
		// A $const is substituted into its uses by the parser and its value is
		// folded there (it has to be: "consts must be constants", E0008), so
		// even the declaration that survives prints as nothing -- or, under
		// -v, as a comment.  Neither is the source that was read.
		if t.Internal() {
			return "" // builtin constant, not the user's text
		}
		return "$const " + t.Name
	case *EventDecl:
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
