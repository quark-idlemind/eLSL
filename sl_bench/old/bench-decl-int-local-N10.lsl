probe()
{
    integer L1;
    integer L2;
    integer L3;
    integer L4;
    integer L5;
    integer L6;
    integer L7;
    integer L8;
    integer L9;
    integer L10;
}

// Set count to the number of times the statement is found in probe.
// For the baseline this will be 0.  For most tests this will be 512.
result(string name, integer mem, integer count) {
    if (count) {
        integer old = (integer)llLinksetDataRead("mem");
        string s = llLinksetDataRead("name");
        if (s != name ) {
            llOwnerSay("Baseline is for " + s + " but test is for " + name);
            return;
        }
        llOwnerSay(name + " Test memory: " + (string)mem);
        llOwnerSay(name + " Individual : " + (string)((float)(mem - old)/(float)count) + " bytes");
    } else {
        llLinksetDataWrite("mem", (string)mem);
        llLinksetDataWrite("name", name);
        llOwnerSay(name + " Base memory: " + (string)mem);
    }
}

default {
    state_entry() {
        result("bench-decl-int-local-N10", llGetUsedMemory(), 0);
    }
}
