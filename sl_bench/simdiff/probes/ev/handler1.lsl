// Handler parameters changed, handlers called with the queue full of others.
integer G;
s(string x) { llOwnerSay(x); }
default {
    state_entry() { integer i; for (i = 0; i < 3; ++i) llMessageLinked(LINK_THIS, i, "m" + (string)i, "k" + (string)i); s("sent"); }
    link_message(integer from, integer n, string m, key k) {
        integer was = n; n += 10; m += "!"; k = m; from = -from;
        s((string)[from, " ", n, " ", m, " ", k, " ", was, " ", G]);
        integer local; local += 5; G += local;
        if (was == 0) { llMessageLinked(LINK_THIS, 9, "nested", k); return; }
        if (was == 9) state two;
        s("end " + (string)was);
    }
}
state two {
    state_entry() { G = 0; llMessageLinked(LINK_THIS, 1, "x", ""); llSetTimerEvent(0.7); llSleep(1.0); llMessageLinked(LINK_THIS, 2, "y", ""); s("slept"); }
    link_message(integer a, integer b, string c, key d) { s("lm " + c + (string)(d == "")); }
    timer() { s("timer"); llSetTimerEvent(0); if (++G > 1) s("DONE"); else { llSetTimerEvent(0.7); llSleep(1.0); llMessageLinked(LINK_THIS, 3, "z", ""); } }
}
