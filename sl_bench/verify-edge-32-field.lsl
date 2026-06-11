vector mkv() { return <1.0, 2.0, 3.0>; }
default {
    state_entry() {
        vector v = mkv();
        if (v.x == v.y) llOwnerSay("\nRESULT: fld eq");
        else llOwnerSay("\nRESULT: fld neq");
        llOwnerSay("DONE");
    }
}
