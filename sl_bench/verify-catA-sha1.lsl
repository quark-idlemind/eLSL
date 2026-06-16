// Validate llSHA1String against live SL.  Key question: output case (my impl
// returns lowercase 40-hex of the UTF-8 bytes).
default {
    state_entry() {
        llOwnerSay("\nRESULT: sha-empty " + llSHA1String(""));
        llOwnerSay("\nRESULT: sha-abc " + llSHA1String("abc"));
        llOwnerSay("\nRESULT: sha-hello " + llSHA1String("Hello, Avatar!"));
        llOwnerSay("DONE");
    }
}
