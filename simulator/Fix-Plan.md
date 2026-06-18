# lslsim Correctness Review and Fix Plan

Review date: 2026-06-10 (Fable 5 session).  Audience: the implementing model
(Grok or Sonnet).  Everything in section 2 is a CONFIRMED divergence from real
Second Life, ground-truthed in-world via `automate` -- the probe scripts and
their raw outputs live in the lslparse repo:

- `../lslparse/sl_bench/verify-foldsem.lsl`  (2026-06-09 run)
- `../lslparse/sl_bench/verify-simsem.lsl`   (2026-06-10 run)
- `../lslparse/sl_bench/verify-simsem2.lsl`  (2026-06-10 run)
- `../lslparse/sl_bench/verify-simsem3.lsl`  (2026-06-10 run)

Each fix below cites its probe tag and the observed SL value.  Items marked
UNPROBED are inferences or wiki claims -- implement conservatively and, where a
probe script is suggested, run it via `automate` before locking the behavior
in (one automate instance at a time, never in parallel).

## 1. Why this matters: the dual-run contract

lslparse's `RESULT:` tests run every test script through lslsim twice --
unoptimized and optimized -- and require identical output.  That methodology
certifies "optimized == unoptimized **under lslsim's semantics**".  Wherever
lslsim diverges from SL, the dual run is blind: both runs agree on the wrong
answer.  The 2026-06 lslparse optimizer review found four such blind spots
already (llModPow, llInsertString, llChar/llOrd, $len) -- this plan closes the
simulator side so the dual run regains authority.

Repo wiring: lslparse's `go.mod` has `replace ... lslsim => ../lslsim`, so
every change here is immediately visible to lslparse's test suite.  **After
every fix, `cd ../lslparse/script && go test ./...` must stay green.**  One
known exception: once item 2.1 lands, the deliberately-failing artifact
`../lslparse/Documentation/fabel-review/test-result-modpow-neg-exp` should be
MOVED into `../lslparse/script/test_cases/` (it pins llModPow(2,-1,5) == 3)
and the suite re-run.

General rules: add a table-driven unit test in `simulator/builtin_test.go` or
a new `lsl/*_test.go` for every value cited below; gofmt before finishing; do
not change lslparse generated files; keep this document updated (mark items
DONE with the date).

## 2. Confirmed bugs (fix in this order)

### 2.1 llModPow uses fully UNSIGNED 32-bit semantics  -- DONE (2026-06-10)  [lsl/math.go:78]

SL reinterprets all three arguments as uint32 and computes
`pow(uint32(base), uint32(exp), uint32(mod))`, returning the result
reinterpreted as int32.  There is no modular inverse and no signed reduction.
Eight in-world data points, all consistent with this and inconsistent with
everything else we tried:

| call | SL result | unsigned-theory check |
|---|---|---|
| llModPow(2, -1, 5)  | 3   | 2^4294967295 mod 5 = 3 |
| llModPow(2, 3, -5)  | 8   | 2^3 mod 4294967291 = 8 |
| llModPow(2, -1, 7)  | 1   | (mod-inverse theory predicted 4) |
| llModPow(3, -1, 7)  | 6   | (mod-inverse theory predicted 5) |
| llModPow(-2, 2, 5)  | 1   | 4294967294^2 mod 5 = 1 (signed predicts 4) |
| llModPow(-2, 3, 5)  | 4   | 4294967294^3 mod 5 = 4 |
| llModPow(123456, 789, 1000007) | 699375 | == python pow() |
| llModPow(2, 31, 3)  | 2   | 64-bit intermediates work |

Replacement implementation (uint64 intermediates are sufficient: m < 2^32 so
b*b < 2^64):

```go
func LLModPow(base, exp, mod Integer) Integer {
    b := uint64(uint32(base))
    e := uint64(uint32(exp))
    m := uint64(uint32(mod))
    if m == 0 {
        return 0 // SL behavior for mod==0 UNPROBED (crash risk); keep 0, never panic
    }
    r := uint64(1)
    b %= m
    for e > 0 {
        if e&1 == 1 {
            r = r * b % m
        }
        e >>= 1
        b = b * b % m
    }
    return Integer(uint32(r))
}
```

