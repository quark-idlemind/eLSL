package script_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestDiagnosticCodes is the primary guard for the diagnostic numbering.  It
// reads the SOURCES rather than running the compiler, so it sees every origin --
// including the ones no test can currently reach, which is most of the point.
// The runtime check (ELSL_DIAG_TRACE, script.DiagnosticClashes) only ever sees
// codes that actually fire.
//
// A code names one origin forever.  Reusing a retired code silently repoints
// old bug reports and old tests at a different check, so the rules are:
//
//   - every declared code is used exactly once
//   - every used code is declared
//   - the constant's value matches its name (E1234 == 1234, W9204 == 9204)
//   - the leading digit matches the category the constant is declared under
//   - 9200-9299 is a PARTITION: no E inside it, no W outside it
//
// That last pair is the warning reservation, and it takes two rules because it
// can be broken two ways.  An E in the block and a W out of it are different
// mistakes with different fixes, so they get different messages; together they
// are what lets the NUMBER alone say whether a diagnostic is a warning, which
// diagName and codeTag both depend on.
//
// Duplicate constant NAMES are already a compile error, which is why the value
// check matters: it is the only way E1234 = 1235 gets caught.
//
// A USE is an emitter CALL SITE -- see codeUses for exactly what that means and
// why prose does not qualify.  A commented-out call still counts: disabling a
// diagnostic parks its number at that site, which is what "one origin forever"
// asks for.  A comment that merely NAMES a code claims nothing and counts for
// nothing; counting those made the guard fail on its own cross-references.
func TestDiagnosticCodes(t *testing.T) {
	decl, declOrder := readDeclared(t)
	if len(decl) == 0 {
		t.Fatal("no diagnostic codes declared -- did diagnostics.go move?")
	}
	checkWarnBlockBounds(t)

	used := map[string][]string{}
	for _, path := range sourceFiles(t) {
		if filepath.Base(path) == "diagnostics.go" {
			continue // the declarations themselves
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range codeUses(t, path, b) {
			at := fmt.Sprintf("%s:%d", filepath.Base(path), u.line)
			used[u.code] = append(used[u.code], at)
		}
	}

	for name, val := range decl {
		want, err := strconv.Atoi(name[1:])
		if err != nil {
			t.Errorf("%s: not a four-digit code", name)
			continue
		}
		if val != want {
			t.Errorf("%s is declared as %d -- the value must match the name", name, val)
		}
		// The warning reservation, both ways.  Judged on the NAME's number,
		// which is what a reader and a bug report see; a name/value mismatch
		// is already reported just above.
		switch inBlock := want >= warnBlockFirst && want <= warnBlockLast; {
		case name[0] == 'E' && inBlock:
			t.Errorf("%s is an ERROR inside %d-%d, which is RESERVED for warnings -- "+
				"no E%dxx may exist, or the number stops identifying a warning",
				name, warnBlockFirst, warnBlockLast, warnBlockFirst/100)
		case name[0] == 'W' && !inBlock:
			t.Errorf("%s is a WARNING outside %d-%d -- warnings live nowhere else, "+
				"or the number stops identifying a warning",
				name, warnBlockFirst, warnBlockLast)
		}
		switch n := len(used[name]); {
		case n == 0:
			t.Errorf("%s is declared but never used; retire it rather than leaving it dangling", name)
		case n > 1:
			t.Errorf("%s is used at %d places (%s) -- a code names ONE origin",
				name, n, strings.Join(used[name], ", "))
		}
	}
	for name, at := range used {
		if _, ok := decl[name]; !ok {
			t.Errorf("%s used at %s but not declared in diagnostics.go", name, strings.Join(at, ", "))
		}
	}

	// The leading digit is the category, and the constants are grouped under
	// category headings.  Check the grouping still holds.
	for _, g := range declOrder {
		for _, name := range g.names {
			v := decl[name]
			if v/1000 != g.lead {
				t.Errorf("%s is declared under the %dxxx heading but its leading digit is %d",
					name, g.lead, v/1000)
			}
		}
	}
}

// TestNoUncodedErrorf keeps the surface closed: a new diagnostic cannot be added
// without a code.  The signature already forces an int, but an author can pass a
// bare literal and sidestep the registry, which is the failure this catches.
// TestNoUncodedWarnf does the same for warnings.
//
// It asks the same question as TestDiagnosticCodes -- "what is a call?" -- and
// gets it from the same place, so the two cannot drift apart.  In particular a
// COMMENTED-OUT uncoded Errorf trips this guard, for the reason a commented-out
// coded one counts as an origin above: a parked emitter is a real emitter, and
// restoring it would restore an uncoded diagnostic.  Prose that merely quotes
// `x.Errorf("foo")` in a sentence is not a call and does not trip it.
func TestNoUncodedErrorf(t *testing.T) {
	checkNoUncoded(t, "Errorf")
}

// TestNoUncodedWarnf closes the same surface for warnings, which were numbered
// in T9.  A sibling rather than an extra loop inside TestNoUncodedErrorf so a
// failure names the emitter it is about, but the same machinery underneath: the
// two cannot end up disagreeing about what a call is.
//
// Commentf has no such guard and must not grow one -- it takes no code by
// decision, not by omission.
func TestNoUncodedWarnf(t *testing.T) {
	checkNoUncoded(t, "Warnf")
}

func checkNoUncoded(t *testing.T, fn string) {
	t.Helper()
	// The wrappers report on their caller's behalf, so they pass the
	// caller's `code` through rather than naming a number of their own.
	// Errorf only; see uncodedErrorfs.
	wrapper := map[string]bool{
		"optimize-expand-struct.go": true,
		"types.go":                  true,
		"optimize-stencil.go":       true,
	}
	for _, path := range sourceFiles(t) {
		base := filepath.Base(path)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range uncodedErrorfs(t, path, b, wrapper[base]) {
			if u.fn != fn {
				continue
			}
			t.Errorf("%s:%d: %s %s:\n\t%s", base, u.line, u.fn, u.why, u.text)
		}
	}
}

// TestEmitsCode pins the emitter/prose boundary directly, so the rule is
// checked on the shapes that matter rather than only on whatever the tree
// happens to contain today -- which right now contains no prose mention at all,
// and so would not notice the distinction being lost.
//
// Every shape is put through BOTH routes: the Go route (codeUses on a
// synthesised file, i.e. the AST walk plus the comment pass) and the text route
// (codesInText, which is what grammar.y gets).  They must agree.  A handful of
// shapes are not statements on their own -- a struct-literal field, an `if`
// header -- so those carry a `body` giving the Go context to embed them in;
// the shape itself is still what the text route sees.
func TestEmitsCode(t *testing.T) {
	for _, tc := range []struct {
		line string
		body string // Go context, when line is not a statement by itself
		want []string
	}{
		// Emitters.  The last two are the real parked ones -- E1051's
		// "//" form and E7028's, which sits inside a /* */ block, so the
		// line alone looks live.  Both still count: a parked diagnostic
		// keeps its number claimed.
		{line: `	yy.Errorf(E1234, "%s: undefined", name)`, want: []string{"E1234"}},
		{line: `	t.yy.Errorf(E1234, "x")`, want: []string{"E1234"}},
		{line: `	yyDollar[1].Errorf(E1234, "x")`, want: []string{"E1234"}},
		{line: `	yy.Errorf(-E1234, "wrapper reporting for its caller")`, want: []string{"E1234"}},
		{line: `	bad(&t.yy, E1234, "x")`, want: []string{"E1234"}},
		{line: `	bad(g.YYp(), E1234, "x")`, want: []string{"E1234"}},
		{line: `	idx, ok := structFieldInfo(st, f.Field, f.yy, E1234)`, want: []string{"E1234"}},
		{
			line: `	Expr: c.ExpandWith(expr, E1234),`,
			body: `	_ = Call{Expr: c.ExpandWith(expr, E1234)}`,
			want: []string{"E1234"},
		},
		{line: `		// yy.Errorf(E1234, "%s: undefined", name)`, want: []string{"E1234"}},
		{line: `			node.YYp().Errorf(E1234, "added twice")`, want: []string{"E1234"}},

		// A warning code is an origin on exactly the same terms.
		{line: `	s.lexer.Warnf(W9204, "%s:%d: still runs", f, l)`, want: []string{"W9204"}},
		{line: `		// s.lexer.Warnf(W9204, "parked warning")`, want: []string{"W9204"}},
		{line: `	warn(&t.yy, W9204, "a helper reporting for its caller")`, want: []string{"W9204"}},

		// Prose.  None of these claims an origin.
		{line: `// unlike W9204, this warning is different`},
		{line: `// unlike E1234, this case is different`},
		{line: `// I expect an error (E1234) will be reported`},
		{line: `// see E1234`},
		{line: `// E1234 and E5678 are both about scope`},
		{line: `// returns E1234, or nothing`},

		// Not a call argument at all.
		{line: `	msg := "E1234: undefined"`},
		{line: `	if code == E1234 {`, body: `	if code == E1234 {` + "\n\t}"},
		{line: `	n := base + E1234`},
		{line: `	xE1234(a)`},

		// The wrapper itself is not an origin: it names no number.
		{line: `	yy.Errorf(-code, "struct %s has no field %q", st.Name, f)`},

		// Neither letter matches a near miss.
		{line: `	yy.Errorf(W123, "three digits")`},
		{line: `	yy.Errorf(X1234, "not a diagnostic letter")`},
	} {
		if got := codesInText(tc.line); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("codesInText(%s)\n got %v\nwant %v", tc.line, got, tc.want)
		}
		body := tc.body
		if body == "" {
			body = tc.line
		}
		if got := codesInGoBody(t, body); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("codesInGoBody(%s)\n got %v\nwant %v", body, got, tc.want)
		}
	}
}

