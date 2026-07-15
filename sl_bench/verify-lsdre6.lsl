// Round 6: inside [...], is backslash a literal member (POSIX) or an escape
// introducer? i.e. is [\l] the set {'\','l'} or the lowercase class?
// Keyset: l, \, a, x, d, 5, e, u, U

seed() {
    llLinksetDataReset();
    llLinksetDataWrite("l", "v");
    llLinksetDataWrite("\\", "v");   // a single backslash
    llLinksetDataWrite("a", "v");
    llLinksetDataWrite("x", "v");
    llLinksetDataWrite("d", "v");
    llLinksetDataWrite("5", "v");
    llLinksetDataWrite("e", "v");
    llLinksetDataWrite("u", "v");
    llLinksetDataWrite("U", "v");
}

report(string label, string pattern) {
    list k = llLinksetDataFindKeys(pattern, 0, 0);
    llOwnerSay("\nRESULT: " + label + " n=" + (string)llGetListLength(k) +
        " [" + llDumpList2String(k, ",") + "]");
}

default {
    state_entry() {
        seed();
        // H1 ^[\l]$ : literal->[\,l] ; lowercase class->[a,d,e,l,u,x]
        report("H1_bl", "^[\\l]$");
        // H2 ^[\d]$ : literal->[\,d] ; digit class->[5]
        report("H2_bd", "^[\\d]$");
        // H3 ^[\e]$ : literal->[\,e]
        report("H3_be", "^[\\e]$");
        // H4 ^[\u]$ : literal->[\,u] ; upper class->[U]
        report("H4_bu", "^[\\u]$");
        llOwnerSay("DONE");
    }
}
