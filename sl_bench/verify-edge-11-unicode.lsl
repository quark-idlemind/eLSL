default {
    state_entry() {
        string s = llChar(223) + llChar(453) + llChar(105) + llChar(305) + llChar(5024) + llChar(8560) + llChar(181) + llChar(64262);
        llOwnerSay("\nRESULT: up " + llToUpper(s));
        string t = llChar(304) + llChar(73) + llChar(7838) + llChar(452) + llChar(931) + llChar(5024) + llChar(8544);
        llOwnerSay("\nRESULT: lo " + llToLower(t));
        llOwnerSay("\nRESULT: ordup " + (string)llOrd(llToUpper(llChar(223)), 0) + " " + (string)llOrd(llToLower(llChar(304)), 0));
        llOwnerSay("\nRESULT: chr1 " + (string)llStringLength(llChar(55296)) + " " + (string)llOrd(llChar(55296), 0));
        llOwnerSay("\nRESULT: chr2 " + (string)llStringLength(llChar(1114112)) + " " + (string)llOrd(llChar(1114112), 0));
        llOwnerSay("\nRESULT: chr3 " + (string)llStringLength(llChar(-1)) + " " + (string)llOrd(llChar(-1), 0));
        llOwnerSay("DONE");
    }
}
