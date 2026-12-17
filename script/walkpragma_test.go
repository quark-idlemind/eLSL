package script

// Tests for #pragma show-walks and show-walks-inline: the per-node walk counts
// of elslc --walks, in the compiled output.  See the end of walkcount.go.

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// walksTable extracts the show-walks table from a compile's report output,
// with the "//: " prefix taken off each line, or "" if there is none.
func walksTable(out string) string {
	i := strings.Index(out, "//:\n//: Walks:\n")
	if i < 0 {
		return ""
	}
	var b strings.Builder
	for _, l := range strings.SplitAfter(out[i+len("//:\n//: Walks:\n"):], "\n") {
		if !strings.HasPrefix(l, "//: ") {
			break
		}
		b.WriteString(strings.TrimPrefix(l, "//: "))
	}
	return b.String()
}

func parseWalks(t *testing.T, name, src string, pragmas ...string) (Result, string) {
	t.Helper()
	p := New(nil)
	p.Pragmas = append([]string{"verify-output"}, pragmas...)
	var out bytes.Buffer
	r := p.Parse(&out, name, []byte(src))
	if r.Fatal || r.Script == nil || len(r.Errors) > 0 {
		t.Fatalf("%s did not compile: %v\n%s", name, r.Errors, out.String())
	}
	return r, out.String()
}

// TestShowWalksTable: the show-walks table is WriteWalkReport's, and its
// counts are final -- nothing that runs after it in Parse (results, the
// verify-output re-parse) moves them, so the table written during the compile
// is the one --walks would print after it.
func TestShowWalksTable(t *testing.T) {
	r, out := parseWalks(t, "table.lsl", censusScript, "show-walks")
	got := walksTable(out)
	if got == "" {
		t.Fatalf("no show-walks table in the report output:\n%s", out)
	}
	var want strings.Builder
	WriteWalkReport(&want, r.Script)
	if got != want.String() {
		t.Errorf("the show-walks table is not the --walks report of the finished compile.\n"+
			"table:\n%s\nreport:\n%s", got, want.String())
	}
	if text := r.Script.String(); strings.Contains(text, "walks:") {
		t.Errorf("show-walks alone annotated the code:\n%s", text)
	}

	// Without the pragma, or with it turned back off, there is no table.
	for _, pragmas := range [][]string{nil, {"show-walks", "-show-walks"}} {
		_, out := parseWalks(t, "off.lsl", censusScript, pragmas...)
		if strings.Contains(out, "Walks:") {
			t.Errorf("%v: a table without show-walks:\n%s", pragmas, out)
		}
	}
	_, out = parseWalks(t, "src.lsl", "#pragma show-walks\n#pragma -show-walks\n"+censusScript)
	if strings.Contains(out, "Walks:") {
		t.Errorf("#pragma -show-walks left the table on:\n%s", out)
	}
}

