#!/usr/bin/env python3
"""timefuzz -- random scripts of timers, sensors, sleeps and edits, in Second Life and in elslsim.

    timefuzz.py LO HI [--sim PATH] [--replay]
    timefuzz.py show SEED

What eventfuzz leaves out: a timer that runs all through, llSensor and
llSensorRepeat (which find nobody), llSleep and the functions that sleep, and the
changed events of the script's own edits, over state changes.  The order of the
events is what is compared.

Two events that fall due at about the same time come in either order, so a program
is used only if elslsim gives the same trace with every timer a tenth shorter and
a tenth longer.  What SL said is kept in probes/timefuzz.json; it holds for the
generator as it was, so a change to that needs a new run.
"""
import argparse
import json
import os
import random
import shutil
import subprocess
import sys
import tempfile

import slregion
from progfuzz import in_sl, simulate

ANSWERS = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'probes', 'timefuzz.json')


class Gen:
    def __init__(self, seed, scale=1.0):
        self.r = random.Random(seed)
        self.scale = scale
        self.k = 0
        self.states = ['a', 'b', 'c'][:self.r.randint(1, 3)]

    def t(self, choices):
        return '%.3f' % (self.r.choice(choices) * self.scale)

    def op(self, ind, d=0):
        r = self.r
        p = '    ' * ind
        self.k += 1
        k = r.choice(['send'] * 4 + ['sleep'] * 3 + ['color', 'scale', 'color', 'slow', 'slow', 'timer', 'sensor',
                                                     'repeat', 'remove', 'say', 'say', 'if', 'go'])
        if k == 'send':
            return ['%sllMessageLinked(LINK_THIS, %d, "", "");' % (p, self.k)]
        if k == 'sleep':
            return ['%sllSleep(%s);' % (p, r.choice(['0.5', '1.0', '0.2']))]
        if k == 'color':
            return ['%sllSetColor(<1, 0, 0>, %d);' % (p, r.randrange(6))]
        if k == 'scale':
            return ['%sllSetScale(<0.5, 0.5, 0.5 + 0.1 * (++N & 1)>);' % p]
        if k == 'slow':
            return [p + r.choice(['llSetPrimitiveParams([PRIM_COLOR, 0, <0, 1, 0>, 1.0]);',
                                  'llSetTexture(TEXTURE_BLANK, 1);',
                                  'llSetLinkPrimitiveParams(LINK_THIS, [PRIM_NAME, "timefuzz"]);',
                                  'llSetTexture("nosuch", 1);'])]
        if k == 'timer':
            return ['%sllSetTimerEvent(%s);' % (p, self.t([0.33, 0.77, 1.41, 2.3]))]
        if k == 'sensor':
            return ['%sllSensor("", NULL_KEY, AGENT, 0.1, 0.1);' % p]
        if k == 'repeat':
            return ['%sllSensorRepeat("", NULL_KEY, AGENT, 0.1, 0.1, %s);' % (p, self.t([0.61, 1.13, 1.9]))]
        if k == 'remove':
            return [p + 'llSensorRemove();']
        if k == 'say' or d:
            return ['%sS("%d");' % (p, self.k)]
        if k == 'if':
            return ['%sif (N++ & %d) {' % (p, r.choice([1, 2]))] + self.op(ind + 1, 1) + self.op(ind + 1, 1) + [p + '}']
        return ['%sif (N++ & %d) state %s;' % (p, r.choice([1, 2, 3]), r.choice(self.states))]

    def body(self, name, args):
        warm = '        if (W) { if (--V == 0) state %s; return; }' % self.next
        if name == 'state_entry':
            warm = '        if (W) { S(""); V = %d; llSetTimerEvent(0.1); llMessageLinked(LINK_THIS, 0, "", ""); llSensor("", NULL_KEY, AGENT, 0.1, 0.1); llSetColor(<1, 1, 1>, 0); return; }' % self.others
        elif name == 'state_exit':
            warm = '        if (W) return;'
        elif name == 'timer':
            warm = warm.replace('{ if', '{ llSetTimerEvent(0); if')
        o = ['    %s(%s) {' % (name, args), warm, '        S("%s%s");' % (name, {'changed': ' " + (string)c + "', 'link_message': ' " + (string)n + "'}.get(name, ''))]
        if name != 'state_exit':
            o += ['        if (--U < 0) state fin;']
        lo, hi = {'state_entry': (2, 5), 'state_exit': (0, 1), 'changed': (0, 1)}.get(name, (0, 3))
        for _ in range(self.r.randint(lo, hi)):
            x = self.op(2)
            if name != 'state_exit' or ' state ' not in ' '.join(x):  # SL loops for ever
                o += x
        return o + ['    }']

    def script(self):
        o = ['integer U = 24; integer N; integer Q; integer W = 1; integer V;', 'S(string w) { if (W) return; llOwnerSay((string)(++Q) + " " + w); }']
        # The first run of a handler takes SL several frames (the JIT), and which is
        # unforeseeable.  So all are run once with W set, state by state, before the
        # start; and the prim, which may be left over from another script, is given a
        # known size.
        o += ['default { state_entry() { llSetTimerEvent(0); llSleep(0.5); state a; } }',
              'state go { state_entry() { llSetScale(<0.5, 0.5, 0.5>); llSetTimerEvent(0); llSleep(1.0); W = 0; state a; } }']
        for s in self.states:
            o.append('state ' + s + ' {')
            after = self.states.index(s) + 1
            self.next = self.states[after] if after < len(self.states) else 'go'
            events = [('timer', ''), ('link_message', 'integer f, integer n, string m, key k'), ('changed', 'integer c'), ('no_sensor', ''), ('state_exit', '')]
            # The timer is what ends the script.
            events = [(n, a) for n, a in events if n == 'timer' or self.r.random() < .8]
            self.others = len([n for n, a in events if n != 'state_exit'])
            entry = self.body('state_entry', '')
            if s == 'a':
                entry.insert(3, '        llSetTimerEvent(%s);' % self.t([0.33, 0.77, 1.41]))
            o += entry
            for n, a in events:
                o += self.body(n, a)
            o.append('}')
        o.append('state fin { state_entry() { llSetTimerEvent(0); llSleep(0.5); llOwnerSay("DONE"); } }')
        return '\n'.join(o) + '\n'


