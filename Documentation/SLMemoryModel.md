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
| parameter in a distinct signature | 4 | once per signature, not once per function |
| distinct type registration | 32-52 | once per script per `list`/`key`/`vector`/`rotation` |
| local slot | 1 | per local in a user function or event; not in `RuntimeBytes` |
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

**Parameters are charged once per distinct signature.**  This model used to
charge 18 a function parameter and 10 an event parameter, on top of the 6
`cilParamCost` already in the CIL model, on every function that had them.  It
now charges nothing per parameter of a shape the script already holds, and 4 a
parameter once per distinct signature.

Two probes settle it.  Both hold the body at `{ integer i; i; }`, both have four
functions of four parameters -- sixteen parameters either way -- and differ only
in how many distinct signatures those sixteen make up:

| probe | signatures | grid |
|---|---:|---:|
| four functions, all `(integer, integer, integer, integer)` | 1 | 264 |
| four functions, four different type orders | 4 | 288 |

The twenty-four bytes between them are the three signatures the first script did
not need.  A signature blob is interned by content, so four functions sharing one
cost what one costs, and a per-parameter charge over-bills a script whose
functions share shapes by the factor of the sharing.

A parameterless signature is free: one, two, four and eight parameterless
functions size exactly, because every script already holds `void()`.

It is the same 264 whether that one shared signature is all `integer`, all
`float`, or any mix of the two -- composition does not matter, only width and
count.

Four a parameter, not a flat charge, because the cost grows with the signature's
width: one function of one, two, four and eight parameters reads -8, -2, +6 and
+18 against a flat 10.  A 28-probe grid over seven types and four parameter
counts has mean residual 5.8 bytes at 4 a parameter against 12.2 flat.  Charging
by width also makes the parameterless case fall out for free.

Do not tune this against the generated corpora.  They hold 3252
parameter-bearing functions in 2676 distinct signatures -- 1.22 to one -- so a
per-signature term there is 82% a per-function term, and their preferred value of
18 to 20 is re-fitting the per-function overcharge this replaced.

The 18 came from eight parameters on a *single* function sized as a whole script,
so it was measuring something that scaled with the function, not with its
parameters, and it survived because it helped the generated corpora.

**What is still missing.**  The cost is sublinear in the NUMBER of signatures --
one, two, three and four distinct four-parameter signatures read 16, 22, 32 and
38 above the rest of the model, so the first costs about twice the fourth.  That
is the same saturation the body term shows, and it is recorded unexplained rather
than fitted.


**A type is registered once per script.**  A script pays the first time it
mentions `list`, `key`, `vector` or `rotation`, however many parameters, locals
or globals go on to use it -- the same shape as a library import, and presumably
the TypeRef the type needs.  One parameter of a four-integer signature swapped
for each type, body held fixed:

| signature | grid | registration |
|---|---:|---:|
| `(integer, integer, integer, integer)` | 80 | baseline |
| one `string` | 80 | 0 |
| one `list` | 112 | 32 |
| one `key` | 128 | 48 |
| one `vector` | 128 | 48 |
| one `rotation` | 132 | 52 |

`integer`, `float` and `string` are free because every script already holds them.

It is paid ONCE, and parameters and locals share it.  A second vector parameter
costs 4 whether it joins the first signature or makes a new one; adding a vector
parameter to a script that already has a vector local costs 8 -- just the new
signature -- against 48 for the first vector anywhere.

Adding this, with the signature term charged by width, took the generated corpora
from 229 of 447 exact to 253 and their mean absolute error from 261 bytes to 233.
A 28-probe grid over seven types and four parameter counts, sized to the byte,
has mean residual 5.8 bytes.

**A global's per-type cost is a slope, not a reading.**  `cilGlobalTypeCost` is
the marginal cost of one more global of that type, fitted from ladders of one to
eight globals: `integer` 16, `float` 26, `string` 18, `key` 24, `vector` 45,
`rotation` 56, `list` 20.  The scalars are not interchangeable -- a `float` field
is ten bytes dearer than an `integer` one.

Measure these by fitting a slope, never by sizing one global.  A vector ladder
read as correct at four globals under the previous figures because the slope was
14 too high and the intercept 48 too low, and at n=4 they cancelled exactly.

**What a global still costs that the model does not charge.**  Two things,
both measured and both deliberately left out:

  - *the symbol name*, a byte a character.  `integer a;` is 24 and
    `integer aaaaaaaaaaaaaaaaaaaa;` is 44; a function name stretched the same way
    moves by the same 20, and the model charges that one (`cilNameBase + nameLen`)
    but not this one.  Adding it makes real scripts WORSE -- `sample.lsl` goes
    from 97 bytes over to 186, its 89 characters of global names exactly -- because
    the model already over-charges by about 83 bytes on the median script.  A real
    cost added on top of an unlocated over-charge is a regression.  Find the
    over-charge first.
  - *a once-per-type charge for having a global of that type at all*, over and
    above `slTypeRegCost`: `string` 20, `list` 28, `key` 38, `rotation` 40,
    `vector` 47.  These are read off the same ladders' intercepts and they are
    real, but they DO NOT ADD.  Two types over-charge by one intercept's worth
    and five types by about two, so the thing saturates and a per-type sum is the
    wrong shape.  Single-type ladders cannot see this; the mixed-type probes are
    in `LOCAL/slfuzz/globals-exact.md`.

**Local slots.**  Four, eight and forty uninitialised integer locals in a
non-migrating function, sized to the byte on 2026-08-25, were each one byte
over what `varDeclCost` put in `BodySize`.  Forty floats agreed; forty strings
were 1.10.  The byte is charged here, not in `CILFunctionCost`, because
autobench's four-decl copy-cost row is already exact at the `BodySize` figure
and auto-inline should not see this.

