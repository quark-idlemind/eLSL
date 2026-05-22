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
            llOwnerSay("\nBaseline is for " + s + " but test is for " + name);
            return;
        }
        llOwnerSay("\n" + name + " Test memory: " + (string)mem);
        llOwnerSay("\n" + name + " Individual : " + (string)((float)(mem - old)/(float)count) + " bytes");
    } else {
        llLinksetDataWrite("mem", (string)mem);
        llLinksetDataWrite("name", name);
        llOwnerSay("\n" + name + " Base memory: " + (string)mem);
    }
}

default {
    state_entry() {
        result("bench-op-if-truthy-neq", llGetUsedMemory(), 0);
    }
}
