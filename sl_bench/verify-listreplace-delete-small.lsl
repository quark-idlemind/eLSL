// Edge lists the n=5 matrix did not cover: empty and singleton source lists.
// rep==del for every pair confirms the equivalence is length-independent.
test(list L, integer a, integer b) {
    string r = llDumpList2String(llListReplaceList(L, [], a, b), ",");
    string d = llDumpList2String(llDeleteSubList(L, a, b), ",");
    string flag = "OK";
    if (r != d) flag = "<<DIFF";
    llOwnerSay("\nRESULT: len" + (string)llGetListLength(L) + " [" + (string)a + "," + (string)b + "] rep=" + r + " | del=" + d + " " + flag);
}
default {
    state_entry() {
        list E = [];
        list S = [99];
        test(E, 0, 0);  test(E, 0, -1); test(E, -1, 0); test(E, 5, 5); test(E, -5, -5);
        test(S, 0, 0);  test(S, 0, -1); test(S, -1, -1); test(S, 1, 1); test(S, -2, -2);
        test(S, 1, 0);  test(S, 3, 7);  test(S, -3, 0);
        llOwnerSay("DONE");
    }
}
