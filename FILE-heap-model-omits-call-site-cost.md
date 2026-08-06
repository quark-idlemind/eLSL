NEW -- the heap cost model omits ~36 bytes per call site, so every size decision
made on it under-values eliminating a call

`~/bin/lslsize`'s `RuntimeBytes` column is not a measurement of heap.  It is the
Round-18 model from `sl_bench/results.md` evaluated on real CIL sizes:

    RuntimeBytes = 16 + len(Name) + BodySize + N_params*6
                 + (HasCalls ? 297 + sum(localMig[type]) + ... : 0)

Every term in it is per-METHOD.  There is no per-CALL-SITE term, and in world
there is one.  Measured live on Agni 2026-08-06 with `autobench` copy mode
(shape `f_CNT(){...}`, padding 389, titles held to 8 characters):

    N uses    f_CNT(){ llOwnerSay((string)llGetOwner()); xN }
    of the      measured        lslsize model     error
    call
      1            420              347           +73
      3            560              379          +181
      6            776              423          +353

The measured slope is **71 bytes per use** where the model's is 15.  Each use is
two builtin call sites, so a builtin call site costs about **36 heap bytes more
than its IL**.  The same function with the call cached in a local:

      1            448              391           +57
      3            520              411          +109
      6            624              447          +177

slope **35 per use** -- one call site plus a local read.  The 36-byte difference
between the two slopes is a pure differential and needs no model at all:
**replacing one nullary builtin call with a local read saves 36 heap bytes.**

A user-function call site costs more still.  Same shapes with `g_0(1)`, where
`key g_0(integer a){return llGetOwner();}` is in the preamble (padding 377):

    N       raw      cached     measured delta     model delta
    1       408        448          +40              +40
    3       600        520          -80              +24
    6       888        624         -264               -8

    raw = 312 + 96N     cached = 413 + 35N     delta = 101 - 61N

**61 heap bytes per user-function call site**, against 36 for a nullary builtin.
Both break even under N=2.  The model puts the user-function break-even at 5 and
the builtin one at 11.

The first call site in a method is priced correctly, because the 297-byte
migration base absorbs it: `f_CNT(){llDie();}` measures 340 against a model of
339.  It is the second and later ones that are free in the model and not in
world.

A second, smaller omission from the same measurement run: string literals.
`f_CNT(){string x; x="sCNT";}` (literal varied per copy) measures 59 against a
model of 50 -- about 2 bytes per character plus one, which is the UTF-16 storage
the model does not count because it is in the PE's user-string heap and not in
any method body.

A third error, in the other direction and much larger: the model's `HasCalls`
predicate fires on runtime helper calls that do not migrate.  `x=NULL_KEY`,
`x=ZERO_VECTOR` and `x=[]` all compile to a `call` in CIL, so the model charges
the 297-byte checkpoint and a local migration:

    f_CNT(){key x; x=NULL_KEY;}         model 399   measured  61 +-0
    f_CNT(){vector x; x=ZERO_VECTOR;}   model 443   measured 105 +-0
    f_CNT(){list x; x=[];}              model 383   measured  49 +-0

In each case the model WITHOUT the migration term is right to the byte (62, 106,
50).  So the migration model is exact; what is wrong is deciding when to apply
it.  `HasCalls` has to mean "calls something that can yield", not "contains a
`call` opcode".  Three of the seven LSL types have a default value that trips it,
so this is not a corner case -- it is a 338-byte overstatement on any function
holding a key, vector or list and calling nothing.

## Why it matters

Everything that decides "is it worth removing a call" reads this model:
`shouldAutoInline`, `#pragma show-savings`, the CSE threshold comment, and every
number in [[S9]] -- whose entire heap column is this model, not a measurement.
See [[C57]] for the separate matter of `script/cilcost.go` disagreeing with
lslsize on IL; this entry is about lslsize's own heap column disagreeing with
Second Life.

Known consequences so far:

  - [[S2]]'s refutation is itself refuted.  It concluded CSE costs 32 bytes at
    N=3 and breaks even at N=11; in world CSE **saves 40 bytes** at N=3 and
    breaks even at N=1.8.
  - [[S9]]'s `CSENullaryBuiltins -0.008%` has the wrong sign.
  - `AutoInline`'s 14.8% is computed with call sites mispriced in both
    directions at once (inlining deletes a call site at each of m sites and
    duplicates the callee's own k call sites m times), so it is not simply
    understated -- it needs re-running, not adjusting.
  - The per-type local migration constants are NOT affected; they were checked
    against the same run and hold (see the S10 report).

## Suggested fix

Add a per-call-site term to the model and recalibrate it in world, then re-run
the S9 sweep.  The rough model already in `sl_bench/results.md` ("builtin base =
31, user fn base = 46, per-arg ~5") is far closer to the measurements above than
the CIL-derived one is; the two have simply never been reconciled.
