// Package codesize predicts what llGetUsedMemory() will report for a
// standard-LSL script, and says where the memory goes: one figure for every
// global variable, every user-defined function and every event handler, plus
// the per-script overhead and the heap.
//
// # A reading has two halves
//
//	llGetUsedMemory() = 512 * ceil(code_bytes / 512)  +  heap_bytes
//
// Code is allocated in 512-byte blocks; the heap the globals occupy is not.
// That is why declaring one integer global moves a reading by exactly eight
// bytes, and why adding a small function often moves it by nothing at all --
// the function grows the code, and until the code crosses a block boundary the
// reading cannot see it.  Both halves are modeled: see script.SLMemory for the
// constants and Documentation/SLMemoryModel.md for the measurements behind them.
//
// Report.UsedMemory is the prediction.  Against 46 live readings it is exact on
// 36 and one block out on 10, never more.  Report.Code is its input and carries
// a few hundred bytes of unexplained scatter, most of which the block rounding
// hides -- so quote UsedMemory, not Code.
//
// # What is not predicted
//
// The heap a script allocates once it RUNS: values built at run time, a list
// that grows, the event queue.  The prediction is for the reading at the top of
// state_entry, which is where every calibrating measurement took its own.
//
// # Standard LSL only
//
// The input is parsed under `#pragma standard`, so the eLSL extensions
// ($struct, $switch, #include and the rest) are refused rather than silently
// lowered, and under `#pragma no-optimize`, so what is measured is the script AS
// WRITTEN -- the program Second Life would compile, not the one elslc could
// produce from it.
package codesize

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// Kind says which of a script's three kinds of element an Item describes.
type Kind string

const (
	// Global is a script-level variable: its field metadata, the .ctor code
	// that initialises it, and -- once per script, under the name
	// "global.ctor" -- the one-time cost of having any global at all.
	Global Kind = "global"
	// Function is a user-defined function.
	Function Kind = "function"
	// Event is an event handler, named "state.event".
	Event Kind = "event"
)

// Item is one named element of a script and the code space it occupies.
type Item struct {
	// Kind is which of Global, Function or Event this is.
	Kind Kind `json:"kind"`
	// Name is the element's name as the SOURCE spells it: the cost model
	// recovers the original through any renaming the compiler did, so a name
	// printed here can be searched for in the input.  Events are "state.event".
	Name string `json:"name"`
	// Bytes is the predicted code space, in the units llGetUsedMemory reports.
	Bytes int `json:"bytes"`
}

