vector sink;

probe()
{
    vector L1;
    vector L2;
    vector L3;
    vector L4;
    vector L5;
    vector L6;
    vector L7;
    vector L8;
    vector L9;
    vector L;
}

// Set count to the number of times the statement is found in probe.
// For the baseline this will be 0.  For most tests this will be 512.
result(string name, integer mem, integer count) {
    if (count) {
        integer old = (integer)llLinksetDataRead("mem");
        llOwnerSay(name + " Test memory: " + (string)mem);
        llOwnerSay(name + " Individual : " + (string)((float)(mem - old)/(float)count) + " bytes");
    } else {
        llLinksetDataWrite("mem", (string)mem);
        llOwnerSay(name + " Base memory: " + (string)mem);
    }
}

default {
    state_entry() {
        result("bench-vec-read-local10", llGetUsedMemory(), 0);
    }
}
