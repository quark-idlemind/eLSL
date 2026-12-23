// The changed of a call that sleeps, and a timer that falls due in the sleep.
default {
    state_entry() {
        llSetTimerEvent(0.1);
        llSetPrimitiveParams([PRIM_COLOR, 0, <1,0,0>, 1.0]);
        llMessageLinked(LINK_THIS, 1, "", "");
    }
    changed(integer c) { llOwnerSay("changed " + (string)c); }
    timer() { llOwnerSay("timer"); llSetTimerEvent(0); }
    link_message(integer a, integer b, string s, key k) { llOwnerSay("lm " + (string)b); llOwnerSay("DONE"); }
}
