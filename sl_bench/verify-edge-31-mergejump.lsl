integer one() { return 1; }
default {
    state_entry() {
        integer a = 99;
        llOwnerSay("\nRESULT: a " + (string)a);
        if (one()) jump skip;
        integer x = one() + 4;
        @skip;
        llOwnerSay("\nRESULT: x " + (string)x);
        llOwnerSay("DONE");
    }
}
