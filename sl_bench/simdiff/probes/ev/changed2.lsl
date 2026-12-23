// Where a changed event of one's own making comes in the queue, and what joins.
integer n;
default {
    state_entry() {
        llSetColor(<1,0,0>, 0); llMessageLinked(LINK_THIS, 1, "", "");
        llSleep(0.5);
        llSetScale(<0.6,0.5,0.5>); llMessageLinked(LINK_THIS, 2, "", "");
        llSleep(0.5);
        llSetColor(<1,0,1>, 0);
        llSleep(0.5);
        llMessageLinked(LINK_THIS, 3, "", "");
        llSetTimerEvent(2.0);
    }
    link_message(integer s, integer i, string m, key id) { llOwnerSay("message " + (string)i); }
    changed(integer c) { llOwnerSay("changed " + (string)c); }
    timer() {
        if (++n == 1) { llSetAlpha(0.5, 1); state b; }
    }
}
state b { state_entry() { llOwnerSay("b"); llSetTimerEvent(1.0); }
    changed(integer c) { llOwnerSay("b changed " + (string)c); }
    timer() { llOwnerSay("DONE"); llSetTimerEvent(0.0); } }
