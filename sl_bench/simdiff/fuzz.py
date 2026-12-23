#!/usr/bin/env python3
"""Random calls of the pure built-ins, as a .probe file on stdout.

    fuzz.py GROUP SEED COUNT

GROUP is one of the functions named g_* below: str, list, sort, find, parse,
json, jsonset, math, rot, enc, conv, stat.
"""
import random, sys

R = random.Random()
c = R.choice


def q(s):
    return '"' + s.replace('\\', '\\\\').replace('"', '\\"').replace('\n', '\\n') + '"'


def anystr():
    a = c(['abc', 'aab ', 'a,b;c', 'Aa1 ', 'xyz<>', 'é日𝄞a', '"\\n[]{}:', 'ab'])
    return ''.join(c(a) for _ in range(c([0, 1, 2, 3, 5, 8, 13])))


def flt():
    return c(['0.0', '1.0', '-1.0', '0.5', '-0.5', '2.5', '-2.5', '3.14159', '100.25', '-0.001', '1e10', '1e-10', '1.5', '7.0', '0.1', '-0.0',
              '%.4f' % R.uniform(-10, 10), '%.6g' % R.uniform(-1e6, 1e6), '%.7g' % (R.uniform(-1, 1) * 10 ** R.randint(-20, 20))])


def flit():
    f = flt()
    return f if any(x in f for x in '.e') else f + '.0'


def vec():
    return '<%s, %s, %s>' % (flit(), flit(), flit())


def rot():
    return '<%s, %s, %s, %s>' % (flit(), flit(), flit(), flit())


def key():
    return c(['NULL_KEY', '(key)"12345678-1234-1234-1234-123456789abc"', '(key)"12345678-1234-1234-1234-123456789ABC"', '(key)"abc"', '(key)""', '(key)"1"'])


def small():
    return str(c([0, 1, 2, 3, 4, 5, -1, -2, -3, -4, 0, 1, -1, 10, -10]))


def integ():
    return str(c([0, 1, -1, 2, 3, 5, 7, -7, 100, 65535, 2147483647, -2147483648, R.randint(-2**31, 2**31 - 1), R.randint(-9, 9)]))


def numstr():
    return c(['1', '2', '10', '-3', '1.5', '0x10', 'abc', '', ' 7', '1e2', 'true', '<1,2,3>', '<0,0,0,1>', '12345678-1234-1234-1234-123456789abc'])


def elem(kinds='ifskvr'):
    k = c(kinds)
    return {'i': integ, 'f': flit, 's': lambda: q(c([anystr(), numstr()])), 'k': key, 'v': vec, 'r': rot, 'j': small,
            'n': lambda: q(c('abcABC')), 'z': lambda: q(c(['a', 'b', 'B', 'é', 'aa', 'ab', 'Z', '_', '1', '10', '2', '', ' ', 'á', 'a b', 'a-b', 'ab-']))}[k]()


def lst(kinds='ifskvr', n=None):
    if n is None:
        n = c([0, 1, 2, 3, 4, 5, 6, 7])
    return '[' + ', '.join(elem(kinds) for _ in range(n)) + ']'


def g_str():
    s = q(anystr())
    return c([
        lambda: 's llGetSubString(%s, %s, %s)' % (s, small(), small()),
        lambda: 's llDeleteSubString(%s, %s, %s)' % (s, small(), small()),
        lambda: 's llInsertString(%s, %s, %s)' % (s, small(), q(anystr())),
        lambda: 'i llSubStringIndex(%s, %s)' % (s, q(anystr()[:2])),
        lambda: 's llReplaceSubString(%s, %s, %s, %s)' % (s, q(anystr()[:2]), q(anystr()[:2]), small()),
        lambda: 's llStringTrim(%s, %s)' % (q(c(['', ' ', '  \n', '\t']) + anystr() + c(['', ' ', '\n '])), c(['STRING_TRIM', 'STRING_TRIM_HEAD', 'STRING_TRIM_TAIL', '0', '4', '7'])),
        lambda: 's llToUpper(%s)' % s,
        lambda: 's llToLower(%s)' % s,
        lambda: 'i llOrd(%s, %s)' % (s, small()),
        lambda: 'i llHash(%s)' % s,
        lambda: 'l [%s == %s, %s != %s, %s + %s, llStringLength(%s)]' % (s, q(anystr()), s, q(anystr()), s, q(anystr()), s),
    ])()


