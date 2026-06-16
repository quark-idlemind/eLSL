// Rotation math.
default {
    state_entry() {
        llOwnerSay("\nRESULT: aa2r-z90 " + (string)llAxisAngle2Rot(<0,0,1>, PI_BY_TWO));
        llOwnerSay("\nRESULT: aa2r-x180 " + (string)llAxisAngle2Rot(<1,0,0>, PI));
        rotation q = llEuler2Rot(<0.3, 0.5, 0.7>);
        llOwnerSay("\nRESULT: fwd " + (string)llRot2Fwd(q));
        llOwnerSay("\nRESULT: left " + (string)llRot2Left(q));
        llOwnerSay("\nRESULT: up " + (string)llRot2Up(q));
        llOwnerSay("\nRESULT: rb-xy " + (string)llRotBetween(<1,0,0>, <0,1,0>));
        llOwnerSay("\nRESULT: rb-xz " + (string)llRotBetween(<1,0,0>, <0,0,1>));
        llOwnerSay("\nRESULT: rb-anti " + (string)llRotBetween(<1,0,0>, <-1,0,0>));
        llOwnerSay("\nRESULT: rb-same " + (string)llRotBetween(<1,0,0>, <1,0,0>));
        llOwnerSay("DONE");
    }
}
