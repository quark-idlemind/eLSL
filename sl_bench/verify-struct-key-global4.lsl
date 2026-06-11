// Follow-up probe: is the EXACT existing zeroStructList global-initializer
// form (list)((key)"") + "" + 0.0 -- as referenced in the WI2 plan as
// pre-existing/established -- actually accepted as a global initializer?

list e = (list)((key)"") + "" + 0.0;

default {
    state_entry() {
        llOwnerSay("\nRESULT: F " + (string)llList2Key(e, 0) + "|" + llList2String(e, 1) + "|" + (string)llList2Float(e, 2));
        llOwnerSay("DONE");
    }
}
