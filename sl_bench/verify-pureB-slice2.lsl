// Triangulate llList2ListSlice start>end (inverted) behavior.
default {
    state_entry() {
        list L = [0, 1, 2, 3, 4, 5, 6];
        llOwnerSay("\nRESULT: a " + llDumpList2String(llList2ListSlice(L, 5, 1, 2, 0), ","));
        llOwnerSay("\nRESULT: b " + llDumpList2String(llList2ListSlice(L, 5, 1, 2, 1), ","));
        llOwnerSay("\nRESULT: c " + llDumpList2String(llList2ListSlice(L, 4, 2, 2, 0), ","));
        llOwnerSay("\nRESULT: d " + llDumpList2String(llList2ListSlice(L, 6, 0, 3, 0), ","));
        llOwnerSay("\nRESULT: e " + llDumpList2String(llList2ListSlice(L, 5, 1, 3, 0), ","));
        llOwnerSay("\nRESULT: f " + llDumpList2String(llList2ListSlice(L, 0, -1, 2, 0), ","));
        llOwnerSay("DONE");
    }
}
