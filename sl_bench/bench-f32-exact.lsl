// Exact decimal of a float32 via big-integer arithmetic.  Decompose f = m*2^e
// (m a 24-bit int, e an int) by exact *2 // /2 scaling; if e>=0 the value is the
// integer m*2^e, else it is m*5^k/10^k (k=-e).  bmul multiplies a decimal-string
// bignum by a small int.  Reproduces the float32 extremes exactly.
string bmul(string num, integer mul) {
    integer carry = 0;
    string out = "";
    integer i = llStringLength(num) - 1;
    for (; i >= 0; i--) {
        integer p = ((integer)llGetSubString(num, i, i)) * mul + carry;
        out = (string)(p % 10) + out;
        carry = p / 10;
    }
    while (carry > 0) { out = (string)(carry % 10) + out; carry /= 10; }
    return out;
}
string ftos(float f) {
    if (f == 0.0) return "0";
    string sign = "";
    if (f < 0) { sign = "-"; f = -f; }
    integer e = 0;
    while (f >= 16777216.0) { f *= 0.5; e++; }
    while (f < 8388608.0)   { f *= 2.0; e--; }
    string num = (string)((integer)f);
    integer i;
    if (e >= 0) {
        for (i = 0; i < e; i++) num = bmul(num, 2);
        return sign + num;
    }
    integer k = -e;
    for (i = 0; i < k; i++) num = bmul(num, 5);
    while (k > 0 && llGetSubString(num, -1, -1) == "0") { num = llGetSubString(num, 0, -2); k--; }
    if (k == 0) return sign + num;
    integer L = llStringLength(num);
    if (L <= k) {
        string z = "";
        for (i = 0; i < k - L; i++) z += "0";
        return sign + "0." + z + num;
    }
    return sign + llGetSubString(num, 0, L - k - 1) + "." + llGetSubString(num, L - k, -1);
}
default {
    state_entry() {
        llOwnerSay("\nRESULT:" + ftos(3.402823466e38));
        llOwnerSay("\nRESULT:" + ftos(1.17549435e-38));
        llOwnerSay("\nRESULT:" + ftos(1.4012984643e-45));
        llOwnerSay("DONE");
    }
}
