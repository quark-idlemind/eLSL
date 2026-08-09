$inline integer u3(integer p) {
    integer t = p;
    t = t * 3 + 11; t = t / 7 + 13; t = t * 5 + 17; t = t % 251 + 19;
    t = t * 7 + 23; t = t / 3 + 29; t = t * 11 + 31; t = t % 241 + 37;
    t = t * 13 + 41; t = t / 5 + 43; t = t * 17 + 47; t = t % 239 + 53;
    return t;
}
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)(u3(seed) + u3(seed + 1) + u3(seed + 2)));
} }
