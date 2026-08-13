package script

import (
	"fmt"
	"io"
	"testing"
)

// P1/U8: the AST could not say "the author wrote no braces".  blockBody wraps a
// braceless if/else/while/for/do body in a synthesized *Block (e5db0da,
// 2026-07-25) and that wrap was SILENT, so the one thing a round-trip printer
// needs to know about a compound statement -- whether its body was a block --
// was gone by the time the tree existed.
//
// The wrap is RECORDED, not dropped.  e5db0da added it on purpose: passes that
// reason about block structure need a real *Block, sliceEnclosingStmt was
// synthesizing one on the spot for want of it, and it let atBodyTail see through
// the *AStatement wrapper, which ENABLED tail-recursion elimination.  It changed
// five goldens including OPTIMIZED output, so reverting it would violate the
// plan's constraint 1.1.  The *Block therefore stays exactly where it is and
// gains an unexported braceless bool.
//
// THE TREE IS THE ENTIRE DELIVERABLE, AND THE PRINTER DELIBERATELY DOES NOT READ
// THE FLAG.  The emitted program is a pretty-print -- gofmt always writes braces
// -- so emitting a braceless body would move --noopt text for no gain, and it is
// not even always possible: a pass may have added statements to a body the author
// wrote without braces, and printing THAT bracelessly would change what the
// program means.  Rendering the source form is P2's decision to make.  Both modes'
// output is unchanged by this unit, which is why there is no text to pin and why
// test_cases/test-noopt-faithful's U8 case pins that the braces are STILL there.
//
// These tests drive newLexer + lex.parse() directly, as parenkept_test.go,
// linekept_test.go, constnamekept_test.go and binopkept_test.go do, because
// LSLParse.Parse runs optimize() before it returns.

// parseBodies parses src and returns the body slot of every compound statement
// in it, keyed by kind, source order and slot name -- the tree as the PARSER left
// it.  SelfFirst, so the indices run outermost-first and an else-if chain reads
// the way it is written.
func parseBodies(t *testing.T, src string) map[string]Node {
	t.Helper()
	lex := newLexer(io.Discard, "bracelesskept.lsl", []byte(src), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	if len(lex.errors) != 0 {
		t.Fatalf("fixture reported %d diagnostic(s): %v", len(lex.errors), lex.errors)
	}
	bodies := map[string]Node{}
	seen := map[string]int{}
	next := func(kind string) int {
		i := seen[kind]
		seen[kind]++
		return i
	}
	lex.script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *If:
			i := next("if")
			bodies[fmt.Sprintf("if[%d].Body", i)] = t.Body
			if t.Else != nil {
				bodies[fmt.Sprintf("if[%d].Else", i)] = t.Else
			}
		case *While:
			bodies[fmt.Sprintf("while[%d].Body", next("while"))] = t.Body
		case *For:
			bodies[fmt.Sprintf("for[%d].Body", next("for"))] = t.Body
		case *Do:
			bodies[fmt.Sprintf("do[%d].Body", next("do"))] = t.Body
		}
		return true
	})
	return bodies
}

// bodyShape describes a body slot the way a failure needs to read it: whether it
// is a *Block at all, how many statements it holds, and what it says about its
// own braces.  A non-Block answer is a shape change rather than a flag error, so
// it must not be reported as "braceless false".
func bodyShape(n Node) string {
	b, ok := n.(*Block)
	if !ok {
		return fmt.Sprintf("not-a-Block(%T)", n)
	}
	return fmt.Sprintf("Block(%d stmts, braceless=%v)", len(b.Statements), b.braceless)
}

func bodyBraceless(t *testing.T, n Node) bool {
	t.Helper()
	b, ok := n.(*Block)
	if !ok {
		t.Fatalf("body is %s, want a *Block -- the wrap is what U8 records, not what it removes", bodyShape(n))
	}
	return b.braceless
}

