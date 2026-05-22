test() {
    if (1) {
    } else {
    }
    llOwnerSay("\nbench-frame-base RESULT: " + (string)llGetUsedMemory() + " bytes");
    llOwnerSay("RUN NEXT");
}

default {
    state_entry() {
        test();
    }
}
