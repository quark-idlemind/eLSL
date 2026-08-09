integer u4(integer p) {
    integer t = p;
    t = t * 3 + 11; t = t / 7 + 13; t = t * 5 + 17; t = t % 251 + 19;
    t = t * 7 + 23; t = t / 3 + 29; t = t * 11 + 31; t = t % 241 + 37;
    t = t * 13 + 41; t = t / 5 + 43; t = t * 17 + 47; t = t % 239 + 53;
    return t;
}
$no_inline integer f1(integer p) {
    integer x = u4(p) + 5;
    return x * 3;
}
$no_inline integer f2(integer p) {
    integer y = u4(p + 1) + 7;
    return y * 5;
}
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)(f1(seed) + f2(seed) + f1(seed + 1) + f2(seed + 2)));
} }
