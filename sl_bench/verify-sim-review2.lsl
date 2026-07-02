// Simulator review probes round 2 (2026-07-01): pin down the exact grammar of
// SL's (vector)/(rotation) string casts, after round 1 (verify-sim-review.lsl)
// showed trailing junk and a missing '>' are accepted while a malformed
// component zeroes the result.
default {
    state_entry() {
        integer z = llGetUnixTime() & 0;

        string a1 = llGetSubString("< 1.5 , 2 , 3 >", z, -1); // spaces everywhere
        string a2 = llGetSubString("<1,2>", z, -1);           // missing z
        string a3 = llGetSubString("<1,,3>", z, -1);          // empty y
        string a4 = llGetSubString("<0x10,2,3>", z, -1);      // hex component
        llOwnerSay("\nRESULT: P7 " + (string)((vector)a1) + " " + (string)((vector)a2)
            + " " + (string)((vector)a3) + " " + (string)((vector)a4));

        string b1 = llGetSubString("<1e2,2,3>", z, -1);       // exponent
        string b2 = llGetSubString("  <1,2,3>", z, -1);       // leading spaces
        string b3 = llGetSubString("<1 2,3>", z, -1);         // missing comma
        string b4 = llGetSubString("<inf,2,3>", z, -1);       // inf component
        llOwnerSay("\nRESULT: P8 " + (string)((vector)b1) + " " + (string)((vector)b2)
            + " " + (string)((vector)b3) + " " + (string)((vector)b4));

        string c1 = llGetSubString("<1,2,3,4>junk", z, -1);   // rot trailing junk
        string c2 = llGetSubString("<1,2,3,4", z, -1);        // rot no close
        string c3 = llGetSubString("<1,2,3,4,5>", z, -1);     // rot 5 parts
        string c4 = llGetSubString("bogus", z, -1);           // rot invalid
        llOwnerSay("\nRESULT: P9 " + (string)((rotation)c1) + " " + (string)((rotation)c2)
            + " " + (string)((rotation)c3) + " " + (string)((rotation)c4));

        string d1 = llGetSubString("<1,2,3.5junk>", z, -1);   // junk inside last part
        string d2 = llGetSubString("<1,2,>", z, -1);          // empty z
        string d3 = llGetSubString("<1,2,3", z, -1);          // vec no close (recheck)
        string d4 = llGetSubString("<+1,-2,3>", z, -1);       // signs
        llOwnerSay("\nRESULT: P10 " + (string)((vector)d1) + " " + (string)((vector)d2)
            + " " + (string)((vector)d3) + " " + (string)((vector)d4));

        llOwnerSay("DONE");
    }
}
