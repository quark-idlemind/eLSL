// A tick is waiting when the state changes: when does the next one come?
integer n;
default { state_entry() { llSetTimerEvent(1.0); llSleep(2.5); state b; } timer() { llOwnerSay("default ticked"); } }
state b {
    state_entry() { llOwnerSay("b"); llResetTime(); }
    timer() { llOwnerSay("tick at " + (string)llRound(llGetTime() * 5) + " fifths"); llResetTime(); if (++n == 3) state c; }
}
state c {   // nothing waiting: is the clock the old one?
    state_entry() { llSetTimerEvent(2.0); llSleep(1.0); state d; }
    timer() { llOwnerSay("c ticked"); }
}
state d {
    state_entry() { llResetTime(); }
    timer() { llOwnerSay("d at " + (string)llRound(llGetTime() * 5) + " fifths"); llOwnerSay("DONE"); llSetTimerEvent(0.0); }
}
