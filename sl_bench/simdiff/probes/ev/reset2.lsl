// llResetScript from nested calls, state_exit and mid-expression.
s(string x) { llOwnerSay(x); }
integer r(integer n) { if (n) return r(n - 1); s("reset"); llResetScript(); s("never"); return 1; }
integer G = 4; list L = [1];
default {
    state_entry() {
        s((string)G + (string)L + llGetObjectDesc()); G = 5; L += 2;
        integer n = (integer)llGetObjectDesc();
        llSetObjectDesc((string)(n + 1));
        if (n == 1) { integer x = 5 + r(3); s("never"); }
        if (n == 2) state two;
        if (n == 3) { llMessageLinked(LINK_THIS, 7, "before", ""); llSetTimerEvent(0.5); llResetScript(); }
        if (n == 4) { llSetObjectDesc(""); llSetTimerEvent(2); return; }
        if (n > 4 || n == 0) { llSetObjectDesc("1"); llResetScript(); }
    }
    link_message(integer x, integer y, string m, key k) { s("lm " + m); }
    timer() { s("DONE"); }
}
state two { state_entry() { s("two"); state default; } state_exit() { s("two exit"); G = 9; llResetScript(); s("never"); } }
