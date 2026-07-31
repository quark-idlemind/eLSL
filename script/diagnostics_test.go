package script_test

import (
	"fmt"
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
//   - the constant's value matches its name (E1234 == 1234)
//   - the leading digit matches the category the constant is declared under
//
// Duplicate constant NAMES are already a compile error, which is why the value
// check matters: it is the only way E1234 = 1235 gets caught.
//
// A USE is an emitter CALL SITE -- see emitsCode for exactly what that means and
// why prose does not qualify.  A commented-out call still counts: disabling a
// diagnostic parks its number at that site, which is what "one origin forever"
// asks for.  A comment that merely NAMES a code claims nothing and counts for
// nothing; counting those made the guard fail on its own cross-references.
func TestDiagnosticCodes(t *testing.T) {
	decl, declOrder := readDeclared(t)
	if len(decl) == 0 {
		t.Fatal("no diagnostic codes declared -- did diagnostics.go move?")
	}

	used := map[string][]string{}
	for _, path := range sourceFiles(t) {
		if filepath.Base(path) == "diagnostics.go" {
			continue // the declarations themselves
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			for _, name := range emitsCode(line) {
				at := fmt.Sprintf("%s:%d", filepath.Base(path), i+1)
				used[name] = append(used[name], at)
			}
		}
	}

	for name, val := range decl {
		want, err := strconv.Atoi(strings.TrimPrefix(name, "E"))
		if err != nil {
			t.Errorf("%s: not a four-digit code", name)
			continue
		}
		if val != want {
			t.Errorf("%s is declared as %d -- the value must match the name", name, val)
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

// TestEmitsCode pins the emitter/prose boundary directly, so the rule is
// checked on the shapes that matter rather than only on whatever the tree
// happens to contain today -- which right now contains no prose mention at all,
// and so would not notice the distinction being lost.
func TestEmitsCode(t *testing.T) {
	for _, tc := range []struct {
		line string
		want []string
	}{
		// Emitters.  The last two are the real parked ones -- E1051's
		// "//" form and E7028's, which sits inside a /* */ block, so the
		// line alone looks live.  Both still count: a parked diagnostic
		// keeps its number claimed.
		{`	yy.Errorf(E1234, "%s: undefined", name)`, []string{"E1234"}},
		{`	t.yy.Errorf(E1234, "x")`, []string{"E1234"}},
		{`	yyDollar[1].Errorf(E1234, "x")`, []string{"E1234"}},
		{`	yy.Errorf(-E1234, "wrapper reporting for its caller")`, []string{"E1234"}},
		{`	bad(&t.yy, E1234, "x")`, []string{"E1234"}},
		{`	bad(g.YYp(), E1234, "x")`, []string{"E1234"}},
		{`	idx, ok := structFieldInfo(st, f.Field, f.yy, E1234)`, []string{"E1234"}},
		{`	Expr: c.ExpandWith(expr, E1234),`, []string{"E1234"}},
		{`		// yy.Errorf(E1234, "%s: undefined", name)`, []string{"E1234"}},
		{`			node.YYp().Errorf(E1234, "added twice")`, []string{"E1234"}},

		// Prose.  None of these claims an origin.
		{`// unlike E1234, this case is different`, nil},
		{`// I expect an error (E1234) will be reported`, nil},
		{`// see E1234`, nil},
		{`// E1234 and E5678 are both about scope`, nil},
		{`// returns E1234, or nothing`, nil},

		// Not a call argument at all.
		{`	msg := "E1234: undefined"`, nil},
		{`	if code == E1234 {`, nil},
		{`	n := base + E1234`, nil},
		{`	xE1234(a)`, nil},

		// The wrapper itself is not an origin: it names no number.
		{`	yy.Errorf(-code, "struct %s has no field %q", st.Name, f)`, nil},
	} {
		if got := emitsCode(tc.line); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("emitsCode(%s)\n got %v\nwant %v", tc.line, got, tc.want)
		}
	}
}

// TestNoUncodedErrorf keeps the surface closed: a new diagnostic cannot be added
// without a code.  The signature already forces an int, but an author can pass a
// bare literal and sidestep the registry, which is the failure this catches.
func TestNoUncodedErrorf(t *testing.T) {
	bad := regexp.MustCompile(`\.Errorf\(\s*(?:\d|"|'|[a-z])`)
	allowed := map[string]bool{
		// The two wrappers take the code from their caller.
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
		for i, line := range strings.Split(string(b), "\n") {
			if !bad.MatchString(line) || strings.Contains(line, "fmt.Errorf") {
				continue
			}
			if allowed[base] && strings.Contains(line, "Errorf(code,") {
				continue
			}
			t.Errorf("%s:%d: Errorf without a code constant:\n\t%s",
				base, i+1, strings.TrimSpace(line))
		}
	}
}

// codeRef finds a candidate diagnostic-code token; emitsCode decides whether it
// is really being emitted.
var codeRef = regexp.MustCompile(`\bE(\d{4})\b`)

// emitsCode returns the diagnostic codes that line EMITS, in order.
//
// A code is emitted when it is passed as an argument to a NAMED call.  That is
// the shape of every emitter we have: the code leads, as in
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
// Whether the line is commented out is deliberately not consulted.  A
// commented-out emitter is a parked diagnostic and keeps its number claimed;
// see TestDiagnosticCodes.  What this does exclude is prose, which fails to be
// a call argument:
//
//	// unlike E1234, this case ...            -- not after '(' or ','
//	// I expect an error (E1234) to fire      -- '(' has no callee before it
//	// see E1234                              -- not after '(' or ','
//
// and, for the same reason, a code inside an ordinary string, an identifier, or
// a struct tag.
func emitsCode(line string) []string {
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
		out = append(out, "E"+line[m[2]:m[3]])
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
	line := regexp.MustCompile(`^\tE(\d{4})\s*=\s*(\d+)`)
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
			decl["E"+m[1]] = v
			if len(groups) > 0 {
				groups[len(groups)-1].names = append(groups[len(groups)-1].names, "E"+m[1])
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
