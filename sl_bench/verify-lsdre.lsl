// Probe the regular-expression engine behind llLinksetDataFindKeys /
// llLinksetDataDeleteFound in live SL, and compare against elslsim (RE2).
//
// Each test emits a line "RESULT: <label> n=<count> [<comma-joined-keys>]".
// automate captures the text after "RESULT:" and advances on "DONE".
//
// Seed keyset (inserted in scrambled order to also probe result sort order):
//   banana, apple, a1b2, APPLE, foo_bar, aaa, abc123, "hello world"

seed() {
    llLinksetDataReset();
    llLinksetDataWrite("banana", "v");
    llLinksetDataWrite("apple", "v");
    llLinksetDataWrite("a1b2", "v");
    llLinksetDataWrite("APPLE", "v");
    llLinksetDataWrite("foo_bar", "v");
    llLinksetDataWrite("aaa", "v");
    llLinksetDataWrite("abc123", "v");
    llLinksetDataWrite("hello world", "v");
}

report(string label, string pattern) {
    list k = llLinksetDataFindKeys(pattern, 0, 0);
    llOwnerSay("\nRESULT: " + label + " n=" + (string)llGetListLength(k) +
        " [" + llDumpList2String(k, ",") + "]");
}

default {
    state_entry() {
        seed();

        // T1 sort order / match-all: does SL sort the result? how?
        report("T1_dotstar", ".*");

        // T2 GNU/Boost word boundary \< \>  (RE2: invalid escape -> [])
        report("T2_wordbound", "\\<apple\\>");

        // T3 Boost lowercase class \l  (RE2: invalid escape -> [])
        report("T3_lower", "\\l+");

        // T4 Boost uppercase class \u  (RE2: invalid escape -> [])
        report("T4_upper", "\\u+");

        // T5 backreference (a)\1  (RE2: unsupported -> [])
        report("T5_backref", "(a)\\1");

        // T6 lookahead a(?=1)  (RE2: unsupported -> [])
        report("T6_lookahead", "a(?=1)");

        // T7 POSIX class [[:upper:]] (supported everywhere - sanity)
        report("T7_posix_upper", "[[:upper:]]");

        // T8 anchoring: bare "ppl" -> search matches apple; full-match -> []
        report("T8_search", "ppl");

        // T9 inline case-insensitive (?i)apple -> apple + APPLE
        report("T9_icase", "(?i)apple");

        // T10 end anchor bar$ -> foo_bar
        report("T10_endanchor", "bar$");

        // T11 \d digit class (Perl/Boost; also RE2) -> keys with a digit
        report("T11_digit", "\\d");

        // T12 \w word class -> nearly everything (RE2 supports too)
        report("T12_word", "^\\w+$");

        // T13 confirm DeleteFound shares the engine: delete \<apple\>,
        //     then list survivors.  Boost -> removes "apple" only.
        list d = llLinksetDataDeleteFound("\\<apple\\>", "");
        list surv = llLinksetDataFindKeys(".*", 0, 0);
        llOwnerSay("\nRESULT: T13_deletefound deleted=" + llList2String(d, 0) +
            " survivors=[" + llDumpList2String(surv, ",") + "]");

        llOwnerSay("DONE");
    }
}
