// optimizer-test.lsl
//
// Runtime test suite for the eLSL optimizer.
// Compile with lslparse and drop the output into a Second Life object.
// Rez the object or reset the script to run.
//
// Every test that fires emits a PASS or FAIL line.
// Negative-index tests mark code that must NEVER execute.
// At the end, missing tests (result() never called) are reported.
//
// Expected final output:
//     All 42 tests passed!

#pragma enhanced

// ── bookkeeping ────────────────────────────────────────────────────────────

const wantPass = 42;

int gotPass;
list failures;

// Bit N of passedBits0 = test N ran      (N in 0..31)
// Bit N of passedBits1 = test (N+32) ran (N in 0..9)
int passedBits0;
int passedBits1;

// Record one test outcome.
//   index >= 0 : a positive test; bit is set in the appropriate bitfield
//   index <  0 : a sentinel for code that must never be reached
result(int index, int pass, string msg) {
    if (index >= 0) {
        if (index < 32) passedBits0 |= 1 << index;
        else            passedBits1 |= 1 << (index - 32);
    }
    if (index < 0 || !pass) {
        failures += [%"FAIL %{index}: %{msg}"];
    } else {
        gotPass++;
        llOwnerSay(%"PASS %{index}: %{msg}");
    }
}

// ── non-inline helpers to prevent constant-folding of test inputs ──────────

string retS(string s) { return s; }
int    retI(int    n) { return n; }
float  retF(float  f) { return f; }

// ── inline functions under test ───────────────────────────────────────────

inline int    iadd(int    a, int    b) { return a + b; }
inline string icat(string a, string b) { return a + b; }

// ── $continue helpers ─────────────────────────────────────────────────────

// Returns how many of [0,5) are not equal to skip.
int forCount(int skip) {
    int c;
    int i;
    for (i = 0; i < 5; i++) {
        if (i == skip) $continue;
        c++;
    }
    return c;
}

int whileCount(int skip) {
    int c;
    int i;
    while (i < 5) {
        if (i == skip) { i++; $continue; }
        c++;
        i++;
    }
    return c;
}

int doCount(int skip) {
    int c;
    int i;
    do {
        if (i == skip) { i++; $continue; }
        c++;
        i++;
    } while (i < 5);
    return c;
}

// ── dead-code sentinels ───────────────────────────────────────────────────

// Sweep removes everything after 'return' as unreachable.
// This function must never append a failure.
checkDeadAfterReturn() {
    return;
    result(-1, FALSE, "code after return ran");
}

// ── $init test ────────────────────────────────────────────────────────────

int initRan;
init {
    initRan = 1;
}

// ── main test body ────────────────────────────────────────────────────────

