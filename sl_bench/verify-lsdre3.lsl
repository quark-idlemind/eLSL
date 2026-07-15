// Round 3: Unicode handling in the LSD regex engine.
// Does the engine match BYTES (Boost narrow/char) or RUNES (Go RE2 UTF-8)?
// Is case-folding / \w / \l / \u ASCII-only or Unicode-aware?
//
// Keyset (UTF-8 byte lengths in parens):
//   e (1)  é U+00E9 (2)  Ω U+03A9 (2)  ω U+03C9 (2)  日 U+65E5 (3)
//   😀 U+1F600 (4)  café (5 bytes / 4 chars)

seed() {
    llLinksetDataReset();
    llLinksetDataWrite("e", "v");
    llLinksetDataWrite("é", "v");
    llLinksetDataWrite("Ω", "v");
    llLinksetDataWrite("ω", "v");
    llLinksetDataWrite("日", "v");
    llLinksetDataWrite("😀", "v");
    llLinksetDataWrite("café", "v");
}

report(string label, string pattern) {
    list k = llLinksetDataFindKeys(pattern, 0, 0);
    llOwnerSay("\nRESULT: " + label + " n=" + (string)llGetListLength(k) +
        " [" + llDumpList2String(k, ",") + "]");
}

default {
    state_entry() {
        seed();
        // U1 ^.$  one unit: RUNE->{e,é,Ω,ω,日,😀}  BYTE->{e} only
        report("U1_one", "^.$");
        // U2 ^..$ two units: RUNE->{}  BYTE->{é,Ω,ω} (2-byte chars)
        report("U2_two", "^..$");
        // U3 ^....$ four units: RUNE->{café}  BYTE->{😀} (4 bytes)
        report("U3_four", "^....$");
        // U4 ^.....$ five units: RUNE->{}  BYTE->{café} (5 bytes)
        report("U4_five", "^.....$");
        // U5 (?i)Ω  case-fold: UNICODE->{Ω,ω}  BYTE/ASCII->{Ω}
        report("U5_ifold", "(?i)Ω");
        // U6 ^\\w+$  café all word chars? UNICODE->incl café,é,Ω,ω,日  ASCII->{e}
        report("U6_word", "^\\w+$");
        // U7 \\l lowercase class: UNICODE lower matches ω,é,café...
        report("U7_lower", "^\\l+$");
        // U8 \\u uppercase class: UNICODE->{Ω}  ASCII->{}
        report("U8_upper", "^\\u+$");
        llOwnerSay("DONE");
    }
}