Note the loop runs at most 32 iterations even for "negative" exponents.
Tests: all eight rows above.

### 2.2 llInsertString clamps ANY negative position to 0  -- DONE (2026-06-10)  [lsl/string.go:46]

Current code computes `p = n + p + 1` for negative p.  SL clamps to 0:
in-world `llInsertString("abc", -1, "X")` = `"Xabc"` (and -5 = `"Xabc"`).
Replace the `p = n + p + 1` branch with `p = 0`.  lslparse's compile-time fold
was already fixed the same way (lslparse `script/optimize-rewrite.go`
llInsertString case) -- match it.

### 2.3 llChar and llOrd are not implemented  -- DONE (2026-06-10)  [new, lsl/string.go]

Heavily used in the lslparse corpus (44 + 33 references).  In-world values:

| call | SL result |
|---|---|
| llChar(0) | "" (length 0) |
| llChar(65) | "A" |
| llChar(0xD800) | U+FFFD (length 1, llOrd == 65533) |
| llChar(-1) | U+FFFD (length 1, llOrd == 65533) |
| llOrd("abc", -1) | 99 (negative indexes from the end) |
| llOrd("abc", -4) | 0 |
| llOrd("abc", 3) | 0 |
| llOrd("", 0) | 0 |

Go's `string(rune(n))` already produces U+FFFD for surrogates and negatives,
so:

```go
func LLChar(n Integer) String {
    if n == 0 {
        return ""
    }
    return String(string(rune(n)))
}

func LLOrd(s String, pos Integer) Integer {
    runes := []rune(string(s))
    p := int(pos)
    if p < 0 {
        p += len(runes)
    }
    if p < 0 || p >= len(runes) {
        return 0
    }
    return Integer(runes[p])
}
```

This mirrors lslparse's fold (`script/optimize-rewrite.go` llChar/llOrd cases)
exactly -- keep them identical.  Register both in `simulator/builtins.go`.

### 2.4 llLog / llLog10 return 0 for x <= 0  -- DONE (2026-06-10)  [lsl/math.go:42]

In-world: `llLog(0.0)` = 0.000000, `llLog(-1.0)` = 0.000000.  Current code
returns -Inf / NaN.  lslparse's `script/lslmath` package already implements
the correct rule (`if x <= 0 { return 0 }`) -- see section 4 for the larger
recommendation to reuse that package outright.

### 2.5 Shift counts are masked to 5 bits  -- DONE (2026-06-10)  [simulator/eval.go intIntOp]

SL runs on Mono, which masks shift counts `& 31`.  In-world (with runtime
counts so nothing folds): `1 << 33` = 2, `1 << -1` = -2147483648 (= 1 << 31),
`1024 >> 33` = 512.  Current Go code returns 0 for counts >= 32 and PANICS on
negative counts.  Fix:

```go
case script.SHIFT_LEFT:
    return IntVal(a << (uint32(b) & 31))
case script.SHIFT_RIGHT:
    return IntVal(a >> (uint32(b) & 31))
```

### 2.6 Key truthiness requires a valid, non-null UUID  -- DONE (2026-06-10)  [simulator/value.go IsTrue]

In-world: `if (k)` is TRUE only when k is a syntactically valid UUID AND not
NULL_KEY.  Probed: `(key)"hello"` -> false, NULL_KEY -> false,
`(key)"12345678-1234-1234-1234-123456789abc"` -> true.  Current code treats
any non-empty string as true.  Fix the `KKey` case of `IsTrue` to:
length 36, dashes at offsets 8/13/18/23, hex digits elsewhere
(case-insensitive), and != "00000000-0000-0000-0000-000000000000".
(KString keeps its current non-empty rule -- only the key type changes.)

### 2.7 rotation + rotation and rotation - rotation are missing  -- DONE (2026-06-10)  [simulator/eval.go rotationOp]

Legal LSL, component-wise.  In-world:
`<1.0,2.0,3.0,4.0> + <0.5,0.5,0.5,0.5>` = `<1.50000, 2.50000, 3.50000, 4.50000>`.
Currently panics.  Add '+' and '-' cases (component-wise, float32
per-operation rounding like vectorOp).

