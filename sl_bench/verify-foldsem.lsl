// verify-foldsem.lsl -- fabel review 2026-06-09
// In-world ground truth for foldConstCall edge cases where the compile-time
// fold and/or elslsim may diverge from real SL:
//   - llModPow with a negative exponent (fold: big.Int modular inverse -> 3;
//     elslsim: loop skipped -> 1)
//   - llModPow with a negative modulus
//   - llChar(0) (fold: one-char NUL string; SL docs say empty string)
//   - llChar(0xD800) surrogate (fold: U+FFFD replacement char)
//   - llInsertString negative index (fold and elslsim: p = n + p + 1)
//   - llOrd negative index (fold: 0; SL docs say negative indexes supported)
default {
    state_entry() {
        llOwnerSay("\nRESULT: modpow_neg=" + (string)llModPow(2, -1, 5));
        llOwnerSay("\nRESULT: modpow_negmod=" + (string)llModPow(2, 3, -5));
        llOwnerSay("\nRESULT: char0_len=" + (string)llStringLength(llChar(0)));
        llOwnerSay("\nRESULT: charD800_len=" + (string)llStringLength(llChar(0xD800)));
        llOwnerSay("\nRESULT: charD800_ord=" + (string)llOrd(llChar(0xD800), 0));
        llOwnerSay("\nRESULT: ins_neg1=" + llInsertString("abc", -1, "X"));
        llOwnerSay("\nRESULT: ins_neg5=" + llInsertString("abc", -5, "X"));
        llOwnerSay("\nRESULT: ord_neg1=" + (string)llOrd("abc", -1));
        llOwnerSay("DONE");
    }
}
