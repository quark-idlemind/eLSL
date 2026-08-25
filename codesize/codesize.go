// Package codesize predicts how much CODE SPACE a standard-LSL script will
// occupy when Second Life compiles and loads it.
//
// The prediction is per element -- one figure for every global variable, every
// user-defined function and every event handler, plus one script-wide figure
// for the string literals -- so that a script which is close to the 64 KB limit
// can be read for where its space actually goes.
//
// # What is predicted, and what is not
//
// PREDICTED: the space the compiled script itself takes -- method bodies,
// method and field metadata, parameter and local slots, the per-method
// migration frame, and the PE user-string heap.  These come from the CIL cost
// model in package script (see Documentation/CILCostModel.md), which is the
// same model the eLSL optimizer uses to decide whether an inline pays.
//
// NOT PREDICTED, this phase:
//
//   - The heap a script allocates once it RUNS: list and string values built at
//     run time, the contents of global lists, the event queue.  A global `list
//     L = [1,2,3];` is charged here for its field and its initializer CODE, not
//     for the list object that code builds.
//   - The fixed overhead the Second Life server compiler injects around every
//     script -- assembly header, dispatch tables, the .ctor preamble beyond the
//     globals term the model already carries.
//   - The 512-byte chunk quantisation llGetUsedMemory reports through.
//
// So a Report's Total is a lower bound on llGetUsedMemory, and it is most
// trustworthy as a DIFFERENCE: two versions of the same script differ by very
// nearly what the totals differ by, even though neither total matches the
// number the viewer shows.  Later phases will add the missing overheads.
//
// # Standard LSL only
//
// The input is parsed under `#pragma standard`, so the eLSL extensions ($struct,
// $switch, #include and the rest) are refused rather than silently lowered, and
// under `#pragma no-optimize`, so what is measured is the script AS WRITTEN --
// the program Second Life would compile, not the one elslc could produce from
// it.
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
	// Strings is the PE user-string heap: the storage for the script's DISTINCT
	// string literals.  It belongs to no single element because identical
	// literals in different functions intern to one copy, so there is no
	// well-defined per-function share of it -- which is exactly why it is
	// reported as its own line rather than folded into the elements.
	Strings int `json:"strings"`
	// Total is the sum of every Item above plus Strings.
	Total int `json:"total"`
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
