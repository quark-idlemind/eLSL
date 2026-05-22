test() {
    if (1) {
        integer a;
        a = 1;
    } else {
        integer b;
        b = 1;
    }
    llOwnerSay("\nbench-frame-0001 RESULT: " + (string)llGetUsedMemory() + " bytes");
    llOwnerSay("RUN NEXT");
}

default {
    state_entry() {
        test();
    }
}
