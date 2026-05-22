integer g1;
integer g2;
integer g3;
integer g4;
integer g5;
integer g6;
integer g7;
integer g8;
integer g9;
integer g10;
integer g11;
integer g12;
integer g13;
integer g14;
integer g15;
integer g16;
integer g17;
integer g18;
integer g19;
integer g20;
integer g21;
integer g22;
integer g23;
integer g24;
integer g25;
integer g26;
integer g27;
integer g28;
integer g29;
integer g30;
integer g31;
integer g32;
integer g33;
integer g34;
integer g35;
integer g36;
integer g37;
integer g38;
integer g39;
integer g40;
integer g41;
integer g42;
integer g43;
integer g44;
integer g45;
integer g46;
integer g47;
integer g48;
integer g49;
integer g50;
integer g51;
integer g52;
integer g53;
integer g54;
integer g55;
integer g56;
integer g57;
integer g58;
integer g59;
integer g60;
integer g61;
integer g62;
integer g63;
integer g64;
integer g65;
integer g66;
integer g67;
integer g68;
integer g69;
integer g70;
integer g71;
integer g72;
integer g73;
integer g74;
integer g75;
integer g76;
integer g77;
integer g78;
integer g79;
integer g80;
integer g81;
integer g82;
integer g83;
integer g84;
integer g85;
integer g86;
integer g87;
integer g88;
integer g89;
integer g90;
integer g91;
integer g92;
integer g93;
integer g94;
integer g95;
integer g96;
integer g97;
integer g98;
integer g99;
integer g100;

probe()
{
}

// Set count to the number of times the statement is found in probe.
// For the baseline this will be 0.  For most tests this will be 512.
result(string name, integer mem, integer count) {
    if (count) {
        integer old = (integer)llLinksetDataRead("mem");
        string s = llLinksetDataRead("name");
        if (s != name ) {
            llOwnerSay("Baseline is for " + s + " but test is for " + name);
            return;
        }
        llOwnerSay(name + " Test memory: " + (string)mem);
        llOwnerSay(name + " Individual : " + (string)((float)(mem - old)/(float)count) + " bytes");
    } else {
        llLinksetDataWrite("mem", (string)mem);
        llLinksetDataWrite("name", name);
        llOwnerSay(name + " Base memory: " + (string)mem);
    }
}

default {
    state_entry() {
        result("bench-decl-int-global-N100", llGetUsedMemory(), 0);
    }
}
