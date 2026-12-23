// How much of a long line is said.
string rep(string s, integer n) { string r = ""; while (n--) r += s; return r; }
default {
    state_entry() {
        llOwnerSay(rep("a", 1023) + "bcdef");
        llOwnerSay(rep("a", 1022) + llChar(0xe9) + "bcdef");
        llOwnerSay(rep("a", 1023) + llChar(0xe9) + "bcdef");
        llOwnerSay(rep(llChar(0x20ac), 400));
        llOwnerSay("");
        llOwnerSay(" ");
        llOwnerSay("  lead and trail  ");
        llOwnerSay("two\nlines");
        llOwnerSay("tab\there");
        llOwnerSay("DONE");
    }
}
