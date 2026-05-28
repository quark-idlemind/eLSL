# LSL Benchmark Raw Results

## Pair-wise Results

Bytes per statement: (test script memory - baseline script memory) / 512.
All values are integers (fractional parts are zero in every case).

| Name                             | Statement                          | Bytes | Comment                                         |
|----------------------------------|------------------------------------|------:|-------------------------------------------------|
| arith2-global-add                | `g_result = x + x;`                |    26 | g_result and x are global                       |
| arith2-global-add3               | `g_result = x + x + x;`            |    33 | g_result and x are global                       |
| arith2-global-mul                | `g_result = x * 2;`                |    25 | g_result and x are global                       |
| arith2-local1-add                | `g_result = x + x;`                |    16 | g_result global, x is local 1-4                 |
| arith2-local1-add3               | `g_result = x + x + x;`            |    18 | g_result global, x is local 1-4                 |
| arith2-local1-mul                | `g_result = x * 2;`                |    20 | g_result global, x is local 1-4                 |
| arith2-local5-add                | `g_result = x + x;`                |    18 | g_result global, x is local 5+                  |
| arith2-local5-add3               | `g_result = x + x + x;`            |    21 | g_result global, x is local 5+                  |
| arith2-local5-mul                | `g_result = x * 2;`                |    21 | g_result global, x is local 5+                  |
| bench-cache-global-use           | `sink = g_own;`                    |    19 | g_own is global key pre-loaded from llGetOwner() |
| bench-cache-inline-use           | `sink = llGetOwner();`             |    53 | inline call every use                           |
| bench-cache-local-use            | `sink = own;`                      |    14 | own is local key pre-loaded from llGetOwner()   |
| bench-call-builtin-int-discarded | `llGetUnixTime();`                 |    38 | builtin returning int, result discarded         |
| bench-call-builtin-key-discarded | `llGetOwner();`                    |    38 | builtin returning key, result discarded         |
| bench-call-builtin-void-0arg     | `llResetTime();`                   |    30 | void builtin, no args                           |
| bench-call-builtin-void-1str     | `llOwnerSay("");`                  |    35 | void builtin, 1 string arg                      |
| bench-call-builtin-void-3arg     | `llSetText("", <1,2,3>, 1.0);`     |    76 | void builtin, string + vector + float args      |
| bench-call-user-int-discarded    | `userfn_r();`                      |    58 | user fn returning int, result discarded         |
| bench-call-user-void-0arg        | `userfn();`                        |    46 | user void fn, no args                           |
| bench-call-user-void-1int        | `userfn_i(1);`                     |    51 | user void fn, 1 int arg                         |
| bench-call-user-void-1vec        | `userfn_v(<1.0, 2.0, 3.0>);`      |    78 | user void fn, 1 vector arg                      |
| bench-call-user-void-2int        | `userfn_ii(1, 2);`                 |    56 | user void fn, 2 int args                        |
| bench-float-abs                  | `g = llFabs(g);`                   |    58 | float global, result captured to global         |
| bench-float-add                  | `g = g + 1.0;`                     |    29 | float global add                                |
| bench-float-div                  | `g = g / 2.0;`                     |    33 | float global divide                             |
| bench-float-eq-zero              | `i = (g == 0.0);`                  |    30 | float compare, result to int global             |
| bench-float-from-int             | `g = (float)i;`                    |    20 | int-to-float cast                               |
| bench-float-mul                  | `g = g * 2.0;`                     |    29 | float global multiply                           |
| bench-float-read                 | `sink = g;`                        |    19 | float global read                               |
| bench-float-sub                  | `g = g - 1.0;`                     |    33 | float global subtract                           |
| bench-float-to-int               | `i = (integer)g;`                  |    24 | float-to-int truncation cast                    |
| bench-float-write-lit            | `g = 1.0;`                         |    22 | float literal write to global                   |
| bench-fold-add-sub-id            | `g = g + 1 - 1;`                   |    35 | additive identity chain, not folded             |
| bench-fold-cast-int              | `g = (integer)g;`                  |    19 | same-type cast; compiler already no-ops this    |
| bench-fold-const-add             | `g = 1 + 1;`                       |    24 | constant add; compiler does not fold            |
| bench-fold-const-mixed           | `g = 1 + 2 * 3;`                   |    30 | mixed-op constant; compiler does not fold       |
| bench-fold-const-mul             | `g = 2 * 3;`                       |    24 | constant multiply; compiler does not fold       |
| bench-fold-if-false              | `if (0) g = 0;`                    |    28 | dead branch; compiler does not eliminate        |
| bench-fold-if-true               | `if (1) g = 0;`                    |    28 | always-true branch; compiler does not optimize  |
| bench-fold-neg-neg               | `g = -(-1);`                       |    20 | double negate of literal                        |
| bench-fold-not-not               | `g = !!g;`                         |    25 | double logical not                              |
| bench-fold-self-assign           | `g = g;`                           |    19 | self-assign; compiler does not eliminate        |
| bench-fold-str-concat            | `s = "a" + "b";`                   |    28 | string literal concat; compiler does not fold   |
| bench-gap-bit-not                | `g = ~g;`                          |    20 | bitwise NOT                                     |
| bench-gap-huge-const             | `g = g + 1000000;`                 |    25 | large constant; same cost as g + 1              |
| bench-gap-if-double-not          | `if (!!g) g = 0;`                  |    35 | double-not in condition                         |
| bench-gap-int-cast-round         | `g = (integer)((string)g);`        |    29 | int-to-string-to-int round-trip cast            |
| bench-gap-large-const            | `g = g + 1000;`                    |    25 | medium constant; same cost as g + 1             |
| bench-gap-modulo                 | `g = g % 2;`                       |    29 | modulo by constant                              |
| bench-gap-self-and               | `g = g & g;`                       |    26 | bitwise AND with self                           |
| bench-gap-self-or                | `g = g \| g;`                      |    26 | bitwise OR with self                            |
| bench-gap-self-sub               | `g = g - g;`                       |    30 | subtract self                                   |
| bench-gap-string-noop            | `s = (string)s;`                   |    19 | same-type cast for string; compiler no-ops this |
| bench-gap-sub-compound           | `g -= 1;`                          |    29 | compound subtract; same as g = g - 1           |
| bench-int-read-global            | `sink = g;`                        |    19 | integer global read                             |
| bench-int-read-local1            | `sink = L;`                        |    14 | integer local read, position 1 (fast slot)      |
| bench-int-read-local4            | `sink = L;`                        |    14 | integer local read, position 4 (fast slot)      |
| bench-int-read-local5            | `sink = L;`                        |    15 | integer local read, position 5 (heap slot)      |
| bench-int-read-local10           | `sink = L;`                        |    15 | integer local read, position 10 (heap slot)     |
| bench-int-write-global           | `g = 1;`                           |    18 | integer literal write to global                 |
| bench-int-write-local1           | `L = 1;`                           |     8 | integer literal write to local, position 1      |
| bench-int-write-local4           | `L = 1;`                           |     8 | integer literal write to local, position 4      |
| bench-int-write-local5           | `L = 1;`                           |     9 | integer literal write to local, position 5      |
| bench-int-write-local10          | `L = 1;`                           |     9 | integer literal write to local, position 10     |
| bench-lsd-available              | `g = llLinksetDataAvailable();`    |    52 | no args, integer return captured to global      |
| bench-lsd-delete-captured        | `g = llLinksetDataDelete("k");`    |    57 | 1 string arg, integer return captured           |
| bench-lsd-delete-discarded       | `llLinksetDataDelete("k");`        |    43 | 1 string arg, return discarded                  |
| bench-lsd-read                   | `s = llLinksetDataRead("k");`      |    57 | 1 string arg, string return captured            |
| bench-lsd-reset                  | `llLinksetDataReset();`            |    30 | no args, void                                   |
| bench-lsd-write-captured         | `g = llLinksetDataWrite("k","v");` |    62 | 2 string args, integer return captured          |
| bench-lsd-write-discarded        | `llLinksetDataWrite("k", "v");`    |    48 | 2 string args, return discarded                 |
| bench-str-cast-int               | `s = (string)g;`                   |    24 | integer to string cast                          |
| bench-str-concat-lit             | `s = "a" + "b";`                   |    28 | string literal concatenation (runtime, unfoldable) |
| bench-str-concat-var             | `s = s + "x";`                     |    29 | string variable concatenation                   |
| bench-str-len                    | `g = llStringLength(s);`           |    58 | string length builtin, 1 string arg             |
| bench-str-list-append            | `lst = lst + [1];`                 |    44 | list append one element                         |
| bench-str-list-elem-int          | `g = llList2Integer(lst, 0);`      |    64 | list element as integer, 2 args                 |
| bench-str-list-elem-str          | `s = llList2String(lst, 0);`       |    64 | list element as string, 2 args                  |
| bench-str-list-len               | `g = llGetListLength(lst);`        |    58 | list length builtin, 1 list arg                 |
| bench-str-list-lit               | `lst = [1];`                       |    33 | single-element list literal assign              |
| bench-str-substr                 | `s = llGetSubString(s, 0, 1);`     |    68 | substring builtin, 3 args                       |
| bench-vec-read-global            | `sink = g;`                        |    19 | vector global read                              |
| bench-vec-read-local1            | `sink = L;`                        |    14 | vector local read, position 1 (fast slot)       |
| bench-vec-read-local4            | `sink = L;`                        |    14 | vector local read, position 4 (fast slot)       |
| bench-vec-read-local5            | `sink = L;`                        |    15 | vector local read, position 5 (heap slot)       |
| bench-vec-read-local10           | `sink = L;`                        |    15 | vector local read, position 10 (heap slot)      |
| bench-vec-write-global           | `g = <1.0, 2.0, 3.0>;`            |    45 | vector literal write to global                  |
| bench-vec-write-local1           | `L = <1.0, 2.0, 3.0>;`            |    35 | vector literal write to local, position 1       |
| bench-vec-write-local4           | `L = <1.0, 2.0, 3.0>;`            |    35 | vector literal write to local, position 4       |
| bench-vec-write-local5           | `L = <1.0, 2.0, 3.0>;`            |    36 | vector literal write to local, position 5       |
| bench-vec-write-local10          | `L = <1.0, 2.0, 3.0>;`            |    36 | vector literal write to local, position 10      |
| bench-par-ref4                   | `g_result = x;`                   |    14 | sub-scope local, slot 4 (3 outer locals); fast  |
| bench-par-ref5                   | `g_result = x;`                   |    15 | sub-scope local, slot 5 (4 outer locals); slow  |
| bench-par-sub2                   | `g_result = y;`                   |    15 | 2nd parallel sub-scope local (slot 5); no reuse |
| bench-par-sub3                   | `g_result = z;`                   |    15 | 3rd parallel sub-scope local (slot 5); no reuse |

