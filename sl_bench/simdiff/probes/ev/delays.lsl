// The time a call takes, in tenths of a second: some functions sleep.
t(string w) { llOwnerSay(w + " " + (string)llRound(llGetAndResetTime() * 10)); }
default { state_entry() {
    llSleep(0.5); llGetAndResetTime(); 
    llSetPos(llGetPos()); t("llSetPos");
    llSetPrimitiveParams([PRIM_NAME, "x"]); t("llSetPrimitiveParams");
    llSetLinkPrimitiveParams(0, [PRIM_NAME, "x"]); t("llSetLinkPrimitiveParams");
    llSetLinkPrimitiveParamsFast(0, [PRIM_NAME, "x"]); t("llSetLinkPrimitiveParamsFast");
    llSetTexture(TEXTURE_BLANK, 0); t("llSetTexture");
    llOffsetTexture(0, 0, 0); t("llOffsetTexture");
    llRequestAgentData(llGetOwner(), DATA_ONLINE); t("llRequestAgentData");
    llGetNotecardLine("nosuch", 0); t("llGetNotecardLine");
    llSetText("", <1,1,1>, 1); t("llSetText");
    llSetRot(ZERO_ROTATION); t("llSetRot");
    llDialog(NULL_KEY, "x", [], 5); t("llDialog");
    llModifyLand(99, 0); t("llModifyLand");
    llSetScriptState("nosuch", TRUE); t("llSetScriptState");
    llRequestInventoryData("nosuch"); t("llRequestInventoryData");
    llParcelMediaQuery([]); t("llParcelMediaQuery");
    llOwnerSay("DONE");
} }
