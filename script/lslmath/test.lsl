// LSL comparison test.  Touch the prim to run.
// Silent on pass; prints only mismatches.
// Expected values are LSL's own measured outputs (verified by running this script).

// 9 decimal places; distinguishes adjacent float32s for values in [-1, 1].
string fmt(float f) {
    if (f != f) return "NaN";                   // NaN != NaN in IEEE 754
    if (f > 3.4028234e+38)  return "Inf";
    if (f < -3.4028234e+38) return "-Inf";
    if (f == 0.0) return "0.000000000";
    string sign = "";
    if (f < 0.0) { sign = "-"; f = -f; }
    integer int_part = (integer)f;
    float frac = f - (float)int_part;
    integer frac9 = (integer)llRound(frac * 1.0e9);
    if (frac9 >= 1000000000) { int_part += 1; frac9 = 0; }
    string fs = (string)frac9;
    while (llStringLength(fs) < 9) fs = "0" + fs;
    return sign + (string)int_part + "." + fs;
}

checkF(string lbl, float got, float exp) {
    if (got != exp)
        llOwnerSay(lbl + ": got " + fmt(got) + " expected " + fmt(exp));
}

checkNaN(string lbl, float got) {
    if (got == got)
        llOwnerSay(lbl + ": expected NaN, got " + fmt(got));
}

checkR(string lbl, rotation got, rotation exp) {
    if (got.x != exp.x) llOwnerSay(lbl + ".x: got " + fmt(got.x) + " expected " + fmt(exp.x));
    if (got.y != exp.y) llOwnerSay(lbl + ".y: got " + fmt(got.y) + " expected " + fmt(exp.y));
    if (got.z != exp.z) llOwnerSay(lbl + ".z: got " + fmt(got.z) + " expected " + fmt(exp.z));
    if (got.s != exp.s) llOwnerSay(lbl + ".s: got " + fmt(got.s) + " expected " + fmt(exp.s));
}

