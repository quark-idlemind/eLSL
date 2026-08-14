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

// TestPrettyPrintSourceForms: every eLSL declaration --pp used to REFUSE
// (E4065, "no source form the pretty-printer can emit") now prints itself, and
// the output has to be the source that was read.
//
// Two assertions per case, and both are needed.  The output must CONTAIN the
// declaration -- printing something that merely re-parses is not the same as
// printing what the author wrote -- and the compile must report nothing, which
// is the round trip: --pp forces verify-output on, so a declaration emitted in a
// form that does not re-parse fails here rather than shipping at exit 0.
//
// The `?=` case is the one that is not just a spelling.  `$const A ?= 9;` after
// `$const A = 1;` declares nothing; re-printed as `=` it is a redeclaration
// error, so the form is recorded on the node (Const.defaulted) and printed back.
func TestPrettyPrintSourceForms(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string
		src  string
	}{{
		name: "struct",
		want: []string{"$struct Item {", "ID integer", "$struct Item it = {ID: 3}", "it.ID"},
		src: `$struct Item {
    ID integer
}
default { state_entry() {
    $struct Item it = {ID: 3};
    llOwnerSay((string)it.ID);
} }`,
	}, {
		name: "struct-array",
		want: []string{"$struct Item []a = {{ID: 1}, {ID: 2}}", "$struct Item *p;"},
		src: `$struct Item {
    ID integer
}
$struct Item []a = { {ID: 1}, {ID: 2} };
$struct Item *p;
default { state_entry() { llOwnerSay((string)a[1].ID + (string)($len(p))); } }`,
	}, {
		name: "inline",
		want: []string{"$inline integer f()"},
		src: `$inline integer f() { return 1; }
default { state_entry() { llOwnerSay((string)f()); } }`,
	}, {
		name: "no-inline",
		want: []string{"$no_inline integer f()"},
		src: `$no_inline integer f() { return 1; }
default { state_entry() { llOwnerSay((string)f()); } }`,
	}, {
		name: "const",
		want: []string{"$const A = 1 + 2;"},
		src: `$const A = 1 + 2;
default { state_entry() { llOwnerSay((string)A); } }`,
	}, {
		// A `$const ( ... )` group prints as one declaration per member: the
		// grouping is layout, not meaning, and is deliberately not recorded.
		name: "const-group",
		want: []string{"$const A = 1;", "$const B = \"x\";"},
		src: `$const (
    A = 1
    B = "x"
)
default { state_entry() { llOwnerSay((string)A + B); } }`,
	}, {
		name: "const-defaulting",
		want: []string{"$const A ?= 7;"},
		src: `$const A ?= 7;
default { state_entry() { llOwnerSay((string)A); } }`,
	}, {
		// The defaulting form when the name is ALREADY taken.  The parser
		// returns a *NoStatement for this in a translating compile -- correctly,
		// it declares nothing -- and a *NoStatement prints as nothing, so under
		// --pp the line would vanish from the output.  Under --pp it builds a
		// *Const that prints but does not register instead.
		name: "const-defaulting-shadowed",
		want: []string{"$const A = 1;", "$const A ?= 99;"},
		src: `$const A = 1;
$const A ?= 99;
default { state_entry() { llOwnerSay((string)A); } }`,
	}, {
		// $enum was never named by unprintable, but its members are *Const
		// nodes, so the $const arm refused it by accident.  Both grammar forms
		// round-trip: a bare list of names, and a first member with a value.
		name: "enum",
		want: []string{"$enum (", "A\n", "B\n", "X = 0x10", "Y\n"},
		src: `$enum (
    A
    B
)
$enum (
    X = 0x10
    Y
)
default { state_entry() { llOwnerSay((string)A + (string)B + (string)X + (string)Y); } }`,
	}, {
		name: "init",
		want: []string{"$init {", "from init"},
		src: `$init { llOwnerSay("from init"); }
default { state_entry() { llOwnerSay("x"); } }`,
	}, {
		name: "init-named",
		want: []string{"$init f {"},
		src: `f() { llOwnerSay("x"); }
$init f { llOwnerSay("from init"); }
default { state_entry() { f(); } }`,
	}, {
		name: "alias",
		want: []string{"$alias say = llOwnerSay;"},
		src: `$alias say = llOwnerSay;
default { state_entry() { say("x"); } }`,
	}, {
		// A $stencil body is ordinary declarations, and its dotted member names
		// must come back with the DOT: emitName respells `.Chan` as `__Chan` for
		// LSL, and that respelling is off under --pp (emitNameIn).  Stencil,
		// StencilFormal and StencilInstantiation are all EmptyWalk nodes, so the
		// nesting here is done by rendering, never by a walk.
		name: "stencil",
		want: []string{"$stencil d(integer .base = 1)", "integer .Chan;", "$const .k = 2;", "d(Magic);"},
		src: `$stencil d(integer .base = 1) {
    integer .Chan;
    $const .k = 2;
}
d(Magic);
default { state_entry() { llOwnerSay((string)Magic.Chan); } }`,
	}, {
		name: "stencil-instantiation-args",
		want: []string{"d(Magic, 7);"},
		src: `$stencil d(integer .base = 1) {
    integer .Chan;
}
d(Magic, 7);
default { state_entry() { llOwnerSay((string)Magic.Chan); } }`,
	}, {
		name: "idempotent",
		want: []string{"$idempotent(f, always);"},
		src: `f() { llOwnerSay("x"); }
$idempotent(f, always);
default { state_entry() { f(); } }`,
	}, {
		name: "deprecated",
		want: []string{"$deprecated(f);"},
		src: `f() { llOwnerSay("x"); }
$deprecated(f);
default { state_entry() { f(); } }`,
	}, {
		name: "noSideEffect",
		want: []string{"$noSideEffect(f);"},
		src: `integer f() { return 1; }
$noSideEffect(f);
default { state_entry() { llOwnerSay((string)f()); } }`,
	}, {
		name: "hasSideEffect",
		want: []string{"$hasSideEffect(f);"},
		src: `f() { llOwnerSay("x"); }
$hasSideEffect(f);
default { state_entry() { f(); } }`,
	}, {
		name: "reference",
		want: []string{"$reference(f);"},
		src: `f() { llOwnerSay("x"); }
$reference(f);
default { state_entry() { f(); } }`,
	}, {
		// Not declarations, but printed by the same gate and for the same
		// reason: nothing has been lowered, so each has to hand back the
		// keyword.  A slice printed as the comment `/* s[0] */` was, on the
		// corpus, a bigger source of --pp failures than every empty String()
		// put together.
		name: "slice",
		want: []string{`s[1:3]`, `s[0]`, `L[0] = 9`, `([1, 2, 3])[1]`},
		src: `list L = [1, 2, 3];
default { state_entry() {
    string s = "abcdef";
    L[0] = 9;
    llOwnerSay(s[1:3] + s[0] + (string)(([1, 2, 3])[1]));
} }`,
	}, {
		name: "switch",
		want: []string{"$switch (n) {", "$case 1:", "$default:"},
		src: `default { state_entry() {
    integer n = 2;
    $switch (n) {
        $case 1: llOwnerSay("one");
        $default: llOwnerSay("other");
    }
} }`,
	}, {
		name: "break-continue",
		want: []string{"$break;", "$continue;"},
		src: `default { state_entry() {
    integer i;
    for (i = 0; i < 5; i++) {
        if (i == 2) $continue;
        if (i == 4) $break;
        llOwnerSay((string)i);
    }
} }`,
	}, {
		name: "range",
		want: []string{"for v = $range(L)", "for i, w = $egnar(L)"},
		src: `list L = [1, 2, 3];
default { state_entry() {
    integer v;
    integer i;
    integer w;
    for v = $range(L) { llOwnerSay((string)v); }
    for i, w = $egnar(L) { llOwnerSay((string)i + (string)w); }
} }`,
	}, {
		// `for ()` and `for (expr)` leave Expr1/Expr3 nil, and only the
		// one-clause spelling rebuilds that tree -- `for (; 1; )` parses but
		// gives an empty *ExprList, which ExpandForSimple does not turn into a
		// while.
		name: "for-forms",
		want: []string{"for (1) {", "for (n < 3) {"},
		src: `default { state_entry() {
    integer n;
    for () { n++; $break; }
    for (n < 3) { n++; }
} }`,
	}, {
		// The `%` prefix elides the handler once its body is empty.  It is a
		// property of the declaration, so --pp -- which has elided nothing --
		// must hand it back.
		name: "elidable-event",
		want: []string{"%touch_start(integer n)"},
		src: `default {
    state_entry() { llOwnerSay("x"); }
    %touch_start(integer n) { llOwnerSay("touched"); }
}`,
	}, {
		// $return inside an $inline returns from the CALLER; printed as
		// `return;` the function would return from itself.
		name: "ireturn",
		want: []string{"$return;"},
		src: `$inline f(integer n) { if (n) $return; llOwnerSay("no"); }
default { state_entry() { f(1); } }`,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			out, errs := parse([]string{"pretty-print", "enhanced"}, tc.src)
			if errs != "" {
				t.Fatalf("--pp reported %s\noutput:\n%s", errs, out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("--pp did not print %q; output was:\n%s", want, out)
				}
			}
		})
	}
}

