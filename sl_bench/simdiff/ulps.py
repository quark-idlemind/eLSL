#!/usr/bin/env python3
"""ulps.py OUTPUT -- sum up the float differences simdiff printed, by function or operator.

For each: how many cases differ, and the largest distance in units in the last
place; a difference that is not a small one is shown."""
import re, sys
def key(e):
    e = e.split(';;')[-1]
    m = re.findall(r'll\w+', e)
    if m: return ' '.join(sorted(set(m)))
    m = re.search(r' ([-+*/%]=?) ', e)
    return 'operator ' + (m.group(1) if m else e)
def order(h):
    v = int(h, 16)
    return v if v < 0x80000000 else 0x80000000 - v
rows, lines = {}, open(sys.argv[1], encoding='utf-8').read().split('\n')
for i, l in enumerate(lines):
    if l.startswith('    SL  ') and i + 1 < len(lines):
        a, b = l[8:], re.sub(r'^    (sim|opt) ', '', lines[i + 1])
        x, y = re.findall(r'\{(\w{8})\}', a), re.findall(r'\{(\w{8})\}', b)
        same = re.sub(r'-?[\d.e+-]+\{\w+\}', 'F', a) == re.sub(r'-?[\d.e+-]+\{\w+\}', 'F', b)
        d = max([abs(order(p) - order(q)) for p, q in zip(x, y)] or [0]) if same and len(x) == len(y) else -1
        k = key(lines[i - 1]); t = re.match(r'\S+: (\w)', lines[i - 1])
        rows.setdefault((k, t.group(1) if t else ''), []).append((d, lines[i - 1], a, b))
for k in sorted(rows):
    r = rows[k]; big = [x for x in r if x[0] < 0 or x[0] > 8]
    print('%-34s %s %3d differ, max ulps %s, not small: %d' % (k + (len(r), max(x[0] for x in r), len(big))))
    for x in big[:3]: print('      %s\n        SL  %s\n        sim %s' % (x[1][:170], x[2][:150], x[3][:150]))
