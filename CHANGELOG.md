# Changelog

Notable changes to eLSL.  Dates are the day the work landed on `main`.

Entries say what changes for someone compiling scripts, so a fix that only
moves bytes around is summarised rather than itemised.  Where a rule about
Second Life is stated, it was measured against the live grid, not taken from
the documentation -- more than once the documentation, and the local copy of
SL's own compiler, turned out to be wrong.

## Unreleased

### Breaking

- **`elslrund` is gone.**  Nothing used it: it was the way slgo's `slrun` and
  `slbench` reached the simulator through `--backend`, `elslsim` runs a script
  in the simulator directly, and with no memory model the simulator gave
  `slbench` a size of zero for everything.  The tag `elslrund` marks the last
  commit that has it, with timers delivered and its comments brought up to
  date; `git checkout elslrund -- cmd/elslrund` and the Makefile's targets
  from that commit bring it back.

- **The pre-rename config names are no longer read.**  `~/.lslrc`, a project
  `.lslrc`, and the `lslparse` config, cache and data directories
  (`~/.config/lslparse`, `~/.cache/lslparse`, `~/.local/share/lslparse`, or
  under the XDG variables) were fallbacks used when the `elsl` name was absent.
  Rename the file to `elslrc` / `.elslrc`, or move the directory to `elsl`; see
  NAMING.md.  `scripts/migrate-rc.sh [-n] [DIR ...]` does it: the user-wide
  file and directories, and every project `.lslrc` under each DIR.

### Added

- **A compile server.**  `elslcd` serves elslc over gRPC, and `elslcr` is a
  client that takes elslc's options and produces elslc's output.  The server
  asks the client for each file the compile includes, so headers never have
  to be copied to it.  When a new `elslcd` is installed, the running one
  exits (status 75) at the first moment no compile is in progress, for launchd
  to start the new one; a client waits through the gap.  Built with `make
  remote`; see "The Compile Server" in the README.

- **A prim's creator in an elslsim world.**  A prim in the world JSON takes
  `creator`, the key `llGetCreator` and `OBJECT_CREATOR` give; without it
  the creator is the owner, as before.  A saved world writes it only where it
  differs from the owner.

- **Documentation/Floats.md**, a guide for script authors to how SL rounds
  floats (double arithmetic, float32 at a store, a returned float at either
  precision), what elslc does by default and under `#pragma keep-precision`,
  and how to pin a function's return.
- **`${ ... }$`: a block the optimizer leaves alone.**  It is a block in every
  way like `{ ... }`, allowed wherever a block is, but nothing between the
  markers is folded, propagated, cached, inlined, elided, merged or reordered:
  its code is what `--noopt` produces for it, eLSL constructs still lowered.  It
  is an opaque barrier -- no value is propagated in, no code moves in or out,
  and the code around it assumes it reads and writes every variable it names.
  A function written `f(...) ${ ... }$` is never inlined and its calls are never
  cached; it is still removed when unused.  A jump, `$break` or `$continue` out
  of the block is refused (E4080), and so is `$inline` on such a function
  (E0021).  The output uses plain braces; `--pp` writes the markers back.  See
  README, "Blocks the Optimizer Leaves Alone".

- **`elslc --walks`** prints, on stderr, how many AST walks reached each
  function, event handler, state and block, most walked first, with its source
  position.  `Result.WalkCount` says how often the whole tree is walked; this
  says WHICH subtrees are walked more often than that -- the ones a pass
  re-walks on its own, which is where merging two traversals pays.  Code on
  stdout, with or without `--attribute`, is unchanged by the flag.  For
  programs that import the script package, `Function`, `Event`, `State` and
  `Block` now count their walks too (`WalkCounter`), and `WalkReport` /
  `WriteWalkReport` read them back.
- **`#pragma show-walks`** and **`#pragma show-walks-inline`** put the same
  counts in the compiled output, so they can be asked for from a script, an
  `.elslrc` or `-P` -- and seen when the script is built inside Second Life.
  `show-walks` writes the `--walks` table as `//:` comments ahead of the code;
  `show-walks-inline` adds a `// walks:` comment to the line that opens each
  function, handler, state and block.  The numbers are the ones `--walks`
  prints.  `--pp` writes both pragmas back and prints no counts.
- **`#pragma keep-precision`** (and `-P keep-precision`) makes elslc try never
  to change the precision of a float value, up or down: every optimization the
  new default makes at the cost of a value's last bits (see Changed) is
  declined again, as before.  It also covers a fact measured since: SL hands a
  `float` function's result back at full or at single precision as Mono's JIT
  decides, an integer return included.  So under the pragma a call is spliced
  in as its return expression, cached, or held in an inlined float variable
  only where that width cannot matter; a `$inline` call elsewhere is a compile
  error that says why.  A width SL changes because a function's body changed
  size is outside what the pragma can see.

### Changed

- **`elide-assignments` drops a used local float store under
  `#pragma keep-precision` too.**  `(f = (float)n) - 16777216.0`, with `f` a
  local or a parameter that is not read again, becomes `((float)n) -
  16777216.0` in both modes.  SL does not round the value of an assignment to
  a local or a parameter (measured), so the two are the same value; the pragma
  used to keep the store for nothing.  A store to a global or a vector or
  rotation component, whose value SL does round, is not dropped.
- **Float precision is not kept by default.**  SL evaluates float arithmetic in
  double and rounds at a store, and returns a `float` function's result at
  either width, so a script cannot know the last bits of a value that is not
  exactly a float32.  elslc no longer declines an optimization only to keep
  them: a constant operand of live arithmetic or a return rounds to its float
  literal (`x * (1.0 / 3)` becomes `x * 0.33333334`), a float variable used
  once is replaced by its value, an inlined float parameter needs no
  temporary, a `$inline` float function may hold its result in a float
  variable anywhere, a `float` function's calls are cached whatever it
  returns, and `llList2Float` of a literal list folds.  Output can be smaller
  and can differ from the unoptimized script in those last bits.  Folds that
  reproduce SL exactly (a constant stored into a float, a comparison of two
  constants) are unchanged.  `#pragma keep-precision` keeps the old behaviour.

- **A string concatenation folds only when that makes the script smaller.**
  Each distinct string literal is stored once per script, so folding
  `G + " 1"` into one literal while `G` is still used elsewhere stores the
  long text twice; a constant used bare and in three concatenations grew a
  script by about 90 bytes.  Such a fold is now declined, leaving
  `"..." + " 1"`, and one whose operands are used nowhere else still happens.
  Global initializers always fold.  What the script computes is unchanged.
- **A repeated call to one of your own functions is computed once**, as a
  repeated `llList2String(L, i)` already was, when that makes the script
  smaller.  The function qualifies when its body -- and every function it
  calls -- writes no global, calls only built-ins whose result depends on
  their arguments alone (not `llFrand`, `llGetTime`, `llGetPos`, ...), and is
  not recursive.  One with a loop, a jump or a division by a possible zero is
  cached only from a statement that does nothing else around the call.  If it
  reads a global, nothing between the calls may assign to that global or call
  a function that might.  Under `#pragma keep-precision` a `float` function
  qualifies only when every value it returns is exact as a float32, an integer
  one included, because SL can hand a returned value back unrounded.
  `$noSideEffect` does not make a function qualify -- it promises no effect,
  not the same answer twice -- and `$hasSideEffect` stops it.

### Fixed

- **A local whose declaration a `jump` skips no longer keeps its value between
  calls.**  `integer f(integer n) { if (n & 1) jump skip; integer q = n + 10;
  @skip; return q; }` returns 0 for an odd `n`.  Inlined into a loop it returned
  the value of the pass before, and so did a function that calls itself at its
  end, which is made a loop by default, without any pragma.  Such a function is
  now left a call in both cases; a `$inline` one called from a loop is an error
  (E7004) that names the variable.  Measured in SL.
- **elslsim gives the results Second Life gives in many more cases.**  It was
  compared with SL over some 60,000 expressions, 5,000 random programs and 50
  scripts for events and prims, and what differed was corrected; a miscompile
  could hide behind each of these.  JSON is edited as text (spaces, key order,
  repeated keys and path types are kept as SL keeps them).  A local whose
  declaration a jump skips keeps its value from the last pass of a loop.
  Timer ticks no longer pile up, `changed` is raised for a script's own edits,
  answers to `llSensor` and others come after the handler, library functions
  make the script sleep, and events take a frame each.  Vector and rotation
  arithmetic, and the library's float functions, agree to the bit.  Prim
  parameter lists are checked and clamped as SL does it, link 1 does not exist
  in an unlinked prim, `llListSort` ascends only for `TRUE`, and calls can go
  6250 deep, not 1024.  All of it, and what still differs, is in
  `simulator/SL-Differences.md`.
- **`elslsim --std` refuses source that SL's compiler refuses**: `state` in a
  function outside an `if` or a loop, a declaration as the body of an `if`,
  `ZERO_VECTOR.x`, a string in a vector, the value of a function that returns
  none.  `--std` now applies to the scripts of a world too.
- **Several wrong results from inlining, with `$inline` or `auto-inline`.**
  - `id(a) == id(b)` was folded to TRUE whatever `a` and `b` were, when `id` is
    an inlined function that returns its parameter.
  - A component of an inlined function's parameter could come out as
    `<1,2,3>.x`, which SL refuses.
  - A constant key passed through an inlined function became a string in a list,
    and a constant `NULL_KEY` became true in a condition.
  - In `f(x) + (x = 99)`, where `f` declares an `x` of its own, the call ran
    before the assignment.  `auto-inline` now leaves such a call alone, and
    `$inline` refuses it (E7004), as both did when the names differed.
- **`elide-assignments` no longer drops a store that a jump makes live**: one
  whose later overwrite a jump can skip, or that is read again after a jump
  back.  An early `return` in an inlined function is such a jump.  Nor does it
  drop one that a later argument of the same call overwrites, if an earlier
  argument reads it.
- **A constant vector's component moved into a list no longer names a variable
  that is gone.**  `s = llListReplaceList(s, [u.x], 0, 0)` for a constant `u`
  was emitted with `u.x` after `u` had been dropped.
- **Smaller fixes.**  `-(-2147483648.0)` is not folded as an integer.
  `llGetSubString(k, 0, -1)` of a key is a string, not a key.  `llChar(0xFFFE)`
  and `llChar(0xFFFF)` are U+FFFD in a constant initializer, as they already
  were elsewhere.  A function whose last statement is elided after a block that
  always returns is not reported as missing a return.  A call repeated in
  `$init` no longer stops the compiler with E7035.  An inlined component read
  needs no temporary where a plain one needs none.
- **elslsim gives `(k = "...")` the type of `k`.**  The value of an assignment
  of a string to a key, or a key to a string, kept the type of the right side,
  which a list entry shows.
- **By default a float store is dropped only where it changes no more than the
  last bits.**  SL rounds a value to single precision when it stores it, and a
  value past single precision's range becomes Infinity, a denormal or 0 there
  (measured: a parameter, a local and a list element).
  elslc's default dropped such stores for any value, so `float t = a * 1e30;
  llOwnerSay((string)(t * 1e-30));`, which says `Infinity` in SL for `a =
  1e10`, said `10000000000.000000` once `t` was substituted.  The same went
  for an inlined float parameter (auto-inline and `$inline`) and for
  `llList2Float` of a literal list.  Now the store is dropped only where the
  value stays in range, taking every float the script reads at run time to be
  0 or between 2^-60 and 2^60 in magnitude (see the README's "Run-Time Floats
  Are Assumed to Be of Sane Magnitude"): `x + 1.0`, `x * y`, `x * 0.5` and
  `n / 3.0` still lose their stores, and `a * 1e30`, `t * 1e-30` and a user
  function's result keep them.  A script whose values come near single
  precision's limits can see `Infinity` or 0 where SL would not, or the
  reverse.  On the test corpus no script's output changes.
  `#pragma keep-precision` is unchanged.
- **`integer *= float` is typed float, as in SL.**  elslc took `(i *= f)` for
  an integer, so it accepted `integer k = (i *= f);`, `llAbs(i *= f)`,
  `(i *= f) % 2`, `~(i *= f)` and an integer function returning it, all of
  which SL refuses (measured).  They are now type errors.  `i *= f;` as a
  statement is unchanged: `i` gets the product truncated, as in SL.
- **A function or handler that uses the value of `integer *= float` is left
  as written, with a warning.**  SL compiles such code but stops the function
  or event handler with "Invalid IL code" as soon as it is called, even when
  the use is in a branch never taken; a `float` function that returns the
  value hands back NaN (measured).  elslc dropped a dead use, so the handler
  ran, and the auto-inliner spliced a returned `(i *= f)` into its caller, so
  the caller stopped.  Now each such method is emitted exactly as written, as
  if inside `${ ... }$`, and elslc warns (W9214, W9215).
- **elslsim stops a method that uses the value of `integer *= float`**, with
  SL's "System.InvalidProgramException: Invalid IL code", when it is called,
  and a `float` function returning that value hands back NaN, as SL does
  (measured).  It printed the float product, `10.500000` for `7 * 1.5`.
- **`#pragma keep-precision` keeps the value of a float assignment.**  elslc
  folded a constant right side of a float `=` as a store even where the
  assignment's value was used, so `(a = 1.0 / 3) * 3.0 == 1.0`, which is `1`
  in SL for a local `a`, became `(a = 0.33333334) * 3.0 == 1.0`, which is
  `0`, under the pragma too.  SL rounds the variable, not the value of the
  assignment, when the target is a local variable or a parameter.  Under the
  pragma that fold is now made only where the value is discarded, goes into
  another store, or belongs to a global or a vector or rotation component,
  whose value SL rounds as well.  By default it is still made: it changes only
  the last bits.
- **A float assignment whose value is used no longer folds to an infinity or
  to zero by default.**  `if (a = 1e-30 * 1e-30)`, true in SL for a local
  `a`, was emitted as `if (a = 0)`, and `(a = 1e30 * 1e30) / 1e30` as
  `(a = 1e3000) / 1.0e+30`, an infinity in place of 1e30.  The default rounds
  such a value only where the rounding changes its last bits, as it does for a
  returned constant.
- **elslsim's `llGiveInventory` no longer replaces an item of the same
  name.**  SL keeps the item the prim has and names the new one "NAME 1"
  ("NAME 2" if that is taken too); elslsim replaced the old one, which hid a
  bug that only showed in-world.  Measured in SL with a notecard given into a
  prim that had one of its name.
