integer big() { return -2147483648; }
default {
    state_entry() {
        llOwnerSay("\nRESULT: abs-before");
        llOwnerSay("\nRESULT: abs " + (string)llAbs(big()));
        llOwnerSay("DONE");
    }
}
