// Simulator review probes round 3 (2026-07-01): isolate WHERE whitespace kills
// SL's (vector) string cast, since "< 1.5 , 2 , 3 >" is ZERO but the failure
// point (after '<', before ',', after ',') is ambiguous from round 2.
default {
    state_entry() {
        integer z = llGetUnixTime() & 0;

        string a1 = llGetSubString("<1, 2,3>", z, -1);  // space after comma
        string a2 = llGetSubString("<1 ,2,3>", z, -1);  // space before comma
        string a3 = llGetSubString("< 1,2,3>", z, -1);  // space after '<'
        string a4 = llGetSubString("<1,2, 3>", z, -1);  // space before last comp
        llOwnerSay("\nRESULT: P11 " + (string)((vector)a1) + " " + (string)((vector)a2)
            + " " + (string)((vector)a3) + " " + (string)((vector)a4));

        string b1 = llGetSubString("<1,2,3 >", z, -1);  // space before '>'
        string b2 = llGetSubString("<-0x10,2,3>", z, -1); // sign+hex component
        string b3 = llGetSubString("<.5,2,3>", z, -1);  // bare .5
        string b4 = llGetSubString("<nan,2,3>", z, -1); // nan component
        llOwnerSay("\nRESULT: P12 " + (string)((vector)b1) + " " + (string)((vector)b2)
            + " " + (string)((vector)b3) + " " + (string)((vector)b4));

        llOwnerSay("DONE");
    }
}
