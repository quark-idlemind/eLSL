// Read-only: capture the live numeric value of every OBJECT_* detail code the
// simulator defines (sim.go), so its constant table + llGetObjectDetails switch
// can be corrected to real-SL numbering.  The sim packs these sequentially
// 9..30, which does NOT match SL.
default {
    state_entry() {
        llOwnerSay("\nRESULT: RUNNING_SCRIPT_COUNT " + (string)OBJECT_RUNNING_SCRIPT_COUNT);
        llOwnerSay("\nRESULT: TOTAL_SCRIPT_COUNT " + (string)OBJECT_TOTAL_SCRIPT_COUNT);
        llOwnerSay("\nRESULT: SCRIPT_MEMORY " + (string)OBJECT_SCRIPT_MEMORY);
        llOwnerSay("\nRESULT: SCRIPT_TIME " + (string)OBJECT_SCRIPT_TIME);
        llOwnerSay("\nRESULT: CHARACTER_TIME " + (string)OBJECT_CHARACTER_TIME);
        llOwnerSay("\nRESULT: ROOT " + (string)OBJECT_ROOT);
        llOwnerSay("\nRESULT: ATTACHED_POINT " + (string)OBJECT_ATTACHED_POINT);
        llOwnerSay("\nRESULT: PATHFINDING_TYPE " + (string)OBJECT_PATHFINDING_TYPE);
        llOwnerSay("\nRESULT: PHYSICS " + (string)OBJECT_PHYSICS);
        llOwnerSay("\nRESULT: PHANTOM " + (string)OBJECT_PHANTOM);
        llOwnerSay("\nRESULT: TEMP_ON_REZ " + (string)OBJECT_TEMP_ON_REZ);
        llOwnerSay("\nRESULT: RENDER_WEIGHT " + (string)OBJECT_RENDER_WEIGHT);
        llOwnerSay("\nRESULT: HOVER_HEIGHT " + (string)OBJECT_HOVER_HEIGHT);
        llOwnerSay("\nRESULT: BODY_SHAPE_TYPE " + (string)OBJECT_BODY_SHAPE_TYPE);
        llOwnerSay("\nRESULT: LAST_OWNER_ID " + (string)OBJECT_LAST_OWNER_ID);
        llOwnerSay("\nRESULT: CLICK_ACTION " + (string)OBJECT_CLICK_ACTION);
        llOwnerSay("\nRESULT: OMEGA " + (string)OBJECT_OMEGA);
        llOwnerSay("\nRESULT: PRIM_EQUIVALENCE " + (string)OBJECT_PRIM_EQUIVALENCE);
        llOwnerSay("\nRESULT: SERVER_COST " + (string)OBJECT_SERVER_COST);
        llOwnerSay("\nRESULT: STREAMING_COST " + (string)OBJECT_STREAMING_COST);
        llOwnerSay("\nRESULT: PHYSICS_COST " + (string)OBJECT_PHYSICS_COST);
        llOwnerSay("\nRESULT: REZZER_KEY " + (string)OBJECT_REZZER_KEY);
        llOwnerSay("\nRESULT: PRIM_COUNT " + (string)OBJECT_PRIM_COUNT);
        llOwnerSay("\nRESULT: TOTAL_INVENTORY_COUNT " + (string)OBJECT_TOTAL_INVENTORY_COUNT);
        llOwnerSay("\nRESULT: SCALE " + (string)OBJECT_SCALE);
        llOwnerSay("DONE");
    }
}
