check(float x) {
    if (x == x) llOwnerSay("\nRESULT: selfeq yes");
    else llOwnerSay("\nRESULT: selfeq no");
    if (x != x) llOwnerSay("\nRESULT: selfneq yes");
    else llOwnerSay("\nRESULT: selfneq no");
}
default {
    state_entry() {
        check(llSqrt(-1.0));
        llOwnerSay("DONE");
    }
}
