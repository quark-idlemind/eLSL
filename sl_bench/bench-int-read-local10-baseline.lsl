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

probe() {
    integer L1;
    integer L2;
    integer L3;
    integer L4;
    integer L5;
    integer L6;
    integer L7;
    integer L8;
    integer L9;
    integer L;
}

default {
    state_entry() {
        result("bench-int-read-local10", llGetUsedMemory(), 0);
    }
}