### 2.8 String->number conversions must prefix-parse (and the lsl package must share value.go's logic)  -- DONE (2026-06-10)

In-world ground truth:

| expression | SL result |
|---|---|
| (float)"3.5x" | 3.500000 |
| (float)"0x1A" | 26.000000 |
| llList2Integer(["12abc"], 0) | 12 |
| llList2Integer(["0x1A"], 0) | 26 |
| llList2Float(["3.5x"], 0) | 3.500000 |

Three code paths today, only one correct:

- `simulator/value.go parseLSLInt` -- already correct (prefix parse + hex).
- `simulator/value.go ToFloat` -- WRONG: uses `strconv.ParseFloat` on the whole
  string, so trailing junk yields 0.  Needs a `parseLSLFloat`: skip leading
  whitespace, optional sign, then either a 0x-prefixed hex integer
  ((float)"0x1A" == 26.0!) or the longest valid decimal prefix
  (digits, optional `.digits`, optional exponent).  Parse with bitSize 32.
  Words like "inf"/"nan": PROBED 2026-06-10 (sl_bench/verify-inf-nan.lsl,
  `automate` against real SL).  SL's (float) string cast recognizes "inf",
  "-inf", "infinity", "-infinity", and "nan" (case-insensitive, optional
  leading sign) and yields Infinity/-Infinity/NaN respectively -- NOT 0.
  FIXED 2026-06-10: `lsl.ParseLSLFloat` (lsl/parse.go) now special-cases
  these forms via `nonFiniteFloatValue` before falling back to the
  longest-decimal-prefix rule; `simulator/value.go` already delegated to
  `ParseLSLFloat`, so both code paths are covered.  `automate --sim` and
  `automate --sim -O` both now print Infinity/-Infinity/NaN correctly.
  (lslparse side also fixed 2026-06-10: `(float)"inf"`-style casts now fold
  to a real Inf/-Inf/NaN FloatConstant, printed by round-tripping through the
  `(float)"inf"` cast since LSL has no Inf/NaN literal syntax; `(string)` of
  such a constant folds to "Infinity"/"-Infinity"/"NaN".)

  FOLLOW-UP 2026-06-11 (PROBED, sl_bench/verify-inf-nan-prefix.lsl,
  sl_bench/verify-float-exp-nodecimal.lsl, sl_bench/verify-float-negfrac.lsl):
  three more bugs found and fixed in both lslparse and lslsim:
  - `nonFiniteFloatValue` (both `lslparse/script/types_util.go` and
    `lslsim/lsl/parse.go`) did an EXACT match on "inf"/"infinity"/"nan", but
    SL only checks the leading characters: "infx", "infinityblah", "infinit"
    all become Infinity, and "nanblah"/"-nanblah" both become NaN (no sign on
    NaN).  Both now use `strings.HasPrefix`.
  - lslparse's `convertFloat` (script/lex.go) only recognized an `e`/`E`
    exponent INSIDE the `s[0]=='.'` branch, so `(float)"1e5"` (no decimal
    point) folded to 1.0 instead of 100000.0.  Now checks for an exponent
    suffix unconditionally.
  - lslparse's `convertFloat` applied the sign only to the integer part via
    `convertIntPart`, so `(float)"-1.5"` folded to -0.5 instead of -1.5.  Now
    strips the sign up front and applies it to the whole magnitude.
  - lslsim's `ParseLSLFloat` (lsl/parse.go) returned 0 for `(float)"1e999"`
    because `strconv.ParseFloat` returns `ErrRange` on overflow even though
    it still returns +/-Inf; now returns that +/-Inf value for ErrRange
    instead of 0.
  All four confirmed against real SL and now match; regression tests added
  (lslparse: script/lex_test.go TestConvertFloat /
  TestNonFiniteFloatValuePrefix, script/test_cases/test-float-string-cast-*;
  lslsim: lsl/parse_test.go TestParseLSLFloat).
- `lsl/types.go AsInteger / AsFloat` -- WRONG twice over (full-string parse,
  no prefix rule, plus a float64->Integer conversion of unparseable garbage).

Fix by having ONE implementation.  Recommended: move `parseLSLInt` and the new
`parseLSLFloat` into the `lsl` package and have `value.go` call them;
`AsInteger`/`AsFloat` use them directly.

