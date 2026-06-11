default {
    state_entry() {
        integer y = 0;
        llOwnerSay("\nRESULT: zdiv-before");
        integer q = 0 / y;
        llOwnerSay("\nRESULT: zdiv-after " + (string)q);
        llOwnerSay("DONE");
    }
}
