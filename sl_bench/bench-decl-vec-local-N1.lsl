probe() {
    vector L1;
}

default {
    state_entry() {
        llOwnerSay("\nbench-decl-vec-local-N1 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
