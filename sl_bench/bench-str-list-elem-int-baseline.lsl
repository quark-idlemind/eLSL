list lst;
integer g;

probe()
{
}

// Set count to the number of times the statement is found in probe.
// For the baseline this will be 0.  For most tests this will be 512.
result(string name, integer mem, integer count) {
    if (count) {
        integer old = (integer)llLinksetDataRead("mem");
        string s = llLinksetDataRead("name");
        if (s != name ) {
            llOwnerSay("Baseline is for " + s + " but test is for " + name);
        } else {
                llOwnerSay(name + " Test memory: " + (string)mem);
                llOwnerSay("\n" + name + " RESULT: " + (string)((float)(mem - old)/(float)count) + " bytes");
        }
    } else {
        llLinksetDataWrite("mem", (string)mem);
        llLinksetDataWrite("name", name);
        llOwnerSay(name + " Base memory: " + (string)mem);
    }
    llOwnerSay("RUN NEXT");
}

default {
    state_entry() {
        result("bench-str-list-elem-int", llGetUsedMemory(), 0);
    }
}
