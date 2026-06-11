// Follow-up probe: where (if anywhere) is `(key)"literal"` inside a list
// literal accepted?  Tests:
//   A) global `list` initializer with (key) cast        -- suspected illegal
//   B) global `list` initializer, no cast (plain string) -- baseline
//   C) local `list` initializer with (key) cast inside a function
//   D) runtime assignment `e = [(key)"...", ...];` to a global list

list b = ["abc-123", "Bob"];

list d;

setD() {
    d = [(key)"abc-123", "Bob"];
}

default {
    state_entry() {
        list c = [(key)"abc-123", "Bob"];
        setD();
        llOwnerSay("\nRESULT: B " + llList2String(b, 0));
        llOwnerSay("\nRESULT: C " + (string)llList2Key(c, 0));
        llOwnerSay("\nRESULT: D " + (string)llList2Key(d, 0));
        llOwnerSay("DONE");
    }
}
