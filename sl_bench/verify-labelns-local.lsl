// Label/variable namespace probe: a LOCAL variable and a label with the same
// name in the SAME scope.  Companion to verify-labelns-global.lsl; expected
// output 3 if labels live in their own namespace.
default {
    state_entry() {
        integer a = 0;
        @a;
        ++a;
        if (a < 3) jump a;
        llOwnerSay("\nRESULT: local " + (string)a);
        llOwnerSay("DONE");
    }
}
