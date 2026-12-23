// Timer against link messages: which comes first, and do ticks pile up?
say(string s) { llOwnerSay(s); }
integer ticks; integer links;
default {
    state_entry() {
        llSetTimerEvent(0.2);
        llMessageLinked(LINK_THIS, 1, "", ""); llSleep(1.1); llMessageLinked(LINK_THIS, 2, "", "");
        say("entry done");
    }
    link_message(integer s, integer num, string m, key k) { say("link " + (string)num); if (num == 2) { llResetTime(); } if (num == 3) { say("ticks " + (string)ticks); llSetTimerEvent(0); say("DONE"); } }
    timer() { if (++ticks <= 3) say("tick"); if (ticks == 3) { llSleep(1); llMessageLinked(LINK_THIS, 3, "", ""); } }
}