// Report is the predicted code space of one script, element by element.
//
// Globals, Functions and Events are in source order, which is the order a
// reader can follow with the file open beside them.
type Report struct {
	// Path is the source file the report describes, as it was passed to
	// Predict; it is carried so a Report printed on its own says what it is of.
	Path string `json:"path"`
	// Globals holds one Item per global variable that survives to the compiled
	// script, preceded by the synthetic "global.ctor" item -- the one-time
	// .ctor and globals-table overhead, which is paid once when the script has
	// any global at all and by no single variable.  Empty when it has none.
	Globals []Item `json:"globals,omitempty"`
	// Functions holds one Item per user-defined function.
	Functions []Item `json:"functions,omitempty"`
	// Events holds one Item per event handler.
	Events []Item `json:"events,omitempty"`
	// Strings is the PE user-string heap the FUNCTIONS and EVENTS share: the
	// storage for their distinct string literals.  It belongs to no single
	// element because identical literals in different functions intern to one
	// copy, so there is no well-defined per-function share of it -- which is
	// exactly why it is reported as its own line rather than folded into the
	// elements.  The literals in global initializers are not here; they are
	// inside GlobalsCode, which supersedes the element charge for globals.
	Strings int `json:"strings"`
	// Total is the element figure that FEEDS Code: Functions plus Events plus
	// Strings.  The Globals items are not in it.  Their per-element figures are
	// still reported, because "which global costs what" is worth seeing, but
	// they are superseded by GlobalsCode and adding them here would count the
	// globals twice.
	Total int `json:"total"`
	// GlobalsCode is what the globals cost, by the whole-declaration model that
	// replaced the per-element charge: code only, since the data half of a
	// global is GlobalHeap and is carried in Heap.  It is the figure that
	// belongs in the arithmetic; the Globals items are the itemization.
	GlobalsCode int `json:"globalscode"`
	// Overhead is what the CIL element model does NOT charge and Second Life
	// does: the assembly the server compiler wraps around every script, the
	// reference each distinct library function costs, and the per-parameter and
	// per-call-argument costs the element model reads low on.  See
	// script.SLMemory for where each term was measured.
	Overhead int `json:"overhead"`
	// Code is Total + GlobalsCode + Overhead: the compiled script's whole size,
	// before the allocator rounds it up to whole 512-byte blocks.
	Code int `json:"code"`
	// Blocks is how many 512-byte blocks the code occupies.  Code is allocated
	// in blocks and the heap is not, which is why a global moves a reading
	// immediately and a small leaf function usually moves it by nothing.
	Blocks int `json:"blocks"`
	// GlobalHeap is the heap the script's global variables occupy: a slot each,
	// plus an object for the string- and list-valued ones.
	GlobalHeap int `json:"globalheap"`
	// Heap is the whole non-code half of the reading: the 292 bytes every
	// script carries plus GlobalHeap.
	Heap int `json:"heap"`
	// Imports are the distinct library functions the script calls.
	Imports []string `json:"imports,omitempty"`
	// UsedMemory is the prediction: 512*Blocks + Heap.  This is the number to
	// compare against llGetUsedMemory() read at the top of state_entry.
	UsedMemory int `json:"usedmemory"`
	// Terms is Overhead broken into its parts.  Diagnostic only; omitted unless
	// the caller asks for it.
	Terms *script.SLTerms `json:"terms,omitempty"`
	// Warnings are the non-fatal diagnostics the compiler raised while reading
	// the script.  A report is still produced when there are warnings; the
	// caller decides whether to show them.
	Warnings []string `json:"warnings,omitempty"`
}

// GlobalBytes, FunctionBytes and EventBytes are the section subtotals.  They
// are recomputed on each call rather than stored, so a caller that filters or
// edits the slices does not have to remember to keep a field in step.
func (r *Report) GlobalBytes() int   { return sumItems(r.Globals) }
func (r *Report) FunctionBytes() int { return sumItems(r.Functions) }
func (r *Report) EventBytes() int    { return sumItems(r.Events) }

func sumItems(items []Item) int {
	n := 0
	for _, it := range items {
		n += it.Bytes
	}
	return n
}

// Options configures Predict.  The zero value is usable: it loads Second Life's
// published LSL definitions from the ordinary cache.
type Options struct {
	// Definitions supplies the built-in functions, events and constants.  When
	// nil, Predict loads them itself via LoadDefinitions -- which may read the
	// cache file and, if it is missing or stale, the network.  A caller that
	// already has a *definitions.Definitions should pass it: loading is the
	// slow part of a prediction and the only part that can touch the network.
	Definitions *definitions.Definitions

	// DefSource, DefCache and DefAge are handed to definitions.Load when
	// Definitions is nil.  Their zero values mean definitions.Source,
	// definitions.Cache and 24 hours.
	DefSource string
	DefCache  string
	DefAge    time.Duration

	// Defines are macros predefined for the parse, as `-D NAME=VALUE` would.
	// Standard LSL has no #define of its own, so this exists for a caller that
	// drives several predictions over one source with different settings.
	Defines []script.Define

	// Terms asks for Report.Terms, the Overhead breakdown.  Diagnostic; it
	// costs nothing to compute but says nothing a caller sizing a script needs.
	Terms bool
}

// Errors is the diagnostic list of a compile that failed.  It is returned as
// the error from Predict so that a caller can report every fault rather than
// only the first, and it formats as one diagnostic per line.
type Errors struct {
	// Path is the file the errors are in.
	Path string
	// List is the compiler's diagnostics, in the order it raised them.
	List []script.Error
}

func (e *Errors) Error() string {
	if len(e.List) == 0 {
		return e.Path + ": could not be compiled"
	}
	var b strings.Builder
	for i, err := range e.List {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(err.String())
	}
	return b.String()
}

