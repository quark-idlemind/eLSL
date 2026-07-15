// Round 2: pin down the exact Boost grammar edges that inform an RE2 fix.
// Keyset: banana, apple, a1b2, APPLE, foo_bar, aaa, abc123, "hello world"

seed() {
    llLinksetDataReset();
    llLinksetDataWrite("banana", "v");
    llLinksetDataWrite("apple", "v");
    llLinksetDataWrite("a1b2", "v");
    llLinksetDataWrite("APPLE", "v");
    llLinksetDataWrite("foo_bar", "v");
    llLinksetDataWrite("aaa", "v");
    llLinksetDataWrite("abc123", "v");
    llLinksetDataWrite("hello world", "v");
}

report(string label, string pattern) {
    list k = llLinksetDataFindKeys(pattern, 0, 0);
    llOwnerSay("\nRESULT: " + label + " n=" + (string)llGetListLength(k) +
        " [" + llDumpList2String(k, ",") + "]");
}

default {
    state_entry() {
        seed();
        // R1 \e escape-char class accepted? \e?apple -> [apple] if valid
        report("R1_esc", "\\e?apple");
        // R2 \< is directional (word START): \<e should NOT match apple
        report("R2_wstart_e", "\\<e");
        // R3 \> is directional (word END): e\> should match apple
        report("R3_wend_e", "e\\>");
        // R4 \< word-start b: only "banana" (foo_bar/a1b2 have b mid-word)
        report("R4_wstart_b", "\\<b");
        // R5 \A start-of-text anchor (RE2 yes; Boost-extended maybe no)
        report("R5_bigA", "\\Aapple");
        // R6 \z end-of-text anchor (RE2 yes)
        report("R6_bigZ", "banana\\z");
        // R7 interval {2}: a{2} -> keys with "aa" -> aaa
        report("R7_interval", "a{2}");
        // R8 \s whitespace -> "hello world"
        report("R8_space", "\\s");
        // R9 named POSIX [[:space:]] -> "hello world"
        report("R9_posixspace", "[[:space:]]");
        llOwnerSay("DONE");
    }
}
