#!/usr/bin/env python3
"""simdiff -- run the same LSL in Second Life and in elslsim and compare.

    simdiff.py [--sim PATH] [--all] [--raw DIR] FILE.probe|FILE.lsl ...

A .lsl file is run whole on both sides and its chat compared line by line; what
SL said is kept in FILE.lsl.sl, for --replay.

A .probe file is a list of expressions.  Each is evaluated on both sides and
printed exactly -- floats as mantissa and exponent, strings URL-escaped, lists
with the type of every element -- so that (string)'s seven digits hide nothing.
One case per line:

    # comment
    g integer gi = 7;           a global (or a one-line function)
    {{{                         a block of globals and functions
    }}}
    i gi + 1                    an integer expression
    f / s / k / v / r / l       float, string, key, vector, rotation, list
    i integer x = 3; ;; x++     statements to run first, then the expression

SL's answers are kept beside the probe, in FILE.probe.sl; --replay compares with
those instead of running SL, so a change to the simulator can be checked offline.

--elslc 'PATH OPTIONS' compares SL with SL instead: the script as written with
what elslc makes of it.  A difference there is a miscompile, whatever elslsim
says of it.

A case that stops the script (Math Error and the like) is reported as HALT and
the cases after it are run again without it.  One that will not compile is
reported as REFUSED.  Needs slrun and an slgod to attach to.
"""
import argparse, difflib, json, os, re, struct, subprocess, sys, tempfile, urllib.parse
import slregion

HELPERS = r'''
string zB = ""; integer zU = 0;
zF() { if (zB != "") llOwnerSay(zB); zB = ""; }
zO(string n, string t) {
    string x = n + "=" + t + "\n";
    if (llStringLength(t) > 700) x = n + "=" + llGetSubString(t, 0, 599) + "..." + llMD5String(t, 0) + "\n";
    if (llStringLength(zB) + llStringLength(x) > 900) zF();
    zB += x;
    if (zU) zF();
}
string zf(float f) {
    if (f != f) return "nan";
    string s = "";
    if (f < 0.0) { s = "-"; f = -f; }
    if (f == 0.0) { if (llGetSubString((string)f, 0, 0) == "-") return "-0"; return "0"; }
    if (f > 3.4028234e38) { if (f * 0.5 == f) return s + "inf"; }
    integer e = 0;
    while (f >= 16777216.0) { f = f * 0.5; ++e; }
    while (f < 8388608.0 && e > -149) { f = f * 2.0; --e; }
    return s + (string)((integer)f) + "p" + (string)e;
}
string zs(string s) { return (string)llStringLength(s) + "'" + llEscapeURL(s); }
string zv(vector v) { return "<" + zf(v.x) + "," + zf(v.y) + "," + zf(v.z) + ">"; }
string zr(rotation v) { return "<" + zf(v.x) + "," + zf(v.y) + "," + zf(v.z) + "," + zf(v.s) + ">"; }
string zl(list l) {
    integer n = llGetListLength(l); integer i; string o = "[";
    for (i = 0; i < n; ++i) {
        integer t = llGetListEntryType(l, i);
        if (i) o += "|";
        if (t == 1) o += "i" + (string)llList2Integer(l, i);
        else if (t == 2) o += "f" + zf(llList2Float(l, i));
        else if (t == 3) o += "s" + zs(llList2String(l, i));
        else if (t == 4) o += "k" + zs(llList2String(l, i));
        else if (t == 5) o += "v" + zv(llList2Vector(l, i));
        else if (t == 6) o += "r" + zr(llList2Rot(l, i));
        else o += "?" + (string)t;
    }
    return o + "]";
}
'''.strip()

WRAP = {'i': '(string)(%s)', 'f': 'zf(%s)', 's': 'zs(%s)', 'k': 'zs((string)(%s))',
        'v': 'zv(%s)', 'r': 'zr(%s)', 'l': 'zl(%s)'}