- **elslsim gives the value of a float assignment the way SL does.**  The
  variable is rounded to float32, but the value of `(a = e)`, `(a += e)`,
  `(a -= e)`, `++a` and `--a` is the unrounded result when `a` is a local
  variable or a parameter, and the rounded one when it is a global or a vector
  or rotation component.  elslsim used to round it for every target, so
  `(a = big + one) - 16777216.0` printed `0.000000` where SL prints
  `1.000000`, and it handed on an integer stored into a global float or a
  component unconverted.  The value of an integer stored into a float is now a
  float too: `(string)(f = 5)` is `5.000000`.  Measured in SL, every form 100
  of 100 times in each of 3 runs.
- **A token the lexer refuses is reported alone.**  An invalid literal, an
  unterminated string, or a misplaced `}$` used to be followed by a second,
  meaningless `syntax error: unexpected $end`.

## v0.11.0 -- 2026-08-27

### Breaking

- **`$switch` no longer captures `$break`.**  `$break` and `$continue` apply to
  the immediately enclosing LOOP (`for`, `do`, `while`) and never to a `$switch`,
  `$ifSwitch` or `$returnSwitch`.  A `$switch` is a Go-style switch: it does not
  fall through, so a case ends by itself and a `$break` written at the end of a
  case says nothing.  Capturing it would buy only the ability to skip the rest of
  a case -- which an `if` already expresses -- and would cost the ability to leave
  the enclosing loop from inside a switch, which eLSL, having no labelled break,
  could then not express at all.

  **v0.10.2 was inconsistent about this**, which is why the change is not uniform.
  A default-only switch already let `$break` reach the loop; a switch with `$case`
  labels, and every `$ifSwitch`, bound it to the switch.  Measured across all
  eight shapes:

  | shape | v0.10.2 | now |
  |---|---|---|
  | `$switch` default-only, in a loop | leaves the loop | unchanged |
  | `$switch` **with `$case`**, in a loop | leaves the **switch** | **leaves the loop** |
  | `$ifSwitch`, in a loop | leaves the **switch** | **leaves the loop** |
  | `$returnSwitch`, in a loop | leaves the loop | unchanged |
  | `$switch` default-only, no loop | E4040 | unchanged |
  | `$switch` **with `$case`**, no loop | **compiled** | **E4040** |
  | `$ifSwitch`, no loop | **compiled** | **E4040** |
  | `$returnSwitch`, no loop | E4040 | unchanged |

  The first of these is a SILENT change -- the script still compiles and does
  something different:

  ```
  for (i = 0; i < 3; ++i) {
      $switch (i) { $case 1: a(); $break; }
      tail();                  // v0.10.2: reached.  now: NOT reached --
  }                            // the $break leaves the for
  ```

  The remedy is to delete the `$break`: the case already ends there.  Keep it only
  where leaving the loop is what you meant, which is now what it says.  A `$break`
  inside a `for`/`do`/`while` inside a case is unaffected -- it belongs to that
  loop, as it always did.

  `E4040`'s text is now `$break not in for, do, or while`; it used to offer
  `$switch` as a fourth option, which was the most confusing thing it could say,
  since the commonest way to reach it is a `$break` sitting in plain sight inside
  a `$switch`.  It names the switch again when the `$break` is in a case -- but
  as the thing to delete, not as a fourth place to jump to; see the diagnostics
  entry below.

  No script in the 1117-file reference corpus writes `$break` inside a `$switch`,
  so the measured blast radius is nil -- but that corpus is one author's.

  The editor tooltip file (`elsl.tips`) and `script/README` described the C rule
  ("exit the enclosing switch or loop") and now describe this one, as
  `Documentation/BNF.md`, `README.md` and `Documentation/OptimizerSafety.md`
  already did.

### Added

- **`#pragma show-size`.**  A script can now ask for the predicted-size
  comment itself: with the pragma set, elslhelper prepends the same
  `// size: ...` line its `--size` flag adds, for just that script.  The
  compiler accepts `show-size`/`-show-size` and reports it in
  `Result.Pragmas`; `elslc --deps` forwards it as a `//# show-size` tool
  line, and the helper collects and strips it like a depend line.  Only a
  transformed upload can carry it -- a passthrough save runs no compiler --
  and the flag still annotates everything.

### Fixed

- **A global variable's cost is now measured for every type, and vector and
  rotation were high by 14 and 17 apiece.**  `cilGlobalTypeCost` had every scalar
  type at 20 on the grounds that integer, float, string and key all measured
  about 19.5, and it said in its own comment that `quaternion` and `list` were
  estimated rather than measured.

  All seven are measured now, by laddering the number of globals of one type and
  fitting the SLOPE, so the figure is the marginal cost of one more global rather
  than an intercept a one-count probe would confuse with the type's
  once-per-script cost:

  | type | counts measured | was | now |
  |---|---|---:|---:|
  | `integer` | 1, 2, 4, 8 | 20 | 16 |
  | `float` | 1, 4 | 20 | 26 |
  | `string` | 4, 8 | 20 | 18 |
  | `key` | 1, 2, 3, 4, 6, 8 | 20 | 24 |
  | `vector` | 1, 2, 3, 4, 6, 8 | 59 | 45 |
  | `rotation` | 1, 4, 8 | 73 | 56 |
  | `list` | 1, 4, 8 | 22 | 20 |

  The scalars are not interchangeable: a `float` field is ten bytes dearer than
  an `integer` one -- `float g;` is 36 against `integer g;` 24, same slot, same
  name length -- and `key` is dearer again.

  A vector ladder read as CORRECT at four globals before this, because the slope
  was 14 too high while the intercept was 48 too low and at n=4 the two cancel.
  Only fitting a slope separated them; every single-count probe on vector globals
  taken before this was measuring the sum of two errors.

  Against 448 byte-exact corpus readings the mean absolute error falls from 207
  to 195 bytes, scripts predicted within 64 bytes rise from 95 to 112, and
  `sample.lsl` improves from 129 bytes over to 97.  Both anchors stay exact.

- **`elslsize` charged parameters per function; the grid charges them per
  distinct signature.**  The whole-script model added 18 for every function
  parameter and 10 for every event parameter, on top of the six `cilParamCost`
  the CIL model already charges.  It now adds nothing per parameter and 10 once
  per distinct parameter signature.

  Two probes settle it.  Both hold the body at `{ integer i; i; }`, both have
  four functions of four parameters -- sixteen parameters either way -- and
  differ only in how many distinct signatures those sixteen make up:

  | probe | signatures | grid |
  |---|---:|---:|
  | four functions, all `(integer, integer, integer, integer)` | 1 | 264 |
  | four functions, four different type orders | 4 | 288 |

  Signature blobs are interned by content, so four functions sharing one cost
  what one costs.  Charging per parameter over-bills a script whose functions
  share shapes by the factor of the sharing, and charging nothing leaves it
  short by one signature per added shape.  A parameterless signature is free --
  one, two, four and eight parameterless functions size exactly -- because every
  script already holds `void()`.

  A fourteen-probe set sized to the byte on the grid, spanning one to eight
  parameters and one to four signatures, has its mean error at 5.0 bytes with
  this term against 14.9 without it, on a 4-byte code quantum.  Both anchors
  stay exact: `trivial.lsl` 3364, `sample.lsl` 29610.

  The value is NOT tuned against the generated corpora.  They hold 3252
  parameter-bearing functions in 2676 distinct signatures -- 1.22 to one -- so a
  per-signature term there is 82% a per-function term, and a value fitted to them
  would re-fit the per-function overcharge this replaces.  That is the blind spot
  recorded in `LOCAL/slfuzz/CODE-HALF.md`.

- **A script pays once for each type it mentions, and `elslsize` charged
  nothing.**  The first `list`, `key`, `vector` or `rotation` anywhere in a
  script costs 32, 48, 48 and 52 bytes; every later use of that type is
  ordinary.  It is the same shape as a library import -- a name the assembly
  carries once -- and `integer`, `float` and `string` are free because every
  script already holds them.

  One parameter of a four-integer signature swapped for each type, body held
  fixed, sized to the byte: `string` 80 (the all-integer baseline), `list` 112,
  `key` 128, `vector` 128, `rotation` 132.  A 28-probe grid over seven types and
  parameter counts of one, two, four and eight reproduces the same four
  constants from its slope.

  Paid ONCE, and parameters and locals share it: a second vector parameter costs
  4 whether it joins the first signature or makes a new one, and adding a vector
  parameter to a script that already has a vector local costs 8 -- just the new
  signature -- against 48 for the first vector anywhere.

  Together with charging signatures by width, this takes the generated corpora
  from 229 of 447 exact to 253 and their mean absolute error from 261 bytes to
  233.  Both anchors stay exact.

- **The whole-script body term counts distinct local signatures, and saturates.**  A
  ladder of scripts holding 0, 1, 2, 4, 8, 16 and 32 DISTINCT generated
  functions -- content per function held fixed, each script's functions a prefix
  of the next -- sized to the byte:

  | functions | 1 | 2 | 4 | 8 | 16 | 32 |
  |---|---:|---:|---:|---:|---:|---:|
  | cost | 259 | 325 | 425 | 469 | 622 | 763 |
  | each | 259 | 162 | 106 | 59 | 39 | 24 |

  The first function costs 259 and the thirty-second about 12.  A flat charge a
  function is wrong at both ends, and wrong where it matters: it over-charged
  exactly the scripts carrying many thin functions, which were 100% of the
  corpus's over-predictions by more than a block.

  It is not a per-function cost, and it is not the compiler sharing code -- it
  does not.  Sixteen near-identical functions emit sixteen full method bodies,
  and cilcost charges that IL correctly, a whole generated body within ONE byte
  per copy.  What does not repeat is the METADATA: those sixteen functions emit
  sixteen `.locals init` directives referencing ONE signature blob when their
  locals are all `(int32)`, and sixteen blobs when the types differ.  So the
  count is DISTINCT LOCAL-VARIABLE SIGNATURES.

  That distinction is what a hand-written test case exposed: sixteen functions
  each holding one `integer` and a long arithmetic expression were predicted a
  block high by a per-callable count and are predicted exactly by this one.

  Over 447 generated scripts with live readings this takes the prediction from
  205 exact to **233 (52%)**, halves the worst case from three blocks to two,
  and leaves it **balanced** -- 113 low against 101 high, from 235 low against
  48 at the start of the week.  Both whole-script anchors now predict their live
  readings exactly, where the flat charge missed the 29K one by a block.

- **Four measured terms that only work together.**  A do-while's temp SHARES the
  integer return-temp pool, a function with any body costs 56 bytes nothing
  charged for, each statement was over-charged by about 1.14, and each parameter
  by 5.3.  Two of those point one way and two the other, which is why every
  earlier attempt to ship one alone moved the prediction backwards.

  The do-while sharing is measured twice on two harnesses: `do { a = a - 1; }
  while (a > 0)` costs 25 bytes over the matching `while` in a bare frame and
  **nothing at all** -- 537 against 537 -- in one that already calls `llAbs`.
  It survives nesting and it is once a method, not once a loop (a second `do`
  costs 68, exactly what a second `while` costs).

  The body and statement terms come from a bisection: sixteen functions of each
  shape against a shared zero-function baseline gave per-function residuals of
  +0.3 at nought statements, +49.2 at six and -53.8 at ninety-six.  Rising then
  falling is neither a rate nor a constant; two opposing terms fit the outer two
  exactly, with a real discontinuity at nought -- an EMPTY body pays none of the
  56.

  Across 447 generated scripts with live readings the prediction goes from 165
  exact to **205**, and -- more usefully -- from one-sided (235 low, 48 high) to
  **centred** (143 low, 99 high).  The small end gains most: scripts under 12K
  go from 9 exact to 27, and their mean error from 488 bytes to 304.

  **This is a trade and not a strict gain.**  The 44 single-feature probes of
  the earlier calibration go from 34 exact to 25, their median residual moving
  from 0 to -111, which says the four terms are not yet exactly right on scripts
  built of one construct repeated.  They are shipped because they are measured
  rather than fitted, because the population they help is ten times larger and
  is what the tool is for, and because `trivial.lsl` still predicts its live
  reading to the byte.

- **An `if`/`else` with both branches returning makes the method migrate.**  The
  model charged 24 bytes for it and it costs about 330: a bare

  ```lsl
  integer f(integer a) { if (a > 0) { return a; } else { return 1; } }
  ```

  measures **424 bytes a copy against 96 modelled**.  The gap is not a constant
  -- three parameters instead of one adds 96 and three locals add 107 -- which
  is the signature of a migrating frame, and a method that already migrates
  (one holding a loop) was priced right all along.  So the rule is
  `migrates = HasCalls || HasLoop || ReturningIfElse`, with the 24 kept on top.

  BOTH branches, which is narrower than the model used to test.  A then that
  returns beside an else that assigns needs neither term (88 measured, 84
  modelled) and used to be over-charged.

  Six shapes measured live now agree within 22 bytes where the worst was 328.

- **A component store is a read-modify-write, and cost about a third of what it
  should.**  `v.x = f` fell through the lvalue test in `binopCost` and was
  charged a flat 5 bytes with its base never costed at all.  Measured live: a
  local vector's component store is **14** bytes and a global's **22**, the same
  8-byte margin a global access carries everywhere else in the model.

  It is a read-modify-write of the whole vector -- load it, replace one
  component, write it back -- which is why it is dearer than a plain store.

  On the generated corpus that contains component stores this took the exact
  predictions from 15 of 127 to **37**, the mean error from 761 bytes to 471,
  and the worst case from four blocks to two.

- **A frame's local slots cost a staircase, not a rate.**  The whole-script term
  is `4*ceil((k-1)/4)` per frame -- the same 4-byte sawtooth C89 measured -- and
  not one byte a local.  The two agree at k = 4, 8 and 40, which is what a
  ladder measured at those counts reads, and differ by up to three bytes in
  between; a script may hold fifty frames and most of them are small.  Byte-exact
  readings: one local costs 0 and two cost 4.

