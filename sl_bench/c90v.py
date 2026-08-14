#!/usr/bin/env python3
"""C90 phase 2: the vernier, on the quantities phase 1 (c90.py) left in doubt.

Same instrument as C89's sl_bench/kthv.py, and the same anchoring rule: hold the
copy count N fixed, replace m of the A copies with B copies, and the reading is a
staircase in m whose STEP SPACING is 512/d.  Anchor on the SECOND step, because
where B calls a built-in A does not, the first copy of B also pays a one-time
script-level cost for that callee and the m=0 -> m=1 crossing is off the line.

    c90v.py           re-derive from sl_bench/c90v-readings.txt
    c90v.py run       measure whatever is missing
"""
import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

HERE = os.path.dirname(os.path.abspath(__file__))
LOG = os.path.join(HERE, "c90v-readings.txt")
AUTOMATE = "/Users/claude/bin/automate"
WORKERS = 9

SAY = "llOwnerSay((string)llGetOwner());"

# qid -> (A, B, N, what d means)
QS = {
    # what one more `llOwnerSay((string)k);` costs, k a KEY local ...
    "s1": ("key k; llOwnerSay((string)k);",
           "key k; llOwnerSay((string)k);llOwnerSay((string)k);", 120,
           "one more (string)key argument statement"),
    # ... against the same statement over an INTEGER local ...
    "s2": ("integer x; llOwnerSay((string)x);",
           "integer x; llOwnerSay((string)x);llOwnerSay((string)x);", 120,
           "one more (string)integer argument statement"),
    # ... and over a STRING local, which needs no cast at all.
    "s7": ("string s; llOwnerSay(s);",
           "string s; llOwnerSay(s);llOwnerSay(s);", 120,
           "one more bare string-local argument statement"),
    # the control: a void built-in call site with no argument at all
    "s3": ("integer x; llDie();", "integer x; llDie();llDie();", 140,
           "one more bare void call site"),
    # the argCall step: a key local added to a frame that holds a consumed key temp
    "s5": (SAY, "key k; " + SAY, 120, "a key local as the SECOND slot, beside a consumed key temp"),
    # C89's k1 again, on a fresh rig: the FIRST key slot
    "s6": ("llDie();", "key k; llDie();", 110, "the first key slot (C89 measured 54)"),
    # is the 8 bytes the (string) CAST, or the key local's load?
    "s8": ("key k; llOwnerSay(k);", "key k; llOwnerSay(k);llOwnerSay(k);", 120,
           "key local passed with NO explicit cast"),
    # is a no-op (string) cast on a string free?
    "s9": ("string s; llOwnerSay((string)s);",
           "string s; llOwnerSay((string)s);llOwnerSay((string)s);", 120,
           "a (string) cast of a string"),
    # and is the 8 uniform across source types?
    "sA": ("float f; llOwnerSay((string)f);",
           "float f; llOwnerSay((string)f);llOwnerSay((string)f);", 120,
           "one more (string)float argument statement"),
    # the second key slot in the family's own frame
    "sD": ("key k; llOwnerSay((string)k);", "key k; key j; llOwnerSay((string)k);", 120,
           "a key local as the SECOND slot beside a read key local"),
}


def emit(qid, m, into):
    a, b, n, _ = QS[qid]
    p = os.path.join(into, "bench-c90v-%sm%03d.lsl" % (qid, m))
    lines = ["f%02d() { %s }" % (i, b if i < m else a) for i in range(n)]
    lines += ["default {", "    state_entry() {",
              '        llOwnerSay("\\nRESULT: c90v_%sm%03d " + (string)llGetUsedMemory());' % (qid, m),
              '        llOwnerSay("DONE");', "    }", "}"]
    open(p, "w").write("\n".join(lines) + "\n")
    return p


def load():
    r, who = {}, {}
    if not os.path.exists(LOG):
        return r, who
    for line in open(LOG):
        f = line.split()
        if len(f) == 4 and f[0] in QS:
            r[(f[0], int(f[1]))] = int(f[2])
            who[(f[0], int(f[1]))] = f[3]
    return r, who


def save(r, who):
    out = ["# C90 vernier: qid m reading avatar\n"]
    for k in sorted(r):
        out.append("%s %d %d %s\n" % (k[0], k[1], r[k], who.get(k, "?")))
    open(LOG, "w").write("".join(out))


def run_one(job):
    q, m = job
    tmp = "/tmp/c90v"
    os.makedirs(tmp, exist_ok=True)
    p = emit(q, m, tmp)
    for _ in range(4):
        res = subprocess.run([AUTOMATE, "--timeout", "4m", p],
                             capture_output=True, text=True)
        v = re.search(r"RESULT: c90v_%sm%03d (\d+)" % (q, m), res.stdout)
        a = re.search(r"running as (\w+)", res.stderr)
        if v:
            return job, int(v.group(1)), a.group(1) if a else "?"
    return job, None, "FAIL"


def measure():
    R, WHO = load()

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
        save(R, WHO)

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

    batch([(q, 0) for q in QS] + [(q, QS[q][2]) for q in QS])
    t = {}
    for q in QS:
        n = QS[q][2]
        t[("f", q)] = (q, 1, n, (lambda q: lambda m: R[(q, m)] > R[(q, 0)])(q))
        t[("l", q)] = (q, 1, n, (lambda q, n: lambda m: R[(q, m)] == R[(q, n)])(q, n))
    step = bisect(t)
    t2 = {q: (q, step[("f", q)] + 1, step[("l", q)],
              (lambda q, mf: lambda m: R[(q, m)] > R[(q, mf)])(q, step[("f", q)]))
          for q in QS}
    second = bisect(t2)
    batch([(q, second[q] - 1) for q in QS if second[q] > 1])
    save(R, WHO)


def report():
    R, WHO = load()
    print("%-4s %4s %7s %7s %5s %5s %5s %3s   %-18s %-10s %s"
          % ("q", "N", "R(0)", "R(N)", "m1", "m2", "mlast", "J", "d bounds", "integer", "what"))
    for q in sorted(QS):
        a, b, n, why = QS[q]
        if (q, 0) not in R or (q, n) not in R:
            continue
        ms = sorted(m for (qq, m) in R if qq == q)
        r0, rn = R[(q, 0)], R[(q, n)]
        m1 = min((m for m in ms if m > 0 and R[(q, m)] > r0), default=None)
        if m1 is None:
            print("%-4s %4d %7d %7d  (no step)" % (q, n, r0, rn))
            continue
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
        print("%-4s %4d %7d %7d %5d %5d %5d %3d   %6.2f .. %-6.2f   %-10s %s"
              % (q, n, r0, rn, m1, m2, ml, J, lo, hi, cand, why))
    seen = {}
    for v in WHO.values():
        seen[v] = seen.get(v, 0) + 1
    print("\nreadings by avatar: %s" % seen)


if __name__ == "__main__":
    if len(sys.argv) > 1 and sys.argv[1] == "run":
        measure()
    report()
