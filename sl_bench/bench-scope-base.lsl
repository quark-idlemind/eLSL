default {
    state_entry() {
        llOwnerSay("\nbench-scope-base RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
