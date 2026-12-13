# LSL conformance suite

These probes pin elslsim's behavior to **real Second Life**.  Each `<name>.lsl`
script emits self-labeled `RESULT: label=value` lines; the matching
`<name>.expected` file holds the identical lines captured in-world from real SL
(via `~/bin/automate`).  `run.sh` runs each probe through elslsim and diffs the
output against the golden.

The purpose is to keep elslsim a trustworthy oracle: an unoptimized script and
its optimized counterpart can only be meaningfully compared in elslsim if elslsim
itself faithfully reproduces SL.  When that confidence is established, `elslsim -O`
is used to run the optimized form.

## Running

```
./run.sh                 # uses `elslsim` on PATH
./run.sh /path/to/elslsim # or point at a specific binary
```

Probes are run **unoptimized** (elslsim's default), which is what SL does with
raw uploaded source.  Do not pass `-O` here -- that would test the optimizer,
not conformance.

## Rounds

| File | What it pins down |
|------|-------------------|
| `eval-order` | function-arg order (L2R), binary-operator operand order (R2L), absence of short-circuit on `&&`/`\|\|`, list-literal element order |
| `operators`  | every binary/unary/assignment/inc-dec operator across integer, float, vector, rotation, string, list; casts; mixed int/float promotion |
| `flow`       | if/else-if, dangling-else binding, while, do-while, for (incl. comma init/incr), nested loops, jump (forward/back/break/continue), early return |
| `state`      | `state` skips trailing code; `state_exit` precedes the new `state_entry`; globals persist across a state change (order-sensitive) |
| `builtins`   | string / base64 / list / integer & float math (incl. trig & log precision) builtins |
| `escapes`    | string-literal escapes: `\"` `\\` `\n`, and the LSL quirk `\t` -> four spaces; unknown `\<c>` -> `<c>` |
| `json`       | `llJsonGetValue` / `llJsonSetValue` / `llJsonValueType` over scalars, nesting, arrays, bool/null, `JSON_APPEND`, `JSON_DELETE` |
| `liststats`  | every `llListStatistics` operation (SUM, MEAN, MIN/MAX, RANGE, MEDIAN, STD_DEV (sample, n-1), SUM_SQUARES, NUM_COUNT, GEOMETRIC_MEAN) |
| `unicode`    | non-ASCII strings are indexed by CODE POINT (a supplementary emoji has length 1): `llStringLength`, `llGetSubString`, `llSubStringIndex`, `llDeleteSubString`, `llInsertString` |
| `edge`       | boundary and quirk behavior: integer overflow wrap, shift counts outside 0..31, string-to-number parsing quirks (hex, overflow, junk), Infinity/NaN/-0.0, out-of-range float-to-integer casts, llRound at halves, math-builtin domain edges, malformed vector/rotation casts, key truthiness, conditional truthiness of every type, inverted/out-of-range indices, the type-strict llList2X / llListFindList matrix, list-context float formatting, llListSort strides, llParseString2List separator limit, list `!=` length semantics.  Math-Error triggers (any division/modulo by zero, llAbs(INT_MIN), llModPow(x,y,0); NOT INT_MIN / -1, which wraps to INT_MIN with INT_MIN % -1 = 0 and the script runs on, measured 2026-12-13) are deliberately EXCLUDED -- they halt the in-world script before `DONE` |

## How the golden files were captured

Golden output is the ground truth from real Second Life, not from elslsim.  To
regenerate one after confirming SL's behavior:

```
automate ./NAME.lsl | sed 's/^[^:]*: //' | sort > NAME.expected
```

Omit `| sort` for `state` (its order is significant).  `automate` prints only
the text after `RESULT:`, prefixed by the file path; the `sed` strips that
prefix.

## Notes for probe authors

* Use only builtins elslsim implements, and report results as strings so they
  survive chat.  For values that don't print legibly (control chars, the
  unicode `JSON_*` constants), report `llStringToBase64(...)` or compare to a
  constant and report the `1`/`0`.
* Float-to-string is 6 decimals for a lone float but **5 decimals per component**
  for vectors/rotations -- that asymmetry is real SL behavior and is pinned here.
* These files live under `testdata/`, which the Go toolchain ignores, so they
  never affect `go build`/`go test`.
