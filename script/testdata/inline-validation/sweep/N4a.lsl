integer h(integer p) {
    integer t = p * 3 + 11;
    t = t / 7 + 13;
    t = t * 5 + 17;
    t = t % 251 + 19;
    t = t * 7 + 23;
    t = t / 3 + 29;
    return t;
}
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)(h(seed + 0) + h(seed + 1) + h(seed + 2) + h(seed + 3)));
} }
