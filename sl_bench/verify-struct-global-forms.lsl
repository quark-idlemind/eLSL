// Probe: confirm the global-initializer forms now emitted by lslparse for
// structs with a `key` field (no Typecast in the global list literal,
// per the isGlobal restriction in buildStructList/zeroStructFieldExpr)
// compile and behave correctly.

// struct-literal-key-cast / struct-pointer-init form:
list e = ["abc-123", "Bob"];

// zero-value form for an uninitialized global key field
// ($struct Entry z; with no init):
list z = ["", "Bob"];

default {
    state_entry() {
        llOwnerSay("\nRESULT: e " + (string)llList2Key(e, 0) + "|" + llList2String(e, 1));
        llOwnerSay("\nRESULT: z " + (string)llList2Key(z, 0) + "|" + llList2String(z, 1));
        llOwnerSay("DONE");
    }
}
