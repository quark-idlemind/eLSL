package script_test

import (
	"fmt"
	"os"
	"path/filepath"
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
func TestDiagnosticCodes(t *testing.T) {
	decl, declOrder := readDeclared(t)
	if len(decl) == 0 {
		t.Fatal("no diagnostic codes declared -- did diagnostics.go move?")
	}

	used := map[string][]string{}
	ref := regexp.MustCompile(`\bE(\d{4})\b`)
	for _, path := range sourceFiles(t) {
		if filepath.Base(path) == "diagnostics.go" {
			continue // the declarations themselves
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			for _, m := range ref.FindAllStringSubmatch(line, -1) {
				at := fmt.Sprintf("%s:%d", filepath.Base(path), i+1)
				used["E"+m[1]] = append(used["E"+m[1]], at)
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
