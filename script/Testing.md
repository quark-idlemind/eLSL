# Test File Format

Test files live in `test_cases/` and are plain-text files whose names begin
with `test`.  The test harness (`grammar_test.go`) reads every such file,
decodes it via `script.DecodeTest` (defined in `comments.go`), and runs each
test case in parallel.

## Test Case Structure

A single test file contains one or more test cases.  Each test case is a
sequence of tagged sections.  Section keywords appear at column 0 (no
**Section order: a test starts with `INPUT:`, or with `NAME:` immediately
followed by `INPUT:`.**  Everything else -- `OUTPUT:`, `ERROR:`, `WARN:`,
`RESULT:` -- comes after.  A keyword placed between `NAME:` and `INPUT:` starts
a new case, leaving the first one with no source, and the failure then looks
like a compiler bug rather than a mis-sectioned file.

indentation).  Content lines for a section must begin with a single tab
character (`\t`).

### Required Sections

| Keyword  | Description                                            |
|----------|--------------------------------------------------------|
| `NAME:`  | Human-readable test name.  Should be on the same line as the keyword (`NAME: foo`) but can be on the next line with a tab prefix. |
| `INPUT:` | The LSL source code to be parsed and optimized.  It may contain an optional statement that will become part of the `state_entry` code. |

### Optional Sections

| Keyword      | Description                                                        |
|--------------|--------------------------------------------------------------------|
| `OUTPUT:`    | Expected LSL source code after parsing + optimization.  If omitted the test is purely a simulator (RESULT) test and no code comparison is done. |
| `ERROR:`     | One or more tab-prefixed error substrings that must appear in the parser's error output.  A test may have `ERROR` or `OUTPUT`, never both. |
| `RESULT:`    | Expected runtime output (joined `llOwnerSay` calls, trimmed).  When present the test is run through the elslsim simulator three times -- unoptimized, optimized, and over the emitted text re-parsed.  A test that has a `RESULT` can have an `OUTPUT` but cannot have an `ERROR`|
| `SKIP:`      | Tells the harness to skip this test entirely.  **Name the case on the same line** -- `SKIP:<tab>my-test` -- and the name must match the case's `NAME:`.  A bare `SKIP:` still works but should not be written; see below.  No content lines follow. |
| `NOPARSE:`   | Marker meaning the generated `OUTPUT` is not expected to successfully parse again.  Only use when the output contains constructs the parser cannot ingest (e.g. `$event`).  No content lines follow. |

### SKIP: names its case

Write `SKIP:` with the case's name after a tab:

```
NAME:	an infinite global initializer emits a literal SL accepts
INPUT:
	...
SKIP:	an infinite global initializer emits a literal SL accepts
```

A mismatch is a decode error, so the whole file fails to load rather than one
case quietly changing state.

The reason is mechanical rather than stylistic.  A bare `SKIP:` is IDENTICAL in
every case, so anything that reasons about lines rather than cases can move one:
a three-way merge here silently disarmed two live cases by "keeping both sides",
and a conflict resolution left an orphan `SKIP:` that armed a third.  Neither
produced a parse error, and both changed which tests ran.  A named `SKIP:` is
unique, so a merge has nothing to collapse, and a marker that ends up in the
wrong case names a case it is not in and is refused.

It also makes the count meaningful.  `grep -c '^SKIP:'` says how many cases are
parked; `grep '^SKIP:' | sort | uniq -d` says whether any name is duplicated,
which is what a bad merge leaves behind.

### Comments

A line that starts with `//` **at column 0** is a comment and is ignored by the
decoder.

A `\t//` line is NOT one: the comment check runs against the raw line, so an
indented `//` is section CONTENT like any other indented line -- which is what
you want, since inside `INPUT:` or `OUTPUT:` it is an LSL comment and belongs in
the source.  (This paragraph used to say both forms were ignored.  They are not,
and the difference matters for a case asserting that a comment survives
compilation -- see `test-comments`.)

### Blank Lines

A blank line inside an `INPUT:` or `OUTPUT:` section appends a `\n` to that
section's content.  A blank line between test cases simply separates them
visually.

### Line Endings

A line may end with LF or CRLF; both are read the same way, so a file saved on
Windows -- or round-tripped through anything that rewrites line endings --
decodes to exactly the cases its author wrote.  It did not always: the decoder
split on `\n` alone, every keyword line read `OUTPUT:\r` and matched nothing, and
the sections merged into one another with no error reported (T30).  Bare-CR
endings (classic Mac) are refused rather than read.