- **Four prices in the CIL cost model, each measured to the byte.**  Generated
  scripts read consistently higher than the model said; pricing constructs one
  at a time found where:

  | | was | now |
  |---|---:|---:|
  | `while` / `for` back-edge | 31 | 30 |
  | `do`-`while` back-edge | 38 | 37 |
  | a method holding any `do`-`while` | 0 | **+36 once** |
  | a local slot (script-level term) | 0 | **+1** |

  The two back-edges were a byte dear.  A single loop could not show it -- the
  4-byte `BodySize` quantum absorbs a 1-byte change in `CodeSize`, which is why
  the 2026-06-02 autobench of one loop did not -- but forty of them do.

  A `do`-`while` also makes its method hold one migratable temp, **once per
  method rather than per loop**, worth 36 bytes.  A statement-marginal
  measurement of `do` against `while` sees only the 2-byte instruction
  difference and never this.  It is not in the C89 slot pool: an int local
  already in the frame does not absorb it, so it takes no two-slot discount.

  A local slot costs one byte the model did not charge -- four, eight and forty
  of them agree, and so do floats.  It is levied in `script.SLMemory` rather
  than in `varDeclCost`, because `CILFunctionCost.RuntimeBytes` is autobench's
  copy cost and drives auto-inline: the calibration row
  `foo_000(){ integer a; b; c; d; }` is exact at 47 with no margin, and moving
  it would have made it 51.  Same reasoning as the parameter term.

  Against 383 generated scripts run live, `elslsize` now predicts **137 exactly
  against 36 before**, and the mean error halves (632 -> 300 bytes on the first
  corpus).  The heap half stays exact on every one.  `trivial.lsl` and the
  obfuscated 29K sample still predict their live readings exactly.

  Measured by Grok; reviewed, reproduced and committed here.

### Added

- **`elslhelper --size` writes the script's size into the script.**  One comment
  line at the top of every upload:

      // size: 29,610 of 65,536 bytes at start (45%, +/- one 512-byte block)

  It is `llGetUsedMemory()` as the script will read it at the top of
  `state_entry`, so a developer watching a script grow can see the number climb
  and how much of the 64 KiB is left, without adding a probe and running it.

  The comment costs the script nothing -- Second Life's compiler drops comments
  before it counts anything -- so it cannot change the number it reports, and
  there is a test that keeps that true.  It replaces itself rather than stacking,
  so copying an uploaded script back into the editor is safe.  Sizing is
  best-effort: a script that will not size is uploaded unannotated rather than
  not uploaded, because getting the code to the viewer is the job.

  The figure is worth about a block, and says so.  Measured against 448 scripts
  sized to the byte on the grid, it lands inside one 512-byte block on 437 of
  them.  It is also the size AT START and not a budget -- the stack and anything
  allocated at run time come out of the same 64 KiB -- which is why the line says
  "at start".  Over the limit it says so loudly, because a script that will not
  fit does not fail to compile; it throws when an allocation is refused.

- **Two list globals naming the same string literal share it; a scalar never
  does.**  The heap model used to intern a literal only within one list, because
  that was the only scope interning had been measured over.  Planting one
  literal in two globals in each of the three possible shapes, across 127
  generated scripts, settles it:

  | the literal is named by | strings on the heap |
  |---|---|
  | two lists | **one** |
  | a scalar and a list | two |
  | two scalars | two |

  So the interning spans every LIST global in a script and stops there: a scalar
  string global always keeps its own copy.  Sharing between two lists measured
  exactly the string's cost -- 174 bytes for an 80-character literal, which is
  the 14 + 2 a character a scalar string pays.

  Both generated corpora were re-run live afterwards: 256 scripts, every one of
  them ran, and the heap half of the prediction is exact on **all 256** -- the
  corpus that shares nothing, which did not regress, and the one built to force
  sharing, which was exact on 95 of 127 before.

- **A global list's heap is modeled exactly.**  A list is a backing array
  allocated at a CAPACITY -- the next power of two at or above its length,
  floored at four -- plus one boxed object per value-typed element:

  | element | box | so N of them cost |
  |---|---:|---|
  | integer, float | 12 | `4*cap(N) + 12N` |
  | vector | 20 | `4*cap(N) + 20N` |
  | rotation | 24 | `4*cap(N) + 24N` |
  | string, key | 0 | `4*cap(N) +` 14 + 2/char per DISTINCT value |

  A string or key element is already a reference and is not boxed: it costs its
  cell, and the string once per distinct value in the list -- sixteen copies of
  one literal cost one string, sixteen distinct literals cost sixteen.

  The capacity is why one integer in a list costs the same as four, and why the
  fifth costs 28 where the fourth cost 12.  The previous model charged a flat 17
  an element, fitted to the single probe `list g = [1, 2, 3];`; it was low for
  every element type and low by 4, 8 or 12 on every short list.

  Measured on ladders of list length from 0 to 128, one element type each: the
  rule reproduces 128 of 129 live readings exactly.  Run against 127 randomly
  generated scripts it makes the heap half of the prediction **exact on every
  one** -- previously 35 of them were wrong.  Every remaining byte of error in
  `elslsize` is now in the code half.

- **`elslsize` predicts what `llGetUsedMemory()` will report.**  A new command,
  and the `codesize` package behind it, break a script down into the memory each
  global variable, user-defined function and event handler occupies, then add
  the per-script overhead and the heap to predict the reading itself.

  ```
  $ elslsize trivial.lsl
  ...
     362  code, by element
       0  globals, measured
    2407  per-script overhead
    ----
    2769  code

    3072  code in 6 blocks of 512
     292  heap (292 base + 0 globals)
    ----
    3364  llGetUsedMemory
  ```

  That script reads 3364 in world.

  A script with globals shows TWO figures for them, and they are different on
  purpose.  The `Globals:` section itemizes what each declaration costs by the
  element model -- useful for "which global is expensive" -- but that model was
  superseded for globals by the whole-declaration one below, so its subtotal is
  labelled `globals, by element` and does NOT feed the total.  The figure that
  does is `globals, measured`.  The three lines over the rule always sum to
  `code`.

  A reading has two halves and they behave differently:

  ```
  llGetUsedMemory() = 512 * ceil(code_bytes / 512) + heap_bytes
  ```

  Code is allocated in 512-byte blocks and the heap the globals occupy is not,
  which is why one integer global moves a reading by exactly eight bytes and a
  small function often moves it by nothing at all.

  The element figures come from the CIL cost model the optimizer already uses.
  What that model never charged for -- because it is calibrated on differences
  between scripts, and this cancels in every difference -- is about 2429 bytes
  of per-script assembly, a reference per distinct library function, and small
  per-parameter and per-call-argument terms.  It also charged a 500-byte global
  section base the grid does not charge at all.  All of it was measured live
  with a padding-crossing search that reads a script's compiled size to the byte;
  [Documentation/SLMemoryModel.md](Documentation/SLMemoryModel.md) has every
  figure, including the dozen constructs that measured at **zero** and the
  evaluation-stack spill hypothesis the measurements refuted.

  Against 46 live readings -- 44 probes plus two whole scripts the constants were
  not fitted to -- the prediction is exact on 36 and one block out on 10, never
  more.

  `--sort` orders each section largest first, `--summary` keeps the subtotals,
  `--json` emits the breakdown for a script to read, and `-` reads standard
  input.

  The heap a script allocates once it RUNS is still not predicted: the answer is
  the reading at the top of `state_entry`.

- **`--pp` now prints the literal you wrote.**  Pretty-print mode reformats its
  input without translating it, and it used to normalize every literal on the way
  out: `0x80000` came back as `524288`, `.5` as `0.5`, `1e3` as `1000.0`,
  `` `hello` `` as `"hello"`, an escape expanded, a raw tab respelled `\t`, a
  string literal spanning two lines rejoined with `\n`.  The token now carries the
  exact source excerpt it was scanned from and the literal nodes print it back.

  ```lsl
  integer chan = 0x80000;    float scale = 1.6;    string s = `hello`;
  ```

  comes back out exactly as written, where every other mode still prints
  `524288`, `1.60000002` and `"hello"`.

  **Nothing else changes.**  The spelling is dropped at the start of translation,
  so `--noopt`, `--std` and the default optimizing compile emit the byte-identical
  output they emitted before -- verified over both corpora, 341 scripts, in both
  modes.

  The two shapes the LEXER used to lower are kept whole as well.  A `%"..."`
  **formatted string** was expanded during the scan into `("a" + (string)x +
  "b")`, and under `#pragma escapes` a literal holding a **tab or CR escape**
  (`"col\x09sep"`) was split around an `llChar(9)` call; either way `--pp`
  printed the expansion, which is a translation and not a reformat.  Under
  `--pp` the lexer no longer lowers them:

  ```lsl
  string s = %"a%{x}b";      string t = "col\x09sep";
  ```

  Both come back exactly as written, including a `%{...}` holding a nested
  string literal or spanning two lines.  Every other mode emits the same
  expansion it always did.  One thing to know when recompiling pretty-printed
  output: `--pp` cannot write a `#pragma` line back, so a script using `#pragma
  escapes` needs the pragma supplied again -- true of the escapes that stay
  inside a literal too, and not new.

  A **raw newline**, a CRLF and a backslash continuation inside a string literal
  are kept as well.  They were normalized to `\n` when this landed, and see the
  indenter fix below for why.

  One diagnostic improves with it: a `$const` redeclared with a different value
  (`E1040`/`E1041`) is issued during the parse, so it now quotes the author's
  spelling -- `const A changed value from 0x10 to 0x20` rather than `from 16 to
  32`.

- **A `$break` in a `$case` is now diagnosed both ways** (C65).  Since `$switch`
  stopped capturing `$break`, the C idiom has two outcomes and neither said
  enough:

  ```
  $switch (x) {
      $case 1: llOwnerSay("one"); $break;
  }
  ```

  With no loop around it, `E4040` said `$break not in for, do, or while` -- true,
  and it sent the author looking for a `for` they never wrote.  It now names the
  keyword they DID write and what to do about it:

  ```
  t.lsl:4:36 E4040: $break not in for, do, or while; the $switch around it
  does not capture $break -- a case ends by itself, so delete the $break
  ```

  `$ifSwitch` and `$returnSwitch` are named as themselves.

  With a loop around it the same `$break` compiled SILENTLY and left the loop,
  which is the dangerous half -- a C reader sees a switch and gets a loop exit.
  That now warns:

  ```
  W9208: t.lsl:6: this $break is in a case of the $switch around it, so it
  leaves the enclosing loop, not the $switch -- a case ends by itself, so
  delete the $break unless leaving the loop is what you meant
  ```

  Leaving the loop is legitimate and has no other spelling (eLSL has no labelled
  break), so `#pragma no-warn` silences it like any other warning.  A `$break`
  inside a `for`/`do`/`while` NESTED in a case belongs to that loop and says
  nothing, in either shape; a `$switch` inside a `$switch` reports once, naming
  the inner one.  `$continue` is unchanged: `E4007` needs no such remedy, since
  deleting a `$continue` is not what its author meant.

  Nothing about binding changed, and no emitted byte moves: the reference corpus
  compiles to identical output, and none of its 12 `break`s is in a case.

- **`elslrund`**, a daemon that runs LSL for programs that want LSL run, using
  the simulator and no grid at all.  It answers `script.v1`
  (`proto/script.proto` in the slgo repository), which is the seam `autobench`
  and `automate` are written against, so

  ```
  elslrund --addr=127.0.0.1:9701 &
  automate --backend=127.0.0.1:9701 script.lsl
  ```

  runs those programs against an interpreter in this process: no login, no
  region time, nothing anybody can see -- and eLSL source works, which is one
  thing this backend can do that Second Life cannot.

  What it can and cannot do is answered honestly by `Health`, because a caller
  believes what it is told there.  It compiles, it runs, it reports run-time
  faults, and an object keeps what a script left in it between runs of a lease
  (through the prim's linkset data, which is how a benchmark's base reading
  travels).  It has **no memory model**: `llGetUsedMemory` is the constant 4096
  whatever the script, so `out_of_memory` is false and a benchmark measuring
  bytecode size gets real transcripts, real timings, and a size of zero.

  `make elslrund` builds it.  Not part of `make all`, and a module of its own:
  it needs gRPC and a checkout of slgo, and eLSL itself needs neither.

- **The simulator can be stopped mid-script.**  `Sim.Abort` abandons a run at
  its next statement, from any goroutine, and `Sim.Aborted` says whether a run
  ended that way.  `Sim.Stop` only ever took effect between events, which is no
  answer to the script that most needs stopping: `while (TRUE);` never finishes
  the event it is in, so anything driving the simulator on somebody else's
  deadline could only leak the goroutine.

  Costs one atomic load per statement and per turn of a loop.  Nothing changes
  for a run nobody aborts.

- **Unbounded recursion is a run-time error rather than the end of the
  process.**  A runaway loop merely hangs; a runaway recursion exhausted the
  Go stack, and that is a fatal runtime error no `recover()` can catch, so

  ```
  integer f(integer n) { return f(n + 1); }
  ```

  killed anything embedding the simulator outright.  Measured, by sending
  exactly that to `elslrund`, which died and took every other caller's run
  with it.  A call more than 1024 frames deep now raises `call stack too deep`,
  which is what Second Life reports as a Stack-Heap Collision.

  1024 is a guard rail and not a model of SL's limit.  It is far past anything
  a real script does, and it is where the cost of stopping is still small:
  unwinding through the interpreter's recover sites is quadratic in the depth
  -- 38ms at 512 frames, 172ms at 1024, 2.6s at 4096.

  Note that the optimizer rewrites a self tail call into a `jump` loop, so an
  optimized script hits the loop case and not this one.

- **A block with no labels in it no longer wraps every statement in a deferred
  recover.**  The recover was there to catch a `jump` to a label in that block,
  and a block with no labels has none to catch.  Most blocks have no labels, so
  most scripts stop paying for it; and a panic travelling a long way used to
  pay for each of those closures on the way out, which is most of why deep
  unwinding was so slow.

- **`$Inf` and `$NaN`**, spellings for the two float values LSL can hold and
  standard LSL cannot write down.  Both work anywhere a float literal does,
  **including a global initializer**; `-$Inf` is negative infinity and folds
  exactly.  Both are refused in standard mode, like every other `$` keyword.

  ```
  float LIMIT   = $Inf;
  float NOT_SET = $NaN;            // a sentinel no real reading can collide with
  if (NOT_SET != NOT_SET) ...      // the standard LSL NaN test
  ```

  Before this there were two spellings and both were folklore: `1e3000`, which
  reads like a typo, and `(float)"nan"`, which SL's global grammar refuses
  outright.

  `$Inf` is a plain float literal and emits `1e3000` (measured live: SL saturates
  the overflowing exponent to `+Infinity`), in a global initializer and in a
  function body alike -- see the infinity entry under Changed below.  `$NaN`
  cannot be a literal, because LSL has no NaN literal anywhere, so it is an alias
  for one global elslc declares and assigns at the top of `default`'s
  `state_entry`, ordered ahead of every initializer that reads it.  If `default`
  has no `state_entry`, one is synthesized.

  It costs nothing when unused: a script that does not write `$NaN` emits exactly
  the bytes it did before, in every mode, and one whose every use is elided loses
  the global with them.  In a script that DOES use `$NaN` the name `__NaN` is the
  compiler's -- declaring or assigning it is an error, since either would change
  what every `$NaN` means -- and elsewhere it stays an ordinary identifier.

  Two consequences worth knowing.  `$NaN` does not constant-fold, deliberately: a
  folded NaN would land back in a global initializer, which is the text SL will
  not compile, so `(string)$NaN` emits a cast rather than `"NaN"`.  And `--pp`
  refuses a script using `$NaN` rather than printing a global nothing declares;
  use `--noopt`.

  `E3034`, which refuses a hand-written `float f = (float)"nan";`, still refuses
  it -- the emitted text really is a syntax error in SL -- but now names `$NaN` as
  the remedy instead of telling the author to restructure the script.