---

## Declaration Cost (bench-decl)

Absolute `llGetUsedMemory()` values. Delta relative to `bench-decl-N0` (3876 bytes).

| Name                        | Bytes | Delta | Comment                |
|-----------------------------|------:|------:|------------------------|
| bench-decl-N0               |  3876 |     0 | Empty script baseline  |
| bench-decl-int-local-N1     |  3876 |     0 | 1 local integer        |
| bench-decl-int-local-N4     |  3876 |     0 | 4 local integers       |
| bench-decl-int-local-N5     |  3876 |     0 | 5 local integers       |
| bench-decl-int-local-N10    |  3876 |     0 | 10 local integers      |
| bench-decl-int-local-N100   |  3876 |     0 | 100 local integers     |
| bench-decl-vec-local-N1     |  3876 |     0 | 1 local vector         |
| bench-decl-vec-local-N4     |  3876 |     0 | 4 local vectors        |
| bench-decl-vec-local-N5     |  3876 |     0 | 5 local vectors        |
| bench-decl-int-global-N1    |  3884 |     8 | 1 global integer       |
| bench-decl-vec-global-N1    |  3892 |    16 | 1 global vector        |
| bench-decl-int-global-N100  |  5812 |  1936 | 100 global integers    |
| bench-decl-vec-local-N100   |  7460 |  3584 | 100 local vectors      |
| bench-decl-vec-global-N100  |  9684 |  5808 | 100 global vectors     |

