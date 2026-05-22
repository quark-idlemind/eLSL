probe() {
    integer L1;
    integer L2;
    integer L3;
    integer L4;
}

default {
    state_entry() {
        llOwnerSay("\nbench-decl-int-local-N4 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
