default {
    state_entry() {
        float n = llSqrt(-1.0);
        float i = llPow(0.0, -1.0);
        llOwnerSay("\nRESULT: nan [" + (string)n + "]");
        llOwnerSay("\nRESULT: inf [" + (string)i + "]");
        llOwnerSay("\nRESULT: ninf [" + (string)(0.0 - i) + "]");
        llOwnerSay("\nRESULT: lst [" + llDumpList2String([n, i], "|") + "]");
        llOwnerSay("DONE");
    }
}
