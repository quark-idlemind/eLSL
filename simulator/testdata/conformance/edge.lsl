// Round 10: edge conditions.  Boundary and quirk behavior NOT covered by the
// earlier rounds: integer overflow/wrap, shift counts outside 0..31, string
// to number parsing quirks, Infinity/NaN/-0.0, float32 precision artifacts,
// out-of-range float to integer casts, llRound/llFloor/llCeil at halves and
// huge values, math-builtin domain edges, malformed vector/rotation string
// casts, key truthiness, conditional truthiness of every type, inverted and
// out-of-range index handling in string and list functions, the type-strict
// llList2X / llListFindList conversion matrix, list-context float formatting
// (6 decimals vs 5 for a (string) cast of vector/rotation), llListSort
// strides, llParseString2List separator limits, and list != length semantics.
//
// Each RESULT line is self-labeled; elslsim output and real-SL (automate)
// output are diffed.  Any mismatch is a faithfulness gap.
//
// DELIBERATELY EXCLUDED (they raise a Math Error in SL, halting the script so
// automate would never see DONE): division or modulo by zero of ANY numeric
// type (integer and float alike), INT_MIN / -1, INT_MIN % -1, llAbs(INT_MIN),
// llModPow(x, y, 0).  Infinity and NaN are therefore built below WITHOUT
// division: float overflow via llPow gives Infinity, and Infinity - Infinity
// gives NaN.  Decimal integer literals beyond 2147483647 are also excluded
// (compile-time behavior varies); the same edge is probed via
// (integer)"2147483648".

