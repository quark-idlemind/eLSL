// Validation probe: does elslsim reproduce real-SL evaluation semantics?
// Run in real SL (via automate) and in elslsim; the RESULT lines must match.
// 'ord' records the order tracer t() actually fires; values prove results
// are unchanged.  Only llOwnerSay (a supported builtin) is used.

string ord;

integer t(integer n) {        // tracer: append marker, return the value
    ord += (string)n;
    return n;
}

integer ff(integer a, integer b, integer c) {   // forces all 3 args to eval
    return a + b + c;
}

default {
    state_entry() {

        // (1) user-function argument order  -- expect L2R "123"
        ord = ""; ff(t(1), t(2), t(3));
        llOwnerSay("\nRESULT: argorder=" + ord);

        // (2) chained '+' operand order     -- expect R2L "421", value 7
        ord = ""; integer v2 = t(1) + t(2) + t(4);
        llOwnerSay("\nRESULT: addorder=" + ord);
        llOwnerSay("\nRESULT: addvalue=" + (string)v2);

        // (3) subtraction: order R2L "38" but value 5 regardless
        ord = ""; integer v3 = t(8) - t(3);
        llOwnerSay("\nRESULT: suborder=" + ord);
        llOwnerSay("\nRESULT: subvalue=" + (string)v3);

        // (4) '&&' with FALSE left -- if no short-circuit, '5' still fires
        ord = ""; integer v4 = t(0) && t(5);
        llOwnerSay("\nRESULT: andorder=" + ord);
        llOwnerSay("\nRESULT: andvalue=" + (string)v4);

        // (5) '||' with TRUE left  -- if no short-circuit, '6' still fires
        ord = ""; integer v5 = t(1) || t(6);
        llOwnerSay("\nRESULT: ororder=" + ord);
        llOwnerSay("\nRESULT: orvalue=" + (string)v5);

        // (6) list literal element order
        ord = ""; list L = [t(2), t(3), t(7)];
        llOwnerSay("\nRESULT: listorder=" + ord);

        // (7) mixed precedence  t(1) + t(2)*t(3) -- value 7
        ord = ""; integer v7 = t(1) + t(2) * t(3);
        llOwnerSay("\nRESULT: precorder=" + ord);
        llOwnerSay("\nRESULT: precvalue=" + (string)v7);

        llOwnerSay("DONE");
    }
}
