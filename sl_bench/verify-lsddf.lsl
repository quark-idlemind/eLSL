// Probe llLinksetDataDeleteFound(pattern, pass) password semantics in live SL.
//
// Question: does DeleteFound(pat, "pw") delete keys that have NO password
// (open keys) as well as keys protected with "pw"?  And what is the shape of
// the returned list -- [matched, deleted]?
//
// Seed keyset:
//   open1, open2         - unprotected (llLinksetDataWrite)
//   pA1, pA2             - protected with pass "aaa"
//   pB1                  - protected with pass "bbb"
//
// Each scenario reseeds, calls DeleteFound, and reports the full returned list
// plus the survivors (open read of all keys).

seed() {
    llLinksetDataReset();
    llLinksetDataWrite("open1", "v");
    llLinksetDataWrite("open2", "v");
    llLinksetDataWriteProtected("pA1", "v", "aaa");
    llLinksetDataWriteProtected("pA2", "v", "aaa");
    llLinksetDataWriteProtected("pB1", "v", "bbb");
}

run(string label, string pat, string pass) {
    seed();
    list r = llLinksetDataDeleteFound(pat, pass);
    list surv = llLinksetDataListKeys(0, 100);
    llOwnerSay("\nRESULT: " + label +
        " ret=[" + llDumpList2String(r, ",") + "]" +
        " survivors=[" + llDumpList2String(surv, ",") + "]");
}

default {
    state_entry() {
        // D1: pattern matches everything, empty pass.
        //     Expect: open keys deleted; protected keys survive.
        run("D1_all_emptypass", ".*", "");

        // D2: pattern matches everything, pass "aaa".
        //     Question: are open1/open2 deleted too, or only pA1/pA2?
        run("D2_all_passaaa", ".*", "aaa");

        // D3: pattern matches everything, pass "bbb".
        run("D3_all_passbbb", ".*", "bbb");

        // D4: pattern matches everything, WRONG pass "zzz" (no key uses it).
        //     Are open keys still deleted with a non-matching pass?
        run("D4_all_passzzz", ".*", "zzz");

        // D5: pattern matches only open keys, pass "aaa".
        //     Does supplying a pass that no matched key needs still delete them?
        run("D5_open_passaaa", "^open", "aaa");

        // D6: pattern matches only protected pA*, empty pass.
        //     matched>0 but deleted should be 0 (need "aaa").
        run("D6_pA_emptypass", "^pA", "");

        // D7: pattern matches only protected pA*, pass "aaa".
        run("D7_pA_passaaa", "^pA", "aaa");

        llOwnerSay("DONE");
    }
}
