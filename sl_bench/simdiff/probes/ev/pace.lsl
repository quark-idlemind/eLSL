// How long events take to come round, in milliseconds each.
integer n; integer t = 0;
r(string w, integer k) { llOwnerSay(w + " " + (string)llRound(llGetTime() * 1000 / k)); }
default {
    state_entry() { llSetTimerEvent(0); llSleep(0.5); llResetTime(); integer i; for (i = 0; i < 60; ++i) llMessageLinked(LINK_THIS, 1, "", ""); r("queueing", 60); }
    link_message(integer f, integer k, string s, key id) {
        if (k == 1) { if (++n == 60) { r("queued message", 60); n = 0; llResetTime(); llMessageLinked(LINK_THIS, 2, "", ""); } }
        else if (++n == 60) { r("chained message", 60); n = 0; llResetTime(); llSensor("", NULL_KEY, AGENT, 0.1, 0.1); }
        else llMessageLinked(LINK_THIS, 2, "", "");
    }
    no_sensor() { if (++n == 30) { r("sensor", 30); n = 0; llResetTime(); llSetColor(<1,0,0>, 0); } else llSensor("", NULL_KEY, AGENT, 0.1, 0.1); }
    changed(integer c) { if (++n == 30) { r("changed", 30); n = 0; state b; } else llSetColor(<1,0,0>, 0); }
}
state b {
    state_entry() { if (++n == 30) { r("state change", 30); n = 0; llResetTime(); llSetTimerEvent(0.01); } else { if (n == 1) llResetTime(); state c; } }
    timer() { if (++n == 30) { r("timer", 30); llSetTimerEvent(0); n = 0; integer i; llResetTime(); for (i = 0; i < 100; ++i) llSleep(0.01); r("sleep .01", 100);
        llResetTime(); for (i = 0; i < 10; ++i) llSleep(0.1); r("sleep .1", 10); llOwnerSay("DONE"); } }
}
state c { state_entry() { state b; } }