### Fixed

- **`--pp` no longer refuses a script over a lowering the optimizer performs**
  (C86).  The guard that checks `--pp` output re-parsed it with `no-optimize`
  forced on, as it does for every other compile -- where the rule exists so that
  the optimizer never re-runs on its own output.  `--pp` does not translate, so
  it produces no optimizer output and the rule bought nothing; what it cost was
  the eLSL whose lowering IS the optimizer's.  A `$stencil` argument that a
  constant fold makes well-typed came back as `E2005: float && integer: invalid
  type combination`, and `$error`, which the optimizer is expected to elide, as
  `E4006: $error requires optimization`.  Both name real answers to a question
  the guard should not have asked: the scripts compile cleanly.  `--pp` now
  re-checks its output the way that program is actually compiled, with the
  optimizer.  Two of the 341 corpus scripts failed `--pp` outright that way --
  exit 1, no output at all -- and both now pretty-print and recompile to the
  same bytes as the source.

- **A failed re-parse no longer names a construct that is correct** (T35).  When
  `#pragma verify-output` finds the emitted text invalid, it re-emits the program
  annotated with `#path`/`#line` directives and re-parses that, so the fault can
  be attributed to the source line that produced it.  Those errors were then
  preferred over the real ones whenever there were ANY of them -- including when
  the annotation had broken the text itself.  `$enum` and `$struct` are
  newline-delimited, so a `#line` directive inside a member list ENDS the list,
  and a script with a correct `$enum` and one bad call was refused like this:

  ```
  mis.elsl:4:0 internal error: generated code failed to re-parse:
                syntax error: unexpected '=', expecting ')'
  ```

  Line 4 is inside the `$enum`, and the `$enum` is fine; the fault was a call to
  an undefined function on the last line, which the compiler had already found
  and then discarded.  The attributed errors are now kept only when they
  REPRODUCE that failure -- same codes, same messages, positions aside.  When
  they do not, the real messages are reported with a generated-text position and
  an `E7043` note saying the position is not a source line.  On the corpus this
  is 12 of the 341 compiling scripts, every one of them a `--pp` compile that was
  being told about an `enum` in a header instead of about its own fault.

- **`--pp` no longer blames elslc for a fault in your script** (T24).  `--pp`
  does not type-check its input -- it does not translate, so the checks Translate
  runs never see the input -- but it forces the output guard on, and the guard
  runs those checks over the EMITTED text.  A typo therefore came back as
  `internal error: generated code failed to re-parse: llGetListLerngth:
  undefined`, blaming the compiler and inviting a bug report.  Under `--pp` the
  wording now names both possibilities, because at that point elslc genuinely
  cannot tell them apart:

  ```
  --pp does not type-check its input, so this is a fault in your script or in
  elslc; the emitted text does not compile: llGetListLerngth: undefined
  ```

  Every other mode is unchanged: a translating compile checks the input before it
  emits anything, so a re-parse failure there really is an internal error and
  still says so.

- **The emitter's indenter can see a string literal** (C85).  A nested body is
  indented by rendering it and then prefixing every line of the resulting text,
  and the prefixing split on `\n` and nothing else.  A raw newline inside a
  string literal therefore came back with the block's indentation inserted after
  it -- `llOwnerSay("p<newline>q")` in a `state_entry` emitting the string
  `"p<newline>` plus eight spaces plus `q"`, a different program.  `#pragma
  verify-output` could not catch it, because the result is valid LSL that
  re-parses cleanly.

  Nothing shipped wrong: no mode emitted a raw newline inside a literal, so the
  defect had nothing to bite on.  It is fixed rather than left latent because a
  raw newline was one change away in any direction -- and the change that would
  have reached it, `--pp` keeping the author's literal, is in this same release.
  `--pp` now prints a multi-line string literal with the author's line breaks
  intact.  Every other mode is byte-for-byte unchanged over both corpora.

  The scan learned one thing more when `--pp` stopped lowering a `%"..."`
  formatted string, because such a literal can now be EMITTED and its quotes do
  not come in pairs: in `%"a%{"p<newline>q"}c"` the quotes around the
  interpolated literal flip a quote-counting scan, so the newline inside it was
  read as a line start and the indentation went into that string's value -- the
  same defect, one nesting level down, and found by testing for it.  The scan
  now tracks a formatted string and its `%{...}` interpolations, and adds
  nothing anywhere inside one.

- **`-<1,2,3>` is a constant.**  Unary minus over a vector or rotation literal
  folds componentwise now.  The constant evaluators only ever negated a scalar,
  so the shape folded nowhere: a `$const` kept the minus in source form, a
  global initializer was hoisted into `state_entry` as though it were not
  constant, and a `$stencil` formal was refused outright -- although
  Stencil-Design.md 3.3 promises an argument the constant rules of a `$const`.
  All three agree now, and so does the same expression written inside a larger
  one.

  ```lsl
  $stencil d(vector .col = <1,1,1>) ...
  d(Magic, -<1.0, 2.0, 3.0>);   // was E4058; binds, and stamps <-1.0, -2.0, -3.0>
  vector g = -<0.0, 1.0, 2.0>;  // was hoisted into state_entry; is a literal
  ```

  The fold keeps the SIGN OF ZERO, which is what makes it delicate: `-<0,1,2>`
  has a negative-zero x component, and SL distinguishes that from `+0.0` two
  ways -- `(string)` prints `-0.00000`, and `llAtan2(-0.0, -1)` is `-3.141593`
  where `llAtan2(0.0, -1)` is `3.141593`, so the sign reaches a computed value
  and not only a printed one.  `==` and `llListFindList` are blind to it.  The
  negation is therefore applied to the float value, never to the integer
  spelling a component may be written with, since negating the integer `0` of
  `<0,1,2>` would give `+0.0`.  Componentwise negation, the negative zero, and
  the rotation form were all measured in world.

- **A negative zero is spelled like every other negative float.**  In a
  function body a negative float is emitted as `((float)-x)`, one Mono byte
  cheaper than `-x`, but the test was `f.Val < 0` -- false for `-0.0` -- so a
  negative zero fell through to the plain spelling and paid the byte.
  `math.Signbit` is the test now, as the NaN case beside it already used.  The
  cast preserves the sign, verified in world rather than assumed:
  `((float)-0.0)` prints `-0.000000` through `(string)` and `llList2CSV`, and
  `llAtan2` against it is `-3.141593`.  A global initializer keeps the plain
  spelling, because a cast is a syntax error there.

- **`#pragma print-call-tree` prints one order.**  The tree is sorted
  case-insensitively, so two functions differing only in case compare EQUAL, and
  the tie was settled by the order the names came out of a map -- different on
  every run.  A script holding both `H` and `h` produced two different call
  trees, and since the tree is emitted into the script as comments, two compiles
  of one source shipped different bytes.  Three files in the 1117-file reference
  corpus did this.  Names are collected sorted now and the sort is stable, so
  the tie falls to byte order, and the compiled code was never affected.

- **rc-file `unknown directive` diagnostics come out in the file's order** --
  sorted, rather than in a per-run rotation of however the directives happened
  to sit in a map.  `Result.Pragmas`, an exported field that had the same
  problem and no consumer that had noticed yet, is sorted for the same reason.

- **A comment no longer moves the column every diagnostic on that line
  reports**, and a `//@` line below a comment is no longer eaten.  The lexer
  skips a comment by jumping over it rather than reading it character by
  character, and it then recomputed the column from the whole file -- which is
  the column at EOF, 1 for any file ending in a newline:

  ```lsl
  /* c */ integer x = "a";     // was reported at column 2, is at column 8
  ```

  Two things followed from it.  Every diagnostic on a line holding a comment
  was short by the width of everything before it, which is long-standing and
  affects `E1005`, `E1037`, `E3005` and `E4040` alike.  And the test for a
  magic `//@` line is "the column is 2 once `//` has been read", so after the
  first `//` comment in a file no `//@` line was recognised: it was skipped as
  an ordinary comment and dropped from the output.  That is exactly what a `-c`
  compile produces -- the original source as a block of `//` lines -- so a
  magic line below it did not survive the next compile.  26 of the 618
  reference-corpus scripts get a `//@` line back; nothing else in their emitted
  code changes.

- **A raw CR in a string literal no longer moves the column of the diagnostics
  after it on that line.**  The sibling of the entry above, in the code that
  keeps a CR as a character rather than a line ending (C56): undoing the line
  the fold counted has to put back a column too, and the column it put back was
  computed by the same search that counts the newline it finds, so it was one
  too many on every line of a file but the first:

  ```lsl
  string s = "a<CR>b"; integer x = "a";   // was reported at column 19, is at 18
  ```

  Recomputing from the buffer was the deeper error, since the fold leaves a
  `\n` behind for every kept CR: a second CR in the same literal measured its
  column from the first, and a line carrying two such literals came out
  fourteen columns short.  The column is now the one the CR itself was read
  from.  Diagnostics only -- no emitted byte changes, in the reference corpus
  or anywhere else -- and it applies to a string literal, a character constant
  and a `` ` `` format string alike.

- **`--elides` no longer crashes on a source that does not parse.**  A failed
  parse produces no script, and the elides report walked it anyway, so

  ```sh
  elslc --elides -e broken.lsl
  ```

  printed the syntax error and then a Go stack trace.  `-e` is what reached it:
  without it the fatal error returns first.  The report is now skipped when
  there is no script, and the diagnostics print as they always did.  86 of the
  reference corpus's files -- every one that does not parse standalone --
  reproduced it.

- **`$inline` or `$no_inline` on a bodyless function no longer crashes the
  compiler.**  Both attributes may be written in front of any global function,
  but two of the forms have no body -- a forward declaration and
  `$getPrimNames` -- and the parser wrote the attribute through the function it
  assumed was there:

  ```lsl
  $inline f(integer n);             // was: a Go stack trace, no diagnostic
  f(integer n) { llOwnerSay((string)n); }
  ```

  It is now refused with `E4069`, naming the attribute and pointing at the
  definition.  The attribute is not carried over to a definition further down:
  it says how a BODY is compiled, and eLSL needs no forward declaration to call
  a function defined later, so the documented use of the bodyless form is
  announcing a built-in elslc does not know about -- which has no definition to
  carry it to and could not be inlined if it did.  A plain forward declaration,
  and either attribute on a definition, are unaffected.

- **A statement that can stop the script, or never finish, is no longer deleted
  as dead.**  A bare expression statement is removed when nothing consumes its
  value and evaluating it does nothing.  Two things that DO something were not
  counted:

  ```lsl
  integer z = llGetUnixTime() - llGetUnixTime();
  100 / z;                          // was: deleted.  now: kept
  hang() { while (TRUE) { } }
  ...  hang();                      // was: deleted.  now: kept
  ```

  Division by zero is a runtime error in SL -- for floats as well as integers,
  and only an infinite RESULT is harmless -- so the script stops at `100 / z`.
  Deleting the statement let it carry on into code it could never have reached.
  The same held for a call to a function that cannot return.

  A `/` or `%` is now kept unless the divisor is provably non-zero (a non-zero
  constant, or a `vector`/`rotation` divisor, neither of which can fault), and a
  loop whose condition is a constant true counts as an effect.  Compiling all
  348 scripts in the test corpus produced byte-identical output, so this costs
  nothing in practice.

  Not changed, and deliberately: a busy-wait whose end the compiler cannot see
  -- `while (llGetTime() < 5.0) { }` -- is still removed.  eLSL does not model
  elapsed time as observable.  The reasoning is written down in
  `Documentation/OptimizerSafety.md` section 16.

- **`#pragma auto-inline` no longer miscompiles mutual recursion.**  A function
  that can reach itself through the call graph -- `f` calls `g` calls `f`, or
  any longer cycle -- was inlined as if it were an ordinary helper, and the
  expansion silently lost an argument:

  ```lsl
  #pragma auto-inline
  integer total;
  f(integer n);
  g(integer n) { total = total + n; f(n - 1); }
  f(integer n) { if (n <= 0) return; g(n); }
  default { state_entry() { f(4); llOwnerSay((string)total); } }

  was:  14        // the recursion runs one level too many
  now:  10        // 4 + 3 + 2 + 1
  ```

  Cut down to two statements the same cycle compiled to
  `total = total + 3; @ L; total = total + 3; jump L;` -- a script that never
  returns from its event.  Direct self-recursion was already refused; only the
  cycle through a second function got through.

  Such a call is now not inlined at all, and a `$inline` written on a function
  in a cycle is refused with a message that says so rather than claiming the
  function "is recursive", which named a call the author could not find in it.
  `#pragma show-inlines` lists the functions skipped for this reason.  Nothing
  else changes: a chain of calls with no way back to its own caller inlines
  exactly as before.

- **A negated infinity no longer emits `--1e3000`, which SL will not compile.**
  Printing an infinity as a literal in a function body (see the entry under
  Changed) gave a negative infinity a spelling that starts with `-`, and a
  unary minus is printed flush against its operand, so the two pasted into a
  decrement token:

  ```
  float ninf = -1.0e40;
  llOwnerSay(llList2CSV([-ninf, 1.0]));

  was:  llList2CSV((list)(--1e3000) + 1.0)     // rejected by SL, and by elslc
  now:  llList2CSV((list)(-((float)-1e3000)) + 1.0)
  ```

  Plain standard LSL reached it -- no eLSL feature involved -- in an
  initializer, a `return`, a call argument, an `if`/`while`/`for` condition and a
  list element, and it shipped at exit 0 because the re-parse self-check is on in
  the test suite and off in the CLI.  No corpus script produced the shape, so it
  is rare; the failure mode is that the script cannot be uploaded at all.

  A negative infinity in a function body is now `((float)-1e3000)`, the same
  cast-and-parens form the printer already used for every other negative float
  there.  It is a Mono byte CHEAPER than the bare literal, so the fix costs
  nothing at runtime.  Global initializers are unchanged: a cast is a syntax
  error there, and no unary minus can reach a float constant in that position.

  A prefix operator now also parenthesizes any operand whose first byte would
  paste onto it, rather than only a nested negation, so a future change to how
  some constant is spelled cannot bring this back.

