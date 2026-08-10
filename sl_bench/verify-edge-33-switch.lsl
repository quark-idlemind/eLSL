integer pick() { return 2; }
default {
    state_entry() {
        integer x = 5;
        // No $break: a $switch is Go-style, so a case ends by itself.  A
        // $break here would mean "leave the enclosing loop", and there is
        // no loop, so it would be E4040.
        $switch (pick()) {
        $case 1:
            x = 7;
        $case 2:
            llOwnerSay("\nRESULT: case2");
        }
        llOwnerSay("\nRESULT: x " + (string)x);
        llOwnerSay("DONE");
    }
}
