// Defaults of a new prim, one setting to a line.  Run with --rez.
p(string n, list q) { list r = llGetPrimitiveParams(q); llOwnerSay(n + " " + (string)llGetListLength(r) + " " + llDumpList2String(r, "|")); }
default {
    state_entry() {
        llOwnerSay("status " + llDumpList2String([llGetStatus(STATUS_PHYSICS), llGetStatus(STATUS_PHANTOM), llGetStatus(STATUS_ROTATE_X), llGetStatus(STATUS_ROTATE_Y), llGetStatus(STATUS_ROTATE_Z), llGetStatus(STATUS_ROTATE_X | STATUS_ROTATE_Y | STATUS_ROTATE_Z), llGetStatus(STATUS_BLOCK_GRAB), llGetStatus(STATUS_SANDBOX), llGetStatus(STATUS_DIE_AT_EDGE), llGetStatus(STATUS_RETURN_AT_EDGE), llGetStatus(STATUS_CAST_SHADOWS), llGetStatus(STATUS_BLOCK_GRAB_OBJECT), llGetStatus(0), llGetStatus(-1)], ","));
        p("alphamode", [PRIM_ALPHA_MODE, 0]);
        p("normal", [PRIM_NORMAL, 0]);
        p("specular", [PRIM_SPECULAR, 0]);
        p("allowunsit", [PRIM_ALLOW_UNSIT]);
        p("scripted_sit", [PRIM_SCRIPTED_SIT_ONLY]);
        p("sit_target", [PRIM_SIT_TARGET]);
        p("sit_flags", [PRIM_SIT_FLAGS]);
        p("click", [PRIM_CLICK_ACTION]);
        p("projector", [PRIM_PROJECTOR]);
        p("reflection", [PRIM_REFLECTION_PROBE]);
        p("gltf", [PRIM_RENDER_MATERIAL, 0]);
        p("gltf_base", [PRIM_GLTF_BASE_COLOR, 0]);
        p("gltf_emis", [PRIM_GLTF_EMISSIVE, 0]);
        p("damage", [PRIM_DAMAGE]);
        p("health", [PRIM_HEALTH]);
        p("cast", [PRIM_CAST_SHADOWS]);
        p("temp", [PRIM_TEMP_ON_REZ]);
        p("phantom", [PRIM_PHANTOM, PRIM_PHYSICS, PRIM_PHYSICS_SHAPE_TYPE, PRIM_MATERIAL]);
        p("texgen", [PRIM_TEXGEN, 0]);
        p("text", [PRIM_TEXT]);
        p("omega", [PRIM_OMEGA]);
        p("slice", [PRIM_SLICE]);
        p("flexible", [PRIM_FLEXIBLE]);
        p("size", [PRIM_SIZE]);
        p("type", [PRIM_TYPE]);
        p("badface", [PRIM_COLOR, 6]);
        p("negface", [PRIM_COLOR, -2]);
        p("allglow", [PRIM_GLOW, ALL_SIDES]);
        p("link1", [PRIM_LINK_TARGET, 1, PRIM_NAME]);
        p("link0", [PRIM_LINK_TARGET, 0, PRIM_SIZE]);
        p("linkthis", [PRIM_LINK_TARGET, LINK_THIS, PRIM_SIZE]);
        p("linkset", [PRIM_LINK_TARGET, LINK_SET, PRIM_SIZE]);
        p("link9", [PRIM_LINK_TARGET, 9, PRIM_SIZE]);
        p("empty", []);
        p("noface", [PRIM_COLOR]);
        llOwnerSay("DONE");
    }
}
