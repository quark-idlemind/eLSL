// Does the answer of a repeated sensor pile up behind a slow handler?
integer n; integer k;
default {
    state_entry() { llSensorRepeat("nobody here", NULL_KEY, AGENT, 1.0, PI, 0.5); llSleep(2.8); llMessageLinked(LINK_THIS, 0, "", ""); }
    no_sensor() { ++n; if (n == 1) llResetTime(); if (n > 1 && n < 5) llOwnerSay((string)n + " at " + (string)llRound(llGetTime() * 5) + " fifths");
        if (n == 5) { llSensorRepeat("nobody here", NULL_KEY, AGENT, 1.0, PI, 0.0); llResetTime(); llSetTimerEvent(2.0); } }
    link_message(integer s, integer i, string m, key id) { llOwnerSay("piled up: " + (string)n); }
    timer() { llOwnerSay("rate 0: " + (string)(n - 5)); llOwnerSay("DONE"); llSetTimerEvent(0.0); }
}