- **`--attribute` and `--cxref` output is reproducible.**  A builtin constant is
  substituted from a buffer elslc synthesizes, and the buffer was built by
  ranging over a map, so each constant landed on a different line of it on every
  run and the `#line` `--attribute` printed for a substituted constant changed
  between two compiles of the same source.  Neither flag could be diffed against
  a stored copy, which is what they are for.

  `--cxref` was affected as heavily: it prints a builtin's origin
  (`llEmail_0[1] $side effects$:300:1`) and listed the builtins in the order
  they were registered, which was map order -- 494 of the 533 lines a one-line
  script produces changed place between two runs, and 170 of the 348 files in
  the reference corpus were nondeterministic.  Both are 0 now.  A normal compile
  was never affected: no diagnostic prints a builtin's synthesized position.

- **E3005 "two default cases" points at the second `$default`.**  It reported
  at the switch body's `{`, on a column that was not computed at all -- a
  `$case`/`$default` took its position from the empty production that opens its
  scope, so the column held whatever an unrelated parser reduce had last left in
  that stack slot:

  ```
  was:  t.lsl:5:12 E3005: two default cases     // the '{' of the switch body
  now:  t.lsl:10:12 E3005: two default cases    // the duplicate $default
  ```

  Every other diagnostic reported at a case moves with it, and so does the
  `#line` `--attribute` prints for the case: a case body is lowered to an `if`
  and a block stamped with the case's position, so every case in every switch
  used to be attributed to the switch body's `{` and is now attributed to its
  own `$case` or `$default` line.  `--attribute` output therefore changed for
  every script containing a switch.

- **A diagnostic about `$NaN` now says `$NaN`.**  `$NaN` is an alias for a
  global elslc declares, and a message raised against the substituted read
  quoted that global rather than the spelling in the source:

  ```
  was:  t.lsl:1:13 E0008: consts must be constants: __NaN is a variable
  now:  t.lsl:1:13 E0008: consts must be constants: $NaN is a variable
  ```

  The same held for `call of non-function`, `jump target ... is not a label`,
  and anything else that quotes an identifier.  The refusals are unchanged.
  E1058 and E4066 are about the two spellings naming one variable and still
  print both.

  Each site now asks for the spelling, and the answer is decided by which
  variable the name resolves to.  The first version of this decided it by
  looking for the text `__NaN` in the finished message, which cannot tell the
  alias from the author's own words, and so rewrote things that were not the
  alias at all -- a string literal, an `#include` name, a directory in the path
  of the file being compiled, and, worst, a global of that name the author
  really did declare:

  ```lsl
  float g = $NaN;
  float __NaN;      // E1043 said "redeclaration of float $NaN", citing line 1
  ```

  which named a variable no line of the script declares, and left the author
  nothing to act on.  It also made the spelling depend on statement order.  All
  of that is gone; the reports above are unchanged.  `#pragma show-elides` now
  names `$NaN` too -- it never went through the message rewrite at all.

- **A `$const` initialized from `$NaN` now says why, and what to write
  instead.**  The refusal is unchanged and correct; the message stated a rule
  and not a reason, and "is a variable" is true of the lowering rather than of
  anything the author wrote:

  ```
  was:  t.lsl:1:13 E0008: consts must be constants: $NaN is a variable
  now:  t.lsl:1:13 E0008: consts must be constants: $NaN is a variable -- LSL has
        no NaN literal for a $const to expand to; write float X = $NaN; instead
  ```

  The reason is spelling, not timing.  `$const OK = $Inf;` compiles: an infinity
  HAS a literal form, `1e3000`, and a `$const` expands to it.  NaN has none in
  any position -- which is what E3034 refuses from the other side -- so there is
  nothing for the expansion to be.  A `float`, global or local, takes `$NaN` and
  is assigned at `state_entry`.

  Only a bare `$NaN` initializer gets the clause.  In `$NaN + 1.0`, or
  `llGetTime() + $NaN`, the `$NaN` need not be why the expression is not
  constant, so naming it as the cause could be wrong and those keep the plain
  message.  The `?=` form (E0009) gains the clause too, and with it the `$NaN`
  spelling: it was the one `$const` site the fix above missed, and it still
  printed `__NaN`.

- **A `$break` inside a loop inside a `$switch` case now belongs to that loop.**
  It used to jump out of the whole switch, silently skipping any code after the
  loop but still inside the case:

  ```
  $switch (x) {
    $case 1: { for (...) { if (...) $break; }  done(); }
  }                                         // done() was never reached
  ```

  Present in v0.10.2 and every release before it.  No script in the corpus writes
  `$break` inside a `$switch`, so the practical blast radius is nil, but the
  wrong-output shape was real.

- **`state two;` with no state in the file is reported.**  `CheckStates`
  returned early when a script declared no states at all, so whether E1025
  ("state two is not defined") was reported depended on whether the file
  happened to also declare a `default` state.  A file that is nothing but
  `f() { state two; }` came back from the library with no error, no warning and
  a compiled script.  An empty state table means nothing is defined, which is an
  answer:

  ```
  was:  (nothing; exit 0 under --errors, with the lowered function printed)
  now:  f.lsl:1:6 E1025: state two is not defined
  ```

  `elslc` still says "no states defined; an LSL script must have at least a
  default state" for a file that references no state at all -- that half is
  about the file being a whole script rather than a fragment, and the library is
  handed fragments (include files, `--cxref` input) all the time.

- **The compiler no longer crashes when the optimizer cannot converge.**  Two
  fixpoint loops -- three, counting `$used` resolution -- gave up after 50
  iterations by raising `panic("looping")`, which named neither the loop nor the
  script and printed a Go stack trace, preceded by advice to re-run with
  `-P verify-tree` that has nothing to do with non-convergence.  It is now a
  fatal diagnostic (E7044) naming the loop, the script, the pass counts and a
  remedy that works:

  ```
  chain.lsl:0:0 E7044: internal error: optimizer loop 1 did not converge on this
  script after 50 iterations (loop 1 has run 51 pass(es), loop 2 0).  This is a
  compiler bug, not an error in the script: compiling with --noopt (or
  `#pragma no-optimize`) skips the optimizer and produces a correct,
  unoptimized script.  Please report this one
  ```

  Fatal rather than "stop optimizing and emit what we have", because part of
  what the loop does is required LOWERING rather than optimization, so a tree
  taken at the limit may still hold an eLSL construct SL will not accept.

  It is reachable, and one way in is filed as a defect of its own: a chain of
  globals in reverse declaration order resolves one link per iteration, so 48 of
  them exhaust the limit.  47 compile.

- **A `$const` initializer only has to be constant, not to reduce to a
  literal.**  `$const A = 512.0 / 303.0;` was refused as "consts must be
  constants".  The arithmetic folds; what it folds to is a double that no
  float32 literal denotes (D46 -- SL computes in double and narrows on store,
  and a source literal is narrowed by SL's compiler), so the fold deliberately
  leaves the expression in source form -- and `$const` then rejected it.  The
  same refusal caught `(key)"..."`, which must keep its cast to keep its type,
  and every colour written as a fraction of 255:

  ```
  $const RATIO = 512.0 / 303.0;
  $const TAN   = <210.0/255.0, 180.0/255.0, 140.0/255.0>;
  $const OWNER = (key)"a2e76fcd-9360-4f6d-a924-000000000001";

  was:  2:11 consts must be constants: 512.0 / 303.0 is a float expression
        2:7  consts must be constants
  now:  compiles
  ```

  A `$const` is a name for an expression, not a slot: it is substituted at each
  use, so it means there exactly what writing it there would mean -- narrowed
  to a `float` where SL narrows one, evaluated wide where SL evaluates wide.
  Nothing new is accepted that is not constant: a variable or an unfolded call
  in an initializer is still refused, with the same message.

  Seven scripts in the 1229-script corpus compile that did not; three more lose
  the message and fail on something else.

- **A `$stencil` argument obeys that same rule.**  A formal took the narrower
  "must be a literal" test one pass later, and told the author the same untruth
  about the same `$const`.  A formal's DEFAULT was refused identically:

  ```
  $const TAN = <210.0/255.0, 180.0/255.0, 140.0/255.0>;
  $stencil paint(vector .col = <1,1,1>) {
      .Go() { llSetColor(.col, ALL_SIDES); }
  }
  paint(Magic, TAN);

  was:  2:14 stencil argument for .col must be a constant
  now:  compiles
  ```

  A formal is not a `$const`, though, and the difference decides the value it
  holds.  It has a DECLARED TYPE, and the instantiation SUBSTITUTES its value
  into the body, where a component read (`.col.x`) has to find a literal vector
  to read from -- `<210.0/255.0, ...>.x` is not legal LSL.  So a formal narrows
  where a `$const` does not: a `float` formal, and every component of a
  `vector`, `rotation` or `list` formal, is a float32 slot, which is exactly
  where SL narrows.  A `(key)"..."` argument keeps its cast, since that is what
  keeps its type -- but only a cast LSL has.  LSL casts to `key` from `string`
  and from `key`; `(key)1` and `(key)<1,2,3>` are not casts at all, and a
  script containing one does not upload, so a `key` formal refuses them:

  ```
  $stencil d(key .k = "") { .Go() { llOwnerSay((string).k); } }
  d(Magic, (key)1);

  now:  2:9 stencil argument for .k casts integer to key;
            LSL casts to key only from string
  ```

  The message says which cast was asked for, because `(key)1` IS a compile-time
  constant and telling the author otherwise sends them after the wrong mistake.

  The narrowing goes all the way down, so a colour palette -- the shape that
  makes the feature worth having -- is a legal default and a legal argument:

  ```
  $stencil paint(list .cols = [<210.0/255.0, 180.0/255.0, 140.0/255.0>]) {
      .Go() { llSetColor(llList2Vector(.cols, 0), ALL_SIDES); }
  }
  ```

  What still reports is a constant with no literal form at all --
  `(vector)"<1,2,3>"` is a runtime string parse -- and E4058/E4043 now say
  "must be a compile-time constant" rather than denying that the author wrote a
  constant.

  A `(key)` cast binds as a LIST ELEMENT on the same terms, so the two ends of
  that rule agree: `[(key)"...", 1]` is a legal default and a legal argument,
  and `[(key)1]` is refused with the cast message, not the constancy one.

  A constant SL cannot EVALUATE is refused as the fault it is:

  ```
  $stencil d(float .f = 1.0) { .Go() { llOwnerSay((string).f); } }
  d(Magic, 1.0 / 0.0);

  was:  2:13 stencil argument for .f must be a compile-time constant
  now:  2:13 stencil argument for .f faults at runtime in SL: divide by 0
  ```

  `1.0 / 0.0` is a compile-time constant; what it is not is a value, since SL
  raises a Math Error when the division runs -- which is also why the value
  cannot be folded away.  A `$const` of the same text has always said "divide by
  0".  A fault in a vector component or a list element reads the same way.

  Two constants a `$const` accepts are still refused: a negated container
  (`-<1,2,3>`) and an overflow to infinity (`1e30 * 1e30`).  The first would
  have to decide how a folded `-0.0` component is spelled, and the second how
  the float folder as a whole treats a non-finite result; both are wider than
  stencils.  They report "must be a compile-time constant", which for these two
  shapes remains the message the compiler has.

- **A component of a `$const` vector or rotation can be read.**  `$const V =
  <1,2,3>;` followed by `V.x` -- in another `$const` or in any statement --
  reported "V: not a variable vector", which is true and is not the mistake.
  The component is folded to the constant it is.  A field name the type does
  not have now says so, instead of blaming the base.

  ```
  was:  V: not a variable vector
  now:  compiles;  V.w -> vector element must be x, y, or z, not w
  ```

- **A malformed vector literal and a second `default` state say what is
  wrong.**  Both were reported by naming the token the parser stopped at, which
  in the first case is not even part of the mistake:

  ```
  vector v = <1,2>;
  was:  syntax error: unexpected ';'
  now:  a vector literal has three components, a rotation four; this has two

  a second `default { ... }`
  was:  syntax error: unexpected STATE_DEFAULT
  now:  redeclaration of state default; previously declared at x.lsl:1
  ```

- **An unknown `$struct` type with an initializer is one message, not two.**
  The recovery cleared the declaration's type name, which orphaned the
  short-form literal in its initializer, and the literal was then reported as
  having no type name -- on the line where the author had written one:

  ```
  $struct Unknown v = {X: 1};

  was:  1:0  unknown struct type "Unknown"
        1:21 $struct literal without type name
  now:  1:0  unknown struct type "Unknown"
  ```

- **Diagnostics say what kind of thing a name is, in LSL's words.**  Eleven
  messages formatted a node with Go's `%T` and handed the author the compiler's
  own implementation type, so declaring a variable called `llGetTime` reported
  "not a variable, is `*script.Function`".  One managed a Go type and a raw
  token number in the same sentence:

  ```
  was:  llGetTime: not a variable, is *script.Function // float llGetTime();
  now:  llGetTime: not a variable, is a built-in function

  was:  $len *script.IntConstant does not support type 57346
  now:  $len does not support integer; $len takes a string or a list

  was:  *script.Init is not allowed in a stencil body
  now:  an $init block is not allowed in a stencil body
  ```

  Where the name resolves to something declared elsewhere in the sources, the
  message now points at that declaration -- including across an `#include`,
  which is where the answer usually is.  Diagnostics about the compiler's own
  internal state keep their Go types; their reader wants them.

- **A refused declaration is reported once, not once more per use.**  A
  declaration that collides with an existing name is refused and dropped, so
  every later use of the name resolved to whatever it collided with and was
  reported again -- the real error first, then buried under messages describing
  its consequences.

  ```
  integer llGetTime;
  default { state_entry() { llGetTime = 3; llOwnerSay((string)llGetTime); } }

  was:  1:0   redeclaration of float llGetTime as integer llGetTime
        2:26  llGetTime: not a variable, is *script.Function
        2:60  llGetTime: not a variable, is *script.Function
  now:  1:0   redeclaration of float llGetTime as integer llGetTime
  ```

- **An undeclared `$struct` type is reported once, at the declaration.**  The
  declaration, any literal in its initializer, every field read and write
  through it and either form of `$find` each resolved the type name
  independently and each said so, so one absent type produced up to three
  sentences at three positions and read as three mistakes:

  ```
  $struct Unknown []pts = { $struct Unknown{X: 1} };
  ... pts[0].X ...

  was:  5:0   unknown struct type "Unknown"     the declaration
        6:51  unknown struct type "Unknown"     the read
        5:42  unknown struct type "Unknown"     the literal
  now:  5:0   unknown struct type "Unknown"
  ```

  Uses defer to the declaration because fixing it fixes all of them.  A second
  DECLARATION of the same absent type still reports -- it is a second line to
  edit -- and a use still reports when nothing declared the type at all, which
  is how a struct-typed parameter stays diagnosed.

