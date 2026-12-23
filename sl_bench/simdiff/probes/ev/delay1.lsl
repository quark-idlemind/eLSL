// llMinEventDelay: how far apart link messages are handled.
integer N; float T;
s(string x) { llOwnerSay(x); }
default {
    state_entry() { llMinEventDelay(0.5); integer i; for (i = 0; i < 5; ++i) llMessageLinked(LINK_THIS, i, "", ""); llResetTime(); }
    link_message(integer x, integer y, string m, key k) { float t = llGetTime(); s((string)y + " after " + (string)llRound((t - T) * 2)); T = t; if (y == 4) s("DONE"); }
}