---

## Control Flow (bench-flow)

Absolute `llGetUsedMemory()` of test scripts (512 copies of each construct in an
unreferenced `probe()` function; body of each construct is `g = 0;`).
Delta relative to `bench-flow-return` (4388 bytes).

| Name                | Bytes | Delta | Delta/512 | Comment                                        |
|---------------------|------:|------:|----------:|------------------------------------------------|
| bench-flow-return   |  4388 |     0 |         0 | `return;`                                      |
| bench-flow-jump     |  6436 |  2048 |         4 | `jump l;`                                      |
| bench-flow-if-then  | 18732 | 14344 |        28 | `if (g) { g = 0; }`                            |
| bench-flow-if-else  | 30508 | 26120 |        51 | `if (g) { g = 0; } else { g = 0; }`           |
| bench-flow-while    | 34092 | 29704 |        58 | `while (g) { g = 0; }`                         |
| bench-flow-do-while | 35116 | 30728 |        60 | `do { g = 0; } while (g);`                     |
| bench-flow-for      | 57644 | 53256 |       104 | `for (integer i=0; i<g; ++i) { g = 0; }`      |

---

## Operators (bench-op)

Absolute `llGetUsedMemory()` of test scripts (512 copies of each statement in an
unreferenced `probe()` function; `integer g;` is a global).
Delta relative to `bench-op-negate` (14124 bytes), the cheapest operation.
Per-statement cost = (Bytes - 3884) / 512, where 3884 = infrastructure + global `g`.

