// State changes, exits, entries, pending changes made in functions.
string T;
say(string s) { llOwnerSay(s); }
integer go2() { if (TRUE) state two; return 5; }
default {
    state_entry() { say("d entry"); llSetTimerEvent(0.5); llMessageLinked(LINK_THIS, 1, "lost?", "k"); integer r = go2(); say("r " + (string)r); }
    link_message(integer s, integer n, string m, key k) { say("d link " + (string)n + m + (string)k); }
    timer() { say("d timer"); }
    state_exit() { say("d exit"); llMessageLinked(LINK_THIS, 2, "from exit", "k"); }
}
state two {
    state_entry() { say("2 entry"); llMessageLinked(LINK_THIS, 3, "a", "k"); llMessageLinked(LINK_THIS, 4, "b", "k"); llSleep(0.2); say("2 slept"); }
    link_message(integer s, integer n, string m, key k) { say("2 link " + (string)n + m + (string)k + (string)s); }
    timer() { say("2 timer"); llSetTimerEvent(0); state three; }
    state_exit() { say("2 exit"); }
}
state three {
    state_entry() { say("3 entry"); llMessageLinked(LINK_THIS, 0, "", ""); state three; say("not here"); }
    state_exit() { say("3 exit"); }
    timer() { say("3 timer"); }
    link_message(integer s, integer n, string m, key k) { say("DONE"); }
}
