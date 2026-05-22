integer sink;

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
    integer L;
}

// Set count to the number of times the statement is found in probe.
// For the baseline this will be 0.  For most tests this will be 512.
result(integer mem, integer count) {
    if (count) {
        integer old = (integer)llLinksetDataRead("mem");
        llOwnerSay("Test memory: " + (string)mem);
        llOwnerSay("Inidividual: " + (string)((float)(mem - old)/(float)count));
    } else {
        llLinksetDataWrite("mem", (string)mem);
        llOwnerSay("Base memory: " + (string)mem);
    }
}

default {
    state_entry() {
        result(llGetUsedMemory(), 0);
    }
}
