integer g;

probe()
{
    g = 0;
    g = 0;
    g = 0;
    g = 0;
    g = 0;
    g = 0;
    g = 0;
    g = 0;
}

default {
    state_entry() {
        llOwnerSay("\nbench-unroll-flat-N8 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
