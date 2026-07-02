// Original source form: else belongs to if(a).
integer G = 0;

default {
    state_entry() {
        integer a = llGetUnixTime() > 0;
        integer c = llGetUnixTime() < 0;
        integer i;
        if (a) {
            for (i = 0; i < 2; i++)
                if (c) llOwnerSay("x");
        }
        else
            G = 99;
        llOwnerSay("\nRESULT: braced G=" + (string)G);
        llOwnerSay("DONE");
    }
}
