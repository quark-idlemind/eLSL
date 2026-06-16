// llList2Json semantics.
string j2(string type, list v) {
    string r = llList2Json(type, v);
    if (r == JSON_INVALID) return "<INVALID>";
    return r;
}
default {
    state_entry() {
        llOwnerSay("\nRESULT: arr-mixed " + j2(JSON_ARRAY, [0, 3.14, "[1,2,3]", "{}"]));
        llOwnerSay("\nRESULT: obj-mixed " + j2(JSON_OBJECT, ["pi", 3.14, "set", "[1,2,3]", "status", "ok"]));
        llOwnerSay("\nRESULT: arr-bools " + j2(JSON_ARRAY, ["bacon", "true", "false", "null"]));
        llOwnerSay("\nRESULT: arr-quoted " + j2(JSON_ARRAY, ["\"bacon\"", "\"true\""]));
        llOwnerSay("\nRESULT: arr-strnum " + j2(JSON_ARRAY, ["123", "3.14"]));
        llOwnerSay("\nRESULT: arr-trim " + j2(JSON_ARRAY, [" x ", "  y"]));
        llOwnerSay("\nRESULT: obj-odd " + j2(JSON_OBJECT, ["a", "b", "c"]));
        llOwnerSay("\nRESULT: bad-type " + j2("bogus", [1, 2]));
        llOwnerSay("\nRESULT: arr-neg " + j2(JSON_ARRAY, [-5, -2.5]));
        llOwnerSay("\nRESULT: arr-vec " + j2(JSON_ARRAY, [<1.0, 2.0, 3.0>]));
        llOwnerSay("\nRESULT: arr-const " + j2(JSON_ARRAY, [JSON_TRUE, JSON_NULL]));
        llOwnerSay("\nRESULT: arr-nested " + j2(JSON_ARRAY, ["{\"a\":1}"]));
        llOwnerSay("DONE");
    }
}
