#!/usr/bin/env python3
"""C89: what the k-th migratable slot of a method costs, measured by a VERNIER.

WHY NOT A STRAIGHT READING.  llGetUsedMemory reports on a 292 + 512k grid, so a
script of N uncalled copies of f00 resolves 512/N -- 5.1 bytes at 100 copies.
The effect in dispute here is 16, and the increments it produces (a second slot
at 25 against a third at 53) sit three quantisation units apart, which is not
enough to tell one law about the frame from another.

THE INSTRUMENT.  A script holding N copies of f00 uses exactly C + N*L.  Hold N
FIXED and replace m of the copies of shape A with copies of shape B:

    reading(m) = grid_ceil( C + N*L(A) + m*d ),   d = L(B) - L(A)

is a monotone staircase in m whose STEP SPACING is 512/d, and that spacing
measures d without depending on C, on N, on what A costs, or on where the chunk
boundaries fall.  With m_2 the second step, m_last the last, and J the total
number of grid crossings over [0, N],

    512*(J-2) / (m_last - m_2 + 1)  <  d  <  512*(J-2) / (m_last - m_2 - 1)

which over a ~100-copy span is a bound under a byte wide -- narrow enough that
all but four of the round's figures admit exactly ONE integer, and a per-copy
cost is a whole number of bytes.

ANCHOR ON THE SECOND STEP, NOT THE FIRST.  Where B calls a built-in that A does
not, the first copy of B also pays a ONE-TIME script-level cost for that callee,
so V(m) is affine only for m >= 1 and the crossing that straddles m=0 -> m=1 is
off the line.  This is not hypothetical: anchored on the first step, the k=2
return temp read 23.0-23.5 at 100 copies against 21.9-22.3 at 125 -- two rigs in
flat contradiction.  Re-anchored on the second, both read 22.  The locals
quantities, whose A and B call the same built-in, reproduced either way.

USAGE
    kthv.py                 re-derive every figure from sl_bench/kth-readings.txt
    kthv.py run ROUND       re-measure a round in world (needs ~/bin/automate)

ROUNDs are r1 (integer and key locals 1..6, return temps 2..6), r2 (locals 7..10,
string and float, mixed types, parameters, and locals mixed with temps) and r4
(how many slots a CONSUMED return value occupies).  Running a round rewrites its
section of kth-readings.txt; reading needs nothing but the file.
"""
import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

HERE = os.path.dirname(os.path.abspath(__file__))
LOG = os.path.join(HERE, "kth-readings.txt")
AUTOMATE = "/Users/claude/bin/automate"
WORKERS = 9              # 3 avatars x 3 groups of 4 worn objects

CALLS = ["llGetFreeMemory();", "llGetOwner();", "llGetObjectName();",
         "llGetTime();", "llGetPos();", "llGetRot();",
         "llGetPhysicsMaterial();"]
SAY = "llOwnerSay((string)llGetOwner());"
I, K = "integer", "key"


def loc(types):
    """k declarations of the given types, in a method that makes a void call."""
    return " ".join("%s a%d;" % (t, i) for i, t in enumerate(types)) + " llDie();"


ROUNDS = {}              # round -> (tag prefix, {qid: (bodyA, bodyB, N, sig)})


def define(rnd, tag, qs):
    ROUNDS[rnd] = (tag, qs)


# --- r1: the k-th slot at k = 1..6, on two local types and on return temps ---
_r1 = {}
for k, n in zip(range(1, 7), [140, 135, 120, 110, 105, 100]):
    _r1["i%d" % k] = (loc([I] * (k - 1)), loc([I] * k), n, "")
for k, n in zip(range(1, 7), [140, 130, 115, 105, 95, 90]):
    _r1["k%d" % k] = (loc([K] * (k - 1)), loc([K] * k), n, "")
# Both sides make the same NUMBER of calls; b just makes one of them to a
# built-in whose return type the frame holds no temp of yet.  So the difference
# is a temp with the per-call cost held out.
for k, n in zip(range(2, 7), [125, 105, 92, 82, 74]):
    _r1["t%d" % k] = (" ".join(CALLS[:k - 1] + [CALLS[0]]), " ".join(CALLS[:k]), n, "")
# The FIRST temp, which has no "same call count" pair: e2 = 2*(value call - void
# call) + t1 and e3 = 3*(...) + t1, so t1 = 3*e2 - 2*e3.
_r1["e2"] = ("llDie(); llDie();", "llGetFreeMemory(); llGetFreeMemory();", 130, "")
_r1["e3"] = ("llDie(); llDie(); llDie();",
             "llGetFreeMemory(); llGetFreeMemory(); llGetFreeMemory();", 120, "")
define("r1", "kv", _r1)

# --- r2: past k=6, other types, other carriers, and the repeats --------------
_r2 = {}
for k, n, tag in zip(range(7, 11), [88, 82, 78, 74], ["i7", "i8", "i9", "iA"]):
    _r2[tag] = (loc([I] * (k - 1)), loc([I] * k), n, "")
