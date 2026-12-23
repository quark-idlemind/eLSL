# Where elslsim and Second Life Differ

Started 2026-12-22, against eLSL `6a3b071`.  Every difference found is listed under
"Findings".  **They are fixed in the simulator, except for those in "What still
differs".**  The columns headed "elslsim" below, and the words "elslsim does", say
what it did at `6a3b071`.

## Why it matters

A miscompile is found by running a script before and after elslc and comparing.
Where elslsim is wrong about Second Life, that comparison can be wrong both
ways:

- **A miscompile is hidden**: elslsim gives both versions the same wrong
  answer, or `elslc` folds a call at compile time with the same wrong rule the
  simulator uses, so the two agree with each other and not with SL.
- **A false alarm**: elslsim makes two versions differ that SL runs alike.

## What still differs

Can matter to an ordinary script:

| what | SL | elslsim |
|---|---|---|
| **memory** (1.3) | Stack-Heap Collision | no limit: the script runs on |
| depth of calls (1.3) | depends on the frame: about 6000 calls with one parameter, 3000 with five and two locals | 6250 for all |
| first run of a handler (2.9) | takes a few frames more, while the server compiles it | no slower than the next |
| mass and bounding box (3.2c) | of a mesh of the prim, some time after the change | the exact volume, at once; a twist does not count |
| the ground | terrain | flat |
| permissions (2.6) | the owner is asked for some | all granted at once |
| pace in world mode (2.9) | one event a frame | events come as fast as they are handled; sleeps are real |

elslsim still **refuses** some source that SL runs.  Nothing goes wrong unseen, but the
script cannot be tested.  These belong to the parser (`script/`), which the compiler
shares:

| source | SL |
|---|---|
| `[1, [2]]` | compiles, and halts when it runs: "Lists may not contain lists" |
| `L"abc"` | the four characters `"abc` |
| `llChar(0)` | an empty string |
| a call of a function in a handler that has a label of the same name | works |

And some answers are only what was in memory: `llBase64ToInteger` of a text that does not
start with base64 (5.11; elslsim gives 0), and `llJson2List` of two containers with a comma
between them, `"[],[]"`.

`sl_bench/simdiff/known.txt` lists every recorded case that differs, with the reason.

## How it was measured

`sl_bench/simdiff/simdiff.py` runs the same LSL with `slrun` (Second Life,
Mono) and with `elslsim` and compares.  Expressions are listed in
`sl_bench/simdiff/probes/*.probe`, whole scripts are in `probes/ev/`; `fuzz.py` writes
random calls of the pure built-ins, `gen.py` tables of operators and casts.  Floats are
compared bit for bit and list elements with their types.

    cd sl_bench/simdiff
    export SLRUN_GRID='--addr HOST:PORT -a PROFILE'    # the slgod and the avatar to use
    python3 simdiff.py probes/order.probe              # SL against elslsim
    python3 simdiff.py --replay probes/order.probe     # SL's kept answers: no SL needed
    python3 simdiff.py --elslc 'elslc --norc' probes/order.probe   # SL against SL, compiled
    python3 fuzz.py json 1 240 > /tmp/json.probe; python3 simdiff.py /tmp/json.probe
    python3 progfuzz.py 0 400 --elslc 'elslc --norc'   # random programs, three ways
    python3 progfuzz.py 0 2000 --again --offline --elslc 'elslc --norc'   # elslsim alone
    python3 eventfuzz.py 0 80                          # random state machines
    python3 timefuzz.py 0 80                           # timers, sensors, sleeps, edits
    ./rep.sh probes/ev/timer1.lsl 40s                  # one script eight times: does SL agree with itself?

**SL's answers are part of the simulator's tests.**  `go test ./simulator` replays
every probe and script that has an answer beside it (`.sl`) and fails on a difference
that is not in `known.txt`, and on a line of `known.txt` that is no difference any more
(`simulator/slreplay_test.go`).  To add a case: write it in a probe, run `simdiff.py`
on it, and keep the `.sl`.

Since 2026-12-22 at noon the tests run on the beta grid (Aditi); six probe files
run on both grids gave the same answers, apart from the stale memory of 5.11.

Every script says which region it is in before anything else (`slregion.py`); a
run stops if the region changes or restarts, and what had run is kept.

Chat can arrive out of order.  Where a finding is about order, the lines were numbered
by the script or the run was repeated eight times.

elslsim is run with `--std`, as a script for SL should be.  Everything under "SL"
below is a measurement, not documentation.

`casediff.py` does the same with the compiler's own `RESULT:` tests: it compiles
each and runs what elslc emits on both sides.

## What agrees

| compared | cases | differed at `6a3b071` | differ now |
|---|---|---|---|
| emitted code of the compiler's `RESULT:` tests, `--noopt` and optimized | 2 x 1543 | 3, all of them printing `llGetPos` | not run again |
| order of evaluation (`order.probe`) | 120 | 1 | 1: a list in a list |
| `integer` operators and shifts, extreme values (`gen-int`) | 100 | 0 | 0 |
| `float` operators, with NaN, infinity, denormals (`gen-float`) | 572 | 0 | 0 |
| truth of every type in `if`, `while`, `do`, `for` (`gen-truth`) | 136 | 4 | 4: `llChar(0)` |
| casts and number text (`gen-cast`) | 348 | 22: `llList2Json`, see 5.12 | 0 |
| statements, scopes, jumps, functions (`flow.probe`, `jump2.probe`) | 203 | 24 | 1: a label named as a function |
| variables a jump leaves unset (`null.probe`) | 77 | not run | 0 |
| run-time faults (`fault.probe`) | 94 | 4 | 3: memory |
| source SL refuses (`refuse.probe`) | 250 | 13 | 4: refused on both, or see above |
| globals, parameters, vector parts, NaN and -0.0 in lists and sorts (`value.probe`) | 103 | 0 | 0 |
| types of list elements through casts and calls (`castlist.probe`) | 50 | 2 | 0 |
| vectors and rotations (`rotmath`, `rotzero`, `rot2`, `vrot`, `dot`) | 998 | yes, see 1.4 | 0 |
| JSON (`json1`, `json2`, `json3`) | 438 | 111 of the first 251 | 2: leftovers |
| random calls of built-ins (`fuzz.py`: encoding, find, list, math, parse, rotation, sort, statistics) | 52000 | yes, see 5 and 8 | 81: 80 leftovers (5.11), 1 denormal |
| library, by hand (`lib1`, `lib2`, `trig`) | 241 | yes, see 5 | 6: leftovers |
| setting a prim's properties and reading them (`set`, `ptype`, `ptype2`) | 287 | 99 of the first 172 | 23: the mass, the ground, the test itself |
| scripts for events, prims, permissions (`probes/ev`) | 49 | yes, see 2 to 4 | 13: names, times, keys and the like |
| **random whole programs** (`progfuzz.py`) | 4200 | 6 in the first 400, see 1.4 | 0 |
| the same, reading skipped variables too (`--skipped`, see 1.1) | 199 | not run | 0 |
| small functions that skip declarations, in loops (`--again`) | 400 | not run | 0 |
| **random state machines** (`eventfuzz.py`) | 920 | yes, see 1.5 | 0 |
| **random timing** (`timefuzz.py`) | 60 | not run | 9: a frame more or less, see 2.9 |

