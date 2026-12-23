// Resetting, stopping and changing state with a tick already due.
say(string s) { llOwnerSay(s); }
integer n;
default {
    state_entry() { llSetTimerEvent(0.2); llSleep(0.7); llSetTimerEvent(0); say("stopped"); llMessageLinked(LINK_THIS, 1, "", ""); }
    timer() { say("tick after stop"); }
    link_message(integer s, integer num, string m, key k) {
        say("link " + (string)num);
        if (num == 1) { llSetTimerEvent(0.2); llSleep(0.7); llSetTimerEvent(5); llMessageLinked(LINK_THIS, 2, "", ""); }
        if (num == 2) { llSetTimerEvent(0.2); llSleep(0.7); state b; }
    }
}
state b {
    state_entry() { say("b"); }
    timer() { say("b tick " + (string)(++n)); if (n == 2) { llSleep(0.7); state c; } }
}
state c {
    state_entry() { say("c"); llSetTimerEvent(0.0); llSleep(0.5); llMessageLinked(LINK_THIS, 9, "", ""); }
    timer() { say("c tick"); }
    link_message(integer s, integer num, string m, key k) { say("DONE"); }
}