| Name                    | Bytes | Delta | Delta/512 | Comment                        |
|-------------------------|------:|------:|----------:|--------------------------------|
| bench-op-negate         | 14124 |     0 |         0 | `g = -g;`                      |
| bench-op-add-preinc     | 14636 |   512 |         1 | `++g;`                         |
| bench-op-not            | 15148 |  1024 |         2 | `g = !g;`                      |
| bench-op-add-compound   | 16684 |  2560 |         5 | `g += 1;`                      |
| bench-op-add-explicit   | 16684 |  2560 |         5 | `g = g + 1;`                   |
| bench-op-add-zero       | 16684 |  2560 |         5 | `g = g + 0;`                   |
| bench-op-and-zero       | 16684 |  2560 |         5 | `g = g & 0;`                   |
| bench-op-mul-by-0       | 16684 |  2560 |         5 | `g = g * 0;`                   |
| bench-op-mul-by-1       | 16684 |  2560 |         5 | `g = g * 1;`                   |
| bench-op-mul-by-2       | 16684 |  2560 |         5 | `g = g * 2;`                   |
| bench-op-or-zero        | 16684 |  2560 |         5 | `g = g \| 0;`                  |
| bench-op-add-neg        | 17196 |  3072 |         6 | `g = g + -1;`                  |
| bench-op-add-self       | 17196 |  3072 |         6 | `g = g + g;`                   |
| bench-op-eq-zero        | 17196 |  3072 |         6 | `g = (g == 0);`                |
| bench-op-add-postinc    | 18220 |  4096 |         8 | `g++;`                         |
| bench-op-div-by-2       | 18732 |  4608 |         9 | `g = g / 2;`                   |
| bench-op-shl-one        | 18732 |  4608 |         9 | `g = g << 1;`                  |
| bench-op-shl-zero       | 18732 |  4608 |         9 | `g = g << 0;`                  |
| bench-op-shr-one        | 18732 |  4608 |         9 | `g = g >> 1;`                  |
| bench-op-sub            | 18732 |  4608 |         9 | `g = g - 1;`                   |
| bench-op-if-not         | 20268 |  6144 |        12 | `if (!g) g = 0;`               |
| bench-op-and-bool       | 21292 |  7168 |        14 | `g = g && 1;`                  |
| bench-op-if-eq-zero     | 22316 |  8192 |        16 | `if (g == 0) g = 0;`           |
| bench-op-if-truthy-neq  | 23852 |  9728 |        19 | `if (g != 0) g = 0;`           |

---

## Cross-Event Scope (bench-scope)

Absolute `llGetUsedMemory()` of complete scripts with N non-state_entry event handlers,
each calling llGetOwner() either inline or reading from a cached global.
Delta relative to `bench-scope-base` (3364 bytes).

