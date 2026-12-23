// A new prim's text, name and description.  Run with --rez, on its own.
default { state_entry() {
    llOwnerSay(llList2CSV(llGetPrimitiveParams([PRIM_TEXT, PRIM_SIZE, PRIM_TYPE, PRIM_DESC, PRIM_SIT_FLAGS, PRIM_MATERIAL])));
    llOwnerSay("[" + llGetObjectDesc() + "] " + (string)llGetStatus(-1) + (string)llGetStatus(STATUS_ROTATE_X));
    llOwnerSay((string)llGetObjectPermMask(MASK_NEXT));
    llOwnerSay("DONE");
} }
