#!/usr/bin/env python3
"""slregion -- run scripts with slrun, and notice when the region changes under them.

    slregion.py [slrun options] FILE.lsl ...

Every script first says which region it is in and when that region started.  What
is about to run is written to runs/journal.jsonl, with a copy of each script,
BEFORE it is sent, so that a region that dies takes no record with it.  When an
avatar turns up in another region, or in the same one restarted, the scripts run
since it was last seen are kept in runs/changes/, listed in runs/changes.md, and
the run stops: whatever did it should not be sent again unasked.

runs/ is not for the repository.

SLRUN_GRID, a list of slrun options, says which slgod and avatar to use, and has to
be set: '--addr HOST:PORT -a PROFILE'.  Use the BETA grid (Aditi): some of the random
tests may upset a region.
"""
import datetime, hashlib, json, os, re, shutil, subprocess, sys, tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
RUNS = os.path.join(HERE, 'runs')
GRID = os.environ.get('SLRUN_GRID', '').split()
KEEP = 15 * 60  # a crash can follow its cause by some time: keep this much
TAG = ('llOwnerSay("@REGION " + llGetRegionName() + "|" + llGetEnv("region_start_time") + "|" + '
       'llKey2Name(llGetOwner())); ')


class RegionChanged(SystemExit):
    pass


def tag(text):
    """The script with the region said first thing in the default state."""
    m = re.search(r'^\s*default\b\s*\{', text, re.M)
    n = m and re.compile(r'\bstate_entry\s*\(\s*\)\s*\{').search(text, m.end())
    return text[:n.end()] + ' ' + TAG + text[n.end():] if n else text


def load(name, default):
    try:
        with open(os.path.join(RUNS, name), encoding='utf-8') as f:
            return json.load(f)
    except FileNotFoundError:
        return default


def journal():
    try:
        with open(os.path.join(RUNS, 'journal.jsonl'), encoding='utf-8') as f:
            return [json.loads(l) for l in f]
    except FileNotFoundError:
        return []


def slrun(files, options):
    """Like running slrun -v on files; returns {file: what it said}."""
    if not GRID:
        sys.exit("slregion: set SLRUN_GRID, as in '--addr HOST:PORT -a PROFILE'")
    os.makedirs(os.path.join(RUNS, 'scripts'), exist_ok=True)
    now = datetime.datetime.now()
    tmp = tempfile.mkdtemp(prefix='slregion')
    sent, kept = {}, []
    for i, f in enumerate(files):
        text = tag(open(f, encoding='utf-8').read())
        g = os.path.join(tmp, 's%04d.lsl' % i)  # equal lengths: no padding to undo
        open(g, 'w', encoding='utf-8').write(text)
        sent[g] = f
        h = hashlib.sha1(text.encode()).hexdigest()[:12]
        k = os.path.join(RUNS, 'scripts', h + '.lsl')
        if not os.path.exists(k):
            shutil.copy(g, k)
        kept.append([f, h])
    with open(os.path.join(RUNS, 'journal.jsonl'), 'a', encoding='utf-8') as j:
        j.write(json.dumps({'time': now.isoformat(timespec='seconds'), 'options': GRID + options, 'scripts': kept}) + '\n')
        j.flush()
        os.fsync(j.fileno())
    p = subprocess.run(['slrun', '-v'] + GRID + options + list(sent), stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    out = p.stdout.decode('utf-8', 'replace')
    said, cur, seen = {f: '' for f in files}, None, {}
    for line in out.split('\n'):
        g = line.split(':', 1)[0]
        if g in sent:
            cur, line = sent[g], line[len(g) + 2:]
        if line.startswith('@REGION '):
            region, start, who = line[8:].split('|')
            seen[' '.join(GRID) + ' ' + who] = [region, start]
        elif cur:
            said[cur] += line + '\n'
    shutil.rmtree(tmp)
    if not cur:
        said[files[0]] = 'slrun: ' + out
    check(seen, now)
    return said


def check(seen, now):
    last = load('last.json', {})
    moved = [(w, last[w][:2], seen[w]) for w in seen if w in last and last[w][:2] != seen[w]]
    for w in seen:
        last[w] = seen[w] + [now.isoformat(timespec='seconds')]
    if moved:
        stamp = datetime.datetime.now().strftime('%Y-%m-%d-%H%M%S')
        d = os.path.join(RUNS, 'changes', stamp)
        os.makedirs(d, exist_ok=True)
        recent = [e for e in journal() if (now - datetime.datetime.fromisoformat(e['time'])).total_seconds() <= KEEP]
        with open(os.path.join(RUNS, 'changes.md'), 'a', encoding='utf-8') as f:
            f.write('\n## %s\n\n' % stamp)
            for w, a, b in moved:
                f.write('- %s: %s (started %s) -> %s (started %s)\n' % (w, a[0], a[1], b[0], b[1]))
            f.write('\nRun in the %d minutes before, oldest first; copies are in changes/%s/.\n\n' % (KEEP // 60, stamp))
            for e in recent:
                f.write('- %s: %s\n' % (e['time'][11:], ', '.join('%s (%s)' % (os.path.basename(n), h) for n, h in e['scripts'])))
                for n, h in e['scripts']:
                    shutil.copy(os.path.join(RUNS, 'scripts', h + '.lsl'), d)
    with open(os.path.join(RUNS, 'last.json'), 'w', encoding='utf-8') as f:
        json.dump(last, f, indent=1)
    if moved:
        raise RegionChanged('REGION CHANGED: %s.  What ran before is in %s' % (
            '; '.join('%s: %s -> %s' % (w, a, b) for w, a, b in moved), os.path.join(RUNS, 'changes.md')))


if __name__ == '__main__':
    a = sys.argv[1:]
    fs = [x for x in a if x.endswith('.lsl')]
    for name, text in slrun(fs, [x for x in a if not x.endswith('.lsl')]).items():
        for l in text.rstrip('\n').split('\n'):
            print('%s: %s' % (os.path.basename(name), l) if len(fs) > 1 else l)
