package script

import (
	"fmt"
	"io"
	"runtime"
	"sort"
	"strings"
)

// Walk counting.
//
// The compiler's unit of work is the traversal: nearly every pass in Translate
// and Optimize is one `s.Walk(...)` over the entire program, and a pass added in
// a year that walks twice where one traversal would do costs that on every
// compile, forever.  Wall time cannot see it -- it moves with the machine, the
// load, and whatever the callback happens to do.  A count can.  It is the same
// number everywhere, it does not drift, and a change in it is a fact rather than
// a measurement.  That is why it is reported in Result.WalkCount rather than
// left to a profiler.
//
// The counter itself is not here: a node type opts in by declaring a WalkCount
// field, and generators/generate emits the increment into that type's Walk.
// Script declares it, so Script.WalkCount is the whole-tree count; Function,
// Event, State and Block declare it too, for the per-node report at the end of
// this file.  Nothing in
// this file has to be kept in step with the generated Walk methods, which is the
// point of doing it that way round.
//
// What IS here is the per-pass attribution underneath the count -- which pass
// asked for each walk.  That is what identifies two passes worth merging into
// one traversal, and it costs a runtime.Callers, so it is off unless something
// asks for it.  Attributing every Walk call rather than every Script.Walk is not
// an option either way: Walk is recursive, so "a Walk call" and "a node visited"
// are the same event, and a per-node runtime.Callers would cost more than
// several of the passes it is measuring.  So the census is charged by Script's
// Walk alone, and the types below it only increment their own counts.

// walkCensus, when non-nil, additionally attributes each whole-tree walk to the
// pass that asked for it.  It is a measurement mode: NOT concurrency-safe, and
// enabled only around a single-threaded run by startWalkCensus.  Making it safe
// would put an atomic on the hot path of the thing being measured.
var walkCensus *passCensus

// passCensus accumulates whole-tree walks, in total and per calling pass.
type passCensus struct {
	total  int
	byPass map[string]int
	// order is the same walks in the order they happened, which is the only
	// thing here that can answer a question about WHERE in the pipeline a walk
	// sits rather than how many there are.  A check placed at the end of
	// Optimize and a check placed before the tail passes produce identical
	// totals, so a count cannot tell them apart and an ordered list can.
	// Recorded only while attribution is on, i.e. never in a real compile.
	order []string
}

// charge attributes one whole-tree walk to the function that asked for it.
//
// The frame named is the caller of Walk.  A pass whose walk sits in a local
// helper is charged to the helper, which is the honest answer: the helper is
// what would have to be merged with something.
func (w *passCensus) charge() {
	w.total++
	// runtime.Callers(0) is itself, 1 is passName, 2 is here, 3 is Script.Walk
	// -- so 4 is the pass that asked for the walk.
	name := passName(4)
	if name == "" {
		name = "?"
	}
	w.byPass[name]++
	w.order = append(w.order, name)
}

// passName is the compiler-side name of the function skip frames up the stack,
// with the package path trimmed off: "(*Script).CheckVars" is what a reader
// wants, not
// "github.com/quark-idlemind/elsl/script.(*Script).CheckVars".  It returns ""
// if the stack cannot be read.
//
// Shared by the walk census and by the verify-tree check's pass attribution --
// both answer "which pass are we inside", and both pay a runtime.Callers only
// when something has explicitly been switched on.
func passName(skip int) string {
	var pc [1]uintptr
	if runtime.Callers(skip, pc[:]) < 1 {
		return ""
	}
	frame, _ := runtime.CallersFrames(pc[:]).Next()
	name := frame.Function
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimPrefix(name, "script.")
}

// startWalkCensus turns per-pass attribution on, returning the previous counter
// so a caller can restore it.
func startWalkCensus() *passCensus {
	prev := walkCensus
	walkCensus = &passCensus{byPass: map[string]int{}}
	return prev
}

// stopWalkCensus turns attribution off, restoring prev, and returns the counts.
func stopWalkCensus(prev *passCensus) *passCensus {
	got := walkCensus
	walkCensus = prev
	return got
}

