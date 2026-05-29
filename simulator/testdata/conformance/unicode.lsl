// Unicode / non-ASCII string handling.  LSL indexes strings by CODE POINT,
// not UTF-16 code unit or byte: a supplementary char (emoji U+1F600, a UTF-16
// surrogate pair / 4 UTF-8 bytes) has length 1 and occupies one index slot.
// Results are reported as lengths, indices, or base64 so the RESULT lines stay
// ASCII; only the probe source carries the non-ASCII characters.
default {
    state_entry() {
        // ---- llStringLength counts code points ----
        llOwnerSay("\nRESULT: len_ascii=" + (string)llStringLength("abc"));
        llOwnerSay("\nRESULT: len_cjk=" + (string)llStringLength("中"));
        llOwnerSay("\nRESULT: len_accent=" + (string)llStringLength("é"));
        llOwnerSay("\nRESULT: len_emoji=" + (string)llStringLength("😀"));
        llOwnerSay("\nRESULT: len_emoji2=" + (string)llStringLength("😀😀"));
        llOwnerSay("\nRESULT: len_mixed=" + (string)llStringLength("a😀b"));

        // ---- code-point indexing of the substring family (s = a 😀 b) ----
        llOwnerSay("\nRESULT: b64_emoji=" + llStringToBase64("😀"));
        llOwnerSay("\nRESULT: sub_mid=" + llStringToBase64(llGetSubString("a😀b", 1, 1)));
        llOwnerSay("\nRESULT: sub_neg=" + llStringToBase64(llGetSubString("a😀b", -1, -1)));
        llOwnerSay("\nRESULT: idx_b=" + (string)llSubStringIndex("a😀b", "b"));
        llOwnerSay("\nRESULT: idx_emoji=" + (string)llSubStringIndex("a😀b", "😀"));
        llOwnerSay("\nRESULT: idx_miss=" + (string)llSubStringIndex("a😀b", "z"));
        llOwnerSay("\nRESULT: del_mid=" + llStringToBase64(llDeleteSubString("a😀b", 1, 1)));
        llOwnerSay("\nRESULT: ins_mid=" + llStringToBase64(llInsertString("a😀b", 1, "X")));

        llOwnerSay("DONE");
    }
}
