// Rezzed-object wave (2026-06-17): physics/dynamics state that is ignored on an
// attachment.  Single rezzed cube.  Validates QUERYABLE STATIC STATE only (a
// static object reads zero vel/accel/omega; status bits round-trip; stored
// force) -- NOT integrated motion, which a one-shot probe can't capture.
//
// NON-DESTRUCTIVE: this probe deliberately does NOT enable STATUS_PHYSICS.  An
// earlier version toggled it on/off synchronously, and even though SL never
// stepped the sim within the event it still nudged the object's position (the
// physics enable un-penetrates / snaps the object), which left it displaced.
// The physical-force read added nothing the non-physical read didn't already
// show (force is stored regardless), so it is dropped.  Only PHANTOM / BLOCK_GRAB
// are toggled (they do not move the object) and both are snapshotted + restored.
//
// SL ground truth (2026-06-17 live):
//   vel/accel/omega = <0,0,0>; def-* status all 0; set-phantom/blockgrab = 1;
//   force-nonphys = <10,0,0> (SL stores the force even while non-physical).
default {
    state_entry() {
        integer phan0 = llGetStatus(STATUS_PHANTOM);
        integer grab0 = llGetStatus(STATUS_BLOCK_GRAB);

        // --- static-object dynamics queries (expect zero) ---
        llOwnerSay("\nRESULT: vel " + (string)llGetVel());
        llOwnerSay("\nRESULT: accel " + (string)llGetAccel());
        llOwnerSay("\nRESULT: omega " + (string)llGetOmega());

        // --- default status bits ---
        llOwnerSay("\nRESULT: def-physics " + (string)llGetStatus(STATUS_PHYSICS));
        llOwnerSay("\nRESULT: def-phantom " + (string)phan0);
        llOwnerSay("\nRESULT: def-blockgrab " + (string)grab0);
        llOwnerSay("\nRESULT: def-dieatedge " + (string)llGetStatus(STATUS_DIE_AT_EDGE));

        // --- status round-trips (non-moving bits only) ---
        llSetStatus(STATUS_PHANTOM, TRUE);
        llOwnerSay("\nRESULT: set-phantom " + (string)llGetStatus(STATUS_PHANTOM));
        llSetStatus(STATUS_PHANTOM, phan0);
        llSetStatus(STATUS_BLOCK_GRAB, TRUE);
        llOwnerSay("\nRESULT: set-blockgrab " + (string)llGetStatus(STATUS_BLOCK_GRAB));
        llSetStatus(STATUS_BLOCK_GRAB, grab0);

        // --- force readback while non-physical (object stays put) ---
        llSetForce(<10.0, 0.0, 0.0>, FALSE);
        llOwnerSay("\nRESULT: force-nonphys " + (string)llGetForce());
        llSetForce(ZERO_VECTOR, FALSE);

        // --- confirm restoration (no position change is possible here) ---
        integer ok = (llGetStatus(STATUS_PHANTOM) == phan0)
                   && (llGetStatus(STATUS_BLOCK_GRAB) == grab0);
        llOwnerSay("\nRESULT: restored " + (string)ok);
        llOwnerSay("DONE");
    }
}
