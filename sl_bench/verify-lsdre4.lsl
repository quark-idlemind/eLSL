// Round 4: classify the fuzzer's divergences.
// Keyset seeded below: a0, 007, abc, xyz, ab, AB, aB, a

seed() {
    llLinksetDataReset();
    llLinksetDataWrite("a0", "v");
    llLinksetDataWrite("007", "v");
    llLinksetDataWrite("abc", "v");
    llLinksetDataWrite("xyz", "v");
    llLinksetDataWrite("ab", "v");
    llLinksetDataWrite("AB", "v");
    llLinksetDataWrite("aB", "v");
    llLinksetDataWrite("a", "v");
}

report(string label, string pattern) {
    list k = llLinksetDataFindKeys(pattern, 0, 0);
    llOwnerSay("\nRESULT: " + label + " n=" + (string)llGetListLength(k) +
        " [" + llDumpList2String(k, ",") + "]");
}

default {
    state_entry() {
        seed();
        // E1 0* : empty-match handling. exists-nonempty->[007,a0];
        //         leftmost-nonempty-only->[007]; empty-counts->ALL 8
        report("E1_zerostar", "0*");
        // E2 9* : no key has 9. empty-excluded->[]; empty-counts->ALL
        report("E2_ninestar", "9*");
        // E3 x* : only xyz has x. empty-excluded->[xyz]; counts->ALL
        report("E3_xstar", "x*");
        // E4 leading (?i)ab -> [AB,aB,ab]
        report("E4_ilead", "(?i)ab");
        // E5 non-leading a(?i)b -> compile-error->[] ? or [aB,ab] ?
        report("E5_imid", "a(?i)b");
        // E6 quantified boundary \<?a -> error->[] ? or matches a-keys ?
        report("E6_qbound", "\\<?a");
        // E7 quantified \b{0,2}a -> error->[] ? or matches a-keys ?
        report("E7_qb", "\\b{0,2}a");
        // E8 quantified \z : a\z{2,} -> error->[] ?
        report("E8_qz", "a\\z{2,}");
        // E9 plain empty-able ^a* : keys starting a get nonempty; others empty
        //    empty-excluded->[a,a0,aB,ab,abc]; counts->ALL
        report("E9_caretastar", "^a*");
        llOwnerSay("DONE");
    }
}