A CR that ends a line is half of a terminator and is consumed.  **A CR anywhere
else in a line is data and is kept**, which is what lets a case pin the
compiler's CR handling: Second Life keeps a raw 0x0D inside a string literal and
counts a CRLF there as two characters (C56).  Nothing is lost by consuming the
trailing one, because a CRLF inside a literal is spelled on a SINGLE line in the
form elslc itself emits -- a raw CR followed by the `\n` escape -- and that
passes through as data:

```
INPUT:
<tab>default { state_entry() { llOwnerSay((string)llStringLength("p<CR>\nq")); } }
RESULT:
<tab>4
```

Such a case rests on an invisible byte, so say so in a comment beside it.  For
anything the compiler does with line endings OUTSIDE a literal, prefer a Go test:
`crlf_test.go` writes the spellings as escapes, where a reader can see them.

## Section Details

### NAME:

```
NAME:    short-descriptive-name
```

or inline:

```
NAME:    short-descriptive-name
INPUT:    ...
```

If multiple tests share a file and a test has no `NAME:`, the harness
generates one as `<filename>-<N>` (only when the file has more than one
test).

### INPUT:

Full multi-line form (most common):

```
INPUT:
<tab>default { state_entry() { llOwnerSay("hello"); } }
```

Shorthand single-line form:

- `INPUT: foo` -- the value `foo` does not end with `)`, so the harness
  appends `()` and wraps it as:
  ```
  $hasSideEffect(foo());
  default { state_entry() { foo(); } }
  ```
- `INPUT: foo(1)` -- ends with `)`, wrapped as:
  ```
  $hasSideEffect(foo(1));
  default { state_entry() { foo(1); } }
  ```

This shorthand is convenient for tests that call a function with arguments and
want the boiler-free wrapper generated automatically.

### OUTPUT:

The expected text of `r.Script.String()` after parsing and optimizing.  Compared
textually, whitespace-normalized via the `trim()` function that collapses runs of
spaces/tabs/newlines into a single space.

**The textual comparison is the one that decides.**  A mismatch fails the case
there and then.  The structural comparison that follows -- re-parsing the
expected text and calling `want.Script.Compare(r.Script)` -- only decides how
much DETAIL the failure reports: with diffs it names them, without diffs it says
nothing more.  It cannot rescue a case, so an `OUTPUT:` that differs only in
whitespace `trim()` does not collapse (a raw carriage return, say) is a failing
case.  (This section used to claim a clean structural comparison made the case
pass.  It does not, and has not.)

Every `OUTPUT` is also re-parsed (unless `NOPARSE:` is set) to ensure the
optimizer produces valid LSL.

### ERROR:

One or more tab-prefixed lines, each a substring that must appear somewhere in
the combined error output from the parser:

```
ERROR:
<tab>consts must be constants
```

### Warnings (WARN)

`WARN:` asserts a diagnostic that does NOT stop compilation.  Place it AFTER
`INPUT:`, like `ERROR:` -- a section keyword before `INPUT:` splits the case and
leaves it with no source.  Each line just has
to be a substring of some warning, exactly like `ERROR:` lines.

Unlike `ERROR:`, `WARN:` COEXISTS with `OUTPUT:` -- a warning does not suppress
code generation, so a test can assert both the diagnostic and the emitted
script:

```
NAME:	something worth warning about
INPUT:
<tab>...
WARN:
<tab>still runs
OUTPUT:
<tab>...
```

### Comments (COMMENTS)

`COMMENTS:` asserts the comment stream -- the `//:` diagnostics produced by
pragmas such as `show-inlines`.  `OUTPUT:` cannot see these, because comments
are not part of the emitted script, so without `COMMENTS:` such a diagnostic can
be COVERED by a test while nothing checks that what it prints is right.

Substring match per line, like `ERROR:` and `WARN:` -- these reports embed
file/line and computed byte costs, which would make exact comparison brittle for
no benefit.  Coexists with `OUTPUT:`.

```
NAME:	show-inlines reports the costs
INPUT:
<tab>#pragma enhanced auto-inline
<tab>#pragma enhanced show-inlines
<tab>...
COMMENTS:
<tab>inlined leaf()
<tab>function_cost=
OUTPUT:
<tab>...
```

Multiple error lines are checked independently -- each one just needs to be a
substring of the full error text.

### RESULT:

One or more tab-prefixed lines representing the expected runtime output from
`llOwnerSay` calls when the script is executed through the elslsim simulator.
Lines are compared against the simulator's output (trimmed, joined with newlines).