- **A non-constant `$const` initializer is reported once, at the
  initializer.**  The parser refused it, naming the expression and what kind of
  thing it is, and then the const's declaration asked the same question of the
  same expression and refused it again in four words at a different position:

  ```
  $const A = llGetTime();

  was:  2:11 consts must be constants: llGetTime() is a function call
        2:7  consts must be constants
  now:  2:11 consts must be constants: llGetTime() is a function call
  ```

  The site that can say WHAT is wrong keeps the message; the one with nothing
  to add defers to it.  The `?=` form paired with the same second message and
  loses it too.  Two bad consts are still two messages, and an unrelated
  diagnostic about the same initializer -- `$const L = [1, [2]];` is also a
  list inside a list -- is untouched.  Every script in the reference corpus
  that reported the first message reported the second with it, so this is the
  pair a user actually saw.

- **Appending a list literal no longer emits a cast that means nothing.**
  `notes = notes + [name];` compiled to `notes + (list)name` and
  `notes + [a, b]` to `notes + ((list)a + b)`, because the pass that lowers a
  literal to the `(list)a + b` form Mono prefers runs after the two cleanups
  that would have tidied the result.  Both now emit the flat append:

  ```
  was:  notes = notes + (list)name;        notes = notes + ((list)a + b);
  now:  notes = notes + name;              notes = notes + a + b;
  ```

  Over the 1117-script test corpus that is 75 scripts and 642 bytes, and no
  script got larger.

- **A constant global list written the way elslc prints it stays a constant.**
  `list L = [20, 30];` and `list L = (list)20 + 30;` are the same list, but only
  the bracket form was recognized as constant, so the second spelling -- which
  is the one elslc EMITS -- was demoted to a runtime assignment in
  `state_entry`, costing a global slot and an init statement.  Recompiling
  emitted output no longer costs more than compiling its input.  A chain with a
  runtime element still hoists, as it must.

- **A diagnostic inside a `$stencil` body now says which instance it came
  from.**  An instantiation stamps a clone of the body, so `st(A); st(B);`
  makes two copies of any mistake in it -- and both copies kept the stencil's
  position, so what reached the author was the same file:line:col twice with
  nothing telling them apart:

  ```
  $stencil st(integer .base = 1) {
      integer .Chan;
      .Go() { .Chan = .base; llOwnerSay(nosuchfn()); }
  }
  st(A);
  st(B);

  was:  x.lsl:3:38 E1037: nosuchfn: undefined
        x.lsl:3:38 E1037: nosuchfn: undefined
  now:  x.lsl:3:38 E1037: nosuchfn: undefined; in stencil st, instantiated
            as A at x.lsl:5
        x.lsl:3:38 E1037: nosuchfn: undefined; in stencil st, instantiated
            as B at x.lsl:6
  ```

  Every diagnostic reported at a stamped node is covered, not one pass's
  worth: undefined names, type errors, argument counts, `$struct` field
  errors and constant folds all print the note, in a member function and in a
  member's initializer alike.  Diagnostics about the stencil DEFINITION
  (`.X` never declared, an unmarked member) are checked once before any
  stamping and are unchanged.

  The messages are still one per instance rather than collapsed into one,
  because "the same mistake in every instance" is not the same thing as "a
  mistake in the stencil text": under `st(A, 0); st(B, 0);` a body reading
  `100 / .base` divides by zero in both stamps, and the two edits that fix it
  are at the two instantiations the two messages name.  The position stays on
  the author's own text in the body either way.

- **A name-binding position given something that is not a name no longer
  crashes the compiler.**  `:=` declares a variable, and `$range`, `$egnar` and
  `$find` bind one, so all four take a plain name -- but the parser read the
  much wider "assignable thing" there, and then assumed it had got a name:

  ```
  default { state_entry() { vector v; v.x := 1.0; } }
  was:  panic: interface conversion: script.Expression is *script.Binop, ...
  now:  E3029: `:=` declares a variable, so its left side must be a plain
        undeclared name; use `=` to assign to an existing variable, field or
        component
  ```

  A stack trace and exit 2, with no file or line, for `v.x := 1.0`,
  `s.V.x := 1.0`, `arr[0].V := <1,2,3>`, `PI := 1.0` and
  `for v.x = $range(L)`.  The two-target forms -- `for v.x, n = $range(L)` and
  `v.x, e = $find(arr, N: 1)` -- did not crash; they silently DROPPED the
  target and compiled a loop or a search that never assigned it, which is the
  worse failure of the two.  Both are now E3030.

  Found alongside them and fixed with them: `L.foo &= 1` on a plain `list`
  crashed with a nil dereference, having already reported the real error, and
  so did `|=`, `^=`, `<<=` and `>>=`.

  Nothing that compiled before compiles differently.  `x := 1.0` still declares
  `x`, `for i, v = $range(L)` still binds both, and `$_` still discards.
- **An event handler's parameter types must now match the event exactly.**
  elslc compared them with the rule it uses for expressions, where `key` and
  `string` convert freely and an `integer` widens to a `float`.  Second Life
  recognises a handler by its name AND its parameter types, so a swapped pair
  is not a type mismatch to SL -- it is not that event at all:

  ```
  default { listen(integer c, string n, string m, key i) { llOwnerSay(m); } }
  was:      emitted verbatim, exit 0
  in-world: (1, 32) : ERROR : Syntax error
  ```

  Any event with both a `key` and a `string` parameter could be written wrong
  this way and compile, `listen`, `dataserver` and `http_response` among them.
  elslc now says which parameter is wrong and prints the whole real signature
  beside it, because the mistake is almost always an ordering one:

  ```
  E2011: event listen parameter 3 must be `key id', not `string m';
         the signature is listen(integer channel, string name, key id, string msg)
  ```

  Nothing about assignment or argument passing changes: `string s = k;` with a
  key `k`, and a key passed to a `string` parameter, are as valid as they were.
- **A unary operator on the wrong operand type is now an error instead of a
  script that will not upload.**  `++`, `--`, `~`, unary `-` and `!` were never
  type-checked: the operand's type was not consulted and the expression was
  printed back as written, so elslc exited 0 with no diagnostic in any mode and
  Second Life then refused its output with `ERROR : Type mismatch`.  Measured in
  world, a matrix of seven types by seven operators: of the 45 cells elslc
  accepted, SL refused 34.

  SL's rule, which elslc now enforces:

  | operator                 | operand                                    |
  |--------------------------|--------------------------------------------|
  | `++x` `x++` `--x` `x--`  | integer, float                              |
  | unary `-`                | integer, float, vector, rotation            |
  | `~`                      | integer                                     |
  | `!`                      | integer -- plus eLSL's extension, below     |

  A vector or rotation *component* is a float, so `++v.x` and `--r.s` are
  accepted; the check reads the operand expression's type, not the variable's.

  So `++v` on a vector, `--s` on a string, `~f` on a float and `-l` on a list
  are now refused at compile time rather than at upload, and the message names
  the types the operator does take.

- **`!` on a string, list, vector or rotation now reaches the output as a
  comparison with the optimizer off, too.**  eLSL extends `!` past SL's
  integer-only rule by emitting `s == ""`, `l == []`, `v == <0,0,0>` or
  `r == <0,0,0,1>`.  That rewrite lived in the optimizer, so `--noopt` emitted a
  bare `!s` -- valid eLSL, not valid LSL.  It is a required lowering and now
  runs in both modes, like the implicit `(string)` cast before it.

  `!` on a **float** or a **key** is refused rather than lowered, and the
  message says what to write instead.  For a float that is `(f == 0.0)`, and the
  reason it is not done for you is consistency: `f && 1` has always been a type
  error, so `!f` being one keeps the three boolean operators on the same rule.
  For a key there is nothing to lower to -- measured, SL's key truth is "is a
  valid non-null UUID", so `"not-a-key"` is FALSE while both `k != NULL_KEY` and
  `k != ""` are TRUE.  Test a key with the bare condition `if (k)`, which is
  legal LSL, and invert the branches.

- **A state that declares the same handler twice is refused in every mode.**
  Second Life takes one handler per event in a state, so two of them is a file
  that cannot be uploaded.  elslc said so by default and, with the optimizer
  off, printed both and exited 0:

  ```
  default { state_entry() { llOwnerSay("a"); } state_entry() { llOwnerSay("b"); } }

  was, --noopt:  both handlers, exit 0, no diagnostic
  now, --noopt:  default declares state_entry more than once ...
  ```

  The check was four lines riding on an optimizer walk, which `--noopt` and
  `--pp` skip whole.  It is its own pass now, run from the translation step, so
  both modes agree -- in `default` and in a named state alike.  The three
  neighbouring redeclarations (a duplicate global, function or state) are caught
  during the parse and never had this problem; there are cases pinning all three
  in both modes now.

  The message changed with the fix.  It used to read `multiple declarations of
  state state_entry`, which names a state that does not exist -- `state_entry`
  is a handler *inside* a state, and the message for a genuinely duplicated
  state is nearly the same words.  It now names the state, the handler and the
  remedy:

  ```
  E1010: default declares state_entry more than once; previously declared at
         dup.lsl:1; SL accepts one handler per event, so merge the two bodies
         into one
  ```

- **`--noopt` no longer refuses a non-integer operand of `&&` or `||`.**  eLSL
  coerces one to a boolean -- `s && 1` is emitted as `(s != "") && 1` -- and
  that rewrite lived in the optimizer, so with the optimizer off the type
  checker saw the raw operand and rejected the script:

  ```
  string s = llGetObjectDesc();
  if (s && 1) { llOwnerSay("y"); }

  was, --noopt:  string && integer: invalid type combination
  now, --noopt:  if ((s != "") && 1) { llOwnerSay("y"); }
  ```

  Ordinary eLSL, no pragma involved, and `--noopt` is meant to skip
  optimization rather than to reject valid input.  It is the third required
  lowering found living in the optimizer, after `$init` block injection and the
  implicit `(string)` cast, and it now runs in both modes as they do.

- **`--std` refuses an eLSL boolean coercion whatever the optimizer did with
  it.**  Standard mode refused `if (l && 1)` but accepted `if (l || 1)`: the
  fold decided `|| 1` before the refusal ran, so the evidence was gone by the
  time anything looked for it.  Dead-code elision erased the same refusal a
  second way -- a violation inside `if (0)`, or in a function nobody calls, was
  never compiled and so never refused -- and both erasures applied equally to
  the implicit `(string)` conversion in a concatenation.  Second Life
  type-checks all of these and refuses all of them, measured in world.

  The conformance check now runs before anything transforms the program, so
  `--std` and `--std --noopt` give the same verdict, and it reports every
  violation in the file rather than the first one to survive the optimizer.

  `!` was not refused in standard mode at all -- `--std` lowered `!l` to
  `l == []` and emitted it, an eLSL extension applied silently in the mode
  whose purpose is to refuse them.  It is refused now, with the same message
  shape as `&&` and `||`, and each message names the comparison to write by
  hand:

  ```
  E3018: ! with a list operand is an eLSL extension: standard LSL's ! is
         integer-only; write (l == []) instead
  ```

- **`!x` and `~x` are typed as integers.**  Both were typed as their operand, so
  `integer f(string s) { return !s; }` -- valid eLSL -- was refused with
  "integer f() has string return", and `return ~x;` on a float reported the
  return rather than the operator.

### Changed

- **`--pp` now pretty-prints a file that declares no state.**  A header or an
  include file -- globals, functions, no `default` -- used to be refused with
  "no states defined; an LSL script must have at least a default state".  `--pp`
  emits no script: it reformats its input and does not translate it, so that
  requirement was never its to enforce, and reformatting an include file is a
  reasonable thing to want.  Every mode that does emit a script still refuses
  one with no state, and `--cxref` still accepts one, both unchanged.  Of the 99
  header and include files in the corpus, 59 now pretty-print where 4 did; the
  rest fail for reasons of their own (`#if`, function-like `#define`, names a
  fragment expects its includer to have defined).

  The requirement itself moved out of the `elslc` driver and into the compiler
  as **E3038**, so a consumer of `package script` can now make it: set
  `LSLParse.RequireStates` when the input is meant to BE a script.  Nothing in
  the source can tell a script from a fragment, so the flag is off by default
  and only the caller can answer.  Previously `script.Parse` handed back a clean
  `Result` -- and a `Script` that renders as the empty string -- for a file that
  is not a whole script.

- **`merge-vars` and `reorder-decls` now run last**, immediately above
  `shrink-names` and the emitted-code guard, instead of in the middle of the
  optimizer's tail.  From there slot merging sees the final set of locals -- in
  particular it can now merge in a body whose only `jump` was a `$break` that
  the intervening passes have since turned into ordinary control flow -- and its
  renaming of references onto a shared slot is in front of the re-parse guard
  rather than behind it.  The two moved together, because reordering exists to
  sort the declarations merging creates; splitting them costs bytes.  Output is
  byte-identical on all 341 compiling corpus scripts, with and without the
  optimizer.

- **Tail recursion assigns the parameters in a dependency order**, so the
  accumulator idiom no longer needs a temporary per parameter:

  ```lsl
  integer f(integer n, integer acc) {
      if (n <= 0) return acc;
      return f(n - 1, acc + n);
  }
  ```

  ```
  was:  integer __v_00001_n = n - 1;      now:  acc = acc + n;
        integer __v_00002_acc = acc + n;        --n;
        n = __v_00001_n;
        acc = __v_00002_acc;
  ```

  `acc + n` reads `n`, so assigning `n` first would clobber it -- but assigning
  `acc` first clobbers nothing, and a topological sort of "this argument reads
  that parameter" finds that order.  88 source bytes and, measured in world,
  8 bytes of `llGetUsedMemory` on the shape above.

  Reordering the assignments reorders ARGUMENT EVALUATION, which SL performs
  left to right, so it is allowed only when every argument is a read or an
  arithmetic operator -- no call of any kind, no assignment or `++`/`--`, and
  no `/` or `%` whose divisor is not provably non-zero.  Anything else, and any
  genuine cycle (`f(b, a)`), keeps the temporaries and the left-to-right order
  they already had.  Nothing in the 341-file reference corpus changes: no tail
  call in it needed a temporary in the first place.

