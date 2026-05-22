integer g_result;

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
    integer a = 0;
    integer b = 0;
    integer c = 0;
    integer d = 0;
    integer x = 0;
}

default {
    state_entry() {
        result("arith2-local5-add3", llGetUsedMemory(), 0);
    }
}