def num(m):
    s, a, e = m.group(1), int(m.group(2)), int(m.group(3))
    f = a * 2.0 ** e
    bits = struct.unpack('>I', struct.pack('>f', f))[0]
    return '%s%s{%08x}' % (s, repr(struct.unpack('>f', struct.pack('>f', f))[0]), bits)


def pretty(t):
    """The printed form made readable: floats decoded, strings unescaped."""
    t = re.sub(r"(-?)(\d+)p(-?\d+)", num, t)
    return re.sub(r"(\d+)'((?:[A-Za-z0-9]|%[0-9A-Fa-f]{2})*)",
                  lambda m: m.group(1) + ':' + ascii(urllib.parse.unquote(m.group(2), errors='backslashreplace')), t)


class Probe:
    def __init__(self, path):
        self.pre, self.cases = [], []
        block = False
        for ln, line in enumerate(open(path, encoding='utf-8'), 1):
            line = line.rstrip('\n')
            if block:
                if line.strip() == '}}}':
                    block = False
                else:
                    self.pre.append(line)
                continue
            if line.strip() == '{{{':
                block = True
                continue
            if not line.strip() or line.lstrip().startswith('#'):
                continue
            kind, _, rest = line.partition(' ')
            if kind == 'g':
                self.pre.append(rest)
            elif kind in WRAP:
                self.cases.append((kind, rest.strip(), ln))
            else:
                sys.exit('%s:%d: what is %r?' % (path, ln, kind))

    def source(self, ids, unbuf):
        """The script for these cases, and which source line holds which."""
        out = self.pre + HELPERS.split('\n')
        where, fns = {}, []
        for i in ids:
            kind, expr, _ = self.cases[i]
            stmts, sep, e = expr.rpartition(';;')
            fns.append('zc%d()' % i)
            where[len(out)] = i
            out.append('zc%d() { %s zO("%d", %s); }' % (i, stmts.strip(), i, WRAP[kind] % e.strip()))
        out.append('default { state_entry() { zU = %d; %s zF(); llOwnerSay("DONE"); } }'
                   % (unbuf, ' '.join(f + ';' for f in fns)))
        return '\n'.join(out) + '\n', where


EXTRA = []
STD = ['--std']


def run_sl(files, timeout):
    """Run the scripts in SL; per file, the text it said and any complaint."""
    return slregion.slrun(files, ['--timeout', timeout] + (EXTRA or ['-j', '8']))


def run_sim(sim, f):
    try:
        # --std: the probes are standard LSL, and SL knows no other.
        p = subprocess.run([sim] + STD + [f], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=15)
        return p.stdout.decode('utf-8', 'replace')
    except subprocess.TimeoutExpired as e:
        return (e.stdout or b'').decode('utf-8', 'replace') + 'TIMEOUT\n'


ERR_SL = re.compile(r'^\((\d+), (\d+)\) : ERROR : (.*)$', re.M)
ERR_SIM = re.compile(r':(\d+)(?::\d+)?:? (E\d+: .*|syntax error.*)$', re.M)


