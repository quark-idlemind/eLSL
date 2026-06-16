// llEscapeURL / llUnescapeURL exact behavior.
default {
    state_entry() {
        llOwnerSay("\nRESULT: e-space [" + llEscapeURL("Hello World!") + "]");
        llOwnerSay("\nRESULT: e-punct [" + llEscapeURL("a/b?c=d&e+f") + "]");
        llOwnerSay("\nRESULT: e-unres [" + llEscapeURL("~_-.abcXYZ123") + "]");
        llOwnerSay("\nRESULT: e-utf8 [" + llEscapeURL("café") + "]");
        llOwnerSay("\nRESULT: e-sym [" + llEscapeURL("<1,2>:@") + "]");
        llOwnerSay("\nRESULT: e-star [" + llEscapeURL("*()'!") + "]");
        llOwnerSay("\nRESULT: u-space [" + llUnescapeURL("Hello%20World%21") + "]");
        llOwnerSay("\nRESULT: u-utf8 [" + llUnescapeURL("caf%C3%A9") + "]");
        llOwnerSay("\nRESULT: u-lower [" + llUnescapeURL("a%2fb") + "]");
        llOwnerSay("\nRESULT: u-plus [" + llUnescapeURL("a+b") + "]");
        llOwnerSay("DONE");
    }
}
