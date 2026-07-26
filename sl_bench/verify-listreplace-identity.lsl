// Tests whether real SL satisfies
//   llListReplaceList(dest, src, a, b) == llListInsertList(llDeleteSubList(dest, a, b), src, a)
// If yes for ALL pairs (incl. doubly-out-of-range corners), elslsim can
// implement llListReplaceList as that composition.  Flags <<DIFF on mismatch.
default {
    state_entry() {
        list L = [10, 20, 30, 40, 50];
        list S = [97, 98];
        list pairs = [
            1,3,  0,4,  2,2,  3,1,  4,0,
            -1,-1, -2,-1, 0,-1, 2,-1, -1,-3, -1,2,
            5,5,  7,7,  7,2,  2,7,  5,2,  7,9,
            -6,-6, 0,-6, -6,0, -6,-8, -8,-6, -10,2, 10,-10, -10,10, 100,100, -100,-100
        ];
        integer i;
        for (i = 0; i < llGetListLength(pairs); i += 2) {
            integer a = llList2Integer(pairs, i);
            integer b = llList2Integer(pairs, i + 1);
            string direct = llDumpList2String(llListReplaceList(L, S, a, b), ",");
            string comp = llDumpList2String(llListInsertList(llDeleteSubList(L, a, b), S, a), ",");
            string flag = "OK";
            if (direct != comp) flag = "<<DIFF";
            llOwnerSay("\nRESULT: [" + (string)a + "," + (string)b + "] direct=" + direct + " | comp=" + comp + " " + flag);
        }
        llOwnerSay("DONE");
    }
}