- **A constant float expression that reaches an infinity now folds** where it
  is stored into a float, instead of being left in source form.  A store is
  where SL narrows to float32 (the wide-float model), and an infinity is one of
  the values that narrowing produces, so the folded literal is what the script
  held anyway:

  ```
  was:  float ninf = -1.0e40;   ...   llList2CSV((list)(-((float)-1e3000)) + 1.0)
  now:                                llList2CSV((list)1e3000 + 1.0)

  was:  float f = 1.0e30 * 1.0e30;    hoisted out of the global into state_entry
  now:  float f = 1e3000;             an ordinary constant initializer
  ```

  The second is the one that pays: an initializer the folder refused was not a
  constant, so it was moved into `state_entry` and the global became a bare
  declaration plus an assignment.  On a probe covering both signs at every
  store, the emitted script lost 244 source bytes and 241 Mono code bytes.

  Verified on the live grid: the same source compiled with and without the fold
  prints the same bytes, through `(string)` (`Infinity`), `llList2CSV` (`inf`)
  and `llDumpList2String` (`Infinity`), at both signs, from a variable, a list
  element, a vector and rotation component, a return value and a global
  initializer.  No script in the 348-file corpus changes by a byte -- none of
  them computes an infinity.

  **A NaN still does not fold**, and that is not an oversight: `Infinity -
  Infinity` is a constant expression, but there is no NaN literal in any
  position to fold it to.  Nor do the builtins -- `llPow(1.0, Infinity)` is
  `NaN` in SL where C's `pow()` answers `1.0`, so the value would have to be
  measured before it could be folded, one builtin at a time.

  A `$stencil` float argument accepts an expression that overflows to an
  infinity as a consequence, since the refusal was this folder's and not the
  stencil's:  `d(One, 1e30 * 1e30);` binds, where it used to be rejected as not
  a compile-time constant.

- **Tail recursion is eliminated wherever optimization exposes it.**  The pass
  ran once, before the optimizer, so a self-call that only reaches tail position
  later -- after a tail `return;` is elided, a write chain folded, or a block
  flattened -- stayed a real recursive call.  It runs inside the loop now:

  ```
  f(integer n) {                     f(integer n) {
      if (n <= 0) return;                @ L_00001;
      total += n;                        if (n <= 0) return;
      f(n - 1);                          total += n;
      return;                            --n;
  }                                      jump L_00001;
                                     }
  ```

  The emitted script grows -- 63 source bytes on each of the five corpus
  scripts affected -- and the compiled script shrinks: 28 fewer Mono bytes for
  that function by the CIL cost model, because a call site costs more than a
  jump.  The recursion also stops consuming a stack frame per iteration, which
  is what the transform is for.

- **An infinity is emitted as a literal everywhere**, not only in a global
  initializer.  A function body used to get the `(float)"inf"` cast, which is
  legal there but is a string load and a runtime conversion where the literal is
  a constant SL's compiler folds -- six source bytes longer and, by the CIL cost
  model, four runtime bytes dearer per occurrence:

  ```
  was:  float f = (float)"inf" * (float)n;
  now:  float f = 1e3000 * (float)n;
  ```

  The two spellings are the same value in SL, measured in world.  A NaN keeps
  the cast: it has no literal spelling in any position.

  A NEGATIVE infinity is `-1e3000` in a global initializer, where SL's grammar
  admits a literal but no cast, and `((float)-1e3000)` in a function body -- the
  same cast-and-parens form the printer already used for every other negative
  float there, which is a Mono byte cheaper than the bare literal and cannot
  paste onto a preceding unary minus.  See the `--1e3000` entry under Fixed.

- **elslc checks its own AST far less often, and the fine-grained check is now
  a pragma.**  The internal invariant that every node carries a lexer and a
  scope used to be verified after every one of some forty passes, which was 41%
  of every whole-tree traversal the compiler made -- a self-check on the
  compiler, paid for on every compile by everyone.  It now runs at the coarse
  points: the end of translation, and the end of each optimizer round.

  That per-pass placement was never a mistake.  It was written to localise a
  panic, which is exactly what it is for, at a time when the corpus was a few
  hundred scripts and a compile was a couple of dozen tree walks.  Both grew --
  the corpus about twentyfold, the walks per script about tenfold -- and the
  product is what made it worth changing.  The measurements, so the next reader
  has something to compare against:

  |                              | before   | after    |
  |------------------------------|----------|----------|
  | representative script, walks | 210      | 132      |
  | of which `CheckYY`           | 83       | 5        |
  | test-case corpus (2006)      | 310,837  | 191,500  |
  | of which `CheckYY`           | 126,614  | 7,277    |
  | `go test ./script`           | 53.3s    | 48.5s    |

  What that gives up is the DIAGNOSTIC, not the detection.  When a pass does
  corrupt the tree, the next pass along usually dereferences the missing lexer
  first, so elslc dies in a stack trace instead of reporting `E7005`.  The new
  **`#pragma verify-tree`** (`-P verify-tree`, `.pragma += verify-tree`) puts
  the check back after every pass and names the pass responsible:

  ```
  $test functions$:2:2 E7005: Missing lex in *script.IntConstant after (*Script).Rewrite
  ```

  (The position is elslc's preamble rather than your script: a node with no
  lexer has no position.  The node type and the pass name are the payload.)

  If elslc ever crashes on you, re-run with it.  The crash message says so.

- **A tree walk no longer allocates once per branch.**  Every `Walk` extends the
  ancestor chain by one node and hands it down, so with a plain `append` the
  chain was grown from nothing on every branch of the tree -- an allocation for
  each node at depth 1, 2, 4, 8, 16 and so on, repeated across all ~130 walks of
  a compile.  The chain is now pre-sized once at the root: one walk of a
  1,372-node script goes from 206 allocations to 1.  Compiling the 419-script
  reference corpus costs 20.1s of CPU against 25.6s before these two changes,
  and no output byte moves.

## v0.10.2 -- 2026-08-01

### Fixed

- **A function called only from a non-constant global initializer is no longer
  elided.**  `integer g = f();` had its definition of `f` swept away while the
  hoisted call to it survived, so elslc exited 0 having emitted a script that
  calls a function it does not define.  SL refuses the result.  The reachability
  sweep did not count a call sitting in the globals list; it does now.

- **Constants reaching a float32 slot are narrowed, as Second Life narrows
  them.**  SL evaluates float arithmetic in f64 and narrows on STORE, and elslc
  folded some stores without narrowing -- so the compiled answer differed from
  the runtime's:

  ```
  float y = 16777217;  llOwnerSay((string)(y - 16777216.0));
  was:      1.000000
  in-world: 0.000000
  ```

  Fixed at every storage class rather than the three that were reported, after
  a live-grid probe established that ALL of them narrow: global, local, vector
  and rotation component, list element, parameter, return, compound assignment.
  A cast is NOT a store and is left alone -- `(float)16777217 - 16777216.0` is
  1.000000 in SL and stays that way.

- **A script that uses a struct type it never declares is now diagnosed.**  If
  the script declared no struct at all, the whole lowering pass -- diagnostics
  included -- was skipped, and `arr[0].X` reached the emitted output verbatim at
  exit 0.  Adding any unrelated struct declaration made the same script report
  correctly.  The guard asked whether a struct was DECLARED where it should have
  asked whether struct syntax was USED.

- **`return` in a global `$init` block no longer crashes elslc.**  It nil-dereferenced,
  and an unrelated error elsewhere in the script HID the crash -- the deferred
  bail replaced the panic, so two nearly identical scripts behaved completely
  differently.  A plain `return;` in a `$init` block is legal and now leaves the
  block, like a return inside an inlined function; the rest of initialization and
  your own `state_entry` body still run.  `$return` there is an error (E4063):
  it is only valid in a void `$inline` function.

- **A one-statement block that DECLARES keeps its braces.**  Unwrapping it
  widened the declaration's scope into the enclosing block, and elslc then
  rejected its own output.  `{ integer x = 5; } integer x = 7;` is valid and now
  compiles.


- **`llEuler2Rot` of constant arguments is no longer folded, because the fold
  was wrong.**  It emitted a rotation with every component sign-flipped on
  roughly one call in three -- measured on the live grid:

  ```
  llOwnerSay((string)llEuler2Rot(<2.0, 2.0, 2.0>));
  folded:   <-0.62822,  0.13693, -0.62822,  0.43809>
  in-world: < 0.62822, -0.13693,  0.62822, -0.43809>
  ```

  Second Life computes the rotation as a matrix round-trip, and because its
  matrices are stored transposed its matrix-to-quaternion step yields the
  INVERSE quaternion.  eLSL used a half-angle closed form and then forced the
  scalar non-negative, which is a different answer rather than a different
  spelling of the same one -- on single-axis input the closed form reduces to
  exactly `sin(a/2)`, and SL disagrees with it there on 4 of 11 measured angles.

  Emitting the call is exactly correct, since SL then evaluates it itself.
  112 of 1845 corpus scripts were affected.  Restoring the fold needs a
  bit-exact model of SL's algorithm; a faithful transcription of the published
  one reaches 48% bit-exact, which fixes the signs but not the value.

### Added

- **`Result.WalkCount`**, for programs that import the script package: how many
  times a compile traversed the whole program.  Nearly every pass in the
  optimizer is one walk of the tree, so the number says how much work a compile
  did in a unit that does not move -- it is identical on every machine and under
  any load, which a wall time is not, so it can be quoted in a bug report,
  diffed between two versions, or asserted on in a test.  A pass added later that
  walks twice where one traversal would do shows up in it immediately.  About 200
  for a typical script today.

  One walk is one call to `Walk` on a counting node, not one node visited; a
  subtree walk a pass does from inside its own callback is part of the traversal
  that reached it.  The count is history, not structure: a `Clone` starts at zero
  and `Compare` ignores it.

  The `WalkCounter` interface (`GetWalkCount() int`) is how to ask a node for its
  count without naming its type.  `Script` is the only node that counts today; a
  caller written against the interface picks up any that are added.

- **Warnings carry diagnostic codes, in a reserved `W92xx` block.**  A warning
  now prints as `W9203: ...` the way an error prints `E1037: ...`, so a test or a
  bug report can name the exact warning rather than quoting its prose.  The 92xx
  block is reserved: no `E92xx` code may ever exist, so the number alone
  identifies a warning.  `$comment` output is deliberately NOT numbered -- it
  reports what the compiler did, not a judgement about your script.

- **`Script.AddLLOwnerSayPrefix(prefix)`**, for programs that import the script
  package.  It prepends a prefix to every `llOwnerSay` call so an automated
  system can tell which chat lines came from which script, and changes nothing
  else: measured over the standard-LSL corpus, the only differences from an
  untransformed compile are the prefixes themselves.  The prefix is LSL source
  text, used as given; a NUL byte is refused.  It returns an error rather than
  panicking.


- **`#pragma verify-output` re-checks the code elslc just generated**, and is
  the way to ask "is the compiler doing this to me?"  With it set, elslc feeds
  its own output back through its front end -- parse plus every semantic check,
  exactly `elslc --std --noopt` over the emitted text -- and reports anything it
  finds as `internal error: generated code failed to re-parse`, attributed to
  the line of YOUR source that produced it.  Turn it on when a script that
  should work does not, or keep it on with `.pragma += verify-output` in your
  `.elslrc`.

  It is off by default because it is a check on the compiler, not on your
  script: when it is wrong it refuses a program that is perfectly good, and a
  compiler that will not compile a correct script is worse than one that misses
  a rare self-check.  eLSL's own test suite runs with it on for every compile.

  The check runs BEFORE `shrink-names` renames anything.  That matters: renaming
  every identifier apart hides exactly the class of defect -- a declaration
  whose scope was widened over another one -- that the check exists to find, so
  a guard that only looked at the final output would have passed the very bug
  that prompted this (a valid script elslc refused, fixed in the same release).
  If renaming changes the output the final text is checked as well.

  **`--pp` forces it on and does not let you turn it off.**  Pretty-print does
  not translate, so its output is the input reformatted -- and the guard is what
  checks that it really is.  Four eLSL forms used to be corrupted silently at
  exit 0: `$switch` emitted the literal text `Switch statement was found`, a
  string slice emitted a comment where an expression belongs, `$continue`
  emitted `jump NO_LABEL;`, and `$event` was dropped entirely.  All four now
  fail the compile.  Under `--pp` the re-check runs in the INPUT's language
  rather than forcing standard LSL, so a script using `$len` or any other eLSL
  form is not reported back to you as a compiler error.  Note the consequence:
  `--pp` does not type-check its input, so a fault in your own script now
  surfaces from the output rather than being formatted over in silence.

- **`elslhelper --version`**, matching `elslc`.  Both now report the same string
  from one shared implementation, so a bug report quoting either is comparable.
  It is answered before the flag machinery runs, so it still works when the
  config file is missing or malformed -- which is exactly when someone asks.

- **`$deprecated(name);`** marks one of your own functions as deprecated, so
  every surviving call to it warns the way a call to a builtin Linden Lab
  deprecated does.  It is for a shared library: mark the old entry point, keep
  it working, and let scripts that still call it say so at compile time.  The
  declaration emits nothing and changes no code; naming an identifier that does
  not exist is an error rather than a silent no-op.

- **elslc warns when code after a call still runs, past a state change.**  A
  state change inside a function ends only THAT function -- the caller carries
  on, and the switch happens when the event handler finishes:

  ```lsl
  f() { ...; if (x) { state next; } }
  default { state_entry() { f(); llOwnerSay("this still runs"); } }
  ```

  The message prints AFTER `state next;` was requested.  Read as "stop here",
  which is what it means in an event, that is wrong -- and the rule is obscure
  enough that it had to be corrected in this project's own notes.  A call in
  tail position has nothing after it and is not warned; that is also exactly
  when auto-inline may inline it, which is not a coincidence.  5 of 1845 corpus
  scripts warn.

- **elslc warns when `$inline` puts a state change inside a function.**  The
  directive is written on the callee, but the consequence lands in the caller,
  whose contract changes for its OWN callers: it now ends at that point, code
  after the call in it does not run, and it returns its type's zero value.

  No warning when the body lands in an event: there the emitted code reads
  `state next;` followed by more statements, and a state change in an event
  aborting the handler is the rule every LSL programmer knows.  Inside a
  function the same text reads as though it continues, and knowing it does not
  requires the far more obscure function-level rule.

- **elslc warns about a call to a builtin Linden Lab has deprecated.**  These
  still compile in Second Life, so it is a warning, but several of them only
  report an error at runtime, and the silence shipped a real bug to in-world
  testing once (`llRemoteLoadScript`).  The list comes from the upstream
  definitions file, so it tracks Linden Lab rather than drifting; 14 builtins
  carry the flag today.  One warning per call site, reported late enough that a
  call dead-code elimination removed stays silent.

  Note the definitions CACHE used to discard the flag, so an existing cache
  carries no deprecations and the warning stays quiet until that cache next
  refreshes -- within 24 hours by default, or at once with `--defage=0`.

