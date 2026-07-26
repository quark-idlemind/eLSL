// Simulator review probes (2026-07-01): candidate elslsim divergences found by
// code inspection.  Dual-run: local elslsim vs live SL via automate.
// P1: default value of an uninitialized key (sim uses NULL_KEY; SL "" ?)
// P2: list != list return value (SL returns LENGTH DIFFERENCE, sim returns 0/1)
// P3: llList2Integer of an out-of-range float (sim raw Go cast, SL INT_MIN?)
// P4: (vector) cast of malformed strings (trailing junk, 4 parts, bad part, no '>')
// P5: (integer) cast of an over-long hex literal (sim returns 0 on ParseInt error)
default {
    state_entry() {
        integer z = llGetUnixTime() & 0;

        key k;
        llOwnerSay("\nRESULT: P1 len=" + (string)llStringLength((string)k)
            + " eqnull=" + (string)(k == NULL_KEY)
            + " [" + (string)k + "]");

        list a = [1, 2, 3 + z];
        list b = [5 + z];
        llOwnerSay("\nRESULT: P2 " + (string)(a != b) + " " + (string)(b != a)
            + " " + (string)(a != a));

        list c = [3000000000.0 + z, 2.9 + z, -2.9 + z];
        llOwnerSay("\nRESULT: P3 " + (string)llList2Integer(c, 0)
            + " " + (string)llList2Integer(c, 1)
            + " " + (string)llList2Integer(c, 2));

        string v1 = llGetSubString("<1,2,3>junk", z, -1);
        string v2 = llGetSubString("<1,2,3,4>", z, -1);
        string v3 = llGetSubString("<a,2,3>", z, -1);
        string v4 = llGetSubString("<1,2,3", z, -1);
        llOwnerSay("\nRESULT: P4 " + (string)((vector)v1) + " " + (string)((vector)v2)
            + " " + (string)((vector)v3) + " " + (string)((vector)v4));

        string h = llGetSubString("0xFFFFFFFFFFFFFFFFFF", z, -1);
        llOwnerSay("\nRESULT: P5 " + (string)((integer)h));

        llOwnerSay("DONE");
    }
}
