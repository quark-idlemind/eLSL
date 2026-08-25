package script

import (
	"sort"
	"unicode/utf16"
)

// SLMemory predicts what llGetUsedMemory() will report for a script.
//
// # The shape of a reading
//
// A reading is not one number but two, added:
//
//	llGetUsedMemory() = 512 * ceil(code / 512)  +  heap
//
// The compiled code is allocated in 512-byte BLOCKS; the heap the script's
// globals occupy is not.  This is why a reading is never a round multiple of
// 512, why declaring one integer global moves it by exactly eight bytes, and
// why adding a small function usually moves it by nothing at all -- the
// function grows `code`, and until `code` crosses a block boundary the reading
// cannot see it.  Both halves are modeled here.  (The block/heap split is
// slgo's doc/memory.md, measured 2026-08-08; everything below was measured
// again for this model on 2026-08-25.)
//
// # Where the numbers come from
//
// CILScriptCost prices the elements -- method bodies, metadata, slots, string
// heap -- and is calibrated against DIFFERENCES between scripts.  It is
// accurate at that job and is used unchanged.  What it never had was the
// per-script overhead that cancels in a difference and so was never visible in
// its calibration: the assembly the Second Life compiler wraps around every
// script.  That is what Overhead is.
//
// The overhead terms were measured by a padding-crossing search: appending a
// filler of exactly known size to a script and finding the pad at which the
// reading steps up a block locates the block boundary, and so the script's code
// size, to the byte.  Each probe below is that measurement minus what
// CILScriptCost charges for the very same text.
//
// # What is still not modeled
//
// The heap a script allocates once it RUNS -- values built at run time, the
// event queue, a list that grows -- is not here.  A reading taken later in a
// script's life is larger than this predicts, by whatever the script has since
// allocated.  The prediction is for the reading at the top of state_entry.
type SLMemory struct {
	// CIL is what CILScriptCost charges: the sum of the elements and the
	// string heap.  It is the phase-one number, kept so the two are comparable.
	CIL int
	// Overhead is what CILScriptCost does not charge and the grid does.
	Overhead int
	// Code is CIL + Overhead: the compiled script's whole size, before the
	// allocator rounds it up to whole blocks.
	Code int
	// Blocks is ceil(Code / 512), the number of 512-byte blocks the code takes.
	Blocks int
	// GlobalHeap is the heap the script's global variables occupy: their slots,
	// and the objects the reference-typed ones point at.
	GlobalHeap int
	// Heap is slBaseHeap + GlobalHeap -- everything the reading carries outside
	// the code blocks.
	Heap int
	// Imports are the DISTINCT library functions the script calls, in sorted
	// order.  Each one costs the assembly a reference the CIL model does not
	// charge for; they are exported because "which library functions does this
	// script pull in" is worth seeing next to the number they explain.
	Imports []string
	// Used is the prediction: 512*Blocks + Heap.
	Used int
}

