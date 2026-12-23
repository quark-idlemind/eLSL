// The memory limit up and down; getters of a face that is not there.  Run with --rez.
s(string x) { llOwnerSay(x); }
default { state_entry() {
    s("up and down " + (string)llSetMemoryLimit(40000)); s((string)llGetMemoryLimit()); s((string)llSetMemoryLimit(30000)); s((string)llSetMemoryLimit(50000));
    s((string)llGetMemoryLimit()); s((string)llSetMemoryLimit(65536)); s((string)llGetMemoryLimit()); s((string)llSetMemoryLimit(65537)); s((string)llSetMemoryLimit(0));
    llSetPrimitiveParams([PRIM_TEXTURE, ALL_SIDES, TEXTURE_BLANK, <2,3,0>, <0.25,0.5,0>, 1.5]);
    s("face 9 " + (string)llGetTextureOffset(9) + (string)llGetTextureScale(9) + (string)llGetTextureRot(9) + (string)llGetRenderMaterial(9));
    s("face -1 " + (string)llGetTextureOffset(-1) + (string)llGetTextureScale(-1) + (string)llGetTextureRot(-1) + (string)llGetRenderMaterial(-1));
    s("face 0 " + (string)llGetRenderMaterial(0));
    llOffsetTexture(0.125, 0.125, -3); s("negative " + (string)llGetTextureOffset(2));
    s(llList2CSV(llGetPrimitiveParams([PRIM_NAME, PRIM_CLICK_ACTION, 999])));
    s(llList2CSV(llGetObjectDetails(llGetKey(), [OBJECT_SIT_COUNT, OBJECT_PRIM_EQUIVALENCE, OBJECT_CLICK_ACTION, OBJECT_OMEGA, OBJECT_PRIM_COUNT, OBJECT_TOTAL_INVENTORY_COUNT, OBJECT_PHYSICS, OBJECT_PHANTOM, OBJECT_TEMP_ON_REZ, OBJECT_ATTACHED_POINT, OBJECT_SCALE, OBJECT_TEXT, OBJECT_LINK_NUMBER, OBJECT_CHARACTER_TIME, OBJECT_STREAMING_COST, OBJECT_SERVER_COST, OBJECT_PHYSICS_COST])));
    s(llList2CSV(llGetObjectDetails(llGetOwner(), [OBJECT_DESC, OBJECT_CREATOR, 999, -5])));
    s(llList2CSV(llGetObjectDetails("nosuch", [OBJECT_DESC]))+ "|" + llList2CSV(llGetObjectDetails(llGetKey(), ["1", 1.0])));
    llSetStatus(STATUS_PHANTOM, TRUE); s(llList2CSV(llGetPrimitiveParams([PRIM_PHANTOM, PRIM_PHYSICS])) + (string)llGetStatus(STATUS_PHANTOM));
    llSetPrimitiveParams([PRIM_PHANTOM, 0]); s((string)llGetStatus(STATUS_PHANTOM));
    vector p = llGetPos(); s((string)llVecDist(p, llGetCenterOfMass()));
    s("DONE");
} }