// TestBracelessBodiesAreRecorded is the U8 deliverable: all five statement kinds
// that own a body, written both ways.
//
// The braced rows are not decoration.  They are the non-vacuity control from the
// other side -- a change that set braceless unconditionally in blockBody, or on
// every *Block in newBlock, would satisfy every braceless row and fail these --
// and they cover the two pass-through arms.  A body the author braced arrives as
// `*AStatement{*Block}`, because `startscope block` (grammar.y:1545) is the only
// production that makes one; the no-parenthesis enhanced `if expr block` forms
// (:1550, :1562) hand the *Block straight to If.Body without going through
// blockBody at all.  Both must read false.
func TestBracelessBodiesAreRecorded(t *testing.T) {
	const head = "default { state_entry() { integer a = 1; integer x = 0;\n"
	const tail = "\nllOwnerSay((string)x); } }\n"
	for _, tt := range []struct {
		name string
		body string
		slot string
		want bool
	}{
		// The five braceless bodies: one *Block per row, synthesized by
		// blockBody, and the fact that the author wrote none of it is what was
		// previously lost.
		{"braceless-if", "if (a) x = 1;", "if[0].Body", true},
		{"braceless-if-with-else", "if (a) x = 1; else x = 2;", "if[0].Body", true},
		{"braceless-else", "if (a) x = 1; else x = 2;", "if[0].Else", true},
		{"braceless-while", "while (a) a = 0;", "while[0].Body", true},
		{"braceless-for", "for (x = 0; x < 2; ++x) a = x;", "for[0].Body", true},
		{"braceless-do", "do x = x + 1; while (x < 2);", "do[0].Body", true},

		// The same five with braces.  These are the *AStatement{*Block} arm.
		{"braced-if", "if (a) { x = 1; }", "if[0].Body", false},
		{"braced-if-with-else", "if (a) { x = 1; } else { x = 2; }", "if[0].Body", false},
		{"braced-else", "if (a) { x = 1; } else { x = 2; }", "if[0].Else", false},
		{"braced-while", "while (a) { a = 0; }", "while[0].Body", false},
		{"braced-while-multi", "while (a) { a = 0; x = 1; }", "while[0].Body", false},
		{"braced-for", "for (x = 0; x < 2; ++x) { a = x; }", "for[0].Body", false},
		{"braced-do", "do { x = x + 1; } while (x < 2);", "do[0].Body", false},

		// An empty braced body is still braces the author wrote, and it is the
		// one braced shape whose statement count matches nothing blockBody could
		// have synthesized -- newBlock(nil) rather than newBlock([]{s}).
		{"braced-empty", "if (a) { }", "if[0].Body", false},

		// A braced body holding a declaration, which is the case e5db0da's scope
		// argument is about: newBlock reuses the enclosing scope, so this is one
		// *Block either way and only the flag distinguishes them.
		{"braced-decl", "if (a) { integer d = 2; x = d; }", "if[0].Body", false},
		{"braceless-decl", "if (a) x = 2;", "if[0].Body", true},

		// Mixed nesting: the outer body is braced, the inner is not, and the
		// flag has to follow the node rather than the enclosing statement.
		{"nested-outer-braced", "if (a) { if (a) x = 1; }", "if[0].Body", false},
		{"nested-inner-braceless", "if (a) { if (a) x = 1; }", "if[1].Body", true},
		{"nested-outer-braceless", "if (a) if (a) { x = 1; }", "if[0].Body", true},
		{"nested-inner-braced", "if (a) if (a) { x = 1; }", "if[1].Body", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bodies := parseBodies(t, head+tt.body+tail)
			b, ok := bodies[tt.slot]
			if !ok {
				t.Fatalf("no %s in the fixture; got %v", tt.slot, mapKeys(bodies))
			}
			if got := bodyBraceless(t, b); got != tt.want {
				t.Errorf("%s of %q is %s, want braceless=%v", tt.slot, tt.body, bodyShape(b), tt.want)
			}
		})
	}
}

func mapKeys(m map[string]Node) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestElseIfChainHasNoBlockToMark is the shape control for the sixth braceless
// spelling U8.5 names.  `else if` is not a braceless body: one_else_statement
// returns the *If unwrapped on purpose, so that the chain stays flat and the
// nested if can consume the else keyword.  There is therefore no Block to carry a
// flag, and asserting that is how a future change that starts wrapping else-if
// arms gets caught -- it would print an extra brace pair, which is exactly the
// output move this unit promises not to make.
func TestElseIfChainHasNoBlockToMark(t *testing.T) {
	bodies := parseBodies(t, `default { state_entry() { integer a = 1; integer x = 0;
if (a) x = 1; else if (a) x = 2; else x = 3;
llOwnerSay((string)x); } }
`)
	if _, ok := bodies["if[0].Else"].(*If); !ok {
		t.Errorf("the else arm of an else-if chain is %s, want a bare *If", bodyShape(bodies["if[0].Else"]))
	}
	// The chain's own arms are braceless bodies and are marked.
	for _, slot := range []string{"if[0].Body", "if[1].Body", "if[1].Else"} {
		if !bodyBraceless(t, bodies[slot]) {
			t.Errorf("%s of an else-if chain is %s, want braceless=true", slot, bodyShape(bodies[slot]))
		}
	}
}

// TestSwitchAsABracelessBodyIsNotMarked pins the OTHER pass-through arm, and the
// plan is wrong about why it exists.  U8.3 says both arms "mean the author DID
// write braces".  That is true of the *AStatement arm and false of the bare
// *Block arm: instrumenting blockBody over the whole suite and both corpus modes
// (14040 *AStatement hits, 2881 synthesized, 10 bare *Block, all ten in this
// shape and none of them in the corpus) shows the only statement that reaches a
// bare *Block is a `$switch` used as a braceless body -- and that *Block is the
// switch production's own synthesis (grammar.y:1677-1698, plan section 9.3), not
// the author's braces.
//
// It stays false anyway, because 9.3 puts the switch's synthesized block out of
// P1's scope: claiming it here would make the flag mean "some parser synthesized
// this" instead of "the author wrote no braces at this body", and P2 would then
// print a body the author never wrote braceless.  What P2 needs at this node is a
// separate decision about the switch's own block.
func TestSwitchAsABracelessBodyIsNotMarked(t *testing.T) {
	bodies := parseBodies(t, `#pragma enhanced
default { state_entry() { integer a = 1; integer x = 0;
while (a)
    $switch (a) {
        $case 1: x = 1; a = 0;
    }
llOwnerSay((string)x); } }
`)
	b, ok := bodies["while[0].Body"]
	if !ok {
		t.Fatalf("no while body in the fixture; got %v", mapKeys(bodies))
	}
	if bodyBraceless(t, b) {
		t.Errorf("the while body of a braceless $switch is %s, want braceless=false (plan 9.3)", bodyShape(b))
	}
}

