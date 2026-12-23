#!/usr/bin/env python3
"""progfuzz -- random whole programs, run in Second Life and in elslsim.

    progfuzz.py LO HI [--sim PATH] [--elslc 'PATH OPTIONS'] [--per N] [--keep DIR]
    progfuzz.py show SEED

Programs mix what the hand-written probes test one at a time: nested loops,
jumps forwards and back, past declarations and out of loops, shadowed names,
returns from the middle, functions called for their side effects inside
expressions, all seven types.  Each traces what it does; the traces are compared.

--again makes other programs: functions small enough to be inlined, with a jump
past a declaration, called from loops or by themselves at their end.  There an
optimizer that runs a body twice in one call shows (SL-Differences.md,
"Miscompiles this found").

A variable whose declaration was jumped past is not read afterwards unless
--skipped is given: a string, key or list halts the script there
(SL-Differences.md, 1.1).  Every loop and function burns fuel, so every program ends.
"""
import argparse, os, random, re, subprocess, sys, tempfile

import slregion

SKIPPED = '--skipped' in sys.argv
AGAIN = '--again' in sys.argv

TYPES = ['integer', 'float', 'string', 'key', 'vector', 'rotation', 'list']
P = {'integer': 'i', 'float': 'f', 'string': 's', 'key': 'k', 'vector': 'v', 'rotation': 'r', 'list': 'l'}

PRE = r'''
string Z; string A; string H; integer U;
string D(list l) { integer i; integer n = llGetListLength(l); string s; for (i = 0; i < n; ++i) s += (string)llGetListEntryType(l, i) + llList2String(l, i) + ";"; return s; }
F() { if (A == "") A = Z; H = llMD5String(H + Z, 0); Z = ""; }
T(string s) { Z += s + "/"; if (llStringLength(Z) > 500) F(); }
string cs(string s) { return llGetSubString(s, 0, 30); }
list cl(list l) { return llList2List(l, 0, 5); }
E_(integer n) { F(); llOwnerSay((string)n + " " + H + " " + llGetSubString(A, 0, 700)); A = H = ""; }
'''


