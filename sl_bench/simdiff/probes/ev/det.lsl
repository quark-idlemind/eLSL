// llDetected* with nothing detected, and in link_message.
all(string w) {
    llOwnerSay(w + llDumpList2String([llDetectedKey(0), llDetectedName(0), llDetectedOwner(0), llDetectedGroup(0), llDetectedPos(0), llDetectedRot(0), llDetectedVel(0), llDetectedType(0), llDetectedLinkNumber(0), llDetectedGrab(0), llDetectedTouchFace(0), llDetectedTouchST(0), llDetectedTouchUV(0), llDetectedTouchPos(0), llDetectedTouchNormal(0), llDetectedTouchBinormal(0), llDetectedRezzer(0)], "|"));
    llOwnerSay((string)llGetListEntryType([llDetectedKey(0)], 0) + (string)llStringLength(llDetectedKey(0)) + "/" + (string)llStringLength(llDetectedKey(1)) + "/" + (string)llStringLength(llDetectedOwner(0)));
}
default {
    state_entry() { all("entry "); llMessageLinked(LINK_THIS, 0, "", ""); }
    link_message(integer s, integer num, string m, key k) { all("link "); llOwnerSay("DONE"); }
}