// TestEmitsCodeSplitCall pins what the AST route buys over the line-oriented
// one it replaced: an emitter call split across lines is seen, live or parked.
// There is no such call in the tree today, so nothing else would notice this
// being lost -- and the text route, which grammar.y still takes, genuinely
// cannot do it.  That asymmetry is deliberate and is the reason grammar.y's
// emitters must stay on one line.
func TestEmitsCodeSplitCall(t *testing.T) {
	for _, body := range []string{
		"\tyy.Errorf(\n\t\tE1234,\n\t\t\"split over three lines\")",
		"\t// yy.Errorf(\n\t//\tE1234,\n\t//\t\"parked, and split\")",
	} {
		if got := codesInGoBody(t, body); !reflect.DeepEqual(got, []string{"E1234"}) {
			t.Errorf("codesInGoBody(%q)\n got %v\nwant [E1234]", body, got)
		}
		for _, l := range strings.Split(body, "\n") {
			if got := codesInText(l); got != nil {
				t.Errorf("codesInText(%q) = %v, want nil -- a split call has no single line to match", l, got)
			}
		}
	}
}

// TestUncodedErrorf pins the call/prose boundary for the uncoded guard, for the
// same reason TestEmitsCode exists: the tree contains no prose that quotes an
// Errorf call, so the distinction could be lost again with nothing to notice.
//
// The commented-out cases are the settled design question.  A parked uncoded
// Errorf DOES trip the guard -- it is a real emitter, parked, and restoring it
// would restore an uncoded diagnostic -- which is the same answer
// TestDiagnosticCodes gives to "is a commented-out call a call".  There are no
// such sites in the tree; the rule costs nothing today and holds the two guards
// together.
func TestUncodedErrorf(t *testing.T) {
	for _, tc := range []struct {
		body    string
		wrapper bool // the file is one of the two code-forwarding helpers
		flag    bool // the guard should complain
	}{
		{body: `	yy.Errorf(E1234, "x")`},
		{body: `	t.yy.Errorf(-E1234, "x")`},
		{body: `	fmt.Errorf("not a diagnostic")`},

		// Warnf is judged by the same rule, and Commentf by none: it
		// takes no code, deliberately.
		{body: `	s.lexer.Warnf(W9204, "x")`},
		{body: `	s.lexer.Warnf("no code at all")`, flag: true},
		{body: `	s.lexer.Warnf(9204, "bare literal")`, flag: true},
		{body: `	s.lexer.Commentf("//: inlined %s()", n)`},
		{body: `	// s.lexer.Warnf("parked, and uncoded")`, flag: true},

		// A warning has no wrapper convention, so neither a forwarded
		// code nor a negated one is a wrapper -- in Errorf both are the
		// convention, in Warnf both would print a code that does not
		// exist.
		{body: `	s.lexer.Warnf(code, "x")`, wrapper: true, flag: true},
		{body: `	s.lexer.Warnf(-code, "x")`, wrapper: true, flag: true},
		{body: `	s.lexer.Warnf(-W9204, "x")`, flag: true},
		{body: `	s.lexer.Warnf(-W9204, "x")`, wrapper: true, flag: true},

		{body: `	yy.Errorf(1234, "bare literal")`, flag: true},
		{body: `	yy.Errorf("no code at all")`, flag: true},
		{body: `	yy.Errorf(n, "a variable that is not the wrapper's")`, flag: true},

		// The wrappers forward their caller's code; nobody else may.
		{body: `	yy.Errorf(-code, "x")`, wrapper: true},
		{body: `	yy.Errorf(code, "x")`, wrapper: true},
		{body: `	yy.Errorf(-code, "x")`, flag: true},

		// Prose that quotes a call is not a call.  This is the T10 defect.
		{body: `	// stops a bare x.Errorf("foo") reaching a user`},
		{body: `	// see Errorf(1234, ...) for the shape we reject`},

		// Parked emitters are calls, and are judged like any other.
		{body: `	// yy.Errorf(E1234, "x")`},
		{body: `	// yy.Errorf("x")`, flag: true},
		{body: `	// yy.Errorf(1234, "x")`, flag: true},
	} {
		src := []byte("package p\n\nfunc _() {\n" + tc.body + "\n}\n")
		got := len(uncodedErrorfs(t, "shape.go", src, tc.wrapper)) > 0
		if got != tc.flag {
			t.Errorf("uncodedErrorfs(%s, wrapper=%v) flagged=%v, want %v",
				tc.body, tc.wrapper, got, tc.flag)
		}
	}
}

