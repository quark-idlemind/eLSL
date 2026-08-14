#!/usr/bin/env python3
"""Invert the 512-byte quantiser on a bench-kth-* pass.

A script holding N copies of f00 uses exactly C + N*L bytes, where C is the
constant part (identical in every script of the round -- same preamble, same
4-character RESULT tag) and L is the per-copy cost of the shape.  What
llGetUsedMemory reports is that value rounded UP to the 292 + 512k grid, so a
reading R says only

    R - 512 < C + N*L <= R

Each shape is measured at three copy counts, so it contributes three such
intervals with different quantiser phases, and C is shared by every shape in the
round (the N=0 baseline pins it to one 512-wide window).  Sweeping C over that
window and intersecting gives exact bounds on every L and on every difference of
two Ls -- which is what the k-th-slot question is about.

This is what part 1 of the round is for: it bounds every shape's ABSOLUTE
per-copy cost, which the vernier (kthv.py) cannot -- a vernier measures only
differences.  The spillCases rows come from here; the deltas come from there.

Usage: an-kth.py            reads sl_bench/kth-readings.txt
"""
import glob
import os
import re
import sys

STEP = 0.02





def main():
    log = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                       "kth-readings.txt")
    shapes, base, part1 = {}, None, False
    for line in open(log):
        if line.startswith("== part 1"):
            part1 = True
            continue
        if line.startswith("== "):
            part1 = False
            continue
        f = line.split()
        if not part1 or len(f) != 4:
            continue
        tag, n, val = f[0], int(f[1]), int(f[2])
        if tag == "z000":
            base = val
            continue
        shapes.setdefault(tag[:3], []).append((n, val))

    names = sorted(shapes)
    # sweep C over the window the N=0 baseline allows, intersecting every shape
    feas = []
    c = base - 512 + STEP
    while c <= base + 1e-9:
        cur, ok = {}, True
        for s in names:
            lo, hi = -1e18, 1e18
            for n, r in shapes[s]:
                lo = max(lo, (r - 512 - c) / n)
                hi = min(hi, (r - c) / n)
            if lo >= hi:
                ok = False
                break
            cur[s] = (lo, hi)
        if ok:
            feas.append((c, cur))
        c += STEP

    if not feas:
        print("INFEASIBLE: no single constant C explains every reading")
        return
    print("feasible C in [%.2f, %.2f]  (baseline reading %d)"
          % (feas[0][0], feas[-1][0], base))
    print("%d shapes, all consistent with one (C, L) apiece\n" % len(names))

    bounds = {s: (min(f[1][s][0] for f in feas), max(f[1][s][1] for f in feas))
              for s in names}
    print("%-6s %-30s %8s   %s" % ("shape", "readings (value@copies)", "width",
                                   "per-copy cost"))
    for s in names:
        rs = " ".join("%d@%d" % (r, n) for n, r in sorted(shapes[s]))
        lo, hi = bounds[s]
        print("%-6s %-30s %8.2f   [%8.2f, %8.2f]" % (s, rs, hi - lo, lo, hi))


main()
