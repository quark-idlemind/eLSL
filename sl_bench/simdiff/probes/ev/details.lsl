// llGetObjectDetails: the type and value of every code.  Run with --rez.
string f(key who, integer c) {
    list l = llGetObjectDetails(who, [c]);
    string s = llList2String(l, 0);
    if (s == (string)llGetOwner()) s = "OWNER";
    else if (s == (string)llGetKey()) s = "SELF";
    else if ((key)s) s = "KEY";
    // What an avatar wears, weighs and measures is nobody's business: the type will do.
    if (who == llGetOwner()) if (~llListFindList([9, 10, 11, 12, 15, 16, 30, 31, 35, 40, 43, 47], [c])) s = "-";
    return (string)c + ":" + (string)llGetListEntryType(l, 0) + ":" + s;
}
default { state_entry() {
    integer c;
    llSetText("", ZERO_VECTOR, 1);
    for (c = -1; c < 60; ++c) if (c != 1 && c != 3 && c != 4) llOwnerSay("prim " + f(llGetKey(), c));
    for (c = -1; c < 60; ++c) if (c < 1 || c > 8) llOwnerSay("agent " + f(llGetOwner(), c));
    llOwnerSay("DONE");
} }
