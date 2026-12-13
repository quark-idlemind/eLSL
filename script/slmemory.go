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
	// CIL is what CILScriptCost charges for the elements that model is still
	// responsible for: the functions, the events, and the part of the string
	// heap they share.  The GLOBALS are deliberately not in it.  The v3
	// whole-declaration model (GlobalsCode) supersedes the per-element charge
	// for those, so that charge is taken back out here rather than counted
	// twice.
	CIL int
	// GlobalStrings is the part of the CIL string heap that belongs to global
	// initializers.  It leaves CIL with the rest of the globals charge, and is
	// reported separately so a caller printing a string figure can show the
	// half that is still the element model's.
	GlobalStrings int
	// Overhead is what CILScriptCost does not charge and the grid does.
	Overhead int
	// GlobalsCode is the code half of the v3 globals model: everything a global
	// declaration adds to the compiled script, less GlobalHeap, which is the
	// data half and is carried in Heap instead.
	GlobalsCode int
	// Code is CIL + GlobalsCode + Overhead: the compiled script's whole size,
	// before the allocator rounds it up to whole blocks.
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
	// Terms is Overhead broken into the pieces that make it up, in the order
	// they are summed.  Diagnostic only -- nothing reads it to compute a size.
	// It exists because the way to find a wrong term is to regress the residual
	// against the terms themselves, not against counts of things in the source:
	// the source counts are collinear with each other and the terms are not.
	Terms SLTerms
}

