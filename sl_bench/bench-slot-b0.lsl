integer u_int(integer p) { return p + 1; }
float u_float(integer p) { return (float)p; }
u_void(integer p) { llSetText((string)p, <1,1,1>, 1.0); }
default {
    state_entry() {
        llOwnerSay("\nRESULT: ret_b0 " + (string)llGetUsedMemory());
        llOwnerSay("DONE");
    }
}