// codeUse is one emitter call site: the code it names, and where.
type codeUse struct {
	code string // "E1234"
	line int    // 1-based, in the scanned file
	col  int    // 1-based, for stable ordering within a line
}

// codeUses returns the diagnostic codes that src -- the contents of path --
// EMITS, in source order.
//
// A code is emitted when it is passed as an ARGUMENT to a call.  That is the
// shape of every emitter we have: the code leads, as in
//
//	yy.Errorf(E1234, "...")            t.yy.Errorf(-E1234, "...")
//
// or it rides among a wrapper's arguments, because a helper reporting on its
// caller's behalf takes the code as a parameter rather than naming one:
//
//	bad(&t.yy, E4044, "...")           structFieldInfo(st, f.Field, f.yy, E4028)
//	bad(g.YYp(), E4049, "...")         c.ExpandWith(expr, E7032)
//
// so the test cannot just look for "Errorf(".  (Warnf and Commentf, the sibling
// recorders in lex.go, carry no code at all -- they take only a format -- so
// there is nothing else to match.)  A negative code marks a wrapper reporting
// for its caller and is the same origin, hence the optional minus.  A wrapper
// passing the VARIABLE code is correctly not a use: its caller is the origin.
//
// # Which files take which route
//
// .go files go through go/parser -- see eachCall.  Live emitters come from
// walking *ast.CallExpr, so the code is read from the call's real arguments: a
// call split over several lines is seen, and an E#### inside a string literal,
// an identifier or a struct tag is not, both by construction.  Parked emitters
// are found by re-parsing the text of the file's comments, which is a separate
// pass because a commented-out call is not an *ast.CallExpr.
//
// grammar.y is goyacc input, not Go, so go/parser cannot read it; it keeps the
// line-oriented scan (codesInText).  Every emitter in it sits on one line
// inside an action body, and its rule for "is this a call" is a textual
// approximation of the AST's -- TestEmitsCode holds the two to the same answers.
func codeUses(t *testing.T, path string, src []byte) []codeUse {
	t.Helper()
	var out []codeUse
	if filepath.Ext(path) != ".go" {
		for i, line := range strings.Split(string(src), "\n") {
			for j, c := range codesInText(line) {
				out = append(out, codeUse{code: c, line: i + 1, col: j})
			}
		}
		return out
	}
	eachCall(t, path, src, func(call *ast.CallExpr, at func(ast.Node) token.Position) {
		for _, a := range call.Args {
			if c, ok := codeArg(a); ok {
				p := at(a)
				out = append(out, codeUse{code: c, line: p.Line, col: p.Column})
			}
		}
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].line != out[j].line {
			return out[i].line < out[j].line
		}
		return out[i].col < out[j].col
	})
	return out
}

