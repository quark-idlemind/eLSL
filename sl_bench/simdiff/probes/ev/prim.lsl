// What a fresh one-prim object says about itself.
say(string s) { llOwnerSay(s); }
default {
    state_entry() {
        say("link " + (string)llGetLinkNumber() + " prims " + (string)llGetNumberOfPrims() + " sides " + (string)llGetNumberOfSides() + " attached " + (string)llGetAttached());
        say("scale " + (string)llGetScale() + " rot " + (string)llGetRot() + (string)llGetLocalRot() + (string)llGetRootRotation());
        say("name " + llGetObjectName() + "|" + llGetObjectDesc() + "|" + llGetScriptName());
        say("linkname " + llGetLinkName(0) + "|" + llGetLinkName(1) + "|" + llGetLinkName(2) + "|" + llGetLinkName(LINK_THIS) + "|" + llGetLinkName(LINK_ROOT));
        say("linkkey " + (string)(llGetLinkKey(0) == llGetKey()) + (string)(llGetLinkKey(1) == llGetKey()) + (string)llGetLinkKey(2) + (string)(llGetLinkKey(LINK_THIS) == llGetKey()));
        say("inv " + (string)llGetInventoryNumber(INVENTORY_ALL) + (string)llGetInventoryNumber(INVENTORY_SCRIPT) + "|" + llGetInventoryName(INVENTORY_SCRIPT, 5) + "|" + (string)llGetInventoryType("nope") + "|" + (string)llGetInventoryType(llGetScriptName()) + "|" + (string)llGetInventoryKey("nope") + "|" + (string)llGetInventoryPermMask("nope", MASK_OWNER) + "|" + (string)llGetInventoryCreator("nope"));
        say("perms " + (string)llGetPermissions() + (string)llGetPermissionsKey() + " start " + (string)llGetStartParameter() + " status " + (string)llGetStatus(STATUS_PHYSICS) + (string)llGetStatus(STATUS_PHANTOM) + (string)llGetStatus(STATUS_ROTATE_X) + (string)llGetStatus(STATUS_ROTATE_Y));
        say("tex " + (string)llGetTexture(0) + (string)llGetColor(0) + (string)llGetAlpha(0) + (string)llGetTextureScale(0) + (string)llGetTextureOffset(0) + (string)llGetTextureRot(0) + (string)llGetColor(-1) + (string)llGetAlpha(-1) + (string)llGetColor(99) + (string)llGetAlpha(99));
        say("mem " + (string)llGetMemoryLimit() + " vel " + (string)llGetVel() + (string)llGetOmega() + (string)llGetForce() + (string)llGetTorque() + (string)llGetAccel());
        say("pp " + llDumpList2String(llGetPrimitiveParams([PRIM_TYPE, PRIM_MATERIAL, PRIM_PHYSICS, PRIM_TEMP_ON_REZ, PRIM_PHANTOM, PRIM_SIZE, PRIM_TEXTURE, 0, PRIM_COLOR, 0]), "|"));
        say("pp " + llDumpList2String(llGetPrimitiveParams([PRIM_BUMP_SHINY, 0, PRIM_FULLBRIGHT, 0, PRIM_FLEXIBLE, PRIM_TEXGEN, 0, PRIM_POINT_LIGHT, PRIM_GLOW, 0, PRIM_TEXT, PRIM_NAME, PRIM_DESC, PRIM_ROT_LOCAL, PRIM_PHYSICS_SHAPE_TYPE, PRIM_OMEGA, PRIM_SLICE]), "|"));
        say("pp " + llDumpList2String(llGetPrimitiveParams([PRIM_NORMAL, 0, PRIM_SPECULAR, 0, PRIM_ALPHA_MODE, 0, PRIM_CLICK_ACTION, PRIM_ALLOW_UNSIT, PRIM_SCRIPTED_SIT_ONLY, PRIM_SIT_TARGET, PRIM_SIT_FLAGS, PRIM_LINK_TARGET, 0, PRIM_NAME]), "|"));
        say("pp " + llDumpList2String(llGetPrimitiveParams([999, PRIM_NAME]), "|") + "/" + llDumpList2String(llGetPrimitiveParams([PRIM_COLOR, 99, PRIM_NAME]), "|") + "/" + (string)llGetListLength(llGetPrimitiveParams([PRIM_COLOR, ALL_SIDES])) + "/" + llDumpList2String(llGetPrimitiveParams(["x", PRIM_NAME]), "|"));
        say("det " + (string)llGetObjectPrimCount(llGetKey()) + (string)llGetObjectPrimCount(NULL_KEY) + llKey2Name(llGetKey()) + "|" + llKey2Name(NULL_KEY) + "|" + llKey2Name("junk"));
        say("od " + llDumpList2String(llGetObjectDetails(llGetKey(), [OBJECT_NAME, OBJECT_DESC, OBJECT_VELOCITY, OBJECT_PRIM_COUNT, OBJECT_ATTACHED_POINT, OBJECT_PHYSICS, OBJECT_PHANTOM, OBJECT_TEMP_ON_REZ, 9999]), "|") + "/" + (string)llGetListLength(llGetObjectDetails(NULL_KEY, [OBJECT_NAME])));
        say("bb " + (string)llGetBoundingBox(llGetKey()) + (string)llGetGeometricCenter() + (string)llGetCenterOfMass() + (string)llGetMass() + "|" + (string)llGetObjectMass(NULL_KEY));
        say("DONE");
    }
}
