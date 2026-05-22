default {
    state_entry() {
        llOwnerSay("\nbench-scope-inline-2 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
    touch_start(integer total_number) {
        llSay(0, (string)llGetOwner());
    }
    listen(integer channel, string name, key id, string message) {
        llSay(0, (string)llGetOwner());
    }
}
