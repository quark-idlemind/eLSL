integer c(integer p) { return p * 5 + 3; }
integer b(integer p) { return c(p) * 7 + 1; }
integer a(integer p) { return b(p) * 3 + 9; }
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)a(seed));
} }
