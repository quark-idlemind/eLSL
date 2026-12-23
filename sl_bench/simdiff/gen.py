#!/usr/bin/env python3
"""Write the generated probe files into probes/gen-*.probe."""
import itertools, os
D = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'probes')

INT = ['0', '1', '-1', '7', '-7', '2147483647', '-2147483648', '16777217', '65536', '33']
FLT = ['0.0', '-0.0', '1.0', '-1.5', '0.1', '3.0e38', '1.0e-40', '16777217.0', '(float)"inf"', '(float)"nan"', '1.0e10']


def w(name, lines, pre=()):
    with open(os.path.join(D, 'gen-' + name + '.probe'), 'w') as f:
        f.write('# Written by gen.py.\n')
        for p in pre:
            f.write('g ' + p + '\n')
        f.write('\n'.join(lines) + '\n')


# Operators.  The operands go through locals, so nothing can be folded.
L = []
for a, b in itertools.product(INT, INT):
    e = 'integer a = %s; integer b = %s; ;; ' % (a, b)
    ops = ['+', '-', '*', '<<', '>>', '&', '|', '^', '<', '<=', '==', '&&', '||']
    if b != '0':
        ops += ['/', '%']
    L.append('l ' + e + '[' + ', '.join('a %s b' % o for o in ops) + ']')
w('int', L)
L = []
for a, b in itertools.product(FLT, FLT):
    e = 'float a = %s; float b = %s; ;; ' % (a, b)
    L.append('l ' + e + '[' + ', '.join('a %s b' % o for o in ['+', '-', '*', '<', '<=', '>', '>=', '==', '!=', '&&', '||'] if o not in ('&&', '||')) + ']')
    L.append('f ' + e + 'a / b')
for a, b in itertools.product(INT, FLT):
    e = 'integer a = %s; float b = %s; ;; ' % (a, b)
    L.append('l ' + e + '[' + ', '.join('a %s b' % o for o in ['+', '-', '*', '<', '<=', '>', '>=', '==', '!=']) + ', ' + ', '.join('b %s a' % o for o in ['-', '<', '<=', '>', '>=', '==']) + ']')
    L.append('f ' + e + 'a / b')
    L.append('f ' + e + 'b / a')
w('float', L)

# Casts.
STR = ['', ' ', '0', '1', '-1', '+1', '+-1', '- 1', ' 12', '12 ', '12abc', 'abc', '0x', '0x1F', '0X1f', '-0x1F', ' 0x1F',
       '0xFFFFFFFF', '0x1FFFFFFFF', '0xg', '2147483647', '2147483648', '4294967295', '4294967296', '-2147483648', '-2147483649',
       '99999999999999999999', '1.5', '-1.5', '.5', '-.5', '5.', '.', '1e3', '1E3', '1e', '1e+', '1e-3', '1e400', '-1e400', '1e-50',
       'inf', 'INF', '-inf', '+inf', 'infinity', 'infinit', 'nan', '-nan', 'NaN', 'nan(1)', '0x1p3', '0x1.8p1', '0x.8', '1,000', '1_000',
       '3.4028236e38', '16777217', '0.1', '1.17549435e-38', '1e-45', '\\n5', '\\t5', '\\"5\\"', '1 2', '--1', '00012', '1.2.3', '1f', '1e3e3',
       '٣', '1٣', '\u00a05', '\u20035']
VEC = ['<1,2,3>', '<1, 2, 3>', '< 1 , 2 , 3 >', ' <1,2,3>', '<1,2,3> ', '<1,2,3>x', '1,2,3', '<1,2>', '<1,2,3,4>', '<1,2,3', '<1 2 3>',
       '<a,b,c>', '<1,b,3>', '<,,>', '<1e1,2.5,-3>', '<0x10,2,3>', '<inf,nan,-inf>', '<1,2,3,>', '<<1,2,3>>', '<1.,.2,+3>', '<1\\n,2,3>', '<1,2,3,4,5>',
       '<1;2;3>', '<1,2,3)', '(1,2,3)', '<1x,2,3>', '<1,2x,3>', '<1,2,3x>', '<1, 2, 3 , 4>', '< 1, 2, 3, 4>', '<1,2,3,4', '<1,2,3,4x>', '<1,2,3,x>', '<>', '<']
