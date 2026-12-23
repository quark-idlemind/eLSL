// A handler longer than the interval, one tick at a time.
integer n; float last;
default {
    state_entry() { llSetTimerEvent(0.5); llResetTime(); }
    timer() {
        float t = llGetTime();
        llOwnerSay((string)(++n) + " " + (string)llRound((t - last) * 10));
        last = t;
        if (n == 2) llSleep(1.8);
        if (n == 6) { llSetTimerEvent(0); llOwnerSay("DONE"); }
    }
}
