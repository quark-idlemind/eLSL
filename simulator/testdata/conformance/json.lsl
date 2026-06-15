// Expanded JSON validation.  Type/get-of-constant results are compared to the
// JSON_* constants (-> 1/0) so unicode constants don't have to travel as chat.
default {
    state_entry() {
        string obj = "{\"n\":42,\"s\":\"hi\",\"b\":true,\"z\":null,\"o\":{\"x\":1},\"a\":[7,8,9]}";

        // ---- get ----
        llOwnerSay("\nRESULT: get_num=" + llJsonGetValue(obj, ["n"]));
        llOwnerSay("\nRESULT: get_str=" + llJsonGetValue(obj, ["s"]));
        llOwnerSay("\nRESULT: get_obj=" + llJsonGetValue(obj, ["o"]));
        llOwnerSay("\nRESULT: get_arr=" + llJsonGetValue(obj, ["a"]));
        llOwnerSay("\nRESULT: get_nested=" + llJsonGetValue(obj, ["o", "x"]));
        llOwnerSay("\nRESULT: get_arridx=" + llJsonGetValue(obj, ["a", 1]));
        llOwnerSay("\nRESULT: get_true_is=" + (string)(llJsonGetValue(obj, ["b"]) == JSON_TRUE));
        llOwnerSay("\nRESULT: get_null_is=" + (string)(llJsonGetValue(obj, ["z"]) == JSON_NULL));
        llOwnerSay("\nRESULT: get_miss_is=" + (string)(llJsonGetValue(obj, ["nope"]) == JSON_INVALID));

        // ---- value type ----
        llOwnerSay("\nRESULT: t_num=" + (string)(llJsonValueType(obj, ["n"]) == JSON_NUMBER));
        llOwnerSay("\nRESULT: t_str=" + (string)(llJsonValueType(obj, ["s"]) == JSON_STRING));
        llOwnerSay("\nRESULT: t_true=" + (string)(llJsonValueType(obj, ["b"]) == JSON_TRUE));
        llOwnerSay("\nRESULT: t_null=" + (string)(llJsonValueType(obj, ["z"]) == JSON_NULL));
        llOwnerSay("\nRESULT: t_obj=" + (string)(llJsonValueType(obj, ["o"]) == JSON_OBJECT));
        llOwnerSay("\nRESULT: t_arr=" + (string)(llJsonValueType(obj, ["a"]) == JSON_ARRAY));
        llOwnerSay("\nRESULT: t_elem=" + (string)(llJsonValueType(obj, ["a", 0]) == JSON_NUMBER));

        // ---- set ----
        llOwnerSay("\nRESULT: set_num=" + llJsonSetValue("{}", ["k"], "5"));
        llOwnerSay("\nRESULT: set_str=" + llJsonSetValue("{}", ["k"], "hi"));
        llOwnerSay("\nRESULT: set_replace=" + llJsonSetValue("{\"k\":1}", ["k"], "2"));
        llOwnerSay("\nRESULT: set_addkey=" + llJsonSetValue("{\"a\":1}", ["b"], "2"));
        llOwnerSay("\nRESULT: set_bool=" + (string)(llJsonSetValue("{}", ["k"], JSON_TRUE) == "{\"k\":true}"));
        llOwnerSay("\nRESULT: set_arr=" + llJsonSetValue("[1,2,3]", [1], "9"));
        llOwnerSay("\nRESULT: set_append=" + llJsonSetValue("[1,2]", [JSON_APPEND], "3"));
        llOwnerSay("\nRESULT: set_nested=" + llJsonSetValue("{}", ["o", "x"], "1"));
        llOwnerSay("\nRESULT: set_delete=" + llJsonSetValue("{\"a\":1,\"b\":2}", ["a"], JSON_DELETE));
        llOwnerSay("\nRESULT: set_jsonval=" + llJsonSetValue("{}", ["k"], "[1,2]"));

        llOwnerSay("DONE");
    }
}
