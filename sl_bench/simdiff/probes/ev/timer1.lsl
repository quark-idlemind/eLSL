// Where a tick that falls due during a handler goes among events already queued.
say(string s) { llOwnerSay(s); }
integer ticks;
default {
    state_entry() {
        llSetTimerEvent(0.2);
        llMessageLinked(LINK_THIS, 1, "", ""); llMessageLinked(LINK_THIS, 2, "", ""); llMessageLinked(LINK_THIS, 3, "", "");
        llSleep(1.0);
        llMessageLinked(LINK_THIS, 4, "", ""); llMessageLinked(LINK_THIS, 5, "", ""); llMessageLinked(LINK_THIS, 6, "", "");
        say("entry done");
    }
    link_message(integer s, integer num, string m, key k) {
        say("link " + (string)num);
        if (num == 2) llSleep(0.7);
        if (num == 6) { llSleep(0.7); llMessageLinked(LINK_THIS, 7, "", ""); }
        if (num == 7) { llSetTimerEvent(0); say("ticks " + (string)ticks); llMessageLinked(LINK_THIS, 8, "", ""); }
        if (num == 8) say("DONE");
    }
    timer() { ++ticks; say("tick"); }
}