### Changed

- **`#pragma no-optimize` no longer folds constants.**  The parser folded as it
  built the tree, so `"hello " + "world"` never existed as an expression and no
  amount of disabling later passes brought it back.  `no-optimize` now means what
  it says, which is what makes `--pp` able to reproduce your source.

- **`$returnSwitch` inside a `$init` block is now an error (E4064).**  Each case
  returned from `state_entry`, abandoning every later `$init` block and the rest
  of your `state_entry` -- silently, at exit 0.  Use a plain `$switch` and let the
  block fall off its end.


- **`auto-inline` now inlines a state-changing function at a TAIL call site.**
  It previously refused everywhere, which blocked the idiom the rule exists to
  allow: a large event handler factored into a helper purely to shrink it, where
  one message wants a state change and nothing follows the call.

  Whether inlining is observable depends on the CALL SITE, not the function.  A
  state change inside a function ends that function and lets the caller carry
  on; inlined, it ends the caller too -- which differs only if the caller had
  something left to run:

  ```
  tail position     not inlined  d1 c1 n1      inlined  d1 c1 n1   identical
  code after call   not inlined  d1 c1 d2 n1   inlined  d1 c1 n1   differs
  ```

  A call is only a tail call if nothing runs after it anywhere in the enclosing
  body: code after an enclosing `if` counts, and an enclosing loop disqualifies
  it outright.

- **`--version` no longer prints the commit twice.**  It read
  `elslc v0.10.1-14-gf33f2dd, built from f33f2dd at ...`; the `-g<hash>` that
  `git describe` appends is now dropped, giving
  `elslc v0.10.1-14 built from f33f2dd at ...`.  The commit DISTANCE is kept on
  purpose -- "v0.10.1-14" is a different claim from "v0.10.1", and a report that
  blurs them sends someone to the wrong tree -- so a genuine tagged build reads
  `elslc v0.10.1 built from ...`.  A build made without the Makefile's version
  stamp now says `devel` rather than an unreadable pseudo-version.

  A build made off `main` also names its branch:
  `elslc v0.10.1-18 built from ef699cd (some-branch, modified) at ...`.  `main`,
  and an unstamped build print nothing extra, so the ordinary case is unchanged;
  a detached HEAD reads `(detached)`, since that is where you are mid-bisect or
  in a worktree and such a binary is more suspect than one from a named branch -- the marker exists to make an UNUSUAL binary obvious,
  which matters because `~/bin` is installed from whatever is checked out.

- **A forced `$inline` that cannot be inlined now says why, and what to change.**
  The refusal named only the call site.  It now identifies the cause -- a loop
  condition, the braceless body of an `if`/`while`/`for`/`do`, a void function
  used as an expression, or a hoist that would move side effects ahead of
  subexpressions LSL evaluates first -- and spells out the rewrite.
- `llGetExperienceList` is classified as side-effect free, which it is: a call
  whose result is unused is now elided.  It is itself deprecated upstream.

### Fixed

- **`llEuler2Rot` now computes what Second Life computes.**  The old
  implementation used a half-angle closed form and forced the scalar component
  non-negative; Second Life builds a rotation matrix and converts it with a
  branch-selecting step, and because its matrices are stored transposed that
  step yields the inverse quaternion.  The two disagreed in SIGN on roughly one
  input in three -- every component negated -- which reached emitted code as a
  wrong constant until the fold was disabled, and still reaches anyone running
  `elslsim`.

  Now transcribed from Linden Lab's published `indra/llmath`, and measured
  against the live grid over 188 components from 47 Euler vectors: every
  component sign correct, worst absolute error 2.09e-07 (1.75 ULP at unit
  magnitude).  Not yet bit-exact -- the remaining residual is tracked
  separately -- so the constant fold stays disabled and this improves the
  simulator only.

  The test table for it is now measured rather than derived: the previous one
  had been generated in part from the implementation it was checking, which is
  how a wrong algorithm stayed green.
- **The simulator restarts `llResetScript` the way Second Life does** (D52).  It
  used to carry on in whatever state the reset was called from, with every
  global still holding its pre-reset value.  Measured on the live grid: a reset
  returns to `default` and re-evaluates every global initializer, whatever state
  it was called from, and a reset during `state_exit` abandons the transition
  that was in flight rather than continuing into the destination state.  Timers,
  listens and permissions do not survive it either; linkset data does, being
  object-level rather than script-level.

  The old behaviour was documented in the source as a measured fact.  It was
  not: every probe behind it had run in `default`, where "the current state" and
  "the default state" are the same thing, so the evidence could not tell the two
  readings apart.  Caught in review.
- **`auto-inline` no longer inlines a function that changes state.**  A state
  change inside a function is deferred until the event handler ends, while one
  in an event aborts the handler immediately -- so inlining changed observable
  behaviour, and the cost model was making that choice silently.  `$inline`
  still inlines (the author asked); the README says what it costs.
- **The simulator models deferred state changes** (divergence D49, measured
  in-world): a state change in a function lets the handler finish, the last
  pending one wins, and an event-level change overrides them and aborts at once.
  `--sim` output for such scripts now matches Second Life.
- **A braceless `$warn` no longer leaves an empty `if` behind.**  `if (g)
  $warn("...")` emitted `if (g) { }`: `CheckWarns` has to replace the directive
  with a null statement, and it runs after the elision fixpoints, so nothing was
  left to clean up after it.  The branch is dropped when its condition has no
  side effects -- `if (f()) $warn(...)` must still call `f()`.
- **`make side-effect.go` no longer breaks the build.**  The `sideEffectSource`
  const had been hand-added to the GENERATED file, so regenerating dropped it
  and the package stopped compiling.  It now lives in the generator, where it
  belongs -- the same class as the `fake.go`/`ProvComment` regression.

## v0.10.1 -- 2026-07-27

### Added

- **A state change may now appear anywhere in a global function.**  SL accepts
  one only in some positions -- its checker walks statement lists, bare blocks
  and both branches of an `if`/`else`, and never descends into an `if` without
  an else or a loop body -- so elslc wraps a state change SL would refuse in
  `if (1) { ... }`, the smallest transparent change that works.  Only the
  statement is wrapped, never the function body, so declarations and returns
  stay where you put them.  See "State Changes" in the README.
- `elslc --version` prints the release, the commit it was built from, and when.
  `make` stamps the version from `git describe`.

### Fixed

- **Global initializers that read a later global no longer compute garbage.**
  `string a = "X" + b;` above an unfoldable `b` silently produced `a == "X"`.
  Hoisted initializers now run in dependency order; a cycle is an error, and a
  forward reference whose initializer has side effects is reported rather than
  silently reordered.
- **A compiler-minted label can no longer collide with one the script wrote.**
  A script using `@L_00001` and `$break` could emit two labels of one name --
  under `--noopt` with exit 0 and no diagnostic -- which SL refuses to compile.
- **`vector /= rotation` had the wrong result type**, so `vector w = (v /= r);`
  was refused (SL compiles it) and `rotation q = (v /= r);` was accepted (SL
  refuses it).  A table test now holds every assignment row to the rule that an
  assignment yields its left operand's type.
- **`state X;` naming a state that does not exist is now a compile error**
  instead of an upload failure.
- **A script with no states is now a fatal error.**  It used to print nothing
  and exit 0, so a build could ship an empty file.
- **Code after a state change is no longer elided.**  Nothing after one runs,
  but SL's all-paths-return check is syntactic: eliding removed the `return` it
  looks for, and `integer f(integer x) { state two; return 1; }` failed with
  "missing return statement".
- **The optimizer no longer folds away an always-true `if` that guards a state
  change in a function** -- `if (1) { state two; }` is the idiom for changing
  state from a function, and folding it emitted a script SL refuses.
- Two grammar sites shared one AST node between slots (the literal `1`/`0`
  singletons used by `for()` and `$range`, and the lvalue in the `&=`, `|=`,
  `^=`, `<<=`, `>>=` desugarings).  A node has one parent, so this was a latent
  miscompile; `Script.SharedNodes()` now detects the class.

### Changed

- `--help` wording fixes ("do not optimize", "pretty print", "cross reference").
- `make` no longer hands back a stale binary: the phony targets are declared as
  such, so `make elslc` rebuilds instead of finding the file already there.
- Emitted output changes for scripts that change state inside a function (the
  `if (1)` wrapper) and for scripts with code after a state change (it is kept).
  A surviving assignment after a state change also stops that variable folding
  to a constant, so such scripts may grow slightly.
- **`--comment` output now carries two provenance lines** above the embedded
  source, recording which elslc produced it and when it ran:

  ```
  //:: elslc built 2026-07-27 16:56:28 CDT from 1fe2c39 (clean)
  //:: compiled 2026-07-27 16:56:28 CDT
  ```

  `//::` is a reserved *signature comment*: a comment about a script rather than
  part of it.  It travels to the viewer -- which is the point, it says when that
  file was last written -- and is stripped from anything that archives or
  compares the script, so elslhelper's store still deduplicates identical code
  and a recompile that changed nothing does not churn the mirror.

### Notes

- The state-change wrapping leans on a quirk of SL's checker rather than a
  documented feature.  It is a durable one -- many live scripts already depend
  on it, and Linden Lab treats any deviation from how LSL works on Mono today
  as a bug to fix -- but `$inline` remains the quirk-free way to change state
  from a function.
- The simulator models a state change inside a FUNCTION incorrectly.  SL defers
  it -- the function returns, the rest of the event handler runs, and the switch
  happens at the end -- while `elslsim` aborts the handler at the state change.
  A state change directly in an event aborts immediately in both.  Measured
  in-world; tracked as divergence D49.  It affects `--sim` output for scripts
  using the new feature, not the code elslc emits.
- `TestLLEuler2Rot` fails on Intel macOS by 1 ULP.  It is a platform
  floating-point difference, accepted and unrelated to script correctness.

## v0.10.0 -- 2026-07-27

First release under the name eLSL, and the first with the operator type table
verified against the real Second Life compiler.  98 commits since v0.9.0.

### Breaking

- **`--obs` and the identifier-obfuscation pass are removed**, along with
  `#pragma obfuscate`, `#pragma relabel`, their `-` disable forms, and
  `#preserve`.  Each is now a hard error.  Use `#pragma shrink-names` instead --
  it does the same renaming and does it better, choosing the shortest names by
  reference frequency rather than handing out sequential `_1`, `_2` -- and
  `$reference` where you used `#preserve`.

  The pass ran after the emitted-output re-parse check, so it had no safety net,
  and it carried real defects: it could paste `a + ++b` into `a+++b`, which SL
  reads as `(a++) + b` -- a silent wrong answer -- and it could rename a vector
  component accessor.  What it added over `shrink-names` was whitespace
  stripping, which costs no script memory in SL, where the limit is on bytecode
  rather than source.
- **`--obs` in elslc is renamed `--encode`.**  The flag also gated the encoded
  `//64...` upload form, a separate feature that is unaffected; only the flag is
  renamed for what it does.  elslhelper keeps its own `--obs` and passes
  `--encode` down, so driving eLSL through the helper needs no change.
- **The commands are `elslc`, `elslhelper`, `elslimport`, `elslsim`**, and the
  rc file is `.elslrc`.  `.lslrc` is still read, so existing configurations keep
  working.
- **Type checking is stricter where it was wrong.**  The binary-operator table
  was rewritten against the real compiler, so eLSL now rejects what SL rejects:
  `integer += float`, `integer -= float`, `integer /= float`,
  `rotation * scalar` (either order), `vector +/- scalar`, and -- under `--std`
  -- `&&`/`||` with a non-integer operand.  `vector * vector` is the dot product
  and yields a float.  Code relying on the old, wrong acceptance now fails to
  compile; it would not have run correctly in SL.

### Added

- `integer *= float`, matching SL: it computes `i = (integer)(f * i)`,
  truncating toward zero.  Confirmed in-world.
- `--std` matches the real compiler across the whole operator/type surface.
- **An incomplete definitions cache no longer fails the compile.**  elslc names
  every builtin it knows in its internal side-effect declarations but resolves
  them against `lsl_definitions.yaml`, which is cached separately and may
  legitimately not define one -- an older cache predating a new builtin.  That
  produced hundreds of `$noSideEffect: unknown identifier` errors and no output.
  An unresolved *generated* declaration is now skipped; a `$noSideEffect` you
  wrote yourself still errors on a typo.

### Fixed -- silent wrong answers

- An inlined value-returning `$inline` dropped its return-type coercion, so
  `$inline float half() { return 1; }` used as `half() / 2` did integer division
  and gave `0` instead of `0.5`.
- `string + key` was emitted verbatim, which SL rejects outright, so the script
  would not load.
- A negative zero in a vector or rotation component lost its sign.
- Nine builtins with observable side effects were classified as pure, so calls
  whose results were unused were deleted -- `llVolumeDetect`, `llRotLookAt`,
  `llGroundRepel`, `llRotTarget`, `llRotTargetRemove` and the experience
  key-value readers among them.
- A constant `rotation * scalar` or `vector + scalar` was folded before the type
  check could reject it.
- A multi-statement `$inline` in a do-while condition was hoisted out of the
  loop, computing the condition once.

### Fixed -- the compiler itself

- A self-referential `#define X X` hung the compiler; it now reports an error.
- `(float)"0"` panicked.
- A false "missing return statement" rejected valid eLSL.
- Integer and float literals past 2^63 no longer overflow while being parsed.
- `$returnSwitch` in a value-returning function, and assignment to a constant,
  now give clear diagnostics instead of confusing ones or an internal error.

### Known limits at the time

Recorded as they stood at release.  Three have since changed:

- A script with no states emitted nothing and exited 0 -- **fixed in v0.10.1**.
- "Labels are scoped per function rather than per block, so some valid LSL is
  rejected" -- **this was wrong**.  It rested on `lslcomp`, an old snapshot of
  the SL compiler; an in-world probe showed SL scopes labels per body exactly as
  eLSL does.  The real defect underneath the symptom was a minted label
  colliding with one the script wrote, **fixed in v0.10.1**.
- `go test -race ./script` reported races on the layout globals -- still open.
- The operator table is verified against `lslcomp`, an OLD snapshot that is
  known wrong in places; see `Documentation/OptimizerSafety.md` section 0.
  Claims checked in-world are marked as such.

## v0.9.0 and earlier

No release notes.  Those tags are lightweight and carry no message, so
`git log` between them is the only record.