def collect(probe, ids, runner, tmp, per):
    """Results for the cases, by id.  runner(files) -> {file: text}."""
    res, tries = {}, {}
    work = [(ids[i:i + per], 0) for i in range(0, len(ids), per)]
    rnd = 0
    while work:
        rnd += 1
        files, info = [], {}
        for n, (chunk, unbuf) in enumerate(work):
            src, where = probe.source(chunk, unbuf)
            f = os.path.join(tmp, 'r%d_%d.lsl' % (rnd, n))
            open(f, 'w', encoding='utf-8').write(src)
            files.append(f)
            info[f] = (chunk, unbuf, where)
        work = []
        texts = runner(files)
        for f in files:
            chunk, unbuf, where = info[f]
            text = texts[f]
            errs = [(int(m.group(1)), m.group(3)) for m in ERR_SL.finditer(text)]
            errs = errs or [(int(m.group(1)) - 1, m.group(2)) for m in ERR_SIM.finditer(text)]
            if errs:
                # A bad case can upset the parser further on; blame the case.
                line, msg = next((e for e in errs if e[0] in where), errs[0])
                if line not in where:
                    if len(chunk) > 1:
                        h = len(chunk) // 2
                        work += [(chunk[:h], unbuf), (chunk[h:], unbuf)]
                    else:
                        res[chunk[0]] = 'REFUSED ' + msg
                    continue
                bad = where[line]
                res[bad] = 'REFUSED ' + msg
                rest = [i for i in chunk if i != bad]
                if rest:
                    work.append((rest, unbuf))
                continue
            if 'status 500' in text or 'slrun: ' not in text and 'run-time error' not in text and '=' not in text and 'DONE' not in text:
                # The compile service failed, or nothing came back: halve it.
                if len(chunk) > 1:
                    h = len(chunk) // 2
                    work += [(chunk[:h], unbuf), (chunk[h:], unbuf)]
                elif tries.setdefault(chunk[0], 0) < 1:
                    tries[chunk[0]] += 1
                    work.append((chunk, 1))
                else:
                    res[chunk[0]] = 'REFUSED (no compile) ' + ' / '.join(text.split('\n'))[:200]
                continue
            got = {}
            for l in text.split('\n'):
                m = re.match(r'(\d+)=(.*)$', l)
                if m:
                    got[int(m.group(1))] = m.group(2)
            left = [i for i in chunk if i not in got]
            if left and len(chunk) > 1 and 'Stack-Heap' in text:
                # The test script is too big; it says nothing about the case.
                h = len(chunk) // 2
                work += [(chunk[:h], unbuf), (chunk[h:], unbuf)]
                continue
            if left and 'did not say DONE' in text and tries.setdefault(left[0], 0) < 2:
                # Chat was lost, or the script starved: ask again.
                tries[left[0]] += 1
                res.update(got)
                work.append((left, unbuf))
                continue
            if not left:
                res.update(got)
            elif not unbuf:
                work.append((chunk, 1))
            else:
                res.update(got)
                note = [l for l in text.split('\n') if l and not re.match(r'\d+=', l) and l != 'DONE']
                res[left[0]] = 'HALT ' + ' / '.join(note)[:300]
                if left[1:]:
                    work.append((left[1:], 1))
    return res