State changes, the event queue's limit of 64 and its order, `llResetScript`,
listens across a state change, and link messages within a prim agreed from the start, apart
from 2.1, 2.4 and 3.1.

## Does elslc fold with the same wrong rules?

No.  `simdiff.py --elslc` runs a script and what elslc makes of it, both in SL.
elslc does not fold the calls listed in section 5 or any JSON call, so none of
the wrong rules below is built into its output.  The probe files here, which hold
most of those calls, gave the same answers compiled and not, with three
exceptions that are not wrong rules: the base64 values that SL reads from stale
memory (5.11); a constant division by zero, which elslc refuses to compile; and a
NaN divided by a constant, a Math Error in SL and NaN once elslc has made it a
multiplication, which `OptimizerSafety.md` allows and elslsim does show.

## Miscompiles this found

**Inlining a function that jumps past a declaration, into a loop**
(`probes/inline-skip.lsl`; `6a3b071`, and still in `a05594a`).

    integer f(integer n) { if (n & 1) jump skip; integer q = llAbs(n) + 10; @skip; return q; }
    for (i = 0; i < 4; ++i) llOwnerSay((string)f(i));

SL prints 10, 0, 12, 0.  Compiled with `auto-inline`, SL printed 10, 10, 12, 12:
a call has fresh locals, a block in a loop does not (1.1).  elslsim shows
it now that 1.1 is fixed; before, it printed 10, 0, 12, 0 for both.

**The same function calling itself at its end, with no pragma at all.**  A tail
call is made a jump to the top of the function, so the next "call" found the
locals of the last one.

    integer f(integer n) { if (n & 1) jump skip; integer q = llAbs(n) + 10; @skip;
        llOwnerSay((string)n + " " + (string)q); if (n <= 0) return q; return f(n - 1); }

`f(3)` says `1 0` in its third line in SL; compiled, it said `1 12`.

**Both are fixed** (`script/optimize-skipped.go`, `test-inline-skipped-local`): the
call is left a call.  `progfuzz.py --again` makes programs of this kind.  Of the first
2000, 295 went wrong with the default options before the fix and 621 with `auto-inline`;
none does now.  400 of them were run in SL, as written and compiled with `auto-inline`:
the same, and the same as elslsim.

**`elide-assignments` with `auto-inline`** (and the other size pragmas) goes wrong in 44 of
the same 2000: a store is
dropped although a `jump` out of a `do` loop carries it past the store that seemed to
replace it.  `optimizer-overlay-fixes` corrects this (0 of 5000 with both), and is not
merged yet.

Nothing else was found before that.  1900 random programs and 340 random state machines, compiled
with `auto-inline`, `merge-vars`, `elide-assignments`, `shrink-names` and `unused-params`
(most of them with `hoist` and `reorder-decls` too), did in SL what the originals did, but for two programs
where a float differed in the last digit: the store that `keep-precision` keeps.
elslsim shows both.  (The generator did not read skipped variables then, so it did not meet
the case above.)

## Findings

Grouped by area.  Unless "What still differs" says otherwise, elslsim now does what
the SL column says.

### 1. Language

**1.1 A local skipped by `jump`.**  (`simulator/exec.go` `defineSkipped`,
`eval.go` `checkNullOperand`)

| after `jump skip; T q = ...; @skip;` | SL | elslsim |
|---|---|---|
| `rotation q` read | `<0,0,0,0>` | `<0,0,0,1>` |
| `key q` printed, cast or tested with `if (q)` | halts, NullReferenceException | `""`, false |
| `key q; q == ""` | 0 | 1 |
| `string q; q == ""` | 0, runs on | halts |
| `string q; q += "a"` | halts | `"a"` |
| `list q; q += 1` | halts | `[1]` |

`integer`, `float` and `vector` read as zero on both.  `q = "z"` then reading
is fine on both.

That is the first time through.  **In a loop, SL leaves the value the variable had
on the last pass**, for every type; elslsim starts each pass afresh.

    for (i = 0; i < 4; ++i) { if (i == 2) jump skip; integer q = i * 10 + 1; @skip; r += (string)q + ","; }

is `1,11,11,31,` in SL and `1,11,0,31,` in elslsim (a `string`, `key` or `list`
halts elslsim).  `for`, `while`, `do` and a loop made with `jump` are alike, and so
is `integer q;` with no value when it is the declaration that is skipped.  A call
starts afresh, a recursive one too.  (`probes/jump2.probe`: 54 cases, 14
differences, 13 of them this.)  It hid a miscompile: see above.