class Gen:
    def __init__(self, seed):
        self.r = random.Random(seed)
        self.n = seed
        self.fns = []
        self.lab = 0

    def name(self, sc):
        return '%s%d_%d' % (self.r.choice('abcxyz'), self.r.randrange(4), self.n)

    def const(self, t):
        r = self.r
        if t == 'integer':
            return r.choice(['0', '1', '2', '3', '7', '-1', '-5', '0x7FFFFFFF', '-2147483648', '65537', str(r.randrange(100))])
        if t == 'float':
            return r.choice(['0.0', '1.0', '0.5', '-1.5', '3.25', '0.1', '1e10', '1.0e-3', '2', '-7'])
        if t == 'string':
            return r.choice(['""', '"a"', '"xyz"', '"12"', '"-3.5"', '"<1,2,3>"', '"0"'])
        if t == 'key':
            return r.choice(['NULL_KEY', '(key)"k"', '(key)""', '(key)"11111111-2222-3333-4444-555555555555"'])
        if t == 'vector':
            return r.choice(['ZERO_VECTOR', '<1, 2, 3>', '<0.5, -1, 0>', '<%d, %d, 1>' % (r.randrange(5), r.randrange(5))])
        if t == 'rotation':
            return r.choice(['ZERO_ROTATION', '<0, 0, 0, 1>', '<1, 2, 3, 4>', '<0, 0.5, 0, -1>'])
        return r.choice(['[]', '[1]', '[1, "a", 2.5]', '["b", <1, 2, 3>]', '[NULL_KEY, 0]'])

    def vars(self, sc, t):
        return [n for n, (ty, ok) in sc.items() if ty == t and ok]

    def e(self, t, sc, d):
        """An expression of type t; d is how much deeper it may go."""
        r = self.r
        v = self.vars(sc, t)
        o = ['c'] + ['v'] * (4 if v else 0)
        if d > 0:
            if v:
                o += ['=', '=']
            if [f for f in self.fns if f[1] == t]:
                o += ['f'] * 4
            o += {'integer': ['ar'] * 4 + ['cmp'] * 3 + ['log'] * 2 + ['sh', 'un', 'cast', 'len', 'l2i', 'div'] + (['inc'] * 3 + ['op='] * 2 if v else []),
                  'float': ['ar'] * 4 + ['cast', 'comp', 'fun', 'div', 'neg', 'dot'] + (['inc', 'op='] if v else []),
                  'string': ['cat'] * 4 + ['cast'] * 3 + ['sub', 'l2s'],
                  'key': ['cast', 'l2k'],
                  'vector': ['mk'] * 3 + ['ar', 'ar', 'scale', 'cross', 'rot', 'l2v'],
                  'rotation': ['mk', 'mk', 'ar', 'mul'],
                  'list': ['mk'] * 4 + ['cat'] * 3 + ['ll', 'del', 'castl']}[t]
        k = r.choice(o)
        E = lambda ty, dd=1: self.e(ty, sc, d - dd)
        if k == 'c':
            return self.const(t)
        if k == 'v':
            return r.choice(v)
        if k == '=':
            # Clipped, or a loop doubles it until memory is gone.
            return '(%s = %s%s)' % (r.choice(v), {'string': 'cs', 'list': 'cl'}.get(t, ''), self.paren(E(t)))
        if k == 'f':
            f = r.choice([f for f in self.fns if f[1] == t])
            return '%s(%s)' % (f[0], ', '.join(E(p) for p in f[2]))
        if t == 'integer':
            if k == 'ar':
                return '(%s %s %s)' % (E(t), r.choice('+-*&|^'), E(t))
            if k == 'cmp':
                u = r.choice(['integer', 'integer', 'float', 'string', 'key', 'vector', 'rotation', 'list'])
                ops = ['==', '!='] + (['<', '>', '<=', '>='] * 2 if u in ('integer', 'float') else [])
                return '(%s %s %s)' % (E(u), r.choice(ops), E(u))
            if k == 'log':
                return '(%s %s %s)' % (E(t), r.choice(['&&', '||']), E(t))
            if k == 'sh':
                return '(%s %s %s)' % (E(t), r.choice(['<<', '>>']), r.choice(['1', '3', '31', '33', '-1']))
            if k == 'un':
                return '(%s%s)' % (r.choice(['-', '~', '!']), self.paren(E(t)))
            if k == 'div':
                return '(%s %s %s)' % (E(t), r.choice('/%'), r.choice(['3', '7', '-2', '10', '1']))
            if k == 'cast':
                u = r.choice(['float', 'string'])
                return '(integer)%s' % self.paren(E('string') if u == 'string' else 'llFrand(0) + ' + self.const('integer'))
            if k == 'len':
                return r.choice(['llGetListLength(%s)' % E('list'), 'llStringLength(%s)' % E('string')])
            if k == 'l2i':
                return 'llList2Integer(%s, %s)' % (E('list'), r.choice(['0', '1', '-1']))
            if k == 'inc':
                return '(%s)' % r.choice(['%s++', '++%s', '%s--', '--%s']) % r.choice(v)
            return '(%s %s %s)' % (r.choice(v), r.choice(['+=', '-=', '*=']), E(t))
        if t == 'float':
            if k == 'ar':
                a, b = r.choice([('float', 'float'), ('integer', 'float'), ('float', 'integer')])
                return '(%s %s %s)' % (E(a), r.choice('+-*'), E(b))
            if k == 'cast':
                return '(float)%s' % self.paren(E(r.choice(['integer', 'string'])))
            if k == 'comp':
                u = r.choice(['vector', 'rotation'])
                w = self.vars(sc, u)
                return '%s.%s' % (r.choice(w), r.choice('xyz' if u == 'vector' else 'xyzs')) if w else self.const(t)
            if k == 'fun':
                return r.choice(['llFabs(%s)', '(float)llFloor(%s * 0.001)', 'llList2Float([%s, 2], 0)']) % E(t)
            if k == 'div':
                return '(%s / %s)' % (E(t), r.choice(['3.0', '0.7', '-2', '10']))
            if k == 'neg':
                return '(-%s)' % self.paren(E(t))
            if k == 'dot':
                return '(%s * %s)' % (E('vector'), E('vector'))
            if k == 'inc':
                return '(%s)' % r.choice(['%s++', '++%s', '%s--', '--%s']) % r.choice(v)
            return '(%s %s %s)' % (r.choice(v), r.choice(['+=', '-=', '*=']), E(t))
        if t == 'string':
            if k == 'cat':
                return '(%s + %s)' % (E(t), E(t))
            if k == 'cast':
                return '(string)%s' % self.paren(E(r.choice(TYPES)))
            if k == 'sub':
                return 'llGetSubString(%s, %s, %s)' % (E(t), r.choice(['0', '1', '-2']), r.choice(['0', '2', '-1']))
            return 'llList2String(%s, %s)' % (E('list'), r.choice(['0', '-1', '2']))
        if t == 'key':
            return '(key)%s' % self.paren(E('string')) if k == 'cast' else 'llList2Key(%s, 0)' % E('list')
        if t == 'vector':
            if k == 'mk':
                return '<%s, %s, %s>' % tuple(self.comp(E(r.choice(['integer', 'float']))) for _ in 'xyz')
            if k == 'ar':
                return '(%s %s %s)' % (E(t), r.choice('+-'), E(t))
            if k == 'scale':
                return r.choice(['(%s * %s)' % (E(t), E('float')), '(%s * %s)' % (E('float'), E(t)), '(%s / 4.0)' % E(t)])
            if k == 'cross':
                return '(%s %% %s)' % (E(t), E(t))
            if k == 'rot':
                return '(%s * %s)' % (E(t), E('rotation'))
            return 'llList2Vector(%s, 1)' % E('list')
        if t == 'rotation':
            if k == 'mk':
                return '<%s, %s, %s, %s>' % tuple(self.comp(E(r.choice(['integer', 'float']))) for _ in 'xyzs')
            return '(%s %s %s)' % (E(t), '*' if k == 'mul' else r.choice('+-'), E(t))
        if k == 'mk':
            return '[%s]' % ', '.join(E(r.choice(TYPES[:6])) for _ in range(r.randint(0, 4)))
        if k == 'cat':
            return '(%s + %s)' % (E(t), E(r.choice(TYPES))) if r.random() < .7 else '(%s + %s)' % (E(r.choice(TYPES[:6])), E(t))
        if k == 'll':
            return 'llList2List(%s, %s, %s)' % (E(t), r.choice(['0', '1', '-2']), r.choice(['0', '-1', '2']))
        if k == 'del':
            return 'llDeleteSubList(%s, 0, %s)' % (E(t), r.choice(['0', '1']))
        return '(list)%s' % self.paren(E(r.choice(TYPES[:6])))

    def paren(self, x):
        return x if x.startswith('(') and x.endswith(')') and self.whole(x) else '(%s)' % x

    def whole(self, x):
        d = 0
        for i, c in enumerate(x):
            d += (c == '(') - (c == ')')
            if d == 0:
                return i == len(x) - 1
        return False

    comp = paren   # a `>` in a vector component must not end the vector

    def show(self, t, x):
        if t == 'list':
            return 'T(D(%s));' % x
        if t == 'float' and self.r.random() < .5:
            return 'T((string)%s);' % self.paren(x)
        return 'T((string)%s);' % self.paren(x)

    def cond(self, sc):
        t = self.r.choice(['integer'] * 5 + ['float', 'string', 'key', 'vector', 'rotation', 'list'])
        return self.e(t, sc, 2)

    def block(self, sc, depth, ret, loops, labels, ind):
        """The statements of one block.  sc is the scope outside it; labels are
        those of the enclosing blocks that a jump from here may go to."""
        r = self.r
        sc = dict(sc)
        mine = set()
        out = []
        pad = '    ' * ind
        ahead = None        # a label to come in this block, and what was declared since
        n = r.randint(2, 5 if depth else 8)
        i = 0
        while i < n:
            i += 1
            if ahead is None and r.random() < .2:
                self.lab += 1
                ahead = ('L%d_%d' % (self.lab, self.n), [], r.randint(1, 3))
                here = labels + [ahead[0]]
            else:
                here = labels + ([ahead[0]] if ahead else [])
            k = r.choice(['show'] * 3 + ['set'] * 4 + ['decl'] * 3 + ['if'] * 3 + ['jump'] * (3 if here else 0)
                         + ['for', 'while', 'do', 'back'] * (loops > 0) + ['block', 'call', 'opset', 'comp', 'ret'])
            if k == 'show':
                t = r.choice(TYPES)
                out.append(pad + self.show(t, self.e(t, sc, 3)))
            elif k == 'decl':
                t = r.choice(TYPES)
                x = self.name(sc)
                if x in mine:
                    continue
                init = '' if r.random() < .25 else ' = ' + self.e(t, {a: b for a, b in sc.items() if a != x}, 2)
                out.append('%s%s %s%s;' % (pad, t, x, init))
                sc[x] = (t, True)
                mine.add(x)
                if ahead:
                    ahead[1].append(x)
            elif k in ('set', 'opset', 'comp'):
                vs = [(a, b[0]) for a, b in sc.items() if b[1]]
                if not vs:
                    continue
                x, t = r.choice(vs)
                if k == 'comp' and t in ('vector', 'rotation'):
                    out.append('%s%s.%s %s %s;' % (pad, x, r.choice('xyz'), r.choice(['=', '+=', '*=']), self.e('float', sc, 2)))
                elif k == 'opset' and t in ('integer', 'float', 'vector', 'string', 'list'):
                    out.append('%s%s %s %s;' % (pad, x, r.choice({'integer': ['+=', '-=', '*='], 'float': ['+=', '-=', '*='], 'vector': ['+=', '-=']}.get(t, ['+='])), self.e(t, sc, 2)))
                else:
                    out.append('%s%s = %s;' % (pad, x, self.e(t, sc, 3)))
                if t in ('string', 'list'):
                    out.append('%s%s = c%s(%s);' % (pad, x, P[t], x))
            elif k == 'if':
                out.append('%sif (%s) {' % (pad, self.cond(sc)))
                out += self.block(sc, depth + 1, ret, loops, here, ind + 1) if depth < 4 else [pad + '    T("i");']
                if r.random() < .5:
                    out.append(pad + '} else {')
                    out += self.block(sc, depth + 1, ret, loops, here, ind + 1) if depth < 4 else [pad + '    T("e");']
                out.append(pad + '}')
            elif k == 'block' and depth < 4:
                out.append(pad + '{')
                out += self.block(sc, depth + 1, ret, loops, here, ind + 1)
                out.append(pad + '}')
            elif k == 'jump':
                c = self.cond(sc) if r.random() < .8 else None
                out.append('%s%sjump %s;' % (pad, 'if (%s) ' % c if c else '', r.choice(here)))
            elif k in ('for', 'while', 'do') and depth < 4:
                body = self.block(sc, depth + 1, ret, loops - 1, here, ind + 1)
                burn = pad + '    if (--U < 0) return%s;' % (' ' + self.const(ret) if ret else '')
                w = self.vars(sc, 'integer')
                if k == 'for' and w:
                    x = r.choice(w)
                    head = 'for (%s = %s; %s < %d; %s)' % (x, r.choice(['0', '1', self.e('integer', sc, 1)]), x, r.randint(1, 4), r.choice(['++' + x, x + '++', x + ' += 2']))
                else:
                    head = 'while (%s)' % self.cond(sc) if k != 'do' else 'do'
                out += [pad + head + ' {', burn] + body + [pad + ('} while (%s);' % self.cond(sc) if k == 'do' else '}')]
            elif k == 'back' and depth < 4:
                self.lab += 1
                l = 'B%d_%d' % (self.lab, self.n)
                out += [pad + '@%s;' % l, pad + '{'] + self.block(sc, depth + 1, ret, loops - 1, here, ind + 1) + [pad + '}', '%sif (--U > 0 && %s) jump %s;' % (pad, self.paren('(integer)' + self.paren(self.e(r.choice(['integer', 'string']), sc, 2))), l)]
            elif k == 'call':
                f = [f for f in self.fns]
                if f:
                    f = r.choice(f)
                    out.append('%s%s(%s);' % (pad, f[0], ', '.join(self.e(p, sc, 2) for p in f[2])))
            elif k == 'ret' and r.random() < .5 and depth:
                out.append('%sreturn%s;' % (pad, ' ' + self.e(ret, sc, 2) if ret else ''))
                break
            if ahead and ahead[2] <= 1 or ahead and i >= n:
                out.append('%s@%s;' % (pad, ahead[0]))
                for x in ahead[1]:
                    sc[x] = (sc[x][0], SKIPPED and (sc[x][0] not in ('string', 'key', 'list') or r.random() < .1))
                ahead = None
            elif ahead:
                ahead = (ahead[0], ahead[1], ahead[2] - 1)
        if ahead:
            out.append('%s@%s;' % (pad, ahead[0]))
        return out

    def small(self, i):
        """A function that may jump past a declaration and read the variable."""
        r = self.r
        ts = ['integer', 'float', 'vector', 'rotation']
        ret = r.choice(ts + ['integer', 'string', None])
        f = 'f%d_%d' % (i, self.n)
        n = 'n_%d' % self.n
        sc = {n: ('integer', True)}
        ps = ['integer ' + n]
        if r.random() < .5:
            t, x = r.choice(ts), 'p_%d' % self.n
            sc[x] = (t, True)
            ps.append('%s %s' % (t, x))
        types = [q.split()[0] for q in ps]
        out = ['%s%s(%s) {' % (ret + ' ' if ret else '', f, ', '.join(ps))]
        if r.random() < .3:
            out.append('    if (%s) return%s;' % (self.e('integer', sc, 1), ' ' + self.e(ret, sc, 1) if ret else ''))
        nest = r.choice(['', '', '{', 'if', 'do'])
        pad = '    ' + '    ' * bool(nest)
        if nest:
            out.append('    ' + {'{': '{', 'if': 'if (%s | 2) {' % n, 'do': 'do {'}[nest])
        for j in range(r.choice([1, 1, 2])):
            t, x, l = r.choice(ts), 'q%d_%d' % (j, self.n), 'S%d%d_%d' % (i, j, self.n)
            test = r.choice(['%s & 1', '%s == 1', '%s < 2', '!(%s & 1)', '%s % 3']).replace('%s', n)
            out.append('%sif (%s) jump %s;' % (pad, test, l))
            if r.random() < .3:
                out.append(pad + 'T("a");')
            out.append('%s%s %s%s;' % (pad, t, x, '' if r.random() < .2 else ' = ' + self.e(t, sc, 1)))
            sc[x] = (t, True)
            for _ in range(r.randint(0, 2)):
                out.append(pad + r.choice(['T((string)%s);' % x, '%s = %s;' % (x, self.e(t, sc, 1)),
                                           '%s += %s;' % (x, x) if t != 'rotation' else 'T("b");']))
            out.append('%s@%s;' % (pad, l))
            for _ in range(r.randint(0, 2)):
                out.append(pad + r.choice(['T((string)%s);' % x, '%s += %s;' % (x, self.const(t)),
                                           'if (%s & 2) T((string)%s);' % (n, x)]))
        last = []
        if r.random() < .4:     # calls itself at its end
            call = '%s(%s)' % (f, ', '.join([n + ' - 1'] + [self.e(t, sc, 1) for t in types[1:]]))
            last.append('if (%s > 0 && --U > 0) %s%s;' % (n, 'return ' if ret else '', call))
            if not ret and r.random() < .5:
                last = ['if (%s <= 0 || --U < 0) return;' % n, call + ';']
        if nest == 'do':
            nest = '} while (0);'
        elif nest:
            nest = '}'
        out += [pad + x for x in last]
        if ret:
            out.append('%sreturn %s;' % (pad, self.e(ret, sc, 1)))
        if nest:
            out.append('    ' + nest)
            if ret:
                out.append('    return %s;' % self.const(ret))
        self.fns.append((f, ret, types))
        return out + ['}']

    def again(self):
        """Functions that skip declarations, run over and over."""
        r = self.r
        out = []
        for i in range(r.randint(1, 3)):
            out += self.small(i)
        fns, self.fns = self.fns, []
        i = 'i_%d' % self.n
        out += ['m_%d() {' % self.n, '    integer %s;' % i, '    U = 60;']
        for _ in range(r.randint(1, 3)):
            f, ret, types = r.choice(fns)
            call = '%s(%s)' % (f, ', '.join([i] + [self.const(t) for t in types[1:]]))
            use = r.choice(['T((string)%s);' % call, 'T("r" + (string)%s);' % call, '%s;' % call]) if ret else call + ';'
            k = r.choice(['for', 'for', 'while', 'do', 'jump', 'once'])
            end = r.randint(2, 6)
            l = 'M%d_%d' % (len(out), self.n)
            out += {'for': ['for (%s = 0; %s < %d; ++%s) {' % (i, i, end, i), '    ' + use, '}'],
                    'while': ['%s = %d;' % (i, end), 'while (%s-- > 0) {' % i, '    ' + use, '}'],
                    'do': ['%s = 0;' % i, 'do {', '    ' + use, '} while (++%s < %d);' % (i, end)],
                    'jump': ['%s = 0;' % i, '@%s;' % l, use, 'if (++%s < %d) jump %s;' % (i, end, l)],
                    'once': ['%s = %d;' % (i, end), use]}[k]
        return '\n'.join(out + ['}'])

    def program(self):
        if AGAIN:
            return self.again()
        r = self.r
        out = []
        sc = {}
        for _ in range(r.randint(2, 5)):
            t = r.choice(TYPES)
            x = self.name(sc)
            if x in sc:
                continue
            c = self.const(t)
            while re.search(r'\(|NULL_KEY|ZERO_', c):
                c = '"g"' if t == 'key' else self.const(t)
            out.append('%s %s%s;' % (t, x, ' = ' + c if r.random() < .6 else ''))
            sc[x] = (t, True)
        for i in range(r.randint(1, 4)):
            ret = r.choice(TYPES + [None])
            ps = []
            used = set()
            for _ in range(r.randint(0, 3)):
                x = self.name(sc)
                if x not in used:
                    used.add(x)
                    ps.append((r.choice(TYPES), x))
            s2 = dict(sc)
            for t, x in ps:
                s2[x] = (t, True)
            f = 'f%d_%d' % (i, self.n)
            head = '%s%s(%s) {' % (ret + ' ' if ret else '', f, ', '.join('%s %s' % p for p in ps))
            burn = '    if (--U < 0) return%s;' % (' ' + self.const(ret) if ret else '')
            # The body is a block of its own: a local may not have a parameter's name in the outermost one.
            body = self.block(s2, 1, ret, 1, [], 2)
            out += [head, burn, '    T("%s");' % f[:2], '    {'] + body + ['    }'] + (['    return %s;' % self.e(ret, s2, 2)] if ret else []) + ['}']
            self.fns.append((f, ret, [t for t, _ in ps]))
        out.append('m_%d() {' % self.n)
        out.append('    U = 60;')
        out += ['    {'] + self.block(sc, 0, None, 2, [], 2) + ['    }']
        for x, (t, _) in sc.items():
            out.append('    ' + self.show(t, x))
        out.append('}')
        return '\n'.join(out)


