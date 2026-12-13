# CIL Cost Model

Working notes for `script/cilcost.go` -- the per-function CIL-byte and Mono-heap
cost estimator that feeds the auto-inline break-even formula.  Validation
procedure and lessons from the 2026-05 and 2026-06 calibration rounds.

## What the estimator outputs

- **CodeSize**: CIL instruction bytes in the method body.  Validated byte-exact
  against `lslcomp` -- but see the caveat below: `lslcomp` is an OLD snapshot of
  the Linden compiler, and CodeSize rests on it alone.
- **RuntimeBytes**: per-function `llGetUsedMemory()` cost.  Validated within
  the measurement margin against in-world `autobench`.

### Caveat: `lslcomp` is not the current Linden compiler

`lslcomp` is built from an **old snapshot** of the LSL compiler; the current
source is not available to this project.  It is mostly reliable, and it is the
only local oracle that answers CIL questions at all -- but it is **known wrong**
in at least one place.  On integer-literal overflow it truncates to the low 32
bits, reporting `4294967296` as `0`, where live Second Life clamps to `-1` (and
eLSL, which clamps, is the one that matches).  Confirmed in-world 2026-07-27.

What that means for this model:

- **RuntimeBytes is unaffected** -- it is calibrated against in-world
  `autobench`, not against `lslcomp`.  It is also the number that governs the
  64 KB script limit, so the figure that matters most has independent backing.
- **CodeSize rests on `lslcomp` alone.**  If the snapshot emits different CIL
  than the deployed compiler for some construct, CodeSize is wrong there and
  nothing local would catch it.  CIL emission for ordinary constructs is a far
  more stable surface than the lexer edge cases where `lslcomp` actually failed,
  so this is a caveat to keep in mind rather than a known defect -- but a
  CodeSize surprise should be checked in-world before the model is "corrected"
  to match `lslcomp`.

General rule for any `lslcomp` result: **screen with it, confirm in-world before
acting on it.**  It is free and instant and finds real bugs; it is not the
deployed compiler.

Formula:

```
RuntimeBytes = 16 + len(Name) + BodySize + N_params*6
             + (migrates ? 269 + sum(localMig[localtype])
                         + sum(localMig[paramtype])
                         + 36 * (distinct return types of its BUILT-IN calls) : 0)
BodySize     = (12 + CodeSize + 3) & ~3
migrates     = HasCalls || HasLoop || ReturningIfElse
```

`localMig` per type (applies to locals AND params when it migrates):
int 37, float 40, string 36, key 40, vector 40, rotation 40, list 36.

A method saves its frame at a migration checkpoint when it makes any call OR
contains any loop -- a call-free `for`/`while` still pays the full 269 base.

`CodeSize` is built from per-construct costs.  The call-site and loop costs were
recalibrated against autobench on **2026-06-02** (the older model charged only
the bare call/branch opcode and read ~30-50% low on call/loop-heavy functions):

| construct | CodeSize contribution |
|-----------|-----------------------|
| built-in call site | 31 base + args (+10 if value-returning) |
| user call site | 48 base + args (+13 if value-returning) |
| call in an argument or list element | +40 spill **per value already live** |
| value-op whose **left** operand contains a call | +40 spill (R-to-L eval) |
| the spill above | charged **once per method**: per type, the most values of that type live at any one call |
| `while` / `for` back-edge | 30 (per-iteration checkpoint, not a bare `br`) |
| `do`-`while` back-edge | 37 |
| `do`-`while` one-time temp | 36 (per method, not per loop; not in the two-slot pool) |
| `-`, `/`, `%` and their op-assigns | +4 over `+` / `*` |
| `if`/`else` with BOTH branches returning | migrates, +24 |
| `v.x = f` on a local vector | 14 (read-modify-write, not a store) |
| `v.x = f` on a global vector | 22 |

Constants live in `cilcost.go`: `cilMigrationBase`, `cilBuiltinCallBase`/`Ret`,
`cilUserCallBase`/`Ret`, `cilCallSpill`, `cilLoopBack`, `cilDoBack`,
`cilReturnElsePenalty`.  The regression anchor is `cilcost_calib_test.go`.

### The spill is proportional to stack depth, not a per-call constant

A call is a preemption point: every value already on the evaluation stack must
be spilled to migration-safe storage across it.  The charge is therefore the
NUMBER of live values, which until **2026-08-06** this model got wrong -- it
charged a flat 40 for any call-containing argument, including the first, and
nothing at all for a call inside a list literal.  `callSpillCost` now takes the
live-value count:

| position of the call | values live | note |
|----------------------|-------------|------|
| argument *i* of a built-in call | *i* | static: nothing pushed before argument 0 |
| argument *i* of a user call | *i* + 1 | instance method: `this` is pushed first |
| element *i* of a list literal | *i* | elements evaluate left to right |
| operand of a `+` chain | operands to its RIGHT | binops evaluate right to left |

Measured in live Second Life (`llGetUsedMemory`, Agni/Haut Quai, 2026-08-06),
60-100 copies per point, so 5-9 bytes of resolution:

    a call at element i of a 20-element list literal, over the no-call literal
      i =  0        5       10
        34.2    239.0    435.2      -> 41.0 and 39.2 bytes per preceding element

    the same list as a (list)a + b + ... chain, over the no-call chain
      i =  0                10
       785.0             401.1      -> 41.3 and 44.6 bytes per following operator

The practical consequences are large and go both ways.  `llOwnerSay((string)
llGetOwner())` was overcharged ~40 bytes, which is why call sites looked twice as
dear as they are to `shouldAutoInline` and to every re-derivation of the CSE
threshold.  And `RewriteListLiterals` -- which turns `[a, b, c]` into
`(list)a + b + c` -- is a large PESSIMISATION when an early element contains a
call, because it converts *i* spills into *n-1-i* of them: measured at 657 bytes
per copy on a 20-element list whose element 0 calls.  See the finding filed with
this change.

`RewriteListLiterals` now asks the model before rewriting (`ListChainDelta`), so
that measurement is no longer only a diagnosis -- it is a guard.  Asking it
required one further correction, found the same way:

    the `(list)` cast is NOT a flat 15 bytes.  It costs exactly one list
    APPEND of a value of the source type -- 5 for the already-boxed
    string/key/list, 10 for a boxed value type -- which is the one-element
    literal `[x]` less its 5-byte newobj.

Measured over 512 copies of a single statement, so 1 byte of resolution
(llGetUsedMemory, Agni/Haut Quai, 2026-08-06), against a plain store of the
same value:

    gS = "a";   0        gI = 1;     0
    gL = ["a"]; +10      gL = [1];   +15      <- newobj(5) + append(5 or 10)
    gL = (list)"a"; +5   gL = (list)1; +10    <- append alone

The flat 15 put the chain 5 bytes the WRONG side of the line for a list of
strings, where world says it is 5 bytes cheaper, and 5 bytes wrong for every
value-typed element.  Left uncorrected, the new guard would have kept the
literal at 4171 corpus sites, each a small loss.  The per-element overheads
(5/10) and the spill slope were already right; only this intercept was wrong.

### ...and it is paid ONCE PER METHOD, sized by the maximum (C62, 2026-08-12)

Every shape the 2026-08-06 fit used held exactly ONE call-bearing expression per
function, so "per site" and "per method" were indistinguishable in that data.
They are not the same thing, and world says per method.

A method's migration frame has to be able to hold the largest evaluation-stack
live set any one of its preemption points presents, and it is allocated once.  A
second statement no deeper than the first raises nothing; a deeper statement
raises the maximum.  Measured in live Second Life (profile mge, `automate`), 16
copies of an uncalled function, `llGetUsedMemory()` read in `state_entry`, so 32
bytes per copy of resolution.  The shapes are the calibration rig's own
`listLit(at)` -- a 20-element literal with element `at` replaced by a call -- so
they also reproduce the 2026-08-06 single-statement rows (768.0 against 785.1,
960.0 against 960, 1184.0 against 1186.1):

    variant                          used   per copy   what it gives
    base   (empty bodies)            3876       --
    one0   call at 0                16164      768.0   zero-spill reference
    one5   call at 5                19236      960.0   spill(5)  = 192
    one10  call at 10               22820     1184.0   spill(10) = 416
    two0   two call-at-0 statements 23332     1216.0   a second statement's
                                                       STRUCTURE = 448
    both   call-at-10 + call-at-5   29988     1632.0
    two10  call-at-10 twice         30500     1664.0

