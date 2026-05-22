probe() {
}

default {
    state_entry() {
        llOwnerSay("\nbench-decl-N0 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
