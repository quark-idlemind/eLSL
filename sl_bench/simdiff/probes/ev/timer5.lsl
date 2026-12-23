// Very short and negative intervals: is there a tick at all, and is it bounded?
integer n; integer k; list times = [1e-40, 1e-10, 0.001, 0.02, -1.0];
integer busy;
default {
    state_entry() { llSetTimerEvent(llList2Float(times, 0)); llResetTime(); llMessageLinked(LINK_THIS, 0, "", ""); }
    link_message(integer s, integer i, string m, key id) {
        if (llGetTime() < 2.0) { llSleep(0.1); llMessageLinked(LINK_THIS, 0, "", ""); return; }
        llSetTimerEvent(0.0);
        llOwnerSay(llList2String(times, k) + ": " + llList2String(["none", "some", "one for each message"], (n > 0) + (n > 15)) );
        n = 0; ++k;
        if (k == 5) { llOwnerSay("DONE"); return; }
        llSetTimerEvent(llList2Float(times, k)); llResetTime(); llMessageLinked(LINK_THIS, 0, "", "");
    }
    timer() { ++n; }
}
