integer g;

probe()
{
    g = 0;
}

result(integer mem) {
        llOwnerSay("\nbench-unroll-flat-N1 RESULT: " + (string)mem + " bytes");
        llOwnerSay("RUN NEXT");
}

default {
    state_entry() {
	result(llGetUsedMemory());
    }
}
