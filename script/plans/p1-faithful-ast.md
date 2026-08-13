# Plan: A Faithful AST -- Moving the Parser's Transformations into Passes (P1)

This plan is self-contained.  Read it top to bottom before writing any code.
It is written to be executed by SUBAGENTS, one numbered unit each; a unit is
sized so that one agent can finish it in a single pass with this file in hand,
and so that it can be reviewed and committed on its own before the next unit
starts.

Task entry: `LOCAL/open/P1.md`.  Follow-on task: `LOCAL/open/P2.md`
(round-trip printing), which P1 is a strict prerequisite for.

---

## 0. What this is, in one paragraph

The parser transforms the program while it builds the tree.  Some of those
transformations are constant folds, some are normalisations, some are lowerings.
All of them predate the optimizer: when the original code was written the parser
and the printer WERE the whole compiler, so a transformation had nowhere else to
live.  The optimizer arrived later, and these never moved.  P1 finishes that
migration.  It is **relocation, not redesign** -- there are 34 `optimize-*.go`
files and a working pass order, and for most of the items below the destination
pass already exists and already does the job, which is why several units are a
grammar deletion plus a corpus run.

The test for "is this in scope" is not "does it make the output smaller".  It is
**"does the AST still match what the author wrote"**.

---

## 1. The two hard constraints

### 1.1 OPTIMIZED output stays byte-identical, for the whole migration

Every unit must leave `elslc <file>` (no extra flags) emitting the same bytes
for every corpus file as it did before the unit.  A transformation moves from
the parser to a pass that already runs; the emitted program does not change.

This is not a guideline, it is the acceptance gate.  Section 4 gives the
instrument.

### 1.2 `--noopt` output CHANGES, deliberately, and that is the success signal

`--noopt` / `#pragma no-optimize` exists to show the author their own program.
Today it does not: the parser has already folded.  Each unit makes the
unoptimized text closer to the input, and the corpus diff of the `--noopt`
output is the EVIDENCE the unit worked -- not a regression to be suppressed.

The acceptance test the maintainer named:

    integer q = -3;     # today, under --noopt:  integer q = 4294967293;
                        # after unit U1:         integer q = -3;

Measured in world: SL accepts `4294967293` and it means `-3`, so today's
behaviour is not a miscompile.  It is unreadable, which is the whole complaint.

### 1.2a The output is a PRETTY-PRINTER, so the TREE is what a unit is judged on

**MAINTAINER, 2026-08-13:** the emitted text is a pretty-print -- think `gofmt`.
Parenthesising something the author did not parenthesise, or dropping parens the
author wrote, "simply makes the output pretty".

That is a licence for the PRINTER, not for the parser, and it settles three
things this plan otherwise has to keep re-arguing:

  - **A unit is done when the TREE matches the input.**  Emitted text is a
    formatting choice, so a text pin is a convenience and not the definition of
    done.  Where the printer normalises the thing a unit just preserved, assert
    the tree in a Go test -- parse and inspect the node shape -- rather than
    weakening the unit to make text match.  `verifytree_test.go` and
    `checkyy_test.go` are the precedent for reaching into a parsed tree.
  - **It is what makes 1.3 below harmless.**  SL rejects a parenthesised global
    initializer, and a formatter is entitled to not print parens there.  The
    parser keeping them (U2) and the emitted global initializer not having them
    are not in conflict; a transcriber would be stuck here, a formatter is not.
  - **A formatter may also choose the cheaper spelling.**  This is why item 4
    splits and U1 takes only the fold: `IntConstant.String()` printing a negative
    as its unsigned form is a formatting decision with a measured 1-byte win
    behind it (C69), and it stays.  Under `--noopt` the symptom disappears anyway,
    because the tree then holds `Prefix{'-', 3}` and that prints as `-3`.

What the licence does NOT cover: anything that changes what the tree CONTAINS.
Folding, substituting a name away, discarding an expression and keeping its value
are not formatting, however pretty the result.

---

### 1.3 There is a third constraint the entry does not state: SL's global
initializer grammar

Verified IN LIVE SECOND LIFE on 2026-08-12, one form per script so that no
failure could mask another (`automate`, profile mge).  `lslcomp` agrees on every
row, but it is an old snapshot of SL's compiler and has been proved wrong before
-- on integer-literal overflow -- so the live run is the citation and lslcomp is
only the fast screen:

    integer a = -5;                    OK
    float   f = -1.5;                  OK
    list    L = [-1, -2.5];            OK
    integer a = 4294967295;            OK
    integer a = (5);                   ERROR : Syntax error
    integer a = (-5);                  ERROR : Syntax error
    string  s = ("x");                 ERROR : Syntax error
    list    L = [(1), 2];              ERROR : Syntax error
    vector  v = (<1.0,2.0,3.0>);       ERROR : Syntax error
    vector  v = <(1.0),2.0,3.0>;       ERROR : Syntax error
    integer a = 1 + 2;                 ERROR : Syntax error

So: **a global initializer may hold literals, names, aggregates of those, and a
leading minus -- and NOTHING else.  Not one parenthesis, anywhere in it.**  This
is the same rule `emitGlobalInit` (types.go:52) already encodes for the
`((float)-x)` spelling, stated in full.

Two consequences the units below depend on:

  - A faithful `--noopt` tree is NOT free to print itself at global scope.  It
    is already saved by `HoistNonConstGlobalInits`, which Translate runs
    specifically for the no-optimize path (optimize.go, the
    `if s.lexer.pragmas["no-optimize"]` block near the end of `Translate`): it
    `constEval`s each global initializer and hoists to `state_entry` whatever
    will not fold.  `isConstant` rejects a `*CompoundExpression`, so a
    parenthesised initializer takes the `constEval` arm and the parens come off.
    Every unit that changes what a global initializer's tree looks like must
    re-run the probe list above.
  - elslc's own front end is MORE PERMISSIVE here than SL: it accepts
    `integer a = (5);`.  So `#pragma verify-output` -- the re-parse guard, on
    for the whole test suite -- **cannot catch this class**.  `lslcomp` is the
    oracle; use it.

---

## 2. Scope

### 2.1 In scope

Items **1, 2, 3, 4, 6, 7, 8, 9** of `LOCAL/open/P1.md`, plus verification of the
suspected `$switch` case synthesis (done -- see 3.10; it is refuted).

### 2.2 Item 5 is OUT OF SCOPE -- do not add it back

Item 5 is the `'#' expression` -> `1 << expr` lowering (grammar.y:2938, cited in
the entry as :2764).  **Excluded by the maintainer.**  The reason: the `#`
syntax is deprecated and will be removed at some point, so moving the lowering
into a pass would be work thrown away twice -- once to write it, once to delete
it with the syntax.  Leave `doBinop(yyDollar[2], SHIFT_LEFT, ...One(), $2)`
exactly where it is.  If a later reviewer flags it as "the same class as items 2
and 4", it is; that is not a reason to move it.

### 2.3 Item 10 is a NAMED, DEFERRED PHASE -- since taken, 2026-08-13

Item 10 -- the LEXER discarding spelling -- gets section 8.  Its rows are listed
there with the decision each one needed.  **This plan did not make those
decisions**; the maintainer did, after the eight units above, and section 8
records what each row became.  All six rows are now done: five landed with the
source-excerpt field on 2026-08-13, and the last -- an escape that lowers to a
runtime `llChar`, together with the `%"..."` formatted string it shares its shape
with -- landed the same day, once it was seen that the literal "becomes an
expression" only because the LEXER lowers it, which under `--pp` it has no
business doing.

---

## 3. Re-verification, 2026-08-12: which items still reproduce

The enumeration in `LOCAL/open/P1.md` is from 2026-07-31 and 2026-08-04.  C51,
C53, C58, C60, C61, C62, C64, C69, C79, C80 and D54 have landed since; the
grammar.y line references in the entry have all moved.  Every item below was
re-checked by hand against `main @ b76a48e` (`v0.10.1-317`).  **Trust this
section, not the entry's line numbers.**

Corrected line references (current):

| Item | Entry says | Actually now |
|------|------------|--------------|
| 1 | (none) | `grammar.y:2971-2980`, the test is `isNumeric($2)` at `:2974` |
| 2 | -- | `types_util.go:1199-1265` (`doBinop` / `foldBinop` / `binop`) |
| 3 | `scope.go:376-388` | `grammar.y:3310-3319`; `lookupConst` at `scope.go:465-477` |
| 4 | `grammar.y:2730-2734`, `:2828`, `:2838` | `grammar.y:2904-2918`, `:3005-3013`, `:3014-3022` |
| 5 | `grammar.y:2764` | `grammar.y:2938` (out of scope) |
| 6 | `grammar.y:1162`, `:1180` | `grammar.y:1284-1290`, `:1292-1305`; `blockBody` at `scope.go:986-996` |
| 7 | `grammar.y:1688`, `:1702`, `:1743` | `grammar.y:1841-1857`, `:1859-1878`, `:1904`, `:1920-1929` |
| 8 | `grammar.y:777`, `:748` | `grammar.y:868` (`__LINE__`), `:839-848` (`$char`) |
| 9 | `types.go:2809` | `types.go:2951-2973` |
| 10 | `lex.go:2107-2112`, `:2129-2133`, `:1285` | `lex.go:2469` (`getString`), `:2526` (`getStringLit`); the CR row has CHANGED, see 8.1 |

### 3.1 Item 1 -- REPRODUCES, and the entry's asymmetry claim is now WRONG

    default { state_entry() {
        string s = ("x");   ->  string s = ("x");        kept
        integer a = (5);    ->  integer a = 5;           STRIPPED
        key k = ("abc");    ->  key k = ("abc");         kept
        vector v = (<1,2,3>); -> vector v = (<1.0, 2.0, 3.0>);  kept
        list L = ([1,2]);   ->  list L = ([1, 2]);       kept
        integer b = (a);    ->  integer b = (a);         kept
    } }

Reproduces exactly as recorded, INSIDE A FUNCTION.  But at GLOBAL scope all of
them are stripped now:

    string s = ("x");       ->  string s = "x";
    vector v = (<1,2,3>);   ->  vector v = <1.0, 2.0, 3.0>;
    string s = ("x" + "y"); ->  string s = "xy";

That is not the paren rule; it is `HoistNonConstGlobalInits` running in
Translate's no-optimize block (see 1.3), and it is REQUIRED -- SL refuses every
one of the parenthesised forms.  **Correct P1.md: the "a string constant keeps
its parentheses" asymmetry holds only in a function body.**

The entry guesses the strip "was added to make a later constant fold easier to
pattern-match".  That guess is CORRECT and provable: `-(1.5 * 2.0)` folds today
only because the paren production hands the unary-minus production a bare
`*FloatConstant` instead of a `*CompoundExpression`.  Which is exactly why U2
must not land before U1.

### 3.2 Item 2 -- reproduces as recorded (partially advanced by branch `pp`)

`doBinop` (types_util.go:1210) calls `binop(..., fold: !yy.noFold())`, so under
`no-optimize` no fold happens and a real `*Binop` is built.  With the pragma
off, the parser still folds everything.  Unchanged from the entry.

New, useful datum: **the corpus already exercises the no-fold path on 328
files** (see 4.3), so the risk in U7 is concentrated on the DEFAULT path, not on
the no-optimize one.

### 3.3 Item 3 -- REPRODUCES verbatim

    $const A = 5;  integer x = A;  integer y = A;
    --noopt ->  integer x = 5;  integer y = 5;

