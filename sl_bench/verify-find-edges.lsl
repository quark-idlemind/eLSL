// Follow-up edge-case probe for llListFindStrided / llListFindListNext, to make
// the elslsim models exact.  Reports returned integers via RESULT lines.

default {
    state_entry() {
        // dup (index:value): 0:5 1:7 2:5 3:7 4:5   (three 5s, two 7s)
        list dup = [5, 7, 5, 7, 5];

        // -- llListFindListNext out-of-range instance behavior
        llOwnerSay("\nRESULT: N-5-inst3 " + (string)llListFindListNext(dup, [5], 3));   // only 3 fives (0..2)
        llOwnerSay("\nRESULT: N-5-inst4 " + (string)llListFindListNext(dup, [5], 4));
        llOwnerSay("\nRESULT: N-5-instNeg3 " + (string)llListFindListNext(dup, [5], -3)); // valid: 1st from start
        llOwnerSay("\nRESULT: N-5-instNeg4 " + (string)llListFindListNext(dup, [5], -4)); // OOB negative
        llOwnerSay("\nRESULT: N-absent-inst0 " + (string)llListFindListNext(dup, [99], 0)); // not present
        llOwnerSay("\nRESULT: N-absent-instNeg1 " + (string)llListFindListNext(dup, [99], -1));
        // empty test list
        llOwnerSay("\nRESULT: N-empty-inst0 " + (string)llListFindListNext(dup, [], 0));

        // -- llListFindStrided `end` inclusivity (does match position == end count?)
        // src stride 3: 0:10 1:11 2:12 3:20 4:21 5:22 6:30 7:31 8:32
        list src = [10, 11, 12, 20, 21, 22, 30, 31, 32];
        // 21 is at flat 4 (start=1 column).  end=4 should INCLUDE it; end=3 EXCLUDE.
        llOwnerSay("\nRESULT: S-21-end4 " + (string)llListFindStrided(src, [21], 1, 4, 3));
        llOwnerSay("\nRESULT: S-21-end3 " + (string)llListFindStrided(src, [21], 1, 3, 3));
        // negative end other than -1: does end=-3 mean "third from the end"?
        // -3 from a 9-element list = flat 6; searching leading 30 (flat6) start0
        llOwnerSay("\nRESULT: S-30-endNeg3 " + (string)llListFindStrided(src, [30], 0, -3, 3));
        // stride larger than remaining list / single check
        llOwnerSay("\nRESULT: S-bigstride " + (string)llListFindStrided(src, [30], 0, -1, 100));
        // start past end
        llOwnerSay("\nRESULT: S-startpastend " + (string)llListFindStrided(src, [10], 5, 2, 3));
        // empty test
        llOwnerSay("\nRESULT: S-empty " + (string)llListFindStrided(src, [], 0, -1, 3));

        llOwnerSay("DONE");
    }
}
