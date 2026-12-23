// When the next sweep comes after one that was kept waiting, by how long it waited; in twentieths of a second.
integer n; string log; integer c; list waits = [0.5, 1.2, 1.7, 2.3, 3.4];
t() { log += " " + (string)llRound(llGetTime() * 20); }
go() { n = 0; log = ""; llSensorRemove(); llSleep(0.3); llMessageLinked(LINK_THIS, 1, "", ""); }
default {
    state_entry() { go(); }
    link_message(integer f, integer k, string s, key id) { llResetTime(); llSensorRepeat("", NULL_KEY, AGENT, 0.1, 0.1, 1.0); llSleep(llList2Float(waits, c)); }
    no_sensor() { t(); if (++n == 4) { llOwnerSay(llList2String(waits, c) + log); if (++c == 5) state b; else go(); } }
}
state b {   // the same with the tick's own handler
    state_entry() { c = 0; n = 0; log = ""; llResetTime(); llSensorRepeat("", NULL_KEY, AGENT, 0.1, 0.1, 1.0); }
    no_sensor() {
        t(); 
        if (++n == 1) llSleep(llList2Float(waits, c));
        if (n == 5) { llOwnerSay("own " + llList2String(waits, c) + log); n = 0; log = ""; if (++c == 5) { llOwnerSay("DONE"); llSensorRemove(); } else { llSensorRemove(); llSleep(0.2); llResetTime(); llSensorRepeat("", NULL_KEY, AGENT, 0.1, 0.1, 1.0); } }
    }
}
