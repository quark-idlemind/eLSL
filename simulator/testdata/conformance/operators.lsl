// Round 1: every binary/unary operator across integer/float/vector/rotation/
// string/list.  Each RESULT line is self-labeled; elslsim output and real-SL
// (automate) output are diffed.  Any mismatch is a faithfulness gap.

default {
    state_entry() {
        // ---- integer arithmetic ----
        llOwnerSay("\nRESULT: i_add=" + (string)(7 + 3));
        llOwnerSay("\nRESULT: i_sub=" + (string)(7 - 3));
        llOwnerSay("\nRESULT: i_mul=" + (string)(7 * 3));
        llOwnerSay("\nRESULT: i_div=" + (string)(17 / 5));
        llOwnerSay("\nRESULT: i_mod=" + (string)(17 % 5));
        llOwnerSay("\nRESULT: i_negdiv=" + (string)(-17 / 5));
        llOwnerSay("\nRESULT: i_negmod=" + (string)(-17 % 5));
        llOwnerSay("\nRESULT: i_modneg=" + (string)(17 % -5));

        // ---- integer bitwise / shift ----
        llOwnerSay("\nRESULT: i_and=" + (string)(12 & 10));
        llOwnerSay("\nRESULT: i_or=" + (string)(12 | 10));
        llOwnerSay("\nRESULT: i_xor=" + (string)(12 ^ 10));
        llOwnerSay("\nRESULT: i_inv=" + (string)(~12));
        llOwnerSay("\nRESULT: i_shl=" + (string)(3 << 4));
        llOwnerSay("\nRESULT: i_shr=" + (string)(100 >> 2));

        // ---- integer comparison / logical ----
        llOwnerSay("\nRESULT: i_gt=" + (string)(5 > 3));
        llOwnerSay("\nRESULT: i_lt=" + (string)(5 < 3));
        llOwnerSay("\nRESULT: i_ge=" + (string)(5 >= 5));
        llOwnerSay("\nRESULT: i_le=" + (string)(5 <= 4));
        llOwnerSay("\nRESULT: i_eq=" + (string)(5 == 5));
        llOwnerSay("\nRESULT: i_ne=" + (string)(5 != 5));
        llOwnerSay("\nRESULT: l_and=" + (string)(6 && 0));
        llOwnerSay("\nRESULT: l_or=" + (string)(0 || 3));
        llOwnerSay("\nRESULT: l_not0=" + (string)(!0));
        llOwnerSay("\nRESULT: l_not7=" + (string)(!7));
        llOwnerSay("\nRESULT: i_negneg=" + (string)(-(-5)));

        // ---- float arithmetic ----
        llOwnerSay("\nRESULT: f_add=" + (string)(1.5 + 2.25));
        llOwnerSay("\nRESULT: f_sub=" + (string)(5.0 - 1.25));
        llOwnerSay("\nRESULT: f_mul=" + (string)(2.5 * 4.0));
        llOwnerSay("\nRESULT: f_div=" + (string)(7.0 / 2.0));
        llOwnerSay("\nRESULT: f_gt=" + (string)(1.5 > 1.4));
        llOwnerSay("\nRESULT: f_eq=" + (string)(1.5 == 1.5));

        // ---- mixed int/float promotion ----
        llOwnerSay("\nRESULT: mix_id=" + (string)(7 / 2.0));
        llOwnerSay("\nRESULT: mix_di=" + (string)(7.0 / 2));
        llOwnerSay("\nRESULT: mix_add=" + (string)(3 + 0.5));
        llOwnerSay("\nRESULT: int_trunc=" + (string)(7 / 2));

        // ---- casts ----
        llOwnerSay("\nRESULT: c_if=" + (string)((integer)3.99));
        llOwnerSay("\nRESULT: c_ifneg=" + (string)((integer)(-3.99)));
        llOwnerSay("\nRESULT: c_is=" + (string)((integer)"42"));
        llOwnerSay("\nRESULT: c_ihex=" + (string)((integer)"0xff"));
        llOwnerSay("\nRESULT: c_ijunk=" + (string)((integer)"12abc"));
        llOwnerSay("\nRESULT: c_fs=" + (string)((float)"3.14"));
        llOwnerSay("\nRESULT: c_si=" + (string)42);
        llOwnerSay("\nRESULT: c_sf=" + (string)3.5);
        llOwnerSay("\nRESULT: c_svec=" + (string)(<1.0, 2.0, 3.0>));
        llOwnerSay("\nRESULT: c_srot=" + (string)(<0.0, 0.0, 0.0, 1.0>));
        llOwnerSay("\nRESULT: c_vecs=" + (string)((vector)"<1,2,3>"));

        // ---- vector operators ----
        llOwnerSay("\nRESULT: v_add=" + (string)(<1.0,2.0,3.0> + <4.0,5.0,6.0>));
        llOwnerSay("\nRESULT: v_sub=" + (string)(<1.0,2.0,3.0> - <4.0,5.0,6.0>));
        llOwnerSay("\nRESULT: v_scale=" + (string)(<1.0,2.0,3.0> * 2.0));
        llOwnerSay("\nRESULT: v_div=" + (string)(<2.0,4.0,6.0> / 2.0));
        llOwnerSay("\nRESULT: v_dot=" + (string)(<1.0,2.0,3.0> * <4.0,5.0,6.0>));
        llOwnerSay("\nRESULT: v_cross=" + (string)(<1.0,0.0,0.0> % <0.0,1.0,0.0>));
        llOwnerSay("\nRESULT: v_eq=" + (string)(<1.0,2.0,3.0> == <1.0,2.0,3.0>));
        llOwnerSay("\nRESULT: v_neg=" + (string)(-<1.0,2.0,3.0>));

        // ---- rotation operators ----
        llOwnerSay("\nRESULT: r_mul=" + (string)(<0.0,0.0,0.0,1.0> * <0.0,0.0,1.0,0.0>));

        // ---- string operators ----
        llOwnerSay("\nRESULT: s_cat=" + ("ab" + "cd"));
        llOwnerSay("\nRESULT: s_eq=" + (string)("abc" == "abc"));
        llOwnerSay("\nRESULT: s_ne=" + (string)("abc" != "abd"));

        // ---- list operators ----
        llOwnerSay("\nRESULT: lst_cat=" + (string)([1,2] + [3,4]));
        llOwnerSay("\nRESULT: lst_app=" + (string)([1,2,3] + 4));
        llOwnerSay("\nRESULT: lst_eqsame=" + (string)([1,2,3] == [4,5,6]));
        llOwnerSay("\nRESULT: lst_eqdiff=" + (string)([1,2,3] == [4,5]));

        // ---- assignment operators ----
        { integer i = 10; i += 5; llOwnerSay("\nRESULT: a_add=" + (string)i); }
        { integer i = 10; i -= 3; llOwnerSay("\nRESULT: a_sub=" + (string)i); }
        { integer i = 10; i *= 4; llOwnerSay("\nRESULT: a_mul=" + (string)i); }
        { integer i = 20; i /= 5; llOwnerSay("\nRESULT: a_div=" + (string)i); }
        { integer i = 20; i %= 7; llOwnerSay("\nRESULT: a_mod=" + (string)i); }
        { string s = "a"; s += "b"; llOwnerSay("\nRESULT: a_scat=" + s); }
        { vector v = <1.0,1.0,1.0>; v += <1.0,2.0,3.0>; llOwnerSay("\nRESULT: a_vadd=" + (string)v); }

        // ---- pre/post increment / decrement ----
        { integer i = 5; integer j = i++; llOwnerSay("\nRESULT: postinc_j=" + (string)j); llOwnerSay("\nRESULT: postinc_i=" + (string)i); }
        { integer i = 5; integer j = ++i; llOwnerSay("\nRESULT: preinc_j=" + (string)j); llOwnerSay("\nRESULT: preinc_i=" + (string)i); }
        { integer i = 5; integer j = i--; llOwnerSay("\nRESULT: postdec_j=" + (string)j); llOwnerSay("\nRESULT: postdec_i=" + (string)i); }
        { integer i = 5; integer j = --i; llOwnerSay("\nRESULT: predec_j=" + (string)j); llOwnerSay("\nRESULT: predec_i=" + (string)i); }

        llOwnerSay("DONE");
    }
}
