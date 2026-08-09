integer u1(integer p) { return p * 2 + 1; }
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)u1(seed));
} }
