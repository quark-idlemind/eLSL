$no_inline integer g(integer p) {
    integer t = p * 3 + 11;
    t = t / 7 + 13;
    t = t * 5 + 17;
    t = t % 251 + 19;
    t = t * 7 + 23;
    t = t / 3 + 29;
    return t;
}
$no_inline integer m(integer p) {
    return g(p) + g(p + 1) + 7;
}
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)(m(seed) + m(seed + 7) + m(seed + 14)));
} }
