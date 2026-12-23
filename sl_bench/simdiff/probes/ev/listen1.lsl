// Listens: do they outlive a state change; own chat; filters; llListenControl.
integer h; integer h2;
default {
    state_entry() { h = llListen(-7701, "", "", ""); h2 = llListen(-7702, "x", NULL_KEY, "m"); llOwnerSay((string)[h, " ", h2, " ", llListen(-7703, "", "", "")]);
        llListenRemove(h); llOwnerSay((string)llListen(-7704, "", "", "")); llListenControl(99, 1); llListenRemove(99); llSay(-7701, "own"); llSleep(0.3); state two; }
    listen(integer c, string n, key id, string m) { llOwnerSay("heard " + (string)c + m); }
}
state two { state_entry() { llOwnerSay((string)llListen(-7705, "", "", "")); llOwnerSay("DONE"); } }
