// Validate llXorBase64 against live SL: a known one-byte vector, a cycling-key
// round trip (self-inverse), and the empty-key edge.
default {
    state_entry() {
        // 0xFF ("/w==") XOR 0x0F ("Dw==") = 0xF0 ("8A==").
        llOwnerSay("\nRESULT: xor-known " + llXorBase64("/w==", "Dw=="));

        // Round trip with a key shorter than the data (must cycle).
        string a = llStringToBase64("Hello, world!");
        string k = llStringToBase64("AB");
        string once = llXorBase64(a, k);
        string twice = llXorBase64(once, k);
        llOwnerSay("\nRESULT: xor-roundtrip " + llBase64ToString(twice));

        // Empty key edge (my impl returns empty -- brace it to see it).
        llOwnerSay("\nRESULT: xor-emptykey [" + llXorBase64("/w==", "") + "]");
        llOwnerSay("DONE");
    }
}