// SLTerms is the Overhead breakdown.  Every field is bytes and they sum to
// SLMemory.Overhead.
type SLTerms struct {
	ScriptBase int // slScriptBase, less the global-section refund
	Imports    int // distinct library functions
	Signatures int // distinct parameter signatures, by width
	TypeReg    int // distinct list/key/vector/rotation registrations
	CallArgs   int // arguments over every call site
	LocalSlots int // the per-frame staircase
	Body       int // the saturating per-distinct-local-signature term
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
	// notes it omits.
	//
	// Sized to the byte on 2026-08-26 (LOCAL/slfuzz/fn/): the distinct-builtin
	// ladder FJ gives ~17-20 an import over and above the call sites, FLAT in
	// the name -- llGetUsedMemory (15 chars) reads CHEAPER than llSin (5)
	// because the measuring harness already imports it, which also confirms
	// the dedupe this model does.  The name-length shape R8 once proposed is
	// refuted by that inversion.
	//
	// The figure kept here is NOT that 20, and deliberately: wired alone, 20
	// moves the fonly corpus bias from -147 to +92 and the whole-corpus mean
	// from 200 to 294, because the extra 15 an import has been compensating a
	// real under-charge in the CIL half's pricing of REAL bodies -- the fn/
	// probes fit within +-16 while every fonly script reads +70..+350 low
	// under the corrected constants, flat in function count and imports.  The
	// 35 stays until the statement-level absolute recalibration lands; then
	// this becomes 20 in the same commit.  R8 has the full account.
	slImportCost = 20

	// slSignatureCost is what one parameter costs in a distinct signature: the
	// charge is 4 a parameter, levied ONCE per distinct signature however many
	// functions or events carry it.  See slParamCost for the measurement.
	//
	// A parameter costs six bytes on a signature the script already holds, which
	// is cilParamCost and which cilcost already charges.  This is what the FIRST
	// function of a given shape pays on top, and it is why a parameterless
	// signature is free without a special case: no parameters, no charge.
	slSignatureCost = 4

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

	// slLocalGranule is the step of the staircase a frame's local slots cost
	// beyond what BodySize charges.  See slLocalFrameCost.
	slLocalGranule = 4

	// slBodyMigBase and slBodyDouble are an EMPIRICAL WHOLE-SCRIPT CORRECTION.
	// The names say what they are levied on, not what the cost IS; read to the
	// end before touching either.
	//
	// A ladder of scripts holding 0, 1, 2, 4, 8, 16 and 32 DISTINCT generated
	// functions -- content per function held fixed, each script's functions a
	// genuine prefix of the next -- sized to the byte against the model with
	// this term removed:
	//
	//	functions   1     2     4     8    16    32
	//	over none 259   325   425   469   622   763
	//	each      259   162   106    59    39    24
	//
	// So it SATURATES.  The first function costs 259 and the thirty-second
	// about 12.  A flat charge a function -- which this used to be -- is wrong
	// at both ends, and wrong in the direction that matters: it over-charges
	// exactly the scripts that carry many thin functions, which is 100% of the
	// corpus's over-predictions by more than a block.
	//
	// 259 plus 100 a doubling reproduces the ends and is within about 90 in
	// between.
	//
	// AND MOST OF THE 259 WAS A DOUBLE-COUNT (found 2026-08-26, the W probes
	// in LOCAL/slfuzz/probes3 and the fn/ ladders).  Every function in the
	// ladder above CONTAINED CALLS, so each one already paid cilMigrationBase
	// (269) inside the CIL half; the 259 measured "for the first body" was
	// that same machinery seen a second time.  Probes that separate the two
	// say so directly: a function whose body is `integer i; i;` and nothing
	// else -- a body with a local and NO call -- costs ~5 beyond an empty
	// function, not 259, while one one-call function reads ~45 above what the
	// CIL half charges, and a SECOND and THIRD such function match the CIL
	// marginal exactly.  So the TRUE residue is ~45, once per script.
	//
	// The 259 nevertheless stays, for the same reason slImportCost keeps its
	// 35: dropping it to 45 fixes the fn/ probes (mean 110 -> 26) and breaks
	// the corpora (fonly bias -147 -> +67), because it has been compensating
	// the CIL half's under-charge on real bodies.  What DID land now is the
	// migration gate below: a local-only body no longer pays this at all,
	// which the probes prove and which costs the corpus nothing.
	//
	// WHAT IT IS NOT.  Nothing here is a per-function cost, and nothing is the
	// compiler sharing code: it does not.  Sixteen near-identical functions
	// emit sixteen full method bodies -- lslcomp on such a script produces 18
	// bodies and 78,915 characters of IL, every one of them present -- and
	// cilcost charges that IL correctly, a whole generated body within ONE byte
	// per copy.
	//
	// What does NOT repeat is the METADATA, because the file format holds it
	// once per distinct content.  Those same sixteen functions emit sixteen
	// `.locals init` directives that reference ONE signature blob, since their
	// locals are all `(int32)`.  Sixteen functions with different local types
	// need sixteen blobs.  That is why a ladder of DISTINCT generated bodies
	// costs 259, 325, 425, 469, 622, 763 while sixteen CLONES of a heavy body
	// cost nothing beyond their IL.
	//
	// So the count is DISTINCT LOCAL-VARIABLE SIGNATURES, not callables.  It
	// still saturates in that count, and the saturation is not explained: the
	// blob itself is a few bytes, so most of the 259 is whatever the runtime
	// builds from it, and raw metadata size, #Blob size and flat per-signature
	// and per-local rates are each ruled out with data in
	// LOCAL/slfuzz/PE-METADATA.md.
	//
	// It is levied on USER FUNCTIONS only.  The ladder varied functions on top
	// of a script that already had its state_entry, so the first body's cost is
	// the first FUNCTION's; charging an event would tax every script that has
	// nothing but state_entry, trivial.lsl included.
	//
	// What it buys, over 447 generated scripts with live readings: 205 exact to
	// 232, both whole-script anchors exact where the flat charge missed the 29K
	// one by a block, and a hand-written script of sixteen functions sharing one
	// local signature predicted exactly, where counting callables put it a block
	// high.
	slBodyMigBase = 45
	slBodyDouble  = 50
)

// A user function RETURNING a vector, rotation or list measures ~28 beyond
// its IL and type registration (LOCAL/slfuzz/fn/, FE ladder, 2026-08-26: a
// rotation return reads +124 where IL plus registration explains +92).  It is
// NOT charged yet: on the fonly corpus, whose fuzz functions return reference
// types constantly, adding it moves the bias from -147 to -205 -- the cost is
// already inside whatever the body over-charge compensates.  It lands with
// the statement-level recalibration; see R8.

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

