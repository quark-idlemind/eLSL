// How long a sleep is, in milliseconds.
default { state_entry() {
    list l = [0.01, 0.02, 0.023, 0.03, 0.04, 0.05, 0.07, 0.1, 0.15, 0.2, 0.3, 0.5, 1.0]; integer i; integer k; string s;
    llSleep(0.5);
    for (k = 0; k < 13; ++k) { float t = llList2Float(l, k); llResetTime(); for (i = 0; i < 8; ++i) llSleep(t); s += " " + (string)t + "=" + (string)llRound(llGetTime() * 125); }
    llOwnerSay(s); llResetTime(); for (i = 0; i < 8; ++i) llSetPos(llGetPos()); llOwnerSay("llSetPos " + (string)llRound(llGetTime() * 125));
    llOwnerSay("DONE");
} }
