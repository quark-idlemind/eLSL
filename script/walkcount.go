package script

import (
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
// Script declares it, so Script.WalkCount is the whole-tree count.  Nothing in
// this file has to be kept in step with the generated Walk methods, which is the
// point of doing it that way round.
//
// What IS here is the per-pass attribution underneath the count -- which pass
// asked for each walk.  That is what identifies two passes worth merging into
// one traversal, and it costs a runtime.Callers, so it is off unless something
// asks for it.  Counting every Walk call rather than every Script.Walk is not an
// option either way: Walk is recursive, so "a Walk call" and "a node visited"
// are the same event, and a per-node hook would cost more than several of the
// passes it is measuring.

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
