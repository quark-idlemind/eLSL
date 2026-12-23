// Linkset data: results, listing, and which writes raise linkset_data with what.
// Touches only keys beginning "zqsd", so it is safe in an object that keeps data
// of its own; it does not reset the store.  Listings are filtered to those keys.
string P = "zqsd";
say(string s) { llOwnerSay(s); }
string mine(list l) { list r; integer i; for (; i < llGetListLength(l); ++i) if (llSubStringIndex(llList2String(l, i), P) == 0) r += llGetSubString(llList2String(l, i), 4, -1); return llDumpList2String(r, ","); }
default {
    state_entry() {
        llLinksetDataDeleteFound("^zqsd", ""); llLinksetDataDeleteFound("^zqsd", "pw"); llSleep(0.5);
        state two;
    }
}
state two {
    state_entry() {
        integer free = llLinksetDataAvailable();
        say(llDumpList2String([llLinksetDataWrite(P + "A", "1"), llLinksetDataWrite(P + "A", "1"), llLinksetDataWrite(P + "A", "2"), llLinksetDataWrite(P + "A", ""), llLinksetDataWrite(P + "A", ""),
            llLinksetDataWriteProtected(P + "P", "v", "pw"), llLinksetDataWriteProtected(P + "P", "v", "pw"), llLinksetDataWriteProtected(P + "P", "v", "bad"), llLinksetDataWrite(P + "P", "z"), llLinksetDataWriteProtected(P + "P", "w", "pw"),
            llLinksetDataWriteProtected(P + "Q", "v", ""), llLinksetDataDelete(P + "nope"), llLinksetDataDelete(P + "P"), llLinksetDataDeleteProtected(P + "P", "bad"), llLinksetDataDeleteProtected(P + "P", "pw")], ","));
        say(llDumpList2String([llLinksetDataRead(P + "A"), llLinksetDataRead(P + "P"), llLinksetDataReadProtected(P + "Q", "x"), llLinksetDataRead(P + "Q")], ","));
        say("used " + (string)(free - llLinksetDataAvailable()));
        llLinksetDataWrite(P + "B", "1"); llLinksetDataWrite(P + "C", "2"); llLinksetDataWrite(P + "c", "3"); llLinksetDataWrite(P + "10", "4"); llLinksetDataWrite(P + "9", "4"); llLinksetDataWrite(P + "_", "4"); llLinksetDataWrite(P + llChar(0xe9), "5");
        say("used " + (string)(free - llLinksetDataAvailable()));
        llLinksetDataWriteProtected(P + "S", "secret", "pw");
        say("used " + (string)(free - llLinksetDataAvailable()));
        say(mine(llLinksetDataListKeys(0, 0)));
        say(mine(llLinksetDataFindKeys("^zqsd", 0, 0)) + " | " + mine(llLinksetDataFindKeys("^zqsd", 1, 2)) + " | " + mine(llLinksetDataFindKeys("^zqsd", 2, -1)) + " | " + mine(llLinksetDataFindKeys("^zqsd", 99, 0)));
        say(mine(llLinksetDataFindKeys("zqsd[0-9]", 0, 0)) + " | " + (string)llLinksetDataCountFound("zqsd[A-C]") + " | " + mine(llLinksetDataFindKeys("(", 0, 1)) + " | " + (string)llLinksetDataCountFound("zqsd["));
        say(mine(llLinksetDataFindKeys("zqsd(B|C)", 0, 0)) + " | " + mine(llLinksetDataFindKeys("(?i)zqsdb", 0, 0)) + " | " + mine(llLinksetDataFindKeys("zqsd\\d+", 0, 0)) + " | " + mine(llLinksetDataFindKeys("zqsd.$", 0, 0)));
        say(llDumpList2String(llLinksetDataDeleteFound("^zqsd[A-Z]", ""), ","));
        say(llDumpList2String(llLinksetDataDeleteFound("^zqsd[A-Z]", "pw"), ","));
        say(llDumpList2String(llLinksetDataDeleteFound("^zqsd", ""), ","));
        say("used " + (string)(free - llLinksetDataAvailable()));
        llMessageLinked(LINK_THIS, 0, "", "");
    }
    linkset_data(integer a, string n, string v) { say("ev " + (string)a + " " + n + "=" + v); }
    link_message(integer s, integer num, string m, key k) { say("DONE"); }
}