// What an initialised global list's elements cost on the heap.  Measured on
// ladders of list length from 0 to 128 elements, one element type per ladder,
// 2026-08-25.  The rule below reproduces 128 of the 129 readings exactly -- the
// one exception reads the same as an empty list where its identically shaped
// twin does not, and came out of a run the grid cut short.
//
// A list is a backing ARRAY of 4-byte cells plus one object per element that
// needs one:
//
//	elements = 4*capacity(N) + sum over elements of slListElemBox(type)
//	                         + one string per DISTINCT string value
//
// The array is allocated at a CAPACITY rather than at the length, which is why
// a list of one integer costs the same as a list of four and a fifth element
// costs 28 where the fourth cost 12.  An average slope hides this and was what
// the first version of this model used; it read 4, 8 or 12 bytes low on every
// short list, which was 35 of the 128 scripts in the generated corpus.
//
// A value-typed element is boxed at 8 bytes plus whatever the value takes
// inline -- 12 for an integer or float, 20 for a vector, 24 for a rotation.  A
// string or key element is ALREADY a reference and is not boxed at all: it
// costs its cell, and the string it points at is charged once per distinct
// value in that list.  Sixteen copies of one literal cost one string; sixteen
// distinct literals cost sixteen.  The string itself is 14 plus two bytes a
// character, the same figure a scalar global string pays.
//
// The interning spans every LIST global in the script, not just one list.
// Measured 2026-08-25 over 127 generated scripts carrying literals planted in
// two scalars, in a scalar and a list, and in two lists: only the two-list case
// shares.  Two scalars naming one literal cost two strings, and so do a scalar
// and a list -- a scalar string global always keeps its own copy.  The rule
// below reproduces the heap of all 127 exactly.
const slListElemHeader = 8

// slListCapacity is how many cells the backing array holds for a list of n
// elements: nothing at all when the list is empty, and otherwise the next power
// of two at or above n, with a floor of four.
func slListCapacity(n int) int {
	if n <= 0 {
		return 0
	}
	c := 4
	for c < n {
		c *= 2
	}
	return c
}

// slListElemBox is what one element's own object costs, beyond its cell in the
// array.  A string or a key is a reference already and needs none.
func slListElemBox(t KeyWord) int {
	switch t {
	case STRING, LLKEY:
		return 0
	}
	return slListElemHeader + slGlobalInline[t]
}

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

	// The GLOBALS half is the v3 model (slglobals.go): everything a global
	// declaration adds, code and data together.  What CILScriptCost charged
	// for globals -- the per-field items, the one-time .ctor base, and the
	// user-string heap of the initializer literals -- comes back out of the
	// CIL total, and the v3 figure less the (independently verified) heap
	// goes into the code half below.  slScriptBase no longer needs the old
	// cilGlobalSectionBase refund: the charge itself is gone.
	globalsCIL := 0
	for _, it := range cost.Globals {
		globalsCIL += it.RuntimeBytes
	}
	if s.Globals != nil {
		gh := newCILStringHeap()
		for _, g := range s.Globals.Globals {
			if vd, ok := g.(*VariableDecl); ok && !vd.IsElided() && vd.Value != nil {
				gh.add(vd.Value)
			}
		}
		globalsCIL += gh.Bytes
		m.GlobalStrings = gh.Bytes
	}
	m.CIL -= globalsCIL
	base := 0

	m.Terms = SLTerms{
		ScriptBase: slScriptBase - base,
		Imports:    len(m.Imports) * slImportCost,
		Signatures: s.slParamCost(),
		TypeReg:    s.slTypeReg(s.slGlobalTypes()),
		CallArgs:   s.slCallArgs() * slCallArgNum / slCallArgDen,
		LocalSlots: s.slLocalCost(),
		Body:       s.slBodyCost(),
	}
	t := m.Terms
	m.Overhead = s.slAbsExtras() + t.ScriptBase + t.Imports + t.Signatures + t.TypeReg +
		t.CallArgs + t.LocalSlots + t.Body

	m.GlobalHeap = s.slGlobalHeap()
	// The v3 total is code AND data; the data half is the heap model below,
	// which the mod-512 congruence test verified exactly, so the code half
	// is the difference.
	m.GlobalsCode = s.SLGlobalsV3() - m.GlobalHeap
	m.Code = m.CIL + m.GlobalsCode + m.Overhead
	m.Blocks = (m.Code + slBlock - 1) / slBlock
	m.Heap = slBaseHeap + m.GlobalHeap
	m.Used = m.Blocks*slBlock + m.Heap
	return m
}