def script(seeds):
    # The sleep: chat can overtake chat, and slrun stops listening at DONE.
    return PRE + '\n'.join(Gen(s).program() for s in seeds) + \
        '\ndefault { state_entry() { ' + ' '.join('m_%d(); E_(%d);' % (s, s) for s in seeds) + ' llSleep(0.5); llOwnerSay("DONE"); } }\n'


def answers(text):
    """seed -> its line, and what is left over."""
    r, rest = {}, []
    for l in text.split('\n'):
        m = re.match(r'(\d+) ([0-9a-f]{32} .*)$', l)
        if m:
            r[int(m.group(1))] = m.group(2)
        elif l and l != 'DONE' and not l.startswith('[DEBUG]'):
            rest.append(l)
    return r, ' / '.join(rest)[:300]


def in_sl(files, timeout):
    """Eight at once, forty to a run: a crash is then pinned to few scripts."""
    r = {}
    for i in range(0, len(files), 40):
        r.update(slregion.slrun(files[i:i + 40], ['--timeout', timeout, '-j', '8']))
    return r


def simulate(sim, f):
    try:
        p = subprocess.run([sim, '--std', f], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=20)
        return p.stdout.decode('utf-8', 'replace')
    except subprocess.TimeoutExpired:
        return 'elslsim: no end in 20 s'


