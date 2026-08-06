package script

import "fmt"

// userKind names a node the way the author who wrote it would: by the KIND of
// thing it is, not by the Go type that implements it.
//
// Ten user-facing diagnostics used to format a node with "%T" and hand the
// author "*script.VariableDecl", "*script.Binop", "*script.Function" (U17).
// Nobody writing LSL has any idea what those are -- they wrote `integer x`, or
// a function, or an `$init` block -- so the Go type names a thing the message
// is not about.  The eleven INTERNAL "%T" uses are deliberately left alone:
// those are read by whoever is debugging the compiler, and there the Go type is
// exactly the right answer.
//
// The result is an indefinite noun phrase ("a function", "an $init block") so
// that it drops into "%s: not a variable, is %s" without the call site having
// to word around it.
//
// An unmapped node falls back to "%T", so a node kind added later degrades to
// TODAY'S message rather than to an empty string or a wrong guess.  That
// fallback is the reason this is a switch over concrete types and not a method
// on Node: a method would have to be written for every type at once, and a
// forgotten one would print nothing at all.
func userKind(n Node) string {
	switch t := n.(type) {
	case nil:
		return "nothing"

	// Declarations -- what a name in scope can turn out to be.  These are the
	// arms the "%s: not a variable, is %s" family reaches.
	case *Function:
		// A Function with no body is a DECLARATION: the built-in table, or a
		// user `$declare`.  Saying "built-in" is the whole answer to "why can
		// I not call my variable llGetTime" -- see the U17 repro.
		if t.Body == nil {
			return "a built-in function"
		}
		return "a function"
	case *Variable, *VariableDecl:
		return "a variable"
	case *Const:
		return "a $const"
	case *EventDecl, *Event:
		return "an event"
	case *State:
		return "a state"
	case *Label:
		return "a label"
	case *Struct:
		return "a $struct type"
	case *StructFieldDecl:
		return "a $struct field"
	case *Stencil:
		return "a $stencil"
	case *StencilInstantiation:
		return "a $stencil instance"
	case *StencilFormal:
		return "a $stencil formal"

	// The other things a global list can hold.  E4049 ("... is not allowed in
	// a stencil body") names one of these, and named it by Go type before.
	case *Init:
		return "an $init block"
	case *Alias:
		return "an $alias"
	case *Enum:
		return "an $enum"
	case *IdempotentDecl:
		return "an $idempotent declaration"
	case *DeprecatedDecl:
		return "a $deprecated declaration"
	case *NoSideEffectDecl:
		return "a $noSideEffect declaration"
	case *HasSideEffectDecl:
		return "a $hasSideEffect declaration"
	case *ReferenceDecl:
		return "a $reference declaration"
	case *Used:
		return "a $used declaration"
	case *Comment:
		return "a comment"

	// Expressions.  Only the shapes the const-initializer diagnostics
	// (E0008 / E0009) actually meet are named individually; everything else
	// falls to the generic arms below, which is honest rather than wrong --
	// the sentence those sites build already says WHY the node is refused.
	case *Call:
		return "a function call"
	case *LValue:
		return "a variable"
	}

	// An expression the switch did not name can still say what LSL type it
	// has, which is most of what there is to say about it.  The commonest
	// shape reaching this in the corpus is a vector whose components are
	// arithmetic -- `<210.0 / 255.0, 180.0 / 255.0, 140.0 / 255.0>` -- for
	// which "a vector expression" beats "*script.Vector" without pretending to
	// know more than it does.
	if e, ok := n.(Expression); ok {
		k := e.GetType()
		if k == 0 {
			return "an expression"
		}
		if isConstant(e) {
			return article(k.String()) + " " + k.String() + " constant"
		}
		return article(k.String()) + " " + k.String() + " expression"
	}
	return fmt.Sprintf("%T", n)
}

// article returns "a" or "an" for word.  The LSL type names are a closed set
// and only "integer" begins with a vowel, but spelling the rule out costs
// nothing and survives a new type name.
func article(word string) string {
	if word == "" {
		return "a"
	}
	switch word[0] {
	case 'a', 'e', 'i', 'o', 'u', 'A', 'E', 'I', 'O', 'U':
		return "an"
	}
	return "a"
}

// declaredWhere is declaredAt's wording for a message that is NOT about a
// redeclaration.  These sites report a name that resolved to the wrong kind of
// thing, and the declaration they are pointing at may be BELOW the use (a
// forward reference is exactly how E1004 and E1054 are reached), so
// "previously declared at" would be actively false.
//
// Empty when there is nothing to point at: a synthesized node, or a built-in,
// which lives in the pseudo-file "~".  The kind word carries that case --
// "a built-in function" is already the whole location.
func declaredWhere(node Node) string {
	yy := node.YY()
	if yy.line == 0 || isInternalName(yy.file) {
		return ""
	}
	if yy.file == "" {
		return fmt.Sprintf("; declared at line %d", yy.line)
	}
	return fmt.Sprintf("; declared at %s:%d", yy.file, yy.line)
}
