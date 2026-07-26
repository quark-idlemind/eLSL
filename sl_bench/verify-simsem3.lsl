// verify-simsem3.lsl -- elslsim review 2026-06-10, round 3
// - llListSort within-type rule: ints sorted in their own positions,
//   floats untouched -> predict [1, 0.5, 3]
// - (float) cast of a hex string
// - llListSort descending with remainder check
default {
    state_entry() {
        llOwnerSay("\nRESULT: srt_within=" + llDumpList2String(llListSort([3, 0.5, 1], 1, 1), "|"));
        llOwnerSay("\nRESULT: srt_desc=" + llDumpList2String(llListSort([1, 3, 2], 1, 0), "|"));
        llOwnerSay("\nRESULT: fcast_hex=" + (string)((float)"0x1A"));
        llOwnerSay("\nRESULT: strsort=" + llDumpList2String(llListSort(["b", "A", "a"], 1, 1), "|"));
        llOwnerSay("DONE");
    }
}
