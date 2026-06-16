default {
    state_entry() {
        llOwnerSay("\nRESULT: sides " + (string)llGetNumberOfSides());
        llSetColor(<1.0, 1.0, 1.0>, -1);   // reset all faces white
        llSetAlpha(1.0, -1);
        llSetColor(<1.0, 0.0, 0.0>, 0);
        llSetColor(<0.0, 0.0, 1.0>, 1);
        llOwnerSay("\nRESULT: c0 " + (string)llGetColor(0));
        llOwnerSay("\nRESULT: c1 " + (string)llGetColor(1));
        llOwnerSay("\nRESULT: call " + (string)llGetColor(-1));
        llSetAlpha(0.25, 0);
        llSetAlpha(0.75, 1);
        llOwnerSay("\nRESULT: a0 " + (string)llGetAlpha(0));
        llOwnerSay("\nRESULT: aall " + (string)llGetAlpha(-1));
        llSetTexture("11111111-2222-3333-4444-555555555555", 2);
        llOwnerSay("\nRESULT: t2 " + llGetTexture(2));
        llSetLinkColor(LINK_THIS, <0.0, 1.0, 0.0>, 3);
        llOwnerSay("\nRESULT: lc3 " + (string)llGetColor(3));
        llOwnerSay("DONE");
    }
}
