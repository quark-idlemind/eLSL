// What a worn object is granted without asking, one request at a time.
integer I; integer Got;
list P = [0x4, 0x10, 0x20, 0x400, 0x800, 0x14, 0x2, 0x16, 0x0, 0x4000, 0x8000, 0x80, 0x10000000, 0x3];
ask() { Got = 0; if (I >= llGetListLength(P)) { llOwnerSay("DONE"); return; } llRequestPermissions(llGetOwner(), llList2Integer(P, I)); llOwnerSay("now " + (string)llList2Integer(P, I) + ": " + (string)llGetPermissions()); llSetTimerEvent(1.0); }
default {
    state_entry() { if (llGetAttached()) ask(); else { llOwnerSay("not worn"); ask(); } }
    run_time_permissions(integer p) { ++Got; llOwnerSay("rtp " + (string)p + " " + (string)llGetPermissions() + (string)(llGetPermissionsKey() == llGetOwner())); }
    timer() { if (!Got) llOwnerSay("silent " + (string)llGetPermissions() + (string)(llGetPermissionsKey() == llGetOwner())); ++I; ask(); }
}