When `RESULT:` is present the harness runs the test three times:
1. With `#pragma no-optimize` -- verifies the unoptimized script produces the
   expected result.
2. Without pragmas (optimized) -- verifies the optimized script produces the
   same result.  If `OUTPUT:` is also present the optimized generated code is
   compared against `OUTPUT:` as well.
3. Over the EMITTED TEXT of leg 2 -- `r.Script.String()` is parsed again (under
   `no-optimize`, so the emission is run as written) and the simulator is run on
   *that* tree.

Legs 1 and 2 ensure the optimizer does not change runtime behaviour.  Leg 3
ensures the PRINTER does not: legs 1 and 2 both hand an AST straight to the
simulator, so a defect that exists only in the emitted text -- an expression
printed so that it re-associates when read back, say -- cannot fail either of
them however loudly the case asserts.  Only the emitted text is uploaded to
Second Life, so leg 3 is the one asking about the artefact a user actually gets.

Leg 3 is skipped for a case marked `NOPARSE:`, and for nothing else -- there is
no skip list.  It is distinct from the compiler's own emitted-code guard
(`#pragma verify-output`, forced on for the whole suite by `TestMain`), which
asks whether the emission still parses and typechecks; leg 3 asks whether it
still *means* the same thing, which a clean re-parse does not establish.

A case whose `RESULT:` passes legs 1 and 2 but fails leg 3 is an emission
defect, not a test defect.  Do not weaken the `RESULT:` to make it pass.

### SKIP:

```
SKIP:	my-test
```

Tells the harness to skip this test completely.  The name after the tab must
match the case's `NAME:`; a mismatch is a decode error.  A bare `SKIP:` is still
accepted -- there is no name to check -- but should not be written: see
"SKIP: names its case" above for what a bare one costs at merge time.

It obeys the section-order rule above: it goes AFTER `INPUT:`, like every other
section.  Placed between `NAME:` and `INPUT:` it splits the case in two and the
second half runs UNSKIPPED and fails -- which is the generic mis-sectioning
failure, wearing a disguise, because the surviving half looks like a complete and
correct test.  (Written down here because I hit it after writing the rule above.)

Skipped cases are useful for a test written against a FILED BUT UNFIXED behaviour --
it asserts what the compiler should do, is held inert until someone starts the fix,
and needs only its `SKIP:` line deleted to become live.  Park it in the test file for
its area, with a comment saying what it waits for; when the fix lands, delete the
`SKIP:` line and say FIXED in that comment.

### NOPARSE:

```
NOPARSE:
```

A bare marker with no content.  Used when the `OUTPUT` contains constructs
that the parser cannot re-parse (e.g. `$event` definitions).  When set the
harness only does a textual comparison and skips the re-parse validation step --
and, on a `RESULT:` case, skips the third leg for the same reason.

It is the ONLY thing that disarms the third leg.  If a case re-parses but does
not re-run, that is a finding: file it rather than adding a second marker.

## Test Case Examples

### Basic parse + optimize (no simulation)

```
NAME:    Shift assign
INPUT:    foo(1)
<tab>integer foo(integer a) {
<tab>    a >>= 1;
<tab>    a <<= 2;
<tab>    return a + 3;
<tab>    }
OUTPUT:
<tab>integer foo(integer a) {
<tab>    a = a >> 1;
<tab>    a = a + a + a + a;
<tab>    return a + 3;
<tab>    }
```

### Parse error test

```
NAME:    const expression
INPUT:
<tab>$const a = 1 + foo();
ERROR:
<tab>consts must be constants
```

### Simulator test (RESULT)

```
NAME:    Concatenate two strings
INPUT:
<tab>default { state_entry() { llOwnerSay("foo" + "bar"); }}
OUTPUT:
<tab>default {
<tab>    state_entry() {
<tab>        llOwnerSay("foobar");
<tab>     }
<tab>    }
RESULT:
<tab>foobar
```

### Simulator test without OUTPUT

A test may have `RESULT:` without `OUTPUT:` -- in that case only simulator
behavior is checked.

## Values the Optimizer Must Not See Through

A test that needs a runtime value -- so that a branch, loop or operator survives
into the OPTIMIZED leg instead of being folded away -- writes `$no_fold(N)`:

    if ($no_fold(1)) jump done;          // the jump survives
    integer i = $no_fold(5);
    if (i > 100) { A } else { B }        // both arms survive

**Use `$no_fold` for this in new tests.**  It is opaque to every constant
evaluator, it is erased at emission (so the emitted program is valid LSL that runs
in-world), and it costs nothing at runtime.  Wrap the LEAVES, not a composite:
`$no_fold(2) + $no_fold(3)`, never `$no_fold(2 + 3)`.

