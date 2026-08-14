#!/usr/bin/env python3
"""C90: where does the ~16-byte under-charge on the "consumed built-in return"
family come from, and what is the family's real boundary?

RIG.  C87/C88/C89's: a script holding N=100 uncalled copies of `fNN() { body }`
plus a fixed preamble of helper functions, baselined against THE SAME SCRIPT
WITH THE COPIES REMOVED, so the preamble's own cost cancels instead of being
spread over N.  llGetUsedMemory reports on a 512-byte grid, so a per-copy figure
carries 512/100 = 5.12 bytes of resolution.

WHY ABSOLUTES AND NOT THE VERNIER, HERE.  Phase 1 is a BOUNDARY hunt over ~30
shapes: which shapes are 10-18 low and which are not.  At 5.12 that separates a
16 from a 0 but not a 4 from an 8, which is all phase 1 needs.  The deltas that
phase 1 shows the model getting wrong go to kthv.py's vernier afterwards.

    c90.py            re-derive from sl_bench/c90-readings.txt
    c90.py run        measure any shape not yet in the log
"""
import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

HERE = os.path.dirname(os.path.abspath(__file__))
LOG = os.path.join(HERE, "c90-readings.txt")
AUTOMATE = "/Users/claude/bin/automate"
WORKERS = 9
N = 100

# The preamble is IDENTICAL in every script of the round, baseline included, so
# it cancels exactly.  g_0/g_1 are the 2026-08-06 spill round's helpers and
# u_int/u_void are C87's; both sets are declared everywhere so that no shape's
# script differs from another's except in the copied body.
PRE = """g_0(integer a) { llSetText((string)a, <1,1,1>, 1.0); }
g_1(integer a, integer b) { llSetText((string)a + (string)b, <1,1,1>, 1.0); }
integer u_int(integer p) { return p + 1; }
u_void(integer p) { llSetText((string)p, <1,1,1>, 1.0); }
"""

SAY = "llOwnerSay((string)llGetOwner());"

# qid -> (body, what it is for).  b0 is the baseline: no copies at all.
SHAPES = [
    ("b0", None, "baseline: the preamble and driver alone"),

    # --- ties to the earlier clean-rig rounds -----------------------------
    ("v1", "llDie();", "C87 ret_bv, expect 332.8"),
    ("bi", "llGetFreeMemory();", "C87 ret_bi, expect 384.0"),
    ("n1", SAY, "C89 c4(0), expect 418.5"),
    ("kl", "key k; llDie();", "one key local, expect 332.8+54"),
    ("uv", "u_void(1);", "C87 ret_uv, expect 353.3"),

    # --- the six C90 was filed on -----------------------------------------
    ("ac", "key k; " + SAY, "argCall, 2026-08-06: 455.7"),
    ("av", "key k; k = llGetOwner(); llOwnerSay((string)k);", "argVar, 455.7"),
    ("f1", "key k = llGetOwner(); llOwnerSay((string)k);", "flat1, 445.4"),
    ("f3", "key k = llGetOwner(); llOwnerSay((string)k);llOwnerSay((string)k);llOwnerSay((string)k);",
     "flat3, 517.1"),
    ("u0f", "integer x; x = llGetFreeMemory(); g_0(x);", "uArg0Flat, 471.0"),
    ("u1f", "integer x; x = llGetFreeMemory(); g_1(0, x);", "uArg1Flat, 471.0"),

    # --- their partners, same round, same suspicion ------------------------
    ("u0c", "g_0(llGetFreeMemory());", "uArg0Call, 465.9"),
    ("u1c", "g_1(0, llGetFreeMemory());", "uArg1Call, 522.2"),
    ("up", "g_0(0);", "uPlain, 368.6 -- same shape as uv, which read 353.3"),
    ("a2c", "llSay(0, llGetObjectName());", "arg2Call, 445.4"),
    ("a2f", "string s; s = llGetObjectName(); llSay(0, s);", "arg2Flat, 450.6"),

    # --- the boundary: what does a local that RECEIVES a value cost? -------
    ("r1i", "integer x = llGetFreeMemory(); llOwnerSay((string)x);", "flat1 in integer"),
    ("r1s", "string s = llGetObjectName(); llOwnerSay(s);", "flat1 in string, no cast"),
    ("r1l", "integer x = 7; llOwnerSay((string)x);", "receives a LITERAL, not a call"),
    ("r1u", "integer x = u_int(1); llOwnerSay((string)x);", "receives a USER call's return"),
    ("r1n", "key k = llGetOwner(); llDie();", "receives a built-in return, never used"),
    ("r1d", "key k; llOwnerSay((string)k);", "declared and used, receives nothing"),
    ("r2u", "key k = llGetOwner(); llOwnerSay((string)k);llOwnerSay((string)k);", "flat2"),
    ("a1i", "integer x; x = llGetFreeMemory(); llOwnerSay((string)x);", "assigned then used"),
    ("a1l", "integer x; x = 7; llOwnerSay((string)x);", "assigned a LITERAL then used"),

    # --- how much does READING a local as a call argument cost? -----------
    # (r1d/u3 differ by two `llOwnerSay((string)x);`, v1/v3 by two `llDie();`,
    # so the pair prices the argument with the call site cancelled.)
    ("u1", "integer x; llOwnerSay((string)x);", "one local read as an argument"),
    ("u3", "integer x; llOwnerSay((string)x);llOwnerSay((string)x);llOwnerSay((string)x);",
     "three of them"),
    ("d1", "integer x; llDie();", "the same frame, no argument"),
    ("d3", "integer x; llDie();llDie();llDie();", "three bare void calls"),
]

