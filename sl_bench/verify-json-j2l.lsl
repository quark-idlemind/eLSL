// llJson2List semantics (type:value per element).
string typename(integer t) {
    if (t == 1) return "int";
    if (t == 2) return "flt";
    if (t == 3) return "str";
    if (t == 5) return "vec";
    return "?";
}
string dump(list L) {
    string s = "";
    integer i;
    integer n = llGetListLength(L);
    for (i = 0; i < n; i++) {
        string v = llList2String(L, i);
        if (v == JSON_TRUE) v = "<TRUE>";
        else if (v == JSON_FALSE) v = "<FALSE>";
        else if (v == JSON_NULL) v = "<NULL>";
        else if (v == JSON_INVALID) v = "<INVALID>";
        s += typename(llGetListEntryType(L, i)) + ":" + v;
        if (i < n - 1) s += " | ";
    }
    return s;
}
default {
    state_entry() {
        llOwnerSay("\nRESULT: arr " + dump(llJson2List("[0, 3.14, [1,2,3], {}]")));
        llOwnerSay("\nRESULT: obj " + dump(llJson2List("{\"pi\":3.14,\"set\":[1,2,3],\"status\":\"ok\"}")));
        llOwnerSay("\nRESULT: str " + dump(llJson2List("\"justastring\"")));
        llOwnerSay("\nRESULT: int " + dump(llJson2List("42")));
        llOwnerSay("\nRESULT: bools " + dump(llJson2List("[true,false,null]")));
        llOwnerSay("\nRESULT: nums " + dump(llJson2List("[1, 2.5, -3, 100]")));
        llOwnerSay("\nRESULT: emptyarr " + dump(llJson2List("[]")));
        llOwnerSay("\nRESULT: bad " + dump(llJson2List("not json")));
        llOwnerSay("\nRESULT: sci " + dump(llJson2List("[1e2, 1.5e-3]")));
        llOwnerSay("DONE");
    }
}
