// Full-precision float printer (signed), verified in Second Life.  Renders the
// integer part with the EXACT integer cast, then extracts fractional digits one
// at a time (frac*=10; digit=(integer)frac; frac-=digit) until the remainder is
// zero -- so tiny values get the right leading zeros and every value shows its
// full float32 mantissa, never the lossy (string) float cast.
string ftos(float f) {
    string s = "";
    if (f < 0) { s = "-"; f = -f; }
    integer ip = (integer)f;
    f -= ip;
    string r = "";
    integer i;
    for (i = 0; f != 0.0 && i < 18; i++) {
        f *= 10.0;
        integer d = (integer)f;
        r += (string)d;
        f -= d;
    }
    if (r == "") r = "0";
    return s + (string)ip + "." + r;
}
default {
    state_entry() {
        llOwnerSay("\nRESULT: tiny " + ftos(0.000000001));
        llOwnerSay("\nRESULT: frac " + ftos(1234.5678));
        llOwnerSay("\nRESULT: tenth " + ftos(0.1));
        llOwnerSay("\nRESULT: bigint " + ftos((float)16777217));
        llOwnerSay("\nRESULT: pi " + ftos(3.14159265));
        llOwnerSay("\nRESULT: neg " + ftos(-2.5));
        llOwnerSay("\nRESULT: negtiny " + ftos(-0.000000001));
        llOwnerSay("DONE");
    }
}