// Total reports the whole-tree walks counted.
func (w *passCensus) Total() int { return w.total }

// ByPass reports the per-pass counts, most walks first, as parallel slices so
// the caller need not know the type.
func (w *passCensus) ByPass() (names []string, counts []int) {
	for n := range w.byPass {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if w.byPass[names[i]] != w.byPass[names[j]] {
			return w.byPass[names[i]] > w.byPass[names[j]]
		}
		return names[i] < names[j]
	})
	for _, n := range names {
		counts = append(counts, w.byPass[n])
	}
	return names, counts
}

// Count reports the walks charged to one pass, by the name ByPass gives it.
func (w *passCensus) Count(pass string) int { return w.byPass[pass] }

// LastIndexOf reports the position of the LAST walk charged to pass, or -1 if it
// made none.  Comparing two of these is how a caller asks which of two passes
// walked the tree later -- see the order field.
func (w *passCensus) LastIndexOf(pass string) int {
	for i := len(w.order) - 1; i >= 0; i-- {
		if w.order[i] == pass {
			return i
		}
	}
	return -1
}

// Add folds other into w, for aggregating a corpus.
//
// The per-walk ORDER is deliberately not merged: a position within one compile
// means something, and a position within a concatenation of two thousand of them
// means nothing, so an aggregate reports -1 from LastIndexOf rather than a
// number that would invite the wrong reading.
func (w *passCensus) Add(other *passCensus) {
	w.total += other.total
	for n, c := range other.byPass {
		w.byPass[n] += c
	}
}

// walkCountOf reports the walks n has been the root of, through the WalkCounter
// interface rather than by naming a concrete node type.  That is the whole
// reason the interface exists: a node type that opts in later is picked up here
// with no change, and a caller doing per-node reporting writes the same three
// lines instead of a type switch over every node kind.
//
// A type that does not count returns 0, as does a nil node -- a compile that
// failed in the lexer never built a tree, and results() still has to produce a
// Result.
//
// The Skip check is not redundant with the nil check above it: a typed nil in a
// non-nil interface (a (*Script)(nil) from a failed parse) passes `n == nil` and
// would then be dereferenced by the accessor.  Skip is how the rest of the
// package spells that question.
func walkCountOf(n Node) int {
	if n == nil {
		return 0
	}
	if s, ok := n.(Skip); ok && s.Skip() {
		return 0
	}
	if wc, ok := n.(WalkCounter); ok {
		return wc.GetWalkCount()
	}
	return 0
}

// Per-node walk counts (T28).
//
// Script.WalkCount says how many times the whole program was walked.  It cannot
// say WHICH SUBTREES were walked more often than that -- a block that one pass
// re-walks on its own twenty times while its siblings see only the whole-tree
// walks -- and that is where merging traversals pays.  Function, Event, State
// and Block also declare WalkCount, so each of them counts every walk that
// reached it (see WalkCounter), and WalkReport reads those counts back.
//
// The report is a separate output (elslc --walks, on stderr), not a mode of
// --attribute: the attributed text is re-parsed by the guard, and a new kind of
// line in it is a new way for that re-parse to fail (T22).

// NodeWalks is one row of the per-node walk report.
type NodeWalks struct {
	// Count is the walks that reached the node during the compile.
	Count int
	// Kind is "script", "state", "event", "function" or "block".
	Kind string
	// Name says which one: "default", "default.state_entry", "twice", and for
	// a block its owner and what holds it -- "default.state_entry: if".  An
	// elided function (inlined and dropped, or unused) ends in " (elided)".
	Name string
	// File, Line and Column are the node's source position.  Line is 0 for a
	// node a pass synthesized, which has none, and for the script itself.
	// The column matters: an else-if chain on one line is three blocks there.
	File   string
	Line   int
	Column int
}

// Position renders the row's source position as file:line:column, the form
// diagnostics use, or "-" for a node with none.
func (nw NodeWalks) Position() string {
	if nw.Line <= 0 {
		return "-"
	}
	return fmt.Sprintf("%s:%d:%d", nw.File, nw.Line, nw.Column)
}

