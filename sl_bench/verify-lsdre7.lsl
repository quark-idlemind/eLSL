// Round 7: escaped parens \( \) in POSIX-Extended. Expect literal '(' ')'.
// Keyset: (a), a, (, ), a(b, ab, (), (ab)

seed() {
    llLinksetDataReset();
    llLinksetDataWrite("(a)", "v");
    llLinksetDataWrite("a", "v");
    llLinksetDataWrite("(", "v");
    llLinksetDataWrite(")", "v");
    llLinksetDataWrite("a(b", "v");
    llLinksetDataWrite("ab", "v");
    llLinksetDataWrite("()", "v");
    llLinksetDataWrite("(ab)", "v");
}

report(string label, string pattern) {
    list k = llLinksetDataFindKeys(pattern, 0, 0);
    llOwnerSay("\nRESULT: " + label + " n=" + (string)llGetListLength(k) +
        " [" + llDumpList2String(k, ",") + "]");
}

default {
    state_entry() {
        seed();
        // Q1 \(a\) : literal "(a)" -> [(a)]
        report("Q1_lit", "\\(a\\)");
        // Q2 ^\($ : lone "(" -> [(]
        report("Q2_open", "^\\($");
        // Q3 a\(b : "a(b" -> [a(b]
        report("Q3_mid", "a\\(b");
        // Q4 \(\) : "()" -> [()]
        report("Q4_empty", "\\(\\)");
        // Q5 \(.*\) : starts '(' ends ')' -> [(),(a),(ab)]
        report("Q5_span", "\\(.*\\)");
        // Q6 control: unescaped (a) is an ERE GROUP -> any key containing 'a'
        report("Q6_group", "(a)");
        // Q7 \(ab\)+ : literal "(ab)" then + on ')' -> matches "(ab)" (one ')')
        report("Q7_quant", "\\(ab\\)+");
        llOwnerSay("DONE");
    }
}
