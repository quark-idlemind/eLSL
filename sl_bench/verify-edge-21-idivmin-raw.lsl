integer den() { return -1; }
default {
    state_entry() {
        integer m = -2147483648;
        llOwnerSay("\nRESULT: idiv-before");
        llOwnerSay("\nRESULT: idiv " + (string)(m / den()));
        llOwnerSay("DONE");
    }
}
