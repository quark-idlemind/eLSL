probe() {
    vector L1;
    vector L2;
    vector L3;
    vector L4;
}

default {
    state_entry() {
        llOwnerSay("\nbench-decl-vec-local-N4 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
