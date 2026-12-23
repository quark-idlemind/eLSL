#!/usr/bin/env python3
"""eventfuzz -- random state machines, run in Second Life and in elslsim.

    eventfuzz.py LO HI [--sim PATH] [--elslc 'PATH OPTIONS']
    eventfuzz.py show SEED

Each script has two to four states that send themselves link messages, change
state from handlers, loops, functions and expressions, sleep, listen, and say what
they do.  A state may lack a handler.  Timers are used only to end the run; timefuzz.py
is about those.
"""
import argparse
import os
import random
import subprocess
import sys
import tempfile

import slregion
from progfuzz import in_sl, simulate


class Gen:
    def __init__(self, seed):
        self.r = random.Random(seed)
        self.states = ['default'] + ['s%d' % i for i in range(1, self.r.randint(2, 4))]
        self.k = 0
        self.here = None

    def x(self, d=2):
        r = self.r
        o = ['1', '2', '3', '5', 'G0', 'G1', 'G2', 'G0', 'G1']
        if self.lm:
            o += ['n', 'n', 'n']
        if d:
            o += ['(%s %s %s)' % (self.x(d - 1), r.choice(['+', '-', '&', '^', '*', '%% 7 +', '<', '==', '>']).replace('%%', '%'), self.x(d - 1)) for _ in range(3)]
            o += ['(%s%s)' % (r.choice(['G0', 'G1', 'G2']), r.choice(['++', '--'])), '(G%d = %s)' % (r.randrange(3), self.x(d - 1))]
            o += ['f%d(%s)' % (r.randrange(self.nf), self.x(d - 1))] * 2 if self.nf else []
        return r.choice(o)

    def say(self):
        self.k += 1
        return 'S("%d", %s);' % (self.k, self.x())

    def go(self, fn=False):
        t = self.r.choice(self.states)
        return '{ if (--U > 0) state %s; }' % t

    def st(self, d, ind, fn=False, ex=False):
        r = self.r
        p = '    ' * ind
        k = r.choice(['say'] * 5 + ['send'] * 4 + ['set'] * 3 + ['if'] * 3 + ['loop', 'go', 'go', 'ret', 'sleep', 'min'] + ['call'] * 2)
        if k == 'say' or d > 3:
            return [p + self.say()]
        if k == 'send':
            self.k += 1
            return ['%sif (--U > 0) llMessageLinked(LINK_THIS, %s, "m%d", (key)((string)%s));' % (p, self.x(), self.k, self.x(1))]
        if k == 'set':
            return ['%sG%d %s %s;' % (p, r.randrange(3), r.choice(['=', '+=', '-=']), self.x())]
        if k == 'if':
            o = [p + 'if (%s) {' % self.x()] + self.block(d + 1, ind + 1, fn, ex)
            if r.random() < .4:
                o += [p + '} else {'] + self.block(d + 1, ind + 1, fn, ex)
            return o + [p + '}']
        if k == 'loop':
            self.k += 1
            v = 'i%d' % self.k
            return [p + '{ integer %s; for (%s = 0; %s < %d && U > 0; ++%s) {' % (v, v, v, r.randint(1, 3), v), p + '    --U;'] + self.block(d + 1, ind + 1, fn, ex) + [p + '} }']
        if k == 'go':
            # state_exit must not change state: SL loops for ever.
            return [p + (self.say() if ex else 'if (%s) %s' % (self.x(), self.go(fn)))]
        if k == 'ret':
            return ['%sif (%s) return%s;' % (p, self.x(1), ' ' + self.x(1) if fn else '')]
        if k == 'sleep':
            return [p + 'llSleep(0.%d);' % r.randint(1, 3)]
        if k == 'min':
            return [p + r.choice(['llSetTimerEvent(3.0);', 'G2 = llGetListLength([G0, G1]);'])]
        return [p + ('f%d(%s);' % (r.randrange(self.nf), self.x(1)) if self.nf else self.say())]

    def block(self, d, ind, fn=False, ex=False):
        o = []
        for _ in range(self.r.randint(1, 3 if d else 5)):
            o += self.st(d, ind, fn, ex)
        return o

    def busy(self):
        """Something to do later: messages waiting when the state changes or the handler ends."""
        o = []
        for _ in range(self.r.randint(1, 3)):
            self.k += 1
            o.append('        if (--U > 0) llMessageLinked(LINK_THIS, %s, "q%d", "");' % (self.x(), self.k))
        return o

    def script(self):
        r = self.r
        self.lm = False
        self.nf = 0
        o = ['integer G0; integer G1 = 1; integer G2 = 2; integer U = 40; integer Q;',
             'S(string w, integer x) { llOwnerSay((string)(++Q) + " " + w + " " + (string)x + " " + (string)G0 + " " + (string)G1 + " " + (string)G2); }']
        # Functions called from state_exit must not change state either, so the last one does not and is what it calls.
        n = r.randint(1, 3)
        for i in range(n):
            ex = i == 0
            o += ['integer f%d(integer a) {' % i, '    if (--U < 0) return 0;', '    S("f%d", a);' % i] + self.block(1, 1, True, ex) + ['    return a + G0;', '}']
            self.nf = i + 1
        for s in self.states:
            o.append(('state ' if s != 'default' else '') + s + ' {')
            o += ['    state_entry() {', '        llSetTimerEvent(3.0);', '        S("%s in", U);' % s] + self.busy() + self.block(0, 2) + ['    }']
            if s == 'default' or r.random() < .8:
                self.lm = True
                o += ['    link_message(integer from, integer n, string m, key k) {', '        llSetTimerEvent(3.0);', '        S("%s " + m + " " + (string)k, n);' % s] + self.block(0, 2) + ['        if (%s) %s' % (self.x(), self.go()), '    }']
                self.lm = False
            if r.random() < .6:
                nf, self.nf = self.nf, 1
                o += ['    state_exit() {', '        S("%s out", U);' % s] + self.block(0, 2, False, True) + ['    }']
                self.nf = nf
            o += ['    timer() { llSetTimerEvent(0); llSleep(0.5); llOwnerSay("DONE"); }', '}']
        return '\n'.join(o) + '\n'


