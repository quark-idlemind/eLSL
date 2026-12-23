// What llResetScript keeps, and what a description carries over it.
integer g = 5; list l = [1];
default {
    state_entry() {
        string d = llLinksetDataRead("zqsdreset");
        llOwnerSay("entry " + d + " " + (string)g + " " + (string)llGetListLength(l));
        if (d == "") { g = 9; l += 2; llLinksetDataWrite("zqsdreset", "1"); llSetTimerEvent(0.3); llMessageLinked(LINK_THIS, 1, "", ""); llResetScript(); llOwnerSay("not here"); }
        llLinksetDataDelete("zqsdreset");
        llSleep(1.0);
        llMessageLinked(LINK_THIS, 2, "", "");
    }
    timer() { llOwnerSay("a timer survived"); }
    link_message(integer s, integer num, string m, key k) { llOwnerSay("link " + (string)num); if (num == 2) llOwnerSay("DONE"); }
}
