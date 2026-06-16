// Validate llListSortStrided against live SL: chunked sort by the element at
// stride_index, key index 0 and 1, negative key index, descending, and the
// non-multiple-length passthrough.
default {
    state_entry() {
        list a = [3, 30, 1, 10, 2, 20];
        llOwnerSay("\nRESULT: ss0 " + llDumpList2String(llListSortStrided(a, 2, 0, TRUE), ","));
        list b = ["a", 3, "b", 1, "c", 2];
        llOwnerSay("\nRESULT: ss1 " + llDumpList2String(llListSortStrided(b, 2, 1, TRUE), ","));
        llOwnerSay("\nRESULT: ssneg " + llDumpList2String(llListSortStrided(b, 2, -1, TRUE), ","));
        llOwnerSay("\nRESULT: ssdesc " + llDumpList2String(llListSortStrided(a, 2, 0, FALSE), ","));
        llOwnerSay("\nRESULT: ssodd " + llDumpList2String(llListSortStrided([1, 2, 3], 2, 0, TRUE), ","));
        llOwnerSay("DONE");
    }
}
