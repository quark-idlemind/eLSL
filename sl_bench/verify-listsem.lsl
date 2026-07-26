// Behavioral verification (NOT a byte benchmark): confirm real Second Life
// matches the list-evaluation semantics elslsim was used as the oracle for.
// Run with: ~/bin/automate .../sl_bench/verify-listsem.lsl
// This is standard LSL (no eLSL extensions) so it uploads as-is.

string gLOG;
integer tA() { gLOG += "a"; return 1; }
integer tB() { gLOG += "b"; return 2; }
integer tC() { gLOG += "c"; return 3; }

default {
    state_entry() {
        // 1. List append: the whole [..] literal is evaluated against the
        //    pre-append list, THEN appended.  Both reads see length 1.
        // automate returns only the text AFTER "RESULT:", so the tag goes after it.
        list L = [10];
        L += [llGetListLength(L), llGetListLength(L)];
        llOwnerSay("\nRESULT: append-literal " + llList2CSV(L));

        // 2. The sequential-append form the optimizer used to produce: the
        //    second read sees the already-appended element (length 2).
        list S = [10];
        S += llGetListLength(S);
        S += llGetListLength(S);
        llOwnerSay("\nRESULT: append-split " + llList2CSV(S));

        // 3. List literal evaluates its elements left-to-right.
        gLOG = "";
        list M = [tA(), tB(), tC()];
        llOwnerSay("\nRESULT: literal-order " + gLOG + " val " + llList2CSV(M));

        // 4. List chain ((list)a + b + c) evaluates right-to-left (LSL '+').
        gLOG = "";
        list N = (list)tA() + tB() + tC();
        llOwnerSay("\nRESULT: chain-order " + gLOG + " val " + llList2CSV(N));

        llOwnerSay("DONE");
    }
}