def run_compiled(elslc, files, timeout, tmp=None):
    """Compile the scripts with elslc and run what comes out in SL.
    The output goes beside the script, or in the directory tmp."""
    r, out = {}, {}
    for f in files:
        p = subprocess.run(elslc + [f], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        msg = p.stderr.decode('utf-8', 'replace')
        if p.returncode or ERR_SIM.search(msg):
            r[f] = msg
        else:
            g = (os.path.join(tmp, os.path.basename(f)) if tmp else f)[:-4] + '.out.lsl'
            open(g, 'wb').write(p.stdout)
            out[g] = f
    # Batches of eight: slrun pads names over the whole set, and so do we.
    if out:
        for g, text in run_sl(list(out), timeout).items():
            # Lines in the output are not lines in the probe: have it halved.
            r[out[g]] = 'status 500 ' + text if ERR_SL.search(text) else text
    return r


def norm(t):
    if t.startswith('HALT'):
        return 'HALT'
    if t.startswith('REFUSED'):
        return 'REFUSED'
    return t


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--sim', default=os.environ.get('ELSLSIM', 'elslsim'))
    ap.add_argument('--all', action='store_true', help='print every case, not only the differences')
    ap.add_argument('--replay', action='store_true', help="use the answers kept from SL's last run")
    ap.add_argument('--elslc', help='elslc and its options: compare its output with the original, both in SL')
    ap.add_argument('--per', type=int, default=60, help='cases per script')
    ap.add_argument('--timeout', default="20s")
    ap.add_argument('--elsl', action='store_true', help='let elslsim read the source as eLSL (without --std)')
    ap.add_argument('files', nargs='+')
    ap.add_argument('--rez', action='store_true', help='run in a throwaway rezzed prim, not the worn objects')
    a = ap.parse_args()
    if a.elsl:
        STD.clear()
    if a.rez:
        EXTRA.append('--rez')  # one prim, so one script at a time
    bad = 0
    tmp = tempfile.mkdtemp(prefix='simdiff')
    whole = [f for f in a.files if f.endswith('.lsl')]
    if whole:
        if a.replay:
            whole = [f for f in whole if os.path.exists(f + '.sl')]
            sl = {f: open(f + '.sl', encoding='utf-8').read() for f in whole}
        else:
            sl = run_sl(whole, a.timeout)
            for f in whole:
                open(f + '.sl', 'w', encoding='utf-8').write(sl[f])
        if a.elslc:
            other, who = run_compiled(a.elslc.split(), whole, a.timeout, tmp), 'opt'
        else:
            other, who = {f: run_sim(a.sim, f) for f in whole}, 'sim'
        for f in whole:
            # slrun stops listening at DONE and does not show the debug channel.
            x, y = ([l for l in re.split(r'(?m)^DONE$', t[f])[0].rstrip('\n').split('\n')
                     if not l.startswith('[DEBUG] ')] for t in (sl, other))
            same = x == y
            y = y[:400]  # a script that never stops, or the comparison may not
            print('== %s: %s' % (f, 'same' if same else 'DIFFERENT'))
            if not same or a.all:
                bad += not same
                # A line missing on one side must not make all the rest differ.
                out = []
                for op, i1, i2, j1, j2 in difflib.SequenceMatcher(None, x, y, autojunk=False).get_opcodes():
                    if op == 'equal':
                        out += ['      ' + l for l in x[i1:i2] if a.all or len(x) < 40]
                    else:
                        out += ['  SL  ' + l for l in x[i1:i2]] + ['  %s ' % who + l for l in y[j1:j2]]
                print('\n'.join(out[:80] + ['  ...'] * (len(out) > 80)))
    for f in a.files:
        if f.endswith('.lsl'):
            continue
        probe = Probe(f)
        ids = list(range(len(probe.cases)))
        # The answer to a case depends on its text and on the shared globals.
        key = lambda i: '%s %s' % (probe.cases[i][0], probe.cases[i][1])
        if a.replay:
            kept = json.load(open(f + '.sl', encoding='utf-8'))
            if kept['pre'] != probe.pre:
                sys.exit('%s: the globals changed since %s.sl was recorded' % (f, f))
            ids = [i for i in ids if key(i) in kept['sl']]
            sl = {i: kept['sl'][key(i)] for i in ids}
        else:
            sl = collect(probe, ids, lambda fs: run_sl(fs, a.timeout), tmp, a.per)
            with open(f + '.sl', 'w', encoding='utf-8') as o:
                json.dump({'pre': probe.pre, 'sl': {key(i): sl[i] for i in ids}}, o, indent=0, ensure_ascii=True)
        if a.elslc:
            sim = collect(probe, ids, lambda fs: run_compiled(a.elslc.split(), fs, a.timeout), tmp, a.per)
        else:
            sim = collect(probe, ids, lambda fs: {x: run_sim(a.sim, x) for x in fs}, tmp, a.per)
        diff = [i for i in ids if norm(sl[i]) != norm(sim[i])]
        bad += len(diff)
        print('== %s: %d cases, %d different' % (f, len(ids), len(diff)))
        for i in ids:
            if i in diff or a.all:
                kind, expr, ln = probe.cases[i]
                print('%s:%d: %s %s' % (os.path.basename(f), ln, kind, expr))
                if i in diff:
                    print('    SL  %s\n    %s %s' % (pretty(sl[i]), 'opt' if a.elslc else 'sim', pretty(sim[i])))
                else:
                    print('        %s' % pretty(sl[i]))
    sys.exit(1 if bad else 0)


main()