// walkUncounter is a WalkCounter that can take a walk back; the generator
// emits uncountWalk beside GetWalkCount.  Unexported, because nothing outside
// the report has any business rewriting history.
type walkUncounter interface {
	uncountWalk()
}

// WalkReport returns the walk count of every counting node in s, most walked
// first; ties are in source order.  It returns nil for a nil script.
//
// Reading the counts takes a walk, and that walk counts too, so every node it
// reaches takes it back (uncountWalk) before its count is read: the report
// describes the compile, not itself, and asking twice gives the same answer.
// An elided function is not reached by Walk, so the report goes to it through
// Script.Elided, reads its count as it stood when it was elided, and walks its
// body directly for the blocks.
func WalkReport(s *Script) []NodeWalks {
	if s.Skip() {
		return nil
	}
	var rows []NodeWalks
	add := func(n Node, kind, name string, walked bool) {
		wc, ok := n.(WalkCounter)
		if !ok {
			return
		}
		if u, ok := n.(walkUncounter); ok && walked {
			u.uncountWalk()
		}
		row := NodeWalks{Count: wc.GetWalkCount(), Kind: kind, Name: name}
		// The script's own position is whatever token it was reduced on,
		// often in a preamble; it has no source line of its own.
		if _, root := n.(*Script); !root {
			yy := n.YY()
			row.File, row.Line, row.Column = yy.file, yy.line, yy.column
		}
		rows = append(rows, row)
	}
	// collect reports n; walked says whether the reporting walk reached it,
	// and suffix marks the rows of an elided function.
	collect := func(n Node, chain []Node, walked bool, suffix string) {
		switch t := n.(type) {
		case *Script:
			add(t, "script", "-", walked)
		case *State:
			add(t, "state", t.Name, walked)
		case *Event:
			add(t, "event", walkOwner(append(chain, t)), walked)
		case *Function:
			add(t, "function", t.Name+suffix, walked)
		case *Block:
			name := walkOwner(chain)
			if len(chain) > 0 {
				name += ": " + walkHolder(t, chain[len(chain)-1])
			}
			add(t, "block", name+suffix, walked)
		}
	}
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		collect(n, chain, true, "")
		return true
	})
	seen := map[*Function]bool{}
	for _, e := range s.Elided {
		f, ok := e.Node.(*Function)
		if !ok || !f.Elided || seen[f] {
			continue
		}
		seen[f] = true
		collect(f, nil, false, " (elided)")
		if f.Body != nil {
			f.Body.Walk(SelfFirst, []Node{f}, func(n Node, chain []Node, _ int) bool {
				collect(n, chain, true, " (elided)")
				return true
			})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	return rows
}

// walkOwner names the function or handler a node sits in, from the chain of
// nodes above it: "twice", "default.state_entry", or "-" at global scope.
func walkOwner(chain []Node) string {
	var state, event string
	for _, c := range chain {
		switch t := c.(type) {
		case *Function:
			return t.Name
		case *State:
			state = t.Name
		case *Event:
			event = t.Name
		}
	}
	switch {
	case event != "":
		return state + "." + event
	case state != "":
		return state
	}
	return "-"
}

// walkHolder names what holds block b: "body" for a function or handler body,
// "if"/"else" for the arms of an if, and otherwise the holder's node type in
// lower case ("while", "for", "block", ...).
func walkHolder(b *Block, parent Node) string {
	switch t := parent.(type) {
	case *Function, *Event:
		return "body"
	case *If:
		if t.Else == Node(b) {
			return "else"
		}
		return "if"
	}
	name := fmt.Sprintf("%T", parent)
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}
	return strings.ToLower(name)
}