// TestBracelessSurvivesCloneAndIsCompared checks the plumbing U8.3 claims the
// generator does for free, rather than assuming it: an unexported scalar is
// copied by the generated Clone and compared by the generated Compare, with
// Block.returns as the precedent.  Both matter.
//
// Clone must copy it because three passes ahead of the printer clone whole
// subtrees (ExpandStencils per instance, ExpandAlias, ExpandConst's cloneExpr)
// and a stamped copy of a braceless body is still a braceless body.
//
// Compare comparing it is the half that needed checking for a REGRESSION rather
// than for correctness, because Compare's callers compare a tree against a
// re-parse of its own emitted text (emit_layout_test.go) -- and the emitted text
// has braces, so a braceless body would re-parse to braceless=false and report a
// diff that is not a defect.  The three callers are all safe today: this one, the
// Script-versus-its-own-Clone census in walkcensus_test.go, and grammar_test.go's
// diagnostic-only compare on a path that has already failed on text.  Nothing in
// the compiler proper calls Compare, and nothing dedupes or CSEs a *Block, so
// there is no place where two Blocks differing only in braceless have to compare
// equal.  A future re-parse comparison over a braceless body would need to ignore
// this field, exactly as walkCountDiffs already filters WalkCount.
func TestBracelessSurvivesCloneAndIsCompared(t *testing.T) {
	bodies := parseBodies(t, `default { state_entry() { integer a = 1; integer x = 0;
if (a) x = 1;
if (a) { x = 2; }
llOwnerSay((string)x); } }
`)
	free := bodies["if[0].Body"].(*Block)
	braced := bodies["if[1].Body"].(*Block)
	if !free.braceless || braced.braceless {
		t.Fatalf("fixture is wrong: %s and %s", bodyShape(free), bodyShape(braced))
	}
	if c, ok := free.Clone().(*Block); !ok {
		t.Errorf("Clone of a *Block is not a *Block")
	} else if !c.braceless {
		t.Errorf("Clone dropped braceless: %s", bodyShape(c))
	}
	if c, ok := braced.Clone().(*Block); ok && c.braceless {
		t.Errorf("Clone invented braceless: %s", bodyShape(c))
	}
	if diffs := free.Compare(free.Clone().(*Block)); len(diffs) != 0 {
		t.Errorf("a *Block differs from its own Clone: %v", diffs)
	}
	// Two blocks with the same single statement and different braces are NOT
	// equal, which is the behaviour change Compare acquires.  Compared through a
	// clone so that the statement lists are equal and braceless is the only
	// difference left.
	other := free.Clone().(*Block)
	other.braceless = false
	diffs := free.Compare(other)
	if len(diffs) != 1 || diffs[0] != "braceless: true != false" {
		t.Errorf("Compare over braceless reported %v, want exactly [braceless: true != false]", diffs)
	}
}

// TestBracelessIsNotVisibleToThePrinter is the scope guard.  U8 was deliberately
// cut back to the flag: the printer must still print braces in EVERY mode, so
// both corpora stay byte-identical and P2 inherits the decision intact.  If
// someone wires the flag into Block.String() without re-running plan section
// 4.2, this fails first and says why.
func TestBracelessIsNotVisibleToThePrinter(t *testing.T) {
	for _, mode := range []struct{ name, pragma string }{
		{"default", ""},
		{"no-optimize", "#pragma no-optimize\n"},
		{"pretty-print", "#pragma pretty-print\n"},
	} {
		src := mode.pragma + `default { state_entry() { integer a = 1; integer x = 0;
if (a) x = 1; else x = 2;
while (a) a = 0;
do x = x + 1; while (x < 2);
for (x = 0; x < 2; ++x) a = x;
llOwnerSay((string)x); } }
`
		r := New(nil).Parse(io.Discard, "bracelessprint.lsl", []byte(src))
		if r.Fatal || r.Script == nil {
			t.Fatalf("%s: compile failed: %v", mode.name, r.Errors)
		}
		out := []byte(r.Script.String())
		// Five bodies went in braceless; five brace pairs have to come out --
		// four bodies plus the else arm, on top of the state and the handler.
		if got, want := countByte(out, '{'), 7; got != want {
			t.Errorf("%s: emitted %d '{' , want %d -- the printer must still brace a braceless body:\n%s",
				mode.name, got, want, out)
		}
		if got, want := countByte(out, '}'), 7; got != want {
			t.Errorf("%s: emitted %d '}' , want %d:\n%s", mode.name, got, want, out)
		}
	}
}

func countByte(b []byte, c byte) (n int) {
	for _, x := range b {
		if x == c {
			n++
		}
	}
	return
}
