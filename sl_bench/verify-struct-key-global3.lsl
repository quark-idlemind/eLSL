// Follow-up probe: is the list-CONCATENATION form of a global initializer
// (as opposed to a `[...]` list literal) accepted when one term has a
// (key) cast?
//   E) global initializer via concatenation: (list)((key)"...") + "Bob"

list e = (list)((key)"abc-123") + "Bob";

default {
    state_entry() {
        llOwnerSay("\nRESULT: E " + (string)llList2Key(e, 0) + "|" + llList2String(e, 1));
        llOwnerSay("DONE");
    }
}