// uncodedCall is an emitter call the guard rejects: its first argument is not a
// diagnostic code, or it is one the emitter cannot render.
type uncodedCall struct {
	fn   string // "Errorf" or "Warnf"
	why  string // what is wrong with it, completing "<fn> <why>"
	line int
	text string
}

// diagEmitters are the NUMBERED recorders: a call to one of these must lead
// with a diagnostic code.  Commentf is deliberately absent -- it takes no code
// at all, by the same 2026-07-31 ruling that gave Warnf one, and its doc comment
// in lex.go says so.  Adding it here would be the "correction" that ruling
// exists to refuse.
var diagEmitters = []string{"Errorf", "Warnf"}

// uncodedErrorfs returns the emitter calls in src -- the contents of path --
// that do not lead with a diagnostic code.  wrapperOK admits the helpers that
// forward their caller's `code`.
//
// That forwarding allowance is ERRORF'S ONLY.  Errorf reads a negative code as
// "a wrapper is reporting for its caller"; Warnf implements no such convention
// -- every warning names its own number at the site that decided to warn -- so a
// forwarded code in a Warnf is not a wrapper, it is a warning with no number,
// and would render as garbage besides.
//
// It takes the same routes as codeUses: the AST plus the comment pass for .go,
// the line scan for grammar.y.  fmt.Errorf is not a diagnostic and is skipped;
// a bare Errorf(...) with no receiver is not one either, and there are none.
func uncodedErrorfs(t *testing.T, path string, src []byte, wrapperOK bool) []uncodedCall {
	t.Helper()
	lines := strings.Split(string(src), "\n")
	text := func(n int) string {
		if n >= 1 && n <= len(lines) {
			return strings.TrimSpace(lines[n-1])
		}
		return ""
	}
	var out []uncodedCall
	if filepath.Ext(path) != ".go" {
		for i, line := range lines {
			m := uncodedErrorfText.FindStringSubmatch(line)
			if m == nil || strings.Contains(line, "fmt.Errorf") {
				continue
			}
			out = append(out, uncodedCall{
				fn: m[1], why: "without a code constant",
				line: i + 1, text: strings.TrimSpace(line),
			})
		}
		return out
	}
	eachCall(t, path, src, func(call *ast.CallExpr, at func(ast.Node) token.Position) {
		fn := emitterName(call.Fun)
		if fn == "" || len(call.Args) == 0 {
			return
		}
		add := func(why string) {
			l := at(call).Line
			out = append(out, uncodedCall{fn: fn, why: why, line: l, text: text(l)})
		}
		if _, ok := codeArg(call.Args[0]); ok {
			// A NEGATIVE code is Errorf's wrapper convention and
			// nothing else.  Warnf does not implement it: it would
			// index diagName below zero and print "E-9204: ".
			if u, ok := call.Args[0].(*ast.UnaryExpr); ok && u.Op == token.SUB && fn != "Errorf" {
				add("with a NEGATIVE code -- only Errorf reads that as " +
					"\"a wrapper is reporting for its caller\"")
			}
			return
		}
		if wrapperOK && fn == "Errorf" && isForwardedCode(call.Args[0]) {
			return
		}
		add("without a code constant")
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].line < out[j].line })
	return out
}