default {
    state_entry() {
        integer t;

        // ---- integer overflow wraps (computed from variables so the
        //      compiler cannot constant-fold them) ----
        integer mx = 2147483647;
        integer mn = 0x80000000;
        llOwnerSay("\nRESULT: ovf_add=" + (string)(mx + 1));
        llOwnerSay("\nRESULT: ovf_sub=" + (string)(mn - 1));
        integer k64 = 65536;
        llOwnerSay("\nRESULT: ovf_mul0=" + (string)(k64 * k64));
        integer h100k = 100000;
        llOwnerSay("\nRESULT: ovf_mul=" + (string)(h100k * h100k));
        llOwnerSay("\nRESULT: ovf_neg=" + (string)(-mn));
        llOwnerSay("\nRESULT: lit_hexmin=" + (string)mn);
        llOwnerSay("\nRESULT: lit_hexff=" + (string)0xFFFFFFFF);

        // ---- shift counts outside 0..31 and sign-extension ----
        // Counts come from variables: literal negative counts are rejected
        // by elslsim's constant folder, and the variable path exercises the
        // runtime shift masking.  sh_32lit keeps one literal fold probe.
        integer c32 = 32;
        integer c33 = 33;
        integer cn1 = -1;
        integer cn30 = -30;
        llOwnerSay("\nRESULT: sh_32lit=" + (string)(1 << 32));
        llOwnerSay("\nRESULT: sh_32=" + (string)(1 << c32));
        llOwnerSay("\nRESULT: sh_33=" + (string)(1 << c33));
        llOwnerSay("\nRESULT: sh_neg=" + (string)(1 << cn1));
        llOwnerSay("\nRESULT: shr_sign=" + (string)(-8 >> 1));
        llOwnerSay("\nRESULT: shr_min=" + (string)(mn >> 31));
        llOwnerSay("\nRESULT: shr_negcnt=" + (string)(4 >> cn30));

        // ---- (integer) from string: whitespace, signs, hex, junk, overflow ----
        llOwnerSay("\nRESULT: ci_sp=" + (string)((integer)"  42"));
        llOwnerSay("\nRESULT: ci_plus=" + (string)((integer)"+42"));
        llOwnerSay("\nRESULT: ci_float=" + (string)((integer)"4.9"));
        llOwnerSay("\nRESULT: ci_empty=" + (string)((integer)""));
        llOwnerSay("\nRESULT: ci_zero042=" + (string)((integer)"042"));
        llOwnerSay("\nRESULT: ci_hexup=" + (string)((integer)"0XFF"));
        llOwnerSay("\nRESULT: ci_neghex=" + (string)((integer)"-0x10"));
        llOwnerSay("\nRESULT: ci_hexwrap=" + (string)((integer)"0xFFFFFFFF"));
        llOwnerSay("\nRESULT: ci_hexovf=" + (string)((integer)"0x1FFFFFFFF"));
        llOwnerSay("\nRESULT: ci_ovf=" + (string)((integer)"2147483648"));
        llOwnerSay("\nRESULT: ci_negovf=" + (string)((integer)"-2147483649"));
        llOwnerSay("\nRESULT: ci_wayovf=" + (string)((integer)"99999999999"));

        // ---- (float) from string: whitespace, exponent, hex, junk, range ----
        llOwnerSay("\nRESULT: cf_sp=" + (string)((float)" .5"));
        llOwnerSay("\nRESULT: cf_exp=" + (string)((float)"-2.5e2"));
        llOwnerSay("\nRESULT: cf_hex=" + (string)((float)"0x10"));
        llOwnerSay("\nRESULT: cf_junk=" + (string)((float)"x5"));
        llOwnerSay("\nRESULT: cf_inf=" + (string)((float)"inf"));
        llOwnerSay("\nRESULT: cf_big=" + (string)((float)"1e40"));
        llOwnerSay("\nRESULT: cf_tiny=" + (string)((float)"1e-50"));

        // ---- Infinity / NaN / -0.0 ----
        // Built WITHOUT division (division by zero is a Math Error in SL
        // and would halt the script): float overflow yields Infinity, and
        // Infinity - Infinity yields NaN.
        float fzero = 0.0;
        float inf = llPow(10.0, 100.0);
        float ninf = -inf;
        float nan = inf - inf;
        float negzero = fzero * -1.0;
        llOwnerSay("\nRESULT: inf_str=" + (string)inf);
        llOwnerSay("\nRESULT: ninf_str=" + (string)ninf);
        llOwnerSay("\nRESULT: nan_str=" + (string)nan);
        llOwnerSay("\nRESULT: inf_sub=" + (string)(inf - inf));
        llOwnerSay("\nRESULT: nan_eq=" + (string)(nan == nan));
        llOwnerSay("\nRESULT: nan_ne=" + (string)(nan != nan));
        llOwnerSay("\nRESULT: nan_lt=" + (string)(nan < 0.0));
        llOwnerSay("\nRESULT: nz_str=" + (string)negzero);
        llOwnerSay("\nRESULT: nz_eq=" + (string)(negzero == 0.0));

        // ---- float32 precision artifacts ----
        float fp1 = 0.1;
        float fp2 = 0.2;
        float fp3 = 0.3;
        llOwnerSay("\nRESULT: f32_sum=" + (string)(fp1 + fp2 == fp3));
        float big24 = 16777216.0;
        llOwnerSay("\nRESULT: f32_eps=" + (string)(big24 + 1.0));
        llOwnerSay("\nRESULT: f32_lit=" + (string)123456789.0);

        // ---- out-of-range float to integer casts ----
        float f1e10 = 1.0e10;
        llOwnerSay("\nRESULT: cif_big=" + (string)((integer)f1e10));
        llOwnerSay("\nRESULT: cif_negbig=" + (string)((integer)(-f1e10)));
        llOwnerSay("\nRESULT: cif_inf=" + (string)((integer)inf));
        llOwnerSay("\nRESULT: cif_nan=" + (string)((integer)nan));
        llOwnerSay("\nRESULT: floor_big=" + (string)llFloor(f1e10));
        llOwnerSay("\nRESULT: ceil_negbig=" + (string)llCeil(-f1e10));

        // ---- llRound at halves (negative halves are the tricky part) ----
        llOwnerSay("\nRESULT: rnd_p05=" + (string)llRound(0.5));
        llOwnerSay("\nRESULT: rnd_p15=" + (string)llRound(1.5));
        llOwnerSay("\nRESULT: rnd_p25=" + (string)llRound(2.5));
        llOwnerSay("\nRESULT: rnd_n05=" + (string)llRound(-0.5));
        llOwnerSay("\nRESULT: rnd_n15=" + (string)llRound(-1.5));
        llOwnerSay("\nRESULT: rnd_n25=" + (string)llRound(-2.5));

        // ---- math builtin domain edges (none raise errors in SL) ----
        llOwnerSay("\nRESULT: m_sqrtneg=" + (string)llSqrt(-1.0));
        llOwnerSay("\nRESULT: m_log0=" + (string)llLog(0.0));
        llOwnerSay("\nRESULT: m_logneg=" + (string)llLog(-1.0));
        llOwnerSay("\nRESULT: m_log10_0=" + (string)llLog10(0.0));
        llOwnerSay("\nRESULT: m_asin2=" + (string)llAsin(2.0));
        llOwnerSay("\nRESULT: m_acosn2=" + (string)llAcos(-2.0));
        llOwnerSay("\nRESULT: m_pow00=" + (string)llPow(0.0, 0.0));
        llOwnerSay("\nRESULT: m_pow0neg=" + (string)llPow(0.0, -1.0));
        llOwnerSay("\nRESULT: m_powfrac=" + (string)llPow(-8.0, 0.333333));
        llOwnerSay("\nRESULT: m_atan200=" + (string)llAtan2(0.0, 0.0));

        // ---- malformed vector / rotation string casts ----
        llOwnerSay("\nRESULT: cv_short=" + (string)((vector)"<1,2>"));
        llOwnerSay("\nRESULT: cv_junk=" + (string)((vector)"abc"));
        llOwnerSay("\nRESULT: cv_extra=" + (string)((vector)"<1,2,3,4>"));
        llOwnerSay("\nRESULT: cv_space=" + (string)((vector)" <1, 2, 3>"));
        llOwnerSay("\nRESULT: cv_trail=" + (string)((vector)"<1,2,3>x"));
        llOwnerSay("\nRESULT: cv_noclose=" + (string)((vector)"<1,2,3"));
        llOwnerSay("\nRESULT: cv_hex=" + (string)((vector)"<0x10,1e1,3>"));
        llOwnerSay("\nRESULT: cr_short=" + (string)((rotation)"<1,2,3>"));
        llOwnerSay("\nRESULT: cr_junk=" + (string)((rotation)"abc"));

        // ---- vector * / vector / rotation ----
        rotation qz = llEuler2Rot(<0.0, 0.0, 1.5707963>);
        llOwnerSay("\nRESULT: v_mulrot=" + (string)(<1.0, 0.0, 0.0> * qz));
        llOwnerSay("\nRESULT: v_divrot=" + (string)(<0.0, 1.0, 0.0> / qz));

        // ---- key truthiness: TRUE only for a valid, non-null UUID ----
        key kgood = "12345678-1234-1234-1234-123456789abc";
        key kup = "12345678-1234-1234-1234-123456789ABC";
        key knull = NULL_KEY;
        key kbadc = "12345678-1234-1234-1234-123456789abX";
        key kshort = "12345678";
        key kempty = "";
        t = 0; if (kgood) t = 1;
        llOwnerSay("\nRESULT: tk_good=" + (string)t);
        t = 0; if (kup) t = 1;
        llOwnerSay("\nRESULT: tk_upper=" + (string)t);
        t = 0; if (knull) t = 1;
        llOwnerSay("\nRESULT: tk_null=" + (string)t);
        t = 0; if (kbadc) t = 1;
        llOwnerSay("\nRESULT: tk_badchar=" + (string)t);
        t = 0; if (kshort) t = 1;
        llOwnerSay("\nRESULT: tk_short=" + (string)t);
        t = 0; if (kempty) t = 1;
        llOwnerSay("\nRESULT: tk_empty=" + (string)t);
        llOwnerSay("\nRESULT: tk_strcmp=" + (string)(kgood == "12345678-1234-1234-1234-123456789abc"));

        // ---- conditional truthiness of the other types ----
        t = 0; if ("0") t = 1;
        llOwnerSay("\nRESULT: tr_str0=" + (string)t);
        t = 0; if ("") t = 1;
        llOwnerSay("\nRESULT: tr_strempty=" + (string)t);
        t = 0; if (0.000001) t = 1;
        llOwnerSay("\nRESULT: tr_ftiny=" + (string)t);
        t = 0; if (negzero) t = 1;
        llOwnerSay("\nRESULT: tr_negzero=" + (string)t);
        t = 0; if (nan) t = 1;
        llOwnerSay("\nRESULT: tr_nan=" + (string)t);
        t = 0; if (ZERO_VECTOR) t = 1;
        llOwnerSay("\nRESULT: tr_zvec=" + (string)t);
        t = 0; if (<0.0, 0.0, 0.1>) t = 1;
        llOwnerSay("\nRESULT: tr_vec=" + (string)t);
        t = 0; if (ZERO_ROTATION) t = 1;
        llOwnerSay("\nRESULT: tr_zrot=" + (string)t);
        rotation rzero = <0.0, 0.0, 0.0, 0.0>;
        t = 0; if (rzero) t = 1;
        llOwnerSay("\nRESULT: tr_rot0=" + (string)t);
        list lempty = [];
        t = 0; if (lempty) t = 1;
        llOwnerSay("\nRESULT: tr_emptylist=" + (string)t);
        list lzero = [0];
        t = 0; if (lzero) t = 1;
        llOwnerSay("\nRESULT: tr_list0=" + (string)t);

        // ---- string functions: inverted / out-of-range indices ----
        llOwnerSay("\nRESULT: ss_inv=" + llGetSubString("abcdef", 4, 1));
        llOwnerSay("\nRESULT: ss_oor=[" + llGetSubString("abc", 5, 9) + "]");
        llOwnerSay("\nRESULT: ss_negoor=[" + llGetSubString("abc", -10, -5) + "]");
        llOwnerSay("\nRESULT: ss_cross=" + llGetSubString("abcdef", -2, 1));
        llOwnerSay("\nRESULT: del_inv=" + llDeleteSubString("abcdef", 4, 1));
        llOwnerSay("\nRESULT: del_oor=" + llDeleteSubString("abc", 10, 20));
        // A forward range whose count end - start + 1 overflows 32 bits
        // selects nothing, but SL counts from the start AFTER a negative start
        // is clamped to 0: [mn, -1] counts 3 and selects all of "abc", while
        // [0, mx] and [-4, mx] (start -1, clamped to 0) overflow.
        llOwnerSay("\nRESULT: ss_ovf0=[" + llGetSubString("abc", 0, mx) + "]");
        llOwnerSay("\nRESULT: del_ovf0=[" + llDeleteSubString("abc", 0, mx) + "]");
        llOwnerSay("\nRESULT: ss_ovfneg=[" + llGetSubString("abc", -4, mx) + "]");
        llOwnerSay("\nRESULT: del_ovfneg=[" + llDeleteSubString("abc", -4, mx) + "]");
        llOwnerSay("\nRESULT: ss_minneg1=[" + llGetSubString("abc", mn, -1) + "]");
        llOwnerSay("\nRESULT: del_minneg1=[" + llDeleteSubString("abc", mn, -1) + "]");
        llOwnerSay("\nRESULT: ss_min2=[" + llGetSubString("abc", mn, 2) + "]");
        llOwnerSay("\nRESULT: del_min2=[" + llDeleteSubString("abc", mn, 2) + "]");
        llOwnerSay("\nRESULT: ss_minwide=[" + llGetSubString("abc", mn + 2, mx - 1) + "]");
        llOwnerSay("\nRESULT: del_minwide=[" + llDeleteSubString("abc", mn + 2, mx - 1) + "]");
        llOwnerSay("\nRESULT: ss_minmax=[" + llGetSubString("abc", mn, mx) + "]");
        llOwnerSay("\nRESULT: del_minmax=[" + llDeleteSubString("abc", mn, mx) + "]");
        llOwnerSay("\nRESULT: ssi_empty=" + (string)llSubStringIndex("abc", ""));
        llOwnerSay("\nRESULT: ssi_both=" + (string)llSubStringIndex("", ""));
        llOwnerSay("\nRESULT: ins_neg=" + llInsertString("abc", -2, "X"));
        llOwnerSay("\nRESULT: ins_big=" + llInsertString("abc", 99, "X"));

        // ---- llChar / llOrd edges ----
        // The zero is computed, not written: elslc refuses a literal llChar(0)
        // now (C14 -- an LSL string cannot hold character zero, so the call can
        // only ever yield ""), and what this probe pins is what it yields at
        // RUNTIME, which is unchanged.  (integer)llFrand(0.5) is always 0 in SL
        // and opaque to the compiler's constant evaluator (which folds
        // llStringLength("x") - 1, the expression used here before), so the
        // probe still reaches the runtime llChar and the golden still reads 0.
        llOwnerSay("\nRESULT: chr_zero=" + (string)llStringLength(llChar((integer)llFrand(0.5))));
        llOwnerSay("\nRESULT: chr_surr=" + (string)llStringLength(llChar(55296)));
        llOwnerSay("\nRESULT: chr_toobig=" + (string)llStringLength(llChar(1114112)));
        llOwnerSay("\nRESULT: chr_rt=" + (string)llOrd(llChar(128512), 0));
        llOwnerSay("\nRESULT: ord_empty=" + (string)llOrd("", 0));
        llOwnerSay("\nRESULT: ord_oor=" + (string)llOrd("A", 5));
        llOwnerSay("\nRESULT: ord_neg=" + (string)llOrd("abc", -1));

        // ---- unicode case mapping (sharp s built via llChar; 1 = unchanged) ----
        string sharps = llChar(223);
        llOwnerSay("\nRESULT: up_sharps=" + (string)(llToUpper(sharps) == sharps));

        // ---- llStringTrim with newlines (base64 pins the exact bytes) ----
        llOwnerSay("\nRESULT: trim_nl=" + llStringToBase64(llStringTrim("\n x \n", STRING_TRIM)));

        // ---- llList2X type-strict conversion matrix ----
        llOwnerSay("\nRESULT: l2i_f=" + (string)llList2Integer([3.9], 0));
        llOwnerSay("\nRESULT: l2i_s=" + (string)llList2Integer(["42abc"], 0));
        llOwnerSay("\nRESULT: l2i_v=" + (string)llList2Integer([<1.0, 2.0, 3.0>], 0));
        llOwnerSay("\nRESULT: l2f_s=" + (string)llList2Float(["3.5x"], 0));
        llOwnerSay("\nRESULT: l2f_i=" + (string)llList2Float([7], 0));
        llOwnerSay("\nRESULT: l2v_s=" + (string)llList2Vector(["<1,2,3>"], 0));
        llOwnerSay("\nRESULT: l2r_s=" + (string)llList2Rot(["<0,0,0,1>"], 0));
        llOwnerSay("\nRESULT: l2k_i=[" + (string)llList2Key([7], 0) + "]");
        llOwnerSay("\nRESULT: l2k_s=" + (string)llList2Key(["abc"], 0));
        llOwnerSay("\nRESULT: l2s_oor=[" + llList2String([1, 2], 5) + "]");
        llOwnerSay("\nRESULT: l2s_neg=" + llList2String([1, 2, 3], -1));
        llOwnerSay("\nRESULT: l2s_negoor=[" + llList2String([1, 2], -5) + "]");

        // ---- float formatting in list context (6 decimals, unlike the
        //      5-per-component (string) cast of vector/rotation) ----
        llOwnerSay("\nRESULT: lf_f=" + llList2String([1.5], 0));
        llOwnerSay("\nRESULT: lf_v=" + llList2String([<1.0, 2.0, 3.0>], 0));
        llOwnerSay("\nRESULT: lf_r=" + llList2String([<0.0, 0.0, 0.0, 1.0>], 0));
        llOwnerSay("\nRESULT: lf_str=" + (string)[1.5, <1.0, 2.0, 3.0>]);
        // Length pins the decimal count exactly; floatcmp.awk would otherwise
        // accept 5- and 6-decimal components as numerically equal.
        llOwnerSay("\nRESULT: lf_strlen=" + (string)llStringLength((string)[<1.0, 2.0, 3.0>]));
        llOwnerSay("\nRESULT: lf_csv=" + llList2CSV([1.5]));

        // ---- llListFindList is type-strict ----
        llOwnerSay("\nRESULT: find_if=" + (string)llListFindList([1, 2, 3], [2.0]));
        llOwnerSay("\nRESULT: find_fi=" + (string)llListFindList([1.0, 2.0], [2]));
        llOwnerSay("\nRESULT: find_emptyneedle=" + (string)llListFindList([1, 2], []));
        llOwnerSay("\nRESULT: find_keystr=" + (string)llListFindList([(key)"abc"], ["abc"]));

        // ---- list functions: inverted / out-of-range ranges ----
        llOwnerSay("\nRESULT: dsl_inv=" + llDumpList2String(llDeleteSubList([0, 1, 2, 3, 4], 3, 1), "|"));
        llOwnerSay("\nRESULT: l2l_inv=" + llDumpList2String(llList2List([0, 1, 2, 3, 4], 3, 1), "|"));
        llOwnerSay("\nRESULT: lil_big=" + llDumpList2String(llListInsertList([1, 2], [9], 99), "|"));
        llOwnerSay("\nRESULT: lil_neg=" + llDumpList2String(llListInsertList([1, 2, 3], [9], -1), "|"));
        llOwnerSay("\nRESULT: lrl_inv=" + llDumpList2String(llListReplaceList([0, 1, 2, 3, 4], [9], 3, 1), "|"));
        llOwnerSay("\nRESULT: lrl_oor=" + llDumpList2String(llListReplaceList([0, 1, 2], [9], 5, 7), "|"));

        // ---- llListSort: mixed types, strides, vectors by magnitude ----
        llOwnerSay("\nRESULT: srt_mixed=" + llDumpList2String(llListSort([2, "b", 1.5, "a", 3], 1, TRUE), "|"));
        llOwnerSay("\nRESULT: srt_desc=" + llDumpList2String(llListSort([1, 3, 2], 1, FALSE), "|"));
        llOwnerSay("\nRESULT: srt_pairs=" + llDumpList2String(llListSort(["b", 2, "a", 1], 2, TRUE), "|"));
        llOwnerSay("\nRESULT: srt_odd=" + llDumpList2String(llListSort([3, 1, 2], 2, TRUE), "|"));
        llOwnerSay("\nRESULT: srt_stride0=" + llDumpList2String(llListSort([2, 1], 0, TRUE), "|"));
        llOwnerSay("\nRESULT: srt_vec=" + llDumpList2String(llListSort([<3.0, 0.0, 0.0>, <1.0, 0.0, 0.0>, <2.0, 0.0, 0.0>], 1, TRUE), "|"));

        // ---- CSV round-trip and the one-leading-space rule ----
        llOwnerSay("\nRESULT: csv_vec=" + (string)llGetListLength(llCSV2List(llList2CSV([<1.0, 2.0, 3.0>, 5]))));
        // Bracketed: the last element keeps a trailing space, which SL chat
        // would otherwise strip from the line.
        llOwnerSay("\nRESULT: csv_space=[" + llDumpList2String(llCSV2List("a, b ,c "), "|") + "]");

        // ---- llParseString2List / llParseStringKeepNulls edges ----
        llOwnerSay("\nRESULT: prs_empty=" + (string)llGetListLength(llParseString2List("", [","], [])));
        llOwnerSay("\nRESULT: keep_empty=" + (string)llGetListLength(llParseStringKeepNulls("", [","], [])));
        llOwnerSay("\nRESULT: keep_nulls=" + llDumpList2String(llParseStringKeepNulls(",a,", [","], []), "|"));
        llOwnerSay("\nRESULT: prs_drop=" + (string)llGetListLength(llParseString2List(",a,", [","], [])));
        llOwnerSay("\nRESULT: prs_spacer=" + llDumpList2String(llParseString2List("a1b", [], ["1"]), "|"));
        llOwnerSay("\nRESULT: prs_emptysep=" + llDumpList2String(llParseString2List("ab", [""], []), "|"));
        // SL honors only the first 8 separators; a 9th should be ignored.
        llOwnerSay("\nRESULT: prs_9sep=" + llDumpList2String(llParseString2List("a1b2c3d4e5f6g7h8i9j",
            ["1", "2", "3", "4", "5", "6", "7", "8", "9"], []), "|"));

        // ---- misc list semantics ----
        llOwnerSay("\nRESULT: dump_empty=" + (string)llStringLength(llDumpList2String([], "|")));
        llOwnerSay("\nRESULT: ent_key=" + (string)llGetListEntryType([(key)"k"], 0));
        llOwnerSay("\nRESULT: ent_oor=" + (string)llGetListEntryType([1], 5));
        llOwnerSay("\nRESULT: lst_nelong=" + (string)([1, 2, 3] != [4]));
        llOwnerSay("\nRESULT: lst_neshort=" + (string)([1] != [1, 2, 3]));

        // ---- assignment is an expression ----
        integer aa;
        integer bb;
        aa = (bb = 3) + 1;
        llOwnerSay("\nRESULT: asg_outer=" + (string)aa);
        llOwnerSay("\nRESULT: asg_inner=" + (string)bb);

        llOwnerSay("DONE");
    }
}