// The measured constants.  Every one is a live reading from Agni on
// 2026-08-25, taken with the padding-crossing method described above; the
// resolution is the 4-byte code quantum, so a term smaller than about 8 bytes
// is not distinguishable from zero and is not modeled.
const (
	// slBlock is the code allocation quantum.
	slBlock = 512

	// slBaseHeap is what a script with no globals of its own carries on the
	// heap.  Measured at 292 on every probe that declared none -- across
	// scripts from 3 to 29 blocks of code, the remainder never moved.
	slBaseHeap = 292

	// slScriptBase is the per-script assembly overhead: the metadata, the
	// dispatch machinery and the .ctor the Second Life compiler wraps around
	// every script, none of which CILScriptCost charges for -- because none of
	// it appears in a DIFFERENCE between two scripts, which is what that model
	// was calibrated on.
	//
	// A bare script measured 2429 bytes above what CILScriptCost charges for it,
	// and fifteen probes that varied everything else reproduced that within the
	// 4-byte code quantum.  What is subtracted here is the part of those 2429
	// the terms below now account for on their own: the measuring harness makes
	// two library calls of one argument each, so its own imports and call
	// arguments have to come back out or they would be charged twice.
	slScriptBase = 2429 - 2*slImportCost - 2*slCallArgNum/slCallArgDen

	// slImportCost is what one DISTINCT library function costs, however many
	// times it is called -- the assembly's reference to it, which cilcost.go
	// notes it omits.  Measured at 21.7 a name over nine imports and 27.5 over
	// twenty-four; 35 is where the whole probe set lands best, and anything from
	// 35 to 45 predicts the same 43 of 44 readings, so the term is not delicate.
	slImportCost = 35

	// slFuncParamCost is what a user function's parameter costs beyond the six
	// bytes cilParamCost charges: measured 145 bytes over eight parameters of
	// eight different types, with no type dependence visible above the quantum.
	slFuncParamCost = 18

	// slEventParamCost is the same for an event handler's parameters: 106 bytes
	// over twelve.  A PARAMETERLESS event costs nothing at all beyond what the
	// CIL model charges -- seven of them measured at zero -- so this is a
	// parameter term and not an event term.
	slEventParamCost = 10

	// slCallArgNum/slCallArgDen price one argument at a call site, as a
	// fraction so the arithmetic stays in integers: 8/5 of a byte.
	//
	// This is the term that carries the large scripts.  A call of one argument
	// is priced right by the CIL model (nine llOwnerSay sites measured at zero),
	// but a call of four is about six bytes under (forty llMessageLinked sites),
	// and a script that is mostly calls accumulates it: sample.lsl has 412
	// arguments and was 1374 bytes under before this term existed.
	slCallArgNum = 8
	slCallArgDen = 5

	// slGlobalSectionRefund cancels cilGlobalSectionBase.  CILScriptCost charges
	// 500 bytes the first time it sees a global; the grid charges nothing --
	// a script with one integer global measured 508 BELOW the model.  Every
	// script has a .ctor whether or not it has a global to initialise, so that
	// cost is already inside slScriptBase and charging it again double-counts.
	slGlobalSectionRefund = cilGlobalSectionBase
)

// What is left over.
//
// The terms above leave a residual scatter of roughly +/-300 bytes that is not
// explained.  Against 46 live readings -- 44 probes plus two whole scripts the
// constants were not fitted to -- the prediction is exact on 37 and one block
// out on 9, in both directions.  It is never out by more than one block.
//
// The scatter is smaller than it looks, because only which side of a 512-byte
// boundary the code lands on is observable at all.  A prediction 300 bytes
// wrong is usually a prediction that is exactly right; the misses are the
// scripts that happened to sit near a boundary.  So `Used` is worth more than
// `Code`: `Code` is an estimate with a few hundred bytes of slop, and the
// quantisation hides most of it.
//
// Closing the scatter means finding what the per-call-argument term is standing
// in for.  It is an empirical fit, not a mechanism -- one argument at a call
// site is priced right by the CIL model and four are not, which says the cost
// is in how arguments are marshalled rather than in the arguments themselves.

// slGlobalInline is the storage a global of each type takes in the script's
// slot block.  The block is allocated in eight-byte granules, which is why one
// integer global costs 8 and two also cost 8.
var slGlobalInline = map[KeyWord]int{
	INTEGER:    4,
	FLOAT:      4,
	LLKEY:      4,
	STRING:     4,
	LIST:       4,
	VECTOR:     12,
	QUATERNION: 16,
}

// slGlobalObject is what a global's VALUE costs on the heap, beyond its slot.
// A string and a list are references to an object; the rest are stored inline
// and cost nothing further.  An uninitialised key measures zero, so it is a
// null reference and not an empty string.
var slGlobalObject = map[KeyWord]int{
	STRING: 14,
	LIST:   36,
}

// slListElementCost is what one element of an initialised global list costs on
// the heap.  Fitted to a single probe -- `list g = [1, 2, 3];` measured 52
// bytes above the empty list -- so it is an estimate, and it is only reached by
// a global with a literal initialiser.
const slListElementCost = 17

// slRoundUp8 rounds n up to a multiple of eight, the granularity Mono hands out
// the globals' slot block in.
func slRoundUp8(n int) int { return (n + 7) &^ 7 }

