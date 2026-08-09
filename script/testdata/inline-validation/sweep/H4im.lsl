#pragma merge-vars
$inline integer h(integer p) {
    integer t = p * 3 + 11;
    integer u = t / 7 + 13;
    integer v = u * 5 + 17;
    integer w = v % 251 + 19;
    return t + u + v + w;
}
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)(h(seed) + h(seed + 1) + h(seed + 2)));
} }
