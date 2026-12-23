// Permissions across a state change and a reset.
default {
    state_entry() { if (llGetPermissions()) { llOwnerSay("after reset " + (string)llGetPermissions()); }
        if (llGetObjectDesc() == "p3") { llOwnerSay("again " + (string)llGetPermissions()); llSetObjectDesc("(No Description)"); llOwnerSay("DONE"); return; }
        llRequestPermissions(llGetOwner(), 0x14); llMessageLinked(LINK_THIS, 0, "lm", ""); llOwnerSay("asked"); }
    link_message(integer a, integer b, string c, key d) { llOwnerSay(c); }
    run_time_permissions(integer p) { llOwnerSay("rtp " + (string)p); llTakeControls(CONTROL_FWD, TRUE, TRUE); state two; }
}
state two {
    state_entry() { llOwnerSay("two " + (string)llGetPermissions()); llReleaseControls(); llOwnerSay("released " + (string)llGetPermissions()); llRequestPermissions(llGetOwner(), 0x10); llSetTimerEvent(1.0); }
    run_time_permissions(integer p) { llOwnerSay("rtp2 " + (string)p); }
    timer() { llSetTimerEvent(0); llSetObjectDesc("p3"); llResetScript(); }
}