for k, n in zip(range(7, 9), [80, 74]):
    _r2["k%d" % k] = (loc([K] * (k - 1)), loc([K] * k), n, "")
for code, typ, ns in [("s", "string", [140, 130, 118]), ("f", "float", [138, 128, 116])]:
    for k in range(1, 4):
        _r2["%s%d" % (code, k)] = (loc([typ] * (k - 1)), loc([typ] * k), ns[k - 1], "")
# is a slot priced by its POSITION or by the type of what sits beside it?
_r2["mi"] = (loc([K]), loc([K, I]), 128, "")
_r2["mk"] = (loc([I]), loc([I, K]), 128, "")
# REPEATS of i2, i3, k2 and t2 at a different copy count
_r2["r2"] = (loc([I]), loc([I] * 2), 112, "")
_r2["r3"] = (loc([I] * 2), loc([I] * 3), 98, "")
_r2["rk"] = (loc([K]), loc([K] * 2), 105, "")
_r2["rt"] = (" ".join([CALLS[0], CALLS[0]]), " ".join(CALLS[:2]), 100, "")
# a SEVENTH distinct return type: list, the last type LSL has
_r2["t7"] = (" ".join(CALLS[:6] + [CALLS[0]]), " ".join(CALLS[:7]), 66, "")
# ONE POOL: an int local added to a frame that already holds a return temp, and
# a temp added to a frame that already holds locals.
_r2["x2"] = (CALLS[0], "integer a0; " + CALLS[0], 128, "")
_r2["x3"] = ("integer a0; " + CALLS[0], "integer a0; integer a1; " + CALLS[0], 118, "")
_r2["y1"] = ("llDie();", CALLS[0], 130, "")
_r2["y2"] = ("integer a0; llDie();", "integer a0; " + CALLS[0], 125, "")
_r2["y3"] = ("integer a0; integer a1; llDie();",
             "integer a0; integer a1; " + CALLS[0], 118, "")
# and PARAMETERS: if they take slots, this local is the frame's SECOND
_r2["p2"] = ("llDie();", "integer a0; llDie();", 125, "integer p")
define("r2", "kw", _r2)

# --- r4: how many slots does a CONSUMED return value occupy? -----------------
# The next slot's price answers it: a frame at 2 slots charges the third-slot
# price for one more int local, a frame at 3 charges the flat rate.
_r4 = {
    "c1": ("key k; " + SAY, "key k; integer z; " + SAY, 110, ""),
    "c2": ("key k = llGetOwner(); llOwnerSay((string)k);",
           "key k = llGetOwner(); integer z; llOwnerSay((string)k);", 110, ""),
    "c4": (SAY, "integer z; " + SAY, 115, ""),
    "c5": ("llGetOwner();", "integer z; llGetOwner();", 128, ""),   # discarded control
}
define("r4", "kx", _r4)

ALL = {q: v for _, qs in ROUNDS.values() for q, v in qs.items()}
ROUND_OF = {q: r for r, (_, qs) in ROUNDS.items() for q in qs}


# --------------------------------------------------------------------------
# the saved log: "qid m reading avatar" lines under a "== part 2" heading
# --------------------------------------------------------------------------
def load():
    readings, who, part2 = {}, {}, False
    for line in open(LOG):
        if line.startswith("== part 2"):
            part2 = True
            continue
        if line.startswith("== "):
            part2 = line.startswith("== part 2")
            continue
        f = line.split()
        if not part2 or len(f) != 4 or f[0] not in ALL:
            continue
        readings[(f[0], int(f[1]))] = int(f[2])
        who[(f[0], int(f[1]))] = f[3]
    return readings, who


def emit(qid, m, into):
    a, b, n, sig = ALL[qid]
    p = os.path.join(into, "bench-kthv-%sm%03d.lsl" % (qid, m))
    lines = ["f%02d(%s) { %s }" % (i, sig, b if i < m else a) for i in range(n)]
    lines += ["default {", "    state_entry() {",
              '        llOwnerSay("\\nRESULT: %s_%sm%03d " + (string)llGetUsedMemory());'
              % (ROUNDS[ROUND_OF[qid]][0], qid, m),
              '        llOwnerSay("DONE");', "    }", "}"]
    open(p, "w").write("\n".join(lines) + "\n")
    return p


