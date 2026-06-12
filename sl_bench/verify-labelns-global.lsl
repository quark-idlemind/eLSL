// Label/variable namespace probe: can a GLOBAL variable share its name with
// a label, with `jump` resolving to the label?  This is exactly the shape
// #pragma shrink-names can emit today (label names never enter the renamer's
// forbidden set), so if SL rejects it, shrink-names has a real collision bug;
// if SL compiles and prints 3, the overlap is benign.
integer a = 0;

default {
    state_entry() {
        @a;
        ++a;
        if (a < 3) jump a;
        llOwnerSay("\nRESULT: global " + (string)a);
        llOwnerSay("DONE");
    }
}
