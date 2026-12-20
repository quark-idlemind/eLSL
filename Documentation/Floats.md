# Floats in LSL, and What elslc Does to Them

This page is for script authors.  It says what is known about how Second Life
(Mono) handles `float` values, what is not known, and how elslc's optimizer
interacts with both.  The short version:

- SL computes in double precision and rounds to single precision (float32) when
  a value is stored.
- What a `float` function returns is sometimes rounded and sometimes not, and a
  script cannot tell which in advance.
- By default elslc does not try to keep the last bits of a float.
  `#pragma keep-precision` makes it try.
- Only values that are not exactly a float32 are affected, and only in their
  last bits.  Most scripts never notice.

Every SL result quoted below was measured in world, in plain LSL compiled by
SL's own compiler unless the text says otherwise.  The compiler-side reasoning
is in [OptimizerSafety.md](OptimizerSafety.md), sections
[68](OptimizerSafety.md#68-a-returned-float-is-not-reliably-narrowed-c109-e-f5-s28)
and
[74](OptimizerSafety.md#74-float-precision-is-kept-only-under-pragma-keep-precision-s29).
For the rest of what LSL does that the wiki does not say, see
[The LSL Nobody Told You About](LSL-Oddities.md), whose section 4 covers floats.

## The test value

The examples use 16777217 (2^24 + 1).  It is the smallest integer a float32
cannot hold; the nearest float32 is 16777216.  So `x - 16777216.0` prints
`1.000000` when `x` kept full precision and `0.000000` when it was rounded.
(`(string)` itself shows only about seven significant digits, which is why the
examples subtract first.)

## 1. How LSL treats floats

**Arithmetic is done in double precision.  A value is rounded to float32 only
when it is stored.**  The clearest measurement is the same sum, stored and not
stored:

```lsl
float g = 16777217;

default {
    state_entry() {
        float e = 16777216.0 + 1.0;
        llOwnerSay((string)(e - 16777216.0));                  // 0.000000  stored: rounded
        llOwnerSay((string)((16777216.0 + 1.0) - 16777216.0)); // 1.000000  never stored
        llOwnerSay((string)(g - 16777216.0));                  // 0.000000  a global rounds too
        llOwnerSay((string)((float)16777217 - 16777216.0));    // 1.000000  a cast is not a store
        llOwnerSay((string)(16777217.0 - 16777216.0));         // 0.000000  see "literal" below
    }
}
```

These are the stores that round:

| store | example |
|---|---|
| a local or global variable, by initializer or assignment | `float f = x * y;`, `f = x * y;` |
| a compound assignment, `++` or `--` | `f += x;`, `f *= x;`, `++f;` |
| a parameter: passing an argument to a `float` parameter | `foo(x * y)` |
| a built-in's float argument | `llFloor(x * y)` |
| a list element | `[x * y]`, `l += x * y;` |
| a vector or rotation component | `<x * y, 0, 0>`, `v.x = x * y;`, `r.s = x * y;` |
| `(string)` | `(string)(x * y)` |
| `(integer)` | `(integer)(x * y)` |

Each of these was measured in SL with values computed at run time, so that
SL's compiler could not fold them: a hundred readings of each form in each of
three runs, and every reading was rounded.  A parameter rounds whether the
function is tiny or not.  `(string)` rounds to float32 and then prints seven
significant digits, and `(integer)` rounds to float32 and then truncates.

Four more facts:

- **A float literal is float32.**  `16777217.0` is already 16777216 before any
  arithmetic, which is why the last line above prints `0.000000`.  An integer
  literal has no such limit: `16777217` is exact until it is stored in a float.
- **A `(float)` cast is not a store.**  `(float)16777217` stays 16777217 while
  it is only being computed with, and so does `(float)(x + 1)` for a float
  `x`, measured with run-time values.
- **A built-in's float result is float32.**  `llSqrt(2.0)`, `llPow(2.0, 0.5)`,
  `llVecMag` and `llVecDist` returned the float32 square root of 2, not the
  double, and `llPow(3.0, 16.0)` returned 43046720 rather than 43046721, in
  every reading.  elslc relies on this.
- **The value of an assignment to a local variable or a parameter is not
  rounded.**  The variable is, but the expression `(f = x * y)` hands on the
  value from before the store, and so do `(f += x)`, `(f -= x)`, `++f` and
  `--f`; `(f = n)` with an integer `n` hands on `n` exactly:

  ```lsl
  float big = 16777216.0;   // with one = 1, both at run time
  float f;
  llOwnerSay((string)((f = big + one) - 16777216.0));   // 1.000000  the expression
  llOwnerSay((string)(f - 16777216.0));                 // 0.000000  the variable
  ```

  For a **global** variable, or a **vector or rotation component** (local or
  global), the value is the rounded one, the same as the variable:
  `(g = big + one) - 16777216.0` and `(v.x = big + one) - 16777216.0` both
  print `0.000000`.  `f++` hands on the old value, which was already stored.

  By default elslc's optimizer rounds a constant right side as it would for a
  plain store, also when the assignment's value is used, so for a local `f`
  `(f = 1.0 / 3) * 3.0 == 1.0`, which is `1` in SL, becomes `(f = 0.33333334)
  * 3.0 == 1.0`, which is `0`.  That is the kind of last-bits change the
  default allows (section 4); a rounding that would overflow to an infinity
  or underflow to zero is not made.  Under `#pragma keep-precision` the right side
  stays as written wherever a local's or a parameter's assignment value is
  used for anything but another store.

## 2. What a float function returns

LSL does not say what precision a `float` function's result has, and SL
gives either.  Both outcomes have been measured in plain LSL.  A likely reason,
read from `lslcomp` (a port of a Linden compiler more than ten years old) and
not measured: it declares the function as returning float32 but hands back the
double it computed, with no rounding, so Mono decides at run time what the
caller sees.  The compiler SL runs today may differ.

```lsl
integer Z;

float small(integer n)  { return n; }
float larger(integer n) { Z = Z + llAbs(0); return n; }
float plusOne(float a)  { return a + 1.0; }
float third()           { return 1.0 / 3; }
```

| call (n = 16777217, a = 16777216.0, both run-time values) | SL returned |
|---|---|
| `small(n) - 16777216.0` | `0.000000`: rounded, in 200 of 200 calls |
| `larger(n) - 16777216.0` | `1.000000`: full precision, in 199 of 200 calls |
| `plusOne(a) - 16777216.0` | `0.000000`: rounded, in 200 of 200 calls |
| `third() * 3.0 == 1.0` | `1`: full precision |

The pattern most probes showed is that tiny functions return rounded values and
larger ones (a loop, a call, or just `return a + a + a + a + 1.0;`) return full
precision -- even `return n;` and the constant `return 16777217;`.  But it is
not the whole story:

- `third()` is as tiny as `plusOne()` and returned full precision.
- A larger function sometimes returns a rounded value anyway, most often on the
  first call of a run, though not in every probe, and at positions that change
  from run to run.

Why is not known.  (One guess, not measured, is that Mono's JIT inlines small
functions and rounds the result when it does.)  What follows for a script
author:

- **An integer return is no different from a float one.**
- **An edit that does not touch the `return` can change what a function
  returns.**  Deleting the do-nothing `Z = Z + llAbs(0);` from `larger()`
  leaves `return n;` alone, and SL's answer went from `1.000000` to `0.000000`.
  (Measured: elslc made exactly that edit, see section 5.)

**The one reliable rule: store the value in a float variable before returning
it.**

```lsl
float plusOnePinned(float a) { float r = a + 1.0; return r; }
```

`r` holds a float32, and a float32 is the same number whichever precision the
return is handed back at, so the caller always sees the rounded value.  This
was measured in SL in three larger functions (a loop, four additions, a
library call): without the store they returned full precision in 597 to 599
of 600 calls per run, and with it they returned the rounded value in all 600,
in each of three runs.

That rule is for plain LSL.  **Under elslc's default the store is removed**:
the optimizer substitutes `a + 1.0` for `r`, emitting `return a + 1.0;`, and the
pin is gone.  With elslc, a store before a return pins precision only under
`#pragma keep-precision` or inside a `${ ... }$` block (section 5).

## 3. Who is affected

Only values that are not exactly a float32, and only in their last bits.  A
value like `0.5`, `2.0`, or any whole number up to 16777216 in magnitude is
exact at both precisions, so nothing here changes it.  You can notice the
difference when a script

- compares floats with `==` or `!=`, or compares a value that sits right on
  the boundary with `<` or `>`;
- carries integers above 2^24 (16777216) in floats;
- prints or encodes a float at more precision than `(string)` shows, for
  example by subtracting a large part first, as the examples here do.

Positions, colours, timers and most arithmetic are none of these.

## 4. What elslc does by default

By default elslc does not try to keep float precision.  Since a script cannot
know the last bits of such a value in plain LSL, the optimizer makes changes
that may alter them, when those changes make the script smaller.  For example
(each of these is what elslc emits by default):

| source | default output |
|---|---|
| `float y = x / 3.0;` `if (y * 3.0 == x) ...` (`y` used once) | `if ((x / 3.0) * 3 == x) ...` -- the store that rounded `y` is gone |
| `if (x < 0.1 + 0.2) ...` | `if (x < 0.3) ...` |
| `x * (1.0 / 3)` | `x * 0.33333334` |
| `float third() { return 1.0 / 3; }` | `return 0.33333334;` |
| `float r = a + 1.0; return r;` | `return a + 1.0;` |
| `(f = 1.0 / 3) * 3.0 == 1.0` (`f` a local) | `(f = 0.33333334) * 3.0 == 1.0` |

The `third()` change was measured in SL: as written, `third() * 3.0 == 1.0` was
`1`; with `return 0.33333334;` it was `0`.  So was the assignment: `1` as
written, `0` as emitted.

Calls are affected too: a call to a deterministic `float` function may be
computed once and kept in a float variable, and an inlined `float` function
may hold its result in a float variable, whatever the function returns.

So the output may differ from the unoptimized script in the last bits of such
values, and through them in anything computed from them, such as a comparison
that falls the other way.

Nothing more than the last bits.  A store of a value past single precision's
range does more than round it: SL makes it `Infinity`, or, below about 1e-38, a
denormal with fewer bits or 0.  Measured with run-time values, 100 of 100
readings in 3 of 3 runs: with `a = 1e10`, a parameter, a local and a list element
all turn `a * 1e30` into `Infinity`, as does `llFabs`, so `x * 1e-30`
after the store is `Infinity` too, and `1e10` with no store between.  So the
default removes a store -- the `y` in the first row of the table, an inlined
function's parameter, a literal list's element -- only where the value stays
in range.  For a value the script computes at run time it assumes a sane
magnitude: every float read at run time (a variable, a parameter, a component,
a built-in's result) is 0 or between 2^-60 and 2^60, about 8.7e-19 to 1.2e18,
and so is a difference of such values that nearly cancels.  So `x + 1.0`,
`x * y`, `x * 0.5` and `x / 3.0` lose their stores, and `float y = a * 1e30;`
keeps its store, since the constant takes it out of range whatever `a` is.  A
user function's result is not assumed to be sane; it keeps its store.

The assumption is not a fact.  A script whose values come near single
precision's limits can see `Infinity` or 0 where SL computes a finite number,
or the reverse: with `a = 3e38`, `float t = a + a; t - a` is `Infinity` in SL
and 3e38 after elslc removes `t`.  The README's "Run-Time Floats Are Assumed
to Be of Sane Magnitude" says why the default makes it.  Under
`#pragma keep-precision` it is not made.

Folding that reproduces SL's rounding exactly is still done in every mode,
because it costs nothing.  All five lines of the first example in section 1
fold to the strings SL prints (`llOwnerSay("0.000000");`,
`llOwnerSay("1.000000");`, ...): a constant stored into a float is rounded as SL
rounds it, and constants are compared and combined at full precision.

## 5. `#pragma keep-precision`

With `#pragma keep-precision` in the script (or `-P keep-precision` on the
command line), elslc tries never to change a value's precision, up or down,
through its own transformations.  Every example in the table in section 4 is
then left as written.  A call to a `float` function is cached, inlined or held in a
float variable only where the precision of its result cannot matter; a
`$inline` call anywhere else is a compile error that says why.

**What it cannot promise.**  SL may change the precision of a function's
result when the function's body changes size, and when it does that cannot be
predicted.  So any optimization that shrinks or grows a `float` function's body
can flip what it returns, and the pragma does not prevent that.  `larger()`
from section 2 is the measured case: under the default and under the pragma
alike, elslc removes `Z = Z + llAbs(0);` (it does nothing) and emits

```lsl
float larger(integer n) {
    return n;
}
```

and SL's answer for `larger(n) - 16777216.0` went from `1.000000` (as written)
to `0.000000` (elslc's output), in both runs of each.

There are two ways to pin a function's return:

- **Write its body as `${ ... }$`.**  The optimizer leaves the body alone and
  never inlines or caches its calls, so SL runs the function you wrote, in any
  mode:

  ```lsl
  float larger(integer n) ${
      Z = Z + llAbs(0);
      return n;
  }$
  ```

  That keeps plain LSL's behaviour -- including its unpredictability, since
  plain LSL does not pin a return either.  See the README,
  ["Blocks the Optimizer Leaves Alone"](../README.md#blocks-the-optimizer-leaves-alone).
- **Under `keep-precision`, store before returning:**
  `float r = ...; return r;` is kept, so the function always returns the
  rounded value.  Put the same store inside `${ ... }$` to get that without the
  pragma.

## 6. What to do

- **Most scripts: nothing.**  If the script does not depend on the last bits
  of a float, the default is smaller and behaves the same.
- **Do not compare computed floats with `==`.**  Compare with a tolerance that
  suits the values:

  ```lsl
  if (llFabs(a - b) < 0.0001) ...        // instead of  if (a == b)
  ```

  and allow for the tolerance in a boundary test (`x < limit + 0.0001`).  A
  difference in the last bits then changes the answer only for a value that
  lies right at the tolerance, instead of for any value that should be equal.
- **Keep large integers in `integer` variables.**  A float holds every integer
  only up to 16777216.
- **Use `#pragma keep-precision`** when a script's output must match the
  unoptimized script's bit for bit, as far as elslc can see.
- **Write a function as `f(...) ${ ... }$`** when its result must be what
  plain LSL gives for the code you wrote, whatever the optimizer would do to
  its body.  Add a store before the return to make that result always
  rounded.

## 7. The simulator cannot show these differences

elslsim does not model SL's return-precision behaviour.  It hands back a float
expression's result at full precision and an integer one rounded, every time;
SL does neither consistently.  So a script that behaves the same in elslsim
optimized and unoptimized can still differ in SL in the last bits of a
returned float.  For stores (section 1), elslsim matched SL in every case
measured, and so it does for the value of an assignment expression: unrounded
for a local or a parameter, rounded for a global or a component.