def g_list():
    l = lst()
    return c([
        lambda: 'l llList2List(%s, %s, %s)' % (l, small(), small()),
        lambda: 'l llDeleteSubList(%s, %s, %s)' % (l, small(), small()),
        lambda: 'l llListInsertList(%s, %s, %s)' % (l, lst(n=2), small()),
        lambda: 'l llListReplaceList(%s, %s, %s, %s)' % (l, lst(n=c([0, 1, 2])), small(), small()),
        lambda: 'l llList2ListStrided(%s, %s, %s, %s)' % (lst('j', 9), small(), small(), small()),
        lambda: 'l llList2ListSlice(%s, %s, %s, %s, %s)' % (lst('j', 9), small(), small(), small(), small()),
        lambda: 'l list a = %s; integer n = %s; ;; [llList2Integer(a, n), llList2Float(a, n), llList2String(a, n), llList2Key(a, n), llList2Vector(a, n), llList2Rot(a, n), llGetListEntryType(a, n)]' % (l, small()),
        lambda: 's llList2CSV(%s)' % l,
        lambda: 's llDumpList2String(%s, %s)' % (l, q(c(['', ',', '|', ', ']))),
        lambda: 's (string)%s' % l,
        lambda: 'l list a = %s; list b = %s; ;; [a == b, a != b] + a + b' % (l, lst()),
    ])()


def g_sort():
    k = c(['j', 'f', 'z', 'z', 'n', 'k', 'v', 'jf', 'jz', 'zk', 'jfzkv', 'r'])
    n = c([2, 3, 4, 5, 6, 8, 9, 12])
    return c([
        lambda: 'l llListSort(%s, %s, %s)' % (lst(k, n), c(['1', '1', '1', '2', '3', '0', '-1']), c(['TRUE', 'FALSE', '2'])),
        lambda: 'l llListSortStrided(%s, %s, %s, %s)' % (lst(k, n), c(['1', '2', '2', '3', '0']), c(['0', '1', '2', '-1', '-2', '5']), c(['TRUE', 'FALSE'])),
    ])()


def g_find():
    k = c(['j', 'n', 'ifskvr', 'jnk'])
    a = lst(k, c([0, 1, 3, 6, 9]))
    if R.random() < .5 and a != '[]':
        parts = [elem(k) for _ in range(c([3, 6, 9]))]
        a = '[' + ', '.join(parts) + ']'
        i = R.randrange(len(parts))
        b = '[' + ', '.join(parts[i:i + c([1, 1, 2])]) + ']'
    else:
        b = lst(k, c([0, 1, 2]))
    return c([
        lambda: 'i llListFindList(%s, %s)' % (a, b),
        lambda: 'i llListFindListNext(%s, %s, %s)' % (a, b, small()),
        lambda: 'i llListFindStrided(%s, %s, %s, %s, %s)' % (a, b, small(), small(), small()),
    ])()


def g_parse():
    a = c(['a,b;c', 'ab', 'a,b', '=-=a', 'a b  c', '<,>'])
    s = q(''.join(c(a) for _ in range(c([0, 1, 3, 6, 10, 14]))))
    def seps():
        return '[' + ', '.join(c([lambda: q(''.join(c(a) for _ in range(c([0, 1, 1, 1, 2, 3])))), lambda: c(['1', '1.0', '" "'])])() if R.random() < .1 else q(''.join(c(a) for _ in range(c([0, 1, 1, 1, 2, 3])))) for _ in range(c([0, 1, 1, 2, 3, 9]))) + ']'
    csv = q(''.join(c(['a', 'b', ',', ',', ' ', '<', '>', '"', '1', '\n', '\\']) for _ in range(c([0, 1, 4, 8, 14]))))
    return c([
        lambda: 'l llParseString2List(%s, %s, %s)' % (s, seps(), seps()),
        lambda: 'l llParseStringKeepNulls(%s, %s, %s)' % (s, seps(), seps()),
        lambda: 'l llCSV2List(%s)' % csv,
    ])()


def jval(d=0):
    k = R.random()
    if d > 2 or k < .5:
        return c(['1', '-2', '1.5', '1e3', '-0', '0', '01', 'true', 'false', 'null', '"a"', '""', '"b c"', '"\\"x\\""', '"\\n"', '"\\u0041"', '"é"', '1.0', '1E+2', '0.1000', 'TRUE', 'abc', '12345678901', '"1"', '"true"', '"[1]"', '"a/b"', '"\\/"'])
    sp = c(['', '', ' '])
    if k < .75:
        return '[' + sp + (',' + sp).join(jval(d + 1) for _ in range(c([0, 1, 2, 3]))) + ']'
    return '{' + sp + (sp + ',').join('"%s"%s:%s' % (c('abc') + c(['', '', 'x', ' ']), sp, jval(d + 1)) for _ in range(c([0, 1, 2, 3]))) + '}'