// slTypeRegCost is what a script pays the FIRST time it mentions a type,
// however many parameters, locals or globals go on to use it.  It is the same
// shape as slImportCost -- a name the assembly has to carry once -- and is
// presumably the TypeRef or TypeSpec the type needs.
//
// Sized to the byte on the grid on 2026-08-25, one parameter of a four-integer
// signature swapped for each type, body `{ integer i; i; }` held fixed:
//
//	integer  float  string      80   the baseline; these are free
//	list                       112   +32
//	key                        128   +48
//	vector                     128   +48
//	rotation                   132   +52
//
// integer, float and string are free because every script already holds them:
// the harness alone calls llOwnerSay with a string and llGetUsedMemory for an
// integer.  A script that somehow used none of the three would pay for them
// too, and this model would be low by that much; no such script exists.
//
// ONCE, not once per use, and the registration is shared between parameters and
// locals.  A second vector parameter costs 4 whether it joins the first
// signature (132) or makes a new one (204 against 148 for the same two
// signatures without vectors).  Adding a vector PARAMETER to a script that
// already has a vector LOCAL costs 8 -- the new signature -- where adding one to
// a script with no vector at all costs 48.
//
// What is NOT covered: a type mentioned only in an expression -- a cast, or the
// return of a library call whose value is never stored.  The walk below looks at
// declarations and return types only.  Nothing measured says whether those
// register the type; a script that casts to vector almost always has a vector
// somewhere else as well.
func slTypeRegCost(t KeyWord) int {
	switch t {
	case LIST:
		return 32
	case LLKEY, VECTOR:
		return 48
	case QUATERNION:
		return 52
	}
	return 0
}

// slTypeReg is the registration summed over the distinct types s mentions in a
// parameter, a local or global declaration, or a function's return type.
// slWalk walks the parts of s that are EMITTED, calling fn on each node
// (SelfFirst; fn returns false to skip a subtree, as in Walk).  Elided
// functions and globals are already skipped by Walk itself.  This also skips a
// `%` event handler that elides to nothing and every `$const` definition:
// neither prints, so neither can register a type, import a function, pass an
// argument or build a list in Second Life.  The whole-script counts below used
// to walk them anyway, so an unused `$const L = [1, 2];` charged the list
// literal term (G4.6.1).  A $const's uses are substituted by then and are
// counted where they land.
func (s *Script) slWalk(fn func(Node) bool) {
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch v := n.(type) {
		case *Event:
			if v.ElidesToNothing() {
				return false
			}
		case *Const:
			return false
		}
		return fn(n)
	})
}

func (s *Script) slTypeReg(skip map[KeyWord]bool) int {
	seen := map[KeyWord]bool{}
	s.slWalk(func(n Node) bool {
		switch v := n.(type) {
		case *Variable:
			seen[v.Type] = true
		case *VariableDecl:
			seen[v.Type] = true
		case *Function:
			seen[v.Return] = true
		}
		return true
	})
	total := 0
	for t := range seen {
		if skip[t] {
			// The globals register this type and the v3 globals figure
			// already pays for it; registration is shared, so charging it
			// here too would double-count.
			continue
		}
		total += slTypeRegCost(t)
	}
	return total
}

