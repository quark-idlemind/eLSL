// Link messages: values passed, order, and who gets them, without link 1.
say(string s) { llOwnerSay(s); }
default {
    state_entry() {
        llMessageLinked(LINK_THIS, -2147483648, "a\nb", "not a key");
        llMessageLinked(LINK_SET, 2, "", NULL_KEY);
        llMessageLinked(LINK_ALL_OTHERS, 3, "others", "");
        llMessageLinked(LINK_ALL_CHILDREN, 4, "children", "");
        llMessageLinked(2, 5, "two", "");
        llMessageLinked(0, 6, "zero", "");
        llMessageLinked(-9, 7, "minus nine", "");
        llMessageLinked(LINK_THIS, 8, "end", "");
    }
    link_message(integer s, integer num, string m, key k) {
        say((string)num + " from " + (string)s + " [" + m + "] [" + (string)k + "] " + (string)llGetListEntryType([k], 0));
        if (num == 8) say("DONE");
    }
}
