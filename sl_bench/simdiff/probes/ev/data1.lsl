// dataserver answers: order, ids, bad requests.
key a; key b; key c; key d; integer N;
s(string x) { llOwnerSay(x); }
default {
    state_entry() {
        a = llRequestAgentData(llGetOwner(), DATA_ONLINE); b = llRequestInventoryData("nosuch"); c = llGetNotecardLine("nosuch", 0); d = llGetNumberOfNotecardLines("nosuch");
        s((string)[a != NULL_KEY, b, c, d]);
        llMessageLinked(LINK_THIS, 0, "lm", ""); llSetTimerEvent(4.0); s("asked");
    }
    link_message(integer x, integer y, string m, key k) { s(m); }
    dataserver(key q, string v) { s("ds " + (string)(q == a) + " " + v); }
    timer() { llSetTimerEvent(0); s((string)llStringLength(llGetNotecardLineSync("nosuch", 0)) + llEscapeURL(llGetNotecardLineSync("nosuch", 0))); s("DONE"); }
}