// uncodedErrorfText is the grammar.y form of the uncoded-emitter test: a first
// argument that starts as a number, a string, a rune or a lower-case name --
// i.e. anything that is not an E####/W#### constant.  grammar.y contains no
// Warnf today; it is here so the two routes ask the same question.
var uncodedErrorfText = regexp.MustCompile(`\.(Errorf|Warnf)\(\s*(?:\d|"|'|[a-z])`)

// eachCall calls fn for every call expression in the Go source src, LIVE and
// PARKED, with a function mapping a node inside the call back to its position
// in src.
//
// Live calls come from an ordinary AST walk.  Parked ones -- an emitter that
// has been commented out -- are not in the AST as calls, only as comment TEXT,
// so they get a second pass: the comment's text is re-parsed as Go, and what
// parses is walked the same way.  That is also the test for whether a comment
// is a parked call at all.  Prose does not parse, which is exactly the
// distinction both guards need and the one a regex kept getting wrong.
func eachCall(t *testing.T, path string, src []byte, fn func(*ast.CallExpr, func(ast.Node) token.Position)) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			fn(c, func(n ast.Node) token.Position { return fset.Position(n.Pos()) })
		}
		return true
	})
	for _, g := range f.Comments {
		lines := commentLines(fset, g)
		first := fset.Position(g.Pos()).Line
		// A whole group first, so a parked call spanning several lines
		// is seen.  If prose in the group stops it parsing, fall back
		// to line at a time: a one-line parked call still reads as Go
		// where the prose around it does not.  scope.go's E7028 is
		// exactly that shape.
		if walkGoFragment(strings.Join(lines, "\n"), first, fn) {
			continue
		}
		for i, l := range lines {
			walkGoFragment(l, first+i, fn)
		}
	}
}

