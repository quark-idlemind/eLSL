default {
    state_entry() {
        llSetLinkColor(LINK_SET, <1.0, 0.5, 0.0>, ALL_SIDES);
        llOwnerSay("\nRESULT: linkset-c " + (string)llGetColor(0));
        llRotateTexture(1.5, 0);
        list t = llGetPrimitiveParams([PRIM_TEXTURE, 0]);
        llOwnerSay("\nRESULT: rot " + (string)llList2Float(t, 3));
        llTargetOmega(<0.0, 0.0, 1.0>, 2.0, 1.0);
        list o = llGetPrimitiveParams([PRIM_OMEGA]);
        llOwnerSay("\nRESULT: omega " + (string)llList2Vector(o,0) + "|" + (string)llList2Float(o,1) + "|" + (string)llList2Float(o,2));
        llOwnerSay("DONE");
    }
}
