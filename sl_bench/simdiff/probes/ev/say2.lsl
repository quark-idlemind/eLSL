// Chat to a listener in the same script's other prim is out of reach here; this
// checks what llOwnerSay does with characters it may not pass.
default {
    state_entry() {
        llOwnerSay("a" + llChar(1) + "b" + llChar(7) + "c" + llChar(0x7f) + "d");
        llOwnerSay("a" + llChar(0x1F600) + "b" + llChar(0xFFFD) + "c" + llChar(0xFDD0) + "d");
        llOwnerSay(" \n");
        llOwnerSay("\n");
        llOwnerSay("x\n");
        llOwnerSay("/me waves");
        llOwnerSay("DONE");
    }
}
