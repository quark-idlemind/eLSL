// Escape-sequence faithfulness.  Length + base64 capture exact decoded bytes.
default {
    state_entry() {
        string q = "\"";
        llOwnerSay("\nRESULT: quote_len=" + (string)llStringLength(q));
        llOwnerSay("\nRESULT: quote_b64=" + llStringToBase64(q));
        string bs = "\\";
        llOwnerSay("\nRESULT: back_len=" + (string)llStringLength(bs));
        llOwnerSay("\nRESULT: back_b64=" + llStringToBase64(bs));
        string nl = "\n";
        llOwnerSay("\nRESULT: nl_len=" + (string)llStringLength(nl));
        llOwnerSay("\nRESULT: nl_b64=" + llStringToBase64(nl));
        string tb = "\t";
        llOwnerSay("\nRESULT: tab_len=" + (string)llStringLength(tb));
        llOwnerSay("\nRESULT: tab_b64=" + llStringToBase64(tb));
        string unk = "\q";
        llOwnerSay("\nRESULT: unk_len=" + (string)llStringLength(unk));
        llOwnerSay("\nRESULT: unk_b64=" + llStringToBase64(unk));
        string mix = "a\tb\nc";
        llOwnerSay("\nRESULT: mix_len=" + (string)llStringLength(mix));
        llOwnerSay("\nRESULT: mix_b64=" + llStringToBase64(mix));
        llOwnerSay("DONE");
    }
}