Still the most consequential, still hard-blocks P2.

**The entry does not record the single most important fact about it: the
destination pass already exists and already does the whole job.**
`ExpandConst` (optimize-const.go:41), called from `Translate`
(optimize.go:211), walks every `*LValue` whose `Source.Node` is a `*Const` and
replaces it with `cloneExpr(v.Value)`.  The parser's substitution is redundant
with a pass that has run on every compile for a long time.

### 3.4 Item 4 -- REPRODUCES, and is worse than recorded

    global   integer q = -3;      ->  integer q = 4294967293;   (recorded)
    local    integer r = -7;      ->  integer r = 4294967289;   (NOT recorded: locals too)
    local    integer s = (integer)-4;  ->  (integer)4294967292;
    local    float   h = (float)-8;    ->  (float)4294967288;
    local    float   g = -2.5;    ->  float g = ((float)-2.5);
    global   float   f = -1.5;    ->  float f = -1.5;

Two corrections to the entry:

  - The `4294967293` symptom is **not confined to globals**; every negative
    integer literal in the script prints unsigned, in every mode.
  - `4294967293` is not produced by the fold.  It is produced by
    `IntConstant.String()` (types.go:1592), which is `fmt.Sprintf("%v",
    uint32(i.Val))` -- unconditional.  The FOLD is what puts a negative value
    into an `IntConstant` in the first place, so U1 does remove the symptom for
    a written literal, exactly as the entry says.  But note the printer's
    choice is independent and survives; see 9.4.
  - `((float)-2.5)` for a local `float g = -2.5;` is a deliberate PRINTER
    optimization (one Mono byte cheaper than `-2.5`, plus the C71 `--1e3000`
    re-lex fix), documented at types.go:990-1013.  It is not a parser artefact
    and U1 must not disturb it.

### 3.5 Item 6 -- REPRODUCES, and its history REFUTES the entry's framing

Braceless `if` / `else` / `while` / `for` / `do` bodies all come out braced,
under `--noopt` and `--pp` alike.  Confirmed.

But the entry says "This one may be a deliberate simplification rather than an
accident -- decide, do not assume", and the answer is in git:
**`e5db0da`, 2026-07-25, "parse: normalize compound-statement bodies to
blocks"** -- six days before the enumeration was written.  It was added on
purpose, for reasons that still hold:

  - passes that reason about block structure need a real `Block`;
    `sliceEnclosingStmt` was synthesizing one on the spot for want of it;
  - it made `atBodyTail` able to see through the `*AStatement` wrapper, which
    ENABLED tail-recursion elimination in `test-if`;
  - it changed five goldens, all improvements, including OPTIMIZED output.

That last point is decisive for this plan: **reverting the wrap would change
optimized output, which constraint 1.1 forbids.**  See U8 for how item 6 is
satisfied without reverting it.

### 3.6 Item 7 -- reproduces for `$enum` and for the common `$const`; PARTIALLY
FIXED for `$const`

    $const B = 1 + 2;             ->  the value 3 is stored, expression gone
    $const K = (key)"abc";        ->  the EXPRESSION is kept
    $const D = 512.0 / 303.0;     ->  the EXPRESSION is kept

The keep-the-expression machinery already exists: `grammar.y:1841-1857` runs
`constEval($3)` and, when it returns nil (no writable literal for the value),
stores `$3` itself and validates it with `isConstExpr`.  That arrived with
`886f4d3` (2026-08-05, "a constant does not have to be a literal", U5/C52) --
AFTER the 2026-08-04 note.  **Correct P1.md: item 7's `$const` half is a matter
of preferring the expression always, not of inventing the ability to keep it.**

`$enum` is unchanged: both productions synthesize `*IntConstant` values
(`grammar.y:1904`, `:1926-1929`) and the start-value form calls `constEval($7)`.

### 3.7 Item 8 -- SPLITS.  `__LINE__` reproduces; `$char` is ALREADY CORRECT

    integer l = __LINE__;   --noopt ->  integer l = 2;      --pp -> integer l = 2;
    string  c = $char(65);  --noopt ->  string c = "A";     --pp -> string c = $char(65);

`$char(N)` builds `&Call{Name: "$char"}` -- a FAITHFUL node -- and the lowering
lives in `ExpandLen` (optimize-expand.go:326), a Translate pass.  That is
exactly the shape P1 asks for, and `--pp` proves it: the call survives to the
printer.  **Correct P1.md: item 8's `$char` half is done, and is the worked
precedent for the rest of the item.**  Only `__LINE__` (`grammar.y:868`) is
still folded in the parser.

### 3.8 Item 9 -- reproduces as code, but appears to be UNREACHABLE

`StringConstant.Binop` (types.go:2951-2973) still mutates its operand in place
(`es.Val = s.Val + es.Val; bo.Left = es; return bo`).  Under `no-optimize` it is
suppressed, as recorded.

New finding: **the branch does not fire even with optimization on.**

    llOwnerSay("a" + ("b" + x));   optimized ->  "a" + ("b" + x)      NOT rewritten
    llOwnerSay(("a" + "b") + x);   optimized ->  "ab" + x             (ordinary fold)

The guard needs the right operand to be a bare `*Binop` with `Op == '+'`.  The
paren production wraps `("b" + x)` in a `*CompoundExpression`, and `+` is
left-associative, so no unparenthesised source shape puts a `+` Binop on the
right of a `+`.  U6 must PROVE this before deleting anything -- see U6 for the
instrumented proof -- but if it holds, item 9 is dead code, its removal is free,
and there is no lost optimization for U7 to port.

### 3.9 Item 10 -- one row has changed; see section 8

### 3.10 The `$switch` suspicion is REFUTED

`switch_case` (grammar.y:1787-1808) stores `Exprs: $3.Exprs` -- the raw case
values from an `expressionlist`, plural because one label may carry several.  No
equality is manufactured.  The `x == 1` comparison is built by `Switch.Expand`,
reached from `ExpandSwitchAndSlice` (optimize-expand.go:467), which is a
Translate pass.  `Case` (types.go:451) has no field that could hold a
comparison.

The entry's evidence -- that the pre-git `Switch.String()` printed `if (%v)`
with `c.Expr` -- describes the printer-as-backend era, not the current tree.
**Nothing to do.  Record it closed in P1.md.**

### 3.11 A note on the whole re-verification

Nothing in items 1-9 has been fixed outright since the enumeration.  What HAS
changed is that three of them turned out to be cheaper than the entry implies
(1, 3, 8), one turned out to be dead (9), one has a documented rationale that
constrains the fix (6), and one is riskier than it looks (2).  That is the
shape of the plan below.

---

## 4. The instrument: how every unit proves itself

Three checks.  Run all three for every unit.  None of them is optional and none
of them substitutes for another.

### 4.1 The unit test suite

    cd /Users/claude/lsl/eLSL && go test ./script/...

Green before the unit, green after.  ~75 seconds.  It already carries two guards
this plan leans on: `#pragma verify-output` is forced on for every case
(`TestMain`), and `SharedNodes()` is asserted empty for every case
(`grammar_test.go:603`).

If a golden changes, the unit's commit message must say which one and why, in
the style of `e5db0da`.  A golden that changes in OPTIMIZED output is a
constraint-1.1 violation until proved otherwise.

### 4.2 The corpus, twice

Write this to `/tmp/p1-corpus.sh` (it is not committed; it is reproduced here so
every unit uses the same instrument):

    #!/bin/sh
    # usage: p1-corpus.sh <elslc-binary> <outdir> [extra elslc flags...]
    ELSLC="$1"; OUT="$2"; shift 2
    mkdir -p "$OUT"
    awk -F'\t' '{print $1 "\t" $2 "\t" $3}' /Users/claude/src.lsl/MANIFEST.tsv |
    while IFS='	' read -r tree path mode; do
      case "$mode" in header|include) continue ;; esac
      root=/Users/claude/src.lsl
      [ "$tree" = "src.elsl" ] && root=/Users/claude/src.lsl/src.elsl
      key=$(printf '%s/%s' "$tree" "$path" | tr -c 'A-Za-z0-9._-' '_')
      case "$mode" in
        plain)         (cd "$root/$(dirname "$path")" && "$ELSLC" --norc "$@" "$(basename "$path")") ;;
        plain-root)    (cd "$root" && "$ELSLC" --norc "$@" "$path") ;;
        enhanced)      (cd "$root/$(dirname "$path")" && "$ELSLC" --norc -P enhanced "$@" "$(basename "$path")") ;;
        enhanced-root) (cd "$root" && "$ELSLC" --norc -P enhanced "$@" "$path") ;;
      esac >"$OUT/$key.out" 2>"$OUT/$key.err"
      printf '%s\t%s/%s\n' "$?" "$tree" "$path"
    done

Notes on the manifest, because getting this wrong invalidates the whole check:

  - `MANIFEST.tsv` has NO header row and three tab-separated columns:
    **tree, relative path, mode**.  Join columns 1 and 2 for the file.
  - the two trees have DIFFERENT roots: tree `src.lsl` is rooted at
    `/Users/claude/src.lsl`, tree `src.elsl` at
    `/Users/claude/src.lsl/src.elsl`.  Root-relative `#include`s resolve
    against the file's own tree root, not against the corpus root.  Getting
    this wrong turns 2 baseline failures into 11 and hides real ones.
  - `header` and `include` rows do not compile standalone and are skipped.
    341 rows remain.
  - `-root` modes compile from the tree root, the others from the file's own
    directory.

Then, for each unit:

    # BEFORE the change, from a clean tree
    make && cp elslc /tmp/elslc.before
    /tmp/p1-corpus.sh /tmp/elslc.before /tmp/c-opt.before          > /tmp/rc-opt.before
    /tmp/p1-corpus.sh /tmp/elslc.before /tmp/c-noopt.before --noopt > /tmp/rc-noopt.before

    # AFTER
    make && cp elslc /tmp/elslc.after
    /tmp/p1-corpus.sh /tmp/elslc.after /tmp/c-opt.after           > /tmp/rc-opt.after
    /tmp/p1-corpus.sh /tmp/elslc.after /tmp/c-noopt.after --noopt  > /tmp/rc-noopt.after

    diff -r /tmp/c-opt.before   /tmp/c-opt.after     # MUST be empty
    diff    /tmp/rc-opt.before  /tmp/rc-opt.after    # MUST be empty
    diff    /tmp/rc-noopt.before /tmp/rc-noopt.after # MUST be empty (same files compile)
    diff -r /tmp/c-noopt.before /tmp/c-noopt.after   # the EVIDENCE; read it

Each run is about 16 seconds.

The `--noopt` diff is the unit's proof of work.  The commit message must
characterise it: how many files changed, how many lines, and a representative
hunk.  A `--noopt` diff that is EMPTY means the unit did not do its job.

### 4.3 Baselines as of `main @ b76a48e` (2026-08-12)

Record these once; they are what "unchanged" means.

    optimized:  341 files,  339 exit 0,  2 exit 1
    --noopt:    341 files,  328 exit 0, 13 exit 1

