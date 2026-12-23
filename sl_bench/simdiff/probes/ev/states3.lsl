// llResetScript from a function, in a state; globals set again; timer dropped.
// Linkset data tells the runs apart.
integer g = 5; list l = [1];
say(string s) { llOwnerSay(s); }
f() { }
reset() { say("resetting"); llResetScript(); say("after reset"); }
default {
    state_entry() {
        say("entry g=" + (string)g + " l=" + (string)l + " run=" + llLinksetDataRead("sd_run"));
        g = 6; l += 2;
        string r = llLinksetDataRead("sd_run");
        if (r == "") { llLinksetDataWrite("sd_run", "1"); state two; }
        if (r == "1") { llLinksetDataWrite("sd_run", "2"); f(); reset(); say("not here"); }
        if (r == "2") { llLinksetDataDelete("sd_run"); llSetTimerEvent(0.3); }
    }
    timer() { say("d timer"); llSetTimerEvent(0); say("DONE"); }
}
state two { state_entry() { say("2 entry g=" + (string)g + (string)l); llSetTimerEvent(0.1); llMessageLinked(-4, 1, "x", ""); reset(); } timer() { say("2 timer"); } }
