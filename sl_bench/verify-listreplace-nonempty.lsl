// Characterizes real-SL llListReplaceList with a NON-empty src across in/out
// of bounds, to fix elslsim's LLListReplaceList completely.  Hypothesis: it
// equals llListInsertList(llDeleteSubList(dest,a,b), src, <point>).  Capture
// real outputs and derive the insertion point.
default {
    state_entry() {
        list L = [10, 20, 30, 40, 50];
        list S = [97, 98];
        list pairs = [
            1,3,  0,4,  2,2,  3,1,  4,0,     // in-range forward/equal/inverted
            -1,-1, -2,-1, 0,-1, 2,-1,        // negative / mixed
            5,5,  7,7,  7,2,  2,7,  5,2,     // start at/past end
            -6,-6, 0,-6, -6,0, 10,-10, -10,10
        ];
        integer i;
        for (i = 0; i < llGetListLength(pairs); i += 2) {
            integer a = llList2Integer(pairs, i);
            integer b = llList2Integer(pairs, i + 1);
            llOwnerSay("\nRESULT: [" + (string)a + "," + (string)b + "] rep=" +
                llDumpList2String(llListReplaceList(L, S, a, b), ","));
        }
        llOwnerSay("DONE");
    }
}