// LoadDefinitions loads the LSL definitions Predict needs, filling each empty
// argument with its default (definitions.Source, definitions.Cache, 24 hours).
// It is exported because a caller predicting many scripts should load once and
// pass the result in Options.Definitions.
func LoadDefinitions(source, cache string, age time.Duration) (*definitions.Definitions, error) {
	if source == "" {
		source = definitions.Source
	}
	if cache == "" {
		cache = definitions.Cache
	}
	if age == 0 {
		age = 24 * time.Hour
	}
	return definitions.Load(source, cache, age)
}

// Predict compiles src as a standard-LSL script and returns its predicted code
// space.  path names the source for diagnostics and is echoed in Report.Path.
//
// A script that does not compile yields a nil Report and an *Errors listing
// every diagnostic.  A script that compiles with warnings yields a Report with
// those warnings on it, because a warning does not change what the script
// costs.
func Predict(path string, src []byte, opts *Options) (*Report, error) {
	if opts == nil {
		opts = &Options{}
	}
	defs := opts.Definitions
	if defs == nil {
		var err error
		defs, err = LoadDefinitions(opts.DefSource, opts.DefCache, opts.DefAge)
		if err != nil {
			return nil, fmt.Errorf("loading LSL definitions: %w", err)
		}
	}

	p := script.New(defs)
	// "standard" refuses the eLSL extensions instead of lowering them, and
	// "no-optimize" leaves the program as the author wrote it.  Together they
	// make the tree that is costed the tree Second Life would compile.
	p.Pragmas = []string{"standard", "no-optimize"}
	p.Defines = opts.Defines
	// The input is a whole script, not a fragment: a source declaring no state
	// at all is an error here, because Second Life would refuse it and a size
	// for a script that cannot run is not an answer to anything.
	p.RequireStates = true

	// The parse writes retained comments and any pragma reports to the stream
	// it is given.  This package answers a question ABOUT a script rather than
	// producing one, so nothing it might write is wanted here.
	result := p.Parse(io.Discard, path, src)
	// Every path that records an error also marks the compile fatal, so the
	// error list is redundant with the flag today.  It is checked anyway: if a
	// diagnostic is ever recorded without setting the flag, the alternative is
	// reporting a size for a tree that is not the program the author wrote.
	if result.Fatal || len(result.Errors) > 0 || result.Script == nil || result.Script.Failed {
		return nil, &Errors{Path: path, List: result.Errors}
	}

	// PreCILCost is the cost of the tree after Translate and before Optimize.
	// Under "no-optimize" nothing runs between the two, so pre IS the whole
	// answer -- and PostCILCost is nil, which is why it is not consulted.
	cost := result.PreCILCost
	if cost == nil {
		return nil, fmt.Errorf("%s: the compiler produced no cost breakdown", path)
	}

	r := &Report{
		Path:     path,
		Strings:  cost.UserStrings,
		Total:    cost.Total,
		Warnings: result.Warnings,
	}
	if m := result.Script.SLMemory(); m != nil {
		// The globals model supersedes the element charge for globals, so what
		// is reported as the element figures is what it did NOT replace: the
		// string heap less the global initializers' literals, and the element
		// total less the whole globals charge.  Carrying cost.Total here
		// instead is what made the printed column stop adding up -- it still
		// held the per-element globals charge that Code no longer contains.
		r.Strings = cost.UserStrings - m.GlobalStrings
		r.Total = m.CIL
		r.GlobalsCode = m.GlobalsCode
		r.Overhead = m.Overhead
		r.Code = m.Code
		r.Blocks = m.Blocks
		r.GlobalHeap = m.GlobalHeap
		if opts != nil && opts.Terms {
			t := m.Terms
			r.Terms = &t
		}
		r.Heap = m.Heap
		r.Imports = m.Imports
		r.UsedMemory = m.Used
	}
	r.Globals = itemsOf(Global, cost.Globals)
	r.Functions = itemsOf(Function, cost.Functions)
	r.Events = itemsOf(Event, cost.Events)
	return r, nil
}

func itemsOf(kind Kind, costs []script.CILItemCost) []Item {
	if len(costs) == 0 {
		return nil
	}
	items := make([]Item, len(costs))
	for i, c := range costs {
		items[i] = Item{Kind: kind, Name: c.Name, Bytes: c.RuntimeBytes}
	}
	return items
}
