default {
    state_entry() {
        llOwnerSay("\nbench-scope-inline-1 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
    touch_start(integer total_number) {
        llSay(0, (string)llGetOwner());
    }
}
