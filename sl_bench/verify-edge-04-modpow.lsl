default {
    state_entry() {
        llOwnerSay("\nRESULT: mp1 " + (string)llModPow(-2, 2, 5));
        llOwnerSay("\nRESULT: mp2 " + (string)llModPow(-1, 1, 7));
        llOwnerSay("\nRESULT: mp3 " + (string)llModPow(-3, 3, 100));
        llOwnerSay("DONE");
    }
}
