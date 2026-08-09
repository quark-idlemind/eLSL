$no_inline integer c(integer p) { return p * 5 + 3; }
$no_inline integer b(integer p) { return c(p) * 7 + 1; }
$no_inline integer a(integer p) { return b(p) * 3 + 9; }
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)a(seed));
} }
