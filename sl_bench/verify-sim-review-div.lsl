// Simulator review probe P6 (2026-07-01): INT_MIN / -1 and INT_MIN % -1.
// Mono (C#) throws OverflowException for both; if SL surfaces that as a
// Math Error the script crashes and DONE never arrives (run this probe LAST,
// in its own automate invocation).  Go (the sim) wraps: quotient INT_MIN, rem 0.
default {
    state_entry() {
        integer z = llGetUnixTime() & 0;
        integer m = -2147483648 + z;
        integer d = -1 + z;
        llOwnerSay("\nRESULT: P6 " + (string)(m / d) + " " + (string)(m % d));
        llOwnerSay("DONE");
    }
}