// WriteWalkReport writes WalkReport(s) to w as a table, one node a line, most
// walked first.  It is what elslc --walks prints.
func WriteWalkReport(w io.Writer, s *Script) {
	rows := WalkReport(s)
	if len(rows) == 0 {
		return
	}
	pw := len("position")
	for _, r := range rows {
		if n := len(r.Position()); n > pw {
			pw = n
		}
	}
	fmt.Fprintf(w, "%7s  %-8s  %-*s  %s\n", "walks", "kind", pw, "position", "node")
	for _, r := range rows {
		fmt.Fprintf(w, "%7d  %-8s  %-*s  %s\n", r.Count, r.Kind, pw, r.Position(), r.Name)
	}
}

// The same counts in the compiled output, by pragma.
//
// --walks is a flag, so a script built inside Second Life -- where the viewer
// runs the compiler and nobody sees stderr -- cannot ask for it.  Two pragmas
// put the counts in the output instead, so they can be asked for at the top of
// a script, from an .elslrc .pragma line, or with -P:
//
//   - show-walks writes WriteWalkReport's table as a //: block, after the
//     other report comments (see the end of yyLex.optimize).
//   - show-walks-inline puts each node's count on the line that opens it, as a
//     trailing comment (walkNote), for reading the output in an editor.
//
// Both read the counts after everything that walks: the table at the very end
// of optimize(), the inline notes when the tree is rendered, which is later
// still.  Rendering does not walk, and the table's own walk is taken back, so
// the two -- and --walks -- give the same numbers.
//
// Neither prints anything under --pp: it does not optimize, so there are no
// counts worth showing, and a count in --pp text would make formatting the
// same file twice give two different answers.  The pragmas themselves are
// written back like any other source pragma (recordSourcePragma).

// walksInline reports whether n's compile asked for show-walks-inline.  The
// lexer is found the way layoutOf finds it.
func walksInline(n Node) bool {
	for p := n; p != nil; p = p.Parent() {
		if lex := p.YYp().lex; lex != nil {
			return lex.pragmas["show-walks-inline"] && !lex.pragmas["pretty-print"]
		}
	}
	return false
}

// walkNote renders the show-walks-inline comment for the line that opens a
// node: " // walks: 12".  Its callers check the pragma.  It goes right after the
// opening brace and ahead of any provenance comment, so that a provenance
// comment is still everything from its //# to the end of the line.
//
// A layout whose newline is not a line break (an LSLParse configured to emit
// one long line) would turn a // comment into a comment on the rest of the
// program, so there it is a /* */ comment instead.
func walkNote(l emitLayout, text string) string {
	if !strings.Contains(l.newline, "\n") {
		return " /* walks: " + text + " */"
	}
	return " // walks: " + text
}

// blockWalkNote is the show-walks-inline comment for the "{" of block b.
//
// A function or handler body opens on its header line, so that line carries
// two counts and says which is which: "function 283, body 290".  Any other
// block's brace is unambiguous and carries the bare count.  A block that is
// the only statement of b prints no braces of its own -- Block.String unwraps
// it (getBlock) -- so its count follows as "nested N", innermost last.
func blockWalkNote(l emitLayout, b *Block) string {
	if !walksInline(b) {
		return ""
	}
	var text string
	switch p := b.parent.(type) {
	case *Function:
		text = fmt.Sprintf("function %d, body %d", p.WalkCount, b.WalkCount)
	case *Event:
		text = fmt.Sprintf("event %d, body %d", p.WalkCount, b.WalkCount)
	default:
		text = fmt.Sprint(b.WalkCount)
	}
	for cur := b; len(cur.Statements) == 1; {
		var n Node = cur.Statements[0]
		for {
			a, ok := n.(*AStatement)
			if !ok {
				break
			}
			n = a.Node
		}
		inner, ok := n.(*Block)
		if !ok {
			break
		}
		text += fmt.Sprintf(", nested %d", inner.WalkCount)
		cur = inner
	}
	return walkNote(l, text)
}

// stateWalkNote is the show-walks-inline comment for the "{" of state s.
func stateWalkNote(l emitLayout, s *State) string {
	if !walksInline(s) {
		return ""
	}
	return walkNote(l, fmt.Sprintf("state %d", s.WalkCount))
}