So a local is a slot of the call, not of the scope.  Where no declaration has filled
it, every byte is zero, and a `string`, `key` or `list` is NULL (`probes/null.probe`, 77
cases).  A NULL string or key can be passed on, stored and compared -- it equals
only another NULL -- and put in a list, where `llGetListEntryType` of it is 0;
printing it, joining it, testing it with `if` or handing it to a library function
halts the script, and so does any use of a NULL list.

**1.2 Source SL refuses that `elslsim --std` runs** (`probes/refuse.probe`, 250
constructs, 13 differences).  A compiler bug that produced any of these would go
unseen; elslc itself produced none of them from the same file.  `elslsim --std`
refuses them now, unless `-O` is given (`script/standard.go`).

| source | SL |
|---|---|
| `ZERO_VECTOR.x`, `ZERO_ROTATION.s`: a part of any built-in constant | Syntax error |
| `<"1", 2, 3>`, and a `key` or nothing in a vector or a rotation | Type mismatch (elslsim casts the string) |
| a call of a function that returns nothing, as a value: `if (nothing())`, `return nothing();`, `[nothing()]` | Type mismatch; for the list, "Internal server compile error" |
| `if (x) integer y = 2;`, `while (x) integer y = 2;` | Declaration requires a new scope |
| `state default;` in a function, unless it is in a loop or in an `if` that has no `else` | Global functions can't change state |

A call that returns nothing may stand as a statement, in parentheses, and in the first
and last part of a `for`; nowhere else.  A declaration is refused as the bare body of `if`,
`else`, `while`, `do` and `for`.

The other way round, SL runs a few things the parser refuses: see "What still
differs".

**1.2a `(k = "text")` has the type of `"text"` in elslsim**, and of `k` in SL:
`[(k = "j")]` holds a `key`.  (Fixed here and, separately, on the branch
`optimizer-overlay-fixes`, `a05594a`.)

**1.3 How deep, how big.**  elslsim stopped at 1024 nested calls; the limit is 6250 now.
In SL it depends on the function (`depth.probe`, `depth2.probe`):

| function | runs | Stack-Heap Collision |
|---|---|---|
| one `integer` | 6000 | 6500 |
| three `integer`s | 5000 | 6000 |
| one `integer`, two locals | | 5000 |
| five parameters of different types, two locals | 3000 | 4000 |

elslsim still has no memory limit: a
65536-character string built by doubling is a Stack-Heap Collision in SL and
runs in elslsim.  Every other fault in `probes/fault.probe` (94 cases) agrees.
(One answers a question `OptimizerSafety.md` leaves open: a `vector` divided by a
NaN `float` does not fault; every component is NaN.)

**1.4 Products of vectors and rotations** are off in the last bits, and in the
sign of a zero.  Found by random programs, 6 in the first 400.  The rules below give SL's
answer to the bit in 850 cases of 850, half of them full of zeros
(`python3 rotmath.py`):

| operator | in SL | elslsim |
|---|---|---|
| `vector * rotation` | double all through, one rounding at the end; never -0.0 | rounds between the two products |
| `vector / rotation` | the conjugate, with `float32` at every step | as above |
| `rotation / rotation` | `float32` at every step | double |
| `rotation * rotation` | double, one rounding | the same |
| `vector % vector` | `float32` at every step | double |
| `vector * vector` | double, and **not rounded until it is stored** | rounded at once |
| `vector * float` | the float is rounded first | kept in double |

The dot product can change what a script does: after `float d = a * a;` the test
`a * a == d` is 0 in SL and 1 in elslsim, for `a = <0.1, 0.2, 0.3>`.
elslc folds none of these operators
(`rotmath.probe` compiled, 480 cases, 0 differences).

**1.5 Two state changes asked for in one handler** (`probes/ev/states4.lsl`, eight
runs of eight).  A `state` in a function takes effect when the handler ends.  In SL the
last request wins, except that asking for the state the script is already in is ignored
and an earlier request stands.  elslsim does this for a `state` in a function, but one
written in the handler itself cancels the earlier request:

    go() { if (TRUE) state a; }
    state home { state_entry() { go(); state home; } }     // SL goes to a; elslsim stays

elslc keeps SL's behaviour.

### 2. Events and scheduling

**2.1 Timer ticks pile up.**  elslsim queued every tick that fell due and kept them
after `llSetTimerEvent(0.0)`.  In SL (`simulator/pending.go`):

- a `timer` event joins the queue when it falls due, behind what is already there;
- while one waits, or while the `timer` handler runs, no other is added.  One that
  falls due during the handler comes two frames after it ends at the soonest;
- `llSetTimerEvent(0.0)` takes a waiting tick out of the queue; setting another
  interval leaves it;
- the ticks keep to a grid, counted from `llSetTimerEvent`.  A tick that waited for less
  than an interval does not move those after it; one that waited longer starts
  the count again from when it was delivered (`rebase.lsl`, `rebase2.lsl`);
- two ticks are at least two frames apart, 44 ms, whatever the interval
  (`timer7.lsl`);
- the timer outlives a state change, and a tick lost in one counts as delivered.

Each of these gave the same transcript in eight runs of eight in SL:

| script | SL | elslsim |
|---|---|---|
| `probes/ev/timer1.lsl`: 0.2 s timer, handlers that sleep 0.7 to 1 s | 2 ticks | 11 |
| `timer2.lsl`: timer stopped with ticks due | none after the stop | three |
| `timer3.lsl`: 0.5 s timer, one handler sleeps 1.8 s; tenths of a second between ticks | 5 5 19 5 5 5 | 5 5 18 0 0 2 |
| `queue2.lsl` | 3 ticks | 10 |

**2.2 `changed` is not raised by a script's own edits.**  In SL
(`probes/ev/changed.lsl`, in a rezzed prim):

