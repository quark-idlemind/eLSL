default {
    state_entry() {
        float h = 1.0e10;
        llOwnerSay("\nRESULT: floor " + (string)llFloor(h) + " " + (string)llCeil(h) + " " + (string)llRound(h));
        llOwnerSay("\nRESULT: cast " + (string)((integer)h));
        llOwnerSay("\nRESULT: negfloor " + (string)llFloor(-1.0e10));
        llOwnerSay("\nRESULT: nanint " + (string)((integer)llSqrt(-1.0)) + " " + (string)llFloor(llSqrt(-1.0)));
        llOwnerSay("DONE");
    }
}
