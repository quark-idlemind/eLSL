probe() {
    integer L1;
    integer L2;
    integer L3;
    integer L4;
    integer L5;
    integer L6;
    integer L7;
    integer L8;
    integer L9;
    integer L10;
}

default {
    state_entry() {
        llOwnerSay("\nbench-decl-int-local-N10 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
}
