// Does the normal case step rows from `start`, or use absolute multiples of stride?
default {
    state_entry() {
        list L = [0, 1, 2, 3, 4, 5, 6];
        llOwnerSay("\nRESULT: a " + llDumpList2String(llList2ListSlice(L, 1, -1, 2, 0), ","));
        llOwnerSay("\nRESULT: b " + llDumpList2String(llList2ListSlice(L, 2, -1, 2, 0), ","));
        llOwnerSay("\nRESULT: c " + llDumpList2String(llList2ListSlice(L, 1, 6, 3, 0), ","));
        llOwnerSay("DONE");
    }
}
