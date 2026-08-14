#!/usr/bin/env python3
"""Generate the bench-kth-* round: the cost of the k-th migratable slot (C89).

Two carriers, ONE preamble (no user helpers -- there is nothing to cancel):

  A series: plain LOCALS by type at counts 1..6, plus mixed-type shapes.
  B series: built-in RETURN TEMPS, 1..6 distinct types, with same-type controls.

Every reading is an absolute llGetUsedMemory() of a script holding N uncalled
copies of f00..fNN, so a reading is C + N*L quantised UP to the 292 + 512k grid,
i.e. 512/N bytes per copy of resolution.

Each shape is emitted at THREE copy counts.  T(N) = C + N*L is exact (a copy is
a copy), so three readings of one shape are three intervals for the same (C, L)
at three different quantiser phases; the intersection is far tighter than any
one of them, and an inconsistent shape shows up as an infeasible system.

All RESULT tags are 4 characters, so the tag string contributes the same bytes
to every script in the round.
"""
import os

OUT = os.path.dirname(os.path.abspath(__file__))

# copy counts: near the 64 KB cap for the widest shape of each series, three
# adjacent values so the quantiser phase (L mod 512) differs between them.
NA = [90, 89, 88]
NB = [70, 69, 68]
VAR = "abc"

files = []


def write(tag, body, n):
    assert len(tag) == 4, tag
    lines = ["f%02d() { %s }" % (i, body) for i in range(n)]
    lines += [
        "default {",
        "    state_entry() {",
        '        llOwnerSay("\\nRESULT: kth_%s " + (string)llGetUsedMemory());' % tag,
        '        llOwnerSay("DONE");',
        "    }",
        "}",
    ]
    path = os.path.join(OUT, "bench-kth-%s.lsl" % tag)
    with open(path, "w") as f:
        f.write("\n".join(lines) + "\n")
    files.append(os.path.basename(path))


def shape(tag3, body, counts):
    for v, n in zip(VAR, counts):
        write(tag3 + v, body, n)


def loc(types):
    return " ".join("%s a%d;" % (t, i) for i, t in enumerate(types)) + " llDie();"


# ---- baseline: no copies at all (pins C) -----------------------------------
write("z000", "", 0)

# ---- A series: plain locals ------------------------------------------------
shape("zvd", "llDie();", NA)                       # zero locals, same body shape

for code, typ in [("i", "integer"), ("f", "float"), ("s", "string"), ("k", "key")]:
    for k in range(1, 7):
        shape("a%s%d" % (code, k), loc([typ] * k), NA)

# vector and rotation: bigger slots, so fewer counts fit under the cap
for code, typ, top in [("v", "vector", 3), ("r", "rotation", 2)]:
    for k in range(1, top + 1):
        shape("a%s%d" % (code, k), loc([typ] * k), NA)

# mixed types: does the k-th slot's price depend on POSITION or on TYPE?
shape("am2", loc(["integer", "key"]), NA)
shape("am3", loc(["integer", "key", "string"]), NA)
shape("am4", loc(["integer", "key", "string", "float"]), NA)
shape("an2", loc(["key", "integer"]), NA)
shape("an3", loc(["string", "key", "integer"]), NA)

# ---- B series: built-in return temps ---------------------------------------
CALLS = [
    ("i", "llGetFreeMemory();"),
    ("k", "llGetOwner();"),
    ("s", "llGetObjectName();"),
    ("f", "llGetTime();"),
    ("v", "llGetPos();"),
    ("r", "llGetRot();"),
]

shape("yvd", "llDie();", NB)                        # void reference at NB

for k in range(1, 7):                               # k distinct types, k calls
    shape("yb%d" % k, " ".join(c for _, c in CALLS[:k]), NB)

for k in range(2, 7):                               # k calls, ONE type
    shape("yc%d" % k, " ".join(["llGetFreeMemory();"] * k), NB)

for code, call in CALLS:                            # per-type 1 and 2 calls
    shape("yp%s" % code, call, NB)                  # (ypi duplicates yb1: a control)
    shape("yq%s" % code, call + " " + call, NB)

for f in files:
    print(f)
print("%d scripts" % len(files))
