integer pick() { return 2; }
default {
    state_entry() {
        integer x = 5;
        $switch (pick()) {
        $case 1:
            x = 7;
            $break;
        $case 2:
            llOwnerSay("\nRESULT: case2");
            $break;
        }
        llOwnerSay("\nRESULT: x " + (string)x);
        llOwnerSay("DONE");
    }
}
