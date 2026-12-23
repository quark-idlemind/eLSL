// dataserver order against other events, two requests at once, wrong ids.
key A; key B; integer N;
s(string x) { llOwnerSay(x); }
string w(key q) { if (q == A) return "A"; if (q == B) return "B"; return "?"; }
default {
    state_entry() { A = llRequestAgentData(llGetOwner(), DATA_BORN); B = llRequestAgentData(llGetOwner(), DATA_ONLINE); s((string)(A != B)); llMessageLinked(LINK_THIS, 0, "lm", ""); llSleep(2.0); llMessageLinked(LINK_THIS, 0, "lm2", ""); s("slept"); }
    link_message(integer x, integer y, string m, key k) { s(m); }
    dataserver(key q, string v) { s("ds " + w(q) + " " + (string)(v != "")); if (++N == 2) state two; }
}
state two {
    state_entry() { N = 0; A = llRequestAgentData(NULL_KEY, DATA_ONLINE); B = llRequestAgentData("junk", DATA_ONLINE); s((string)[A == NULL_KEY, B == NULL_KEY]); A = llRequestAgentData(llGetOwner(), 99); B = llRequestSimulatorData("No Such Region Here", DATA_SIM_STATUS); s((string)[A == NULL_KEY, B == NULL_KEY]); llSetTimerEvent(5.0); }
    dataserver(key q, string v) { s("ds " + w(q) + " " + v); }
    timer() { llSetTimerEvent(0); state three; }
}
state three {
    state_entry() { A = llRequestSimulatorData(llGetRegionName(), DATA_SIM_STATUS); B = llRequestSimulatorData(llGetRegionName(), DATA_SIM_RATING); llSetTimerEvent(5.0); state four; }
}
state four { state_entry() { llSetTimerEvent(5.0); } dataserver(key q, string v) { s("late " + w(q) + " " + v); } timer() { s("DONE"); } }
