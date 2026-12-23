// Link message targets, senders and argument kinds in a one-prim object.
say(string s) { llOwnerSay(s); }
default {
    state_entry() {
        say("me " + (string)llGetLinkNumber() + " prims " + (string)llGetNumberOfPrims());
        llMessageLinked(LINK_SET, 1, "set", NULL_KEY); llMessageLinked(LINK_ROOT, 2, "root", ""); llMessageLinked(LINK_ALL_OTHERS, 3, "others", "");
        llMessageLinked(LINK_ALL_CHILDREN, 4, "children", ""); llMessageLinked(LINK_THIS, 5, "this", "abc"); llMessageLinked(0, 6, "zero", "");
        llMessageLinked(1, 7, "one", ""); llMessageLinked(2, 8, "two", ""); llMessageLinked(-5, 9, "-5", ""); llMessageLinked(255, 10, "255", "");
        llMessageLinked(LINK_THIS, 99, "end", "");
    }
    link_message(integer s, integer num, string m, key k) { say((string)num + " " + m + " from " + (string)s + " [" + (string)k + "] " + (string)(k == NULL_KEY)); if (num == 99) say("DONE"); }
}
