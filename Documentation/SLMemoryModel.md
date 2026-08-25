# What `llGetUsedMemory` reports, and how `elslsize` predicts it

Phase two of the size predictor.  Phase one priced a script's elements with the
CIL cost model; this is the per-script overhead that model never charged for,
and the heap half of a reading it never modeled at all.

Every figure here is a live reading from Agni, taken on 2026-08-25 unless
stated.  Nothing in it is inferred from `lslcomp` or from the wiki.

## The shape of a reading

    llGetUsedMemory() = 512 * ceil(code_bytes / 512)  +  heap_bytes

Code is allocated in 512-byte **blocks**.  The heap the globals occupy is not.
This one fact explains the two things that surprise people:

- **Declaring one integer global moves a reading by exactly 8 bytes.**  It is
  heap, and heap is not rounded.
- **Adding a small function usually moves a reading by nothing.**  It is code,
  and until the code crosses a block boundary the reading cannot see it.

The block/heap split is slgo's `doc/memory.md`, measured 2026-08-08.  Everything
below was measured again for this model.

## How the code half was measured

A reading only pins the code to a 512-byte block, which is why the CIL model
could be 2400 bytes wrong for years without anyone seeing it.  The way through
is a **padding-crossing search**: append a filler of exactly known size and find
the pad at which the reading steps up a block.  At that pad the code is exactly
one byte past a block boundary, so its size is known to the byte.

The filler is slbench's, whose one-byte-a-step behaviour is itself measured:
pad *P* costs exactly `5 + P` bytes (`jump Z; @Z;` for the even parities, `i +
i + ...` terms for the rest).  Because the filler is part of the script that is
measured, `elslsize` can be asked about the very same text, and the difference
is the overhead -- with no unknown constant anywhere in the arithmetic.

44 probes were measured this way, each varying one feature against a common
base script.

## The code overhead

| term | value | what it is |
|---|---:|---|
| script base | 2429 | the assembly the SL compiler wraps around every script |
| global section | **-500** | `cilGlobalSectionBase` is spurious; see below |
| distinct library import | 35 | the assembly's reference to one library function |
| function parameter | 18 | beyond the 6 `cilParamCost` charges |
| event parameter | 10 | likewise; a parameterless event costs nothing |
| call argument | 8/5 | per argument at every call site |

**The script base.**  A bare script measured 2429 bytes above what
`CILScriptCost` charges for it, and fifteen probes that varied everything else
reproduced that within the 4-byte code quantum.  The CIL model never saw it
because it was calibrated on *differences* between scripts, and this cancels in
every difference.

**The global section base is spurious.**  `CILScriptCost` charges 500 bytes the
first time it sees a global.  The grid charges nothing: a script with one
integer global measured **508 bytes below** the model.  Every script has a
`.ctor` whether or not it has a global to initialise, so that cost is already
inside the script base and charging it again double-counts.

**Imports are per distinct function, not per call site.**  Nine llOwnerSay call
sites measured the same as one.  `cilcost.go` documents omitting this term
deliberately, on the grounds that it cancels in an optimisation delta -- true,
and irrelevant to an absolute prediction.

**Parameters, not events.**  Seven parameterless event handlers measured at
zero; eight handlers carrying twelve parameters measured 106 bytes above the
model.  Eight function parameters of eight different types measured 145, with no
type dependence visible above the quantum.

**Call arguments.**  A one-argument call is priced right (nine `llOwnerSay`
sites at zero); a four-argument call is about six bytes under (forty
`llMessageLinked` sites).  This is the term that carries the large scripts:
`sample.lsl` has 412 call arguments and was 1374 bytes under before it existed.
It is an empirical fit, not a mechanism -- the cost is presumably in how
arguments are marshalled rather than in the arguments themselves.

### What measured at zero

Worth recording, because each was a candidate and each is now ruled out.  All
are within the +/-8 the code quantum and filler parity allow.

Empty user functions (1 and 8), parameterless event handlers (1 and 7), extra
call sites to an already-imported function (9), local variables (8), an extra
state, distinct string literals (8), functions that call something and so stop
being leaves (8), integer arithmetic (40), string concatenation (40), list
append (40), `(string)` casts (40), if/else (20), and `for` loops (20).

**The evaluation-stack spill is per method, as `cilcost.go` has it.**  Forty
spilling call sites cost 44 bytes more than forty flat ones, not forty spills.
The hypothesis that it was per-site is refuted.

## The heap half

    heap = 292 + roundUp8( sum of inline sizes ) + sum of object sizes

Every script carries **292** bytes whatever its code -- measured on every probe
that declared no globals, over scripts from 3 to 57 blocks.

| type | inline | object |
|---|---:|---:|
| integer, float, key | 4 | 0 |
| string | 4 | 14 + 2 per UTF-16 code unit of its initialiser |
| list | 4 | 36 + 17 per element of its initialiser |
| vector | 12 | 0 |
| rotation | 16 | 0 |

The inline sizes share one slot block handed out in 8-byte granules, which is
why one integer global and two both cost 8, and four cost 16.  An
**uninitialised key measures zero object**, so it is a null reference and not an
empty string -- unlike an uninitialised string, which is a real 14-byte object.

53 probes; the rule reproduces every one of them exactly, mixtures included.

A **local** variable is code, not heap.  A **string literal** lives in the code
(the CIL model's user-string heap); an initialised *global* string holds a
second copy on the heap, at two bytes a character.

## How good it is

Against 46 live readings -- the 44 probes plus `trivial.lsl` and `sample.lsl`,
which the constants were not fitted to -- the prediction is **exact on 36** and
**one block out on 10**, in both directions.  It is never out by more than one
block.  Both whole scripts are exact.

The per-feature terms leave a residual scatter of roughly +/-300 bytes that is
not explained.  Most of it is invisible: only which side of a boundary the code
lands on is observable, so a prediction 300 bytes wrong is usually a prediction
that is exactly right, and the misses are the scripts that sat near a boundary.

This is why `Used` is worth more than `Code`.  `Code` is an estimate with a few
hundred bytes of slop; `Used` is the answer.

## What is still not modeled

The heap a script allocates once it **runs** -- values built at run time, a list
that grows, the event queue.  The prediction is for the reading at the top of
`state_entry`, which is where the probes took theirs.  A reading taken later is
larger by whatever the script has since allocated.

## Reproducing this

The probe generators and the crossing-search driver are not in the tree; they
are small and are described completely above.  The measurement loop is:

1. Build `script + padfn(P)` for a pad `P`.
2. Run it live (`slrun file.lsl`) and read `llGetUsedMemory`.
3. Binary-search `P` in [0, 512) for the step -- three rounds of eight
   parallel runs is enough.
4. At the crossing, `code = 512 * floor(reading_at_pad_0 / 512) + 1`.
5. Compare with `elslsize --json` on the very same padded file.

The heap half needs no search at all: for any script whose heap is under a
block, the heap **is** the reading modulo 512.