// SLMemory predicts llGetUsedMemory() for s.  Call it on a translated,
// unoptimised tree -- the program Second Life is handed -- since that is what
// the constants were measured against.
func (s *Script) SLMemory() *SLMemory {
	if s == nil {
		return nil
	}
	cost := s.CILScriptCost()
	if cost == nil {
		return nil
	}

	m := &SLMemory{CIL: cost.Total, Imports: s.slImports()}

	// CILScriptCost charges cilGlobalSectionBase the first time it sees a
	// global.  The grid does not: a script with one integer global measured 508
	// bytes BELOW what the model said, which is that base plus the difference
	// between its 20-byte field cost and the ~12 the grid charges.  The base is
	// already inside slScriptBase -- every script has a .ctor whether or not it
	// has a global to initialise -- so charging it again double-counts.
	base := 0
	if len(cost.Globals) > 0 {
		base = slGlobalSectionRefund
	}

	m.Overhead = slScriptBase - base +
		len(m.Imports)*slImportCost +
		s.slParamCost() +
		s.slCallArgs()*slCallArgNum/slCallArgDen

	m.Code = m.CIL + m.Overhead
	m.Blocks = (m.Code + slBlock - 1) / slBlock
	m.GlobalHeap = s.slGlobalHeap()
	m.Heap = slBaseHeap + m.GlobalHeap
	m.Used = m.Blocks*slBlock + m.Heap
	return m
}

// slImports returns the distinct library functions s calls, sorted.
//
// Sorted rather than first-seen because this is a set the reader may want to
// scan, and because nothing downstream depends on the order -- only the count.
func (s *Script) slImports() []string {
	seen := map[string]bool{}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok && !cilCallIsUser(c) && c.Name != "" {
			seen[c.Name] = true
		}
		return true
	})
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// slCallArgs is the total number of arguments over every call site in s.
func (s *Script) slCallArgs() int {
	n := 0
	s.Walk(SelfFirst, nil, func(node Node, _ []Node, _ int) bool {
		if c, ok := node.(*Call); ok {
			n += len(c.Parameters)
		}
		return true
	})
	return n
}

// slParamCost is the parameter overhead of every function and event in s.
func (s *Script) slParamCost() int {
	total := 0
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if f, ok := g.(*Function); ok && !f.IsElided() && f.Body != nil {
				total += len(f.Parameters) * slFuncParamCost
			}
		}
	}
	if s.States != nil {
		for _, st := range s.States.States {
			if st.Events == nil {
				continue
			}
			for _, e := range st.Events.Events {
				if e.Body == nil || e.ElidesToNothing() {
					continue
				}
				total += len(e.Parameters) * slEventParamCost
			}
		}
	}
	return total
}

// slGlobalHeap is what s's global variables occupy on the heap: one slot each,
// the whole slot block rounded up to eight bytes, plus an object for each
// reference-typed global.
func (s *Script) slGlobalHeap() int {
	if s.Globals == nil {
		return 0
	}
	inline, objects := 0, 0
	for _, g := range s.Globals.Globals {
		vd, ok := g.(*VariableDecl)
		if !ok || vd.IsElided() || vd.Name == "" {
			continue
		}
		inline += slGlobalInline[vd.Type]
		objects += slGlobalObject[vd.Type]
		objects += slInitializerHeap(vd)
	}
	return slRoundUp8(inline) + objects
}

// slInitializerHeap is what a global's INITIAL VALUE costs on the heap beyond
// the empty object: two bytes per UTF-16 code unit of a string, and one element
// cost per element of a list.  A string literal is stored in the code as well
// (CILScriptCost's string heap); this is the separate copy the running script
// holds, measured at `string g = "<10 chars>"` costing 20 bytes over `string g;`.
func slInitializerHeap(vd *VariableDecl) int {
	if vd.Value == nil {
		return 0
	}
	switch vd.Type {
	case STRING:
		units := 0
		vd.Value.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			switch t := n.(type) {
			case *StringConstant:
				units += slUTF16Len(decodeLSLString(t.Val))
			case *StringLiteral:
				units += slUTF16Len(decodeLSLString(t.Val))
			}
			return true
		})
		return 2 * units
	case LIST:
		if l, ok := vd.Value.(*List); ok {
			return len(l.Exprs) * slListElementCost
		}
	}
	return 0
}

func slUTF16Len(s string) int {
	units := 0
	for _, r := range s {
		n := utf16.RuneLen(r)
		if n < 0 {
			n = 1
		}
		units += n
	}
	return units
}
