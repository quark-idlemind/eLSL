integer g;

probe()
{
    integer i;
    for (i = 0; i < 10; ++i) g = 0;
}

default {
    state_entry() {
        llOwnerSay("\nbench-unroll-loop RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