### 2.9 List-element stringification must use the G7 rule  -- DONE (2026-06-10)  [lsl/types.go formatFloat]

In-world: `llDumpList2String([16777216.0], "")` = `"16777220.000000"` -- Mono
keeps 7 significant digits before padding decimals.  `simulator/value.go
formatFloatPrec` already implements this; `lsl/types.go formatFloat` does not
(plain `'f',6,32`).  Route the lsl package's formatter through the same G7
logic (share one function -- same consolidation as 2.8).  Vector components in
list stringification stay 6-decimal (probed: `llList2String([<1.0,2.0,3.0>],0)`
= `<1.000000, 2.000000, 3.000000>`), vs 5-decimal for the `(string)` cast of a
vector, which value.go already gets right.

### 2.10 llList2X element conversion matrix  -- DONE (2026-06-10)  [lsl/list.go]

SL does NOT convert freely between element types.  Probed:

| call | SL result |
|---|---|
| llList2Key([], 0) | "" -- empty, NOT NULL_KEY (== NULL_KEY is 0) |
| llList2Key([5], 0) | "" -- integers do not convert |
| llList2Vector(["<1,2,3>"], 0) | <0,0,0> -- strings do not parse |
| llList2Rot(["<1,2,3,4>"], 0) | <0,0,0,1> -- strings do not parse |
| llList2Integer(["12abc"], 0) | 12 -- strings DO prefix-parse |
| llList2Float(["3.5x"], 0) | 3.5 |
| llList2String([<1.0,2.0,3.0>], 0) | "<1.000000, 2.000000, 3.000000>" |

Implement this matrix:

