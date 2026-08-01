package script_test

import (
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// #pragma pretty-print (--pp) reformats its input instead of translating it.
// These tests pin the two halves of that contract: nothing is folded, and
// anything that CANNOT be reproduced is refused rather than dropped.

// TestPrettyPrintDoesNotFold: the fold that has to stay off lives in the
// PARSER, not the optimizer -- doBinop asks the left operand to fold itself as
// the tree is built, so `"hello " + "world"` never becomes a *Binop at all.
// Disabling Optimize/Simplify/Translate does not bring the operator back, which
// is what makes this worth a test: someone reaching for "turn off the
// optimizer" will not find it.
func TestPrettyPrintDoesNotFold(t *testing.T) {
	const src = `integer X = 3 + 4;
string S = "a" + "b";
vector V = <1 + 1, 2, 3>;
default {
    state_entry() {
        llOwnerSay("hello " + "world");
    }
}`
	got := emit(t, []string{"pretty-print"}, src)
	for _, want := range []string{
		`"hello " + "world"`, // in a function body
		"3 + 4",              // and in a global initializer, which the
		`"a" + "b"`,          // translated paths MUST fold to emit legal LSL
		"1 + 1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("pretty-print folded %s away; output was:\n%s", want, got)
		}
	}
	// Global initializers must also stay put.  Under no-optimize a computed
	// global is hoisted into state_entry (HoistNonConstGlobalInits) because LSL
	// cannot express one; pretty-print skips Translate, so it must not happen.
	if strings.Contains(got, "V = <") && !strings.Contains(got, "vector V = <") {
		t.Errorf("pretty-print hoisted a global initializer into state_entry:\n%s", got)
	}
}

// TestPrettyPrintFoldsWhenNotAsked guards the other direction: the suppression
// is conditional on the pragma, not a permanent removal of constant folding.
func TestPrettyPrintFoldsWhenNotAsked(t *testing.T) {
	const src = `default { state_entry() { llOwnerSay("hello " + "world"); } }`
	if got := emit(t, nil, src); !strings.Contains(got, `"hello world"`) {
		t.Errorf("the default path stopped folding string concatenation:\n%s", got)
	}
}

// TestPrettyPrintRefusesUnprintable: the emitter was written for POST-Translate
// trees, so fourteen declaration nodes have String() returning "" and
// Function.String() returns "" for an $inline.  Printing an untranslated tree
// therefore DROPS those declarations while keeping their uses -- output that is
// neither the input nor valid.  Each must be refused instead.
//
// $struct is the important case, and the reason this is a table rather than one
// assertion: Struct declares EmptyWalk, so its generated Walk is a no-op that
// never calls the visitor even on itself.  A Walk-based check passes it
// silently, which is exactly the bug this test exists to catch.  Stencil,
// StencilInstantiation and EventDecl share that shape.
//
// The table covers every arm of unprintable() that can fire.  THREE cannot,
// and have no case here because no input reaches them -- verified by replacing
// each with a panic and finding nothing that trips it:
//
//	*EventDecl        an $event declaration is consumed at parse time and is
//	                  in neither Globals nor any Walk, so `$event e(integer n);`
//	                  is still dropped by this check.  What stops it shipping is
//	                  verify-output -- see TestPrettyPrintForcesVerifyOutput.
//	*Consts           no grammar action builds one; a `$const ( ... )` group
//	                  reports its child *Const nodes instead.
//
// (There was a third, a `t.Internal()` early return in the *Const arm; it is
// gone -- report() already drops everything from a `$`-named internal file.)
func TestPrettyPrintRefusesUnprintable(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
		src  string
	}{{
		name: "struct",
		want: "$struct Item",
		src: `$struct Item {
    ID integer
}
default { state_entry() { llOwnerSay("x"); } }`,
	}, {
		name: "inline",
		want: "$inline f()",
		src: `$inline integer f() { return 1; }
default { state_entry() { llOwnerSay((string)f()); } }`,
	}, {
		name: "const",
		want: "$const A",
		src: `$const A = 1 + 2;
default { state_entry() { llOwnerSay((string)A); } }`,
	}, {
		// $init is the one on this list that is CODE rather than a
		// declaration: dropping it removes statements the script was going to
		// run, not just a name.  It reached the emitter as an empty string for
		// the same reason as the rest -- CollectInits, which would have moved
		// it into state_entry, lives in Translate.
		name: "init",
		want: "$init",
		src: `$init { llOwnerSay("from init"); }
default { state_entry() { llOwnerSay("x"); } }`,
	}, {
		name: "alias",
		want: "$alias",
		src: `$alias say = llOwnerSay;
default { state_entry() { say("x"); } }`,
	}, {
		name: "stencil",
		want: "$stencil d",
		src: `$stencil d(integer .base = 1) {
    integer .Chan;
}
default { state_entry() { llOwnerSay("x"); } }`,
	}, {
		name: "stencil-instantiation",
		want: "a $stencil instantiation",
		src: `$stencil d(integer .base = 1) {
    integer .Chan;
}
d(Magic);
default { state_entry() { llOwnerSay((string)Magic.Chan); } }`,
	}, {
		name: "idempotent",
		want: "$idempotent",
		src: `$idempotent(f, always);
f() { llOwnerSay("x"); }
default { state_entry() { f(); } }`,
	}, {
		name: "deprecated",
		want: "$deprecated",
		src: `$deprecated(f);
f() { llOwnerSay("x"); }
default { state_entry() { f(); } }`,
	}, {
		name: "noSideEffect",
		want: "$noSideEffect",
		src: `$noSideEffect(f);
f() { llOwnerSay("x"); }
default { state_entry() { f(); } }`,
	}, {
		name: "hasSideEffect",
		want: "$hasSideEffect",
		src: `$hasSideEffect(f);
f() { llOwnerSay("x"); }
default { state_entry() { f(); } }`,
	}, {
		name: "reference",
		want: "$reference",
		src: `$reference(f);
f() { llOwnerSay("x"); }
default { state_entry() { f(); } }`,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			// parse returns e.Message, which carries the text but not the
			// E4065 prefix, so match on the construct name and the reason.
			out, errs := parse([]string{"pretty-print"}, tc.src)
			if !strings.Contains(errs, tc.want) || !strings.Contains(errs, "no source form") {
				t.Errorf("pretty-print did not refuse %s -- it was dropped silently.\n"+
					"errors:\n%s\noutput:\n%s", tc.want, errs, out)
			}
		})
	}
}