| call | `changed` bits in SL | elslsim |
|---|---|---|
| `llSetColor`, `llSetAlpha`, `PRIM_COLOR` | CHANGED_COLOR (2), also when the value is the same | none |
| `llSetScale`, `PRIM_SIZE` | CHANGED_SCALE (8) | none |
| `PRIM_TYPE` | CHANGED_SHAPE (4) | none |
| `llSetTexture`, `llOffsetTexture`, `PRIM_TEXTURE` | none seen | none |
| `llSetText`, `llSetObjectName`, `PRIM_FULLBRIGHT`, `PRIM_GLOW`, `PRIM_POINT_LIGHT`, `PRIM_MATERIAL`, `PRIM_PHYSICS_SHAPE_TYPE`, `llAllowInventoryDrop` | none | none |

Several edits in one handler arrive as one event with the bits joined
(`llSetColor` + `llSetScale` gives 10).  It joins the queue when the handler ends, or when
the script wakes from a sleep, `llSleep` or that of a library function: behind the tick
that fell due meanwhile.  While one `changed` waits in the queue no second joins
it, and a state change drops the bits (`changed2.lsl`, `delays6.lsl`).

`PRIM_TYPE`, `PRIM_SIZE` and `llSetScale` raise it only when the shape or the size is not
already that one.

**2.3 `llDetected*` when nothing was detected** (in `state_entry`, or with an
index that is out of range).  `llDetectedGroup` is declared an **integer** and is
one in SL; the simulator returns a key.  It is the only one of the 529 functions
whose result in elslsim does not have its declared type.

| call | SL | elslsim |
|---|---|---|
| `llDetectedName` | `"00000000-0000-0000-0000-000000000000"` | `""` |
| `llDetectedGroup` | `0` | `NULL_KEY` |
| `llDetectedTouchFace` | `0` | `-1` |
| `llDetectedTouchST`, `llDetectedTouchUV` | `<0,0,0>` | `<-1,-1,0>` |

**2.4 A second `llListen` with the same four arguments** returns the first one's
handle in SL; elslsim opens another listen.

**2.5 Sensors** (`probes/ev/sensor1.lsl` to `sensor3.lsl`, eight runs of eight).

| | SL | elslsim |
|---|---|---|
| when `llSensor` answers | after events already in the queue | at once: its event is queued by the call |
| two `llSensor` calls in one handler | one event: the second replaces the first | two |
| `llSensor` then `llSensorRemove` | no event | one |
| range 0, or type 0 | no event at all | `no_sensor` |
| `llSensorRepeat`, single-script mode | repeats | never fires |

The answer to `llSensor` joins the queue when the handler ends or at the start of its next
sleep, before a `changed` of the same handler.  A repeated sensor counts from the
delivery of its last answer, not from a grid as a timer does (`rebase3.lsl`), and like a
timer has one answer waiting at most (`sensor5.lsl`).  A script has one sensor, repeated or not; a state change ends it.

**2.6 Permissions.**  Asking an agent that is not there (`NULL_KEY`, `"junk"`) raises
no event in SL; elslsim raises `run_time_permissions(0)`.  Asking the owner for 0 gives
one event on both, but then `llGetPermissionsKey()` is the owner in SL.
`llReleaseControls` takes `PERMISSION_TAKE_CONTROLS` away in SL, not in elslsim.  In
SL a worn object is granted at once what an attachment may have; debit, change-links and
teleport wait for the owner, and the permissions held until then stay.  elslsim grants
everything at once.

**2.7 A notecard or item that is not there.**  `llRequestInventoryData` returns `NULL_KEY`
in SL; `llGetNotecardLine` and `llGetNumberOfNotecardLines` return a key.  None raises an
event; elslsim returned a key and raised `dataserver` with `""` or EOF for all three.
`llGetNotecardLineSync` gives `NAK` in SL and `EOF` in elslsim, so a loop that waits
for `EOF` ends in elslsim and not in SL.  `llRequestAgentData(owner, DATA_ONLINE)` is
`"1"` in SL, `"0"` in elslsim's single-script mode.

**2.8 URLs.**  `llGetFreeURLs` falls by one at `llRequestURL` in SL, not in elslsim.
The grant comes after events already queued; in elslsim before them.  A script's
request to its own URL raises `http_request` in SL, with `x-path-info` and
`x-query-string` set, and the first `llHTTPResponse` answers it; elslsim answers 200
itself and raises nothing.  The key in `http_request` is not the one `llHTTPRequest`
returned; that one comes with `http_response`.

**2.8a Library functions that sleep.**  elslsim had none of the sleeps SL makes a script
take in a library function: 0.2 s in `llSetPos`, 1 s in `llDialog`, 20 s in `llEmail`.
Those published in `lsl_definitions.yaml` are what SL does (`mono-sleep` where there is one),
measured function by function (`delays.lsl` to `delays6.lsl`).  They are in
`simulator/fnsleep_generated.go`, made by `make -C simulator fnsleep`.  It is a sleep
like `llSleep`'s: ticks fall due in it and answers arrive.

Naming a texture, sound, script or object that is not in the prim costs **one second
more**, for the message on the debug channel: `llSetTexture`, `llSetLinkTexture` (`""` and
`NULL_KEY` too), `llSetRenderMaterial`, the functions that play or preload a sound,
`llRezObject`, `llRezAtRoot`, `llRezObjectWithParams`, `llSetScriptState`,
`llGetScriptState`, `llResetOtherScript`, `llStartObjectAnimation`.  It costs nothing in
a prim parameter list, nor in `llGiveInventory`, `llRemoveInventory`, `llGetInventory...`,
the notecard functions, `llCollisionSound`, `llStartAnimation`, `llParticleSystem` or
`llRemoteLoadScriptPin`.

**2.9 Pace.**  In elslsim events took no time at all.  SL gives a script one event a frame,
45 frames a second (`pace.lsl`, `pace2.lsl`, `frame1.lsl`):

- a queued event comes 22.2 ms after the one before; the `state_entry` after a state change
  comes in the same frame;
