// sRGB transfer functions.
default {
    state_entry() {
        llOwnerSay("\nRESULT: l2s " + (string)llLinear2sRGB(<0.1, 0.5, 1.0>));
        llOwnerSay("\nRESULT: s2l " + (string)llsRGB2Linear(<0.1, 0.5, 1.0>));
        llOwnerSay("\nRESULT: l2s-low " + (string)llLinear2sRGB(<0.001, 0.002, 0.003>));
        llOwnerSay("\nRESULT: s2l-low " + (string)llsRGB2Linear(<0.01, 0.02, 0.03>));
        llOwnerSay("DONE");
    }
}