// walkGoFragment parses text as the body of a Go function and, if it parses,
// calls fn for every call expression in it.  first is the line in the real file
// that text's first line came from.  It reports whether text parsed.
func walkGoFragment(text string, first int, fn func(*ast.CallExpr, func(ast.Node) token.Position)) bool {
	const header = "package p\nfunc _() {\n" // two lines before text
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "fragment.go", header+text+"\n}\n", 0)
	if err != nil {
		return false
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			fn(c, func(n ast.Node) token.Position {
				p := fset.Position(n.Pos())
				p.Line += first - 3 // text's line 1 is the fragment's line 3
				return p
			})
		}
		return true
	})
	return true
}

// commentLines returns the text of a comment group with its markers removed,
// one entry per line of the FILE it came from, so index i is line g's first
// line + i.  Blank entries are lines the group spans but says nothing on.
func commentLines(fset *token.FileSet, g *ast.CommentGroup) []string {
	first := fset.Position(g.Pos()).Line
	out := make([]string, fset.Position(g.End()).Line-first+1)
	put := func(i int, s string) {
		if i >= 0 && i < len(out) {
			out[i] = s
		}
	}
	for _, c := range g.List {
		at := fset.Position(c.Pos()).Line - first
		if strings.HasPrefix(c.Text, "//") {
			put(at, "  "+c.Text[2:])
			continue
		}
		body := strings.TrimSuffix(strings.TrimPrefix(c.Text, "/*"), "*/")
		for i, l := range strings.Split(body, "\n") {
			if i == 0 {
				l = "  " + l
			}
			put(at+i, l)
		}
	}
	return out
}

