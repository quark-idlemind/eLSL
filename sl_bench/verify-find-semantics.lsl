// Semantic probe for llListFindStrided and llListFindListNext.
// Not a byte-cost benchmark -- each RESULT line reports a returned integer so
// we can determine exact SL semantics before designing the $find lowering and
// the elslsim models.  automate captures text after "RESULT:" and advances on
// "DONE".

default {
    state_entry() {
        // Stride-3 list, 3 entries; every value distinct so the matched index
        // is unambiguous.  Layout (flat index : value):
        //   0:10 1:11 2:12   3:20 4:21 5:22   6:30 7:31 8:32
        list src = [10, 11, 12, 20, 21, 22, 30, 31, 32];

        // -- Q1: does llListFindStrided return a FLAT index or a STRIDED ordinal?
        // entry1 leading field = 20 -> flat 3, ordinal 1
        llOwnerSay("\nRESULT: Q1-lead20 " + (string)llListFindStrided(src, [20], 0, -1, 3));
        // entry2 leading field = 30 -> flat 6, ordinal 2
        llOwnerSay("\nRESULT: Q1-lead30 " + (string)llListFindStrided(src, [30], 0, -1, 3));

        // -- Q2: can `start` target a NON-leading column?
        // entry1 middle field = 21 at flat 4; start=1 stride 3 tests 1,4,7
        llOwnerSay("\nRESULT: Q2-mid21-start1 " + (string)llListFindStrided(src, [21], 1, -1, 3));
        // control: 21 with start=0 tests 0,3,6 -> should MISS (-1) if truly strided
        llOwnerSay("\nRESULT: Q2-mid21-start0 " + (string)llListFindStrided(src, [21], 0, -1, 3));
        // entry2 trailing field = 32 at flat 8; start=2 stride 3 tests 2,5,8
        llOwnerSay("\nRESULT: Q2-trail32-start2 " + (string)llListFindStrided(src, [32], 2, -1, 3));

        // -- Q2 misc: not-found sentinel and `end` parameter
        llOwnerSay("\nRESULT: Q2-missing " + (string)llListFindStrided(src, [999], 0, -1, 3));
        // 30 is at flat 6; end=5 should exclude it -> -1
        llOwnerSay("\nRESULT: Q2-end5-30 " + (string)llListFindStrided(src, [30], 0, 5, 3));

        // -- Q2 bonus: multi-element contiguous test (future AND-match)
        // [20,21] occurs contiguously at flat 3
        llOwnerSay("\nRESULT: Q2-multi-2021 " + (string)llListFindStrided(src, [20, 21], 0, -1, 3));

        // -- Type sensitivity (underpins the struct-literal cast fix):
        // stride-2 list, key leading field.  flat: 0:(key)abc 1:0 2:(key)def 3:0
        list ks = [(key)"abc", 0, (key)"def", 0];
        // searching for a key should match the key element
        llOwnerSay("\nRESULT: typ-keymatch " + (string)llListFindStrided(ks, [(key)"def"], 0, -1, 2));
        // searching for the same text as a STRING should NOT match a key element
        llOwnerSay("\nRESULT: typ-strmatch " + (string)llListFindStrided(ks, ["def"], 0, -1, 2));

        // -- Q3: llListFindListNext(src, test, instance)
        // dup layout (index:value): 0:5 1:7 2:5 3:7 4:5
        list dup = [5, 7, 5, 7, 5];
        llOwnerSay("\nRESULT: Q3-5-inst0 " + (string)llListFindListNext(dup, [5], 0));
        llOwnerSay("\nRESULT: Q3-5-inst1 " + (string)llListFindListNext(dup, [5], 1));
        llOwnerSay("\nRESULT: Q3-5-inst2 " + (string)llListFindListNext(dup, [5], 2));
        llOwnerSay("\nRESULT: Q3-5-instNeg1 " + (string)llListFindListNext(dup, [5], -1));
        llOwnerSay("\nRESULT: Q3-5-instNeg2 " + (string)llListFindListNext(dup, [5], -2));
        llOwnerSay("\nRESULT: Q3-5-inst3oob " + (string)llListFindListNext(dup, [5], 3));
        llOwnerSay("\nRESULT: Q3-75-inst0 " + (string)llListFindListNext(dup, [7, 5], 0));
        llOwnerSay("\nRESULT: Q3-75-inst1 " + (string)llListFindListNext(dup, [7, 5], 1));

        llOwnerSay("DONE");
    }
}
