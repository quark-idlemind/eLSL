// One-off fidelity probe: float32 vs float64 arithmetic.  Each RESULT line is a
// case whose value differs between single and double precision.  Run through
// elslsim AND automate(SL); the values must match.
default {
    state_entry() {
        float r1 = (float)16777217;
        llOwnerSay("\nRESULT: bigint " + (string)r1);

        float a = 100000000.0;
        float b = 1.0;
        float r2 = a + b;
        llOwnerSay("\nRESULT: add " + (string)r2);

        llOwnerSay("\nRESULT: vadd " + (string)(<100000000.0,0,0> + <1.0,0,0>));

        vector da = <100000000.0, 1.0, 0>;
        vector db = <1.0, 1.0, 0>;
        llOwnerSay("\nRESULT: dot " + (string)(da * db));

        llOwnerSay("\nRESULT: vscale " + (string)(<1.0,0,0> * 16777217));

        float f = 0;
        integer i;
        for (i = 0; i < 100; i++) { f += 0.1; }
        llOwnerSay("\nRESULT: accum " + (string)f);

        float q = 1.0;
        for (i = 0; i < 30; i++) { q = q * 1.1; }
        llOwnerSay("\nRESULT: mulchain " + (string)q);

        llOwnerSay("DONE");
    }
}