// codeName matches a diagnostic-code identifier and nothing else: E12345 and
// xE1234 are not codes.  A W#### warning code counts exactly as an E#### does --
// one origin, named once -- so the matcher takes both letters and everything
// downstream of it is indifferent to which.
var codeName = regexp.MustCompile(`^[EW]\d{4}$`)

// codeArg reports the diagnostic code an argument names, if it names one.  The
// optional unary minus is the wrapper convention -- a negative code marks a
// helper reporting for its caller, and is the same origin.
func codeArg(e ast.Expr) (string, bool) {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		e = u.X
	}
	id, ok := e.(*ast.Ident)
	if !ok || !codeName.MatchString(id.Name) {
		return "", false
	}
	return id.Name, true
}

// emitterName reports which numbered recorder fun names, or "" for anything
// else.  Every emitter is a METHOD call, since they all go through a yySymType
// or a yyLex.  fmt.Errorf is not one.
func emitterName(fun ast.Expr) string {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	found := false
	for _, n := range diagEmitters {
		if sel.Sel.Name == n {
			found = true
			break
		}
	}
	if !found {
		return ""
	}
	if x, ok := sel.X.(*ast.Ident); ok && x.Name == "fmt" {
		return ""
	}
	return sel.Sel.Name
}

// isForwardedCode reports whether an argument is the wrappers' `code` parameter
// being passed through, which is not an origin: the caller is.
func isForwardedCode(e ast.Expr) bool {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		e = u.X
	}
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "code"
}

// codesInGoBody runs the Go route over body, embedded in a function, so
// TestEmitsCode can pin one shape at a time against the real matcher.
func codesInGoBody(t *testing.T, body string) []string {
	t.Helper()
	src := []byte("package p\n\nfunc _() {\n" + body + "\n}\n")
	var out []string
	for _, u := range codeUses(t, "shape.go", src) {
		out = append(out, u.code)
	}
	return out
}

// codeRef finds a candidate diagnostic-code token; codesInText decides whether
// it is really being emitted.
var codeRef = regexp.MustCompile(`\b([EW]\d{4})\b`)

// codesInText returns the diagnostic codes that one LINE emits, in order.  This
// is the grammar.y route: goyacc input cannot be parsed by go/parser, so "is
// this a call argument" has to be decided textually.  It requires three things
// of each candidate -- that it ends an argument (followed by "," or ")"), that
// it starts one (after "(" or ",", allowing the wrapper minus), and that the
// enclosing "(" belongs to something actually CALLED.  That last test is what
// kills the prose shape "an error (E1234)", which has no callee.
//
// Whether the line is commented out is deliberately not consulted, for the same
// reason the Go route re-parses comments: a parked emitter keeps its number.
func codesInText(line string) []string {
	var out []string
	for _, m := range codeRef.FindAllStringSubmatchIndex(line, -1) {
		lo, hi := m[0], m[1]
		// It must sit at the end of an argument: ",", or the ")" that
		// closes the call.
		if rest := strings.TrimLeft(line[hi:], " \t"); rest == "" || (rest[0] != ',' && rest[0] != ')') {
			continue
		}
		// ... and at the START of one: after "(" or ",", allowing the
		// wrapper convention's unary minus.
		pre := strings.TrimRight(line[:lo], " \t")
		pre = strings.TrimRight(strings.TrimSuffix(pre, "-"), " \t")
		if pre == "" || (pre[len(pre)-1] != '(' && pre[len(pre)-1] != ',') {
			continue
		}
		// ... inside the argument list of something actually CALLED.
		if !inCallArgs(pre) {
			continue
		}
		out = append(out, line[m[2]:m[3]])
	}
	return out
}

