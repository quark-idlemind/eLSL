probe()
{
    vector L1;
    vector L2;
    vector L3;
    vector L4;
    vector L5;
    vector L6;
    vector L7;
    vector L8;
    vector L9;
    vector L10;
    vector L11;
    vector L12;
    vector L13;
    vector L14;
    vector L15;
    vector L16;
    vector L17;
    vector L18;
    vector L19;
    vector L20;
    vector L21;
    vector L22;
    vector L23;
    vector L24;
    vector L25;
    vector L26;
    vector L27;
    vector L28;
    vector L29;
    vector L30;
    vector L31;
    vector L32;
    vector L33;
    vector L34;
    vector L35;
    vector L36;
    vector L37;
    vector L38;
    vector L39;
    vector L40;
    vector L41;
    vector L42;
    vector L43;
    vector L44;
    vector L45;
    vector L46;
    vector L47;
    vector L48;
    vector L49;
    vector L50;
    vector L51;
    vector L52;
    vector L53;
    vector L54;
    vector L55;
    vector L56;
    vector L57;
    vector L58;
    vector L59;
    vector L60;
    vector L61;
    vector L62;
    vector L63;
    vector L64;
    vector L65;
    vector L66;
    vector L67;
    vector L68;
    vector L69;
    vector L70;
    vector L71;
    vector L72;
    vector L73;
    vector L74;
    vector L75;
    vector L76;
    vector L77;
    vector L78;
    vector L79;
    vector L80;
    vector L81;
    vector L82;
    vector L83;
    vector L84;
    vector L85;
    vector L86;
    vector L87;
    vector L88;
    vector L89;
    vector L90;
    vector L91;
    vector L92;
    vector L93;
    vector L94;
    vector L95;
    vector L96;
    vector L97;
    vector L98;
    vector L99;
    vector L100;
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
        result("bench-decl-vec-local-N100", llGetUsedMemory(), 0);
    }
}
