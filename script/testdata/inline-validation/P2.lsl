integer u2(integer p) { return (p * 3 + 7) ^ (p / 5); }
default { state_entry() {
    integer seed = llGetUnixTime();
    integer a = u2(seed);
    integer b = u2(seed + 1);
    integer c = u2(seed + 2);
    integer d = u2(seed + 3);
    llOwnerSay((string)(a + b + c + d));
} }