// TestPrettyPrintDropsInternalDeclarations is the control for the source forms
// above.  Every compile injects "$"-named pseudo-files -- "$side effects$" is
// some 700 `$noSideEffect(llAbs);` annotations, "$internal constants$" a wall of
// `$const VISUAL_HEIGHT = 33;` -- and they reach Script.Globals like any other
// declaration.  Giving those nodes a source form without asking whose text it is
// puts all of them at the top of every --pp run.  ppSourceForm is where that is
// decided; this is what says it is still decided.
func TestPrettyPrintDropsInternalDeclarations(t *testing.T) {
	const src = `default { state_entry() { llOwnerSay((string)llAbs(-1)); } }`
	out, errs := parse([]string{"pretty-print"}, src)
	if errs != "" {
		t.Fatalf("--pp reported %s", errs)
	}
	for _, unwanted := range []string{"$noSideEffect(llAbs)", "$const VISUAL_HEIGHT"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("--pp emitted the compiler's own declaration %q:\n%s", unwanted, out)
		}
	}
}

// TestPrettyPrintSourceFormsAreOffOtherwise: the source forms are gated on
// pretty-print, and the gate is the point.  Unlike a literal's spelling
// (sourcetext.go, cleared by Translate before any pass can see it), these
// declarations SURVIVE Translate -- a $const still prints `/* const x = 1 */`
// under -v after ExpandConst substituted it away -- so an ungated source form
// would appear in ordinary output beside the lowering that replaced it.
func TestPrettyPrintSourceFormsAreOffOtherwise(t *testing.T) {
	const src = `$const A = 1;
$alias say = llOwnerSay;
$inline integer f() { return A; }
default { state_entry() { say((string)f()); } }`
	for _, pragmas := range [][]string{{"enhanced"}, {"enhanced", "no-optimize"}} {
		out := emit(t, pragmas, src)
		for _, unwanted := range []string{"$const", "$alias", "$inline"} {
			if strings.Contains(out, unwanted) {
				t.Errorf("pragmas %v: the --pp source form leaked into ordinary output (%s):\n%s",
					pragmas, unwanted, out)
			}
		}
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
// print as NOTHING; a node that prints the WRONG THING, or is dropped somewhere
// the check cannot reach, is invisible to it and every such case shipped at
// exit 0.
//
// Most of the list this test once held is gone, because those nodes print their
// source form now: $switch emitted the literal text `Switch statement was
// found`, a string slice emitted `/* s[1:3] */` where an expression belongs, and
// $continue emitted `jump NO_LABEL;`.  See TestPrettyPrintSourceForms, which
// pins each of them as printed rather than as caught.
//
// What is left is $event, and it is not going anywhere by accident: the
// declaration is consumed at parse time into the lexer's event table, so it is
// in neither Globals nor any Walk, and CheckPrettyPrintable's *EventDecl arm
// cannot fire.  Nothing but the re-parse notices that the output declares a
// handler for an event nothing declared.
//
// A formatter that emits garbage and reports success is the worst failure mode
// available, so --pp forces the verify-output guard on -- it does not merely
// permit it.  The distinction is the whole test: verify-output is opt-in (T21),
// so "permitted" would leave a plain `elslc --pp foo.lsl` silently corrupting.
//
// The process-wide force is turned OFF here for exactly that reason.  With it
// on -- the suite default -- this fails whether pretty-print forces anything or
// not, and the test would be green with the feature removed.
func TestPrettyPrintForcesVerifyOutput(t *testing.T) {
	was := script.ForcedVerifyOutput()
	script.ForceVerifyOutput(false)
	defer script.ForceVerifyOutput(was)

	for _, tc := range []struct {
		name string
		src  string
	}{{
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
			// The wording is --pp's own (T24); what this test is about is that
			// the guard RAN and refused.
			if !strings.Contains(errs, "the emitted text does not compile") {
				t.Errorf("--pp accepted output it cannot re-parse -- silent corruption at exit 0.\n"+
					"errors:\n%s\noutput:\n%s", errs, out)
			}
		})
	}
}

// TestPrettyPrintReparseBlamesNoOne is [[T24]].
//
// --pp skips Translate and therefore the semantic checks Translate runs -- the
// trade --pp asks for -- but it FORCES the output guard on (T21), and that guard
// runs those same checks over the EMITTED text.  So a fault in the user's own
// script reaches the user for the first time from the guard, and it used to
// arrive as `internal error: generated code failed to re-parse: ...`, blaming
// the compiler and inviting a bug report for a typo.  Measured on the corpus at
// the time: 2 of 415 scripts, 0 of the 319 that compiled, and the diagnosis was
// correct every time.
//
// The wording must therefore name both possibilities, and the two cases below
// are one of each -- an input the compiler never checked, and an output the
// compiler got wrong -- reaching the same site with nothing to tell them apart.
// A translating compile is the control: it checks the input first, so anything
// its guard finds IS elslc's, and that wording must not change.
func TestPrettyPrintReparseBlamesNoOne(t *testing.T) {
	was := script.ForcedVerifyOutput()
	script.ForceVerifyOutput(false)
	defer script.ForceVerifyOutput(was)

	for _, tc := range []struct {
		name string
		src  string
		// what the diagnosis under the prefix must still say
		says string
	}{{
		// The user's fault: a typo'd builtin.  A translating compile reports it
		// from CheckUndefined; --pp never runs that pass over the input.
		name: "input fault",
		src: `default { state_entry() { list L = []; ` +
			`llOwnerSay((string)llGetListLerngth(L)); } }`,
		says: "llGetListLerngth: undefined",
	}, {
		// elslc's fault: $event is consumed into the lexer's event table and
		// never emitted, so --pp prints a handler for an event its own output
		// does not declare.  Same site, same shape, other culprit.
		name: "elslc fault",
		src: `$event custom_event(integer n);
default {
    state_entry() { llOwnerSay("x"); }
    custom_event(integer n) { llOwnerSay((string)n); }
}`,
		says: "custom_event",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := parse([]string{"pretty-print"}, tc.src)
			if strings.Contains(errs, "internal error: generated code failed to re-parse") {
				t.Errorf("--pp blamed elslc for something it never checked:\n%s", errs)
			}
			for _, want := range []string{
				"--pp does not type-check its input",
				"the emitted text does not compile",
				tc.says,
			} {
				if !strings.Contains(errs, want) {
					t.Errorf("want %q in the diagnostic, got:\n%s", want, errs)
				}
			}
		})
	}

	// The control.  A translating compile checks the input before it emits, so
	// its guard can only be reporting elslc's own defect -- and "internal error"
	// is then the whole truth.  The same typo is refused by the front end long
	// before the guard, so this asserts the wording is not reached at all rather
	// than that it changed.
	_, errs := parse(nil, `default { state_entry() { list L = []; `+
		`llOwnerSay((string)llGetListLerngth(L)); } }`)
	if !strings.Contains(errs, "llGetListLerngth: undefined") {
		t.Fatalf("the typo must still be refused without --pp:\n%s", errs)
	}
	if strings.Contains(errs, "--pp does not type-check") ||
		strings.Contains(errs, "failed to re-parse") {
		t.Errorf("a translating compile caught this in the front end and must say "+
			"so plainly, with no re-parse wording at all:\n%s", errs)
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
