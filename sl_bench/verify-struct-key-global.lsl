// Probe: does SL's Mono compiler accept a Typecast-to-key inside a global
// list literal initializer?  This is the exact output form WI1's
// struct-literal field cast fix now emits for a `key` field, and also the
// pre-existing zero-value form for an uninitialized `key` field
// ($struct ... ;  with no init).
//
// e mirrors the lslparse output for:
//   $struct Entry e = $struct Entry{ID: "abc-123", Name: "Bob"};
// z mirrors the lslparse output for:
//   $struct Entry z;   (key field defaults to (key)"")

list e = [(key)"abc-123", "Bob"];
list z = [(key)"", "Bob"];

default {
    state_entry() {
        llOwnerSay("\nRESULT: e " + (string)llList2Key(e, 0) + "|" + llList2String(e, 1));
        llOwnerSay("\nRESULT: z " + (string)llList2Key(z, 0) + "|" + llList2String(z, 1));
        llOwnerSay("DONE");
    }
}