def lines(t):
    # Chat can overtake chat on its way here, so each line has its number.
    t = [l for l in t.split('\n') if l and l != 'DONE' and not l.startswith('[DEBUG]')]
    return sorted(t, key=lambda l: int(l.split()[0]) if l.split()[0].isdigit() else 1 << 30)


def main():
    if sys.argv[1:2] == ['show']:
        print(Gen(int(sys.argv[2])).script())
        return
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('lo', type=int)
    ap.add_argument('hi', type=int)
    ap.add_argument('--sim', default=os.environ.get('ELSLSIM', 'elslsim'))
    ap.add_argument('--timeout', default='60s')
    ap.add_argument('--repeat', type=int, default=3, help='run each this often in SL, and leave out what differs')
    ap.add_argument('--replay', action='store_true', help='compare with the answers kept from the last time')
    ap.add_argument('--offline', action='store_true', help='elslsim only: how many programs can be used?')
    a = ap.parse_args()
    tmp = tempfile.mkdtemp(prefix='timefuzz')
    sim, close = {}, 0
    for s in range(a.lo, a.hi):
        t = []
        for scale in (0.9, 1.1, 1.0):
            f = os.path.join(tmp, 't%d.lsl' % s)
            open(f, 'w').write(Gen(s, scale).script())
            t.append(lines(simulate(a.sim, f)))
        if t[0] == t[1] == t[2]:
            sim[f] = t[2]
        else:
            close += 1
    print('%d programs, %d too close to call' % (len(sim), close))
    if a.offline:
        for f, t in sim.items():
            print(os.path.basename(f), len(t), t[-1:])
        return
    answers = json.load(open(ANSWERS)) if os.path.exists(ANSWERS) else {}
    if not a.replay:
        runs = []
        for i in range(a.repeat):
            d = os.path.join(tmp, str(i))
            os.mkdir(d)
            for f in sim:
                shutil.copy(f, d)
            r = in_sl([os.path.join(d, os.path.basename(f)) for f in sim], a.timeout)
            runs.append({os.path.basename(f): lines(t) for f, t in r.items()})
        for f in map(os.path.basename, sim):
            # A line of chat now and then never comes; leave such a run out.
            xs = [r[f] for r in runs if [l.split()[0] for l in r[f]] == [str(i + 1) for i in range(len(r[f]))]]
            answers[f] = xs[0] if xs and all(x == xs[0] for x in xs) else None
        json.dump(answers, open(ANSWERS, 'w'), indent=0, sort_keys=True)
    same = race = 0
    for f, y in list(sim.items()):
        x = answers.get(os.path.basename(f))
        if x is None:
            race += 1
            del sim[f]
            continue
        if x == y:
            same += 1
            continue
        i = next((i for i, (p, q) in enumerate(zip(x, y)) if p != q), min(len(x), len(y)))
        print('%s: differ at line %d of %d and %d\n  before %s\n  SL  %s\n  sim %s' % (os.path.basename(f), i + 1, len(x), len(y), x[max(0, i - 3):i], x[i:i + 4], y[i:i + 4]))
    print('%d same, %d different, %d where SL differs with itself' % (same, len(sim) - same, race))


if __name__ == '__main__':
    main()
