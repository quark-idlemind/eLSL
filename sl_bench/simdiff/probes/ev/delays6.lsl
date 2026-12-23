// The same as delays5.lsl with llSleep.
default {
    state_entry() {
        llSetTimerEvent(0.1);
        llSetLinkPrimitiveParamsFast(0, [PRIM_COLOR, 0, <1,0,0>, 1.0]);
        llSleep(0.2);
        llMessageLinked(LINK_THIS, 1, "", "");
    }
    changed(integer c) { llOwnerSay("changed " + (string)c); }
    timer() { llOwnerSay("timer"); llSetTimerEvent(0); }
    link_message(integer a, integer b, string s, key k) { llOwnerSay("lm " + (string)b); llOwnerSay("DONE"); }
}