Two older devices appear in the suite and are worth recognising:

- `llGetUnixTime() * 0 + N` **does not work.**  Multiplying a side-effect-free
  operand by zero is a legal fold, so the whole expression collapses and the case
  silently becomes a constant-fold test.  If you see it, it is a bug.
- `_new_integer(v)` and its siblings (`_new_float`, `_new_string`, `_new_key`,
  `_new_vector`, `_new_quaternion`, `_new_list`) are the established idiom here --
  27 files, ~484 uses -- and are declared-without-body helpers implemented as
  identity functions in the simulator.  They are opaque, and they stay opaque in the
  EMITTED text, because the call survives.  Two consequences, pulling opposite ways:
    - the emitted program contains calls to functions SL does not have, so it is not
      uploadable LSL: simulator-only;
    - but for an `OUTPUT:` case asserting that something did NOT fold, that is
      exactly what you want.  `$no_fold` erases to a bare literal, so such an OUTPUT
      would show `gf = 1.0;` -- indistinguishable from a foldable program, and
      foldable if recompiled.  Use `_new_*` there.

  So: `$no_fold` when you need a runtime value or valid emitted LSL; `_new_*` when
  the OUTPUT itself must remain visibly non-constant.  Neither replaces the other,
  and there is no reason to convert the existing 484.

  One mechanical rule covers both, and it is worth stating in general form rather
  than per device:

  > `OUTPUT:` wants a construct that SURVIVES into the emitted text.  `RESULT:` wants
  > one that vanishes.

  The `OUTPUT:` check compares ASTs as well as text, so any construct erased at
  emission is unusable there unless the erasure is idempotent through a reparse.
  `$no_fold(5)` in an initializer emits `5`, which reparses as `5`, so it is fine;
  `$no_fold` around anything needing parentheses is not, because the expected text
  reparses as a `CompoundExpression` the actual tree does not contain.  `_new_*`
  never has the problem, because the call survives and reparses identically.  That is
  the same boundary as the guidance above, arrived at from the harness rather than
  from what the test asserts.
- A bare `llGetUnixTime()` or `llFrand()` is opaque only because those builtins
  happen not to be foldable.  Nothing declares that, so a future fold could take it
  away silently.  Prefer `$no_fold`.

The failure mode to watch for: a case whose name promises runtime behaviour, whose
condition folds, and which therefore asserts the folder's work in the optimized leg.
The dual run keeps it passing, so nothing complains.  Pin the fold in its own case
and the runtime behaviour in a `$no_fold` case -- several files here do exactly that.

## Source Forms That Do Not Survive Into the Emitted Text

An `OUTPUT:` block is the emitted program, not the input reformatted, and several
constructs are NORMALISED on the way out.  Transcribing the source form is the most
common way to write an OUTPUT case that fails for a reason unrelated to what it is
testing.  **Probe the emission first** -- `elslc file.lsl` -- rather than predicting it.

The ones that have actually caught someone here:

| written | emitted | note |
|---|---|---|
| `x++` as a statement | `++x` | postfix normalises to prefix when the value is discarded; only a postfix whose VALUE IS USED stays postfix |
| `G = G + 1` | `++G` | self-increment assignment becomes an increment |
| `[a, b]` | `(list)a + b` | the chain form is smaller; refused when reordering is observable |
| `llGetListLength(L)` | `L != []` | the documented length-difference identity |
| `if (x) ; else Y` | `if (!x) { Y }` | the empty branch is elided and the condition flipped |
| `$no_fold(E)` | `E` | erased at emission -- and see the AST-comparison rule above |
| `$switch`/`$case` | `if`/`else` chain | lowered before emission |
| `_ListIndex(l, p)` | `llListFindList(l, [p])` | with the scalar pattern wrapped |
| `$struct P p;` | `list p = ...` | structs lower to lists, fields to `llList2*` accessors |

Two of these have caught the same person twice, which is why the list exists: it is
cheaper to read a table than to rediscover a normalisation from a failing diff.

## File Naming

- Files must start with `test` (the harness filters on `strings.HasPrefix(name, "test")`).
- No file extension is used.
- Descriptive names after the prefix help organize tests (e.g.
  `test-result-autoinline-crossblock`, `test-grammar`, `test-string`).

## Running Tests

```bash
go test ./script -run TestBasic
go test ./script -run TestBasic -tests test-grammar        # single file
go test ./script -run TestBasic -verbose                     # detailed diffs
```
