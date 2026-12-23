// A tick and a sweep kept waiting: is the next counted from when they were due or from when they came?
integer n; string log; string which;
t() { log += " " + (string)llRound(llGetTime() * 20); }
go(string w, float p) {
    which = w; n = 0; log = ""; llSetTimerEvent(0); llSensorRemove(); llSleep(0.3); llResetTime();
    if (w == "timer") llSetTimerEvent(p); else llSensorRepeat("", NULL_KEY, AGENT, 0.1, 0.1, p);
    llSleep(0.8 * p); llMessageLinked(LINK_THIS, 1, "", ""); 
}
next() { t(); if (++n == 4) { llOwnerSay(which + log); if (which == "timer") llMessageLinked(LINK_THIS, 2, "", ""); else llOwnerSay("DONE"); } }
default {
    state_entry() { go("timer", 1.0); }
    link_message(integer f, integer k, string s, key id) { if (k == 1) llSleep(0.9); else go("sensor", 1.0); }
    no_sensor() { next(); }
    timer() { next(); }
}