// TestShowWalksInline: each function, handler, state and block carries its
// count on its opening line; the counts are the report's; rendering reads them
// without moving them; and the annotated text is still a script.
func TestShowWalksInline(t *testing.T) {
	r, _ := parseWalks(t, "inline.lsl", censusScript, "show-walks-inline")
	rows := WalkReport(r.Script)
	count := func(kind, name string) int { return walkRow(t, rows, kind, name).Count }
	text := r.Script.String()
	for _, want := range []string{
		fmt.Sprintf("twice(integer n) { // walks: function %d, body %d\n",
			count("function", "twice"), count("block", "twice: body")),
		fmt.Sprintf("default { // walks: state %d\n", count("state", "default")),
		fmt.Sprintf("state two { // walks: state %d\n", count("state", "two")),
		fmt.Sprintf("state_entry() { // walks: event %d, body %d\n",
			count("event", "default.state_entry"), count("block", "default.state_entry: body")),
		fmt.Sprintf(") { // walks: %d\n", count("block", "default.state_entry: for")),
		fmt.Sprintf(") { // walks: %d\n", count("block", "default.state_entry: if")),
		fmt.Sprintf("} else { // walks: %d\n", count("block", "default.state_entry: else")),
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
	// Every row has its count on the code but the script's, and a function or
	// handler shares its note with its body.
	want := 0
	for _, row := range rows {
		if row.Kind == "state" || row.Kind == "block" {
			want++
		}
	}
	if n := strings.Count(text, " // walks: "); n != want {
		t.Errorf("%d inline notes for %d nodes:\n%s", n, want, text)
	}

	if again := r.Script.String(); again != text {
		t.Errorf("rendering twice gave two texts; rendering is walking the tree")
	}
	if after := WalkReport(r.Script); fmt.Sprint(after) != fmt.Sprint(rows) {
		t.Errorf("rendering moved the counts:\nbefore: %v\nafter:  %v", rows, after)
	}

	// The annotated text re-parses as standard LSL, and is the plain
	// compile's text with the notes added: nothing else changed.
	re := New(nil)
	re.Pragmas = []string{"standard", "no-optimize"}
	var out bytes.Buffer
	if r2 := re.Parse(&out, "reparse.lsl", []byte(text)); r2.Fatal || len(r2.Errors) > 0 {
		t.Errorf("annotated output does not re-parse: %v\n%s", r2.Errors, text)
	}
	plain, _ := parseWalks(t, "inline.lsl", censusScript)
	if want := plain.Script.String(); stripWalkNotes(text) != want {
		t.Errorf("show-walks-inline changed more than the notes:\n%s\nplain:\n%s", text, want)
	}
}

// stripWalkNotes removes the show-walks-inline comments from text.
func stripWalkNotes(text string) string {
	return regexp.MustCompile(` // walks: [^/\n]*`).ReplaceAllString(text, "")
}

// TestShowWalksInlineShapes covers the places a block prints without braces
// of its own, and the layouts a // comment would break.
func TestShowWalksInlineShapes(t *testing.T) {
	// A block that is the only statement of another prints one pair of
	// braces; both counts are on it.  --noopt keeps the nesting.
	r, _ := parseWalks(t, "nested.lsl",
		"default { state_entry() { integer n; { { llOwnerSay((string)n); } } } }",
		"no-optimize", "show-walks-inline")
	text := r.Script.String()
	if !regexp.MustCompile(`\{ // walks: \d+, nested \d+\n`).MatchString(text) {
		t.Errorf("no note naming the nested block in:\n%s", text)
	}

	// A braceless body holding an unscoped label prints without braces
	// (Block.String), so it has no line of its own to carry a note -- and
	// must not grow a comment that swallows code.
	src := "default { state_entry() { integer n = (integer)llFrand(2); if (n) @L; jump L; llOwnerSay(\"x\"); } }"
	r, _ = parseWalks(t, "label.lsl", src, "no-optimize", "show-walks-inline")
	text = r.Script.String()
	if !strings.Contains(text, "if (n) @ L;\n") {
		t.Errorf("the braceless label body changed shape:\n%s", text)
	}

	// With pragmas on, provenance stays the tail of its line.
	r, _ = parseWalks(t, "prov.lsl", censusScript, "show-walks-inline", "provenance")
	text = r.Script.String()
	if !regexp.MustCompile(`default \{ // walks: state \d+ //# :\d+:\n`).MatchString(text) {
		t.Errorf("the walk note is not ahead of the provenance comment:\n%s", text)
	}

	// A layout with no line breaks gets a /* */ note, which ends.
	p := New(nil)
	p.Newline, p.Indent, p.Space = "", "", ""
	p.Pragmas = []string{"show-walks-inline"}
	var out bytes.Buffer
	r = p.Parse(&out, "squeezed.lsl", []byte(censusScript))
	if r.Fatal || r.Script == nil {
		t.Fatalf("squeezed compile failed: %v", r.Errors)
	}
	text = r.Script.String()
	if strings.Contains(text, "//") || !strings.Contains(text, "/* walks: state ") {
		t.Errorf("a one-line layout got a // note, or none:\n%s", text)
	}
	p2 := New(nil)
	p2.Newline, p2.Indent, p2.Space = "", "", ""
	p2.Pragmas = []string{"standard", "no-optimize"}
	if r2 := p2.Parse(&out, "squeezed-reparse.lsl", []byte(text)); r2.Fatal || len(r2.Errors) > 0 {
		t.Errorf("one-line annotated output does not re-parse: %v\n%s", r2.Errors, text)
	}
}

// TestShowWalksElidedFunction: an elided function is in the table (WalkReport
// finds it through Script.Elided) but is not printed, so inline mode has
// nothing to put its count on.
func TestShowWalksElidedFunction(t *testing.T) {
	r, _ := parseWalks(t, "elided.lsl", censusScript, "show-walks-inline")
	var twice *Function
	for _, g := range r.Script.Globals.Globals {
		if f, ok := g.(*Function); ok && f.Name == "twice" {
			twice = f
		}
	}
	if twice == nil {
		t.Fatal("the fixture lost its function")
	}
	r.Script.elide(twice, "")
	text := r.Script.String()
	if strings.Contains(text, "twice(integer") || strings.Contains(text, "walks: function") {
		t.Errorf("the elided function, or a note for it, was printed:\n%s", text)
	}
	walkRow(t, WalkReport(r.Script), "function", "twice (elided)")
}

// TestShowWalksPrettyPrint: --pp writes the pragmas back, like any source
// pragma, and prints no counts -- it does not optimize, and a count in --pp
// text would make formatting a file twice give two answers.
func TestShowWalksPrettyPrint(t *testing.T) {
	src := "#pragma show-walks\n#pragma show-walks-inline\n" + censusScript
	r, out := parseWalks(t, "pp.lsl", src, "pretty-print")
	text := r.Script.String()
	if !strings.HasPrefix(text, "#pragma show-walks\n#pragma show-walks-inline\n") {
		t.Errorf("--pp did not write the pragmas back:\n%s", text)
	}
	if strings.Contains(text, "walks:") || strings.Contains(out, "Walks:") {
		t.Errorf("--pp printed walk counts:\n%s%s", out, text)
	}
}
