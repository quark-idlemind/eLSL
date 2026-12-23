#!/usr/bin/env python3
"""casediff -- run the compiler's RESULT tests in Second Life and in elslsim.

    go run ./cases DIR ../../script/test_cases/test*
    casediff.py --elslc PATH --sim PATH [--noopt] DIR

Each case is compiled, and the text elslc emits is run on both sides and what it
says compared.  Cases that call anything not in SAFE below are left out, because
the scripts run inside objects that are worn.
"""
import argparse, collections, os, re, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor
import slregion

SAFE = set('''llOwnerSay llList2CSV llGetListLength llList2String llListSort llOrd llDumpList2String llChar
llList2Integer llGetUnixTime llStringLength llGetListEntryType llAtan2 llList2Float llGetSubString llGetOwner llFrand
llPow llListReplaceList llGetStartParameter llDeleteSubString llListInsertList llGetPos llAbs llFabs llRound llModPow
llToUpper llListFindList llDeleteSubList llSubStringIndex llList2Vector llList2List llJsonSetValue llInsertString
llGetTime llSqrt llList2Json llGetKey llEuler2Rot llAsin llToLower llCeil llVecNorm llTan llStringToBase64 llSin
llSetTimerEvent llRotBetween llRot2Axis llRot2Angle llResetTime llListStatistics llList2Key llJson2List llFloor llCos
llVecMag llRot2Up llRot2Left llRot2Fwd llParseString2List llLog10 llLog llList2Rot llList2ListStrided llJsonGetValue
llGetScale llGetRot llGetObjectDesc llEscapeURL llCSV2List llAxes2Rot llAngleBetween llAcos llMessageLinked llSleep
llReplaceSubString llStringTrim llParseStringKeepNulls llBase64ToString llIntegerToBase64 llBase64ToInteger llMD5String
llJsonValueType llListFindStrided llListFindListNext llList2ListSlice llUnescapeURL llVecDist llAxisAngle2Rot
llRot2Euler llHash llResetScript llLinksetDataRead'''.split())
MARK = 'llMessageLinked(-4, 987654, "", ""); '
HANDLER = 'link_message(integer zA, integer zB, string zC, key zD) { if (zB == 987654) llOwnerSay("DONE"); }\n'


def helpers(text):
    """The tests call _new_integer(n) and its like, which only elslsim knows."""
    return ''.join('%s _new_%s(%s x) { return x; }\n' % (t, t, t) for t in
                   ('integer', 'float', 'string', 'key', 'vector', 'quaternion', 'list') if '_new_%s(' % t in text and not re.search(r'^\w+ _new_%s\(' % t, text, re.M))


def finish(text):
    """Have the script say DONE once state_entry is over, where that is simple."""
    if re.search(r'\bllMessageLinked|link_message|timer\(|\bstate \w|llResetScript', text.split('default', 1)[-1]) or 'llMessageLinked' in text:
        return text
    m = re.search(r'^default\s*\{', text, re.M)
    n = m and re.compile(r'\bstate_entry\(\)\s*\{').search(text, m.end())
    if not n:
        return text
    return text[:m.end()] + '\n' + HANDLER + text[m.end():n.end()] + ' ' + MARK + text[n.end():]


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--elslc', default='elslc')
    ap.add_argument('--sim', default='elslsim')
    ap.add_argument('--noopt', action='store_true')
    ap.add_argument('--timeout', default='12s')
    ap.add_argument('--batch', type=int, default=80)
    ap.add_argument('--only', help='run only the cases whose name matches this pattern')
    ap.add_argument('dir')
    a = ap.parse_args()
    tmp = tempfile.mkdtemp(prefix='casediff')
    files, skip = [], collections.Counter()

    def build(name):
        src = os.path.join(a.dir, name)
        p = subprocess.run([a.elslc, '--norc'] + (['--noopt'] if a.noopt else []) + [src], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        return name, p.returncode, p.stdout.decode('utf-8', 'replace')

    names = sorted(n for n in os.listdir(a.dir) if n.endswith('.elsl') and (not a.only or re.search(a.only, n)))
    with ThreadPoolExecutor(8) as ex:
        built = list(ex.map(build, names))
    for name, rc, text in built:
        if rc or not text.strip():
            skip['did not compile'] += 1
            continue
        if set(re.findall(r'\bll[A-Z]\w*', text)) - SAFE:
            skip['not safe to run in a worn object'] += 1
            continue
        f = os.path.join(tmp, name[:-5] + '.lsl')
        text = finish(text)
        if helpers(text):
            open(f + '.sim', 'w', encoding='utf-8').write(text)
            text = helpers(text) + text
        open(f, 'w', encoding='utf-8').write(text)
        files.append(f)
    print('%d cases, skipped %s' % (len(files), dict(skip)))
    clean = lambda t: '\n'.join(l for l in t.replace('\r', '').split('\n') if l != 'DONE' and not l.startswith('[DEBUG]')).strip()
    bad = 0
    for i in range(0, len(files), a.batch):
        some = files[i:i + a.batch]
        said = slregion.slrun(some, ['-j', '8', '--timeout', a.timeout])
        for f in some:
            q = subprocess.run([a.sim, '--std', f + '.sim' if os.path.exists(f + '.sim') else f], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=60)
            x, y = clean(said[f]), clean(q.stdout.decode('utf-8', 'replace'))
            x = '\n'.join(l for l in x.split('\n') if 'did not say DONE' not in l).strip()
            if x != y:
                bad += 1
                print('== %s\n  SL  %r\n  sim %r' % (os.path.basename(f), x[:500], y[:500]))
                sys.stdout.flush()
    print('%d of %d differ; the scripts are in %s' % (bad, len(files), tmp))


main()