// slImports returns the distinct library functions s calls, sorted.
//
// Sorted rather than first-seen because this is a set the reader may want to
// scan, and because nothing downstream depends on the order -- only the count.
func (s *Script) slImports() []string {
	seen := map[string]bool{}
	s.slWalk(func(n Node) bool {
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
	s.slWalk(func(node Node) bool {
		if c, ok := node.(*Call); ok {
			n += len(c.Parameters)
		}
		return true
	})
	return n
}

// slBodyCost is the body term summed over every callable in s: slBodyCost for
// each one whose body is not empty, less the per-statement over-charge.  See
// the constants for the measurement the pair comes from.
func (s *Script) slBodyCost() int {
	// slBodyCost is the saturating whole-script term: see slBodyBase.  It counts
	// user functions with a non-empty body and charges a base plus a fixed amount
	// per doubling.
	// DISTINCT local-variable signatures, not functions: what costs is content
	// the script has not already interned, and two functions with the same
	// local types share theirs.
	// Only MIGRATING bodies -- ones with a call or a loop -- count.  A body
	// that is locals and arithmetic alone measures ~5 beyond an empty
	// function (probe W05), so whatever this term is, it belongs to the
	// migration machinery, which serializes the frame and so cares about the
	// locals signature.
	seen := map[string]bool{}
	each := func(params []*Variable, body *Block) {
		c, migrates := 0, false
		body.Walk(SelfFirst, nil, func(node Node, _ []Node, _ int) bool {
			switch node.(type) {
			case *AStatement:
				c++
			case *Call, *While, *Do, *For:
				migrates = true
			}
			return true
		})
		if c == 0 || !migrates {
			return
		}
		sig := ""
		for _, t := range buildSlotMapParts(params, body).locals {
			sig += t.String() + ","
		}
		seen[sig] = true
	}
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if f, ok := g.(*Function); ok && !f.IsElided() && f.Body != nil {
				each(f.Parameters, f.Body)
			}
		}
	}
	// USER FUNCTIONS only.  The ladder this comes from varied the functions on
	// top of a script that already had its state_entry, so the first body's
	// cost is the first FUNCTION's, and charging an event handler it would tax
	// every script that has nothing but state_entry -- trivial.lsl among them,
	// which predicts its live reading exactly today.
	n := len(seen)
	if n == 0 {
		return 0
	}
	lg := 0
	for v := n; v > 1; v >>= 1 {
		lg++
	}
	return slBodyMigBase + slBodyDouble*lg
}

// slLocalFrameCost is what a frame's k local slots cost in the whole-script
// code half, beyond what BodySize already charges for their declarations.
//
// It is a STAIRCASE, not a rate: 4*ceil((k-1)/4), which is the same 4-byte
// sawtooth C89 measured on int locals.  Byte-exact readings on 2026-08-25:
//
//	k =  1   0        k =  4   4        k =  8   8        k = 40   40
//	k =  2   4
//
// A flat byte a local is the straight line through that staircase.  It is
// exact at k = 4, 8 and 40 -- which is why a ladder measured at those counts
// reads 1.00 a local -- and up to three bytes out in between, which matters
// because a script may hold fifty frames and most of them are small.
//
// Charged here rather than in varDeclCost so CILFunctionCost.RuntimeBytes (the
// autobench copy cost that drives auto-inline) stays put: the calibration row
// `foo_000(){ integer a; b; c; d; }` is exact at 47 with no margin.  The cost
// is in the whole-script code half -- likely the locals signature in the PE --
// which is why copy-mode autobench never saw it.  slParamCost is the same
// pattern for the same reason.
func slLocalFrameCost(k int) int {
	if k <= 1 {
		return 0
	}
	return slLocalGranule * ((k - 2 + slLocalGranule) / slLocalGranule)
}

// slLocalCost is the staircase summed over every frame in s.  Slot assignment
// matches cilcost's: one slot per distinct *Source of a VariableDecl in the
// body, parameters excluded.  It is PER FRAME -- a script of twenty functions
// holding three locals each pays twenty steps, not the one a sixty-local frame
// would.
func (s *Script) slLocalCost() int {
	n := 0
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if f, ok := g.(*Function); ok && !f.IsElided() && f.Body != nil {
				n += slLocalFrameCost(len(buildSlotMapParts(f.Parameters, f.Body).locals))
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
				n += slLocalFrameCost(len(buildSlotMapParts(e.Parameters, e.Body).locals))
			}
		}
	}
	return n
}

