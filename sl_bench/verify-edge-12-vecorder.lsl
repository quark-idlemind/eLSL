integer G = 0;
integer tag(integer v) { G = G * 10 + v; return v; }
default {
    state_entry() {
        vector v = <tag(1), tag(2), tag(3)>;
        llOwnerSay("\nRESULT: vec " + (string)G);
        G = 0;
        rotation r = <tag(1), tag(2), tag(3), tag(4)>;
        llOwnerSay("\nRESULT: rot " + (string)G);
        G = 0;
        list l = [tag(5), tag(6)];
        llOwnerSay("\nRESULT: list " + (string)G);
        G = 0;
        integer x = tag(7) - tag(8);
        llOwnerSay("\nRESULT: binop " + (string)G + " " + (string)x);
        llOwnerSay("DONE");
    }
}