runTests() {
    string empty = retS("");
    string hello = retS("hello");
    int    zero  = retI(0);
    int    five  = retI(5);
    int    n     = retI(6);

    // ── strlen optimizations ─────────────────────────────────────────────
    // llStringLength(x) == 0  →  x == ""
    result( 0,  llStringLength(empty) == 0,      "strlen empty == 0");
    result( 1, !(llStringLength(hello) == 0),   "strlen hello !=(==0)");
    // llStringLength(x) != 0  →  x != ""
    result( 2, !(llStringLength(empty) != 0),   "strlen empty !(!=0)");
    result( 3,  llStringLength(hello) != 0,     "strlen hello !=0");
    // llStringLength(x) > 0  →  x != ""
    result( 4, !(llStringLength(empty) > 0),    "strlen empty !(>0)");
    result( 5,  llStringLength(hello) > 0,      "strlen hello >0");

    // ── integer == 0  →  !n ──────────────────────────────────────────────
    result( 6,  zero == 0,   "zero == 0");
    result( 7, !(five == 0), "five != 0 via !(==0)");

    // ── integer != 0  →  n  (boolean context) ────────────────────────────
    // Exercise the optimized form through a real if-statement.
    int ne0, ne5;
    if (!(zero != 0)) ne0 = 1;
    if   (five != 0)  ne5 = 1;
    result( 8, ne0, "!(zero != 0) in if");
    result( 9, ne5,  "five != 0 in if");

    // ── constant typecast folding ─────────────────────────────────────────
    result(10, (int)3.7        == 3,           "(int)3.7 = 3");
    result(11, (int)(-2.9)     == -2,          "(int)-2.9 = -2");
    result(12, (string)42      == "42",         "(str)42 = \"42\"");
    result(13, (string)(-99)   == "-99",        "(str)-99 = \"-99\"");
    result(14, (string)3.5     == "3.500000",   "(str)3.5 = \"3.500000\"");
    result(15, (string)(-0.25) == "-0.250000",  "(str)-0.25 = \"-0.250000\"");
    result(16, (float)42       == 42.0,         "(float)42 = 42.0");

    // ── string concatenation folding ──────────────────────────────────────
    result(17, "foo" + "bar"     == "foobar", "concat 2 folds");
    result(18, "a" + "b" + "c"  == "abc",    "concat 3 folds");

    // ── a == a  →  1  ;  a != a  →  0 ────────────────────────────────────
    int v = retI(7);
    result(19,  v == v,    "v == v");
    result(20, !(v != v),  "v != v");

    // ── arithmetic simplification ─────────────────────────────────────────
    result(21,  n * 1  ==  6,   "n*1 = n");
    result(22,  n * 0  ==  0,   "n*0 = 0");
    result(23,  1 * n  ==  6,   "1*n = n");
    result(24,  0 * n  ==  0,   "0*n = 0");
    result(25,  n + 0  ==  6,   "n+0 = n");
    result(26,  0 + n  ==  6,   "0+n = n");
    result(27,  n - 0  ==  6,   "n-0 = n");
    result(28,  0 - n  == -6,   "0-n = -n");

    // ── inline expansion ──────────────────────────────────────────────────
    result(29, iadd(3, 4)                  == 7,        "inline iadd const");
    result(30, iadd(retI(10), retI(20))    == 30,       "inline iadd vars");
    result(31, icat("foo", "bar")          == "foobar", "inline icat const");
    result(32, icat(retS("x"), retS("y")) == "xy",      "inline icat vars");

    // ── $continue ─────────────────────────────────────────────────────────
    result(33, forCount(2)   == 4,  "for $continue skip=2");
    result(34, forCount(-1)  == 5,  "for $continue no-skip");
    result(35, whileCount(3) == 4,  "while $continue skip=3");
    result(36, doCount(1)    == 4,  "do $continue skip=1");

    // ── string slicing ────────────────────────────────────────────────────
    // Slice indices are inclusive on both ends (like llGetSubString).
    // "hello"[:2] = positions 0..2 = "hel"
    result(37, hello[:2]  == "hel",  "hello[:2]");
    result(38, hello[2:]  == "llo",  "hello[2:]");
    result(39, hello[1:3] == "ell",  "hello[1:3]");

    // ── len() ─────────────────────────────────────────────────────────────
    result(40, len(hello) == 5,  "len(hello) = 5");

    // ── $init ran before runTests ─────────────────────────────────────────
    result(41, initRan == 1,  "init block ran");

    // ── dead-code sentinels (must never produce output) ───────────────────
    checkDeadAfterReturn();       // result(-1,...) is unreachable after return

    if (zero > 0) {               // false at runtime (zero = 0)
        result(-2, FALSE, "zero > 0 was true");
    }
    if (zero == 0 && zero != 0) { // always false: !zero && zero
        result(-3, FALSE, "zero==0 && zero!=0 was true");
    }
}

// ── driver ────────────────────────────────────────────────────────────────

default {
    state_entry() {
        runTests();

        // Report any test whose result() was never called.
        int i;
        int missing;

        for (i = 0; i < 32; i++) {
            if (!(passedBits0 & (1 << i))) {
                llOwnerSay(%"MISSING %{i}");
                missing++;
            }
        }
        // wantPass - 32 = 10  (tests 32..41)
        for (i = 0; i < wantPass - 32; i++) {
            if (!(passedBits1 & (1 << i))) {
                int idx = i + 32;
                llOwnerSay(%"MISSING %{idx}");
                missing++;
            }
        }

        if (missing > 0 || gotPass != wantPass) {
            llOwnerSay(%"%{gotPass}/%{wantPass} passed, %{missing} missing");
        } else {
            llOwnerSay(%"All %{wantPass} tests passed!");
        }

        // llGetListLength() is optimized to (list != []), so iterate
        // by consuming the list rather than indexing by position.
        while (failures != []) {
            llOwnerSay(failures[0]);
            failures = failures[1:];
        }
    }
}
