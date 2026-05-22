vector g1;
vector g2;
vector g3;
vector g4;
vector g5;
vector g6;
vector g7;
vector g8;
vector g9;
vector g10;
vector g11;
vector g12;
vector g13;
vector g14;
vector g15;
vector g16;
vector g17;
vector g18;
vector g19;
vector g20;
vector g21;
vector g22;
vector g23;
vector g24;
vector g25;
vector g26;
vector g27;
vector g28;
vector g29;
vector g30;
vector g31;
vector g32;
vector g33;
vector g34;
vector g35;
vector g36;
vector g37;
vector g38;
vector g39;
vector g40;
vector g41;
vector g42;
vector g43;
vector g44;
vector g45;
vector g46;
vector g47;
vector g48;
vector g49;
vector g50;
vector g51;
vector g52;
vector g53;
vector g54;
vector g55;
vector g56;
vector g57;
vector g58;
vector g59;
vector g60;
vector g61;
vector g62;
vector g63;
vector g64;
vector g65;
vector g66;
vector g67;
vector g68;
vector g69;
vector g70;
vector g71;
vector g72;
vector g73;
vector g74;
vector g75;
vector g76;
vector g77;
vector g78;
vector g79;
vector g80;
vector g81;
vector g82;
vector g83;
vector g84;
vector g85;
vector g86;
vector g87;
vector g88;
vector g89;
vector g90;
vector g91;
vector g92;
vector g93;
vector g94;
vector g95;
vector g96;
vector g97;
vector g98;
vector g99;
vector g100;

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
        result("bench-decl-vec-global-N100", llGetUsedMemory(), 0);
    }
}
