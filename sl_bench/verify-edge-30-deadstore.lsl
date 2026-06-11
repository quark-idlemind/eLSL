integer one() { return 1; }
default {
    state_entry() {
        integer x = 5;
        if (one()) jump skip;
        x = 7;
        @skip;
        llOwnerSay("\nRESULT: x " + (string)x);
        llOwnerSay("DONE");
    }
}
