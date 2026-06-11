default {
    state_entry() {
        llOwnerSay("\nRESULT: chain " + llDumpList2String(llListInsertList((list)1 + 2 + 3, (list)9, -1), "|"));
        llOwnerSay("\nRESULT: chain2 " + llDumpList2String(llListInsertList((list)1 + 2 + 3, (list)9, -3), "|"));
        list b = [1, 2, 3];
        llOwnerSay("\nRESULT: rt " + llDumpList2String(llListInsertList(b, [9], -1), "|"));
        llOwnerSay("\nRESULT: rt2 " + llDumpList2String(llListInsertList(b, [9], -3), "|"));
        llOwnerSay("DONE");
    }
}
