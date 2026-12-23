#!/usr/bin/env python3
"""rotmath -- SL's vector and rotation products, bit for bit.

    rotmath.py        check the formulas against SL's answers for probes/rotmath.probe
                      and probes/rotzero.probe

F is float32 at every step, left to right as written; W is double all through
(both stages of vector * rotation) with one rounding at the end.
"""
import json
import math
import os
import re
import struct


def f32(x):
    try:
        return struct.unpack('f', struct.pack('f', x))[0]
    except OverflowError:
        return math.copysign(math.inf, x)


F, W = f32, lambda x: x


def quat(p, q, R):
    """The Hamilton product p (x) q; LSL's a * b is quat(b, a)."""
    px, py, pz, ps = p
    qx, qy, qz, qs = q
    def s(*t):
        v = R(t[0][0] * t[0][1])
        for a, b in t[1:]:
            v = R(v + R(a * b))
        return v
    return [s((ps, qx), (px, qs), (py, qz), (-pz, qy)), s((ps, qy), (py, qs), (pz, qx), (-px, qz)),
            s((ps, qz), (pz, qs), (px, qy), (-py, qx)), s((ps, qs), (-px, qx), (-py, qy), (-pz, qz))]


def turn(v, q, R):
    x, y, z, w = q
    a, b, c = v
    def s(*t):
        v = R(t[0][0] * t[0][1])
        for p, r in t[1:]:
            v = R(v + R(p * r))
        return v
    rw = s((-x, a), (-y, b), (-z, c))
    rx = s((w, a), (y, c), (-z, b))
    ry = s((w, b), (z, a), (-x, c))
    rz = s((w, c), (x, b), (-y, a))
    return [s((-rw, x), (rx, w), (-ry, z), (rz, y)), s((-rw, y), (ry, w), (-rz, x), (rx, z)), s((-rw, z), (rz, w), (-rx, y), (ry, x))]


def conj(q):
    return [-q[0], -q[1], -q[2], q[3]]


RULE = {
    (3, '*', 4): lambda a, b: [x + 0.0 for x in turn(a, b, W)],   # never -0.0
    (3, '/', 4): lambda a, b: turn(a, conj(b), F),
    (4, '*', 4): lambda a, b: quat(b, a, W),
    (4, '/', 4): lambda a, b: quat(conj(b), a, F),
    (3, '%', 3): lambda a, b: [F(F(a[1] * b[2]) - F(a[2] * b[1])), F(F(a[2] * b[0]) - F(a[0] * b[2])), F(F(a[0] * b[1]) - F(a[1] * b[0]))],
    (3, '*', 3): lambda a, b: [a[0] * b[0] + a[1] * b[1] + a[2] * b[2]],
}


def dec(s):
    m = re.match(r'(-?\d+)p(-?\d+)$', s)
    return int(m.group(1)) * 2.0 ** int(m.group(2)) if m else float(s)


def main():
    kept = {}
    for p in ('rotmath', 'rotzero'):
        kept.update(json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), 'probes', p + '.probe.sl')))['sl'])
    n = {}
    for k, v in kept.items():
        m = re.match(r'. <(.*?)> (.) <(.*?)>$', k)
        a, b = [[f32(float(x)) for x in m.group(i).split(',')] for i in (1, 3)]
        key = (len(a), m.group(2), len(b))
        got = [f32(x) for x in RULE[key](a, b)]
        want = [dec(x) for x in v.strip('<>').split(',')]
        c = n.setdefault(key, [0, 0, 0])
        c[0] += 1
        c[1] += all(struct.pack('f', x) == struct.pack('f', y) for x, y in zip(got, want))
        c[2] += all(x == y or (x != x and y != y) for x, y in zip(got, want))
        if got != want and got == got:
            print(k, got, want)
    for (x, op, y), c in n.items():
        print('%s %s %s: %d cases, %d the same to the bit, %d but for the sign of a zero' % ({3: 'vector', 4: 'rotation'}[x], op, {3: 'vector', 4: 'rotation'}[y], *c))


main()
