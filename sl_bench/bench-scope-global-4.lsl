key g_own;

default {
    state_entry() {
        g_own = llGetOwner();
        llOwnerSay("\nbench-scope-global-4 RESULT: " + (string)llGetUsedMemory() + " bytes");
        llOwnerSay("RUN NEXT");
    }
    touch_start(integer total_number) {
        llSay(0, (string)g_own);
    }
    listen(integer channel, string name, key id, string message) {
        llSay(0, (string)g_own);
    }
    timer() {
        llSay(0, (string)g_own);
    }
    collision_start(integer num) {
        llSay(0, (string)g_own);
    }
}
