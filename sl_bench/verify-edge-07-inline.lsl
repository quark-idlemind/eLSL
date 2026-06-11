#pragma auto-inline
integer G = 0;
$no_inline integer bump() { G = G * 10 + 1; return 100; }
integer inl1() { G = G * 10 + 2; return 7; }
integer inl2() { G = G * 10 + 2; return 7; }
integer inl3() { G = G * 10 + 2; return 7; }
integer inl4() { G = G * 10 + 2; return 7; }
$no_inline f2(integer a, integer b) { llOwnerSay("\nRESULT: args " + (string)G + " " + (string)a + " " + (string)b); }
default {
    state_entry() {
        integer r = inl1() + bump();
        llOwnerSay("\nRESULT: binop " + (string)G + " " + (string)r);
        G = 0;
        f2(bump(), inl2());
        G = 0;
        list L = [bump(), inl3()];
        llOwnerSay("\nRESULT: list " + (string)G + " " + llDumpList2String(L, "|"));
        G = 0;
        vector v = <(float)bump(), (float)inl4(), 0.0>;
        llOwnerSay("\nRESULT: vec " + (string)G + " " + (string)v);
        llOwnerSay("DONE");
    }
}