def measure(rnd):
    """Re-run one round in world.  Two bisections per quantity locate the first
    and last step; a third finds the second step, which is the one anchored on."""
    tag, qs = ROUNDS[rnd]
    tmp = "/tmp/kthv-%s" % rnd
    os.makedirs(tmp, exist_ok=True)
    R, WHO = load()

    def run_one(job):
        q, m = job
        p = emit(q, m, tmp)
        for _ in range(3):
            r = subprocess.run([AUTOMATE, "--timeout", "3m", p],
                               capture_output=True, text=True)
            v = re.search(r"RESULT: %s_%sm%03d (\d+)" % (tag, q, m), r.stdout)
            a = re.search(r"running as (\w+)", r.stderr)   # NB: stderr, not stdout
            if v:
                return job, int(v.group(1)), a.group(1) if a else "?"
        return job, None, "FAIL"

    def batch(jobs):
        jobs = sorted(set(j for j in jobs if j not in R))
        if not jobs:
            return
        print("  ... %d runs" % len(jobs), file=sys.stderr)
        with ThreadPoolExecutor(WORKERS) as ex:
            for job, v, a in ex.map(run_one, jobs):
                if v is None:
                    print("FAILED %s" % (job,), file=sys.stderr)
                else:
                    R[job], WHO[job] = v, a

    def bisect(tasks):
        st = {k: [v[1], v[2]] for k, v in tasks.items()}
        while True:
            mids = {k: (v[0] + v[1]) // 2 for k, v in st.items() if v[0] < v[1]}
            if not mids:
                return {k: v[0] for k, v in st.items()}
            batch([(tasks[k][0], m) for k, m in mids.items()])
            for k, m in mids.items():
                if tasks[k][3](m):
                    st[k][1] = m
                else:
                    st[k][0] = m + 1

    batch([(q, 0) for q in qs] + [(q, qs[q][2]) for q in qs])
    t = {}
    for q in qs:
        n = qs[q][2]
        t[("f", q)] = (q, 1, n, (lambda q: lambda m: R[(q, m)] > R[(q, 0)])(q))
        t[("l", q)] = (q, 1, n, (lambda q, n: lambda m: R[(q, m)] == R[(q, n)])(q, n))
    step = bisect(t)
    t2 = {q: (q, step[("f", q)] + 1, step[("l", q)],
              (lambda q, mf: lambda m: R[(q, m)] > R[(q, mf)])(q, step[("f", q)]))
          for q in qs}
    second = bisect(t2)
    # the bisection is trusted only where the step was bracketed on both sides
    batch([(q, second[q] - 1) for q in qs if second[q] > 1])
    save(R, WHO)


def save(R, WHO):
    """Rewrite the part-2 sections of the log in place, preserving part 1."""
    out, keep = [], True
    for line in open(LOG):
        if line.startswith("== part 2"):
            keep = False
        elif line.startswith("== part"):
            keep = True
        if keep:
            out.append(line)
    for rnd in ROUNDS:
        out.append("\n== part 2: vernier -- %s ==\n" % rnd)
        for (q, m) in sorted(k for k in R if ROUND_OF[k[0]] == rnd):
            out.append("%s %d %d %s\n" % (q, m, R[(q, m)], WHO.get((q, m), "?")))
    open(LOG, "w").write("".join(out))


def report():
    R, WHO = load()
    print("%-4s %4s %7s %7s %5s %5s %5s %3s   %-18s %s"
          % ("q", "N", "R(0)", "R(N)", "m1", "m2", "mlast", "J", "d bounds", "integer"))
    got = {}
    for q, (a, b, n, sig) in sorted(ALL.items()):
        if (q, 0) not in R or (q, n) not in R:
            continue
        ms = sorted(m for (qq, m) in R if qq == q)
        r0, rn = R[(q, 0)], R[(q, n)]
        m1 = min(m for m in ms if m > 0 and R[(q, m)] > r0)
        m2 = min((m for m in ms if m > m1 and R[(q, m)] > R[(q, m1)]), default=None)
        ml = min(m for m in ms if R[(q, m)] == rn)
        J = (rn - r0) // 512
        if m2 is None or J < 3:
            print("%-4s %4d %7d %7d %5d %5s %5d %3d   (not re-anchorable)"
                  % (q, n, r0, rn, m1, m2, ml, J))
            continue
        j, span = J - 2, ml - m2
        lo, hi = 512.0 * j / (span + 1), 512.0 * j / max(span - 1, 1e-9)
        cand = [v for v in range(int(lo), int(hi) + 2) if lo < v < hi]
        got[q] = cand
        print("%-4s %4d %7d %7d %5d %5d %5d %3d   %6.2f .. %-6.2f   %s"
              % (q, n, r0, rn, m1, m2, ml, J, lo, hi, cand))
    if "e2" in got and "e3" in got:
        print("\nfirst return temp = 3*e2 - 2*e3 = %d"
              % (3 * got["e2"][0] - 2 * got["e3"][0]))
    # A repeat agrees when the two bounds admit a common integer -- one of the
    # pair can be the wider bound without the pair being in conflict.
    print("\nrepeats at a different copy count:")
    for a, b in [("i2", "r2"), ("i3", "r3"), ("k2", "rk"), ("t2", "rt")]:
        ca, cb = got.get(a, []), got.get(b, [])
        both = sorted(set(ca) & set(cb))
        print("  %-3s @%-3d %-8s vs %-3s @%-3d %-8s  %s"
              % (a, ALL[a][2], ca, b, ALL[b][2], cb,
                 "AGREE on %s" % both if both else "CONFLICT"))
    seen = {}
    for k, v in WHO.items():
        seen[v] = seen.get(v, 0) + 1
    print("\nreadings by avatar: %s" % seen)


if __name__ == "__main__":
    if len(sys.argv) > 2 and sys.argv[1] == "run":
        measure(sys.argv[2])
    report()
