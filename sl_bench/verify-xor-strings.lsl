// Ground-truth the deprecated llXorBase64Strings and llXorBase64StringsCorrect
// against the modern llXorBase64.  For each (data, key) vector we print the raw
// base64 each function returns, bracketed; the bytes are decoded offline to see
// exactly what each does -- especially around embedded NUL bytes in the key and
// data, key cycling, and odd lengths.
//
// Inputs (base64 of known byte vectors):
//   data AQIDBAUG = 01 02 03 04 05 06
//   data QUJDREU= = 41 42 43 44 45            ("ABCDE")
//   key  /w==     = FF
//   key  ECA=     = 10 20
//   key  EAAg     = 10 00 20                  (NUL in the middle)
//   key  AA==     = 00                        (single NUL)
//   key  QUI=     = 41 42                      ("AB")
//   key  QUIAQw== = 41 42 00 43               ("AB" NUL "C")
//   key  8PHy8/T19vc= = F0 F1 F2 F3 F4 F5 F6 F7 (longer than data)

test(string tag, string dat, string ky) {
    llOwnerSay("\nRESULT: " + tag + ".old [" + llXorBase64Strings(dat, ky) + "]");
    llOwnerSay("\nRESULT: " + tag + ".cor [" + llXorBase64StringsCorrect(dat, ky) + "]");
    llOwnerSay("\nRESULT: " + tag + ".new [" + llXorBase64(dat, ky) + "]");
}

default {
    state_entry() {
        test("ff", "AQIDBAUG", "/w==");          // 1-byte key, cycles, no NUL
        test("k1020", "AQIDBAUG", "ECA=");        // 2-byte key, no NUL
        test("knulmid", "AQIDBAUG", "EAAg");      // key has a NUL in the middle
        test("knul1", "AQIDBAUG", "AA==");        // key is a single NUL
        test("abXab", "QUJDREU=", "QUI=");        // 5-byte data, 2-byte key
        test("abXabnul", "QUJDREU=", "QUIAQw==");  // key "AB" NUL "C"
        test("klong", "AQIDBAUG", "8PHy8/T19vc="); // key longer than data
        test("empty", "AQIDBAUG", "");            // empty key
        test("self", "AQIDBAUG", "AQIDBAUG");      // data XOR itself
        llOwnerSay("DONE");
    }
}