// slParamCost is the parameter overhead of every function and event in s.
//
// It is charged once per DISTINCT parameter signature, not once per parameter
// and not once per function, at 4 a parameter in that signature.  Sized to the
// byte on the grid on 2026-08-25, with the body `{ integer i; i; }` held fixed
// and only the signatures varied:
//
//	4 functions, 4 params, ONE distinct signature      264
//	4 functions, 4 params, FOUR distinct signatures    288
//
// Same sixteen parameters either way; the twenty-four bytes between them are the
// three signatures the first script did not need.  A signature blob is interned
// by content, so four functions sharing one cost what one costs -- and it is the
// same 264 whether that shared signature is all integer, all float, or any mix
// of the two.
//
// Four a parameter rather than a flat charge because the cost grows with the
// signature's width: one function of one, two, four and eight parameters read
// -8, -2, +6 and +18 against a flat 10.  A 28-probe grid over seven types and
// four parameter counts has mean residual 5.8 bytes at 4 a parameter against
// 12.2 flat, and the generated corpora go from 245 of 447 exact to 253.
//
// It also needs no special case for a parameterless signature, which measured
// free: one, two, four and eight parameterless functions size exactly, because
// every script already holds void().
//
// This replaces slFuncParamCost=18 and slEventParamCost=10, which charged every
// parameter of every function and so over-billed a script whose functions share
// shapes by the factor of the sharing.
func (s *Script) slParamCost() int {
	seen := map[string]int{}
	note := func(params []*Variable) {
		if len(params) == 0 {
			return
		}
		sig := ""
		for _, v := range params {
			sig += v.Type.String() + ","
		}
		seen[sig] = len(params)
	}
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if f, ok := g.(*Function); ok && !f.IsElided() && f.Body != nil {
				note(f.Parameters)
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
				note(e.Parameters)
			}
		}
	}
	total := 0
	for _, n := range seen {
		total += n * slSignatureCost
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
	// listStrings is every string literal any LIST global has already charged
	// for.  It spans the whole script because that is the scope the interning
	// was measured over: a literal named by two different LIST globals costs
	// one string, not two.  A SCALAR string global is not in it and never
	// consults it -- the same measurement shows a scalar always keeps its own
	// copy, whether it shares its literal with another scalar or with a list.
	listStrings := map[string]bool{}
	inline, objects := 0, 0
	for _, g := range s.Globals.Globals {
		vd, ok := g.(*VariableDecl)
		if !ok || vd.IsElided() || vd.Name == "" {
			continue
		}
		inline += slGlobalInline[vd.Type]
		objects += slGlobalObject[vd.Type]
		objects += slInitializerHeap(vd, listStrings)
	}
	return slRoundUp8(inline) + objects
}

// slInitializerHeap is what a global's INITIAL VALUE costs on the heap beyond
// the empty object: two bytes per UTF-16 code unit of a string, and one element
// cost per element of a list.  A string literal is stored in the code as well
// (CILScriptCost's string heap); this is the separate copy the running script
// holds, measured at `string g = "<10 chars>"` costing 20 bytes over `string g;`.
func slInitializerHeap(vd *VariableDecl, listStrings map[string]bool) int {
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
			n := 4 * slListCapacity(len(l.Exprs))
			for _, e := range l.Exprs {
				t := e.GetType()
				n += slListElemBox(t)
				if t != STRING && t != LLKEY {
					continue
				}
				v, ok := slLiteralString(e)
				if !ok || listStrings[v] {
					continue
				}
				listStrings[v] = true
				n += slGlobalObject[STRING] + 2*slUTF16Len(v)
			}
			return n
		}
	}
	return 0
}

