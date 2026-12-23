// How often a very short interval ticks, with nothing else to do.
integer n; integer k; list times = [1e-40, 1e-10, 0.001, 0.02, 0.05, 0.1, 0.5];
default {
    state_entry() { llResetTime(); llSetTimerEvent(llList2Float(times, 0)); }
    timer() {
        ++n;
        if (llGetTime() < 3.0) return;
        llOwnerSay(llList2String(times, k) + ": " + (string)n);
        n = 0; ++k;
        if (k == 7) { llSetTimerEvent(0.0); llOwnerSay("DONE"); return; }
        llSetTimerEvent(llList2Float(times, k)); llResetTime();
    }
}
