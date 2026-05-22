integer g1;

probe() {
}

default {
    state_entry() {
        llOwnerSay("\nbench-decl-int-global-N1 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
