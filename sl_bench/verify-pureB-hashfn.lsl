// llHash: reverse-engineer the per-character formula.
default {
    state_entry() {
        llOwnerSay("\nRESULT: h-empty " + (string)llHash(""));
        llOwnerSay("\nRESULT: h-a " + (string)llHash("a"));
        llOwnerSay("\nRESULT: h-ab " + (string)llHash("ab"));
        llOwnerSay("\nRESULT: h-abc " + (string)llHash("abc"));
        llOwnerSay("\nRESULT: h-A " + (string)llHash("A"));
        llOwnerSay("\nRESULT: h-hello " + (string)llHash("Hello"));
        llOwnerSay("DONE");
    }
}
