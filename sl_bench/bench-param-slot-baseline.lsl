integer sink;

result(string name, integer mem, integer count) {
    if (count) {
        integer old = (integer)llLinksetDataRead("mem");
        string s = llLinksetDataRead("name");
        if (s != name ) {
            llOwnerSay("Baseline is for " + s + " but test is for " + name);
        } else {
                llOwnerSay(name + " Test memory: " + (string)mem);
                llOwnerSay("\n" + name + " RESULT: " + (string)((float)(mem - old)/(float)count) + " bytes");
        }
    } else {
        llLinksetDataWrite("mem", (string)mem);
        llLinksetDataWrite("name", name);
        llOwnerSay(name + " Base memory: " + (string)mem);
    }
    llOwnerSay("RUN NEXT");
}

// probe: 2 params (p1=slot1, p2=slot2 if params count; or param slots separate)
// then locals a, b, c -- c is the 5th name in the frame if params count
probe(integer p1, integer p2) {
    integer a;
    integer b;
    integer c;
}

default {
    state_entry() {
        result("bench-param-slot", llGetUsedMemory(), 0);
    }
}
