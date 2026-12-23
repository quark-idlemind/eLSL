// Setting another interval, and 0 and back, with a tick waiting.
integer n;
default {
    state_entry() { llSetTimerEvent(1.0); llSleep(2.5); llSetTimerEvent(3.0); llResetTime(); }
    timer() {
        llOwnerSay("tick at " + (string)llRound(llGetTime() * 5) + " fifths"); llResetTime();
        if (++n == 2) { llSetTimerEvent(1.0); llSleep(2.5); llSetTimerEvent(0.0); llSetTimerEvent(2.0); llResetTime(); }
        if (n == 4) { llSetTimerEvent(3.0); llSleep(1.0); llSetTimerEvent(3.0); llResetTime(); }
        if (n == 5) { llOwnerSay("DONE"); llSetTimerEvent(0.0); }
    }
}
