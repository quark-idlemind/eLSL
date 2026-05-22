vector sink;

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
    vector L1;
    vector L2;
    vector L3;
    vector L4;
    vector L5;
    vector L6;
    vector L7;
    vector L8;
    vector L9;
    vector L;
}

default {
    state_entry() {
        result("bench-vec-read-local10", llGetUsedMemory(), 0);
    }
}
