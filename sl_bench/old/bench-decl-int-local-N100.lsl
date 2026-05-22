probe()
{
    integer L1;
    integer L2;
    integer L3;
    integer L4;
    integer L5;
    integer L6;
    integer L7;
    integer L8;
    integer L9;
    integer L10;
    integer L11;
    integer L12;
    integer L13;
    integer L14;
    integer L15;
    integer L16;
    integer L17;
    integer L18;
    integer L19;
    integer L20;
    integer L21;
    integer L22;
    integer L23;
    integer L24;
    integer L25;
    integer L26;
    integer L27;
    integer L28;
    integer L29;
    integer L30;
    integer L31;
    integer L32;
    integer L33;
    integer L34;
    integer L35;
    integer L36;
    integer L37;
    integer L38;
    integer L39;
    integer L40;
    integer L41;
    integer L42;
    integer L43;
    integer L44;
    integer L45;
    integer L46;
    integer L47;
    integer L48;
    integer L49;
    integer L50;
    integer L51;
    integer L52;
    integer L53;
    integer L54;
    integer L55;
    integer L56;
    integer L57;
    integer L58;
    integer L59;
    integer L60;
    integer L61;
    integer L62;
    integer L63;
    integer L64;
    integer L65;
    integer L66;
    integer L67;
    integer L68;
    integer L69;
    integer L70;
    integer L71;
    integer L72;
    integer L73;
    integer L74;
    integer L75;
    integer L76;
    integer L77;
    integer L78;
    integer L79;
    integer L80;
    integer L81;
    integer L82;
    integer L83;
    integer L84;
    integer L85;
    integer L86;
    integer L87;
    integer L88;
    integer L89;
    integer L90;
    integer L91;
    integer L92;
    integer L93;
    integer L94;
    integer L95;
    integer L96;
    integer L97;
    integer L98;
    integer L99;
    integer L100;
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
        result("bench-decl-int-local-N100", llGetUsedMemory(), 0);
    }
}
