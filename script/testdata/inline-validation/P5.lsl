integer u5(integer p) { return p + p + p + p + p; }
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)(u5(seed) + u5(seed + 1) + u5(seed + 2)));
} }