def jtext():
    s = jval()
    if R.random() < .15:
        i = R.randrange(len(s) + 1)
        s = s[:i] + c(['', ',', ']', '}', '"', ' ', 'x']) + s[i + 1:]
    if R.random() < .1:
        s = c([' ', '\n']) + s + c([' ', '', '\n'])
    return q(s)


def jpath():
    return '[' + ', '.join(c(['0', '1', '2', '"a"', '"b"', '"c"', '-1', '3', '"0"', '1.0', '"zz"', 'JSON_APPEND']) for _ in range(c([0, 1, 1, 1, 2, 2, 3]))) + ']'


def g_json():
    return c([
        lambda: 'l llJson2List(%s)' % jtext(),
        lambda: 's llJsonGetValue(%s, %s)' % (jtext(), jpath()),
        lambda: 's llJsonValueType(%s, %s)' % (jtext(), jpath()),
        lambda: 's llList2Json(JSON_ARRAY, %s)' % lst(),
        lambda: 's llList2Json(JSON_ARRAY, [%s, %s])' % (jtext(), c(['JSON_TRUE', 'JSON_NULL', 'JSON_FALSE', 'JSON_INVALID', 'JSON_DELETE', 'JSON_ARRAY', '"true"', '" "', '" 1"', '"1 "'])),
        lambda: 's llList2Json(JSON_OBJECT, [%s])' % ', '.join(c(['"a"', '"b"', '1', '1.5', '"a b"', '""', '<1,2,3>', 'NULL_KEY']) + ', ' + elem() for _ in range(c([0, 1, 2, 3]))),
    ])()


def g_jsonset():
    v = c([jtext, lambda: q(anystr()), lambda: c(['JSON_TRUE', 'JSON_FALSE', 'JSON_NULL', 'JSON_DELETE', 'JSON_INVALID', '""', '"5"', '"1.50"', '"01"', '" 5"', '"5 "', '"nul"'])])()
    return 's llJsonSetValue(%s, %s, %s)' % (jtext(), jpath(), v)


def g_math():
    a, b = flit(), flit()
    f1 = c(['llSin', 'llCos', 'llTan', 'llAsin', 'llAcos', 'llSqrt', 'llLog', 'llLog10', 'llFabs'])
    return c([
        lambda: 'f float a = %s; ;; %s(a)' % (a, f1),
        lambda: 'f float a = %s; float b = %s; ;; %s(a, b)' % (a, b, c(['llAtan2', 'llPow'])),
        lambda: 'i float a = %s; ;; %s(a)' % (a, c(['llRound', 'llFloor', 'llCeil'])),
        lambda: 'i llModPow(%s, %s, %s)' % (integ(), integ(), integ()),
        lambda: 'i llAbs(%s)' % integ(),
        lambda: 'l vector a = %s; vector b = %s; ;; [llVecMag(a), llVecNorm(a), llVecDist(a, b), a * b, a %% b, a + b, a - b, -a]' % (vec(), vec()),
        lambda: 'l vector a = %s; float b = %s; ;; [a * b, b * a]' % (vec(), b),
        lambda: 'v vector a = %s; float b = %s; ;; a / b' % (vec(), b),
        lambda: 'l float a = %s; float b = %s; float d = %s; ;; [a + b * d, (a + b) * d - a, a * b - b * d, a * a + b * b, (integer)(a * b), (string)(a * b)]' % (a, b, flit()),
        lambda: 'l vector a = %s; ;; [llLinear2sRGB(a), llsRGB2Linear(a)]' % vec(),
        lambda: 'v vector a = <%.4f, %.4f, %.4f>; ;; %s(a)' % (R.random(), R.random(), R.random(), c(['llLinear2sRGB', 'llsRGB2Linear'])),
    ])()


def g_rot():
    a, b, v, w = rot(), rot(), vec(), vec()
    e = '<%.5f, %.5f, %.5f>' % tuple(R.uniform(-7, 7) for _ in range(3))
    unit = 'rotation a = llEuler2Rot(%s); rotation b = llEuler2Rot(<%.5f, %.5f, %.5f>); ' % ((e,) + tuple(R.uniform(-7, 7) for _ in range(3)))
    any_ = 'rotation a = %s; rotation b = %s; ' % (a, b)
    d = c([unit, unit, any_])
    return c([
        lambda: 'l %s;; [a, a * b, a / b, a + b, a - b, -a, a == b]' % d,
        lambda: 'l %svector v = %s; ;; [v * a, v / a]' % (d, v),
        lambda: 'l %s;; [llRot2Fwd(a), llRot2Left(a), llRot2Up(a)]' % d,
        lambda: 'l %s;; [llRot2Euler(a), llRot2Angle(a), llRot2Axis(a)]' % d,
        lambda: 'f %s;; llAngleBetween(a, b)' % d,
        lambda: 'r llAxisAngle2Rot(%s, %s)' % (v, flit()),
        lambda: 'r llRotBetween(%s, %s)' % (v, w),
        lambda: 'r %s;; llAxes2Rot(llRot2Fwd(a), llRot2Left(a), llRot2Up(a))' % d,
        lambda: 'r llAxes2Rot(%s, %s, %s)' % (v, w, vec()),
        lambda: 'l %s;; [(string)a, (string)(a * b)]' % d,
    ])()


