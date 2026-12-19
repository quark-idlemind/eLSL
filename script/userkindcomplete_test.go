package script

import (
	"os"
	"regexp"
	"testing"
)

// userKind's fallback to "%T" is deliberate -- a node kind added later degrades
// to today's message instead of to an empty string -- but on its own it is
// SILENT, and silence is how "*script.VariableDecl" reached ten user-facing
// diagnostics in the first place (U17).  The type switch userKind used to be
// had exactly the same hole, so this is not a debt the 2026-08-16 move to
// methods introduced; it is the one thing that move made worth closing, because
// with methods the decision now has an obvious place to live.
//
// So: every node type either implements userKinder or is listed below.  Adding
// a node type makes this test fail until someone decides which.
//
// Listed here means "no diagnostic should ever name this to an author".  Three
// reasons, all real:
//
//   - An expression already has a better answer.  userKind's tail says "a
//     vector expression" or "an integer constant" from the node's LSL type,
//     which beats any fixed noun phrase these could carry.
//   - A statement, container or root is never what a diagnostic is ABOUT.  The
//     sentences that reach userKind are naming what a NAME resolved to, or what
//     a global list or stencil body may hold.
//   - It is not source at all.  NoStatement is the placeholder an elided
//     statement leaves behind; an author never wrote one, so there is nothing
//     to name.  Writing this list by hand missed it, and this test caught it.
var userKindExempt = map[string]bool{
	// Expressions and operators: the LSL-type tail names these better.
	"Binop": true, "CompoundExpression": true, "ExprList": true,
	"NoFold": true, "Postfix": true, "Prefix": true, "Range": true,
	"Slice": true, "StructFieldRef": true, "StructFind": true,
	"StructFindBind": true, "Typecast": true,

	// Literals: likewise -- "an integer constant", "a vector constant".
	"FloatConstant": true, "IntConstant": true, "LineConstant": true,
	"List": true, "Quaternion": true, "StringConstant": true,
	"StringLiteral": true, "StructLiteral": true, "Vector": true,

	// Statements and control flow: never what a diagnostic is about.
	"AStatement": true, "Block": true, "Break": true, "Case": true,
	"Continue": true, "Do": true, "EmptyStatement": true, "For": true,
	"IReturn": true, "If": true, "Jump": true, "Return": true,
	"StatementList": true, "Switch": true, "SwitchState": true, "While": true,

	// Containers and roots: the same, one level up.
	"Consts": true, "ElidedNode": true, "Events": true, "GlobalList": true,
	"Script": true, "States": true,

	// Not source: the placeholder an elided statement leaves behind.
	"NoStatement": true,
	// Nor is this: it stands in for a `${ }$` block only while Optimize runs.
	"Sealed": true,
}

// Both receiver forms the generator emits: `func (n *X) Walk` for a type that
// walks its children, and `func (*X) Walk` for the EmptyWalk types, which are
// six of the sixty-eight and were missed by a first version of this scan.
var walkDecl = regexp.MustCompile(`(?m)^func \((?:n )?\*([A-Za-z]+)\) Walk\(`)

var kindDecl = regexp.MustCompile(`(?m)^func \((?:[a-z]+ )?\*([A-Za-z]+)\) userKindName\(`)

func TestEveryNodeKindIsNamedOrExempt(t *testing.T) {
	types := matchedNames(t, "types_generated.go", walkDecl)
	if len(types) < 60 {
		t.Fatalf("found only %d node types; the Walk scan is broken, not the code under test", len(types))
	}
	named := matchedNames(t, "userkind.go", kindDecl)

	for name := range types {
		switch {
		case named[name] && userKindExempt[name]:
			t.Errorf("%s both has a userKindName and is listed exempt; drop it from userKindExempt", name)
		case !named[name] && !userKindExempt[name]:
			t.Errorf("node type %s has no userKindName and is not in userKindExempt: "+
				"a diagnostic naming it would print *script.%s to an LSL author. "+
				"Give it a userKindName in userkind.go, or list it exempt and say why.", name, name)
		}
	}

	// The exempt list rots the other way too: a type deleted or renamed leaves
	// an entry that reads like a decision and is not one.
	for name := range userKindExempt {
		if !types[name] {
			t.Errorf("userKindExempt names %s, which is not a node type any more", name)
		}
	}
}

func matchedNames(t *testing.T, file string, re *regexp.Regexp) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("reading %s: %v", file, err)
	}
	found := map[string]bool{}
	for _, m := range re.FindAllSubmatch(data, -1) {
		found[string(m[1])] = true
	}
	return found
}
