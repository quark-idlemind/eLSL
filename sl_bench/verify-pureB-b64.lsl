// integer <-> base64.
default {
    state_entry() {
        llOwnerSay("\nRESULT: i2b-1 " + llIntegerToBase64(1));
        llOwnerSay("\nRESULT: i2b-255 " + llIntegerToBase64(255));
        llOwnerSay("\nRESULT: i2b-neg1 " + llIntegerToBase64(-1));
        llOwnerSay("\nRESULT: i2b-big " + llIntegerToBase64(305419896));
        llOwnerSay("\nRESULT: b2i-known " + (string)llBase64ToInteger("3q0AAA=="));
        llOwnerSay("\nRESULT: b2i-1 " + (string)llBase64ToInteger("AAAAAQ=="));
        llOwnerSay("\nRESULT: b2i-rt " + (string)llBase64ToInteger(llIntegerToBase64(305419896)));
        llOwnerSay("DONE");
    }
}
