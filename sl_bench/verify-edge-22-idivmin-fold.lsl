integer big() { return -2147483648; }
default {
    state_entry() {
        integer m = big();
        llOwnerSay("\nRESULT: idivf-before");
        llOwnerSay("\nRESULT: idivf " + (string)(m / -1));
        llOwnerSay("DONE");
    }
}
