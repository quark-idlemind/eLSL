// What a function's own sleep lets in: is it a sleep like llSleep's?
integer n;
default {
    state_entry() {
        llSetTimerEvent(0.1);
        llMessageLinked(LINK_THIS, 1, "", "");
        llSetPrimitiveParams([PRIM_COLOR, 0, <1,0,0>, 1.0]);
        llMessageLinked(LINK_THIS, 2, "", "");
        llSetPrimitiveParams([PRIM_SIZE, <0.6,0.5,0.5>]);
        llMessageLinked(LINK_THIS, 3, "", "");
        llSetLinkPrimitiveParamsFast(0, [PRIM_COLOR, 0, <1,1,0>, 1.0]);
        llSetLinkPrimitiveParamsFast(0, [PRIM_SIZE, <0.7,0.5,0.5>]);
        llMessageLinked(LINK_THIS, 4, "", "");
        llSensor("", NULL_KEY, AGENT, 0.1, 0.1);
        llSetPos(llGetPos());
        llMessageLinked(LINK_THIS, 5, "", "");
    }
    changed(integer c) { llOwnerSay("changed " + (string)c); }
    no_sensor() { llOwnerSay("no_sensor"); }
    timer() { if (n++) { llOwnerSay("DONE"); return; } llSetTimerEvent(2); llOwnerSay("timer"); }
    link_message(integer a, integer b, string s, key k) { llOwnerSay("lm " + (string)b); }
}