def g_enc():
    s = q(anystr())
    b = q(c([''.join(c('ABCabc019+/=') for _ in range(c([0, 1, 2, 3, 4, 5, 6, 7, 8, 12]))), ''.join(c('ABCabc019+/= -_\n') for _ in range(8))]))
    u = q(''.join(c(['a', '%20', '%', '%4', '%C3%A9', '%c3', '%00', '+', ' ', 'z', '%zz', 'é', '%25', '%F0%9D%84%9E', '%0A']) for _ in range(c([0, 1, 2, 4, 6]))))
    return c([
        lambda: 's llStringToBase64(%s)' % s,
        lambda: 's llBase64ToString(%s)' % b,
        lambda: 's llBase64ToString(llStringToBase64(%s))' % s,
        lambda: 's llEscapeURL(%s)' % s,
        lambda: 's llUnescapeURL(%s)' % u,
        lambda: 's llIntegerToBase64(%s)' % integ(),
        lambda: 'i llBase64ToInteger(%s)' % b,
        lambda: 'i llBase64ToInteger(llIntegerToBase64(%s))' % integ(),
        lambda: 's llXorBase64(%s, %s)' % (b, q(''.join(c('ABCabc01') for _ in range(4)))),
        lambda: 's llXorBase64(llStringToBase64(%s), llStringToBase64(%s))' % (s, q(anystr())),
        lambda: 's llXorBase64Strings(llStringToBase64(%s), llStringToBase64(%s))' % (s, q(anystr())),
        lambda: 's llXorBase64StringsCorrect(llStringToBase64(%s), llStringToBase64(%s))' % (s, q(anystr())),
        lambda: 's llMD5String(%s, %s)' % (s, integ()),
        lambda: 's llSHA1String(%s)' % s,
        lambda: 's llSHA256String(%s)' % s,
        lambda: 's llComputeHash(%s, %s)' % (s, c(['"md5"', '"sha1"', '"sha224"', '"sha256"', '"sha384"', '"sha512"', '"md5_sha1"'])),
        lambda: 's llHMAC(%s, %s, %s)' % (q(anystr() + 'k'), s, c(['"md5"', '"sha1"', '"sha224"', '"sha256"', '"sha384"', '"sha512"'])),
        lambda: 's llChar(%s)' % c(['1', '9', '10', '13', '31', '32', '127', '128', '160', '233', '8232', '65279', '55296', '65534', '65536', '119070', '1114111', '1114112', '-1', '2147483647']),
    ])()


def g_stat():
    l = lst(c(['j', 'f', 'jf', 'jfz', 'i', 'jfzkvr']))
    return 'f llListStatistics(%s, %s)' % (c(['LIST_STAT_RANGE', 'LIST_STAT_MIN', 'LIST_STAT_MAX', 'LIST_STAT_MEAN', 'LIST_STAT_MEDIAN', 'LIST_STAT_STD_DEV', 'LIST_STAT_SUM', 'LIST_STAT_SUM_SQUARES', 'LIST_STAT_NUM_COUNT', 'LIST_STAT_GEOMETRIC_MEAN', '9', '-1', '100']), l)


def g_mix():
    return globals()['g_' + c(['str', 'list', 'sort', 'find', 'parse', 'json', 'jsonset', 'math', 'rot', 'enc', 'stat'])]()


# A simulator died four times shortly after random string calls (see
# runs/changes.md); do not send these to SL without asking.
ASK = ('str', 'mix')


def main():
    group, seed, count = sys.argv[1], sys.argv[2], int(sys.argv[3])
    if group in ASK and '--asked' not in sys.argv:
        sys.exit('fuzz.py: %s may crash a simulator; see runs/changes.md, and add --asked if it is agreed' % group)
    R.seed(group + seed)
    print('# fuzz.py %s %s %d' % (group, seed, count))
    for _ in range(count):
        print(globals()['g_' + group]())


main()