- llList2String: every type -> its string form (with 2.9's formatter).
- llList2Key: String and Key elements -> the text; ALL other types and
  out-of-range -> "" (change the current NULL_KEY default!).
- llList2Integer / llList2Float: Integer/Float numerics convert; String
  prefix-parses (2.8); Key -> 0 (UNPROBED but current, keep); vector/rot -> 0.
- llList2Vector: Vector elements only; everything else -> ZERO_VECTOR.
- llList2Rot: Quaternion elements only; everything else -> <0,0,0,1>.

### 2.11 Inverted (start > end) ranges  -- DONE (2026-06-10)  [lsl/string.go, lsl/list.go]

SL supports start > end as "exclusion" ranges that keep ORIGINAL order.
Probed:

| call | SL result |
|---|---|
| llGetSubString("abcdef", 4, 1) | "abef" (= s[0..1] + s[4..5]) |
| llDeleteSubString("abcdef", 4, 1) | "cd" (keeps s[2..3]) |
| llList2List([0,1,2,3,4,5], 4, 1) | 0,1,4,5 |
| llDeleteSubList([0,1,2,3,4,5], 4, 1) | 2,3 |

Spec (after wrapping negatives by +n): if start > end, llGetSubString /
llList2List return `prefix[0..end] + suffix[start..n-1]`; the Delete variants
return the complement `[end+1..start-1]`.  Current code returns ""/{}/
unchanged.  Edge combos where a wrapped index is still out of range are
UNPROBED -- clamp like the normal path (end into [.., n-1], start into [0, ..])
and leave a comment; if a dual-run test ever hits such a combo, probe it
in-world first.

### 2.12 llListReplaceList edge cases  -- DONE (2026-06-10), CORRECTED (2026-06-17)  [lsl/list.go:225]

Probed (2026-06-10):

| call | SL result |
|---|---|
| llListReplaceList([0,1,2], [9], 5, 6) | 0,1,2,9 -- out-of-range start APPENDS src |
| llListReplaceList([0,1,2,3], [9], 3, 0) | 1,2,9 -- inverted: keep [end+1..start-1], then src |
| llListReplaceList([0,1,2], [9], -7, -5) | 0,1,2 -- still-negative range: src DROPPED |

The 2026-06-10 spec left "start < 0 after wrap but end >= 0" UNPROBED and guessed
rule 4's clamp; that guess was WRONG.  A full in-world sweep on 2026-06-17
(sl_bench/verify-listreplace-{delete,delete-matrix,delete-small,nonempty,identity}.lsl,
n=0/1/5 x ~35 index pairs, empty and non-empty src) gives the exact model:

Wrap each index once (`s = start<0 ? start+n : start`, same for `e`); do NOT
re-wrap or clamp before deciding direction.  Let `clamp(i)` bound i to [0,n].

1. src is DISCARDED whenever `s < 0` (start more negative than -n).
2. inverted (`s > e`): result = dest[clamp(e+1) : clamp(s)]  (the kept middle),
   then src (unless discarded).
3. forward (`s <= e`): result = dest[:clamp(s)] + src (unless discarded) +
   dest[clamp(e+1):].

Key corrections vs the old code: the `end < 0 -> unchanged` and
`start >= n -> append` early-returns were wrong (they fired before the inverted
check and ignored the real exclusion/discard rules).  Empty src now reduces to
llDeleteSubList for EVERY index -- the lslparse optimizer's
llListReplaceList(L,[],a,b) -> llDeleteSubList(L,a,b) rewrite depends on this
(do not trust an old --sim run that flagged that rewrite as a miscompile).

### 2.13 llListSort: three confirmed rules  -- DONE (2026-06-10)  [lsl/list.go:219]

| call | SL result |
|---|---|
| llListSort([3,1,2], 2, 1) | 3,1,2 -- len % stride != 0 -> returned UNCHANGED (current code DROPS the tail!) |
| llListSort([<10,0,0>,<9,0,0>], 1, 1) | 9-vector first -- vectors sort by MAGNITUDE (string compare would put 10 first) |
| llListSort([2, 1.9], 1, 1) | 2, 1.9 -- integer and float are SEPARATE classes; no cross-type ordering |
| llListSort([3, 0.5, 1], 1, 1) | 1, 0.5, 3 -- each type class is sorted within its own positions |
| llListSort([1,3,2], 1, 0) | 3,2,1 -- descending works |
| llListSort(["b","A","a"], 1, 1) | A,a,b -- strings compare ordinally (case-sensitive) |

Spec:

- stride < 1 -> treat as 1.  If len % stride != 0 -> return a copy unchanged.
- Chunks are compared by their FIRST element.  Only chunks whose first
  elements have the same type class are reordered relative to each other;
  chunks of other classes keep their positions.  (Implementation sketch: for
  each type class, collect the indices of chunks with that head class, sort
  those chunks among themselves, and write them back into the same index
  slots.)
- Orderings: integer numeric; float numeric; string ordinal; vector by
  magnitude; key UNPROBED (use ordinal string, comment it); rotation UNPROBED
  (leave unsorted within class, comment it).
- descending = reversed comparison.  Do NOT implement it as `!less` -- that
  breaks strict weak ordering for equal elements; compare (b, a) instead.
  Stability for equal keys is UNPROBED.

Also fix `LLListRandomize` to shuffle stride-sized chunks (it currently
ignores the stride argument).

### 2.14 llCSV2List: angle-bracket protection and the one-space rule  -- DONE (2026-06-10)  [lsl/list.go:168]

| call | SL result |
|---|---|
| llCSV2List("<1,2,3>, a") | 2 elements: "<1,2,3>" and "a" |
| llCSV2List(" a , b ") | "a " and "b " (exactly ONE leading space removed, trailing kept) |
| llCSV2List("  a  ,b") | " a  " and "b" (two leading spaces -> one removed) |

Spec: split on commas NOT inside `<...>` (track nesting depth on '<' / '>');
then strip at most one leading space from each element.  Current code splits
blindly and `TrimSpace`s both sides.

### 2.15 llParseString2List ignores spacers entirely  -- DONE (2026-06-10)  [lsl/list.go:177]

In-world: `llParseString2List("1+2-3", ["+"], ["-"])` = `["1","2","-","3"]` --
spacers split AND are kept as elements.  Current code never reads the spacers
parameter.  Also replace the iterative re-split with the correct single
left-to-right scan: at each position, test each separator (in list order),
then each spacer (in list order); first match wins; separators are discarded,
spacers are emitted as their own element.  SL uses only the first 8 separators
and first 8 spacers; empty strings are ignored.  `llParseString2List` drops
empty parts (probed: "aXbXXc" with sep "X" -> a,b,c); `llParseStringKeepNulls`
keeps them.  Both functions share the scan.

### 2.16 llStringTrim is a bitmask  -- DONE (2026-06-10)  [lsl/string.go:84]

In-world: `llStringTrim(" x ", 0)` returns `" x "` unchanged.  Current code
trims for ANY mode other than 1/2.  Spec: bit 0x1 = trim head, bit 0x2 = trim
tail, 0 = no-op.  Use the ASCII set " \t\n\r" for BOTH sides (the current
mode-3 path uses Go's `strings.TrimSpace`, whose Unicode set also eats NBSP
and friends -- UNPROBED but almost certainly wrong; comment it).

### 2.17 coerce must also convert string <-> key  -- DONE (2026-06-10)  [simulator/value.go coerce]

`coerce` (used at assignment, declaration init, parameter binding, and
return) only promotes int -> float.  LSL also implicitly converts string <->
key at those points, and the runtime TYPE matters: list elements keep their
type, and `llListFindList` is type-strict (a key element never equals a
same-text string element -- this exact distinction was validated in-world
during lslparse's inline-cast fix).  Today
`f(key k) { ... llListFindList(["x"], [k]) ... }` called as `f("x")` leaves k
a KString in the sim, flipping that result.  Fix: in `coerce`, when target is
KKey and v is KString return `KeyVal(v.sval)`, and when target is KString and
v is KKey return `StringVal(v.sval)`.  Add a RESULT-style regression in
lslparse's `test_cases` afterwards (it becomes dual-run-visible once fixed).

### 2.18 LLAxes2Rot is a stub  -- DONE (2026-06-10)  [lsl/vector.go:98]

Returns identity regardless of input.  Implement the standard
rotation-matrix-to-quaternion conversion (fwd/left/up as matrix rows; see the
SL wiki's llAxes2Rot notes).  Low usage; P2.

## 3. Missing builtins worth adding (by lslparse-corpus usage count)

Counts are textual references across `../lslparse/script/test_cases`,
`../lslparse/test/*.lsl`.  Implement at least the starred ones; they affect
dual-run authority or common test scripts.

| builtin | uses | notes |
|---|---|---|
| llOrd* | 44 | section 2.3 |
| llRequestPermissions | 43 | enqueue a `run_time_permissions` event with the requested mask granted (sim policy: grant everything; follow the llListen pattern in builtins.go) |
| llDetectedKey | 36 | events.go already does llDetectedPos/Rot/Vel; same pattern |
| llGetLinkName* | 33 | read prim name by link number (primForLink exists in sim.go); NOTE: lslparse's `$getPrimNames` lowering calls this -- currently un-simulatable |
| llChar* | 33 | section 2.3 |
| llGetCreator* | 31 | prim creator UUID; IMPORTANT: lslparse's CSE pass folds llGetOwner/llGetKey/llGetCreator -- with llGetCreator unimplemented, its dual-run tests "pass" on matching zeros |
| llXorBase64 | 25 | XOR two base64 strings, repeating the second; see wiki for the legacy quirks |
| llGetUsedMemory | 22 | return any stable plausible number (e.g. 16384); bench scripts use it but never pin it in RESULT tests |
| llGetOwnerKey | 13 | world lookup by object key; fall back to echoing the arg |
| llListSortStrided | 12 | llListSort with an extra "sort by element k of each stride" parameter -- share 2.13's engine |
| llGetLinkNumber | 10 | prim's own link number |
| llList2ListStrided | 9 | classic strided extraction |
| llEscapeURL / llUnescapeURL | 9 | RFC percent-encoding; SL uppercases hex and escapes everything non-unreserved; llUnescapeURL handling of %00 is UNPROBED |
| llDie | 9 | halt the script/prim (treat like a stop signal; see enqueueStop) |
| llSHA1String / llMD5String | 2 | hex digests; llMD5String hashes `s + ":" + (string)nonce` |
| llKey2Name / llGetDisplayName | few | world lookup, "" fallback |

Also still unimplemented and referenced by real scripts: texture/alpha setters
(llSetTexture/llSetAlpha/llOffsetTexture/llScaleTexture), llCreateLink/
llBreakLink, llGetAttached, llTextBox, llRezObject.  These are world-state
features, not dual-run blockers -- P3, add as needed.

## 4. Architectural recommendations

1. **One conversion layer.**  parseLSLInt / parseLSLFloat / the G7 float
   formatter must exist exactly once and be used by both `simulator/value.go`
   and `lsl/types.go` (items 2.8/2.9/2.10 all stem from the duplication).
2. **Reuse lslparse's `script/lslmath` for trig and llEuler2Rot.**  lslsim
   already depends on the lslparse module.  lslmath is calibrated in-world to
   SL's float32 library (including the x<=0 log rule and Euler2Rot's
   `snapUnit` canonicalization); lsl/math.go and lsl/vector.go duplicate the
   formulas in float64 and can drift by 1 ulp from what lslparse's
   constant-folder emits -- which is precisely a dual-run false negative.
   Replace LLSin/LLCos/LLTan/LLAsin/LLAcos/LLLog/LLLog10/LLEuler2Rot bodies
   with calls into lslmath.
3. **Deterministic RNG.**  llFrand / llListRandomize / llGenerateKey use the
   global math/rand, which is randomly seeded per process in modern Go.  Any
   dual-run test touching them diverges between its two runs.  Seed a per-Sim
   `rand.Rand` with a fixed value at construction (overridable for the CLI),
   so the two harness runs see the same stream.
4. **Strict mode for unimplemented builtins.**  `evalCall` currently prints
   `[sim] unimplemented: X` and returns zero -- the dual run then agrees on
   zeros and silently certifies nothing (this is live today for llGetCreator).
   Add an option (off by default for CLI compatibility, ON in lslparse's test
   harness once the corpus is clean) that makes an unimplemented builtin a
   hard failure.
5. **Float `%` between floats** (eval.go floatFloatOp '%') casts to int32 --
   unreachable for valid LSL (no float modulus); replace with a panic carrying
   a clear message so a parser bug can't silently produce garbage.

## 5. Verification checklist (run after EVERY item)

1. `cd ~/lsl/lslsim && go test ./...`
2. `cd ~/lsl/lslparse/script && go test ./...`  (the RESULT suite
   executes through your changed simulator)
3. New unit tests cover every probed value cited in the item, verbatim.
4. After 2.1: move lslparse's `Documentation/fabel-review/test-result-modpow-neg-exp`
   into `script/test_cases/` and confirm it passes.
5. After 2.3: add lslparse RESULT tests exercising llChar/llOrd folds
   (they become dual-run-visible once the sim implements both).
6. If SL access is available, re-run the verify-simsem*.lsl scripts via
   `automate` and diff against the tables here; if a probe disagrees with this
   document, trust the fresh probe and update this file.

## 6. Rezzed-object wave -- DONE (2026-06-17)

Once `automate` could run in a non-attached (rezzed) object, the position /
geometry / physics / mass builtins that behave differently on an attachment
were ground-truthed against live SL (probes:
`../lslparse/sl_bench/verify-rezzed-{geom,physics,mass,objconsts}.lsl`).  All
fixes landed and both test suites are green.

Confirmed CORRECT already (no change): llGetBoundingBox is object-local and
rotation-INVARIANT for a single prim (the half-size box was right); llGetGeometricCenter
single prim = <0,0,0>; llGetLocalPos/Rot == root == world for a rezzed root prim;
static-object llGetVel/Accel/Omega = <0,0,0>; status bits default/round-trip;
llSetForce stores the force even while non-physical.

Fixed divergences:
- **OBJECT_* constant table was systematically misnumbered** past code 11
  (sim.go packed them 9..30 sequentially; SL's order differs).  Corrected the
  whole block to real-SL codes (e.g. OBJECT_ROOT 13->18, OBJECT_PHYSICS 16->21,
  OBJECT_PHANTOM 17->22, OBJECT_BODY_SHAPE_TYPE 21->26), added the missing
  OBJECT_SCRIPT_TIME(12)/PRIM_COUNT(30)/TOTAL_INVENTORY_COUNT(31)/SCALE(47), and
  dropped the invented OBJECT_AI_BEHAVIOR (not a real SL constant).
  `primObjectDetails`/`agentObjectDetails` switch cases were updated to the same
  codes and now also return PRIM_COUNT, BODY_SHAPE_TYPE (-1.0 for a prim), SCALE,
  and SCRIPT_TIME.  Note: lslparse folds named constants from the official
  lsl_definitions.yaml (correct values), so the live bug was the switch reading
  the wrong field for the correctly-folded code; literal-code unit tests masked
  it by only asserting list length.
- **llGetMass** = volume*10 (was volume*1000); **llGetMassMKS** = llGetMass*100
  (kilograms; was a duplicate of llGetMass); **llGetObjectMass** of a key in a
  worldless run now returns self mass (was 0).

Environment data, not bugs: llGround returns the configured flat height (real
region terrain ~22.02); llGetRegionCorner is the configured corner.

CAUTION for future probes: enabling STATUS_PHYSICS in-world, even toggled back
off within the same event, physically displaces the rezzed object (SL snaps /
settles it).  The physics probe was made non-destructive (it no longer enables
physics) after an early version moved the test object.

### 6a. Constant-table audit vs lsl_definitions.yaml -- DONE (2026-06-17)

Prompted by the OBJECT_* discovery, the WHOLE sim.go constant table was diffed
against the official `lsl_definitions.yaml` (the same file lslparse folds named
constants from, cached at ~/.cache/lslparse/lsl_definitions.yaml).  Int, float,
string/key, and vector/rotation constants were all checked; floats / strings /
keys / vectors were already correct.  Integer codes that were WRONG and are now
fixed (sim.go Define + the behavioral code + tests, all kept consistent):
- **LINK_ALL_OTHERS / LINK_ALL_CHILDREN were SWAPPED** (sim had CHILDREN=-2,
  OTHERS=-3; SL is OTHERS=-2, CHILDREN=-3).  `linkedPrims` (sim.go) had the
  -2/-3 bodies swapped to match; `primsForLink` was already correct, so the two
  resolvers disagreed.  Existing 2-prim routing tests could not see it (with the
  root as sender both selectors hit the lone child); the 3-prim `TestLinkedPrims`
  did once its `want`/labels were corrected.
- **LINKSETDATA_ENOKEY / LINKSETDATA_EPROTECTED were SWAPPED** (sim ENOKEY=3/
  EPROTECTED=2; SL ENOKEY=2/EPROTECTED=3).  The four `IntVal(2) // EPROTECTED`
  returns in builtins.go became `IntVal(3)`; added LINKSETDATA_NOTFOUND=4.  The
  event-action codes (UPDATE=1/DELETE=2/RESET=0/MULTIDELETE=3 in
  fireLinksetDataEvent) are a SEPARATE namespace and were already correct -- do
  not touch them.
- **PRIM_ALLOW_UNSIT/SCRIPTED_SIT_ONLY/SIT_TARGET were off-by-one** (sim 40/41/42;
  SL 39/40/41).  Only the Define table was wrong; the `paramSpecs` map already
  keyed on 39/40/41.
- **PRIM_SCULPT_INVERT/MIRROR are not real SL names**; renamed to
  PRIM_SCULPT_FLAG_INVERT(64)/MIRROR(128) and added FLAG_ANIMESH(32).

LESSON: a hand-maintained constant table WILL drift from lsl_definitions.yaml,
and lslparse folds the YAML value -- so the sim's switch/return code can silently
read the wrong field for a correctly-folded constant.

PERMANENT FIX (2026-06-17): the constant table is now GENERATED.
`simulator/generators/lslconst` reads lsl_definitions.yaml and emits
`simulator/lslconst_generated.go` -- a Go const for every LSL constant, verbatim
names, integers wrapped to signed 32-bit (4 vector/rotation constants can't be
Go consts and stay hand-defined in sim.go).  Regenerate with
`go generate ./simulator/...` or `make -C simulator lslconst`.  sim.go's Define
table and the builtin code (OBJECT_* switches in agentfns.go, LINKSETDATA
returns + event actions in builtins.go, LINK_* resolvers in sim.go, the
paramSpecs map and PRIM_* switches) now reference these named constants instead
of numeric literals, so a value can no longer drift from the YAML.  The only
remaining numeric literals are non-constant magic values (script-memory size,
default counts) and the 4 vector/rotation constants.
