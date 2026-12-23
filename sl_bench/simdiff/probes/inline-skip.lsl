// A function that jumps past a declaration, called once, from a loop.  A call
// starts with fresh locals; inlined into the loop it would see the last pass's.
integer G;
integer f(integer n) {
    if (n & 1) jump skip;
    integer q = llAbs(n) + 10;
    G += q;
    @skip;
    return q;
}
string h(integer n) {
    if (n == 2) jump skip;
    string s = "s" + (string)n;
    G += llStringLength(s);
    @skip;
    s = s + "!";
    return s;
}
vector v(integer n) {
    if (n == 1) jump skip;
    vector p = <n, G, 3>;
    G += 1;
    @skip;
    return p;
}
default {
    state_entry() {
        integer i;
        for (i = 0; i < 4; ++i) { llOwnerSay("f " + (string)i + " " + (string)f(i)); }
        for (i = 0; i < 4; ++i) { llOwnerSay("v " + (string)i + " " + (string)v(i)); }
        i = 0;
        while (i < 2) { llOwnerSay("h " + (string)i + " " + h(i)); ++i; }
        llOwnerSay("G " + (string)G);
        llOwnerSay("DONE");
    }
}