The failures are pre-existing and unrelated to P1.  A unit that changes the
COUNT has broken something.

    both modes (2):
      src.elsl/Display Attribute Table.elsl   E9003: HUD/hud.h: include not found
      src.lsl/Magic/Compass/Age_Script.elsl   E1043: redeclaration of list monthDays

    --noopt only (11):
      9 x src.elsl/Magic/Backdrop/*.elsl      E2005: float && integer: invalid type
                                              combination, inside a stencil
                                              instantiation -- the boolean-extension
                                              lowering does not run under --noopt
      src.lsl/m/Compassette_Scanner.lsl       E4006: $error requires optimization
      src.lsl/m/Vase_Script.lsl               E4006: $error requires optimization

The two `$error` refusals are by design.  The nine `E2005` are a real
`--noopt` gap and the `E1043` looks like drift since the corpus was harvested on
2026-08-10; both are noted in section 9 as separate findings, NOT as P1 work.

### 4.4 The SL oracle, for the global-initializer rule only

Fast screen, and enough while iterating:

    printf 'integer a = (5);\ndefault { state_entry() { llOwnerSay("x"); } }\n' > /tmp/g.lsl
    lslcomp /tmp/g.lsl        # empty output = accepted; "ERROR : Syntax error" = refused

Ground truth, and what a unit reports:

    automate /tmp/g.lsl       # a syntax error prints as "(0, 12) : ERROR : Syntax error"

ONE FORM PER SCRIPT.  A global-scope syntax error kills the whole compile, so a
script holding six probes tells you only that one of them failed, and which one
is then a guess.  This is how the 1.3 table was measured.

`lslcomp` agreed with SL on every row of that table, which is worth knowing but
is not a licence to trust it alone: it is an old snapshot and it has been wrong
before, on integer-literal overflow, where SL clamps and lslcomp truncates.  Use
it to iterate and confirm the final answer live.

Run the probes of 1.3 for any unit that can change the printed shape of a global
initializer -- U1, U2, U4, U7.  elslc's own re-parse guard cannot see this class
(1.3).

### 4.5 A test case per unit

Every unit adds cases to `script/test_cases/`.  Format: `script/Testing.md`
(canonical).  Two shapes are used here:

  - **an `OUTPUT:` case whose own `INPUT:` opens with `#pragma no-optimize`**,
    which is how you pin unoptimized text -- see the existing
    `test_cases/test-noopt-parser-fold`, whose last case does exactly this;
  - **a `RESULT:` case**, which the harness runs three times -- unoptimized,
    optimized, and over the re-parsed emitted text -- and which is therefore
    the check that the relocation did not change what the program MEANS.

Add to `test-noopt-parser-fold` where the case is about the parser no longer
folding; create `test-noopt-faithful` for the rest.  Do not weaken a `RESULT:`
to make leg 3 pass; a leg-3 failure is an emission defect.

And a third shape, for the units whose result the printer is entitled to
normalise away (U2, U8 -- see 1.2a):

  - **a Go test that parses and asserts the NODE SHAPE.**  `(5)` surviving as a
    `*CompoundExpression`, or a braceless body's `*Block` carrying `braceless`,
    is the deliverable; whether either shows up in the text is the printer's
    business.  Pin the tree, not the text, and say in the test comment that the
    text is deliberately not pinned.

---

## 5. The units, in dependency order

    U1  item 4  unary minus            -> installs the pass-side scalar fold
    U2  item 1  redundant parentheses  -> needs U1
    U3  item 3  $const reference       -> independent; the P2 hard-blocker
    U4  item 7  $const/$enum value     -> needs U3
    U5  item 8  __LINE__               -> independent
    U6  item 9  StringConstant.Binop   -> independent; must precede U7
    U7  item 2  doBinop                -> needs U1, U2, U6
    U8  item 6  braceless bodies       -> last; the invasive one

Why this order: U1 first because it is the acceptance test the maintainer named
AND because it puts a scalar unary-minus fold into `Rewrite`, which U2 and U7
both need in order to keep optimized bytes identical.  U2 second because it is
the smallest change in the plan (delete a two-branch `if`) against a destination
that already exists, so it is the cheapest possible test of the whole method.
U3 and U4 are the P2 blocker and its second half, and U4 cannot land first
because both touch the same const-resolution path.  U5 and U6 are small and
independent and are placed where they get a quiet baseline.  U7 is last of the
folding work because it is the riskiest and wants every other fold already
proved.  U8 is last because it is the only item that changes what passes see.

U3, U5 and U6 do not depend on U1/U2 and could be worked in parallel; they are
sequenced anyway so that each lands on a corpus baseline that only one unit has
moved.  A subagent must not start a unit while an earlier one is uncommitted.

---

## U1.  Item 4: unary minus over a numeric literal

**DONE 2026-08-13, eLSL 55de50c.**  Read U1.6 before reading U1.2 or U1.3: both
were wrong about where the fold goes, and the sections below are left as written
so the reasoning is auditable.  The two corrections propagate: section 1.2a,
section 3.4, U1.4 and section 10 all claim the faithful tree prints `-3` at
global scope on its own, and it does not.

### U1.1 What is wrong

`grammar.y:2904-2918` folds `-` onto an `*IntConstant` / `*FloatConstant` as it
parses, and `grammar.y:3005-3013` / `:3014-3022` repeat the fold inside the two
`'(' typename ')' '-' constant` typecast productions.  None of it is gated by
`no-optimize`.

### U1.2 Where it lands, and why there

`Rewrite`, in the `case *Prefix:` arm at **optimize-rewrite.go:117**, beside the
existing `negateContainer` fold.  That arm's own comment says why it is the
right place and why it is currently half-built:

    // grammar.y folds `-` onto a scalar constant as it parses, which is why no
    // pass has ever needed a unary fold, but it cannot do that for a container

So the container half of exactly this fold is already there, for exactly this
reason, in exactly this pass.  U1 adds the scalar half and takes the parser's
away.  `Rewrite` runs in both optimize loops, to fixpoint, which is what makes
the fold reach a negation exposed by an earlier fold.

Do NOT put it in `constEval`: `constEval` already handles
`Prefix{'-', IntConstant|FloatConstant}` (types_util.go:717-729) and that is why
every value-consumer -- `$const`, `$enum`, a global initializer,
`HoistNonConstGlobalInits` -- keeps working the moment the parser stops folding.
What is missing is a fold that rewrites the TREE so the emitted text is
unchanged.

### U1.3 The change

1. `grammar.y`, `unaryexpression : '-' expression`: delete the type switch;
   always build `&Prefix{yy: yyDollar[1], Op: '-', Right: $2}`.
2. `grammar.y`, both `'(' typename ')' '-' <CONSTANT>` productions: build
   `Value: &Prefix{yy: yyDollar[4], Op: '-', Right: &IntConstant{...}}` (resp.
   `FloatConstant`).  Keep the productions themselves -- they exist because `-5`
   is not a `unarypostfixexpression`, so `(integer)-5` parses only from here.
3. `cd script && make` (grammar.y changed).
4. `optimize-rewrite.go`, the `case *Prefix:` arm: when `t.Op == '-'` and
   `unwrapExpr(t.Right)` is an `*IntConstant`, replace with
   `&IntConstant{yy: t.yy, Val: -v.Val}`; same for `*FloatConstant`.  Order it
   AFTER the existing `negateContainer` attempt so the container path is
   untouched.

### U1.4 What must NOT change

  - `FloatConstant.String()`'s spellings: `((float)-2.5)` in a body, bare
    `-2.5` under `emitGlobalInit`, `1e3000` / `-1e3000`, `(float)"nan"` and
    `(float)"-nan"`.  U1 changes when a `FloatConstant` acquires a negative
    value, not how it prints one.
  - **Non-finite floats must fold in the pass.**  The parser folds `-1e3000`
    into `FloatConstant{-Inf}` today, which prints `((float)-1e3000)` in a body.
    If the pass declines to fold it the tree keeps `Prefix{-, FloatConstant{+Inf}}`,
    which prints `-1e3000` -- fewer bytes, therefore a constraint-1.1 violation.
    Fold every scalar, finite or not.  `-0.0` also folds: `math.Signbit`
    survives negation and `FloatConstant.String` has a dedicated arm for it.
  - The `--` paste hazard is ALREADY handled and needs no new code:
    `unaryOperand` (precedence.go:196-208) parenthesises a nested `*Prefix` and
    consults `pastes()`, so `- -3` prints `-(-3)` and never `--3`.  Verify it,
    do not re-implement it.
  - Optimized bytes.  In particular `(integer)-4` must still emit
    `(integer)4294967292`: the new fold produces `IntConstant{-4}` inside the
    cast and `optimizeTypecast` collapses the cast, as today.
  - **`IntConstant.String()` is OUT OF SCOPE and must not be touched** (decided
    2026-08-13, see 1.2a).  It prints a negative as its unsigned 32-bit form,
    which is where the entry's `4294967293` comes from -- not from this fold --
    and that spelling is C69's measured 1-byte win: a literal under a unary minus
    costs one Mono byte more than a positive one.  Changing it would reverse a
    measured optimization and would move optimized bytes, so it belongs to its own
    task with its own measurement if anyone ever wants it.  U1 does not need it:
    once the parser stops folding, the `--noopt` tree holds `Prefix{'-', 3}` and
    prints `-3` on its own.

### U1.5 Verification

  - 4.1, 4.2, 4.4 (the eleven global probes; a leading minus is legal, so this
    should be clean -- confirm it).
  - the named acceptance test, both scopes:

        integer q = -3;
        default { state_entry() { integer r = -7; llOwnerSay((string)(q+r)); } }

    under `--noopt` must print `integer q = -3;` and `integer r = -7;`.
  - a `RESULT:` case covering `-3`, `-2.5`, `- -3`, `(integer)-4`, `(float)-8`,
    `-<1,2,3>`, `-0.0` and `-1e3000`, so all three legs assert the meaning is
    unchanged.
  - expect the `--noopt` corpus diff to be LARGE.  3897 occurrences of a
    `42949xxxxx` literal exist in the OPTIMIZED corpus output today; the
    unoptimized figure will be at least that.

---

### U1.6 What U1 actually did, and the two things this plan got wrong

**The fold does NOT go in `Rewrite`.**  `Rewrite` runs after constant
propagation, so it cannot tell a minus the author WROTE -- which the parser
folded, printing `((float)-2.5)` -- from a minus over a PROPAGATED name, which
deliberately reached the printer unfolded as `-0.5`.  Both are
`Prefix{'-', FloatConstant}` by then.  Measured both ways: a float arm keeps the
corpus byte-identical but moves four goldens, two of them DEARER; no float arm
moves 29 corpus files.  Section 20 of OptimizerSafety.md also says that arm must
stay `*IntConstant`-only, so U1.3 step 4 contradicted a documented invariant.

It went to `FoldNegatedLiterals` (`optimize-negate.go`) instead, called from
`Translate` ahead of everything that touches the tree and skipped under
`no-optimize`.  Running before propagation means it sees exactly the shapes the
parser saw and never a propagated one.  **The top of Translate is load-bearing:**
later placement leaves an integer vector component where the int->float coercion
wanted a literal to promote, and moves bytes.

**The global does NOT print itself.**  `HoistNonConstGlobalInits` `constEval`s
anything that is not `isConstant`, and a `*Prefix` is not, so `IntConstant{-3}`
was back before the printer ran.  `negatedGlobalLiteral` (`optimize-init.go`) now
lets a `Prefix` over a numeric SCALAR through unhoisted.  Measured in live SL:
`integer m = -2147483648;`, `float z = -0.0;` and `float g = -1e3000;` all
compile at file scope and read back as -2147483648, -0.000000 and -Infinity.
Vectors, rotations and list elements keep folding -- a bare minus is measured
legal for scalars only.

**Files U1 touched**, since section 7's table is out by half: `grammar.y`,
`optimize-negate.go` (new), `optimize.go`, `optimize-init.go`,
`optimize-math.go`, `optimize-rewrite.go` (comments only), plus tests.

**U2 has less to do than section 7 says**: its global-scope destination is
already exercised, and `negatedGlobalLiteral` sits just ahead of the `constEval`
arm U2.2 relies on.

### U1.7 The hazard every remaining unit should grep for

U1 walked into a pre-existing miscompile (C83, fixed in 55de50c): `mathFloat`
narrows an unobserved float `0.0` to integer `0` and only ever refused a
NEGATIVE zero, so a minus standing in the PARENT went unseen and
`<0.0, 0.70711, -0.70711, -z>` lost its sign.

Generalise it, because it is the shape of this whole migration: **a pass that
pattern-matches a literal now meets a `Prefix` -- or a `CompoundExpression`, or an
unwrapped block -- over one, and a guard keyed on the FOLDED value is not keyed on
the value the author WROTE.**  Two known instances waiting for U2 and U7:
`wrapExpr` (types_util.go:1451) and `HoistNonConstGlobalInits` both short-circuit
on `isConstant`, which a `*CompoundExpression` also fails.  Expect U2 to widen
the same 10-line paren effect U1 saw, and diff that count deliberately.

---

## U2.  Item 1: parentheses around a numeric literal are preserved

**DONE 2026-08-13, eLSL 084deee.**  Landed as U2.3 describes, one grammar line.
Three corrections, none of which changed the unit:

  - **U2.4's byte-identity worry does not materialise**, because it was predicated
    on the plan's version of U1.  U1 as landed has no float arm in `Rewrite` and
    `FoldNegatedLiterals` switches on the bare `t.Right`; `unwrapCompound` removes
    the wrapper and the fold still completes.  This settles an open question from
    U1: **`FoldNegatedLiterals` must NOT acquire an `unwrapExpr`.**
  - **U1.7 predicted U2 would widen U1's 10-line paren effect.  It shrank it** --
    5 lines, +5 parens.  A parenthesised bare numeric literal is rare in real
    source; almost every source paren already wrapped a non-literal and already
    built a `*CompoundExpression`.  Neither named `isConstant` short-circuit broke.
  - `(integer)((5))` emits `(integer)(5)`, not `(integer)((5))`: the typecast
    production does not represent its own parens, so one layer is a pre-existing
    printer loss unrelated to U2 (before U2 it emitted `(integer)5`).

**A trap this left, for whoever touches the global path:** `integer a = -(5);`
now emits `4294967291` where between U1 and U2 it emitted `-5`, because
`negatedGlobalLiteral` tests the BARE operand and a wrapped literal falls through
to `constEval`.  Legal, means -5, zero corpus occurrences.  **Do not fix it by
widening that test to look through the wrapper** -- emitting `-(5)` at file scope
is a syntax error at upload.  The only correct fix strips the wrapper and keeps
the `Prefix`, and it needs section 1.3's probes re-run.  The plausible real shape
is `integer a = -(SOME_CONST);`.

**Two facts for every later unit:**

  - **`LSLParse.Parse` runs `optimize()` before returning**, so a unit whose
    deliverable is a PARSE tree must drive `newLexer` + `lex.parse()` and read
    `lex.script`.  `parenkept_test.go` is the worked example.
  - **`lslcomp` writes `<base>.out` beside its input**, so probing a file named
    `*.out` makes it clobber its own input and every row reads
    `(0, 0) : ERROR : Syntax error`.  Name emitted probe files `*.lsl`.

### U2.1 Decision, already made

**Parentheses are PRESERVED.**  They are part of what the author wrote.  That
this costs two bytes per occurrence does not make it a tidy-up; it makes it an
optimization, which is precisely the thing that should happen later.

### U2.2 Where it lands, and why there

`unwrapCompound` (optimize-rewrite.go:477-502), which already removes redundant
`*CompoundExpression` wrappers -- `((e))`, `(constant)`, `(lvalue)`, `(call)` --
and is already reached from `Rewrite`.  It is strictly more general than the
parser's rule: the parser strips only around a numeric literal, `unwrapCompound`
strips around any `isConstant`.  Nothing needs to be written; verify it.

At GLOBAL scope the destination is `HoistNonConstGlobalInits`, running in
Translate's no-optimize block, which `constEval`s an initializer that is not
`isConstant` -- and `isConstant` rejects a `*CompoundExpression`, so the parens
come off there too.  This is what keeps `--noopt` global output legal (1.3).

### U2.3 The change

`grammar.y:2971-2980`: delete the `if isNumeric($2) != 0 { $$ = $2 } else` and
always build the `&CompoundExpression{yy: yyDollar[1], Expr: $2}`.  Then
`cd script && make`.  That is the whole unit -- if the corpus is clean.

`isNumeric` (types_util.go:277) has other callers (`isNumber`, `toFloat`); leave
it alone.

### U2.4 What must NOT change

  - Optimized bytes.  This is where U1 earns its place: without the pass-side
    unary fold, `-(5)` becomes `Prefix{-, CompoundExpression{IntConstant}}`,
    `unwrapCompound` reduces it to `Prefix{-, IntConstant{5}}`, and nothing
    folds it -- the output would print `-5` where it used to print
    `4294967291`.  Smaller, and still a violation.
  - `--noopt` GLOBAL output must stay parenthesis-free.  Run all eleven probes
    of 1.3.  This is the one check the compiler's own guard cannot do for you.
  - `'(' expression ')' slice` (grammar.y:2982) is a different production and is
    untouched.

### U2.5 Verification

  - 4.1, 4.2, 4.4.
  - a `#pragma no-optimize` `OUTPUT:` case pinning that a body keeps `(5)`,
    `((7))`, `(1.5)`, `("x")` and `(a)`, and that a GLOBAL `integer a = (5);`
    still emits `integer a = 5;`.
  - a `RESULT:` case for `-(1.5 * 2.0)` and `(integer)((5))`, which are the two
    shapes whose fold depended on the parser handing a bare literal upward.

---

## U3.  Item 3: a `$const` reference keeps its name

**DONE 2026-08-13, eLSL 2216c66.**  The emitted text is UNCHANGED in both modes,
which is the correct outcome and not a shortfall: `$const` does not exist in
standard LSL, so the name cannot survive into emitted LSL, and `ExpandConst` runs
from `Translate` in every mode.  What unblocks P2 is the name being in the tree.

**U3.4 step 2 is WRONG.**  Do not teach `newLValue`'s `*Const` arm to accept any
type: `A.x` on a scalar const goes E1052 -> E0020 and `S.x` on a string const
goes E2007 -> E0020, and E1052 is the RIGHT answer in a position a `$const`
cannot occupy.  A dedicated `constRef`, used only in the READ position, leaves
every other `newLValue` caller bit-for-bit as today.

**Step 3 is right but incomplete**: `constEval`'s new `*LValue` arm must CLONE
(callers store the result in the tree), and `isConstExpr` needs the matching arm
or `$const E = D;` for an unfoldable D is E0008.

**Two things the plan missed entirely**, both found by breakage:

  - `ExpandConst` must ITERATE to a fixpoint.  A const's value can hold another
    const reference, and a node `Replace`d into a slot the walk already dispatched
    from is never revisited -- one pass emitted a `$const` name into the output.
  - `stencilSlotFold` needs a deref.  `constEval` cannot serve it: it declines
    exactly the values the slot fold exists for.

**Two refusals worked BY ACCIDENT** and now ask explicitly, because the parser
used to hand them a literal: `plainTarget` (E3030) and the `:=` guard (E3029).
`test-plain-name-target`'s header comment still describes the old mechanism.

**The shared-node clone is GONE, not moved.**  `constRef` hands out no piece of
the `*Const`; `cloneExpr` in `ExpandConst` is the surviving guard.  Proved by
wiring `SharedNodes()` into `checkTree` over all 341 corpus files in both modes
(zero reports) AND confirming the probe was live by forcing unconditional output,
rather than trusting a silent pass.

**For U4**, which inherits this machinery: the `constEval`/`isConstExpr` arms,
`constDeref` and the `ExpandConst` fixpoint stop being edge-case insurance and
become the common path once a `$const` stores an expression rather than a value.
U4 will also meet the `<5, 2.0, 3.0>` spelling often -- an int-valued const
component in a float slot.  It is verified legal in live SL at global and local
scope and the value is identical, but if it is ever to be preserved the place is a
pass-side int->float slot promotion, NOT a coercion inside `ExpandConst`.

**For U5**: `$char` takes a literal `INTEGER_CONSTANT` token, so `$char(A)` is a
syntax error before and after -- there is no const-argument case to handle.

### U3.1 Why this one matters most

The name `A` never enters the AST, so no printer can recover it.  P2 is
impossible until this moves.  It is also the item that manufactured a shared-node
hazard, which is the bug class that has produced miscompiles in this project
repeatedly.

### U3.2 Where it lands, and why there

**`ExpandConst`, optimize-const.go:41, called from `Translate` at
optimize.go:211.**  It already does exactly this job -- walk every `*LValue`
whose `Source.Node` is a `*Const`, `Replace(t, cloneExpr(v.Value))` -- for every
compile.  The parser's substitution is redundant with it.

Note what this does and does not buy:

  - **`--pp` gains the name**, because `--pp` returns before `Translate` runs
    (lex.go:717).  That is P2 unblocked.
  - **`--noopt` does NOT gain the name.**  `--noopt` runs Translate, so
    `ExpandConst` still substitutes.  That is correct: `--noopt` means
    "translated but not optimized", and a `$const` is an eLSL construct whose
    lowering is substitution.

### U3.3 The clone: what happens to it

`lookupConst` (scope.go:465-477) clones because parser substitution put one node
in several places.  **The clone does not become unnecessary; it moves, and it is
already at the destination.**  `ExpandConst` calls `cloneExpr`
(optimize-const.go:7-39), whose closing comment records the same bug from the
other end:

    // Returning e itself here left the Const's OWN value node standing in the
    // use site, so the node had two parents (the Const and the use) and, with
    // the const used twice, two use sites shared one node.

So: delete `lookupConst` together with the substitution, and do NOT weaken
`cloneExpr`.  Prove it rather than assume it -- `SharedNodes()` is asserted
empty for every test case (`grammar_test.go:603`) and `checkTree` runs inside
both optimize loops, so the suite is already the instrument; the corpus run is
the rest of it.

`lookupConstComponent` (scope.go:500) STAYS.  It is not the same thing: the base
of a `.` must be an lvalue in LSL, so an unfolded `<1,2,3>.x` is a syntax error
at upload (see `reference_field_base_substitution`).  A component of a `$const`
vector has to be folded at the point where both the name and the value are in
hand, or refused.

### U3.4 The change

1. `grammar.y:3310-3319`, `lvalue : identifier`: drop the `lookupConst` branch;
   always `$$ = yyDollar[1].newLValue($1)`.
2. `scope.go`, `newLValue`: the `case *Const:` arm currently reports
   **E1052 "not a variable"** for any const whose value is not a `*List` or
   `*StringConstant`.  That refusal is what the parser substitution was hiding.
   Teach it to accept a `*Const` of any type and set `kind = t.Value.GetType()`,
   so the `*LValue` is typed and carries `Source`.  Without this every scalar
   `$const` use becomes E1052 -- this is the step that turns a two-line unit
   into a real one.
3. `types_util.go`, `constEval`: add an `*LValue` arm that follows
   `Source.Node.(*Const)` and evaluates its value.  **This is load-bearing**:
   `$const B = A + 1;` and `$const C = <A, B, 0>;` work today only because the
   parser had already substituted `A`.  Without the arm `newConst`'s `constEval`
   returns nil, `isConstExpr` rejects the `*LValue`, and a chained `$const`
   becomes E0008 "consts must be constants".  Verify with:

        $const A = 5;
        $const B = A + 1;
        $const C = <A, B, 0>;
        integer g = A * 2;

4. `scope.go`, delete `lookupConst`.
5. `optimize-const.go`: `getConstValue` (line 63) dereferences
   `p0.Source.Node` with no nil check on `Source`.  More `*LValue`s with a
   `*Const` source now flow past its two callers
   (optimize-rewrite.go:1496, :1582); add the guard.
6. `cd script && make`.

### U3.5 What must NOT change

  - **`E3009 "cannot assign to a constant"` and `E3010/E3011 "cannot
    increment a constant"` must still fire.**  They are keyed on
    `isLiteralConstant(t.Left)` in `BasicChecks` (optimize-check.go:1302,
    :1338), which runs at optimize.go:245 -- AFTER `ExpandConst` at :211 -- so
    the literal is in place by then and the checks are unaffected.  Confirm with
    `$const A = 5; A = 3;` and `A++;`, which must still be refused.
  - `E1053`'s "not a variable, is ..." message for a name that is genuinely not
    a variable, and the `yy.lex.refused[name]` suppression (U17) around it.
  - `$const` of a `*List` or `*StringConstant`, which `newLValue` already lets
    through: it must keep whatever it does today.
  - optimized bytes; the `--noopt` corpus diff should be nearly EMPTY for this
    unit (see U3.2), so a large one means substitution moved somewhere it should
    not have.

### U3.6 Verification

  - 4.1, 4.2.
  - `--pp` on a script using a `$const`.  It currently fails with
    `E4065: $const A has no source form the pretty-printer can emit`, from
    `unprintable` (optimize-prettyprint.go).  **It must still fail** -- printing
    the DECLARATION is P2's job, and `Const.String()` still returns `""`.  What
    U3 changes is that the USE now survives as `A`.  Assert the E4065 is
    unchanged and note in the commit that P2's remaining work at this node is
    the declaration only.
  - a `RESULT:` case with a `$const` used twice in one expression and once
    inside a vector, which is the shape `bbcef29` was fixed for
    (`FloatConstant -> IntConstant` inside `<0.0, 0.0, 0.0>`).
  - chained-`$const` cases per U3.4 step 3.

---

## U4.  Item 7: `$const` and `$enum` keep the expression

**DONE 2026-08-13, eLSL d5a48a1.**  C82 fixed with it, as assigned.

**This is the first unit whose `--noopt` TEXT legitimately changes**, and any
brief demanding byte-identity there is wrong.  U3's text held still because
`ExpandConst` substitutes a const's VALUE; U4 changes what that value IS.  211
files, 5158 lines, every hunk a substitution and no file's line count changed.
Equivalence was MEASURED: all 211 changed outputs re-compiled through the
optimizer from both texts came out byte-identical, and the whole `--noopt` corpus
re-parses under `verify-output`.  Optimized output is byte-identical, which is the
gate that matters.

**How E0008 is kept identical -- the plan does not say, and it is the whole risk
of inverting the default.**  Ask the two questions in the other order:
`isConstExpr` first, `constEval` as the fallback.  That is today's
`!isConstExpr && constEval == nil` rewritten, so the discrepancy set between the
two predicates keeps its old behaviour and no new `isConstExpr` arms are needed.

**The `$enum` guard rests on a wrong premise; no new field, no U4b.**  The derived
values are a SYNTHESIS, not a transcription -- the author wrote a bare name -- so
keeping them as `*IntConstant` is already faithful.  Only the start value is the
author's expression, and it belongs in the first `*Const`.

**A defect the corpus cannot catch:** three consumers switch on the value's KIND
-- `newLValue`'s `*Const` arm, `checkSlice`'s, and `lookupConstComponent` -- so
`$const T = "ab" + "cd"; T[0]` and `$const V1 = V0; V1.y` became E1052 in the
DEFAULT mode too.  `constShape` evaluates on demand and falls back to the stored
expression; `evalFloatWide` has no `*LValue` arm, so `constShape` is what feeds it
a shape it can read.

**Take the `-P print-tree-pre` handover dump under `--noopt`.**  In the default
mode `doBinop` has already folded `1 + 2`, so the dump shows `IntConstant (3)` and
a working unit looks like a failed one.

**For U7, and it is a shipping regression if ignored:** `constEval`'s `*Binop` arm
has no `*List` result arm, so `$const L = [1,2] + [3]; L[1]` is E1052.  Today only
`--noopt` reaches it, because `doBinop` folds in the default mode; U7 makes the
default mode reach it too.  Filed as C84 -- decide it before U7, not after.

**For U6:** `StringConstant.Binop`'s in-place mutation can now reach a `$const`'s
stored value, since `$const S = "a" + "b";` stores a `*Binop` whose operands
`constEval` hands back.  If that branch is alive, U6 must not mutate.

### U4.1 Where it lands, and why there

Same destination as U3 -- `ExpandConst` substitutes, `constEval` evaluates for
whoever wants a value.  The half that already exists is the `v == nil` fallback
at `grammar.y:1841-1857`, which stores the expression when the value has no
writable literal.  U4 inverts the default: **store the expression, evaluate on
demand.**

### U4.2 The change

1. `grammar.y:1841-1857` (`identifier '=' expression`) and `:1859-1878`
   (`identifier '?' '=' expression`): store `$3` / `$4` in the `*Const`.  Keep
   `checkCharZero`, keep the `isConstExpr` validation and its E0008/E0009 with
   `reportedNonConst` (C53), keep `nanExpr`/`nanConstHint`.  What goes away is
   `v := constEval(...)` deciding what is STORED.
2. `grammar.y:1904` and `:1920-1929` (`$enum`): the plain form synthesizes
   `IntConstant{i}` per name and the start-value form `constEval`s `$7` and then
   synthesizes `IntConstant{start+i}`.  A faithful `$enum` needs the AST to say
   "these names, this start expression", which means an `*Enum` that holds the
   start expression and lets the values be derived later.  **Scope guard: if
   that turns out to be more than the `*Enum` node can carry without a new
   field, stop, and split `$enum` into its own follow-up unit U4b.**  The
   `$const` half is the half P2's stated example needs
   (`$const A = 1 + 2;` printing as itself); do not let `$enum` sink the unit.
3. `cd script && make`.

### U4.3 What must NOT change

  - **Every existing case in `test_cases/test-noopt-parser-fold`.**  That file
    exists because three consumers want the VALUE and broke when it stopped
    arriving pre-folded: a `$const` holding a container
    (`$const V = <1, 3 - 1, 3>;`), a `$enum` start value
    (`E0010 "enums must be constant integers"`), and a global container
    initializer.  Read the file's header comment before touching anything.
  - `E0008`/`E0009`/`E0010` still fire on the same inputs, with the same text,
    including `err-enum1` and `err-enum2` in `test-enum`.
  - `E4065` from `unprintable`'s `*Const` arm.  Its comment claims a `$const`
    "is substituted into its uses by the parser and its value is folded there
    (it has to be...)".  After U3 and U4 that sentence is FALSE; update the
    comment, keep the arm.  Making `Const.String()` work is P2.
  - the global-initializer rule: run 4.4.  A `$const` in a global initializer
    reaches `HoistNonConstGlobalInits` through `ExpandConst`, and if it arrives
    unfolded the global gets hoisted into `state_entry` instead of folded --
    which changes `--noopt` output in a way that is legal but is a behaviour
    change worth naming in the commit message.
  - `lookupConstComponent`: it reads `src.Node.(*Const).Value` and switches on
    `*Vector` / `*Quaternion`.  With an unfolded value stored, a
    `$const V = <A, 2, 3>; ... V.x` must still fold -- `evalFloatWide` is
    already the evaluator it uses, so check it, do not assume it.

### U4.4 Verification

  - 4.1, 4.2, 4.4.
  - `--pp` of `$const A = 1 + 2;` must reach the printer with the `1 + 2`
    intact.  It will still be refused by E4065 (no `Const.String()`), so assert
    the tree with `-P print-tree-pre` rather than the text.  **This is the
    handover artefact for P2**: put the tree dump in the commit message.
  - a `RESULT:` case per stored-expression shape: arithmetic, a container with
    an unfoldable component, a `(key)` cast, a `$const` referencing a `$const`,
    and a `$const` used as a global initializer.

---

## U5.  Item 8: `__LINE__` stops being an `IntConstant`

**DONE 2026-08-13, eLSL 3c0964f.**  Both corpora byte-identical, and here that is
a real gate: 18 corpus files use `__LINE__`, 72 occurrences, none of them moved.

**U5.2 step 2 does not compile as written.**  `__LINE__` lived in
`integer_constant`, which is `%type <intconstant>` -- and that is WHY it had to
fold.  Move the production to `constant`, where `$char` already lives.

**The node carries its VALUE, not its position, and that is required rather than
convenient:** three of the ten passes before `ExpandLen` CLONE the tree
(`ExpandStencils` stamps per instance, `ExpandAlias`, `ExpandConst`'s
`cloneExpr`), so a node's `yy` is no longer a promise about where the author wrote
it.  `$char` already solves it this way.

**Not a `*Call`, and U5.2's account of why was wrong.**  No `optimize-check`
exemption is needed -- that check requires one parameter.  The real costs:
`Call.String()` prints `__LINE__()` so `--pp` emits what the forced re-parse
rejects; `isConstExpr`'s `*Call` arm needs the work anyway; and a `*Call` that is
not a call is visible to everything keyed on a call NAME.  `Used` is the
precedent -- an opaque INTEGER node resolved by a named later pass.

`--pp` now emits `__LINE__`, free.  **Caveat for P2:** `--pp` is not
line-preserving, so a `--pp` round trip preserves the text while changing what
`__LINE__` MEANS.

**For U7:** `globalEval` has NO production caller (only `nofold_test.go`), so
U7.4 must not treat it as one of `foldBinop`'s three live callers.  And
`__LINE__ + 1` already reaches the tree as an unfolded `*Binop` in the DEFAULT
mode, which `mathBinop` folds with bytes identical -- a working preview of U7.

`$char` is already correct (3.7) and is the template.

### U5.1 Where it lands, and why there

`ExpandLen` (optimize-expand.go:321), which is where `$char` lowers, called from
`Translate` at optimize.go:218 -- before `BasicChecks` at :245.  That ordering is
the safety argument: the new node exists only between the parse and `ExpandLen`,
so no later pass and no printer except `--pp`'s ever sees it.

### U5.2 The change

1. `types.go`: add a minimal node -- `LineConstant{Val int32}` --
   with `GetType()` returning `INTEGER` and `String()` returning `"__LINE__"`.
   Follow the struct-field-comment convention (see the `struct-field-comments`
   skill).  Unexported non-Node fields are handled by the generator
   automatically (compare `Block.returns`), so no hand-written `Clone`/`Compare`
   is needed.
2. `grammar.y:868`: build the new node instead of `&IntConstant{Val:
   int32(yyDollar[1].line)}`.
3. `cd script && make` (grammar.y AND types.go changed).
4. `optimize-expand.go`, `ExpandLen`: a `case *LineConstant:` arm that
   `Replace`s with `&IntConstant{yy: t.yy, Val: t.Val}` and sets `s.changed`.
5. `types_util.go`: a `*LineConstant` arm in `constEval` and in `isConstExpr`,
   so `$const L = __LINE__;` still works.  Check whether `isConstant` needs one
   too -- it is the tighter predicate and a `LineConstant` is arguably not a
   literal until lowered; decide by what breaks, and say which you chose.

An alternative design is to reuse `&Call{Name: "__LINE__"}`, exactly as `$char`
does, and avoid a new node type at the cost of an exemption in
`optimize-check.go:59`'s `$char`/`llChar` test and of a `*Call` that is not a
call.  The dedicated node is recommended; if it fights the generators, fall back
to the `*Call` and say so.

### U5.3 What must NOT change

  - the VALUE.  `__LINE__` is the line of the token, from `yyDollar[1].line`;
    carry that number into the node at parse time.  Do not try to recompute it
    later -- by `ExpandLen` the tree has been through `ExpandStencils`,
    `ExpandAlias` and forced inlining, and a cloned node's line is the callee's.
  - `$char`, which is already right.

### U5.4 Verification

  - 4.1, 4.2.
  - `--pp` of `integer l = __LINE__;` must emit `integer l = __LINE__;`.
  - `--noopt` must still emit the number (it runs Translate).
  - a `RESULT:` case asserting the number is the same before and after, and one
    with `__LINE__` inside a `$const` and inside a `#define`-expanded macro.

---

## U6.  Item 9: `StringConstant.Binop` stops rewriting its operand

**DONE 2026-08-13, eLSL 3318350 -- by DELETION.**  The arm is dead in every mode.
Established two ways, with the probe proved live before the zero was believed: the
outer gates record 538 hits over the suite and 5686 over the corpus while the two
inner gates record zero; and structurally, all 21 hand-built `*Binop`s in
grammar.y use `=`, a compound assignment or `.` -- never `+` -- so a right-nested
`+` is always parenthesised and arrives as a `*CompoundExpression`.  The
structural half is now a standing test.  No optimization was lost: it never
performed one.

**U4's DONE block was WRONG to say the hypothetical had become real.**  A `$const`
reference is an `*LValue` and substitution is a pass, long after any `doBinop`.
U4 was right that the mutation would have been worse if reached -- it would land
in shared stored state -- and wrong that it became reachable.

**A latent route the plan does not record:** `globalEval`'s `*VariableDecl` arm
returns `t.Value` UNEVALUATED and its `*LValue` arm resolves a name into it, so
`globalEval("z" + G)` over `string G = "a" + "b";` would have handed `foldBinop` a
bare `*Binop` and the arm would have rewritten A GLOBAL'S INITIALIZER in place.
Dead only because `globalEval` has no production caller.

**U6.3's port target was the wrong shape**: `mathBinop`'s `A + (B + C)` rotation
is LIST-only, so "port it to `mathBinop`" was really "write a new string
rotation" -- a new optimization with bytes to measure, not a relocation.

**Section 4.2's rule that an empty `--noopt` diff means the unit did not do its
job does not apply to a dead-code deletion**, nor to U3 or U5.  Read it as being
about units that change what a value IS.

**U6-before-U7 is MOOT.**  There was no optimization for U7 to lose, and U7 makes
the whole `HasBinop` family strictly safer: once `doBinop` stops folding, the only
routes left are the two `isConstant`-gated fold sites.

### U6.1 First, prove reachability -- do not skip this

3.8 argues the in-place branch (types.go:2951-2973) cannot fire from any surface
source shape.  Prove or disprove it before deciding what to do:

  - put a temporary `panic("item9 reached")` at the top of the non-string branch
    (after the `bo.Op != '+'` test, where the rewrite is committed);
  - run `go test ./script/...` and the full corpus in BOTH modes (4.2);
  - if nothing panics, the branch is dead.

Report the answer either way.  It decides the rest of the unit AND it decides
whether U7 has an optimization to port.

### U6.2 If it is dead: delete it

Delete the non-`*StringConstant` branch (types.go:2953-2973).  The method keeps
its `'+'` and `EQ` arms, which return FRESH nodes and are the evaluation it is
named for.  `binop` already falls back to building the unfolded `*Binop` when
`Binop()` returns nil, so removing the branch is behaviour-preserving by
construction.

### U6.3 If it is alive: move it

Port it to `mathBinop` (optimize-math.go:515) as a proper rewrite --
`StringConstant + Binop{'+', StringConstant, x}` -> `StringConstant + x` with
the two literals concatenated -- building NEW nodes and using `Replace`, never
mutating an operand.  Then delete the parser-side version.  `mathBinop` is the
right home: it is already the string/arith folding site, it is already inside
the fixpoint loop, and it already owns the `foldBinop` call.

### U6.4 What must NOT change

  - `("a" + "b") + x` must still fold to `"ab" + x`; that is the ordinary
    `mathBinop` path and has nothing to do with this branch.
  - `StringConstant.Binop`'s `EQ` arm and its `decodeLSLString` comparison.
  - no node may be mutated in place.  The `es.Val = s.Val + es.Val` line writes
    through a node `constEval` returned, and `constEval` returns the tree's own
    node when it is already constant -- so with U3/U4 landed this could write
    into a `$const`'s stored value.  That is the shared-node class; the
    replacement must not have the shape.

### U6.5 Verification

  - 4.1, 4.2, plus the instrumented run of U6.1 (revert the panic before
    committing).
  - a `RESULT:` case for `"a" + ("b" + x)` and `"a" + ("b" + "c" + x)` with `x`
    a runtime string, asserting the runtime output in all three legs.

---

## U7.  Item 2: the parser stops folding binary operators

**DONE 2026-08-13 (uncommitted).**  Landed as U7.1 describes -- `doBinop` passes
`fold: false` -- plus the C84 fix it was told to decide, plus one defect the
enumeration found.  Both corpora byte-identical to the `$timestamp` noise floor in
both modes (12 files / 24 lines, the same twelve as a before-vs-before control),
exit-code profile unchanged (339/2 and 328/13), full suite green.

**U7.3's first suspect is REFUTED, and the reason is worth carrying forward.**
There is no fixpoint-depth cost proportional to nesting: `Rewrite` walks
`DepthFirst`, which in this tree is POST-ORDER, so a chain folds bottom-up in ONE
walk exactly as bottom-up parsing did -- the child's `Replace` writes the literal
into the parent's slot before the parent's own callback runs.  Measured: 2/4/8/16/
32/64/128-term string chains, a 64-term integer chain, a 64-deep right-nested
`"a" + ("b" + ...)`, the C64/C79 global chains at 6/40/47/60 links and 60-link
`$const` chains all take the SAME iteration count before and after.  `isConstant`
having no `*Binop` arm never comes up.

What does cost an iteration is narrower: a fold whose RESULT node has its own
`Rewrite` arm.  `llSetTimerEvent(60.0 * 60.0)` folds to `FloatConstant{3600.0}` in
pass 1 and `mathFloat` narrows it to integer in pass 2, because a node inserted by
`Replace` is not revisited in the walk that inserted it.  ONE corpus file goes 2
-> 3 iterations; the corpus total is 995 -> 996 over 339 files, loop 2 unchanged at
345, maximum still 6 against a limit of 50.  +1, once, independent of depth.

**C84 is RESOLVED by the narrow fix, exactly as C84 hoped.**  `constListValue`
(`types_util.go`) materialises the `*List` for `constShape` and for nothing else,
so no folded list reaches the printer by a new route, `constEval` is untouched and
C79's emission question is never reached.  It also fixes `--noopt`, where the shape
had always been refused.  Details in C84 and OptimizerSafety.md section 30.

**The defect the U1.7 enumeration found -- and it is not a `doBinop` fold.**
`grammar.y`'s `for` production does its OWN dead-code elision as it parses
(`if isFalse($5)` clears `Expr3` and empties the body).  `isFalse` has no
arithmetic `*Binop` arm, so `for (; 0 * 5; )` kept its body -- and its callee --
after U7.  Two things had to be true for nothing to recover it, and the second is
a standing trap:

  - `Optimize1` has `isFalse` arms for `*If` and `*While` and had NO `*For` arm.
    The first two self-heal after U7 because they REPLACE the whole statement, so
    the next iteration removes it and the later `WalkStates` finds the callee
    unreached.
  - **`WalkStates`' `case *For:` `isFalse` guard is not a reachability decision.**
    The generated `For.Walk` descends into `Expr1`/`Expr2`/`Expr3`/`Body`
    unconditionally in `DepthFirst` mode and only then calls the callback on the
    `*For`, so the body, the call in it and the callee are already marked reached
    before the arm runs.  Measured with an instrumented `sweep`.  The same is true
    of the `*If` and `*Do` guards in that function: they optimize the traversal,
    they do not decide liveness.  U8 should not read them as one.

Fixed with a `*For` arm in `Optimize1`, mirroring what the parser does (the shell
and `Expr1` stay, `Expr3` and `Body` go) so the bytes are identical.  No corpus
file has the shape, so the gate never saw it.

**A second behaviour change, outside the gate and in the right direction.**
`stdGlobalInit`'s comment recorded a leak -- `integer X = 3 + 4;` slipped past
`--std` because the parser had folded it -- and U7 closes it: `E5002` now fires,
which is what SL does (re-confirmed with `lslcomp`).  Only `--std` / `#pragma
standard` changed; the comment and README are updated rather than the check
weakened.

**Why the U1.7 enumeration is SHORT, and this is the structural fact U8 inherits:**
after U7 the tree the parser hands over is MODE-INDEPENDENT for binary operators,
so every `Translate` pass and every grammar action had already been exercised on
unfolded constant `*Binop`s by `--noopt` over 328 corpus files.  The newly exposed
set is only the default-mode-only code ahead of the first `Rewrite`:
`FoldNegatedLiterals`, `CheckReturnTypes`, `WalkStates`, `TailRecursion`,
`Optimize1`, `FlattenBlocks`, `JumpToReturn`, `ElideTailReturns`,
`ElideDeadLabels`.  Enumerated one by one in OptimizerSafety.md section 30.

**U7.4's caller list is right as U5 corrected it**: `globalEval` still has no
production caller, all six `HasBinop.Binop` methods still decline a non-constant
operand, and `mathBinop`'s `isConstant` gate on both operands admits exactly the
pairs those methods already admit -- so the fold sets are equal and no fold was
gained or lost.

**Files U7 touched:** `types_util.go` (`doBinop`, `constListValue`,
`constListOperand`), `optimize-const.go` (`Optimize1`'s `*For` arm), `grammar.y`
(the `stdGlobalInit` comment only), `constexprkept_test.go` (U4's two mode tables
now agree, as their own comments predicted), `binopkept_test.go` (new),
`test_cases/test-noopt-faithful`, `README.md`,
`Documentation/OptimizerSafety.md`.

### U7.1 The change

`types_util.go:1210`: `doBinop` becomes `binop(yy, op, v1, v2, false)` -- it
never folds.  `foldBinop` (`:1220`) keeps folding for the constant evaluators
that want a value, unchanged; its doc comment already explains why they must.
The `*Slice` `RType` propagation in `binop` (`:1251-1262`) runs on both paths
already and must keep running.

That is a one-line change with the largest blast radius in this plan.

### U7.2 Where it lands, and why there

`mathBinop` (optimize-math.go:515-522), which already begins:

    if isConstant(t.Right) && isConstant(t.Left) {
        if e := foldBinop(t.yy, t.Op, t.Left, t.Right); isConstant(e) {
            Replace(t, e); return true
        }
    }
    // Partial constant folding through constEval
    if e := constEval(t); e != nil && e != Expression(t) { ... }

It calls the SAME `foldBinop` the parser called, from inside a fixpoint loop.
So the destination is not merely established, it is the identical code.  U7's
work is finding and closing the gaps between "the parser folded it bottom-up as
it built the tree" and "`Rewrite` folds it top-down to fixpoint".

### U7.3 The gaps to expect, and how to find them

Do not reason about these; measure them, then fix what the corpus shows.  The
`--noopt` corpus already exercises the unfolded path on 328 files (4.3), so
almost everything U7 breaks will break on the OPTIMIZED side, where the corpus
diff must be empty.  Known suspects:

  - **fixpoint depth.** `"a" + "b" + "c" + "d"` folded in one bottom-up sweep in
    the parser; `mathBinop` needs one loop iteration per level unless
    `isConstant` sees through a nested constant `*Binop` (it does not -- see
    `isConstant`, types_util.go:226, which has no `*Binop` arm).  Watch for
    `loopDidNotConverge` and for `s.loopLimit()`.
  - **the float32-exactness fallback.** `FloatConstant.Binop` returns nil when
    the result has no float32 literal (`512.0 / 303.0`, D46), and `binop`'s
    deferred fallback rebuilds the unfolded `*Binop`.  That contract has to hold
    identically from `mathBinop`.
  - **vector and rotation folds** (`Vector.Binop`, `Quaternion.Binop`,
    `foldedVector`'s nil-component rule) -- the `<<nil>` emission described at
    types.go:1916-1929 is what a mishandled nil looks like.
  - **`(key)"..."` staying unfolded** while `==`/`!=` still compare the text
    (constEval's `keyOrStringConst` special case).
  - **global initializers**, which must still be literals: 1.3 and 4.4.

### U7.4 What must NOT change

  - optimized bytes, on every corpus file.  This is the unit where that gate
    does the most work.
  - the `--noopt` corpus output, which should be nearly UNCHANGED by U7 -- the
    parser already does not fold there.  A large `--noopt` diff from U7 means
    something moved that should not have.
  - the corpus exit-code profile of 4.3: 339/2 optimized, 328/13 unoptimized.
  - `foldBinop`'s three callers (`constEval`, `globalEval`, `mathBinop`) and
    their "did not reduce is an error" consumers.

### U7.5 Verification

  - 4.1, 4.2, 4.4 -- and for this unit run 4.2 twice, once before any fix and
    once after, so the commit message can show what the gap actually was.
  - `RESULT:` cases for each suspect in U7.3.
  - `--info` (the optimizer pass count) on a few large corpus files before and
    after.  A pass count that jumps is the fixpoint-depth gap showing itself,
    and it is a cost regression even when the bytes match.

---

## U8.  Item 6: the AST records that the author wrote no braces

**DONE 2026-08-13 (uncommitted).**  `Block` gains an unexported `braceless bool`,
`blockBody` sets it on the synthesizing path, and that is the whole change.  Both
corpora are byte-identical to the `$timestamp` noise floor in both modes (12 files
/ 24 lines, the same twelve as a before-vs-before control), the exit-code profile
is unchanged (339/2 and 328/13), no golden moved and the full suite is green.

**THE PRINTING HALF WAS SCOPED OUT BY THE MAINTAINER, and U8.4's `len == 1` guard
is the reason to keep it out.**  U8.3 step 3 and step 4 are NOT done and must not
be read as unfinished work: the output is a pretty-printer (1.2a) and a
pretty-printer writes braces, so emitting a braceless body moves `--noopt` text
for no gain -- and it is not always possible, because `Translate` runs under
`--noopt` and inserts statements into the very block `blockBody` synthesized.  Two
such passes are now cases in `test-noopt-faithful`: `HoistSliceAssignIndices` puts
a temp declaration in a braceless `if` body, `FixContinues` appends a label to a
braceless `for` body.  Rendering the source form is P2's decision, and P2 can now
make one.  This is why U8 is the only unit whose `--noopt` output does not change,
and section 4.2's "an empty diff means the unit did not do its job" does not apply
(U6's DONE block already narrowed that rule).

**U8.3's plumbing claim is right, with one consequence it does not mention.**
`cd script && make` is the whole job: the generator copies the field in `Clone`
and compares it in `Compare`, as `returns` predicts.  But `PrintTree` does NOT
print it -- the generator prints `Node` fields only -- so `-P print-tree-pre`
cannot show the flag, and the evidence has to be a Go test
(`bracelesskept_test.go`).  And `Compare` comparing it means two `Block`s
differing only in `braceless` now compare UNEQUAL.  Harmless today: `Compare` has
three callers, all tests, and nothing in the compiler dedupes or CSEs a `*Block`.
The shape to watch is a tree-versus-re-parse comparison (`emit_layout_test.go`),
because the emitted text always has braces and therefore always re-parses to
false; it must filter the field as `walkCountDiffs` filters `WalkCount`.

**U8.3 step 2 is WRONG about ONE of the two pass-through arms, and it does not
change the code.**  The `*AStatement{*Block}` arm does mean the author wrote
braces -- `startscope block` is the only production that builds one.  A bare
`*Block` does not: instrumenting `blockBody` over the suite and both corpus modes
counted 14040 `*AStatement` hits, 2881 synthesized, and 10 bare `*Block`s -- all
ten a `$switch` used as a braceless body, none in the corpus -- and that block is
the switch production's OWN synthesis (9.3), not the author's braces.  It stays
false because 9.3 puts it out of scope, so the flag keeps meaning "the author
wrote no braces at this body" rather than "some parser synthesized this".  If P2
wants the switch faithful, 9.3 is its own decision.

**U8.5's 16300 token insertions, re-measured:** 2881 synthesized bodies across the
341-file corpus, so 5762 brace tokens the author did not write, identical in both
modes (a shared header counts once per including file).  That is the size of what
P2 inherits, counted at the site that does the wrapping.

**An observation for whoever wants item 6's other half:** `autoEnclosingStmtInBlock`
(`optimize-autoinline.go`) answers "is this call the braceless body of an
if/while/for/do?" by walking the parent chain, and since `e5db0da` a braceless
body IS a `*Block`, so it returns true at the first step.  The message it guards
now describes a shape only an `else if` chain still produces.  Not a U8 defect and
not touched here; it is the one existing consumer that would rather ask the flag.

### U8.1 Decision, already made, and what it means mechanically

**The AST must be able to represent "the author wrote no braces", and a braceless
body stops being SILENTLY wrapped in a `Block`.**

Two mechanisms could satisfy that, and only one of them is available:

  - *drop the wrap* -- the body slot holds the bare statement.  This reverts
    `e5db0da`, which was added on purpose three weeks ago and which changed five
    goldens including OPTIMIZED output and tail-recursion elimination (3.5).
    Constraint 1.1 forbids it.
  - *record the wrap* -- the `Block` is still there, and it knows it was
    synthesized.  Nothing that walks blocks sees a different shape; the printer
    gains the ability to render the source form; the wrap is no longer silent.

Take the second.  Say so in the commit message with the `e5db0da` citation, so
the next reader does not "finish" item 6 by deleting the wrap.

### U8.2 Where it lands, and why there

The AST half is `scope.go:986-996` (`blockBody`) and `types.go:279` (`Block`).
The printing half is `Block.String()` (types.go:306) plus the four statement
printers that own a body (`If`, `While`, `For`, `Do`).

There is no pass to move anything INTO here, because nothing is being folded --
item 6 is the one item that is about what the tree can SAY rather than about a
transformation.  That is why it is last.

### U8.3 The change

1. `types.go`, `Block`: add an unexported `braceless bool` -- true when the
   parser synthesized this block for a body the author wrote without braces.
   The generator copies and compares unexported scalars automatically (see
   `returns`), so `cd script && make` is the whole plumbing.
2. `scope.go`, `blockBody`: set it on the `yy.newBlock([]Statement{s})` path
   only.  The two pass-through arms (`*Block`, `*AStatement`-wrapping-a-`Block`)
   mean the author DID write braces; leave those false.  Do not route the
   `startscope block` case differently -- e5db0da's third paragraph explains
   what wrapping an `*AStatement{Block}` again costs.
3. `Block.String()`: when `braceless` is true, `len(Statements) == 1`, and the
   emit is unoptimized (see U8.4), print the single statement without braces at
   the enclosing indent.  Otherwise print exactly as today.
4. Check the `} else` spacing path (`outer.parent.(*If)`, types.go:325-333): a
   braceless `if` body followed by an `else` must still emit valid LSL.

### U8.4 What must NOT change

  - **Optimized output.  Braces must still be printed when the optimizer ran.**
    Dropping them saves bytes, so doing it unconditionally violates
    constraint 1.1 -- and it would be an OPTIMIZATION added by this plan, which
    is the opposite of the point.  Gate the braceless print on
    `no-optimize` / `pretty-print`.  Decide where the gate reads from and say
    so: `emitLayout` (linemode.go) is per-compile render state and is the
    natural home; the pragma map is the other option.
  - **`len(Statements) == 1` is not optional.**  Translate runs under `--noopt`
    and inserts statements into blocks -- `HoistSliceAssignIndices`,
    `FixBreaks`, `FixContinues`, `CheckInit`, forced inlining all do.  Printing
    a two-statement block without braces changes what the program MEANS.  This
    is the one place in U8 where a mistake is a miscompile rather than a
    formatting change.
  - a block containing a DECLARATION prints fine bracelessly and re-parses to
    the same scope, because `newBlock` reuses the enclosing scope (e5db0da) --
    but assert it with a `RESULT:` case rather than trusting the paragraph.
  - `sliceEnclosingStmt`, `atBodyTail`, `FlattenBlocks` and everything else that
    walks blocks: they must see the SAME tree as today.  If any of them changes
    behaviour, the flag has leaked into the shape and the unit is wrong.

### U8.5 Verification

  - 4.1, 4.2.  The optimized diff must be empty; if a golden changes, the gate
    is wrong.
  - `--pp` and `--noopt` of the six braceless shapes: `if`, `if/else`,
    `else if` chain, `while`, `for`, `do/while`.
  - a `RESULT:` case for a braceless body into which Translate inserts a
    statement -- a `$continue` in a braceless loop body, and a slice assignment
    with a side-effecting index -- so leg 3 (re-parse of the emitted text)
    proves the `len == 1` guard.
  - the entry cites **16300 token insertions** across the corpus as the cost of
    item 6.  Re-measure it on the `--noopt` corpus diff and put the new number
    in the commit message; it is the size of what P2 inherits.

---

## 6. Commit discipline

One unit, one commit (or one commit per numbered step within a unit where a step
is separately reviewable, as `740df4a` did for T23).  Follow the project's
message style: a lower-case subject naming the behaviour, then the reasoning,
then what was measured.

Every commit message must state:

  - the corpus optimized diff (must be "byte-identical, 341 files");
  - the corpus `--noopt` diff, characterised, with one representative hunk;
  - the exit-code profile, matching 4.3;
  - any golden that changed and why;
  - for U1, U2, U4 and U7, the `lslcomp` global-initializer probe result.

`gofmt -w .` before finalizing.  Update `README.md` if a pragma or a documented
behaviour changes -- `--noopt`'s output changing IS a documented behaviour, so
the `no-optimize` row and the `--noopt` section want a sentence.  Record the
safety reasoning in `Documentation/OptimizerSafety.md`: for each unit, what makes
the relocation valid and what would make it invalid.  A new pass rule (U1's
scalar fold, U6's port if it is alive) needs its own entry there.

Do not commit or push without checking `git rev-parse --abbrev-ref HEAD` first:
this checkout is shared and other agents move HEAD in it.

---

## 7. Files touched, by unit

| Unit | Files |
|------|-------|
| U1 | `grammar.y`, `optimize-rewrite.go`, `test_cases/test-noopt-faithful` (new) |
| U2 | `grammar.y`, `test_cases/test-noopt-faithful` |
| U3 | `grammar.y`, `scope.go`, `types_util.go`, `optimize-const.go`, `test_cases/test-noopt-faithful` |
| U4 | `grammar.y`, `optimize-prettyprint.go` (comment), `test_cases/test-noopt-parser-fold` |
| U5 | `types.go`, `grammar.y`, `optimize-expand.go`, `types_util.go`, `test_cases/test-noopt-faithful` |
| U6 | `types.go`, possibly `optimize-math.go`, `test_cases/test-noopt-faithful` |
| U7 | `types_util.go`, plus whatever the corpus shows, `test_cases/test-noopt-parser-fold` |
| U8 | `types.go`, `scope.go`, possibly `linemode.go`, `test_cases/test-noopt-faithful` |

`grammar.go`, `types_generated.go`, `types_all.go` and `side-effect.go` are
GENERATED.  Never edit them; run `cd script && make` after touching `grammar.y`
or `types.go` and commit the regenerated files with the change.

---

## 8. PHASE L: the lexer discards spelling (item 10) -- DONE

**Done 2026-08-13.**  The entry below is kept as written, with a State column
saying what each row became; the reasoning that was right at the time is worth
more than a rewrite.

The last row closed later the same day, and it is the one worth reading twice:
it was recorded as unfixable because the literal "becomes an expression", and
that is true only because the LEXER lowers it.  Under `--pp` the compiler is not
lowering, so the lexer must not lower either.  See `yyLex.ppWholeLiteral` and
`Documentation/OptimizerSafety.md` section 32.

This was a phase, not a unit.  Every row is value-preserving and
source-destroying, all of it happens before an AST exists, and each row needed
its own decision -- decisions that overlap P2.

The answer to the question the first row asks ("on which node, or a side table")
is: **a field on the node, cleared by `Translate`.**  The token carries the source
excerpt it was scanned from, seven grammar actions copy it onto the node it
belongs to, `IntConstant.String` / `FloatConstant.String` / `StringConstant.String`
return it when it is non-empty, and `Script.ClearSourceText` drops it as the FIRST
action of `Translate`, which `--pp` returns before.  That ordering is the whole
safety argument and it replaces a mode flag: see
`Documentation/OptimizerSafety.md` section 32, and `script/sourcetext.go`.

The fix site was NOT `getString` / `getStringLit` as this section predicted.  A
single capture in `nextToken1`, undoing the CR fold once from `crmap`, covers all
three scanners and the numeric ones too; neither string scanner needed a line.

| Row | State | The decision it needed |
|-----|-------|------------------------|
| numeric spelling: `.5`, `0x8392015f`, `1e3` lose their written form; 5882 token differences in the corpus | **DONE** -- a `Text` field on the node | a field on `IntConstant`/`FloatConstant`, cleared at `Translate`'s entry |
| raw TAB -> `\t` in a string literal | **DONE, and it un-accepts the 2026-08-01 decision, in `--pp` only** | the value is identical either way, but a formatter that rewrites the author's whitespace is not reformatting its input.  Every other mode still prints `\t` |
| raw NEWLINE -> `\n` in a string literal | **DONE, in `--pp` only** -- it was accepted for one release, on the reasoning below, and C85 removed the reason | the acceptance was never about SL: it was that the emitter indents a nested body by prefixing every line of the rendered text (`pborman/indent`), which is blind to string literals, so a raw newline came back with the block's indentation inserted into the string, and `verify-output` does not catch it.  Making the indenter literal-aware was named here as the real repair and is what happened -- `layout.indentCode` skips literal interiors.  A raw LF, a CRLF and a backslash continuation all reach `--pp` as the author's bytes |
| raw CR | **DONE** -- kept | `normalizeLineEndings` folds it and `crmap` records it; the capture undoes the fold, so a lone CR reaches `--pp` as the source's own byte.  A CRLF carries an LF and took the row above until C85; it is now kept whole |
| backquoted strings: `` `text` `` becomes `"text"` unconditionally | **DONE** -- the backquotes survive | not a distinct node and not a flag: the excerpt INCLUDES the quotes, so the form is carried by the same field as everything else |
| escape expansion `\OOO`, `\xXX`, `\uXXXX`, `\UXXXXXXXX` under `#pragma escapes` | **DONE** -- the literal ones with the field, the `llChar` ones by not lowering | an escape that stays inside the literal keeps its written form.  An escape that lowers to a runtime `llChar` part (`llCharPart`) turns the literal into an EXPRESSION, so there is no single node to hang the text on and the tokens are synthesized (`token.synth`).  That was recorded as the one row still open, together with the `%"..."` formatted string it shares its shape with.  Both are closed by the observation that the expression is the LEXER's doing: under `--pp` the scan still runs (it is what finds the literal's end) and its parts are DISCARDED, and one ordinary token -- not a pushed, `synth` one -- carries the whole literal to the parser.  `%"a%{"b"}c"` and `"a\x09b"` now print back as written |

Note the asymmetry that made this a phase of its own: the raw-whitespace row was
accepted as a permanent loss, while a named constant being substituted away
(item 3) was not.  The decisions were not all the same -- and the tab and the
newline, filed as one row, split.

---

## 9. Findings from the re-verification that are NOT P1 work

Recorded here so they are not lost, and so a subagent does not try to fix them
inside a unit.  Each wants its own task entry.

### 9.1 A plain `$enum(...)` block leaves the lexer in newline mode

    $enum (
    a
    )
    integer x;        -> "4:0 syntax error: unexpected '\n'"

The start-value production (`grammar.y:1920`) sets
`yylex.(*yyLex).newlines = false`; the plain production (`:1899-1907`) does not.
So any declaration after a no-start-value `$enum` is a syntax error.  The
start-value form is fine.

It is untested because every corpus use and every test case uses either a start
value or an `$enum` with nothing after it -- `test-grammar`'s "enum no
assignment" case has an empty `OUTPUT:`.

**This blocks U4 step 2**: a subagent cannot write a `RESULT:` case for a plain
`$enum` until it is fixed.  Fix it as a one-line precursor commit, with its own
test case, and note it; do not fold it into U4's diff.

### 9.2 Unary minus takes the precedence of BINARY minus

    -a * b    parses as   -(a * b)
    -a / b    parses as   -(a / b)
    -a - b    parses as   (-a) - b     (correct)
    -a >> b   parses as   (-a) >> b    (correct)

There is no `%prec UMINUS`, so the `'-' expression` rule carries `'-'`'s
precedence (grammar.y:466), which is lower than `'*' '/' '%'` (:467).  Confirmed
with `--pp`: `-a * b` round-trips as `-(a * b)`.

It is not a miscompile -- negation commutes with `*`, `/` and `%` under
two's-complement wrap and truncate-toward-zero division -- but the tree does not
match the input, which is P1's stated bar.  It is a grammar-precedence artefact
rather than an action-level rewrite, so it is a different KIND of fix from items
1-9, and changing it would reshape trees the optimizer already handles.  File it;
do not attempt it in a unit.

### 9.3 The `$switch` productions synthesize a `Block` too

`grammar.y:1650-1668` wraps the `*Switch` in `yyDollar[2].newBlock([]Statement{$7})`
-- a node the author did not write, in the same class as item 6.
`ExpandSwitchAndSlice` depends on it (`if _, ok := t.Parent().(*Block); !ok`
reports E7016).  Same treatment as U8 if anyone wants it faithful; out of scope
here.

### 9.4 `IntConstant.String()` prints unsigned, and it is costing real bytes

`types.go:1592` is `fmt.Sprintf("%v", uint32(i.Val))`, unconditionally.  So
`-1` emits as `4294967295`: ten bytes for two.

Measured on the OPTIMIZED corpus output: **3897 occurrences of a `42949xxxxx`
literal across 339 files** (2689 of them `4294967295`), in 3,148,385 bytes of
emitted LSL.  Signed spelling would save on the order of 29,000 bytes, about
0.9% of the corpus, roughly 85 bytes per script.

The paste hazard that presumably motivated the unsigned form is already handled
generally: `opSep` (precedence.go:171) inserts a space when two bytes would
paste even under space-stripped output, and `unaryOperand` parenthesises.  And
`lslcomp` accepts `integer a = -5;` at global scope (1.3).

This is NOT P1 work and no unit may take it -- it would change optimized bytes
by design, which is what constraint 1.1 forbids.  It is a size task with a
measured upside and an unverified risk profile (every position a negative
integer literal can occupy needs the `lslcomp` treatment).  File it.

Note the amusing interaction U1 creates: after U1, `--noopt` prints `-3` where
the optimized build prints `4294967293`, so the unoptimized output is briefly
SMALLER than the optimized one for this construct.

### 9.5 Nine corpus files compile optimized and are refused under `--noopt`

`src.elsl/Magic/Backdrop/*.elsl`, all with
`E2005: float && integer: invalid type combination` from
`lib.h:703` inside a stencil instantiation -- `if (300.0 && ("dialogTimer" != ""))`.
The boolean-extension lowering that makes this legal does not run under
`--noopt`.  A real `--noopt` gap, unrelated to P1, and a nuisance for this
plan's instrument because it shrinks the `--noopt` sample by nine files.

### 9.6 One corpus file no longer compiles at all

`src.lsl/Magic/Compass/Age_Script.elsl`:
`E1043: redeclaration of list monthDays; previously declared at Magic/Include/lib.h:436`.
The corpus README says every file in `MANIFEST.tsv` compiled at harvest time
(2026-08-10, `0f5fb2e`), so this is drift in the last two days.  It means the
baseline must always be captured from the CURRENT binary (4.2) and never assumed
from the manifest.

---

## 10. Definition of done for P1

  - Units U1-U8 committed, each independently green.
  - `go test ./script/...` green.
  - Corpus optimized output byte-identical to the 2026-08-12 baseline across all
    341 files, with the same exit-code profile.
  - Corpus `--noopt` output changed, with the change characterised per unit.
  - `integer q = -3;` prints as `integer q = -3;` under `--noopt`.
  - `--pp` reaches the printer with `$const A`'s NAME and with
    `$const A = 1 + 2;`'s EXPRESSION intact -- both still refused by E4065,
    which is now P2's entire remaining job at that node.
  - `LOCAL/open/P1.md` updated: items 1-4 and 6-9 closed or reduced, item 5
    recorded as out of scope with its reason, the `$switch` suspicion recorded
    as refuted, item 10 pointing at section 8.
  - `Documentation/OptimizerSafety.md` carries the safety reasoning for each
    relocation and for the two new pass rules.