def main():
    if sys.argv[1:2] == ['show']:
        print(script([int(sys.argv[2])]))  # with --skipped or --again after the seed if need be
        return
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('lo', type=int)
    ap.add_argument('hi', type=int)
    ap.add_argument('--sim', default=os.environ.get('ELSLSIM', 'elslsim'))
    ap.add_argument('--elslc', help='also run what elslc makes of each program, in SL')
    ap.add_argument('--per', type=int, default=4)
    ap.add_argument('--timeout', default='30s')
    ap.add_argument('--skipped', action='store_true', help='read variables whose declaration was jumped past')
    ap.add_argument('--again', action='store_true', help='small functions that skip declarations, run more than once')
    ap.add_argument('--offline', action='store_true', help='elslsim only: do the programs compile, and does what --elslc makes of them do the same?')
    a = ap.parse_args()
    tmp = tempfile.mkdtemp(prefix='progfuzz')
    todo = [list(range(i, min(i + a.per, a.hi))) for i in range(a.lo, a.hi, a.per)]
    same = bad = halted = lost = 0
    tries = {}
    while todo:
        files = []
        for s in todo:
            f = os.path.join(tmp, 'p%d_%d.lsl' % (s[0], len(s)))
            open(f, 'w').write(script(s))
            files.append((f, s))
        todo = []
        sides = {'sim': {f: simulate(a.sim, f) for f, _ in files}}
        if not a.offline:
            sides['SL'] = in_sl([f for f, _ in files], a.timeout)
        if a.elslc:
            outs, back = [], {}
            for f, _ in files:
                p = subprocess.run(a.elslc.split() + [f], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
                g = f[:-4] + '.out.lsl'
                back[g] = f
                if p.returncode:
                    back[g] = None
                    sides.setdefault('opt', {})[f] = 'REFUSED ' + p.stderr.decode()[:200]
                    continue
                open(g, 'wb').write(p.stdout)
                outs.append(g)
            for g, t in ({g: simulate(a.sim, g) for g in outs} if a.offline else in_sl(outs, a.timeout)).items():
                sides.setdefault('opt', {})[back[g]] = t
        ref = 'sim' if a.offline else 'SL'
        for f, s in files:
            x, xr = answers(sides[ref][f])
            others = {k: answers(v[f]) for k, v in sides.items() if k != ref}
            if len(s) > 1 and (set(x) != set(s) or any(set(y) != set(s) for y, _ in others.values())):
                # Something halted or was refused: one program to a script.
                todo += [[i] for i in s]
                continue
            if any(not t.strip() for t in [sides[k][f] for k in sides]) and tries.get(f, 0) < 3:
                tries[f] = tries.get(f, 0) + 1
                todo.append(s)
                continue
            for i in s:
                if i not in x and all(i not in y for y, _ in others.values()):
                    halted += 1
                    if a.offline or 'rror' in xr and 'Math' not in xr:
                        print('seed %d: %s' % (i, xr))
                    continue
                ok = True
                if not sides[ref][f].strip():
                    lost += 1
                    print('seed %d: no answer from %s' % (i, ref))
                    continue
                for k, (y, yr) in others.items():
                    if x.get(i) != y.get(i):
                        ok = False
                        print('seed %d: %s and %s differ\n  %-3s %s\n  %-3s %s' % (i, ref, k, ref, x.get(i, xr)[:400], k, y.get(i, yr)[:400]))
                same += ok
                bad += not ok
        sys.stdout.flush()
    print('%d same, %d different, %d halt or are refused on every side, %d lost' % (same, bad, halted, lost))


if __name__ == '__main__':
    main()
