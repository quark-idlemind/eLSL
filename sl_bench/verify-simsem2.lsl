// verify-simsem2.lsl -- elslsim review 2026-06-10, round 2
// Discriminators left open by verify-simsem.lsl:
//   - llModPow negative BASE (signed -> 4 / -3; unsigned 32-bit -> 1 / 4)
//   - llListSort vector ordering (magnitude -> 9 first; string -> 10 first)
//   - llListSort mixed int/float (numeric -> 1.9 first; int-truncating -> 2 first)
//   - llCSV2List multiple leading spaces
//   - llListInsertList negative / very negative position
//   - llList2Rot / llList2String element conversions
default {
    state_entry() {
        llOwnerSay("\nRESULT: mp_negbase2=" + (string)llModPow(-2, 2, 5));
        llOwnerSay("\nRESULT: mp_negbase3=" + (string)llModPow(-2, 3, 5));
        llOwnerSay("\nRESULT: srt_mag=" + llDumpList2String(llListSort([<10.0,0.0,0.0>, <9.0,0.0,0.0>], 1, 1), "|"));
        llOwnerSay("\nRESULT: srt_mix=" + llDumpList2String(llListSort([2, 1.9], 1, 1), "|"));
        llOwnerSay("\nRESULT: csv_lead=[" + llDumpList2String(llCSV2List("  a  ,b"), "|") + "]");
        llOwnerSay("\nRESULT: ins_neg1=" + llDumpList2String(llListInsertList([0,1,2], [9], -1), ","));
        llOwnerSay("\nRESULT: ins_neg5=" + llDumpList2String(llListInsertList([0,1,2], [9], -5), ","));
        llOwnerSay("\nRESULT: l2r_str=" + (string)llList2Rot(["<1,2,3,4>"], 0));
        llOwnerSay("\nRESULT: l2s_vec=" + llList2String([<1.0,2.0,3.0>], 0));
        llOwnerSay("DONE");
    }
}