// inCallArgs reports whether pre -- the text of a line up to some argument --
// ends inside the argument list of a named call.  It scans left for the "(" that
// is still open, skipping balanced pairs so a nested call among the earlier
// arguments -- bad(g.YYp(), E4049) -- does not fool it, and requires that "(" to be
// preceded by an identifier byte.  That last requirement is what separates
// "Errorf(E1234" from prose like "an error (E1234)".
func inCallArgs(pre string) bool {
	for i, depth := len(pre)-1, 0; i >= 0; i-- {
		switch pre[i] {
		case ')':
			depth++
		case '(':
			if depth > 0 {
				depth--
				continue
			}
			return i > 0 && isIdentByte(pre[i-1])
		}
	}
	return false
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' ||
		c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// The reserved warning block.  This is package script_test, so it cannot see
// warnFirst/warnLast in diagnostics.go -- checkWarnBlockBounds holds the two
// copies together, because a guard reading 9200-9299 while the compiler spells
// its codes off a different range would enforce nothing and look fine.
const (
	warnBlockFirst = 9200
	warnBlockLast  = 9299
)

// checkWarnBlockBounds verifies diagnostics.go bounds the warning block where
// this file thinks it does.
func checkWarnBlockBounds(t *testing.T) {
	t.Helper()
	b, err := os.ReadFile("diagnostics.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		name string
		val  int
	}{{"warnFirst", warnBlockFirst}, {"warnLast", warnBlockLast}} {
		re := regexp.MustCompile(`(?m)^\t` + want.name + `\s*=\s*(\d+)`)
		m := re.FindSubmatch(b)
		if m == nil {
			t.Errorf("diagnostics.go declares no %s -- the reservation guard has "+
				"nothing to agree with", want.name)
			continue
		}
		if got, _ := strconv.Atoi(string(m[1])); got != want.val {
			t.Errorf("diagnostics.go has %s = %d but the guard uses %d -- move both "+
				"or the reservation is unchecked", want.name, got, want.val)
		}
	}
}

type declGroup struct {
	lead  int
	names []string
}

func readDeclared(t *testing.T) (map[string]int, []declGroup) {
	t.Helper()
	b, err := os.ReadFile("diagnostics.go")
	if err != nil {
		t.Fatal(err)
	}
	decl := map[string]int{}
	var groups []declGroup
	head := regexp.MustCompile(`^// (\d)xxx |^// 9(\d)xx |^// (9999) `)
	// E#### or W####.  A W92nn under the 92xx heading satisfies the
	// leading-digit rule unchanged: the letter says what KIND it is, the
	// digits still say which category.
	line := regexp.MustCompile(`^\t([EW]\d{4})\s*=\s*(\d+)`)
	cur := -1
	for _, l := range strings.Split(string(b), "\n") {
		if m := head.FindStringSubmatch(l); m != nil {
			switch {
			case m[1] != "":
				cur, _ = strconv.Atoi(m[1])
			default:
				cur = 9
			}
			groups = append(groups, declGroup{lead: cur})
			continue
		}
		if m := line.FindStringSubmatch(l); m != nil {
			v, _ := strconv.Atoi(m[2])
			decl[m[1]] = v
			if len(groups) > 0 {
				groups[len(groups)-1].names = append(groups[len(groups)-1].names, m[1])
			}
		}
	}
	return decl, groups
}

func sourceFiles(t *testing.T) []string {
	t.Helper()
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		n := e.Name()
		if n == "grammar.go" || strings.HasSuffix(n, "_test.go") {
			continue // generated / tests
		}
		if strings.HasSuffix(n, ".go") || n == "grammar.y" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}
