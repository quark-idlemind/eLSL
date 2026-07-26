// Confirms in-world that llListReplaceList(L, [], a, b) and
// llDeleteSubList(L, a, b) AGREE only for in-bounds / equal indices and
// DIVERGE on out-of-bounds ranges -- the basis for the optimizer's guard on
// the llListReplaceList->llDeleteSubList rewrite (script/optimize-rewrite.go,
// safeReplaceToDelete).  Run live, then `automate --sim`, and diff: any
// mismatch is an elslsim edge-model gap.
default {
    state_entry() {
        list L = [10, 20, 30, 40, 50];

        // Equal indices: must AGREE in every position.
        llOwnerSay("\nRESULT: rep_in=" + llDumpList2String(llListReplaceList(L, [], 2, 2), ","));
        llOwnerSay("\nRESULT: del_in=" + llDumpList2String(llDeleteSubList(L, 2, 2), ","));
        llOwnerSay("\nRESULT: rep_low=" + llDumpList2String(llListReplaceList(L, [], -6, -6), ","));
        llOwnerSay("\nRESULT: del_low=" + llDumpList2String(llDeleteSubList(L, -6, -6), ","));
        llOwnerSay("\nRESULT: rep_high=" + llDumpList2String(llListReplaceList(L, [], 7, 7), ","));
        llOwnerSay("\nRESULT: del_high=" + llDumpList2String(llDeleteSubList(L, 7, 7), ","));

        // Non-negative literal range a<=b: must AGREE (deletes [1,3]).
        llOwnerSay("\nRESULT: rep_range=" + llDumpList2String(llListReplaceList(L, [], 1, 3), ","));
        llOwnerSay("\nRESULT: del_range=" + llDumpList2String(llDeleteSubList(L, 1, 3), ","));

        // Divergent: end before list start (0,-6) -- replace no-ops, delete empties.
        llOwnerSay("\nRESULT: rep_negend=" + llDumpList2String(llListReplaceList(L, [], 0, -6), ","));
        llOwnerSay("\nRESULT: del_negend=" + llDumpList2String(llDeleteSubList(L, 0, -6), ","));

        // Divergent: start past end (7,2) -- replace appends [] (no-op), delete keeps suffix.
        llOwnerSay("\nRESULT: rep_startpast=" + llDumpList2String(llListReplaceList(L, [], 7, 2), ","));
        llOwnerSay("\nRESULT: del_startpast=" + llDumpList2String(llDeleteSubList(L, 7, 2), ","));

        llOwnerSay("DONE");
    }
}
