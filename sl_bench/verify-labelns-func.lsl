// Label/variable namespace probe: a user FUNCTION and a label with the same
// name (shrink-names renames functions too).  Expected output 9 (2 loop
// iterations + a() returning 7) if labels live in their own namespace.
integer a() { return 7; }

default {
    state_entry() {
        integer i = 0;
        @a;
        ++i;
        if (i < 2) jump a;
        llOwnerSay("\nRESULT: func " + (string)(i + a()));
        llOwnerSay("DONE");
    }
}