def main():
    if sys.argv[1:2] == ['show']:
        print(Gen(int(sys.argv[2])).script())
        return
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('lo', type=int)
    ap.add_argument('hi', type=int)
    ap.add_argument('--sim', default=os.environ.get('ELSLSIM', 'elslsim'))
    ap.add_argument('--elslc')
    ap.add_argument('--timeout', default='40s')
    ap.add_argument('--offline', action='store_true')
    a = ap.parse_args()
    tmp = tempfile.mkdtemp(prefix='eventfuzz')
    files = {}
    for s in range(a.lo, a.hi):
        f = os.path.join(tmp, 'e%d.lsl' % s)
        open(f, 'w').write(Gen(s).script())
        files[f] = s
    def lines(t):
        # Chat can overtake chat on its way here, so each line has its number.
        t = [l for l in t.split('\n') if l and l != 'DONE' and not l.startswith('[DEBUG]')]
        return sorted(t, key=lambda l: int(l.split()[0]) if l.split()[0].isdigit() else 1 << 30)
    sides = {'sim': {f: lines(simulate(a.sim, f)) for f in files}}
    if a.offline:
        for f, s in files.items():
            t = sides['sim'][f]
            print(s, len(t), t[-1:] if len(t) < 3 or 'no end' in t[-1] else '')
        return
    sides['SL'] = {f: lines(t) for f, t in in_sl(list(files), a.timeout).items()}
    if a.elslc:
        back = {}
        for f in files:
            p = subprocess.run(a.elslc.split() + [f], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            g = f[:-4] + '.out.lsl'
            open(g, 'wb').write(p.stdout if p.returncode == 0 else b'refused')
            back[g] = f
        sides['opt'] = {back[g]: lines(t) for g, t in in_sl(list(back), a.timeout).items()}
    same = 0
    for f, s in files.items():
        x = sides['SL'][f]
        ok = True
        for k in sides:
            y = sides[k][f]
            if y != x:
                ok = False
                i = next((i for i, (p, q) in enumerate(zip(x, y)) if p != q), min(len(x), len(y)))
                print('seed %d: SL and %s differ at line %d of %d and %d\n  before %s\n  SL  %s\n  %s %s' % (s, k, i + 1, len(x), len(y), x[max(0, i - 2):i], x[i:i + 3], k, y[i:i + 3]))
        same += ok
    print('%d same, %d different' % (same, len(files) - same))


if __name__ == '__main__':
    main()
