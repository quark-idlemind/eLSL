package script_test

import (
	"bytes"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// The literal spellings the lexer used to throw away, one per row, with the
// value each must still denote.  `want` is what the node prints once the
// spelling has been cleared -- i.e. what the compiler emitted before this
// feature and still emits.
var sourceTextCases = []struct {
	name string
	decl string // a declaration whose initializer is the literal
	text string // the spelling --pp must print back
	want string // the normalized spelling every other mode prints
}{
	{"hex", "integer x = 0x8392015f;", "0x8392015f", "2207383903"},
	{"hex-upper", "integer x = 0X1F;", "0X1F", "31"},
	{"octal", "integer x = 0o17;", "0o17", "15"},
	{"binary", "integer x = 0b1011;", "0b1011", "11"},
	// Not octal: LSL has no C octal, so a leading zero is decimal.  The
	// spelling is preserved and the VALUE is the decimal one, which is
	// exactly the confusion worth being able to see in --pp output.
	{"octal-looking", "integer x = 017;", "017", "17"},
	{"underscores", "integer x = 0xFF_FF;", "0xFF_FF", "65535"},
	// 4294967295 wraps to -1, which IntConstant prints back as its unsigned
	// form, so this is the one row where text and normalized form agree.
	{"uint-max", "integer x = 4294967295;", "4294967295", "4294967295"},
	{"leading-dot", "float x = .5;", ".5", "0.5"},
	{"exponent", "float x = 1e3;", "1e3", "1000.0"},
	{"exponent-neg", "float x = 1.5E-3;", "1.5E-3", "0.0015"},
	{"trailing-dot", "float x = 2.;", "2.", "2.0"},
	{"char-literal", "integer x = 'A';", "'A'", "65"},
	{"backquote", "string x = `back`;", "`back`", `"back"`},
	{"backquote-quote", "string x = `a\"b`;", "`a\"b`", `"a\"b"`},
	{"raw-tab", "string x = \"a\tb\";", "\"a\tb\"", `"a\tb"`},
	{"escape-unexpanded", "string x = \"a\\u0041b\";", `"a\u0041b"`, `"aAb"`},
	{"escape-octal", "string x = \"\\101\";", `"\101"`, `"A"`},
}

// TestSourceTextPrettyPrints is the feature: --pp prints the spelling the
// author wrote, and every other mode prints what it always printed.
func TestSourceTextPrettyPrints(t *testing.T) {
	for _, c := range sourceTextCases {
		t.Run(c.name, func(t *testing.T) {
			src := "default { state_entry() { " + c.decl + " llOwnerSay((string)x); } }"
			// The whole initializer, "= <literal>;", rather than the
			// literal alone: `.5` is a substring of the `0.5` that a
			// cleared node prints, so a bare Contains cannot tell the two
			// apart and the leak check below would pass on the bug.
			pp := emitWith(t, []string{"enhanced", "escapes", "pretty-print"}, src)
			if !strings.Contains(pp, "= "+c.text+";") {
				t.Errorf("--pp lost the spelling %s:\n%s", c.text, pp)
			}
			opt := emitWith(t, []string{"enhanced", "escapes", "no-optimize"}, src)
			if !strings.Contains(opt, "= "+c.want+";") {
				t.Errorf("--noopt did not print %s:\n%s", c.want, opt)
			}
			if strings.Contains(opt, "= "+c.text+";") && c.text != c.want {
				t.Errorf("--noopt leaked the spelling %s:\n%s", c.text, opt)
			}
		})
	}
}

// TestSourceTextRoundTrips is the invariant that matters: a spelling the
// pretty-printer emits must re-lex to the value the node holds.  Both ways this
// feature can silently corrupt output -- a stale spelling left behind by a
// fold, and a spelling inherited from a BORROWED yySymType (see the note on
// yySymType.text in grammar.y) -- show up here as a value that changed.
//
// It re-parses the whole emitted program rather than each literal on its own,
// because that is the operation --pp actually promises, and it compares the
// constants pairwise in walk order: a spelling that re-lexed to a different
// value, or to a different NUMBER of tokens, fails.
func TestSourceTextRoundTrips(t *testing.T) {
	for _, c := range sourceTextCases {
		t.Run(c.name, func(t *testing.T) {
			src := "default { state_entry() { " + c.decl + " llOwnerSay((string)x); } }"
			checkRoundTrip(t, src)
		})
	}
}

// checkRoundTrip pretty-prints src, re-parses the result, and requires the two
// trees to hold the same constants in the same order.
//
// The constants and the emitted text come from ONE compile.  They used to come
// from two, and __DATE__ expands to the clock's time to the second, so a second
// boundary falling between the compiles made the trees differ by a date that
// the round trip had not changed at all.  One compile pairs the text with the
// very tree it was printed from, which is what the property is about.
func checkRoundTrip(t *testing.T, src string) {
	t.Helper()
	prags := []string{"enhanced", "escapes", "pretty-print"}
	tree := compileWith(t, prags, src)
	before := constants(t, tree)
	out := tree.String()
	after := constants(t, parseTree(t, prags, out))
	if len(before) != len(after) {
		t.Fatalf("re-parse changed the constant count: %d -> %d\nemitted:\n%s\nbefore: %v\nafter: %v",
			len(before), len(after), out, before, after)
	}
	for i := range before {
		if before[i] != after[i] {
			t.Errorf("constant %d changed across the round trip: %s -> %s\nemitted:\n%s",
				i, before[i], after[i], out)
		}
	}
}

// TestSourceTextClearedByTranslate is the structural guarantee ClearSourceText
// exists to provide: once Translate has run, no node anywhere in the tree
// carries a spelling, so no pass can observe one and no fold can leave a stale
// one behind.
//
// The search is by REFLECTION, not by Script.Walk, and deliberately: Stencil,
// StencilFormal and StencilInstantiation are EmptyWalk nodes whose generated
// Walk visits nothing at all, and the first version of ClearSourceText missed
// exactly those -- a $stencil body kept its hex and emitted it into the
// OPTIMIZED build.  A walk-based check would have agreed with the bug.  This
// one answers for the tree that exists, so the next EmptyWalk node is covered
// the day it is added.
func TestSourceTextClearedByTranslate(t *testing.T) {
	for _, src := range []string{
		translateFixture,
		stencilFixture,
	} {
		pp := script.New(nil)
		pp.Pragmas = []string{"enhanced", "escapes"}
		var out bytes.Buffer
		r := pp.Parse(&out, "sourcetext_test", []byte(src))
		if r.Fatal || r.Script == nil {
			t.Fatalf("fixture failed to compile: %v %s", r.Errors, out.String())
		}
		for _, path := range findSourceText(r.Script) {
			t.Errorf("Text survived Translate at %s", path)
		}
	}
}

// TestSourceTextIsNotBorrowed is the hazard the design is shaped around.
// goyacc's default action is `yyVAL = $1`, so a non-terminal inherits its first
// symbol's whole yySymType -- spelling included.  `string_constant` has three
// alternatives and only one is a literal: a StringConstant built from the
// __PATH__ alternative would print `__PATH__` for a value that is the file name,
// and one built from __DATE__ would print a spelling whose value changes
// tomorrow.  Both must expand, which is what the explicit clears in those two
// actions are for.
//
// __DATE__ cannot be pinned in test_cases (its value is today's date), so it is
// checked here by the property that matters: whatever it prints, it is not the
// macro, and it is a literal that means the same thing on a re-parse.
func TestSourceTextIsNotBorrowed(t *testing.T) {
	for _, macro := range []string{"__PATH__", "__DATE__"} {
		t.Run(macro, func(t *testing.T) {
			src := "default { state_entry() { llOwnerSay(" + macro + "); } }"
			got := emitWith(t, []string{"enhanced", "pretty-print"}, src)
			if strings.Contains(got, macro) {
				t.Errorf("%s kept its own spelling instead of expanding:\n%s", macro, got)
			}
			checkRoundTrip(t, src)
		})
	}
}

// TestSourceTextStencilBodyCleared pins the OUTPUT half of the bug above: the
// stamped clone of a $stencil body must not carry the declaration's spelling
// into emitted code.
func TestSourceTextStencilBodyCleared(t *testing.T) {
	got := emitWith(t, []string{"enhanced"}, stencilFixture)
	if strings.Contains(got, "0x7000000") || strings.Contains(got, "0x80000") {
		t.Errorf("a stencil body's source spelling reached the output:\n%s", got)
	}
}

const translateFixture = `#pragma enhanced
$const HEX = 0xFF;
integer g = 0x10;
float   f = .5;
string  s = ` + "`lit`" + `;
list    L = [0x20, 1e3, "a\u0041b", 'A', $char(0x41)];
show(integer n) { llOwnerSay((string)n + s + (string)f + llList2CSV(L)); }
default { state_entry() { show(HEX + g + (integer)-0x10); } }
`

const stencilFixture = `#pragma enhanced
$stencil newDialog(integer .base = 0x80000) {
	integer .Chan;
	integer .NewChan() { .Chan = ((integer)llFrand(0x7000000) + .base); return .Chan; }
}
newDialog(Magic);
newDialog(Wizard, 0x100000);
default { state_entry() { llOwnerSay((string)Magic.NewChan() + (string)Wizard.NewChan()); } }
`

// emitWith compiles src with the given pragmas and returns the emitted text.
func emitWith(t *testing.T, pragmas []string, src string) string {
	t.Helper()
	return compileWith(t, pragmas, src).String()
}

// compileWith compiles src with the given pragmas, failing the test on any
// error, and returns the tree.
func compileWith(t *testing.T, pragmas []string, src string) *script.Script {
	t.Helper()
	pp := script.New(nil)
	pp.Pragmas = pragmas
	var out bytes.Buffer
	r := pp.Parse(&out, "sourcetext_test", []byte(src))
	if r.Fatal || r.Script == nil {
		t.Fatalf("pragmas %v: compile failed: %v %s", pragmas, r.Errors, out.String())
	}
	for _, e := range r.Errors {
		t.Errorf("pragmas %v: %v", pragmas, e)
	}
	return r.Script
}

// parseTree compiles src and returns the tree.  Under pretty-print that tree is
// the parser's, untranslated, with every spelling still on it.
func parseTree(t *testing.T, pragmas []string, src string) *script.Script {
	t.Helper()
	pp := script.New(nil)
	pp.Pragmas = pragmas
	r := pp.Parse(io.Discard, "sourcetext_test", []byte(src))
	if r.Fatal || r.Script == nil {
		t.Fatalf("pragmas %v: compile failed: %v", pragmas, r.Errors)
	}
	return r.Script
}

// constants lists every literal in the tree, in walk order, as "type=value".
// The VALUE, never the spelling: that is what has to survive a round trip.
func constants(t *testing.T, s *script.Script) []string {
	t.Helper()
	var out []string
	reflectWalk(reflect.ValueOf(s), "", map[uintptr]bool{}, func(v reflect.Value, _ string) {
		switch v.Type() {
		case intConstType:
			out = append(out, fmt.Sprintf("int=%d", v.Elem().FieldByName("Val").Int()))
		case floatConstType:
			out = append(out, fmt.Sprintf("float=%v", v.Elem().FieldByName("Val").Float()))
		case stringConstType:
			out = append(out, fmt.Sprintf("string=%q", v.Elem().FieldByName("Val").String()))
		}
	})
	return out
}

// findSourceText lists the path of every constant still carrying a spelling.
func findSourceText(s *script.Script) []string {
	var out []string
	reflectWalk(reflect.ValueOf(s), "Script", map[uintptr]bool{}, func(v reflect.Value, path string) {
		switch v.Type() {
		case intConstType, floatConstType, stringConstType:
			if text := v.Elem().FieldByName("Text").String(); text != "" {
				out = append(out, fmt.Sprintf("%s (%s = %q)", path, v.Type(), text))
			}
		}
	})
	return out
}

var (
	intConstType    = reflect.TypeOf(&script.IntConstant{})
	floatConstType  = reflect.TypeOf(&script.FloatConstant{})
	stringConstType = reflect.TypeOf(&script.StringConstant{})
)

// reflectWalk visits every node reachable from v through EXPORTED fields,
// calling fn on each pointer-to-struct it finds.  Unexported fields are skipped,
// which both keeps it out of the lexer hanging off every node's yy and cuts the
// parent back-pointers that would otherwise make the tree a cyclic graph; seen
// catches the rest (a *Source is shared).
func reflectWalk(v reflect.Value, path string, seen map[uintptr]bool, fn func(reflect.Value, string)) {
	switch v.Kind() {
	case reflect.Interface:
		if !v.IsNil() {
			reflectWalk(v.Elem(), path, seen, fn)
		}
	case reflect.Ptr:
		if v.IsNil() || seen[v.Pointer()] {
			return
		}
		seen[v.Pointer()] = true
		fn(v, path)
		reflectWalk(v.Elem(), path, seen, fn)
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			reflectWalk(v.Index(i), fmt.Sprintf("%s[%d]", path, i), seen, fn)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if !f.IsExported() {
				continue
			}
			reflectWalk(v.Field(i), path+"."+f.Name, seen, fn)
		}
	}
}
