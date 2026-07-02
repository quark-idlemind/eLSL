// The braceless form the old If.String printer emitted.  A reparse binds
// the else to if(c), so G = 99 runs on every loop iteration.
integer G = 0;

default {
    state_entry() {
        integer a = llGetUnixTime() > 0;
        integer c = llGetUnixTime() < 0;
        integer i;
        if (a)
            for (i = 0; i < 2; i++) if (c)
                llOwnerSay("x");
        else
            G = 99;
        llOwnerSay("\nRESULT: braceless G=" + (string)G);
        llOwnerSay("DONE");
    }
}
