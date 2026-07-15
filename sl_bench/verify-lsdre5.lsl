// Round 5: is \e ESC or literal 'e'? What does Boost do with an unrecognized
// escape \X? And confirm quantified-assertion rejection.
// Keyset: e, z, q, y, a, xa, abc, ABC

seed() {
    llLinksetDataReset();
    llLinksetDataWrite("e", "v");
    llLinksetDataWrite("z", "v");
    llLinksetDataWrite("q", "v");
    llLinksetDataWrite("y", "v");
    llLinksetDataWrite("a", "v");
    llLinksetDataWrite("xa", "v");
    llLinksetDataWrite("abc", "v");
    llLinksetDataWrite("ABC", "v");
}

report(string label, string pattern) {
    list k = llLinksetDataFindKeys(pattern, 0, 0);
    llOwnerSay("\nRESULT: " + label + " n=" + (string)llGetListLength(k) +
        " [" + llDumpList2String(k, ",") + "]");
}

default {
    state_entry() {
        seed();
        // G1 ^\e$ : literal 'e' -> [e]; ESC -> []
        report("G1_esc_out", "^\\e$");
        // G2 ^[\e]$ : literal 'e' -> [e]; ESC -> []
        report("G2_esc_in", "^[\\e]$");
        // G3 ^\q$ : unrecognized escape -> literal 'q' -> [q]; else []
        report("G3_q", "^\\q$");
        // G4 ^\y$ : unrecognized escape -> literal 'y' -> [y]; else []
        report("G4_y", "^\\y$");
        // G5 \<{2,}a : quantified word-boundary assertion -> error -> []
        report("G5_qbound", "\\<{2,}a");
        // G6 sanity: \l+ is still the lowercase CLASS (not literal 'l')
        report("G6_lclass", "^\\l+$");
        llOwnerSay("DONE");
    }
}
