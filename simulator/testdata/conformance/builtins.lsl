// Round 3: deterministic builtins (string/list/math/vector/json/base64).
// Each RESULT is self-labeled; elslsim vs real-SL outputs are diffed.
// Environment/non-deterministic builtins (llFrand, llGetTime, llGenerateKey,
// llGetPos, llGetOwner, llGetUnixTime, ...) are intentionally excluded -- they
// can't be value-compared.

default {
    state_entry() {
        // ---- string ----
        llOwnerSay("\nRESULT: strlen=" + (string)llStringLength("hello"));
        llOwnerSay("\nRESULT: substr=" + llGetSubString("hello world", 0, 4));
        llOwnerSay("\nRESULT: substr_neg=" + llGetSubString("hello", -3, -1));
        llOwnerSay("\nRESULT: subidx=" + (string)llSubStringIndex("hello world", "world"));
        llOwnerSay("\nRESULT: subidx_miss=" + (string)llSubStringIndex("hello", "xyz"));
        llOwnerSay("\nRESULT: upper=" + llToUpper("Hello"));
        llOwnerSay("\nRESULT: lower=" + llToLower("Hello"));
        llOwnerSay("\nRESULT: trim=[" + llStringTrim("  hi  ", STRING_TRIM) + "]");
        llOwnerSay("\nRESULT: delsub=" + llDeleteSubString("hello", 1, 3));
        llOwnerSay("\nRESULT: inssub=" + llInsertString("helo", 3, "l"));
        llOwnerSay("\nRESULT: tob64=" + llStringToBase64("Hi"));
        llOwnerSay("\nRESULT: fromb64=" + llBase64ToString("SGk="));

        // ---- list ----
        llOwnerSay("\nRESULT: listlen=" + (string)llGetListLength([1, 2, 3]));
        llOwnerSay("\nRESULT: l2i=" + (string)llList2Integer([1, 2, 3], 1));
        llOwnerSay("\nRESULT: l2s=" + llList2String(["a", "b"], 0));
        llOwnerSay("\nRESULT: l2f=" + (string)llList2Float([1.5, 2.5], 1));
        llOwnerSay("\nRESULT: findlist=" + (string)llListFindList([1, 2, 3, 4], [3]));
        llOwnerSay("\nRESULT: findlist_miss=" + (string)llListFindList([1, 2, 3], [9]));
        llOwnerSay("\nRESULT: delsublist=" + (string)llDeleteSubList([1, 2, 3, 4, 5], 1, 3));
        llOwnerSay("\nRESULT: inslist=" + (string)llListInsertList([1, 2, 5], [3, 4], 2));
        llOwnerSay("\nRESULT: replist=" + (string)llListReplaceList([1, 2, 3, 4], [9], 1, 2));
        llOwnerSay("\nRESULT: sortlist=" + (string)llListSort([3, 1, 2], 1, TRUE));
        llOwnerSay("\nRESULT: dump=" + llDumpList2String([1, 2, 3], "-"));
        llOwnerSay("\nRESULT: csv=" + llList2CSV([1, 2, 3]));
        llOwnerSay("\nRESULT: csv2len=" + (string)llGetListLength(llCSV2List("a,b,c")));
        llOwnerSay("\nRESULT: parse_drop=" + (string)llGetListLength(llParseString2List("a,b,,c", [","], [])));
        llOwnerSay("\nRESULT: parse_keep=" + (string)llGetListLength(llParseStringKeepNulls("a,b,,c", [","], [])));
        llOwnerSay("\nRESULT: entrytype=" + (string)llGetListEntryType([1, 1.5, "x"], 1));
        llOwnerSay("\nRESULT: statsum=" + (string)llListStatistics(LIST_STAT_SUM, [1.0, 2.0, 3.0, 4.0]));

        // ---- math (integer/float) ----
        llOwnerSay("\nRESULT: abs=" + (string)llAbs(-7));
        llOwnerSay("\nRESULT: fabs=" + (string)llFabs(-3.5));
        llOwnerSay("\nRESULT: ceil=" + (string)llCeil(2.1));
        llOwnerSay("\nRESULT: ceil_neg=" + (string)llCeil(-2.9));
        llOwnerSay("\nRESULT: floor=" + (string)llFloor(2.9));
        llOwnerSay("\nRESULT: floor_neg=" + (string)llFloor(-2.1));
        llOwnerSay("\nRESULT: round=" + (string)llRound(2.5));
        llOwnerSay("\nRESULT: round_dn=" + (string)llRound(2.4));
        llOwnerSay("\nRESULT: round_neg=" + (string)llRound(-2.5));
        llOwnerSay("\nRESULT: modpow=" + (string)llModPow(2, 10, 1000));

        // ---- math (float, exact) ----
        llOwnerSay("\nRESULT: sqrt=" + (string)llSqrt(16.0));
        llOwnerSay("\nRESULT: pow=" + (string)llPow(2.0, 10.0));
        llOwnerSay("\nRESULT: log10=" + (string)llLog10(1000.0));
        llOwnerSay("\nRESULT: sin0=" + (string)llSin(0.0));
        llOwnerSay("\nRESULT: cos0=" + (string)llCos(0.0));

        // ---- math (float, precision probes) ----
        llOwnerSay("\nRESULT: sqrt2=" + (string)llSqrt(2.0));
        llOwnerSay("\nRESULT: sin1=" + (string)llSin(1.0));
        llOwnerSay("\nRESULT: cos1=" + (string)llCos(1.0));
        llOwnerSay("\nRESULT: tan1=" + (string)llTan(1.0));
        llOwnerSay("\nRESULT: log=" + (string)llLog(10.0));
        llOwnerSay("\nRESULT: atan2=" + (string)llAtan2(1.0, 1.0));
        llOwnerSay("\nRESULT: pow_frac=" + (string)llPow(2.0, 0.5));

        // ---- vector math (returns vector/float) ----
        llOwnerSay("\nRESULT: vecmag=" + (string)llVecMag(<3.0, 4.0, 0.0>));
        llOwnerSay("\nRESULT: vecdist=" + (string)llVecDist(<0.0, 0.0, 0.0>, <3.0, 4.0, 0.0>));
        llOwnerSay("\nRESULT: vecnorm=" + (string)llVecNorm(<3.0, 4.0, 0.0>));

        // ---- json ----
        llOwnerSay("\nRESULT: json_get=" + llJsonGetValue("{\"a\":1,\"b\":2}", ["b"]));
        llOwnerSay("\nRESULT: json_arr=" + llJsonGetValue("[10,20,30]", [1]));
        llOwnerSay("\nRESULT: json_type_num=" + (string)(llJsonValueType("{\"a\":5}", ["a"]) == JSON_NUMBER));
        llOwnerSay("\nRESULT: json_type_obj=" + (string)(llJsonValueType("{\"a\":5}", []) == JSON_OBJECT));
        llOwnerSay("\nRESULT: json_set=" + llJsonSetValue("{}", ["x"], "5"));

        llOwnerSay("DONE");
    }
}