L = []
for s in STR:
    L.append('l string a = "%s"; ;; [(integer)a, (float)a, (vector)a, (rotation)a]' % s)
    L.append('l list a = ["%s"]; ;; [llList2Integer(a, 0), llList2Float(a, 0), llList2Key(a, 0)]' % s)
for s in VEC:
    L.append('l string a = "%s"; ;; [(vector)a, (rotation)a, (integer)a, (float)a]' % s)
    L.append('l list a = ["%s"]; ;; [llList2Vector(a, 0), llList2Rot(a, 0)]' % s)
for f in FLT + ['2147483520.0', '-2147483648.0', '-2147483904.0', '0.99999997', '-0.5', '1234567.0', '12345678.0', '123456789.0', '0.0000001', '0.0000005', '0.00000051',
                '1.0e-5', '9.9999995', '9999999.5', '0.9999999', '1e20', '1.5e38', '0.5', '2.5', '100000.05', '1.0000005', '-0.0000001', '33554432.0', '8388609.0', '0.12345678', '1234.5678', '99999.995', '999999.94', '(float)"-inf"']:
    L.append('l float a = %s; ;; [(integer)a, (string)a, (string)<a, a, a>, (string)<a, a, a, a>, (string)[a], (string)[<a,a,a>], a]' % f)
    L.append('l list a = [%s]; ;; [llList2Integer(a, 0), llList2String(a, 0), llList2CSV(a), llDumpList2String(a, "|"), llList2Json(JSON_ARRAY, a)]' % f)
    L.append('l list a = [<%s, 1, 2>]; ;; [llList2String(a, 0), llList2CSV(a), llDumpList2String(a, "|"), llList2Json(JSON_ARRAY, a)]' % f)
for i in INT:
    L.append('l integer a = %s; ;; [(string)a, (float)a, (string)((float)a), (string)[a]]' % i)
w('cast', L)

# Truth of every type, in if, while, !, && and ||.
L = []
T = {'integer': ['0', '1', '-1', '-2147483648'], 'float': ['0.0', '-0.0', '1.0e-45', '(float)"nan"', '1.0'],
     'string': ['""', '"0"', '" "', 'llChar(0)'], 'vector': ['<0,0,0>', '<-0.0,0,0>', '<0,0,1e-45>', '<(float)"nan",0,0>'],
     'rotation': ['<0,0,0,1>', '<0,0,0,0>', '<-0.0,0,0,1>', '<0,0,0,-1>', '<0,0,0,(float)"nan">'], 'list': ['[]', '[0]', '[""]'],
     'key': ['""', '"abc"', 'NULL_KEY', '"00000000-0000-0000-0000-000000000001"', '"12345678-1234-1234-1234-123456789ABC"',
             '"12345678-1234-1234-1234-123456789abcd"', '"123456781234123412341234567890ab"', '" 2345678-1234-1234-1234-123456789abc"', '"{2345678-1234-1234-1234-123456789ab}"']}
for t, vs in T.items():
    for v in vs:
        L.append('i %s a = %s; integer r; if (a) r = 1; else r = 2; ;; r' % (t, v))
        L.append('i %s a = %s; integer r; while (a) { r++; if (r > 2) jump out; } @out; ;; r' % (t, v))
        L.append('i %s a = %s; integer r; do { r++; if (r > 2) jump out; } while (a); @out; ;; r' % (t, v))
        L.append('i %s a = %s; integer r; for (; a; r++) if (r > 2) jump out; @out; ;; r' % (t, v))
w('truth', L)
