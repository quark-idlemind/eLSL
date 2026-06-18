// Read-only: capture the live numeric values of the OBJECT_* detail codes used
// by the rezzed-object geom probe (so the sim can switch on the right numbers),
// and report the object's CURRENT position (it was nudged by the physics probe).
default {
    state_entry() {
        llOwnerSay("\nRESULT: c-prim-count " + (string)OBJECT_PRIM_COUNT);
        llOwnerSay("\nRESULT: c-scale " + (string)OBJECT_SCALE);
        llOwnerSay("\nRESULT: c-body-shape " + (string)OBJECT_BODY_SHAPE_TYPE);
        llOwnerSay("\nRESULT: c-root " + (string)OBJECT_ROOT);
        llOwnerSay("\nRESULT: c-physics " + (string)OBJECT_PHYSICS);
        llOwnerSay("\nRESULT: c-phantom " + (string)OBJECT_PHANTOM);
        llOwnerSay("\nRESULT: c-total-inv " + (string)OBJECT_TOTAL_INVENTORY_COUNT);
        llOwnerSay("\nRESULT: cur-pos " + (string)llGetPos());
        llOwnerSay("\nRESULT: cur-phys " + (string)llGetStatus(STATUS_PHYSICS));
        llOwnerSay("DONE");
    }
}
