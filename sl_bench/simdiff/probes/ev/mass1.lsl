// The mass of each shape.  It is worked out some time after the change, so wait.  Run with --rez.
s(string x) { llOwnerSay(x); }
m(string n, list p) { llSetPrimitiveParams([PRIM_SIZE, <1,1,1>, PRIM_SLICE, <0,1,0>] + p); llSleep(1.0); s(n + " " + (string)llRound(llGetMass() * 1000)); }
default { state_entry() {
    m("box", [PRIM_TYPE, 0, 0, <0,1,0>, 0.0, <0,0,0>, <1,1,0>, <0,0,0>]);
    m("box size", [PRIM_SIZE, <0.5,2,3>]);
    m("box cut", [PRIM_TYPE, 0, 0, <0,0.5,0>, 0.0, <0,0,0>, <1,1,0>, <0,0,0>]);
    m("box cut2", [PRIM_TYPE, 0, 0, <0.125,0.25,0>, 0.0, <0,0,0>, <1,1,0>, <0,0,0>]);
    m("box hollow", [PRIM_TYPE, 0, 0, <0,1,0>, 0.5, <0,0,0>, <1,1,0>, <0,0,0>]);
    m("box taper", [PRIM_TYPE, 0, 0, <0,1,0>, 0.0, <0,0,0>, <0.5,0.5,0>, <0,0,0>]);
    m("box shear", [PRIM_TYPE, 0, 0, <0,1,0>, 0.0, <0,0,0>, <1,1,0>, <0.5,0,0>]);
    m("box twist", [PRIM_TYPE, 0, 0, <0,1,0>, 0.0, <0,0.5,0>, <1,1,0>, <0,0,0>]);
    m("box slice", [PRIM_TYPE, 0, 0, <0,1,0>, 0.0, <0,0,0>, <1,1,0>, <0,0,0>, PRIM_SLICE, <0.2,0.7,0>]);
    m("cylinder", [PRIM_TYPE, 1, 0, <0,1,0>, 0.0, <0,0,0>, <1,1,0>, <0,0,0>]);
    m("cyl hollow", [PRIM_TYPE, 1, 0, <0,1,0>, 0.5, <0,0,0>, <1,1,0>, <0,0,0>]);
    m("prism", [PRIM_TYPE, 2, 0, <0,1,0>, 0.0, <0,0,0>, <1,1,0>, <0,0,0>]);
    m("sphere", [PRIM_TYPE, 3, 0, <0,1,0>, 0.0, <0,0,0>, <0,1,0>]);
    m("torus", [PRIM_TYPE, 4, 0, <0,1,0>, 0.0, <0,0,0>, <1,0.25,0>, <0,0,0>, <0,1,0>, <0,0,0>, 1.0, 0.0, 0.0]);
    m("tube", [PRIM_TYPE, 5, 0, <0,1,0>, 0.0, <0,0,0>, <1,0.25,0>, <0,0,0>, <0,1,0>, <0,0,0>, 1.0, 0.0, 0.0]);
    m("ring", [PRIM_TYPE, 6, 0, <0,1,0>, 0.0, <0,0,0>, <1,0.25,0>, <0,0,0>, <0,1,0>, <0,0,0>, 1.0, 0.0, 0.0]);
    m("prim phys none", [PRIM_TYPE, 0, 0, <0,1,0>, 0.0, <0,0,0>, <1,1,0>, <0,0,0>, PRIM_PHYSICS_SHAPE_TYPE, 2]);
    s("DONE");
} }