`two0` is the control: two statements each holding a call, but with nothing live
at either, so it prices the second statement's structure with its spill set to
zero.  Then

    both   per-site predicts 1184 + 448 + 192 = 1824;  max predicts 1632.  Got 1632.
    two10  per-site predicts 1184 + 448 + 416 = 2048;  max predicts 1632.  Got 1664.

`both` lands exactly on the maximum and `two10` within one resolution unit of it,
while per-site is 6 and 12 units out.  It is not "flat per method" either: the
spill still scales with depth WITHIN one statement (192 at 5, 416 at 10), so what
is charged once is a maximum, not a constant.

Two earlier rows this explains, which per-site charging could not: sixteen copies
of one call-bearing literal in ONE function measure the same as one copy, and
`erica.lsl`'s four copies of one shape in a single event measured a zero
difference between spellings where a per-site model predicted 620.

**How it is implemented.**  The per-site charge was computed deep inside
expression costing and summed; a maximum cannot be.  So `cilCostCtx` now carries

- `liveDepth` -- how many already-evaluated values are on the evaluation stack
  when the expression being costed starts.  Each combining construct raises it
  for the operand it evaluates last, which is exactly what the per-site charges
  used to encode: list element *i* by *i*, call argument *i* by *i* (plus 1 for a
  user call's `this`), and a binary operator's LEFT operand by 1 (operands
  evaluate right to left).  It composes down the nesting, so the depth AT a call
  equals the sum of the charges the old model levied above it.
- `maxSpill` -- `max(liveDepth * cilCallSpill)` over every `*Call` in the
  callable, accumulated by `noteSpill`.  (Superseded 2026-12-12: see "Spill
  storage is per type" below.)

`cilCallableCost` adds `maxSpill` to `CodeSize` ONCE, after the statement walk
(and the parameters-as-locals walk adds its own to `InlineCodeSize`), so the
spill still flows through `BodySize` alignment into `RuntimeBytes` exactly where
it was calibrated.  Because a maximum over one preemption point IS that
preemption point, every single-statement shape in `cilcost_spill_test.go` and
`cilcost_calib_test.go` is byte-identical before and after; only `both` and
`two10` move (1816 -> 1616 and 2016 -> 1616).

**What it changes for consumers.**  It lowers the cost of any method holding more
than one call-bearing expression, which is common: over the 341-file corpus at
`/Users/claude/src.lsl`, 257 of the 339 files that report a cost report a lower
total and none a higher one, -4.07% in aggregate (worst case -4800 on
`HUD/v3.9.1rc2/Receiver.elsl`, whose `avatarHeight` drops 440 = 11 spills it used
to pay several times over).  No file's OUTPUT changed, with the default flags or
with `-P auto-inline,merge-vars,unused-params,reorder-decls,shrink-names,`
`elide-assignments,hoist`: `shouldAutoInline` weighs the definition cost `D`
against the per-copy `InlineCodeSize`, and the method maximum leaves BOTH, so it
cancels out of the break-even unless a copy's maximum differs from the
definition's.  The `show-savings` numbers move; the decisions did not.

### Spill storage is per type (2026-12-12)

`liveDepth` is now `live`, a stack of the live values' TYPES (`cilThisType`
for a user call's `this`), and `noteSpill` keeps, per type, the most values of
that type live at any one call (`spillMax`).  `maxSpill` is `cilCallSpill`
per slot of that.  Measured live with slbench:

| method | reorder saves (SL) | old model | new model |
|---|---:|---:|---:|
| one site spilling (this, int, string) | 40 | 40 | 40 |
| one site spilling (this, int, int) | 44 | 40 | 40 |
| two sites, (this, int, int) and (this, int, string) | 88 | 40 | 80 |
| two sites, both (this, int, int) | 48 | 40 | 40 |

`gA(int, string, CALL)` twice and `gA(...)` + `gB(string, int, CALL)` both
measure 1908, so the stack position does not matter, only the count per type.
When every deepest site holds the same mix of types the two models agree,
which is every calibration shape in `cilcost_spill_test.go` and
`cilcost_calib_test.go`.  On `samples/optimizer-test.lsl` the spill
reordering (`ReorderForSpills`) measured -96 in world against -40 from the
old model and -80 from the new.  Over corpus2 + samples the predicted code
moves on 2 of 1072 scripts (+120 bytes).  One CSE decision changes and is
right: `test-integration-pipeline-stress` measures 2484 -> 2440 in world
against -46 predicted.

Two things the measurement implies that the model still does not do:

- `InlineCodeSize` carries one copy's maximum, so a body inlined at several sites
  into the SAME caller is overcharged by up to one spill per extra copy.  Getting
  that right needs the destination's maximum, which the break-even does not have.
- `ListChainDelta` stays a STATEMENT-level comparison (see
  `Documentation/OptimizerSafety.md`, S19).  Under a per-method maximum the
  difference between two spellings of one statement is realised only when that
  statement is the method's deepest; pricing it exactly would need a joint
  decision over all the literals in a method, since each one's spelling changes
  the maximum the others are measured against.  The statement-level answer is an
  upper bound on the realised difference and errs towards keeping the source
  form.

**Do not validate any of this against `~/bin/lslsize`.**  Its RuntimeBytes column
is the Round-18 formula evaluated on real `lslcomp` CIL sizes, and `lslcomp` does
not reproduce Linden's spill codegen at all: it reports byte-identical
RuntimeBytes (589) for the two chain shapes above, which differ by 785 bytes per
copy in world.  lslsize is ground truth for IL and a model for heap.
`script/cilcost_spill_test.go` holds the live-SL table and the delta-sign
assertions.

### The return temp: one migratable slot per DISTINCT RETURN TYPE (C60, 2026-08-12)

> **Scope, added 2026-08-13.**  Everything in this section was measured with
> BUILT-IN callees, and its per-TYPE spread does not survive a finer rig: the
> temp costs the same for every return type (C88, below), so the "int 40, string
> 40, float 40, key 56" fitted here is one 8-byte quantum of noise on a 64-copy
> run.  The COUNT rule -- one per distinct type -- stands.  The term is **measured at ZERO for a call to a USER
> function** -- see "Measured at zero for USER calls" below.  Since C87
> `cilCostCtx.retTypes` collects BUILT-IN callees only, and `callCost` gates
> `noteReturnType` on `!cilCallIsUser(c)`; read every "value-returning call" in
> this section as "value-returning built-in call".

After the spill fit the model's residual against world was no longer structural,
but it was uniformly NEGATIVE on one family of shapes: any method making a
value-returning call read 13 to 59 bytes low, and the offset did not scale with
the number of calls.  It is a migratable temp slot holding the returned value,
and a method holds ONE PER DISTINCT RETURN TYPE.

Measured in live Second Life (profile mge, `automate`), 64 copies of an uncalled
function, `llGetUsedMemory()` read in `state_entry`, so 8 bytes per copy of
resolution; base (empty bodies) 5924, an empty copy costing 40 of it.  Per copy,
with that base subtracted:

    v1   llDie();                                296.0
    v3   llDie(); x3                             360.0   32 per extra void call
    i1   llGetFreeMemory();                      344.0
    ii   llGetFreeMemory(); x2                   384.0   40 per extra int call
    i3   llGetFreeMemory(); x3                   424.0
    i4   llGetFreeMemory(); x4                   456.0
    k1   llGetOwner();                           352.0
    kk   llGetOwner(); x2                        384.0   32 per extra key call
    s1   llGetObjectName();                      344.0
    ss   llGetObjectName(); x2                   384.0   40 per extra string call
    f1   llGetTime();                            344.0
    ff   llGetTime(); x2                         384.0   40 per extra float call
    ik   int then key                            408.0
    ki   key then int                            408.0   order does not matter
    iks  int, key, string                        496.0
    t4   int, key, string, float                 568.0
    iiL  integer a; integer b; llDie();          368.0   36 per int local slot
    ikL  integer a; key b; + int and key calls   504.0

Fitting `v1`/`v3` gives a method base of 264 and 32 per void call; beyond its own
per-call cost, each type's FIRST value-returning call then carries a one-time
term of int 40, string 40, float 40, key 56 -- migratable-local magnitude.

- **Not per call.**  `ii`, `kk`, `ss`, `ff` and `i4` all show a second (and a
  fourth) call of the SAME type adding only its per-call cost.  Bumping
  `cilBuiltinCallRet` would have over-corrected.
- **Not once per method.**  `i4` (four calls, ONE type) 456.0 against `t4` (four
  calls, FOUR types) 568.0.  A single shared slot predicts `t4` = `i4` - 8 = 448,
  15 resolution units out; one slot per distinct type predicts -8 + 56 + 40 + 40
  = +128 against a measured +112, within two units.
- **The temp does not share the local pool.**  Two int locals cost 72 on a
  void-call method (`iiL` - `v1`), while adding an int and a key local to a
  method that already holds int and key temps costs 96 (`ikL` - `ik`) -- dearer,
  not cheaper.  So it sums on top of the locals' migration cost.

**How it is implemented.**  `cilCostCtx.retTypes` collects the distinct
`Call.GetType()` of every value-returning call in the callable (first-seen order,
`noteReturnType`), and `cilCallableCost`'s migration block adds `localMigCost` of
each -- the same per-type table locals pay -- to `migration`.  Nothing is added
to `cilBuiltinCallRet`/`cilUserCallRet`, which are per call site.

It is deliberately NOT added to `migLocals`, i.e. not to `MigLocalBytes`, which
is the part of the frame an inlined copy re-instantiates PER COPY.  A temp is one
per distinct type per method, so a second copy in the same destination needs no
second slot.

**What it changes.**  It raises `RuntimeBytes` -- `shouldAutoInline`'s `D` --
for any method making a value-returning call, by 36-40 per distinct return type,
and leaves `CodeSize`/`InlineCodeSize` alone.  So it biases very slightly TOWARDS
inlining, which is the direction it was known to be wrong in.  Over the 341-file
corpus at `/Users/claude/src.lsl` with the files' own pragmas, ONE file's output
changes (`Magic/Backdrop/HUD Menu Exp.elsl`: `findPaletteSize`, 2 sites, now
inlined on a 3-byte predicted margin, 965 against 962).  Forcing
`-P auto-inline,merge-vars,shrink-names` on every file, 83 files gain 92 inline
decisions and NONE loses one; the predicted margins run 3 to 448, median 46.

The residual over the 51 live-SL shapes in `cilcost_spill_test.go` goes from
mean -30.7 (mean absolute 30.8) to mean +5.0 (mean absolute 9.0), and every one
of the 15 value-returning shapes the defect was characterised on improves.  Two
rows of `cilcost_calib_test.go` -- 2026-06-02 autobench absolutes with a 12%
tolerance -- move the wrong way: `n = llAbs(n)` x3, residual -15 -> +22, and
`ftos`, -17 -> +56.  Both stay well inside their bands, and the same table's
`bmul` (-47 -> +26) and `return llSubStringIndex(...)` (-33 -> +4) improve.

**Measured, and inferred.**  Every probe DISCARDED the returned value.  That the
same slot is charged when the result is consumed (`llOwnerSay((string)
llGetOwner())`) is inferred, but it is inferred from 20 further live-SL shapes
whose results ARE consumed, the whole 2026-08-06 half of the rig: charging them
uniformly moves `argCall` -35.7 -> +4.3, `nested1` -43.8 -> -3.8, `nested3`
-43.2 -> -3.2, `flat3` -37.1 -> +2.9, `uArg0Call` -33.9 -> +3.1, `listLit`
-26.9 -> +10.1 and so on for every one of them; exempting them would leave that
whole group at its old -25 to -46.  Storing the result straight into a local of
the same type does not merge the two either (`flat1`, `key k = llGetOwner();`,
would need the model 29 bytes LOWER to merge them and is 10.6 HIGH with both
charged).  That a USER function call also takes a slot is likewise inferred --
the probes used built-ins only -- on the mechanism (the value comes back into the
frame the same way) and on `autoCallerAccounting`, which has charged
`localMigCost(f.Return)` for the result temp of an inlined value-returning user
function since the 2026-08-08 N-sweep.

**That last inference is WRONG.**  It was tested on 2026-08-13 and the term is
zero for a user call; see the next section.  The rest of this section stands --
it is measured, on built-ins.

### Measured at ZERO for USER calls (2026-08-13, refuting C81's credits)

The caveat above -- "the probes used built-ins only" -- was the one part of C60
that had never been on an instrument.  It has now been, and it does not survive.

A 96-method multi-baseline probe, with an independent `autobench` cross-check:

    (I1 - V1) = 1024      (I2 - I1) = 5120      (V2 - V1) = 4096

    D = 1024 - (5120 - 4096) = 0   over 96 methods = 0.0 bytes per method

**A user-function call that returns a value carries NO per-method migratable
temp.**  Byte-exact zero; the same whether the result is discarded or consumed,
and the same for integer and for float.

Independently, on `autobench`: `f0(); f0();` = 398, `f1(); f1();` = 422, and the
MIXED `f0(); f1();` = 410 -- the exact average of the two.  A per-method term for
a second distinct return type would have put the mixed shape above the average,
and it is not above it.

The null is not the instrument failing to resolve a slot.  Positive control on
the same rig: adding `integer x` to a method costs +45, so it separates a 37-45
byte slot cleanly.

**What this refutes.**  C81 added two credits to `autoCallerAccounting` on the
reasoning that a destination stops holding the C60 temp once the `f()` calls that
supplied it are inlined away: one on the migrating branch (gated on
`!otherRets[f.Return]`), one on the `fLeaf && others == 0` branch.  Both are
REVERTED.  Their own gate is what makes the refutation exact: they fired only
when neither the destination's other calls nor `f`'s body supplied the type --
that is, only when the destination's sole source of it was the user call `f()`,
which is precisely the case measured at zero.  And inlining only ever removes
user calls.  The credits fired exactly where the term does not exist.

`autoCallerAccounting` also charged `localMigCost(f.Return)` per site since the
2026-08-08 N-sweep, but that is a DIFFERENT object and is unaffected: it pays for
the `integer _v_3;` local `autoInlineOne` declares, a real LSL variable in the
emitted text, not a CIL temp.  C81's third item -- charging it only where that
variable is actually declared -- stands, and rests on nothing measured in world.

**The forward charge, fixed in C87 (2026-08-13).**  `cilCostCtx.retTypes` now
collects the return types of BUILT-IN callees only: `callCost` gates
`noteReturnType` on `!cilCallIsUser(c)`, the shared predicate it already used to
pick the call base.  An UNRESOLVED call counts as a built-in, which is what
`callCost` has always assumed for the base and keeps the two uses in step.  The
per-call `cilUserCallRet` is untouched -- that is the value arriving on the
evaluation stack, which does happen; what does not happen is the migratable temp.

`autoCallerAccounting`'s `destRetTemps` inherited the same error twice over, and
both are corrected with it:

  * `otherRets` -- the types the destination already has a temp of -- is now
    collected from the destination's BUILT-IN calls only.  A user call among the
    others holds no temp for the copies to share.
  * the exemption for **f's own return type is GONE**.  C80 skipped it reasoning
    that the `f()` calls being inlined away were themselves supplying a temp of
    that type in the destination.  They were not: `f()` is by construction a user
    call.  `integer f()` whose body calls `llGetFreeMemory()` leaves its
    destination holding an integer temp it did not hold before, and the copies
    now pay for it.

**What it moved.**  On the 341-file corpus (`MANIFEST.tsv`, two trees, `--norc`,
each row's own mode pragmas): under the files' own pragmas NOTHING changes -- no
decision, no output byte.  Forcing `-P auto-inline`, 11 decisions turn from
inline to keep and none the other way, and emitted text falls 5078 bytes over 8
files.  Forcing `-P auto-inline,merge-vars,shrink-names`, 13 turn to keep and 4
turn to inline -- each of the 4 in a file that also lost one, i.e. a cascade, not
a cheaper charge.  All 23 changed outputs were driven through `elslsim` in world
mode (create/script/touch/chat/tick) and produced identical effect traces.

**And the live-SL table can now see it.**  The 51 shapes C60 was accepted on
contain NO value-returning user call -- the rig's only user helpers, `g_0`/`g_1`,
are void -- so the residual over them is byte-for-byte UNCHANGED by this fix
(mean +4.97, mean absolute 9.01, before and after).  That table could not have
caught the error and cannot vouch for the correction.  Six rows measured on the
same instrument were added to close the gap (`sl_bench/bench-slot-*`, 100 copies,
5.12 bytes/copy resolution, baselined against the same script with the copies
removed so the helpers cancel):

    ret_bv  llDie();                332.8      ret_bi  llGetFreeMemory();  384.0
    ret_uv  u_void(1);              353.3      ret_ui  u_int(1);           368.6
    ret_uf  u_float(1);             368.6      ret_vL  integer a; u_void(1);  399.4

    built-in, void -> int-returning   +51.2   (the return, ~10, AND a temp, ~40)
    USER,     void -> int-returning   +15.4   (the return, ~13, and nothing else)
    USER,     void -> float           +15.4   identical to the byte
    positive control, one int local   +46.1   the rig resolves a slot cleanly

Against those six the old model read `ret_ui` **+36.4** and `ret_uf` **+39.4**
high -- one temp slot each, to within two bytes -- and every other row to within
6.4.  The corrected model reads -0.6 on both.  Over all 57 shapes the residual
goes from mean +5.65 / |9.62| to +4.30 / |8.31|.

### The temp is FLAT: the same slot whatever the type (C88, 2026-08-13)

C60 priced the return temp with `localMigCost(t)` -- the table locals pay -- on
the reasonable assumption that a temp is a local.  It is not priced like one.

Measured live 2026-08-13 (`sl_bench/bench-mix-*`, `bench-mix2-*`, `bench-mix4-*`;
the C87 rig unchanged -- 100 uncalled copies of `f00`, baselined against the same
script with the copies removed, 5.12 bytes per copy).  One call of each of four
differently-typed 0-argument built-ins, and two calls of each:

    one call   llGetFreeMemory 42788   llGetOwner 42788   llGetObjectName 42788   llGetTime 42788
    two calls                  46372              46372                  46372              46372

Byte-identical, four return types, two call counts.  A LOCAL does vary by type on
the same rig in the same round -- one `integer` local reads 42276 (+40.96 per
copy over `llDie();`) and one `key` local 43300 (+51.20) -- so the null is not
the instrument.  Hence `cilRetTempCost = 36`, used by `cilCallableCost`'s
migration block and by `autoCallerAccounting`'s `destRetTemps`.

**The coefficients the round also fixes**, per copy over the 4388 baseline:

    llDie();          x1/x2/x3   337.92 / 363.52 / 394.24   -> void call 28.2, method base 308.9
    llGetFreeMemory() x1..x5     384.00 / 419.84 / 460.80 / 496.64 / 537.60
                                 -> value call 38.4, i.e. 10.2 over a void one
                                    (cilBuiltinCallRet = 10, to the byte)
                                 -> and the FIRST one carries 35.8 beyond that: the temp

**C60's per-type spread was resolution.**  Its `k1` 392 against `i1`/`s1`/`f1`
384 was one 8-byte quantum on a 64-copy rig; at 5.12 all four read 384.00.  Its
`cb_key = 32` (from `kk` - `k1`) was the same quantum, and at 5.12 every type's
second call adds 35.84.

**The temp count is the number of distinct types and nothing else.**  Two
DIFFERENT int-returning built-ins (`llGetFreeMemory` + `llGetUsedMemory`) read
46372, exactly two calls of one -- C60 already said this and it replicates
byte-exactly.  And two types cost the same at 2, 3, 4 and 5 calls: 48932 /
52516 / 56100 / 60196, flat once the extra calls are taken off.

**There is no call-CLASS mix term, and the "+20.5" that was filed as one is a
misattribution.**  C87 and C88 both record that a user-int call beside a
built-in-int call -- the same return type -- costs +20.5, "which no
per-return-type rule can produce".  No measurement of that shape exists anywhere
in the tree; the number is the measured cost of a second distinct BUILT-IN return
type (`llGetFreeMemory(); llGetObjectName();` minus `llGetFreeMemory();` x2 =
20.48), attached to the wrong shape.  Measured directly, the two classes are
additive to within one resolution unit at three different splits:

    llGetFreeMemory(); u_int(1);                     450.56   predicted 446.50
    llGetFreeMemory(); llGetFreeMemory(); u_int(1);  486.40   predicted 484.90
    llGetFreeMemory(); u_int(1); u_int(1);           512.00   predicted 509.99

from the single-class coefficients above plus a user value call at 63.5
(`u_int(1);` x1..x4 = 368.64 / 430.08 / 496.64 / 558.08, against `u_void(1);`
x1..x3 = 358.40 / 409.60 / 460.80, so 51.2 per user void call and 12.3 to bring a
value back -- `cilUserCallRet` = 13).  User calls also show no per-type term of
any kind: `u_int(1); u_key(1);` and `u_key(1); u_key(1);` both read 430.08,
exactly `u_int(1);` twice.

**What is still wrong, and is NOT modelled.**  The k-th migratable slot is not a
constant.  Measured increments, each a difference of two readings in one round:

    return temps  1st ~36   2nd  20.5   3rd  51.2-56.3   4th  35.3
    plain locals  1st 40.96 2nd  25.6   3rd  51.2        4th  35.8

A constant per-slot cost is ruled out: fitting the 1st, 3rd and 4th int locals
needs 37.6-39.7 bytes per slot and the 2nd admits at most 35.8, and the intervals
are disjoint even after chunk quantisation.  So "one slot per distinct type" is
right in aggregate -- 36 per type reproduces n=1, n=3 (532.48 measured against
532.11) and n=4 (608.71 against 606.51) -- and misses n=2 by 12-17 bytes, which
is what leaves `ik`/`ki` reading +12 high after this fix.

It is deliberately left alone.  The same dip, at the same place and the same
size, appears in PLAIN LOCALS, which this term has nothing to do with, so it is a
property of the migration frame and not of the return-temp law; a `-16 when
exactly two` special case would fit one point, contradict nothing, explain
nothing, and would have to be levied on `localMigCost` as well to be coherent.
It needs its own round: locals by type at counts 1-6, with the temps held at zero.

**What it moved.**  Over the 341-file corpus (`MANIFEST.tsv`, two trees, each
row's own mode pragmas, `--norc`, `-P show-inlines`): under the files' own
pragmas NOTHING changes -- no decision, no emitted byte.  Forcing
`-P auto-inline`, 3 decisions turn from inline to keep and none the other way,
and emitted text falls 1697 bytes over 3 files.  Forcing
`-P auto-inline,merge-vars,shrink-names`, 7 turn to keep and none the other way,
3558 bytes over 7 files.  (The direction is not guaranteed a priori -- the change
lowers `D` for a method calling a key/float/vector-returning built-in AND lowers
`destRetTemps` -- but every move on this corpus is one way.)  All 10 changed
outputs were driven through `elslsim` world mode (create/script/touch/say/
region-say/tick) and produced identical traces; one, `Puzzle Test V6.elsl`,
differs in a channel number derived from `llFrand`, which differs between two
runs of the SAME binary.

Over the live-SL table the residual goes from mean +4.30 / |8.31| to +2.70 /
|7.49| on C87's 57 shapes, and from +4.70 / |8.08| to +3.01 / |7.27| on the 71
shapes this round leaves behind.

### The slots are ONE POOL, and a frame holding exactly two costs 16 less (C89, 2026-08-14)

C88 left the k-th slot unmodelled: 1st ~36, 2nd 20.5, 3rd ~51, 4th ~35, with the
same dip in plain LOCALS, so a migration-frame property rather than a
return-temp law.  Those figures were differences of chunk-quantised readings at
5.1 bytes per copy of resolution, which is not enough to tell one law from
another when the effect is 16.

**The instrument.**  A vernier on the quantiser (`sl_bench/kthv.py`, which
also re-derives every figure below from the saved log `sl_bench/kth-readings.txt`
and can re-measure any of its three rounds in world).  A script holding N
uncalled copies of `f00`
uses exactly `C + N*L`; hold N FIXED and replace m of the A copies with B copies,
and the reading is a monotone staircase in m whose STEP SPACING is `512/d`, where
d is the per-copy difference.  The spacing measures d without depending on C, on
N, on what A costs, or on where the chunk boundaries fall.  With the step
positions found by bisection and j crossings between them,

    512*j/(span+1)  <  d  <  512*j/(span-1)

which over a ~100-copy span is a bound under a byte wide.  All but four of the
figures below admit exactly ONE integer, and a per-copy cost is a whole number of
bytes.

Anchored on the SECOND step, not the first.  Where B calls a built-in A does not,
the first copy of B also pays a ONE-TIME script-level cost for it, so the crossing
straddling m=0 -> m=1 is off the affine part of the line.  This is not
hypothetical: first-anchored, the k=2 return temp read 23.0-23.5 at 100 copies
against 21.9-22.3 at 125, and the two rigs disagreed.  Re-anchored, both read 22.
The three LOCALS repeats -- whose A and B call the same built-in -- reproduced to
the byte either way.

**The marginal cost of the k-th slot**, live Second Life 2026-08-14, region Haut
Quai:

    k                1    2    3    4     5    6     7      8      9   10
    integer local   41   25   53   37    37   41    37    37/38  36/37  41
    key local       54   30   66   46  50/51  46  50/51  45/46
    string local    45   29   57
    float local     49   33   61
    return temp     41   22   49   33    38  41/42  38

**Every series is a flat per-type rate plus the method body's 4-byte padding,
except that k=2 is 16 low.**  A declaration adds an odd number of code bytes --
one per `integer`, two per `key` -- and `bodySize` rounds to 4, so the bump falls
every 4th slot for integers and every 2nd for keys.  Exactly, for the running
total over a 0-slot frame:

    integer   cum(k) = 37k + 4 + 4*ceil((k-1)/4)      k = 1 and 3..10, ten counts
    key       cum(k) = 48k + 4 + 2*(k odd)            k = 1 and 3..8

reproduce every count to the BYTE, and k=2 lands 16 below both.  Nothing periodic
is hiding at k=7..10: the integer series was carried to ten counts precisely
because "a dip at exactly two" is only worth believing if the line continues.

**It is ONE POOL of slots, not three.**  This is what makes it a property of the
frame and not of any carrier, and it is the half C89 was filed to settle:

    integer a1;  costs  41  in an empty frame
                        21  beside a built-in return temp
                        53  beside a return temp AND a local
                        25  in a method that has a PARAMETER
                        21  after a key local
    a return temp costs  41  in an empty frame
                        29  beside one local        (of which 8 is the call)
                        57  beside two locals       (ditto)

The mixed-type pair also says the frame is a plain sum otherwise, and
order-independent: `key` then `integer` and `integer` then `key` both total 75
over `llDie();`, and both read 40740 at 90 copies.

**A CONSUMED return value takes ONE slot.**  C60 charged one and recorded that it
was inferred, never measured.  Measured now, by asking what the NEXT slot costs:
adding `integer z;` to `llOwnerSay((string)llGetOwner());` costs 25, the
second-slot price, so that frame held one slot and not two; adding it to
`key k; llOwnerSay((string)llGetOwner());` costs 53, the third-slot price, so
that one held two.  The same 53 for `key k = llGetOwner(); llOwnerSay((string)k);`,
and 21 for the discarded control.  C60's inference stands.

**How it is implemented.**  `twoSlotDiscount(n)` returns `cilTwoSlotDiscount`
(16) when n is 2.  `cilCallableCost` subtracts it from `migration` using
`CILCost.Slots`, the count of locals + parameters + distinct built-in return
types.  `autoCallerAccounting` levies it on the DESTINATION as well, because a
whole-method term charged only in the callee's own frame is the C80/C87 mistake,
and it does so on both of its branches:

  * where the destination keeps migrating, `slotCharge` takes the DELTA of the
    discount across the destination's slot count before and after the copies
    land -- a charge when inlining carries it off two slots, a credit when it
    carries it on to two.  `siteSlotCount` mirrors `siteSlots` in slots rather
    than bytes, and the two have to stay in step.
  * where the destination stops migrating altogether (`fLeaf && others == 0`),
    the credit for the frame it stops saving is reduced by the discount that
    frame was getting.  A destination of one parameter and one local is exactly
    two slots, so this is not a corner: it fires on `TestAutoDemigrationCredit`'s
    own shape, the one validated in world on 2026-08-08.

**What it moved.**  Over the 341-file corpus (`MANIFEST.tsv`, two trees, each
row's own mode pragmas, `--norc`, `-P show-inlines`): under the files' own
pragmas NOTHING changes -- no decision, no emitted byte (12 files differ only in
a `$timestamp` substitution, which differs between two runs of the same binary).
Forcing `-P auto-inline`, 3 files change decisions: `SetChain` turns from inline
to keep, `readConfig` and `addBackdrop` turn from keep to inline, `Add.NewChan`
turns to keep in the file that gains `addBackdrop`.  Emitted text RISES 1177
bytes over those 3 files; forcing `-P auto-inline,merge-vars,shrink-names` gives
the same 3 decision changes and 1061 bytes.  All 6 changed outputs were driven
through `elslsim` world mode -- create, notecard, an observer script echoing
`link_message` and chat, touch, say, region-say, tick, then `save` -- and produced
identical chat traces AND identical saved world state, linkset data included.

**The residual.**  Over the 71 shapes C88 left behind, mean +3.01 / |7.27| ->
**-1.94 / |6.74|**.  Over the 82 the round leaves (11 new absolute rows),
+2.44 / |7.16| -> **-2.83 / |6.97|**.  Note the SIGN: the model used to
over-state `RuntimeBytes` and now under-states it slightly, so the residual bias
on `shouldAutoInline` has flipped from very slightly towards inlining to very
slightly against it.

**Two things this round measured and deliberately did NOT fix**, both smaller
than the term it did fix and neither able to produce a 16:

  * the model gets the 4-byte sawtooth's PHASE wrong about as often as right, so
    an individual slot can be 4 out either way while any run of four is right.
  * the per-type rates are a little off on the same instrument: a key slot is
    about 2 dear and a float slot about 3 cheap, measured against the model's own
    step.  Re-fitting `localMigCost` is a different measurement with a wider blast
    radius -- it feeds `MigLocalBytes` and the whole inline accounting -- and the
    increments cannot separate the migration slot from the declaration's code.

> **The second bullet has its SIGNS BACKWARD**, corrected by C90 below.  Against
> the model's own step a key slot is about 2 CHEAP (the model under-states it)
> and a float slot about 3 DEAR.  The key half is what C90 turned out to be.

**And one it could not explain.**  `argCall`/`argVar`/`flat1`/`flat3`/`uArg0Flat`/
`uArg1Flat` -- a key local beside a CONSUMED key temp, from the 2026-08-06 half of
the rig -- now read 10 to 18 LOW where they used to read within 7.  Their slot
count is right (measured above, c1/c2), the discount belongs on them, and the
2026-08-06 absolute is independently confirmed by this round's own reading of the
same shape (456.2 against 455.7).  So the model has a separate ~16-byte
under-charge on that family which was cancelling against the missing discount.
It is not the two-slot term, it is not the rates above, and it wants its own
round.

> **The family is not what that paragraph says**, and two of its six members are
> not in it at all.  C90 below.

### A key is not a string, and a key slot costs 46 (C90, 2026-08-14)

C90 was filed on six shapes reading 10 to 18 low, described as "a key local
beside a CONSUMED key temp".  Neither half of that description survived
measurement.

**Two of the six were a RIG ARTIFACT, not a model error.**  `uArg0Flat` and
`uArg1Flat` -- with `uArg0Call`, `uArg1Call` and `uPlain` -- are the only
2026-08-06 rows whose scripts declared the `g_0`/`g_1` helpers, and that round
subtracted a bare empty-driver baseline of 3364 instead of the same script with
the copies removed, so ~900 bytes of helper were spread over 100 copies and every
one of those five read about 10 high.  `sl_bench/results.md` already flagged this
("consequently sit a few bytes high"); nobody had gone back and re-read them.
Re-run on the C87/C88/C89 rig, whose baseline carries the identical preamble:

    shape        2026-08-06   2026-08-14   model
    uPlain           368.6       358.40      356
    uArg0Call        465.9       455.68      468
    uArg0Flat        471.0       460.80      453
    uArg1Call        522.2       512.00      512
    uArg1Flat        471.0       465.92      461

`g_0(0);` now lands byte-identical to `u_void(1);` (C87's `ret_uv`, 358.40 on
this rig), which is the same shape and was measured on a clean baseline a week
earlier -- the two had differed by 15.3 for no reason anyone had checked.  The
2026-08-06 rows WITHOUT helpers need no correction at all: `argCall`, `argVar`,
`flat1`, `flat3`, `arg2Call`, `arg2Flat`, `nested1`, `void1` and `key1` all
reproduced within 0.05 on the fresh rig, eight days later.

**The other four are real, and the common factor is the KEY TYPE.**  Not the
consumed return value: `key k = llGetOwner(); llDie();` -- the shape that fits
C90's description most exactly -- was already right to 0.8, while `key k;
llDie();` and `key k; llOwnerSay((string)k);`, which consume no return value at
all, read 9.1 and 14.2 low.  Nor the receiving: an integer local reading a
built-in's return (`integer x = llGetFreeMemory(); ...`) is right, and so is one
reading a literal or a USER call's return.  Every low shape has a key local, and
nothing else does.

There are two separate key errors, and they had been partly cancelling:

**A key migratable slot costs 46, not 40, and a `key k;` declaration is 2 code
bytes, not 6.**  C89's own key series is the derivation, read one level deeper:
`cum(k) = 48k + 4 + 2*(k odd)` has a padding bump every SECOND declaration, and
the body pads to 4, so a key declaration emits 2 code bytes -- `ldnull`, not the
5-byte `ldstr ""` the model assumed -- leaving 46 for the slot.  The model's 40
plus 6 summed to the right 46 per key ON AVERAGE, which is why C89 saw only ~2
per slot, but it put the bump in the wrong place, and in the phase a one- or
two-key method lands in the two errors stop cancelling and the model comes out a
full 6 low.  Measured on the vernier, both in the family's own frames:

    the FIRST key slot                          model 48   live 54
    a key local beside a consumed key temp      model 28   live 34

With both halves right the model reproduces C89's eight-count key series with a
cumulative 388 against a measured 388, and six of the eight marginals to the byte
(the two that miss are a +/-4 sawtooth pair and they cancel).

**A key is NOT a string at runtime, and `(string)key` is not free.**  The model
charged 0 for it -- and 5 for `(string)` on something already a string, which is
the arm that really is free.  Measured on the vernier, one more `llOwnerSay(X);`
in a method that already makes that call, so the call site cancels and only the
conversion is left:

    llOwnerSay(s);          string local          28
    llOwnerSay((string)s);  ... cast anyway       28    identical at every m
    llOwnerSay((string)k);  key local             36
    llOwnerSay(k);          ... cast omitted      36    identical at every m
    llOwnerSay((string)x);  integer local         36
    llOwnerSay((string)f);  float local           36

Two of those pairs read byte-identical at all six sampled copy counts, which is
what says SL emits the SAME code for the written and the implicit conversion.  So
the 8 belongs to the key -> string conversion and not to the syntax, and a key
converts exactly like an integer or a float.  `typecastCost`'s free arm moves
from `LLKEY` to `STRING`.

**Still not modelled, and it is the same 4 the sawtooth is worth.**  The implicit
form carries no `Typecast` node, so `llOwnerSay(k)` is still charged 0 for its
conversion where `llOwnerSay((string)k)` is now charged 5.  Both are 36 in world.
Charging an argument for a conversion its parameter type forces is a change to
`callCost`, not to this table, and it wants the built-in signature types; it is
not attempted here.

**What it moved.**  Over the 341-file corpus (`MANIFEST.tsv`, two trees, each
row's own compile root, `--norc`, `-P show-inlines`): under the files' own
pragmas NOTHING changes -- no decision, no emitted byte.  (45 files differ in the
`//:` cost annotations `show-inlines` prints, which is the model reporting its new
numbers; 12 differ in emitted text, and the same 12 differ between two runs of
the SAME binary.)  Forcing `-P auto-inline`, ONE decision changes: `SetChain` in
`AVsitter2/Plugins/AVcontrol_LockMeister/[AV]LockMeister.lsl` turns from keep to
inline at both its call sites -- the same decision C89 turned the other way --
and emitted text RISES 299 bytes in that one file.  Forcing
`-P auto-inline,merge-vars,shrink-names` gives the same one decision and 285
bytes.  The changed output was driven through `elslsim` world mode on a scenario
that actually reaches `SetChain` (a driver script raising `link_message` 90045, a
second object chatting the LMV2 reply on 4294958408, then the 90065 teardown);
the chat traces are identical up to thread interleaving -- which two runs of the
UNCHANGED script also permute -- and the saved world state is identical once the
wall-clock timestamps are masked.

**The residual.**  With the measurements exactly as C89 left them, so that only
the model moves: over C88's 71 shapes -1.94 / |6.74| -> **-0.93 / |6.07|**, and
over C89's 82, -2.83 / |6.97| -> **-1.63 / |6.08|**.  With the five corrected
rows and the twelve new ones in as well, old model against new over the same
table:

    71 shapes    -1.30 / |6.38|   ->   -0.28 / |5.71|
    82 shapes    -2.27 / |6.66|   ->   -1.07 / |5.77|
    94 shapes    -2.87 / |6.72|   ->   -1.49 / |5.83|

Every cut improves in both mean and mean absolute.  The sign is still negative,
so the model still under-states `RuntimeBytes` slightly and `shouldAutoInline`
still leans very slightly against inlining; on the 71-shape cut the bias is now
under a third of a byte.

### The moved calls take their temps with them (C80, 2026-08-12)

C60 charges the temps to the method whose body makes the calls.  Inlining moves
those calls into a different method, so the destination is the one that has to
hold them -- and `autoCallerAccounting`'s `slotCharge`, which prices every other
slot an inlined copy adds to its destination, did not know about them.  The error
always pointed one way: inlining looked cheaper than it is.

No new measurement was needed.  The coefficient is the per-type local-migration
rate C60 already measured; C80 is only about levying it in the right frame.
`CILCost.RetTypes` now exports the distinct return types the C60 walk already
collects, and `autoCallerAccounting` charges, **once per destination**:

    sum of localMigCost(t) for t in RetTypes(f)
        where the destination makes no call of its own returning t
        and t is not f's own return type

> **Superseded in part by C87 (2026-08-13).**  `RetTypes` is now built-in
> callees only, the destination's own calls are counted the same way, and the
> SECOND exemption below -- f's own return type -- is GONE.  It rested on the
> `f()` call supplying a temp of that type in the destination, and a user call
> supplies none.  The first exemption stands as written, read as "already calls
> a BUILT-IN returning t".

Both exemptions were the same test -- is the temp there anyway? -- applied to the
two ways it can be:

  * *the destination already calls something returning `t`.*  It holds that temp
    in both worlds, so inlining adds nothing.  The per-destination walk that
    already counts call sites now also collects the return types of the calls
    that are NOT to `f`, which is the whole structural change the gap needed:
    `autoCallerAccounting` was callee-shaped, and this term is a fact about each
    destination.

  * *`t` is `f`'s own return type.*  The `f()` calls this inlining removes were
    themselves supplying a temp of that type in the destination.  A method that
    calls `integer f()` whose body calls `llGetFreeMemory()` holds one integer
    temp before and one after.

Charged once per destination, not once per copy, because the temp is per method:
two copies of the same body in one destination share it.  That is the same
distinction that kept the C60 term out of `MigLocalBytes` -- and note that
`MigLocalBytes` needs no C80 treatment for the same reason it needed none for
C60: it never held the temps.  The per-copy charge in `shouldAutoInline` is the
callee's real locals and parameters (`buildSlotMap`), which genuinely
re-instantiate in every copy.

The `localMigCost(f.Return)` that `slotCharge` has charged per site since the
2026-08-08 N-sweep is a DIFFERENT object and is unaffected: it is the
`__result` variable `autoInlineOne` declares in the destination's own scope
(`integer _v_3;`), a real LSL local, one per expansion.  Conflating it with the
C60 temp would double-charge.

**Direction.**  `destRetTemps` is a sum of non-negative costs added to
`slotCharge`, and `credit` is untouched, so on a fixed tree no decision can flip
keep -> inline: the break-even `n*(C-I) + slotCharge < D + credit` only gets
stricter.  (That reasoning is about ADDING the term.  C87 narrows both sides at
once -- it lowers `D` for a method that calls a user function AND raises
`destRetTemps` by removing an exemption, while shrinking `RetTypes` itself -- so
no monotonicity is claimed for that change, and the corpus is what settles its
direction.)  Over the 341 standalone corpus files (`MANIFEST.tsv`, each compiled in
the tree and with the pragmas its mode column names, `-P show-inlines`):

  * under the files' own pragmas, ONE decision changes, from inline to keep --
    `Magic/Backdrop/HUD Menu Exp.elsl`'s `findPaletteSize`, which is exactly the
    one decision C60 turned the other way on a predicted 3-byte margin.  It is
    also the only file whose compiled output changes (11 other files differ
    between two runs of the SAME binary; they embed `__DATE__`).
  * forcing `-P auto-inline`, 51 decisions in 49 files turn from inline to keep.
    Ten decisions in 9 files turn the other way, and every one of those 9 files
    also loses one: a body that now stays a function changes what the next pass
    sees, which is a cascade, not a cheaper charge -- the monotonicity above
    rules the latter out.

**Still not modelled, and it points the other way.**  Three destination-side
effects of the same term remained unaccounted, all of them making inlining look
DEARER than it is, so they did not cancel the fix and none of them could turn a
keep into an inline.  C81 took all three; one of them survived.  See below.

### C81 (2026-08-13): one of the three was real

Two of the three were credits for the C60 return temp, and both were **tried and
REVERTED**: they credited `localMigCost(f.Return)` back to a destination on the
reasoning that it stops holding the temp its `f()` calls supplied -- once on the
migrating branch (gated on `!otherRets[f.Return]`) and once on the
`fLeaf && others == 0` branch, where `MigLocalBytes` had never covered the temps.
The reasoning was sound given C60 as written; C60 as written was wrong about user
calls.  The measurement, the numbers and why the credits' own gate made the
refutation exact are in "Measured at ZERO for USER calls" above.  They are gone
from `autoCallerAccounting` and the two tests that pinned them
(`TestAutoInlineStopsHoldingReturnTemp`,
`TestCILReturnTempGoesWithTheLastCallOfItsType`) are gone with them.

Worth recording as a method note: both credits were shipped for review with the
verdict "only `llGetUsedMemory` in world can confirm this", the local test
asserting nothing more than agreement with `cilCallableCost`.  The probe was run
and it said zero.  Agreement with a cost function is not evidence about the
world, and labelling it as such is what let the probe happen instead of the term
quietly compounding.

The third item is not about C60 temps at all, and it stands.  The per-site
`__result` charge -- the
`localMigCost(f.Return)` `slotCharge` has levied at every site since the
2026-08-08 N-sweep -- pays for the `integer _v_3;` local `autoInlineOne`
declares in the destination's own scope.  `autoInlineOne` has two strategies,
and only the general one declares it: for a body that is exactly one
`return expr;`, with no argument temp to prepend, it substitutes the return
expression where the call stood and declares nothing.  Charging that site was
charging for a variable the compiler never emits, which is not an approximation
-- `TestAutoInlineNoResultVarEmitted` reads the emitted text and there is no
`_v_N` in it.

C80 left it because predicting the strategy couples the accounting to
`autoInlineOne`'s guards.  The coupling is real, and the measurement says it
pays: with `-P auto-inline` forced over the 341-file corpus, 305 of the 1035
value-returning inline expansions take the substitution path.  `siteSimple`
mirrors those guards, and mirrors them ASYMMETRICALLY -- it tests all of
`autoInlineOne`'s `needsTemp` conditions, including the float-narrowing and
field-base ones that `siteSlots` still leaves uncharged, because predicting
"general" wrongly only keeps the old conservative charge while predicting
"simple" wrongly would drop a slot that really exists.

**Direction, and what it moved.**  The change only reduces `slotCharge`, so on a
fixed tree no decision can flip inline -> keep.  Over the 341 compiling corpus
entries (`MANIFEST.tsv`, `--norc`, each with the pragmas its mode column names),
measured with the two reverted credits OUT:

  * under the files' own pragmas, NO decision changes and no compiled output
    changes.  Only two corpus files carry `#pragma auto-inline` at all, both
    `Magic/Backdrop/HUD Menu Exp*.elsl`, and `findPaletteSize` -- the decision
    C60 and C80 each moved -- stays kept, on a margin of -33 this term does not
    touch (its body is not a one-liner).
  * forcing `-P auto-inline`, 4 decisions turn from keep to inline and NONE turns
    the other way.  All four are `v2s` -- `return "v" + (string)(v / 1000) + "."
    + (string)(v % 1000);` -- in the four near-identical `Upgrade Script` files,
    exactly the one-statement shape this term is about, going -210 -> +106.
    Forcing `-P auto-inline,merge-vars,shrink-names` moves the same 4.
  * emitted TEXT grows in those 4 files by 322 bytes each (302 under
    merge-vars/shrink-names), which is what trading a definition for N copies of
    a body does and is not the quantity this model predicts.

For the record, the two reverted credits moved 5 further decisions on the same
corpus -- `Clamp_1` in `Magic Lightboard.elsl` (-3 -> +37 on the migrating-branch
credit alone) and `sha2int` in the four `Upgrade Script` files (-567 -> +285 on
74 bytes of credit).  All five are back to keep.

**What is verifiable here.**  Whether `autoInlineOne` declares a `_v_N` is a fact
about elslc's own output, so this term needs no in-world measurement at all:
`TestAutoInlineNoResultVarEmitted` compiles both shapes and reads the emitted
text.  That is the whole difference between this item and the two beside it,
which rested on a heap-model inference and did not survive the instrument.

## Marginal vs absolute: what RuntimeBytes deliberately does NOT include

RuntimeBytes is calibrated against autobench **copy** mode, which measures the
*marginal* cost of one more copy of a function, `(mem_N - mem_0) / N`.  That is
the right quantity for both jobs this model serves: the auto-inline break-even (a
delta) and `#pragma show-savings` (pre/post deltas).

Copy mode amortizes away anything the runtime allocates **once per script**, so
those costs are intentionally absent here:

- **Per-distinct-built-in import (~20 bytes, one-time).**  autobench *padding*
  mode (`-1`, absolute) charges ~20 bytes the first time a script calls a given
  built-in (the import-table entry).  It is paid once regardless of how many
  call sites use that built-in, and it is invariant under optimization (inlining
  or removing a caller does not drop the built-in from the script), so it cancels
  in every show-savings delta and never changes an inline decision.  Modeling it
  would only inflate absolute totals, so RuntimeBytes omits it on purpose.  (The
  per-call-site dispatch cost -- 31/48 in CodeSize -- and the per-migrating-method
  base -- 269 -- are *different* things: those are marginal, paid by every call
  site / every migrating method, and ARE modeled.)
- **`.ctor` preamble, dispatch tables, PE assembly header** -- one-time, omitted
  (see the `ScriptCILCost` doc comment).  The globals `.ctor` + table is the one
  one-time cost that IS modeled (`cilGlobalSectionBase` = 500), because it
  appears/disappears with the presence of any global.

Bottom line: absolute totals from this model read below an `autobench -1`
measurement by these one-time amounts, but **deltas are accurate**, which is what
the model is for.  Validate cost-rule changes against copy mode, not padding mode.

## The user-string heap: a per-SCRIPT term (C61)

`exprCost` charges a string literal 5 bytes, for the `ldstr` -- and that really is
all a literal costs *in the method body*.  The characters live once per assembly
in the PE user-string heap (`#US`), as a blob of a compressed-integer length
prefix, the UTF-16 code units, and one terminal byte (ECMA-335 II.24.2.4):

```
literal storage = prefix(2*units+1) + 2*units + 1   == 2*units + 2 for units <= 63
```

`ScriptCILCost.UserStrings` (`cilStringHeap` in `cilcost.go`) charges that once
for each DISTINCT literal in the script, and `#pragma show-savings` prints it as
a `Strings:` line.  Identical literals **intern** to one blob, which is what
makes the term script-wide.

**Where the coefficient comes from.**  Two differential measurements, each
holding the whole probe constant and varying only whether the literal is the
same in every autobench copy (interned, marginal cost 0) or distinct per copy
(`LOCAL/autobench-survey`, share-literal series, copy mode, padding 389):

| probe | shared | distinct | difference | `2*units+2` |
|-------|-------:|---------:|-----------:|------------:|
| `string sCNT="AAAA";`    |  48 | 58  | 10 | 10 |
| `string sCNT="A"x32;`    | 104 | 170 | 66 | 66 |

Residual 0 at both.  S17 re-measured the 4-character case live in a different
shape (`f_CNT(){string x; x="skkk";}` 49 vs `x="sCNT";` 59) and again got 10.
The slope of 2 bytes per code unit is pinned over 4..32 units; `2*units+1` would
be one byte low at both lengths and `2*units` two bytes low.  (C61 filed the
term as `2*len+1`, from S10's *model residual* of 59-vs-50 on a shape the model
already read one byte high; the shared-vs-distinct differential is the cleaner
estimator and says `2*len+2`, which is also exactly what the file format
predicts.)

Not measured, taken from the storage format: the 2- and 4-byte length prefixes
(no probe used a literal longer than 32 characters); the empty string costing
nothing (`#US` always opens with an empty blob at offset 0 that every
`ldstr ""` points at); and the unit being the UTF-16 **code unit**, so a non-BMP
rune is a surrogate pair and costs 4 -- every probe was ASCII, where code units
and characters agree.

**Distinctness is by DECODED value.**  The interning key is what the emitted
assembly holds, not the source spelling: `"\t"` and four spaces are the same
four characters to SL (a tab in a literal is four spaces, C56), `"\n"` is one
character and not two, and two spellings that decode alike share one blob.
Decoding is also what makes the length right -- escaped source text is longer
than the string it denotes.

**Why it is not in `CILFunctionCost`** -- see the matching entry in
`OptimizerSafety.md`: charging per occurrence would invent a per-copy cost that
interning does not levy and would bias `shouldAutoInline` against string-heavy
helpers.  Confirmed empirically: adding the term changed the compiled output of
**0 of 440** corpus scripts (`/Users/claude/src.lsl`), i.e. no inline decision
moved; under `show-savings` all 378 that produce costs differ only in the
`Strings:` and `Total:` lines.

## Validation procedure

Whenever you change a cost rule in `cilcost.go`, validate both halves before
trusting it:

1. **CodeSize via lslcomp.**  In `~/lsl/lslcomp/`, drop a
   `probe_scratch_test.go` that calls `Compile(src, "test")` then `CILSizes`.
   Each user function `f` shows up as `gf` in the CIL output.  This is the
   authoritative byte-exact ground truth.
2. **Estimator value.**  In `script/`, parse the same source with pragma
   `no-optimize` and call `CILFunctionCost`.  Compare to the lslcomp number.
3. **RuntimeBytes via autobench** (skill `autobench`, binary `~/bin/autobench`).
   `autobench --code "f_CNT(){...}"` returns per-copy memory with a printed
   `±M` margin.  Requires the SL environment live; never two in parallel.
4. Delete the scratch tests before committing.

`sl_bench/results.md` Round 18 records the validated RuntimeBytes numbers.

## Non-obvious traps (lessons from real bugs)

These are the things that bit the calibration round.  Future debugging will
land here too.

- **Built-ins and user functions both resolve to `*Function` via
  `Source.Node`.**  The discriminator is `Body == nil` (built-ins are
  signatures only).  `c.yy.Lookup` is NOT useful here -- it returns non-nil
  for both.  Mis-classifying built-ins as user instance methods adds a
  spurious `ldarg.0` (+1 byte) on every built-in call.
- **The "first 4 cheap, 5th +1 byte" slot boundary is locals-only.**  Linden
  emits a 2-byte `ldarg.s N` for *every* parameter, never the 1-byte
  `ldarg.0..3` short forms.  Parameter access is flat regardless of
  position.  Locals do use `ldloc.0..3` (1 byte) up to slot 3 and `ldloc.s`
  (2 bytes) from slot 4 -- `loadBySlot` / `storeBySlot` handle that.
- **Parameters incur per-type migration the same as locals** when HasCalls,
  in addition to the flat 6-byte PE Param row that applies even without
  calls.  Both contributions are real and orthogonal.
- **The trailing `ret` is appended only when control can fall off the end.**
  A literal last-statement `Return` is not the only terminator; an
  `if`/`else` where both arms terminate also prevents the trailing ret.
  Use the `stmtTerminates` recursion (handles `*If` with else, `*Block`'s
  last statement, `*AStatement` wrapping), not a flat last-statement check.
- **`exprCost` returns the value-on-stack cost.**  The statement-discard
  `pop` lives in exactly one place: `exprStmtCost` (called by
  `stmtCost`'s `AStatement` expression case, by `For` init/post, and by
  `ExprList` per element).  Store helpers (`assignStoreCost`,
  `incDecCost`) must not bake the pop in -- doing so double-counts when
  used as a statement, or under-counts when used as a sub-expression.
- **`AStatement` can wrap a nested `Statement`** (most commonly a `Block`
  used as an `if`/`while`/`for` body), not just a `VariableDecl` or
  `Expression`.  Missing the Statement-recursion case causes the
  conservative 5-byte fallback to swallow entire loop bodies.
- **String / list / vector / rotation `+` and `+=` compile to a runtime call
  (~5 bytes), not the 1-byte `add` opcode.**  The vector dot/cross products
  also take vector operands even when the result is float, so key the
  operator cost on operand type, not result type.  See `arithOpCost`.
- **Shift (`<<` / `>>`) costs 5 bytes**, not 1 -- the LSL compiler masks
  the shift count before the shift opcode.
- **`&&` op overhead = 10, `||` op overhead = 7** (short-circuit branches +
  0/1 materialisation).  They are NOT equal; calibrate separately.
- **List literal per-element overhead is 10 for value types
  (int/float/vector/rotation) and 5 for already-boxed reference types
  (string/key/list)**, on top of `exprCost(elem)`.
- **Linden does no dead-code elimination.**  Statements after a `return`
  are still emitted, `if(0) {body}` still emits the body.  Do not assume
  reachability optimisations when reasoning about emitted bytes.

## Gaps still on trust (not validated in the 2026-05 round)

- `do`-`while` body internals (the loop back-edge costs `cilLoopBack`=30 /
  `cilDoBack`=37, trimmed 1 byte from the 2026-06-02 autobench on 2026-08-25
  against 40 empty loops; a method holding any do-while also pays
  `cilDoTempCost`=36 once).  Full do-loop bodies remain on trust.
- Value-returning functions inlined via the result-variable path (multi-
  return).
- Vector / rotation literal construction (`<1,2,3>`, `<1,2,3,4>`).
- Typecasts to `list` and `key`.
- `key`-type-specific operations.

Any of these can be calibrated by the same lslcomp / autobench procedure
above.

## Tools

| Tool | Location | What it gives you |
|------|----------|-------------------|
| `lslcomp` | `~/lsl/lslcomp/` | CodeSize via `Compile` + `CILSizes` (monodis-verified); byte-exact against an OLD compiler snapshot -- see the caveat above |
| `autobench` | `~/bin/autobench` (skill `autobench`) | In-world per-copy `llGetUsedMemory()` with `±M` |
| `sl_bench/` | `~/lsl/eLSL/sl_bench/` | Historical bench data + per-round writeups |

## Recent calibration commits (for the audit trail)

```
05ec69d cilcost: account for Linden's returning-if/else codegen bloat
a40a94a cilcost: spill for a call passed as an argument to another call
4cbc71e cilcost: call-spill only on the left operand (right-to-left eval)
878c6b9 cilcost: recalibrate the CIL cost model against in-world autobench
bc89eb0 Tighten CIL cost: builtin calls, &&/||/shift, terminator analysis
f3cffc4 sl_bench Round 18: function definition cost model
fca9b10 Add parameter migration cost to CIL RuntimeBytes estimate
c37e8f7 Fix CIL cost of concat operators, list elements, and nested bodies
05e017f Fix CIL cost double-counting of trailing ret and assignment pop
```
