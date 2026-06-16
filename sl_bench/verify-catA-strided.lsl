// Validate llList2ListStrided against live SL: index-multiple-of-stride within
// [start,end], negative end, and the start>end exclusion union.
default {
    state_entry() {
        list L = [0, 1, 2, 3, 4, 5, 6];
        llOwnerSay("\nRESULT: s1 " + llDumpList2String(llList2ListStrided(L, 0, -1, 2), ","));
        llOwnerSay("\nRESULT: s2 " + llDumpList2String(llList2ListStrided(L, 1, -1, 2), ","));
        llOwnerSay("\nRESULT: s3 " + llDumpList2String(llList2ListStrided(L, 0, -1, 3), ","));
        llOwnerSay("\nRESULT: s4 " + llDumpList2String(llList2ListStrided(L, 2, 4, 1), ","));
        llOwnerSay("\nRESULT: s5 " + llDumpList2String(llList2ListStrided(L, 5, 1, 1), ","));
        llOwnerSay("\nRESULT: s6 " + llDumpList2String(llList2ListStrided(L, 5, 1, 2), ","));
        llOwnerSay("DONE");
    }
}
