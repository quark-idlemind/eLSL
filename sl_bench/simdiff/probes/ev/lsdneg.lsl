default {
    state_entry() {
        llLinksetDataWrite("zqsdA", "1"); llLinksetDataWrite("zqsdB", "1"); llLinksetDataWrite("zqsdC", "1");
        llOwnerSay(llDumpList2String(llLinksetDataFindKeys("^zqsd", -1, 2), ","));
        llOwnerSay(llDumpList2String(llLinksetDataFindKeys("^zqsd", -5, 0), ","));
        llOwnerSay(llDumpList2String(llLinksetDataFindKeys("^zqsd", 1, -1), ","));
        llOwnerSay(llDumpList2String(llLinksetDataFindKeys("^zqsd", 7, 0), ","));
        llLinksetDataDeleteFound("^zqsd", ""); llOwnerSay("DONE");
    }
}
