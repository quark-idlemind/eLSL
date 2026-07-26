// Broad matrix: is llListReplaceList(L, [], a, b) == llDeleteSubList(L, a, b)
// for ALL index pairs in real SL?  Each RESULT line flags OK / <<DIFF.  Run
// live (ground truth) and `automate --sim`; live <<DIFF would mean the
// optimizer rewrite is unsafe for that pair, while a live-vs-sim mismatch is an
// elslsim bug.
default {
    state_entry() {
        list L = [10, 20, 30, 40, 50];
        list pairs = [
            1,3,  0,4,  2,2,  0,0,  4,4,     // forward / equal in-range
            3,1,  4,0,  2,1,                 // inverted in-range
            -1,-1, -2,-1, -4,-2, -5,-1,      // negative in-range
            -1,-3, -1,-5,                    // negative inverted
            0,-1, -1,0, 2,-1, -1,2, -3,3,    // mixed sign
            5,5,  7,7,  7,9,  7,2,  2,7,     // start at/past end
            5,9,  5,2,                       // start == n
            -6,-6, 0,-6, -6,0, -7,-6, -10,2, // out low
            10,-10, -10,10, 100,100, -100,-100
        ];
        integer i;
        integer n = llGetListLength(pairs);
        for (i = 0; i < n; i += 2) {
            integer a = llList2Integer(pairs, i);
            integer b = llList2Integer(pairs, i + 1);
            string r = llDumpList2String(llListReplaceList(L, [], a, b), ",");
            string d = llDumpList2String(llDeleteSubList(L, a, b), ",");
            string flag = "OK";
            if (r != d) flag = "<<DIFF";
            llOwnerSay("\nRESULT: [" + (string)a + "," + (string)b + "] rep=" + r + " | del=" + d + " " + flag);
        }
        llOwnerSay("DONE");
    }
}
