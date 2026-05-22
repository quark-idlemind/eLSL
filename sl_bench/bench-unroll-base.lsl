integer g;

probe()
{
}

result(integer mem) {
        llOwnerSay("\nbench-unroll-base RESULT: " + (string)mem + " bytes");
        llOwnerSay("RUN NEXT");
}

default {
    state_entry() {
	result(llGetUsedMemory());
    }
}