| Name                 | Bytes | Delta | Comment                                               |
|----------------------|------:|------:|-------------------------------------------------------|
| bench-scope-base     |  3364 |     0 | No extra handlers; baseline                           |
| bench-scope-inline-1 |  4388 |  1024 | 1 extra handler; llGetOwner() called inline each use  |
| bench-scope-global-1 |  4396 |  1032 | 1 extra handler; llGetOwner() cached in global        |
| bench-scope-inline-2 |  4900 |  1536 | 2 extra handlers; inline                             |
| bench-scope-global-2 |  4908 |  1544 | 2 extra handlers; global cache                        |
| bench-scope-inline-4 |  5924 |  2560 | 4 extra handlers; inline                             |
| bench-scope-global-4 |  5932 |  2568 | 4 extra handlers; global cache                        |

---

## Loop Unrolling (bench-unroll)

Absolute `llGetUsedMemory()` of scripts with N copies of `g = 0;` (18 bytes each)
placed flat in `probe()`, compared to a for-loop equivalent.
Delta relative to `bench-unroll-base` (3884 bytes). All zero: chunk slack absorbs
up to ~144 bytes of added code without crossing a 512-byte boundary.

| Name                | Bytes | Delta | Comment                                     |
|---------------------|------:|------:|---------------------------------------------|
| bench-unroll-base   |  3884 |     0 | Empty probe                                 |
| bench-unroll-flat-N1|  3884 |     0 | 1 copy of `g = 0;`                          |
| bench-unroll-flat-N2|  3884 |     0 | 2 copies                                    |
| bench-unroll-flat-N3|  3884 |     0 | 3 copies                                    |
| bench-unroll-flat-N4|  3884 |     0 | 4 copies                                    |
| bench-unroll-flat-N5|  3884 |     0 | 5 copies                                    |
| bench-unroll-flat-N6|  3884 |     0 | 6 copies                                    |
| bench-unroll-flat-N8|  3884 |     0 | 8 copies (+144 bytes of code, still no jump)|
| bench-unroll-loop   |  3884 |     0 | `for (integer i=0; i<N; ++i) g = 0;` loop  |

---

## Function Frame Pre-Allocation (bench-frame)

Absolute `llGetUsedMemory()` reported from *inside* a running function after an
`if (1) { scope1 } else { scope2 }` block. Only scope1 executes. All variables in
both scopes are declared and assigned. Delta relative to `bench-frame-base` (3876).

| Name                | Bytes | Delta  | Comment                                              |
|---------------------|------:|-------:|------------------------------------------------------|
| bench-frame-base    |  3876 |      0 | Empty branches; anchor                               |
| bench-frame-0001    |  3876 |      0 | 1 local in each scope; fits in chunk slack           |
| bench-frame-0129    | 11044 |  +7168 | 1 in scope1, 129 in scope2 (never-executed else)     |

## Round 17: Parameter Fast-Slot Interaction (bench-param-slot)

| Name              | Bytes | Comment                                                        |
|-------------------|------:|----------------------------------------------------------------|
| bench-param-slot  |    14 | read of 3rd local in func w/ 2 params; fast slot (not slow)   |

---

## Round 18: Function Definition Cost Model (autobench + lslcomp)

Per-function `llGetUsedMemory()` via autobench (function name `f_000`, 5 chars).

| Probe                         | Bytes |
|-------------------------------|------:|
| `f(){}`                       |    37 |
| `f(){integer x; x=2;}`        |    45 |
| `f(){llDie();}`               |   336 |
| `f(){integer x; ...llDie();}` |   384 |
| `f(){float x; ...llDie();}`   |   400 |
| `f(){string x; ...llDie();}`  |   392 |
| `f(){list x; ...llDie();}`    |   392 |
| `f(){vector x; ...llDie();}`  |   448 |

No-call, N int params (empty body), exact:

| N params | 0  | 1  | 2  | 3  | 4  | 5  | 6  | 8  |
|----------|---:|---:|---:|---:|---:|---:|---:|---:|
| Bytes    | 37 | 43 | 49 | 55 | 61 | 67 | 73 | 85 |

With a call, N int params:

| N params | 0   | 1   | 2   | 3   | 4   | 5   | 6   |
|----------|----:|----:|----:|----:|----:|----:|----:|
| Bytes    | 336 | 384 | 416 | 464 | 512 | 544 | 592 |

Param vs local access cost by position (lslcomp CIL CodeSize):

| Probe                | CodeSize |
|----------------------|---------:|
| read param 1 (of 6)  |        8 |
| read param 2..6      |        8 |
| read local 1 (of 5)  |       20 |
| read local 5 (of 5)  |       21 |