default {
    state_entry() {
        llOwnerSay("--- running tests ---");

        // llAcos — no domain clamping; |x|>1 returns NaN
        checkF   ("llAcos(-1.0)",       llAcos(-1.0),       3.1415927);
        checkNaN ("llAcos(-1.0000002)", llAcos(-1.0000002));
        checkF   ("llAcos(0)",          llAcos(0.0),        1.5707964);
        checkF   ("llAcos(1.0)",        llAcos(1.0),        0.0);
        checkNaN ("llAcos(1.0000002)",  llAcos(1.0000002));

        // llAsin — no domain clamping; |x|>1 returns NaN
        checkF   ("llAsin(-1.0)",       llAsin(-1.0),       -1.5707964);
        checkNaN ("llAsin(-1.0000002)", llAsin(-1.0000002));
        checkF   ("llAsin(0)",          llAsin(0.0),        0.0);
        checkF   ("llAsin(1.0)",        llAsin(1.0),        1.5707964);
        checkNaN ("llAsin(1.0000002)",  llAsin(1.0000002));

        // llCos
        checkF("llCos(0)",         llCos(0.0),       1.0);
        checkF("llCos(1.0)",       llCos(1.0),       0.5403023);
        checkF("llCos(1.5707964)", llCos(1.5707964), -0.00000004371139);
        checkF("llCos(3.1415928)", llCos(3.1415928), -1.0);
        checkF("llCos(4.7123888)", llCos(4.7123888), 0.000000011924881);
        checkF("llCos(6.2831856)", llCos(6.2831856), 1.0);
        checkF("llCos(1000.0)",    llCos(1000.0),    0.56237906);

        // llSin
        checkF("llSin(0)",         llSin(0.0),       0.0);
        checkF("llSin(1.0)",       llSin(1.0),       0.84147096);
        checkF("llSin(1.5707964)", llSin(1.5707964), 1.0);
        checkF("llSin(3.1415928)", llSin(3.1415928), -0.00000008742278);
        checkF("llSin(4.7123888)", llSin(4.7123888), -1.0);
        checkF("llSin(6.2831856)", llSin(6.2831856), 0.00000017484555);
        checkF("llSin(1000.0)",    llSin(1000.0),    0.82687956);

        // llTan
        checkF("llTan(0)",         llTan(0.0),       0.0);
        checkF("llTan(1.0)",       llTan(1.0),       1.5574077);
        checkF("llTan(1.5707964)", llTan(1.5707964), -22877332.0);
        checkF("llTan(4.7123888)", llTan(4.7123888), -83858280.0);
        checkF("llTan(3.1415928)", llTan(3.1415928), 0.00000008742278);
        checkF("llTan(6.2831856)", llTan(6.2831856), 0.00000017484555);
        checkF("llTan(1000.0)",    llTan(1000.0),    1.4703242);

        // llLog
        checkF("llLog(0)",         llLog(0.0),       0.0);
        checkF("llLog(-1.0)",      llLog(-1.0),      0.0);
        checkF("llLog(1.0)",       llLog(1.0),       0.0);
        checkF("llLog(2.7182818)", llLog(2.7182818), 0.99999994);
        checkF("llLog(1000.0)",    llLog(1000.0),    6.9077554);

        // llLog10
        checkF("llLog10(0)",         llLog10(0.0),       0.0);
        checkF("llLog10(-1.0)",      llLog10(-1.0),      0.0);
        checkF("llLog10(1.0)",       llLog10(1.0),       0.0);
        checkF("llLog10(1000.0)",    llLog10(1000.0),    3.0);
        checkF("llLog10(2.7182818)", llLog10(2.7182818), 0.43429446);

        // llEuler2Rot — expected values are LSL's own measured outputs.
        // Go matches for most; 1-2 ULP platform differences (Linux/x86 libm vs
        // macOS/ARM) remain in the flagged components but are not regressions.
        checkR("E2R(<0,0,0>)",
            llEuler2Rot(<0.0, 0.0, 0.0>),
            <0.0, 0.0, 0.0, 1.0>);

        checkR("E2R(<PI,0,0>)",
            llEuler2Rot(<3.1415928, 0.0, 0.0>),
            <1.0, 0.0, 0.0, 0.0>);

        checkR("E2R(<TWO_PI,TWO_PI,TWO_PI>)",
            llEuler2Rot(<6.2831856, 6.2831856, 6.2831856>),
            <0.0, 0.0, 0.0, 1.0>);

        checkR("E2R(<HALF_PI,0,0>)",
            llEuler2Rot(<1.5707964, 0.0, 0.0>),
            <0.70710677, 0.0, 0.0, 0.70710677>);

        checkR("E2R(<0,HALF_PI,0>)",
            llEuler2Rot(<0.0, 1.5707964, 0.0>),
            <0.0, 0.70710677, 0.0, 0.70710677>);

        checkR("E2R(<0,0,HALF_PI>)",
            llEuler2Rot(<0.0, 0.0, 1.5707964>),
            <0.0, 0.0, 0.70710677, 0.70710677>);

        checkR("E2R(<0.1,HALF_PI,0>)",
            llEuler2Rot(<0.1, 1.5707964, 0.0>),
            <0.035340612, 0.7062231, 0.035340612, 0.7062231>);

        checkR("E2R(<0,-HALF_PI,0>)",
            llEuler2Rot(<0.0, -1.5707964, 0.0>),
            <0.0, -0.70710677, 0.0, 0.70710677>);

        checkR("E2R(<0.5,HALF_PI,0.5>)",
            llEuler2Rot(<0.5, 1.5707964, 0.5>),
            <0.33900508, 0.6205446, 0.33900508, 0.62054455>);

        checkR("E2R(<-0.1,-0.2,-0.30000002>)",
            llEuler2Rot(<-0.1, -0.2, -0.30000002>),
            <-0.034270797, -0.10602051, -0.14357218, 0.98334739>);

        checkR("E2R(<1,-1,1>)",
            llEuler2Rot(<1.0, -1.0, 1.0>),
            <0.16751878, -0.5709415, 0.16751877, 0.7860666>);

        checkR("E2R(<4.5,0,0>)",
            llEuler2Rot(<4.5, 0.0, 0.0>),
            <-0.7780732, 0.0, 0.0, 0.62817365>);

        checkR("E2R(<10,-20,30>)",
            llEuler2Rot(<10.0, -20.0, 30.0>),
            <-0.51089829, -0.64045924, 0.24153338, 0.52005440>);

        checkR("E2R(<-10,-0.5,0.5>)",
            llEuler2Rot(<-10.0, -0.5, 0.5>),
            <0.88286713, -0.29786387, -0.16186898, 0.32499406>);

        checkR("E2R(<0.785398,0.52359904,0.392699>)",
            llEuler2Rot(<0.785398, 0.52359904, 0.392699>),
            <0.4091907, 0.16240926, 0.27124104, 0.85592904>);

        llOwnerSay("--- done (silent = all match) ---");
    }
}