**Call arguments.**  A one-argument call is priced right (nine `llOwnerSay`
sites at zero); a four-argument call is about six bytes under (forty
`llMessageLinked` sites).  This is the term that carries the large scripts:
`sample.lsl` has 412 call arguments and was 1374 bytes under before it existed.
It is an empirical fit, not a mechanism -- the cost is presumably in how
arguments are marshalled rather than in the arguments themselves.

### What measured at zero

Worth recording, because each was a candidate and each is now ruled out AS A
WHOLE-SCRIPT OVERHEAD TERM -- that is, the model already charges them through
`cilcost` and owes nothing further.  All are within the +/-8 the code quantum and
filler parity allow.

Do not read this list as "these are free".  Several of them are not, and
byte-exact measurement says so: an extra state carrying one empty `state_entry`
costs 46 bytes, a second empty event in a state costs 44, and an empty user
function costs about 35.  What measured at zero is the RESIDUAL after `cilcost`
has priced them -- and a state ladder of one, two, four and eight confirms it,
the grid at `4 + 45.6n` against the model's `0 + 46n`.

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
| list | 4 | 36 + its elements, below |
| vector | 12 | 0 |
| rotation | 16 | 0 |

### What a list's elements cost

Measured 2026-08-25 on ladders of list length from 0 to 128 elements, one
element type per ladder.  A list is a backing **array of 4-byte cells** plus one
object per element that needs one:

    elements = 4*capacity(N) + sum of element boxes + one string per DISTINCT string value

The array is allocated at a **capacity**, not at the length: the next power of
two at or above N, with a floor of four.  So a list of one integer costs the
same as a list of four, and the fifth element costs 28 where the fourth cost 12.

A **value-typed** element is boxed at 8 bytes plus whatever the value takes
inline.  A **string or key** element is already a reference and is not boxed at
all -- it costs only its cell, and the string it points at is charged once per
distinct value in that list.

| element | box | so N of them cost |
|---|---:|---|
| integer, float | 12 | `4*cap(N) + 12N` |
| vector | 20 | `4*cap(N) + 20N` |
| rotation | 24 | `4*cap(N) + 24N` |
| string, key | 0 | `4*cap(N) +` 14 + 2/char per distinct value |

The string figure is the same one a scalar global string pays.  Sixteen copies
of one literal cost one string; sixteen distinct literals cost sixteen.

### Who shares a literal with whom

The interning spans **every list global in the script**, and stops there.
Measured 2026-08-25 by planting one literal in two globals in each of the three
possible shapes, over 127 generated scripts:

| the literal is named by | strings on the heap |
|---|---|
| two lists | **one** |
| a scalar and a list | two |
| two scalars | two |

So a list global's string literals are interned with every OTHER list global's,
and a scalar string global always keeps its own copy -- whether it shares its
literal with another scalar or with a list.

The measurement is unusually clean because the heap half was already exact on
every script of the previous corpus, so any heap error at all was the answer --
and interning shows up as the model reading HIGH, the opposite sign to every
other error the corpus has ever produced.  Sharing between two lists came out at
exactly the string's cost: 174 bytes for an 80-character literal, which is
14 + 2 a character.

With the rule in, the heap is exact on 127 of 127 in both corpora -- the one
built without any sharing and the one built to force it.

**This rule reproduces 128 of 129 live ladder readings exactly.**  The single
exception reads the same as an empty list where its identically shaped twin does
not, and came out of a run the grid cut short.

The first version of this model charged a flat 17 bytes an element, fitted to
the single probe `list g = [1, 2, 3];`.  It was low for every element type and,
because it was an average, low by 4, 8 or 12 bytes on every SHORT list -- which
is why 35 of the 128 scripts in the generated corpus (phase three) had a heap
error, every one of them a script with an initialised list.  With the capacity
rule the corpus's heap is **exact on all 127 scripts that ran**.

The inline sizes share one slot block handed out in 8-byte granules, which is
why one integer global and two both cost 8, and four cost 16.  An
**uninitialised key measures zero object**, so it is a null reference and not an
empty string -- unlike an uninitialised string, which is a real 14-byte object.

53 probes for the scalars and 129 ladder points for the lists; the rule
reproduces all of them, mixtures included, with the one exception noted above.
Run against 127 randomly generated scripts (phase three) the heap prediction is
exact on every one.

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

## 2026-08-26: the globals half is the v3 model, and the calling constants moved

Globals are no longer priced by cilGlobalTypeCost and the .ctor base:
script/slglobals.go carries the v3 model -- per-declaration slopes in
quarter-bytes, once-per-script type registrations with their sharing rules,
NULL_KEY's two-context interning, power-of-two list capacities and the
data-section layout -- fitted over 394 byte-exact in-world measurements
spanning 1 to 64 globals (LOCAL/slfuzz/globals-algorithm.md is the full
derivation).  Both globals corpora now read mean 4-5 bytes, every script
within one block.

On the functions side, the same campaign's probe rounds moved slImportCost
to 20 (flat; the name-length shape is refuted), slBodyMigBase to 45 with a
migration gate (the old 259 double-counted cilMigrationBase), halved the
signature doubling, and added the measured absolute-layer extras: reference
returns, the migrating-locals registration (shared, once per script, events
included), string-to-vector/rotation casts, both-return if/else, the
expression-list-literal machinery (once per script), and a per-content-
carrying-function 16.  The whole-corpus scoreboard, before and after, is in
LOCAL/slfuzz/landing/STATE.md; the headline is 422 of 448 corpus scripts
within one 512-byte block (was 419), with the probe suites 4-20x tighter
and the systematic bias gone (-93 to +21).
