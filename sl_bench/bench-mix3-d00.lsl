integer u_int(integer p) { return p + 1; }
integer u_in2(integer p) { return p + 2; }
integer u_zer() { return 7; }
float u_float(integer p) { return (float)p; }
key u_key(integer p) { return (key)((string)p); }
string u_str(integer p) { return (string)p; }
u_void(integer p) { llSetText((string)p, <1,1,1>, 1.0); }
default {
    state_entry() {
        llOwnerSay("\nRESULT: mix3_d00 " + (string)llGetUsedMemory());
        llOwnerSay("DONE");
    }
}
