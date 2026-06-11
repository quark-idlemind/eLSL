// Probe: does `list_var += (key)"literal";` (the lowering of
// `items += $struct Item{ID: "abc-123", ...}`) compile and produce a
// key-typed (not string-typed) list element, so that a later
// llListFindStrided/llListFindList against [(key)"abc-123"] matches?

list items = [];

default {
    state_entry() {
        items += (key)"abc-123";
        items += 1;
        // type-sensitive find: should match (1) only if items[0] is a key.
        llOwnerSay("\nRESULT: find-key " + (string)llListFindList(items, [(key)"abc-123"]));
        llOwnerSay("\nRESULT: find-string " + (string)llListFindList(items, ["abc-123"]));
        llOwnerSay("DONE");
    }
}