- a script with nothing to do gets an answer (`changed`, a sensor's, a tick) two frames later;
- a sleep ends on a frame: `llSleep(0.01)` takes 22 ms, 0.1 takes 111, 0.5 takes 511;
- what the region has for a script joins the queue before what the next event puts there.

elslsim does this in single-script mode, and so ticks and messages interleave as in SL.  What it
does not have is the time SL takes to compile a handler the first time it runs, several
frames.  A frame that ends inside a handler can put a `changed` before a message sent later in
the same handler.  That is what is left in 9 of 60 programs of `timefuzz.py`, a generator
that aims at such ties; in 5 more SL differed between two runs.  **A difference in the
order of two events that fall in the same frame says nothing about a miscompile.**

These agree: state changes from nested calls, loops and mid-expression, `return` in a
loop, `llResetScript` from nested calls, `state_exit` and mid-expression
(`flow1.lsl`, `reset2.lsl`), changing a handler's own parameters (`handler1.lsl`),
`llMinEventDelay` (`delay1.lsl`).

### 3. Links and the prim

**3.1 Link 1 does not exist in an unlinked prim.**  `llGetLinkNumber()` is 0
there on both.  In SL `llMessageLinked(LINK_ROOT, ...)` and `llMessageLinked(1,
...)` are delivered to nobody, `llGetLinkName(1)` is `NULL_KEY` and
`llGetLinkKey(1)` is `NULL_KEY`; elslsim treats 1 as the prim itself.  0,
`LINK_THIS` and `LINK_SET` work on both.  Measured in a worn and in a rezzed
prim.

**3.2 `llGetPrimitiveParams`** (`probes/ev/prim2.lsl`, in an unlinked box):

| call | SL | elslsim |
|---|---|---|
| `[999, PRIM_NAME]`, `["x", PRIM_NAME]` | `[]`: an unknown code ends the list, and nothing is returned | skips it, returns the name |
| `[PRIM_COLOR, ALL_SIDES]`, or any negative face | 12 elements, two for each side | 2 elements |
| `[PRIM_COLOR, 6]` (no such face), `[PRIM_COLOR]` | nothing for that item | a colour and an alpha |
| `[PRIM_LINK_TARGET, n, PRIM_SIZE]`, n = 1, 9 or LINK_SET | nothing | the prim's own size |
| `[PRIM_CLICK_ACTION, PRIM_SIZE]` | only the size: the click action is returned only by the last code in the list | both |
| `[PRIM_CAST_SHADOWS]` | nothing | 0 |

**3.2a A prim parameter list is checked in SL and not in elslsim**
(`probes/ptype.probe`, `set.probe`, in a rezzed prim).  SL's rule is short: each
element must have the declared type; only an `integer` where a `float` is due is
let through.  A wrong type, a missing element, an unknown code or a link that is
not there ends the list, and what came before it stays set.  elslsim converts
whatever it is given and goes on.  Each of these leaves everything from there on
unset in SL, and works in elslsim:

    [PRIM_NAME, 5]   [PRIM_NAME, (key)"kk"]   [PRIM_SIZE, "<2,2,2>"]
    [PRIM_COLOR, 0, <1,0,0>, "0.5"]   [PRIM_COLOR, 0.0, <1,0,0>, 0.5]
    [PRIM_FULLBRIGHT, 0, 1.0]   [PRIM_PHANTOM, "1"]   [(string)PRIM_NAME, "x"]
    [999, "x"]   [PRIM_LINK_TARGET, 7, PRIM_NAME, "x"]

The getters are the same: `[PRIM_COLOR, "0"]` and `[(float)PRIM_NAME]` return
`[]` in SL.  This is the way a dropped cast inside a list would show in SL and not
in elslsim.  elslc drops none: `probes/castlist.probe`, 50 lists of casts, assignments,
parameters and return values, keeps every element's type, plain and with the daily
pragmas.  A negative face sets every side in SL and nothing in elslsim (only
`ALL_SIDES` does); a face past the last is ignored on both.  A `key` does where a
texture is due.

**3.2b What SL does to a value when it is set.**  elslsim kept the value as given.
(`simulator/primparams.go` has the rules in full.)

| set | SL has |
|---|---|
| scale | each axis within 0.01 to 64; any NaN makes all three 0.01 |
| rotation | normalized; `<0,0,0,0>` becomes `<0,0,0,1>` |
| `llSetPos`, `PRIM_POSITION`, by more than 10 m | moves 10 m; never below the ground |
| `llSetRegionPos` | moves there and returns 1 if it ended within reach of the place asked; elslsim never moves and returns 0 |
| name, description, hover text | cut at 63, 127 and 254 (ASCII text); in the first two `\|`, a newline and each byte of a non-ASCII character become `?` |
| hover text colour and alpha | 0 to 1 |
| `PRIM_TYPE` | cut, hollow, twist, taper and shear clamped (hollow to 0.95; a cut or slice is at least 0.02 wide); all the values of a torus or sculpt are kept, elslsim keeps those of a box |
| `PRIM_POINT_LIGHT` | radius to 20, falloff to 2; colour and intensity 0 to 1 in steps of 1/255; off, everything is 0 |
| `PRIM_FLEXIBLE` | softness 0 to 3; the four numbers held to their ranges and cut to tenths; off, everything is 0 |
| `PRIM_GLOW` out of 0 to 1; `PRIM_BUMP_SHINY`, `PRIM_TEXGEN`, material or click action out of range | left alone |
| `PRIM_PHANTOM` 2, `PRIM_FULLBRIGHT` 5 | 1, 0 |
| `PRIM_OMEGA` `<0,0,2>`, 1.5 | axis `<0,0,1>`, rate 3 |
| `PRIM_SPECULAR` | colour in steps of 1/255, environment and `PRIM_ALPHA_MODE` cutoff to 255 |
| `PRIM_ALPHA_MODE` | mode to 3; the cutoff is 0 unless the mode is `PRIM_ALPHA_MODE_MASK` |
| `PRIM_PHYSICS_SHAPE_TYPE` 1 on the root prim | left alone |
| `llSetTexture("nosuch", 1)`, `""`, `NULL_KEY` | no change |
| a texture or material by the name of an item | the name in the script's own prim, the item's key in another prim of the object |
| `PRIM_NORMAL`, `PRIM_SPECULAR` with `""` or `NULL_KEY` | the whole layer goes back to its default |
| `llSitTarget` | seen by `PRIM_SIT_TARGET` (never in elslsim); offset to 300; `<0,0,0>` removes the target, but `PRIM_SIT_TARGET` can set one there |
| `llSetPhysicsMaterial` | seen by `llGetPhysicsMaterial` (never in elslsim); restitution starts at 0.5, not 0.6 |

`PRIM_GLOW` set with an `integer` reads back as a `float` in SL and an `integer`
in elslsim; `PRIM_NORMAL` and `PRIM_SPECULAR` textures are `key` in SL, `string` in
elslsim.  `llGetObjectPermMask(MASK_NEXT)` is 532480 in SL, every bit in elslsim.
`llGetTexture` and the like of a negative face give the first face's, of one past the last
no texture, zeros and white.

**3.2c Mass** (`mass1.lsl`).  `llGetMass` is a hundredth of the density times the volume of
the shape, cut, hollow, slice and taper included; elslsim took the box around it.  A cubic
metre of wood is 10.0.  SL works it out from a mesh, so a twisted box (11.38 for 10.0) and a
hollow cylinder (5.42 for 5.89) are off the exact figure that elslsim gives; and it does so
some time after the change, where elslsim is up to date at once.

**3.3 Defaults of a new prim.**  `PRIM_TEXT` alpha is 1.0 (elslsim 0.0),
`PRIM_SPECULAR` glossiness 51 (0), `PRIM_SIT_FLAGS` 2 (0), and
`STATUS_ROTATE_X`, `_Y` and `_Z` TRUE (FALSE).  With no glTF material
`PRIM_RENDER_MATERIAL` is `NULL_KEY` (elslsim an empty string), and the values
of `PRIM_GLTF_BASE_COLOR` and `PRIM_GLTF_EMISSIVE` that nobody has set are empty
strings (elslsim fills in defaults).

**3.4 The script is not in its own inventory** in single-script mode:
`llGetInventoryNumber(INVENTORY_SCRIPT)` is 1 in SL and 0 in elslsim, and
`llGetInventoryType(llGetScriptName())` is 10 against -1.

**3.5 The object cannot find itself** in single-script mode:
`llKey2Name(llGetKey())` is the object's name in SL, `""` in elslsim;
`llGetObjectPrimCount(llGetKey())` is 1 against 0.  The other way round,
`llGetObjectMass(NULL_KEY)` is 0 in SL and the prim's own mass in elslsim.

**3.6** An unknown code in `llGetObjectDetails` gives -1
(`OBJECT_UNKNOWN_DETAIL`) in SL, 0 in elslsim, and an element that is not an integer
nothing.  `details.lsl` has all 57 codes, of a prim and of an avatar; elslsim gives each its
type, and a prim's values but for the times and the script's CPU time.  `llGetCenterOfMass` is the
prim's region position in SL, `<0,0,0>` in elslsim.

**3.7 `llGetStatus` of several bits.**  `llGetStatus(STATUS_PHYSICS | STATUS_PHANTOM)` is whether
either is on; if the mask has one of the bits that are not physics, phantom or a rotation
axis, SL answers for the lowest of those alone.

**Single-script mode** has a small region for all this: the prim is at `<128, 128, 22>`, the
script is an item of it, and its owner "Elslsim Owner" stands two metres off
(`simulator.NewStandalone`).

### 4. Linkset data

**4.1** `llLinksetDataListKeys` and `llLinksetDataFindKeys` with a negative start
**panicked** elslsim with a Go stack trace; SL treats a
negative start as 0.  15,000 calls of all built-ins with extreme arguments found
no other panic.

**4.2** `llLinksetDataWrite("", "x")` returns 2 (`LINKSETDATA_ENOKEY`) and
stores nothing in SL; elslsim returns 0 and stores the key `""`.

**4.3 Space used.**  An entry costs the UTF-8 bytes of its key and value in SL,
and 32 more if it has a password.  elslsim charges 2 more for every entry and
nothing for the password, so `llLinksetDataAvailable` differs.

**4.4** `llLinksetDataWriteProtected(k, "v", "")` is an unprotected write and its
`linkset_data` event carries the value in SL; elslsim leaves the value empty.

The rest of `probes/ev/lsd.lsl` agrees: return codes, key order, regular
expressions, counts, what `llLinksetDataDeleteFound` returns, and the order and
content of the other events.

### 5. Built-ins

**5.1 `llListSort`, `llListSortStrided`: ascending means exactly `TRUE`.**  Any
other value -- 2, -1 -- sorts descending in SL; elslsim sorts ascending for any
non-zero value.  An optimizer that turns `x != 0` into `x` for the third
argument would be a miscompile elslsim cannot see.

**5.2 `llListSortStrided` with a sort column outside the stride** (`llListSortStrided(a,
2, 2, TRUE)`, or -3) returns `[]` in SL; elslsim returns the list unsorted.  A
column of -1 or -2 counts from the end on both.

**5.3 An empty needle.**  For `a = [1,2,1,2,1]`:

| call | SL | elslsim |
|---|---|---|
| `llListFindListNext(a, [], n)`, n = 0, 1, 4 | 0, 1, 4 | 0 |
| n = 5, 6 | 5, 5 | 0 |
| n = -1, -2, -5, -6 | 4, 3, 0, 5 | 0 |
| `llListFindListNext([], [], n)` | -1 | 0 |
| `llListFindStrided([1,2,3], [], start, end, stride)` | the first index in the range, -1 if the range is empty | 0 |

`llListFindList(a, [])` is 0 on both.

**5.4 `llListFindStrided` must fit inside the range.**  With `a =
[1,2,1,2,1,2]` and needle `[1,2]`, SL finds nothing for `(a, 0, 0, 1)`, `(1, 2,
1)` or `(4, 4, 1)`: the whole needle must lie between start and end.  elslsim
checks only its first element, and returns 0, 2 and 4.  A start before the
beginning (-7 of 6) finds nothing in SL; elslsim takes it as 0.  A stride below 1 steps by
the length of the needle.

**5.5 `llList2ListSlice`.**  A stride of 0 or less gives `[]` in SL; elslsim
treats it as 1.  A range from before the beginning to before the beginning
(`llList2ListSlice(a, -10, -10, 1, 0)` of nine) is the whole list in SL, `[]` in
elslsim.  With a slice index other than 0 an element counts only if it is itself
in the range, so a range that ends inside a stride cuts that row short.

**5.6 `llListStatistics`.**

| | SL | elslsim |
|---|---|---|
| `LIST_STAT_SUM_SQUARES` of an integer | squared as a 32-bit integer, so it wraps: `[46341]` gives -2147479040 | 2147488256 |
| `LIST_STAT_GEOMETRIC_MEAN` with any negative number | 0.0 | NaN, or a number |

What is `float32` and what is double: the sum is a double sum, the mean divides it in
`float32`, the sum of squares adds rounded squares in double, range and median take
the numbers as `float32`, and the geometric mean goes by logarithms, so it does not overflow.

**5.7 `llAngleBetween` of rotations that are not of unit length.**  SL
normalizes them; elslsim answers 0 for many (`<1,2,3,4>`, `<4,3,2,1>`: SL
1.682137, elslsim 0) and a wrong angle for others (`<0.1,0.2,0.3,0.4>`,
`<0.4,0.3,0.2,0.1>`: 1.682137 against 2.738877).  The usual literal
`<0,0,0.70711,0.70711>` is enough to show it: 1.5707964 against 1.5707873.

**5.8 `llAxes2Rot` of axes that are not unit length** is not normalized in SL:
`llAxes2Rot(<2,0,0>, <0,2,0>, <0,0,2>)` is `<0,0,0,1.322876>`; elslsim returns
`<0,0,0,1>`.  A mirrored set (`<1,0,0>, <0,1,0>, <0,0,-1>`) gives
`<0,0,0,0.707107>` in SL and the identity in elslsim.

**5.9 `llUnescapeURL` with a bad escape.**  SL never stops at one: `%` takes the
next two characters whatever they are, and a character that is not a hex digit
counts as 0.  `"a%4gb"` is `"a@b"`, `"a%zzb"` ends at the NUL that makes, and
`"a%4%41b"` is `"a@41b"`.  Only a `%` with fewer than two characters after it
ends the string.  elslsim stops at the first bad escape.  (`LSL-Oddities.md`
section 7 says it "stops dead" at a malformed escape; that is wrong.)

**5.10 `llCSV2List` and a stray `>`.**  In `"a><,b>,c"` SL splits at the first
comma (`"a><"`, `"b>"`, `"c"`): an unmatched `>` takes the depth below zero, and
the next `<` only brings it back to zero.  elslsim holds the depth at zero, so
the `<` protects the comma.

**5.11 base64 with characters that do not belong.**  `llBase64ToInteger` stops
at the first bad character when there are good ones before it (`"AA AABQ"` is 0,
elslsim skips the space and gives 5120), and returns leftovers from memory when
there are none (`" AAAABQ"` gave 5792276).  `llXorBase64` and
`llBase64ToString` stop at an `=` in the middle (`llBase64ToString("QUI=REVG")`
is `"AB"`); elslsim goes on (`"ABDEF"`).

**5.12 Text of vectors and of infinities in `llList2Json`.**  Vector and rotation
components are written in full there, as `llList2CSV` writes them
(`<16777216.000000, ...>`), not to seven digits, and infinity and NaN are `inf`
and `nan`.  elslsim has `<16777220.000000, ...>`, `Infinity` and `NaN`.
(`json.go` `jsonElemString`)

**5.12a Separators of `llParseString2List`** and `llParseStringKeepNulls` must be of
type `string`: SL passes over a number, and a `key`, in either list; elslsim used its text.

**5.12b Vectors in `llListSort`** are ordered by their length, squared in `float32`, so all
those longer than 1.8e19 are equal.  (`probes/lib2.probe`)

**5.13 `llGetOwnerKey` of something that is not a key** (`"a"`) is `NULL_KEY` in SL;
elslsim returns the text.

**5.14** `llSetMemoryLimit` with less than the script is using returns FALSE and
changes nothing in SL, as does more than 65536; elslsim accepts 1 byte.  `llHTTPRequest` with something
that is not a URL returns `NULL_KEY` in SL, a request key in elslsim.

### 6. JSON

SL edits and reads the text; it does not parse it into a tree.  elslsim parsed
the whole document, refused it if any part was malformed, and wrote it all out
again; `simulator/json.go` is new and works on the text too.  Of the 251 cases in
`probes/json1.probe` and `json2.probe` 111 differed, and 6.1 to 6.5 need nothing but
ordinary, valid documents.  `json3.probe` has 187 more.

**6.1 Spaces are kept.**  A nested value comes back exactly as it was written.

| call | SL | elslsim |
|---|---|---|
| `llJsonGetValue("{\"a\": [1, 2 ]}", ["a"])` | `[1, 2 ]` | `[1,2]` |
| `llList2Json(JSON_ARRAY, ["[1, 2]"])` | `[[1, 2]]` | `[[1,2]]` |
| `llJsonSetValue("{}", ["a"], "{\"z\": 1, \"y\":2}")` | `{"a":{"z": 1, "y":2}}` | `{"a":{"y":2,"z":1}}` |

An empty container with a space or newline in it is not empty to `llJson2List`:
`"[ ]"` gives `[""]` and `"{ }"` gives `["", ""]` in SL, `[]` in elslsim.
`"[]"` and `"{}"` give `[]` on both.

**6.2 `llJsonSetValue` sorts only the objects on the path.**  Each object it
passes through is rewritten with its keys sorted and without spaces; every other
value is copied as text.  elslsim sorts every object in the document.

    d = "{\"z\": 1, \"y\" : [1, 2], \"A\": {\"d\":1, \"c\": 2}}"
    llJsonSetValue(d, ["m"], "5")
        SL       {"A":{"d":1, "c": 2},"m":5,"y":[1, 2],"z":1}
        elslsim  {"A":{"c":2,"d":1},"m":5,"y":[1,2],"z":1}

Keys on the path are escaped again (`a/b` becomes `a\/b`), values that are only
copied are not: `"c/d"` stays `"c/d"`, elslsim writes `"c\/d"`.

**6.3 The last of two equal keys wins.**  For `{"a":1,"a":2}`, `llJsonGetValue`
of `["a"]` is 2 in SL and 1 in elslsim.  `llJsonSetValue` drops the earlier one
from an object on the path; elslsim keeps both and changes the first.

**6.4 Path elements convert.**  An integer finds an object key and a string of
digits finds an array element (read the way C's `atoi` does: `"1x"`, `" 1"` and
`"01"` are 1, `"0x1"` is 0, `"x"` and `"-1"` find nothing).  A float finds
nothing.  In `llJsonSetValue` a string is always an object key.

| call | SL | elslsim |
|---|---|---|
| `llJsonGetValue("{\"1\":10}", [1])` | 10 | JSON_INVALID |
| `llJsonGetValue("[10,20,30]", ["1"])` | 20 | JSON_INVALID |
| `llJsonGetValue("{\"1.000000\":20}", [1.0])` | JSON_INVALID | 20 |

**6.5 `llJsonSetValue` where the path does not fit.**  SL replaces whatever is in
the way with a new container; elslsim returns JSON_INVALID.

| call | SL |
|---|---|
| `("{\"z\":1}", ["z","q"], "5")` | `{"z":{"q":5}}` |
| `("[1, 2, 3]", [1,0], "5")` | `[1,[5],3]` |
| `("[1, 2, 3]", ["a"], "5")` | `{"a":5}` |
| `("{\"a\":1}", [0], "5")` | `[5]` |
| `("abc", ["a"], "5")` | `{"a":5}` |

The exception is an index past the end of an array (or past 0 of a new one),
which is JSON_INVALID on both.  Deleting a key that is not there is JSON_INVALID
in SL; elslsim returns the document.  `llJsonSetValue(d, [], JSON_DELETE)` is
JSON_DELETE in SL, JSON_INVALID in elslsim.

**6.6 Strings.**  Written: backspace and form feed become `\b` and `\f`; elslsim
leaves them raw.  Read: an escape SL does not know loses only its backslash, so
`\u0041` reads as `u0041`, and a raw newline in a string is accepted.  elslsim
decodes `\u0041` to `A`, and refuses the raw newline and `\x`.  The value given
to `llJsonSetValue` is trimmed (`"  a b  "` is stored as `"a b"`); elslsim trims
only for `llList2Json`.

**6.7 What counts as a number.**  `.5`, `5.`, `1e` and a lone `-` are numbers in
SL, not in elslsim.  `01`, `+1` and `0x10` are not on either.

**6.8 Malformed documents.**  SL checks only the outermost brackets and the
elements it has to step over, so a bad element does not spoil its neighbours.

| call | SL | elslsim |
|---|---|---|
| `llJsonGetValue("[1.50, abc, 01]", [0])` | `1.50` | JSON_INVALID |
| `llJsonGetValue("[1,,2]", [2])` | 2 | JSON_INVALID |
| `llJson2List("[1,,2]")` | `[1, "", 2]` | the whole text, as one string |
| `llJson2List("[true, TRUE, abc]")` | `[JSON_TRUE, "TRUE", "abc"]` | the whole text |
| `llJson2List("{a:1}")` | `[JSON_INVALID]` | the whole text |
| `llList2Json(JSON_ARRAY, ["{a}"])` | `[{a}]` | `["{a}"]` |
| `llList2Json(JSON_ARRAY, [JSON_INVALID])` | `[]`; with a 1 before or after it, `[1,]` or `[,1]` | `["\uFDD0"]` |

In `llList2Json` and as the value of `llJsonSetValue`, any text that begins and
ends with a matching `{}`, `[]` or `""` is copied without being looked at.

**6.9 A `key` in `llList2Json` is always a quoted string**: `(key)"true"` gives
`"true"` and `(key)"[1]"` gives `"[1]"`.  elslsim treats it as it would a string
and writes `true` and `[1]`.

### 7. Chat

**7.1** `llOwnerSay` cuts its text to 1024 bytes in SL, at a whole character
(1023 bytes for 400 three-byte characters).  elslsim prints all of it.

### 8. Last-bit float differences

Not signs of a miscompile: two versions of a script that make the same
calls differ from SL in the same way.  But an optimizer that replaced one of these
calls by arithmetic, or folded it, has to match SL's bits, and elslsim now does.  Up to
3 ulps before, more where large terms cancel.  The rules, each checked bit for bit against
some hundreds of random calls:

| function | in SL |
|---|---|
| `llVecMag`, `llVecDist` | `float32` at every step |
| `llVecNorm` | times the `float32` reciprocal of the `float32` length; `<0,0,0>` for a very short or NaN length |
| `llSin`, `llCos`, `llTan` | the x87 instructions: the argument is reduced by a pi of 66 bits, so large ones drift, and from 2^63 on it is returned as it is |
| `llRot2Fwd`, `llRot2Left`, `llRot2Up`, `llRot2Axis`, `llRot2Angle`, `llAngleBetween` | the rotation is normalized first, unless its length is within a millionth of 1; then `float32` |
| `llRot2Axis`, `llRot2Angle` | 0 when the sine of half the angle is below 0.0005 |
| `llAxisAngle2Rot` | the axis normalized, times the sine, and the whole normalized again, in `float32` |
| `llAxes2Rot` | sums of the matrix in `float32`, the square root and what it multiplies in double |
| `llLinear2sRGB`, `llsRGB2Linear` | `float32` at every step, the exponents included; only the power is taken in double |
| `vector * rotation` and the other products | see 1.4 |
| `llListStatistics` | see 5.6 |

What is left is one case in 5400: a denormal, which SL makes 0.
