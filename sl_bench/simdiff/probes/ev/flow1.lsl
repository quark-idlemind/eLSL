// State changes, returns and resets from odd places.
integer N; string T;
s(string x) { llOwnerSay(x); }
integer jumpout(integer n) { s("in " + (string)n); if (n == 2) state b; return n; }
deep(integer n) { if (n == 0) state c; deep(n - 1); s("after " + (string)n); }
default {
    state_entry() {
        integer i;
        for (i = 0; i < 5; ++i) { s("loop " + (string)i); N = jumpout(i) + (N += 1) + jumpout(i); s("N " + (string)N); }
        s("never");
    }
    state_exit() { s("d exit " + (string)N); }
}
state b {
    state_entry() { s("b " + (string)N); list l = [1, 2]; while (llGetListLength(l) < 8) { l += 3; if (llGetListLength(l) > 4) deep(3); } s("b end"); }
    state_exit() { s("b exit"); integer i; for (i = 0; i < 3; ++i) { if (i == 1) return; s("x" + (string)i); } s("never"); }
}
state c {
    state_entry() { s("c"); @again; if (++N % 7) jump again; s("N " + (string)N); do { N++; if (N > 60) state d; } while (TRUE); }
}
state d {
    state_entry() { s("d2 " + (string)N); if (N) { if (N > 1) { state e; } s("never"); } s("never"); }
    state_exit() { N = -1; s("d2 exit"); }
}
state e { state_entry() { s("e " + (string)N); s("DONE"); } }
