// The answer of a sensor and a state change, a sleep, and the repeat's first answer.
integer n;
default {
    state_entry() { llSensor("nobody here", NULL_KEY, AGENT, 1.0, PI); llMessageLinked(LINK_THIS, 1, "", ""); llSleep(1.0); llMessageLinked(LINK_THIS, 2, "", ""); }
    link_message(integer s, integer i, string m, key id) { llOwnerSay("message " + (string)i); if (i == 2) { llSensor("nobody here", NULL_KEY, AGENT, 1.0, PI); state b; } }
    no_sensor() { llOwnerSay("no_sensor"); }
}
state b {
    state_entry() { llOwnerSay("b"); llSetTimerEvent(1.0); }
    no_sensor() { llOwnerSay("b no_sensor " + (string)llRound(llGetTime() * 2)); if (++n == 3) state c; }
    timer() { llSetTimerEvent(0.0); llResetTime(); llSensorRepeat("nobody here", NULL_KEY, AGENT, 1.0, PI, 1.0); }
}
state c {
    state_entry() { llOwnerSay("c"); llSetTimerEvent(2.5); }
    no_sensor() { llOwnerSay("c no_sensor"); }
    timer() { llSensorRemove(); llOwnerSay("DONE"); llSetTimerEvent(0.0); }
}
