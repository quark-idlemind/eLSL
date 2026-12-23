// The event queue: order, limit, and what a slow handler loses.
say(string s) { llOwnerSay(s); }
integer n; string got; integer ticks;
default {
    state_entry() {
        integer i; for (i = 0; i < 100; i++) llMessageLinked(LINK_THIS, i, "", "");
        llSetTimerEvent(2);
    }
    link_message(integer s, integer num, string m, key k) { n++; got += (string)num + " "; }
    timer() { say((string)n + ": " + got); llSetTimerEvent(0); say("DONE"); }
}
