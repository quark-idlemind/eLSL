# The LSL Nobody Told You About

Most of us learned LSL the same way: copy a door script, break it, fix it, and
read the wiki when something refuses to work. That gets you a long way. It also
leaves you with a mental model that is mostly C with the serial numbers filed
off, and LSL is happy to let you keep that model right up to the moment it
costs you an evening.

Everything below was measured on the live grid, by scripts written to answer
one small question each. A few hundred of those probes later, the language
turned out to be stranger than the folklore says, and in places the folklore
is simply wrong. Where something was not measured, we say so.

Two cautions before you start. All of this is Mono, on the main grid, in 2026.
The old LSO engine differs in places, and the servers change: the sensor limit
below was once 16. And a measurement tells you *what* happens, not *why*. Where
this article offers a reason, it is the simplest explanation that fits every
case we tried, not something read out of the server's source.

You do not need to read this in order. If you only have ten minutes, read the
first two sections and the one on memory.

## Contents

1. [The operators lie to you](#1-the-operators-lie-to-you)
2. [What counts as true](#2-what-counts-as-true)
3. [Integers and the casts that feed them](#3-integers-and-the-casts-that-feed-them)
4. [Floats: single on paper, double in flight](#4-floats-single-on-paper-double-in-flight)
5. [Infinity, NaN and the things that kill a script](#5-infinity-nan-and-the-things-that-kill-a-script)
6. [Rotations](#6-rotations)
7. [Strings](#7-strings)
8. [Lists](#8-lists)
9. [States are not function calls](#9-states-are-not-function-calls)
10. [Time, frames and the event queue](#10-time-frames-and-the-event-queue)
11. [Scripts talking to scripts](#11-scripts-talking-to-scripts)
12. [Where the memory goes](#12-where-the-memory-goes)
13. [A few loose ends](#13-a-few-loose-ends)

---

## 1. The operators lie to you

### `&&` and `||` run both sides

This is the big one, and it bites people with years of experience.

```lsl
if (id != NULL_KEY && isFriend(id))
```

In C, `isFriend` is skipped when the first test fails. In LSL it is always
called. There is no short-circuit. It is worse than that, because of the next
item: the right-hand side runs *first*, so `isFriend` has already been handed
the null key before the left-hand test is even looked at. If the second half is
expensive, or only safe when the first half is true, you have to nest:

```lsl
if (id)                    // true only for a valid, non-null key
    if (isFriend(id))
```

### Operands run right to left, arguments left to right

Take two functions that each announce themselves in chat.

```lsl
integer n = f() + g();     // g runs first, then f
h(f(), g());               // f runs first, then g
```

A binary operator evaluates its right operand first. A call evaluates its
arguments in the order you wrote them. If `f` and `g` have no side effects you
will never notice. If they pop from the same list, you will.

### The control flow you do not have

There is no `?:`, no `switch`, no `break`, no `continue` and no `const`. The
only ways out of a nested loop are `return` and `jump`. And `jump` has its own
trap: a label belongs to the whole function or event body, not to the block it
sits in. Two `@done` labels in one function will not save, even if they are in
separate loops. The same name in a different function is fine.

A few more refusals worth knowing before the compiler tells you:

* Functions must all appear before the first `state`. There are no forward
  declarations.
* `[1, 2,]` is a syntax error. No trailing comma.
* This function is rejected with "Not all code paths return a value", because
  the loop might run zero times:

  ```lsl
  integer f(integer x) { while (x) { return 1; } }
  ```

### Global initializers allow no arithmetic at all

```lsl
integer SIZE = 3 + 4;      // syntax error
```

A global's initial value has to be a literal or the name of a global declared
above it. Any operator is refused, however harmless. Put the same expression in
a local and it compiles.

### A local's initializer sees the *outer* name

```lsl
integer x = 10;

show() {
    integer x = x + 1;     // reads the global: 11
}
```

The new `x` does not exist until its declaration is finished, so the `x` on
the right is the global. With no global of that name, you get "Name not defined
within scope". The same rule means a line that uses a local *above* its
declaration quietly picks up a global of the same name if there is one.

### Declarations are re-run, not hoisted

```lsl
@again;
integer total;             // zero again on every pass
total += 5;
if (more()) jump again;
```

Each time execution passes a declaration, the variable is set back to its zero
value, or its initializer runs again. A backward `jump` over a declaration
resets it.

### Compound assignment is inconsistent

With an integer `i`, the statements `i += 1.5`, `i -= 1.5` and `i /= 1.5` are
compile errors. But `i *= 1.5` compiles, and truncates toward zero: 7 becomes
10, and -7 becomes -10. Nobody knows why that one got through.

### Operators that mean something else

| Expression | What it does |
|---|---|
| `vector * vector` | dot product (a float) |
| `vector % vector` | cross product |
| `vector * rotation` | rotates the vector |
| `vector / rotation` | rotates it the other way |
| `list == list` | compares the **lengths** |
| `list != list` | the **difference** in lengths |

The last two get a section of their own below. Also: strings, vectors and
rotations have no `<` or `>` at all, and `string + key` does not compile until
you cast the key.

---

## 2. What counts as true

`if (x)` accepts every type, and each type has its own idea of truth.

| Type | False when |
|---|---|
| integer | zero |
| float | `0.0` or `-0.0` |
| string | empty. `"0"` and `" "` are **true** |
| key | anything that is not a valid, non-null UUID |
| vector | `<0,0,0>` |
| rotation | the identity, `<0,0,0,1>` |
| list | empty |

Two of these are useful. `if (id)` is a free UUID validator: it is false for
`""`, for `NULL_KEY`, and for any string that is not shaped like a UUID. No
regular expression needed.

The rotation rule is the one that surprises people. "Zero" for a rotation is
`ZERO_ROTATION`, the identity, which is `<0,0,0,1>`. A rotation of all zeros,
`<0,0,0,0>`, is true.

Booleans are just integers. `TRUE + TRUE` is 2, `!2` is 0, and `!!x` squashes
anything to 0 or 1. `!` does not work on a string or a float.

---

## 3. Integers and the casts that feed them

Integer arithmetic is mostly what C gives you. Division truncates toward zero,
`%` takes the sign of the left operand (`-7 % 3` is -1), and overflow wraps
silently. The corners are where it gets interesting.

* `INT_MIN / -1` does not crash. It is `INT_MIN`. So is `llAbs(INT_MIN)`, which
  means `llAbs` can return a negative number.
* Shift counts use only their low five bits. `1 << 32` is 1, `1 << 33` is 2,
  and `1 << -1` is `INT_MIN`. No error for a negative count.
* `>>` copies the sign bit. There is no unsigned shift.
* `llRound` is `floor(x + 0.5)`. So `llRound(2.5)` is 3 and `llRound(-2.5)` is
  -2. Ties go up, not away from zero and not to even.

### Literals that are too big

The compiler reads an integer literal as an unsigned 32-bit number. Up to
`4294967295` it reinterprets the bits, so `3000000000` is -1294967296. Past
that it does not wrap. It gives up and hands you **-1**. Both `4294967296` and
`9999999999` are -1.

### Float to integer

`(integer)` on a float truncates toward zero, as you would expect. But every
value that does not fit, and every infinity and NaN, becomes `INT_MIN`. Not the
nearest integer, not a wrapped one.

```lsl
(integer)3000000000.0      // INT_MIN
(integer)2147483647.0      // INT_MIN too
```

The second line looks wrong, since 2147483647 is the largest integer and ought
to fit. But a float cannot hold that number exactly. The literal rounds up to
2^31, which is one too many.

### String to integer

`(integer)` on a string skips leading whitespace, takes an optional sign, reads
digits and stops at the first thing that is not a digit. It never complains.

| Cast | Result | Why |
|---|---:|---|
| `(integer)"abc"` | 0 | no digits |
| `(integer)"1e3"` | 1 | stops at the `e` |
| `(float)"1e3"` | 1000.0 | the float cast does know exponents |
| `(integer)"0x1F"` | 31 | hex is understood |
| `(integer)"-0x10"` | 0 | but not after a sign |
| `(integer)" 0x10"` | 0 | or after a space |
| `(integer)"010"` | 10 | no octal |
| `(integer)"0b101"` | 0 | no binary |
| `(integer)"3000000000"` | -1294967296 | wraps |
| `(integer)"-9999999999"` | -1 | too many digits gives -1, whatever the sign |

Hex only works when `0x` is the very first thing in the string. The same
forgiving attitude covers every other cast: `(vector)"garbage"` is `<0,0,0>`.

---

## 4. Floats: single on paper, double in flight

Ask an LSL scripter how precise a float is and you will hear "single
precision, about seven digits". That is true of what you can *store*. It is
not true of what LSL *computes with*.

The rule, checked bit by bit in world:

* A float **literal** is single precision.
* **Arithmetic** is done in double precision.
* The result is rounded back to single only when it is **stored**: assigned to
  a variable, passed as a parameter, put in a list or a vector, or converted to
  a string.
* A `(float)` cast of something already a float does nothing. It does not
  round.

So an expression carries more precision in the middle than at either end. Most
of the time you cannot tell. Here is a case where you can:

```lsl
16777217.0 == (float)16777217      // false
```

The literal on the left is rounded to single precision at compile time and
becomes 16777216. The cast on the right converts the integer exactly, in
double. They differ by one.

### The return value problem

A `return` is not on that list of stores, and this is the uncomfortable part.
Whether a `float` function hands back the full double or a rounded single is
not something you control.

```lsl
float third() { return 1.0 / 3; }

if (third() * 3.0 == 1.0)      // true when we ran it
```

Had the third been rounded to single on the way out, the multiplication would
give 1.00000003 and the test would fail. It passed, so the caller received the
double. But another function, just as small, came back rounded. The difference
has been seen to follow the *size of the function's body*. Add an unrelated
line to a function and the last bits of its result can move.

If you compare floats for exact equality, or hash them, or pack them into
integers, pin the value down. Store it in a `float` variable and return the
variable. That came back rounded in every shape we tried.

### Three ways to print a float, three answers

The functions that turn a float into text do not share code, and it shows.

| | `(string)f` | in `llDumpList2String` | in `llList2CSV` |
|---|---|---|---|
| `16777216.0` | `16777220.000000` | `16777220.000000` | `16777216.000000` |
| infinity | `Infinity` | `Infinity` | `inf` |
| NaN | `NaN` | `NaN` | `nan` or `-nan` |
| `-0.0` | `-0.000000` | `0.000000` | `-0.000000` |

A plain `(string)` cast keeps seven significant digits and then pads to six
decimals, which is why 16777216 prints as 16777220. `llList2CSV` goes through
a different formatter and prints the number as it really is. If you need to
send a float somewhere and get the same float back, neither is good enough;
send the bits.

Vectors have their own version of this. `(string)<1,2,3>` prints **five**
decimals per component. Put the same vector in a list and print the list, and
you get **six**.

The friendly side of all this rounding: `0.1 + 0.2` prints `0.300000`. The
error is there, but it lives below the sixth decimal where you cannot see it.

---

## 5. Infinity, NaN and the things that kill a script

### Making them on purpose

LSL has no `INFINITY` constant, but it will make one if you ask.

```lsl
float inf  = (float)"inf";         // "Infinity" works too
float ninf = (float)"-inf";
float nan  = (float)"nan";
```

There is also a literal for infinity, though it does not look like one. A
decimal too large to represent is quietly saturated by the compiler, so
`1e3000` *is* positive infinity and `-1e3000` is negative infinity. This is the
only way to put infinity in a global initializer, where casts are not allowed.

NaN has no literal. If you want it in a global, assign it in `state_entry`.

Arithmetic makes them as well. Overflow gives infinity (`llPow(10, 40)`), and
`inf - inf` or `llSqrt(-1)` gives NaN. The script carries on.

### What division does instead

Division is the exception. A float divided by zero does not give infinity. It
kills the script with a Math Error. So does any float division whose result
would be NaN, such as `inf / inf`. But a division that merely overflows is
fine: `2.0 / 1e-40` is infinity and nobody minds.

The complete list of things that are fatal is short:

* integer `/` or `%` by zero
* float or vector division by zero
* a float division that would produce NaN
* running out of memory (the stack and the heap collide)

That is every one we found. A list index a mile out of range, a wrong-type `llList2*`,
a nonsense cast: these all return a zero value and keep going.

One annoyance: chat shows the same "Script run-time error" for all of the
fatal ones. To find out which it was, open the script error window in the
viewer.

### NaN compares strangely, even for NaN

The textbook says every comparison with NaN is false. In LSL, `<`, `>` and `==`
are false, but **`<=` and `>=` are true**. Even `nan >= nan`. It is what you would get if `a >= b` were
computed as "not `a < b`": since `a < b` is false, there you are.

The safe NaN test is the classic one: `x != x`.

### The math library has no consistent idea of an error

| Call | Result |
|---|---|
| `llSqrt(-1)` | NaN |
| `llAcos(2)` | NaN |
| `llPow(-2, 0.5)` | NaN |
| `llPow(0, -1)` | Infinity |
| `llLog(0)` | **0.0** |
| `llLog(-1)` | **0.0** |
| `llAtan2(0, 0)` | 0.0 |

`llLog` of zero should be negative infinity and is plain zero. If you take logs
of user input, check the argument yourself.

The best of these: `llSin(1e20)` is `1e20`. A sine of a hundred quintillion.
The trig functions behave exactly like the processor's old x87 instructions,
which give up on enormous arguments and return the input untouched. Results
are trustworthy up to about a billion radians and drift after that.

### Negative zero

`-0.0` exists, is false in an `if`, and prints as `-0.000000`. It leads to one
nice piece of trivia: `x += 0` is not a no-op for a float, because it turns
`-0.0` into `+0.0`. And `llFabs(-0.0)` returns `-0.0`, which is not what an
absolute value is for.

---

## 6. Rotations

### Read products left to right

`v * r` rotates the vector `v` by `r`. `a * b` means "do `a`, then `b`":

```lsl
v * (a * b)  ==  (v * a) * b
```

If you learned quaternions from a mathematics text, this is backwards from the
product you were taught. It is at least consistent, and it reads naturally in
the order you type it.

A warning if you ever test rotation code: a half turn and the identity are
their own inverses, so they pass no matter which way round you got it. Test
with a quarter turn.

### `vector / float` is not a division

Dividing a vector by a number multiplies it by the reciprocal, and the
reciprocal is rounded to single precision first. `<49,0,0> / 7.0` has an x of
7.0000005, not 7. If you need the exact quotient, divide the components
yourself.

### `llEuler2Rot` and `llRot2Euler` are not the textbook formulas

We eventually matched both functions bit for bit, after several confident
theories that were each wrong. What they actually do explains a handful of
things you may have seen and shrugged at.

**Tiny angles vanish.** `llEuler2Rot` builds a rotation matrix first, and any
row within about 0.0000141 radians of an axis is snapped exactly onto it. So a
very small rotation gives you exactly the identity, and `PI` gives an exact
half turn. Good for tidiness, bad if you were accumulating tiny steps.

**The sign of `s` is not fixed.** About one result in three is the negative of
the quaternion you would calculate by hand. It represents the same rotation,
but if your code assumes `s` is never negative, it is wrong.
`llEuler2Rot(<2,2,2>)` is `<0.62822, -0.13693, 0.62822, -0.43809>`.

**The result is not normalized.** Close, but not exactly unit length.

**Huge angles fall apart,** in two stages. To strip whole turns from an angle,
the function counts them and subtracts that count times 360 degrees. The
product is held in single precision, and at a few million radians it is too
big for a float to hold every multiple of 360. Some get rounded to a neighbour
8 degrees away, and your answer is off by the same amount. Then, above about
14 billion radians, the count of turns itself overflows its 32 bits and nothing
is stripped at all. From there on, and for infinity or NaN, you always get the
same rotation of about 25.07 degrees, whatever you passed in.

**Pointing straight up loses a degree of freedom.** `llRot2Euler` handles
gimbal lock by brute force. Within about 0.29 degrees of pitching straight up
or down, it sets roll to zero and puts everything into yaw:

```lsl
llRot2Euler(llEuler2Rot(<0.3, 1.5679, 0.2>))   // <0, 1.56797, 0.49999>
```

You put in a roll of 0.3 and got back 0. The rotation is the same; the numbers
are not. Never expect Euler angles to round-trip.

### `llRotBetween` has thresholds

It is not the "shortest arc" formula you find on the web. It normalizes both
vectors and looks at their dot product. Above 0.99999 it returns the identity,
so two directions less than about a quarter of a degree apart are treated as
the same. Below -0.99999 it returns a fixed half turn chosen from the first
vector alone. Only in between does it do real work. A zero vector on either
side gives the identity.

### Small things

* `llRot2Angle` always answers between 0 and pi. Past pi, it flips the axis
  and gives you the short way round.
* `llRot2Angle(<0,0,0,0>)` is 0. A rotation too short to have a direction is
  treated as the identity.
* Vector and rotation `==` compares component by component, exactly. Two
  rotations that mean the same turn but differ in sign are not equal.

---

## 7. Strings

Strings are counted in Unicode code points. An emoji has a length of 1, and so
does `é`. That is nicer than most languages manage. Memory is another matter:
a character costs about two bytes, and more for the exotic ones.

The rest is a list of things that are easy to get wrong:

**There is no NUL.** `llChar(0)` is the empty string.

**`\t` is four spaces.** In a string literal, `\n` is a real newline, but `\t`
is expanded to four spaces by the compiler, and `\r` is not an escape at all.
If you need a real tab or carriage return, build it with `llChar`:
`llChar(9)` is a tab and `llChar(13)` a carriage return. The older
`llUnescapeURL("%09")` trick still works but costs more.

**`llEscapeURL` over-escapes.** It encodes everything that is not a letter or a
digit, including `-`, `.`, `_` and `~`, which the standard says to leave alone.
Servers do not mind, but a signature computed over the URL will.

**`llUnescapeURL` never complains.** A `%` takes the next two characters
whatever they are, and one that is not a hex digit counts as 0: `"a%4gb"` is
`"a@b"`. What ends the string early is a NUL, so `%00` does, and so does an
escape with no hex digit in it (`"a%zzb"` is `"a"`), and a `%` with fewer than
two characters after it.

**Inverted ranges are a feature.** The wiki documents this one, but it is
forgotten often enough to repeat. When the start index is past the end index,
`llGetSubString` does not return an empty string. It returns everything
*outside* the range:

```lsl
llGetSubString("abcdef", 4, 1)       // "abef"
llDeleteSubString("abcdef", 4, 1)    // "cd"
```

**Case conversion uses an old table.** `llToUpper` and `llToLower` know nothing
of scripts added to Unicode in the last couple of decades. Georgian, Cherokee
and Glagolitic pass through untouched, and so does everything outside the
Basic Multilingual Plane.

**`llBase64ToString` cleans up after you.** Invalid UTF-8 and control
characters become `?`. Except, thanks to an off-by-one, the very last character
of the string, which is spared.

Two more to file away: `llSubStringIndex` with an empty search string returns
0, and `(string)` of a list glues the elements together with nothing in
between, so `(string)[1,2,3]` is `"123"`.

---

## 8. Lists

### Equality that is not

```lsl
if ([1, 2, 3] == [9, 9, 9])      // true
```

`==` on lists compares lengths and nothing else. And `!=` does not even return
a boolean; it returns the difference in length. `[1,2] != [1,2,3]` is -1.

This is how the old `(L != [])` idiom works. It is not a test for an empty
list, it *is* the length of the list, and for years it was the cheapest way to
get it.

### An integer 1 is not a float 1.0

Lists remember the type of each element. `llListFindList([1.0], [1])` finds
nothing. This is the usual reason a search fails on data that looks right when
you print it: something was stored as a float, or as a string, or as a key
where you compare against a string.

Reading an element as the wrong type gives a zero rather than a conversion in
some cases you might expect to work. `llList2Float` of a vector element is 0,
not its length. `llList2Key` of an integer is `""`. On the other hand,
`llList2Integer(["0xFF"])` is 255.

### `llListSort` only sorts like with like

Sort a list of mixed types ascending and each type is sorted among its own
positions:

```lsl
llListSort([3, 1.5, 2, 0.5], 1, TRUE)    // [2, 0.5, 3, 1.5]
```

The integers 3 and 2 swapped. The floats 1.5 and 0.5 swapped. No integer was
ever compared with a float.

Its results match a simple exchange sort on every list we tried, and that has
consequences:

* Ascending sort is not stable. Records with equal keys may change order.
* Descending sort *reverses* records with equal keys.
* Descending sort of mixed types is close to meaningless. A list that
  alternates types comes back reversed.
* Rotations are never reordered. NaN makes a mess.
* If the stride does not divide the list length, you get the list back
  unchanged, with no error.

### `llParseString2List` has rules nobody remembers

* When two separators could match at the same spot, the one **earlier in your
  list** wins, not the longer one. With `["=", "=="]`, the string `"a==b"` is
  split on a single `=` twice. Put the long ones first.
* A separator beats a spacer at the same position, whatever their lengths.
* Each of the two lists is limited to **eight** entries. The ninth and later
  are ignored without a word.

### JSON oddities

`llList2Json` writes `TRUE` and `FALSE` as `1` and `0`, because they are
integers and it cannot tell. Use the `JSON_TRUE` and `JSON_FALSE` constants.
`llJsonSetValue` sorts object keys alphabetically while `llList2Json` keeps the
order you gave. A missing key reads back as `JSON_INVALID`, not an empty
string. And every `/` in a string comes out as `\/`, which is legal JSON but
will surprise anything that compares the text.

### Statistics

`llListStatistics` with `LIST_STAT_STD_DEV` gives the *sample* standard
deviation, dividing by N-1. If you wanted the population figure, you have to
correct it.

---

## 9. States are not function calls

A `state` statement does not call anything and does not come back.

**In an event handler,** `state foo;` ends the handler on the spot. Lines after
it do not run.

**Inside a function,** it is odder. The function stops at that statement and
returns to its caller, yielding zero (or an empty string, or whatever the zero
of its return type is). The caller carries on as if nothing happened. The
handler runs to its end. *Then* the state changes.

```lsl
integer leave() {
    if (TRUE) state other;
    return 42;           // never reached
}

default {
    touch_start(integer n) {
        integer r = leave();           // r is 0
        llOwnerSay("still here");      // this runs
    }                                  // the change happens here
}
```

If several changes are requested this way before the handler ends, the last one
that names a *different* state wins.

That `if (TRUE)` is not decoration. Write a bare `state other;` in a function
and the compiler refuses with "Global functions can't change state". But its
check is shallow. It does not look inside an `if` that has no `else`, or inside
a loop body, so a state change hidden under either one compiles and runs:

```lsl
f()          { state two; }                        // refused
f(integer i) { if (i) { state two; } }             // fine
f(integer i) { while (i) { state two; } }          // fine
f(integer i) { if (i) { state two; } else { } }    // refused
```

Adding an `else` to a working script can be enough to stop it compiling.

### Changing to the state you are in

`state default;` while in `default` is not a transition. Neither `state_exit`
nor `state_entry` runs. But it still ends the handler. If you were using it as
a cheap "restart this state", it never did that. It was only an expensive
`return`.

### What survives a change

| | After `state x` | After `llResetScript` |
|---|---|---|
| Globals | kept | reset to initializers |
| Running timer | **kept** | cleared |
| Queued events | **thrown away** | thrown away |
| Linkset Data | kept | kept |
| Which state | `x` | `default` |

Two entries deserve a second look. A timer keeps ticking across a state change,
so a state with no `timer` handler can still be paying for one. And the event
queue is emptied: a link message you sent yourself just before changing state
will never arrive.

Listens are documented as being released on a state change. We did not measure
that one, but open them in `state_entry` and you are safe either way.

`llResetScript` goes back to `default`, wherever you were. It also wins over
any state change that was pending.

A run-time error later in the same handler cancels a pending state change, and
`state_exit` runs even when the change was made from inside `state_entry`.

---

## 10. Time, frames and the event queue

A region runs at about 45 frames a second, so a frame is about 22 ms.
Everything a script does is measured out in frames.

* **Timers fire on every other frame at best**, about 22 times a second.
  `llSetTimerEvent(0.001)` and `llSetTimerEvent(0.022)` are the same timer.
  From about 0.1 seconds upward, the interval you ask for is the interval you
  get.
* **Link messages and HTTP requests arrive every frame**, about 45 a second.
  If you need a fast tick, a link message to yourself is twice as fast as a
  timer.
* **`llSleep` rounds up to a frame.** The shortest sleep is about 22 ms.
* **`llSetPos` and `llSetRot` take about 0.2 seconds each**, even when the
  position does not change. `llSetRegionPos` has no such delay.

A script is not given a whole event to itself. It can be paused in the middle
of a handler so others get a turn, which is why a six-second busy loop in one
script did not stall its neighbours. For scale, a plain loop got through roughly
half a million steps a second on a quiet region, or some 10,000 per frame.
Expect less on a busy one.

### The queue holds 64 events

Each script has room for 64 waiting events. The 65th is discarded, and nothing
tells you. Not the sender, not the receiver. Every kind of event counts,
including link messages you send yourself.

This is the cause of most "it works until the sim gets busy" bugs. A handler
that takes a long time is not only slow, it is the reason messages go missing.
Keep handlers short, and never assume that a message sent was a message
received.

### Small but useful

* `dataserver` replies come back in the order you *asked*, not in order of
  notecard line. Still, match on the query id rather than counting.
* `llGetLinkNumber()` in a single unlinked prim is 0, not 1.
* `llMessageLinked` to `LINK_SET` delivers to the sending script as well.
* `llGetTime` keeps moving during a long event. It is not frozen at the time
  the event began.

---

## 11. Scripts talking to scripts

### A prim is deaf to itself

A script cannot hear chat that came from its own prim. This includes chat from
a different script in the same prim. Two scripts sharing a prim cannot talk
over `llSay` and `llListen`, however private the channel.

The deafness is per prim, not per object. A child prim hears the root
perfectly well. Inside one prim, use link messages or Linkset Data.

### Linkset Data races, and how to stop it

LSL has no threads, so people assume there are no race conditions. There are.
Two scripts run in turn, and either can be paused between any two lines. Have
two scripts each read a counter from Linkset Data, add one and write it back,
a thousand times in total, and you do not get a thousand. In our run, 806 survived. The number will vary; the
loss will not go away.

There is a way out. `llLinksetDataWriteProtected` tests and sets in one step,
which is exactly what you need to build a lock. A spinlock on a protected key
gave the right answer in thirty runs out of thirty.

Other facts about the store:

* Writing a key with the value it already has returns `LINKSETDATA_NOUPDATE`
  and fires no `linkset_data` event. Do not use a rewrite as a signal.
* A protected key needs its password to read, write *and* delete.
* The event for a protected key arrives with an empty value.

### A script that removes an item tells nobody

Drop an item into a prim, or delete one by hand from the build window, and
every script there gets `changed(CHANGED_INVENTORY)`. Remove the same item
with `llRemoveInventory` and none of them do. We watched for it with a
third script in the prim, one that reported every `changed` it got, and
tried three removals:

* a script removing itself, twice;
* a script removing another script;
* a script removing a notecard.

The watcher heard nothing, and neither did the script doing the removing.
Adding items raised the event every time, so the watcher was listening.

If one script has to know that another has removed something, the remover
has to say so. A link message sent just before the removal does the job.
This matters most for a script that removes *itself* when its work is
done: an installer, say, or a one-shot setup script. The script waiting on
it will not find out from `changed`.

While you are tidying inventory from a script, one more surprise:
`llGiveInventory` into a prim that already has an item of that name does
not replace it. The prim keeps the old item and calls the new one
"NAME 1". Remove the old one first. `llRemoteLoadScriptPin`, by contrast,
does replace a script of the same name.

### HTTP tells the server who you are

Every `llHTTPRequest` carries `X-SecondLife-*` headers naming the object, its
owner's key and name, the region and the position. If your script calls a
third-party service, that service knows where the object is and whose it is.

On the receiving side, `llGetHTTPHeader` wants the header name in lower case
and is case-sensitive about it.

### Odds and ends

* `llGenerateKey` returns random bits in UUID shape. It is not a proper
  version 4 UUID, in case anything downstream checks.
* The hash functions (MD5, SHA1, SHA256, HMAC) match `openssl` exactly, so
  signing against an outside server works.
* `llRegionSayTo` addresses one prim, not a whole linkset.

---

## 12. Where the memory goes

A Mono script gets 64 KB, and sooner or later every serious script runs into
that wall. Knowing where the bytes go lets you spend them deliberately.

### What `llGetUsedMemory` is really telling you

```
used = (code, rounded up to a multiple of 512) + heap
```

Code is counted in 512-byte blocks. Heap is counted to the byte. This explains
the maddening experience of deleting forty lines and seeing the number not
move: you saved code, but not enough to cross a block boundary. Then you delete
one more line and gain 512 bytes.

It also means you cannot measure a small change by measuring once. Add a global
integer and the reading moves by exactly 8, because that is heap. Add a small
function and it moves by nothing, or by 512.

About `llSetMemoryLimit`: the story that you can lower it but never raise it
again is false. It moves freely anywhere between what you are using and 65536.

And the script memory reported for an avatar counts 64 KB for every script,
used or not. Twenty tiny scripts look worse than one big one.

### Names cost bytes. Some of them.

| Name of a... | Cost |
|---|---|
| global variable | 1 byte per character |
| function | 1 byte per character |
| local variable | nothing |
| parameter | once per distinct spelling in the whole script |
| state | once **per event handler** in that state |

So `integer gLongDescriptiveCounterName;` costs 26 bytes more than a global
called `c` before you have used it once. Locals are free, so name them as
generously as you like.

The parameter rule is odd and exploitable. If every function calls its first
parameter `a`, you pay for `a` once.

Library functions are charged per *distinct* function, about 20 bytes each. Ten
calls to `llOwnerSay` cost the same import as one, so a wrapper function to
"save memory" on a builtin saves nothing on that account.

### Globals cost more code than locals

Every use of a variable costs code, and how much depends on where the variable
lives. These are the sizes of a whole one-line statement that reads the
variable, or stores a constant in it:

| | Read | Write (`x = 5;`) |
|---|---:|---:|
| one of the first four locals | 14 | 8 |
| any later local | 15 | 9 |
| a global | 19 | 18 |

Do not add these figures up, since each includes the rest of its statement.
The differences are what carry over to real code: a global costs about 5 bytes
more than a local every time it is read, and about 10 more every time it is
written. All of it is code, so it disappears into the 512-byte rounding until
enough of it piles up.

Each function has four cheap slots, given to the first four locals declared
anywhere in it. Parameters never get them. So if a function uses one variable
constantly, declare it early.

Copying a global into a local saves those 5 bytes a read, but the copy is a
statement too, and it takes several reads to earn it back. Calls are a much
better bargain: `llGetOwner()` costs 52 bytes every time you write it, against
14 for a local that holds the answer, so caching wins on the second use.

### What a call costs

| | Bytes |
|---|---:|
| calling a builtin | 31 |
| calling your own function | 46 |
| each integer or string argument | about 5 |
| each float argument | 9 |
| each vector argument | 32 |
| ignoring the result | +7 |
| keeping the result | +21 |

Vectors are expensive everywhere. A vector literal costs about 28 bytes to
load, an integer about 1, whatever its size.

### Cheap tricks

* `for` carries about 87 bytes of overhead. A `while` with a manual increment
  is about 59.
* `x++` as a statement costs 28. `++x` costs 21.
* `x += 1` and `x = x + 1` compile to the same thing. And `x + 1` is the same
  size as `x + 1000000`: an integer constant costs the same whatever its
  value.
* A negative integer literal costs one byte more than a positive one. Writing
  `-1` as `4294967295` saves a byte. Whether you can live with yourself
  afterwards is your business.
* `integer x = 0;` is 4 bytes larger than `integer x;`. But `vector v;` is
  *larger* than `vector v = <0,0,0>;`, by 8 to 10 bytes, and a bare
  `rotation r;` is 12 larger than `= <0,0,0,1>`. Leave integers bare and spell
  the others out.
* Extra braces and parentheses are free.
* "Clever" arithmetic depends on where `x` lives. For one of the four cheap
  locals, `x + x` is 4 bytes smaller than `x * 2`. For a global it is a byte
  larger, because the second read costs more than the constant did. `x << 1`
  loses to `x * 2` everywhere.

### Lists grow in jumps

A list's storage is allocated at the next power of two, with a minimum of
four. A list of one integer costs the same as a list of four. Add a fifth and
the cost jumps. On top of the storage, each element has a box:

| Element | Bytes |
|---|---:|
| integer or float | 12 |
| vector | 20 |
| rotation | 24 |
| string or key | shared between equal values |

Twelve bytes to hold a four-byte integer is why big integer lists hurt so much,
and why packing several small values into one integer pays.

Strings in memory cost 14 bytes plus two per character. A string global that
you initialize is held twice: once in the code as the literal, and once on the
heap as the value.

---

## 13. A few loose ends

* **Recursion works** until it does not. Go too deep and the stack meets the
  heap, which kills the script. You cannot catch it.
* **`llSensor` returns up to 32 hits**, not the 16 you still see quoted. If
  you need more, run separate scans for different object types.
* **`llRezObject` reaches about 10 metres** from the rezzer.
* **Temp-on-rez objects last about a minute.**
* **`llFrand` cannot be seeded.** It is reseeded on reset, so you cannot replay
  a sequence.
* **Second Life time is US Pacific time, with daylight saving.** The gap
  between `llGetGMTclock` and `llGetWallclock` changes twice a year.
* **`llModPow` treats a negative base as a large unsigned number.** Keep the
  arguments positive.

---

## One last thought

The habit that would have saved the most time on all of this is a dull one:
when the behaviour matters, measure it. A surprising number of "everybody
knows" facts about LSL, from the sensor limit to the memory limit that could
not be raised, came apart the first time someone wrote ten lines to check. The
wiki is good, the folklore is mostly good, and a probe script on a fresh prim
beats both.
