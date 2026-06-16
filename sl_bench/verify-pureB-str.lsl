// llReplaceSubString and llList2ListSlice.
default {
    state_entry() {
        llOwnerSay("\nRESULT: rs-all " + llReplaceSubString("red foxes, red hens, red turnips", "red", "yellow", 0));
        llOwnerSay("\nRESULT: rs-2 " + llReplaceSubString("red foxes, red hens, red turnips", "red", "blue", 2));
        llOwnerSay("\nRESULT: rs-neg1 " + llReplaceSubString("red foxes, red hens, red turnips", "red", "green", -1));
        llOwnerSay("\nRESULT: rs-none " + llReplaceSubString("abc", "x", "y", 0));
        list L = [0, 1, 2, 3, 4, 5, 6];
        llOwnerSay("\nRESULT: ls-0 " + llDumpList2String(llList2ListSlice(L, 0, -1, 3, 0), ","));
        llOwnerSay("\nRESULT: ls-1 " + llDumpList2String(llList2ListSlice(L, 0, -1, 3, 1), ","));
        llOwnerSay("\nRESULT: ls-neg " + llDumpList2String(llList2ListSlice(L, 0, -1, 3, -1), ","));
        llOwnerSay("\nRESULT: ls-inv " + llDumpList2String(llList2ListSlice(L, 5, 1, 2, 0), ","));
        llOwnerSay("DONE");
    }
}
