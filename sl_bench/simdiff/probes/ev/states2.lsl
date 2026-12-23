// A state change from state_exit, return in handlers, and nested pending ones.
say(string s) { llOwnerSay(s); }
f(integer n) { if (n == 2) { state two; } if (n == 3) { state three; } }
integer count;
default {
    state_entry() { say("d entry"); f(2); say("a"); f(3); say("b"); f(0); return; say("never"); }
    state_exit() { say("d exit"); f(2); say("d exit end"); }
}
state two { state_entry() { say("2 entry"); state three; } state_exit() { say("2 exit"); } }
state three {
    state_entry() { say("3 entry"); if (++count < 3) state four; say("DONE"); }
    state_exit() { say("3 exit"); }
}
state four { state_entry() { say("4 entry"); state three; } }