// TestPrettyPrintAcceptsPlainLSL: the refusal must not be so eager that it
// rejects ordinary scripts.  Every parse injects the "$side effects$" table of
// builtin $noSideEffect declarations, which are unprintable nodes in the global
// list -- if they were not exempted as internal, --pp would refuse everything.
func TestPrettyPrintAcceptsPlainLSL(t *testing.T) {
	const src = `integer counter;
integer add(integer a, integer b) { return a + b; }
default {
    state_entry() {
        counter = add(1, 2);
        llOwnerSay((string)counter);
    }
}`
	out, errs := parse([]string{"pretty-print"}, src)
	if errs != "" {
		t.Errorf("pretty-print rejected plain LSL:\n%s", errs)
	}
	if !strings.Contains(out, "add(1, 2)") {
		t.Errorf("pretty-print did not reproduce a plain call:\n%s", out)
	}
}

// TestPrettyPrintForcesVerifyOutput covers the other half of the --pp contract,
// the half CheckPrettyPrintable cannot see.  That check is keyed on nodes that
// print as NOTHING; each construct below prints the WRONG THING, or is dropped
// somewhere the check cannot reach, and every one of them shipped at exit 0:
//
//	$switch       emitted the literal text `Switch statement was found`
//	string slice  emitted `/* s[1:3] */`, a comment where an expression belongs
//	$continue     emitted `jump NO_LABEL;`
//	$event        dropped, leaving a handler for an event nothing declares
//
// A formatter that emits garbage and reports success is the worst failure mode
// available, so --pp forces the verify-output guard on -- it does not merely
// permit it.  The distinction is the whole test: verify-output is opt-in (T21),
// so "permitted" would leave a plain `elslc --pp foo.lsl` silently corrupting.
//
// The process-wide force is turned OFF here for exactly that reason.  With it
// on -- the suite default -- every one of these fails whether pretty-print
// forces anything or not, and the test would be green with the feature removed.
func TestPrettyPrintForcesVerifyOutput(t *testing.T) {
	was := script.ForcedVerifyOutput()
	script.ForceVerifyOutput(false)
	defer script.ForceVerifyOutput(was)

	for _, tc := range []struct {
		name string
		src  string
	}{{
		name: "switch",
		src: `default { state_entry() {
    integer n = 2;
    $switch (n) {
        $case 1: llOwnerSay("one"); $break;
        $default: llOwnerSay("other");
    }
} }`,
	}, {
		name: "string-slice",
		src: `default { state_entry() {
    string s = "abcdef";
    llOwnerSay(s[1:3]);
} }`,
	}, {
		name: "continue",
		src: `default { state_entry() {
    integer i;
    for (i = 0; i < 5; i++) {
        if (i == 2) $continue;
        llOwnerSay((string)i);
    }
} }`,
	}, {
		// $event is also the control on adoptLanguage's refusal to adopt
		// events: carrying the declaration across, which every translating
		// compile does, would make this case pass with the handler still
		// orphaned in the output.
		name: "event",
		src: `$event custom_event(integer n);
default {
    state_entry() { llOwnerSay("x"); }
    custom_event(integer n) { llOwnerSay((string)n); }
}`,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			out, errs := parse([]string{"pretty-print"}, tc.src)
			if !strings.Contains(errs, "generated code failed to re-parse") {
				t.Errorf("--pp accepted output it cannot re-parse -- silent corruption at exit 0.\n"+
					"errors:\n%s\noutput:\n%s", errs, out)
			}
		})
	}
}

// TestPrettyPrintVerifyDoesNotRefuseELSL is the false-positive control for the
// test above: forcing the guard on must not turn --pp into a mode that refuses
// the very language it exists to reformat.  $len is eLSL, is printed back
// faithfully, and must survive the re-parse -- which it does only because the
// re-check runs in the INPUT's language instead of forcing "standard".
//
// The internal half of this, with the control proving it is not vacuous, is
// TestReparsePrettyPrintUsesTheInputsLanguage.
func TestPrettyPrintVerifyDoesNotRefuseELSL(t *testing.T) {
	was := script.ForcedVerifyOutput()
	script.ForceVerifyOutput(false)
	defer script.ForceVerifyOutput(was)

	const src = `list L = [1, 2, 3];
default { state_entry() { llOwnerSay((string)$len(L)); } }`
	out, errs := parse([]string{"pretty-print"}, src)
	if errs != "" {
		t.Errorf("--pp refused faithfully printed eLSL:\n%s\noutput:\n%s", errs, out)
	}
	if !strings.Contains(out, "$len(L)") {
		t.Errorf("--pp did not reproduce $len:\n%s", out)
	}
}