// slLiteralString returns the decoded value of a string or key literal, and
// whether e was one.  A key literal is a cast of a string, so the cast is
// looked through; anything else -- a computed expression, which standard LSL
// cannot have in a global initialiser anyway -- reports false and is charged
// its cell alone.
func slLiteralString(e Expression) (string, bool) {
	switch t := e.(type) {
	case *StringConstant:
		return decodeLSLString(t.Val), true
	case *StringLiteral:
		return decodeLSLString(t.Val), true
	case *Typecast:
		return slLiteralString(t.Value)
	}
	return "", false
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

func (s *Script) slAbsExtras() int {
	total, mig := 0, 0
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			f, ok := g.(*Function)
			if !ok || f.IsElided() || f.Body == nil {
				continue
			}
			switch f.Return {
			case VECTOR, QUATERNION, LIST:
				total += 28
			}
			c := CILFunctionCost(s, f)
			if c.HasCalls || c.HasLoop {
				for _, t := range buildSlotMapParts(f.Parameters, f.Body).locals {
					w := 0
					switch t {
					case VECTOR, QUATERNION:
						w = 44
					case LIST:
						w = 36
					case STRING:
						w = 12
					}
					if w > mig {
						mig = w
					}
				}
			}
		}
	}
	// EVENT bodies carry the same migrating-locals machinery: an added
	// state_entry holding a call and one vector local measured +59 over the
	// model while the same body without the local fit (+11), and a second
	// identical event added only +11 more -- once per script, same pool as
	// the functions (LOCAL/slfuzz/stmt2/ev).
	if s.States != nil {
		for _, state := range s.States.States {
			if state.Events == nil {
				continue
			}
			for _, e := range state.Events.Events {
				if e.Body == nil || e.ElidesToNothing() {
					continue
				}
				c := CILEventCost(s, state, e)
				if c.HasCalls || c.HasLoop {
					for _, t := range buildSlotMapParts(e.Parameters, e.Body).locals {
						w := 0
						switch t {
						case VECTOR, QUATERNION:
							w = 44
						case LIST:
							w = 36
						case STRING:
							w = 12
						}
						if w > mig {
							mig = w
						}
					}
				}
			}
		}
	}
	total += mig
	// Expression-position LIST LITERALS cost ONCE PER SCRIPT, not per
	// literal: bodies holding 1, 2, 4 and 8 of them all read +61..+69 over
	// the model, split across two functions the same (LOCAL/slfuzz/amp2 LL
	// ladders), and vector elements add ~32 once.  Global initializer lists
	// are the v3 model's and do not trigger this.
	globalLists := map[*List]bool{}
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if vd, ok := g.(*VariableDecl); ok {
				if lst, ok := vd.Value.(*List); ok {
					globalLists[lst] = true
				}
			}
		}
	}
	xlist, xlistVec := false, false
	nfnBody := 0
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if f, ok := g.(*Function); ok && !f.IsElided() && f.Body != nil {
				empty := true
				f.Body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
					if _, ok := n.(*AStatement); ok {
						empty = false
						return false
					}
					return true
				})
				if !empty {
					nfnBody++
				}
			}
		}
	}
	// Each content-carrying user function costs ~8 the model misses --
	// identical empty functions fit exactly, 8/16/32 identical one-call
	// functions read +38/+105/+243 (amp2 FN ladders).
	total += 16 * nfnBody
	nArgBI := 0
	s.slWalk(func(n Node) bool {
		switch v := n.(type) {
		case *List:
			if !globalLists[v] && len(v.Exprs) > 0 {
				xlist = true
				for _, e := range v.Exprs {
					switch slgElemKind(e) {
					case VECTOR, QUATERNION:
						xlistVec = true
					}
				}
			}
		case *Call:
			if !cilCallIsUser(v) && len(v.Parameters) > 0 {
				nArgBI++
			}
		}
		return true
	})
	if xlist {
		total += 65
	}
	if xlistVec {
		total += 32
	}
	// A builtin call CARRYING arguments is priced ~8 high by the CIL half
	// (amp2 HA ladders: -6.5 to -13 a call at 32x amplification).
	_ = nArgBI // measured -8/call at 32x in isolation; does NOT transfer to real bodies
	s.slWalk(func(n Node) bool {
		switch v := n.(type) {
		case *Typecast:
			if v.Value != nil && v.Value.GetType() == STRING {
				switch v.Type {
				case VECTOR, QUATERNION:
					total += 22
				}
			}
		case *If:
			if v.Else != nil && stmtTerminates(v.Body) && stmtTerminates(v.Else) {
				total += 44
			}
		}
		return true
	})
	return total
}
