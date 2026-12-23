// changed() for what a script does to its own prim.  Run with --rez.
say(string s) { llOwnerSay(s); }
integer step;
next() { ++step; llSetTimerEvent(0.7); }
default {
    state_entry() { next(); }
    changed(integer c) { say((string)step + " changed " + (string)c); }
    timer() {
        say("step " + (string)step);
        if (step == 1) llSetColor(<1,0,0>, 0);
        else if (step == 2) llSetColor(<1,0,0>, 0);
        else if (step == 3) llSetAlpha(0.5, ALL_SIDES);
        else if (step == 4) llSetScale(<0.6, 0.6, 0.6>);
        else if (step == 5) llSetTexture(TEXTURE_BLANK, ALL_SIDES);
        else if (step == 6) llSetPrimitiveParams([PRIM_TYPE, PRIM_TYPE_CYLINDER, 0, <0,1,0>, 0, <0,0,0>, <1,1,0>, <0,0,0>]);
        else if (step == 7) llSetText("x", <1,1,1>, 1);
        else if (step == 8) llSetObjectName("newname");
        else if (step == 9) llOffsetTexture(0.5, 0.5, 0);
        else if (step == 10) llSetPrimitiveParams([PRIM_COLOR, 0, <0,1,0>, 1, PRIM_SIZE, <1,1,1>, PRIM_TEXTURE, 0, TEXTURE_PLYWOOD, <1,1,0>, <0,0,0>, 0]);
        else if (step == 11) { llSetColor(<0,0,1>, 0); llSetScale(<0.5,0.5,0.5>); llSleep(0.5); say("slept"); }
        else if (step == 12) llSetPrimitiveParams([PRIM_FULLBRIGHT, 0, 1, PRIM_GLOW, 0, 0.1]);
        else if (step == 13) llSetLinkPrimitiveParamsFast(LINK_THIS, [PRIM_POINT_LIGHT, TRUE, <1,1,1>, 1, 10, 1]);
        else if (step == 14) llAllowInventoryDrop(TRUE);
        else if (step == 15) llSetPrimitiveParams([PRIM_MATERIAL, PRIM_MATERIAL_WOOD, PRIM_PHYSICS_SHAPE_TYPE, PRIM_PHYSICS_SHAPE_CONVEX]);
        else { llSetTimerEvent(0); say("DONE"); return; }
        next();
    }
}
