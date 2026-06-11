float mk() { return -1.0e-30; }
default {
    state_entry() {
        float rt = mk() * 1.0e-30;
        llOwnerSay("\nRESULT: nz [" + (string)rt + "]");
        llOwnerSay("\nRESULT: atanplus " + (string)llAtan2(0.0, rt + 0));
        llOwnerSay("\nRESULT: atanraw " + (string)llAtan2(0.0, rt));
        llOwnerSay("DONE");
    }
}
