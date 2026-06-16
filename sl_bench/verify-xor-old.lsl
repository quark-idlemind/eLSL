// Extract the llXorBase64Strings (deprecated, buggy) keystream by XORing
// all-zero data: the decoded output IS the keystream the function generates
// for each key.  Vary data length and key to expose the bit-level rule.
//   zero data: AAAA=3, AAAAAAAA=6, AAAAAAAAAAAA=9, AAAAAAAAAAAAAAAA=12 bytes
//   keys: /w==[FF]  gA==[80]  AQ==[01]  ECA=[10,20]  AQID[01,02,03]
//         ////[FF,FF,FF]  AAEC[00,01,02](leading NUL)
ks(string tag, string z, string ky) {
    llOwnerSay("\nRESULT: " + tag + " [" + llXorBase64Strings(z, ky) + "]");
}
default {
    state_entry() {
        ks("ff6",   "AAAAAAAA", "/w==");
        ks("ff3",   "AAAA",     "/w==");
        ks("ff9",   "AAAAAAAAAAAA", "/w==");
        ks("ff12",  "AAAAAAAAAAAAAAAA", "/w==");
        ks("80_6",  "AAAAAAAA", "gA==");
        ks("01_6",  "AAAAAAAA", "AQ==");
        ks("1020_6","AAAAAAAA", "ECA=");
        ks("010203_6","AAAAAAAA", "AQID");
        ks("fff_6", "AAAAAAAA", "////");
        ks("nul01_6","AAAAAAAA","AAEC");
        llOwnerSay("DONE");
    }
}
