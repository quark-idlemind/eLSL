// A state change asked for in a function takes effect when the handler ends.
// (SL takes `state` in a function only as the bare body of an if.)
// Which one wins when the handler, or another function, asks for another?
integer C; integer Q;
S(string s) { llOwnerSay((string)(++Q) + " " + s); }
to(string s) { if (s == "a") state a; if (s == "b") state b; if (s == "home") state home; if (s == "d") state default; S("no state " + s); }
nested(string x, string y) { to(x); S("nested goes on"); to(y); }
twice(string x) { to(x); if (C) state b; S("not here"); }
integer val(string s) { if (s == "a") state a; if (s == "b") state b; if (s == "home") state home; return 1; }
default { state_entry() { S("default"); state home; } state_exit() { S("default out"); } }
state home {
    state_entry() {
        ++C; S("case " + (string)C);
        if (C == 1) { to("a"); S("goes on"); return; }
        if (C == 2) { to("a"); to("b"); return; }
        if (C == 3) { to("a"); state b; }
        if (C == 4) { to("a"); state home; }
        if (C == 5) { to("a"); to("home"); return; }
        if (C == 6) { to("home"); to("a"); return; }
        if (C == 7) { to("home"); state a; }
        if (C == 8) { to("home"); llSetTimerEvent(0.2); return; }
        if (C == 9) { nested("a", "b"); return; }
        if (C == 10) { nested("a", "home"); return; }
        if (C == 11) { twice("a"); return; }
        if (C == 12) { integer i = val("a") + val("b"); S("sum " + (string)i); return; }
        if (C == 13) { integer i = val("a") + val("home"); S("sum " + (string)i); return; }
        if (C == 14) { to("a"); to("b"); to("home"); return; }
        if (C == 15) { to("a"); llSleep(0.3); llMessageLinked(LINK_THIS, 0, "queued", ""); S("slept"); return; }
        if (C == 16) { llMessageLinked(LINK_THIS, 1, "leave", ""); return; }
        if (C == 17) { S("DONE"); llOwnerSay("DONE"); }
    }
    link_message(integer f, integer n, string m, key k) { S("home hears " + m); to("a"); llMessageLinked(LINK_THIS, 2, "more", ""); state home; }
    timer() { S("timer"); llSetTimerEvent(0); to("b"); }
    state_exit() { S("home out"); }
}
state a { state_entry() { S("in a"); state home; } }
state b { state_entry() { S("in b"); state home; } link_message(integer f, integer n, string m, key k) { S("b hears " + m); } }
