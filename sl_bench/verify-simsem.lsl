// verify-simsem.lsl -- elslsim review 2026-06-10
// In-world ground truth for behaviors where elslsim's implementation is
// suspected to diverge from real SL.  Companion to verify-foldsem.lsl.
//   - llModPow negative exponent: distinguish "treats exp as unsigned 32-bit"
//     (2,-1,7 -> 1; 3,-1,7 -> 6) from "modular inverse" (-> 4; -> 5)
//   - llModPow 64-bit intermediates sanity (123456,789,1000007)
//   - llOrd out-of-range and llChar(-1) edges
//   - llList2X element-conversion matrix (string->int/float/vector, int->key,
//     out-of-range key)
//   - (float) cast of a string with trailing junk
//   - inverted (start > end) ranges on llGetSubString / llDeleteSubString /
//     llList2List / llDeleteSubList / llListReplaceList
//   - llListReplaceList out-of-range start/end (elslsim panics today)
//   - llListSort with len % stride != 0 and vector elements
//   - llCSV2List <> protection and space handling
//   - llParseString2List spacers (elslsim ignores them today)
//   - llStringTrim mode 0
//   - shift counts >= 32 and negative (Mono masks & 31?)
//   - key truthiness (valid-UUID-and-not-NULL rule)
//   - list-element float stringification G7 rule (16777216 -> 16777220)
//   - llLog(0), llLog(-1) (lslmath says SL returns 0)
integer boolKey(key k) {
    if (k) return 1;
    return 0;
}

default {
    state_entry() {
        integer n33 = (integer)llFrand(0.0) + 33;  // runtime 33, defeats any folding
        integer nm1 = (integer)llFrand(0.0) - 1;   // runtime -1
        key knull = (key)"00000000-0000-0000-0000-000000000000";
        key kbad = (key)"hello";
        key kgood = (key)"12345678-1234-1234-1234-123456789abc";
        list srt = llListSort([3, 1, 2], 2, 1);
        list vsrt = llListSort([<2.0,0.0,0.0>, <1.0,1.0,1.0>], 1, 1);
        rotation rsum = <1.0,2.0,3.0,4.0> + <0.5,0.5,0.5,0.5>;

        llOwnerSay("\nRESULT: mp_2_neg1_7=" + (string)llModPow(2, -1, 7));
        llOwnerSay("\nRESULT: mp_3_neg1_7=" + (string)llModPow(3, -1, 7));
        llOwnerSay("\nRESULT: mp_big=" + (string)llModPow(123456, 789, 1000007));
        llOwnerSay("\nRESULT: mp_2_31_3=" + (string)llModPow(2, 31, 3));
        llOwnerSay("\nRESULT: ord_negout=" + (string)llOrd("abc", -4));
        llOwnerSay("\nRESULT: ord_out=" + (string)llOrd("abc", 3));
        llOwnerSay("\nRESULT: ord_empty=" + (string)llOrd("", 0));
        llOwnerSay("\nRESULT: chr_neg1_len=" + (string)llStringLength(llChar(-1)));
        llOwnerSay("\nRESULT: chr_neg1_ord=" + (string)llOrd(llChar(-1), 0));
        llOwnerSay("\nRESULT: l2k_empty=[" + (string)llList2Key([], 0) + "] isnull=" + (string)(llList2Key([], 0) == NULL_KEY));
        llOwnerSay("\nRESULT: l2k_int=[" + (string)llList2Key([5], 0) + "]");
        llOwnerSay("\nRESULT: l2v_str=" + (string)llList2Vector(["<1,2,3>"], 0));
        llOwnerSay("\nRESULT: l2i_junk=" + (string)llList2Integer(["12abc"], 0));
        llOwnerSay("\nRESULT: l2i_hex=" + (string)llList2Integer(["0x1A"], 0));
        llOwnerSay("\nRESULT: l2f_junk=" + (string)llList2Float(["3.5x"], 0));
        llOwnerSay("\nRESULT: fcast_junk=" + (string)((float)"3.5x"));
        llOwnerSay("\nRESULT: inv_getsub=" + llGetSubString("abcdef", 4, 1));
        llOwnerSay("\nRESULT: inv_delsub=" + llDeleteSubString("abcdef", 4, 1));
        llOwnerSay("\nRESULT: inv_l2l=" + llDumpList2String(llList2List([0,1,2,3,4,5], 4, 1), ","));
        llOwnerSay("\nRESULT: inv_dsl=" + llDumpList2String(llDeleteSubList([0,1,2,3,4,5], 4, 1), ","));
        llOwnerSay("\nRESULT: rep_inv=" + llDumpList2String(llListReplaceList([0,1,2,3], [9], 3, 0), ","));
        llOwnerSay("\nRESULT: rep_high=" + llDumpList2String(llListReplaceList([0,1,2], [9], 5, 6), ","));
        llOwnerSay("\nRESULT: rep_veryneg=" + llDumpList2String(llListReplaceList([0,1,2], [9], -7, -5), ","));
        llOwnerSay("\nRESULT: sort_rem=" + llDumpList2String(srt, ","));
        llOwnerSay("\nRESULT: sort_vec=" + llDumpList2String(vsrt, "|"));
        llOwnerSay("\nRESULT: csv_vec_n=" + (string)llGetListLength(llCSV2List("<1,2,3>, a")) + " dump=" + llDumpList2String(llCSV2List("<1,2,3>, a"), "|"));
        llOwnerSay("\nRESULT: csv_sp=[" + llDumpList2String(llCSV2List(" a , b "), "|") + "]");
        llOwnerSay("\nRESULT: ps_spacer=" + llDumpList2String(llParseString2List("1+2-3", ["+"], ["-"]), "|"));
        llOwnerSay("\nRESULT: ps_empty=" + llDumpList2String(llParseString2List("aXbXXc", ["X"], []), "|"));
        llOwnerSay("\nRESULT: trim0=[" + llStringTrim(" x ", 0) + "]");
        llOwnerSay("\nRESULT: shl33=" + (string)(1 << n33));
        llOwnerSay("\nRESULT: shlneg=" + (string)(1 << nm1));
        llOwnerSay("\nRESULT: shr33=" + (string)(1024 >> n33));
        llOwnerSay("\nRESULT: keyb_bad=" + (string)boolKey(kbad) + " null=" + (string)boolKey(knull) + " good=" + (string)boolKey(kgood));
        llOwnerSay("\nRESULT: g7_list=" + llDumpList2String([16777216.0], ""));
        llOwnerSay("\nRESULT: log0=" + (string)llLog(0.0));
        llOwnerSay("\nRESULT: logneg=" + (string)llLog(-1.0));
        llOwnerSay("\nRESULT: rotadd=" + (string)rsum);
        llOwnerSay("DONE");
    }
}
