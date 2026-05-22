probe() {
    integer L1;
}

default {
    state_entry() {
        llOwnerSay("\nbench-decl-int-local-N1 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