BODIES = {q: b for q, b, _ in SHAPES}
WHY = {q: w for q, _, w in SHAPES}


def emit(qid, into):
    body = BODIES[qid]
    lines = []
    lines.append(PRE.rstrip("\n"))
    if body is not None:
        for i in range(N):
            lines.append("f%02d() { %s }" % (i, body))
    lines += ["default {", "    state_entry() {",
              '        llOwnerSay("\\nRESULT: c90_%s " + (string)llGetUsedMemory());' % qid,
              '        llOwnerSay("DONE");', "    }", "}"]
    p = os.path.join(into, "bench-c90-%s.lsl" % qid)
    open(p, "w").write("\n".join(lines) + "\n")
    return p


def load():
    r, who = {}, {}
    if not os.path.exists(LOG):
        return r, who
    for line in open(LOG):
        f = line.split()
        if len(f) == 3 and f[0] in BODIES:
            r[f[0]], who[f[0]] = int(f[1]), f[2]
    return r, who


def save(r, who):
    out = ["# C90 round: 100 uncalled copies of f00, shared preamble, b0 = the\n",
           "# same script with the copies removed.  qid reading avatar\n"]
    for q, _, _ in SHAPES:
        if q in r:
            out.append("%s %d %s\n" % (q, r[q], who.get(q, "?")))
    open(LOG, "w").write("".join(out))


def run_one(q):
    tmp = "/tmp/c90"
    os.makedirs(tmp, exist_ok=True)
    p = emit(q, tmp)
    for _ in range(4):
        res = subprocess.run([AUTOMATE, "--timeout", "4m", p],
                             capture_output=True, text=True)
        v = re.search(r"RESULT: c90_%s (\d+)" % q, res.stdout)
        a = re.search(r"running as (\w+)", res.stderr)
        if v:
            return q, int(v.group(1)), a.group(1) if a else "?"
    return q, None, "FAIL"


def measure():
    r, who = load()
    todo = [q for q, _, _ in SHAPES if q not in r]
    if not todo:
        print("nothing to do", file=sys.stderr)
        return
    print("... %d runs" % len(todo), file=sys.stderr)
    with ThreadPoolExecutor(WORKERS) as ex:
        for q, v, a in ex.map(run_one, todo):
            if v is None:
                print("FAILED %s" % q, file=sys.stderr)
            else:
                r[q], who[q] = v, a
                print("  %-4s %7d  %s" % (q, v, a), file=sys.stderr)
    save(r, who)


def report():
    r, who = load()
    if "b0" not in r:
        print("no baseline yet")
        return
    b0 = r["b0"]
    print("baseline b0 = %d\n" % b0)
    print("%-5s %8s %9s   %s" % ("q", "raw", "per copy", "what"))
    for q, body, w in SHAPES:
        if q not in r or body is None:
            continue
        print("%-5s %8d %9.2f   %s" % (q, r[q], (r[q] - b0) / float(N), w))
    seen = {}
    for v in who.values():
        seen[v] = seen.get(v, 0) + 1
    print("\nreadings by avatar: %s" % seen)


if __name__ == "__main__":
    if len(sys.argv) > 1 and sys.argv[1] == "run":
        measure()
    report()
