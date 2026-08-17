package script

import "fmt"

// userKinder is implemented by every node kind that has a name an LSL author
// would recognize.
//
// It is OPTIONAL, and that is the point: a node that does not implement it
// falls back to "%T" in userKind, so a node kind added later degrades to
// TODAY'S message rather than to an empty string or a wrong guess.  What stops
// the omission from being silent is TestEveryNodeKindIsNamedOrExempt, which
// makes every new node type land in this file or in that test's exempt list.
//
// This was a type switch until 2026-08-16, on the stated grounds that a method
// "would have to be written for every type at once, and a forgotten one would
// print nothing at all".  That was never true -- variableStatus in types.go is
// the same optional-interface shape and has the same fallback -- and the switch
// had a real cost the methods do not: *Function's name depends on its own
// state, so a switch has to reach into t.Body from outside, and a lookup table
// keyed by type cannot express it at all.
type userKinder interface {
	userKindName() string
}

// The names below say the KIND of thing a node is, not the Go type that
// implements it.
//
// Ten user-facing diagnostics used to format a node with "%T" and hand the
// author "*script.VariableDecl", "*script.Binop", "*script.Function" (U17).
// Nobody writing LSL has any idea what those are -- they wrote `integer x`, or
// a function, or an `$init` block -- so the Go type names a thing the message
// is not about.  The eleven INTERNAL "%T" uses are deliberately left alone:
// those are read by whoever is debugging the compiler, and there the Go type is
// exactly the right answer.
//
// Each is an indefinite noun phrase ("a function", "an $init block") so that it
// drops into "%s: not a variable, is %s" without the call site having to word
// around it.

// Declarations -- what a name in scope can turn out to be.  These are the ones
// the "%s: not a variable, is %s" family reaches.

// A Function with no body is a DECLARATION: the built-in table, or a user
// `$declare`.  Saying "built-in" is the whole answer to "why can I not call my
// variable llGetTime" -- see the U17 repro.
func (f *Function) userKindName() string {
	if f.Body == nil {
		return "a built-in function"
	}
	return "a function"
}

func (*Variable) userKindName() string             { return "a variable" }
func (*VariableDecl) userKindName() string         { return "a variable" }
func (*Const) userKindName() string                { return "a $const" }
func (*EventDecl) userKindName() string            { return "an event" }
func (*Event) userKindName() string                { return "an event" }
func (*State) userKindName() string                { return "a state" }
func (*Label) userKindName() string                { return "a label" }
func (*Struct) userKindName() string               { return "a $struct type" }
func (*StructFieldDecl) userKindName() string      { return "a $struct field" }
func (*Stencil) userKindName() string              { return "a $stencil" }
func (*StencilInstantiation) userKindName() string { return "a $stencil instance" }
func (*StencilFormal) userKindName() string        { return "a $stencil formal" }

// The other things a global list can hold.  E4049 ("... is not allowed in a
// stencil body") names one of these, and named it by Go type before.

func (*Init) userKindName() string              { return "an $init block" }
func (*Alias) userKindName() string             { return "an $alias" }
func (*Enum) userKindName() string              { return "an $enum" }
func (*IdempotentDecl) userKindName() string    { return "an $idempotent declaration" }
func (*DeprecatedDecl) userKindName() string    { return "a $deprecated declaration" }
func (*NoSideEffectDecl) userKindName() string  { return "a $noSideEffect declaration" }
func (*HasSideEffectDecl) userKindName() string { return "a $hasSideEffect declaration" }
func (*ReferenceDecl) userKindName() string     { return "a $reference declaration" }
func (*Used) userKindName() string              { return "a $used declaration" }
func (*Comment) userKindName() string           { return "a comment" }

// Expressions.  Only the shapes the const-initializer diagnostics (E0008 /
// E0009) actually meet are named individually; everything else falls to the
// generic arms in userKind, which is honest rather than wrong -- the sentence
// those sites build already says WHY the node is refused.

func (*Call) userKindName() string   { return "a function call" }
func (*LValue) userKindName() string { return "a variable" }

// userKind names n the way the author who wrote it would.  See userKinder.
func userKind(n Node) string {
	if n == nil {
		return "nothing"
	}
	if uk, ok := n.(userKinder); ok {
		return uk.userKindName()
	}

	// An expression that names no kind can still say what LSL type it has,
	// which is most of what there is to say about it.  The commonest shape
	// reaching this in the corpus is a vector whose components are arithmetic
	// -- `<210.0 / 255.0, 180.0 / 255.0, 140.0 / 255.0>` -- for which "a vector
	// expression" beats "*script.Vector" without pretending to know more than
	// it does.
	//
	// name is hoisted because KeyWord.String is not free -- the type names come
	// out of the keyWordName map, and the punctuation arm formats -- and Go
	// cannot hoist it: nothing tells the compiler the method is pure, and
	// nothing in the type system requires it to be.
	if e, ok := n.(Expression); ok {
		k := e.GetType()
		if k == 0 {
			return "an expression"
		}
		name := k.String()
		if isConstant(e) {
			return article(name) + " " + name + " constant"
		}
		return article(name) + " " + name + " expression"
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
