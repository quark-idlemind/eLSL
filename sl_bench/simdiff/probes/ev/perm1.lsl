// Permissions nobody can give, and asking for none.
s(string x) { llOwnerSay(x); }
default {
    state_entry() { s((string)llGetPermissions() + (string)llGetPermissionsKey()); llRequestPermissions(llGetOwner(), 0); llRequestPermissions(NULL_KEY, PERMISSION_TRIGGER_ANIMATION); llRequestPermissions("junk", PERMISSION_TAKE_CONTROLS); llSetTimerEvent(2.0); s("asked"); }
    run_time_permissions(integer p) { s("rtp " + (string)p + " " + (string)llGetPermissions() + " " + (string)(llGetPermissionsKey() == llGetOwner()) + (string)(llGetPermissionsKey() == NULL_KEY)); }
    timer() { llSetTimerEvent(0); s("DONE"); }
}
