probe() {
    vector L1;
    vector L2;
    vector L3;
    vector L4;
    vector L5;
}

default {
    state_entry() {
        llOwnerSay("\nbench-decl-vec-local-N5 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
