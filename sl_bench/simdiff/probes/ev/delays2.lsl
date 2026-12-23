// The time a call takes, in tenths of a second: some functions sleep.
t(string w) { llOwnerSay(w + " " + (string)llRound(llGetAndResetTime() * 10)); }
default { state_entry() {
    list l; string s;
    llSleep(0.5); llGetAndResetTime();
    l = llGetPrimitiveParams([PRIM_SIZE]); t("llGetPrimitiveParams");
    l = llGetLinkPrimitiveParams(0, [PRIM_SIZE]); t("llGetLinkPrimitiveParams");
    llSetScale(<0.5,0.5,0.5>); t("llSetScale");
    llSetRegionPos(llGetPos()); t("llSetRegionPos");
    llSetLocalRot(ZERO_ROTATION); t("llSetLocalRot");
    llScaleTexture(1, 1, 0); t("llScaleTexture");
    llRotateTexture(0, 0); t("llRotateTexture");
    llSetLinkTexture(0, TEXTURE_BLANK, 0); t("llSetLinkTexture");
    llSetTexture("nosuch", 0); t("llSetTexture nosuch");
    llSetPrimitiveParams([]); t("llSetPrimitiveParams empty");
    llSetPrimitiveParams([999]); t("llSetPrimitiveParams bad");
    llSetRenderMaterial(NULL_KEY, 0); t("llSetRenderMaterial");
    llSetLinkRenderMaterial(0, NULL_KEY, 0); t("llSetLinkRenderMaterial");
    llInstantMessage(NULL_KEY, "x"); t("llInstantMessage");
    llTextBox(NULL_KEY, "x", 5); t("llTextBox");
    llLoadURL(NULL_KEY, "x", "http://example.com"); t("llLoadURL");
    llSetRemoteScriptAccessPin(0); t("llSetRemoteScriptAccessPin");
    llGetNumberOfNotecardLines("nosuch"); t("llGetNumberOfNotecardLines");
    llRequestSimulatorData(llGetRegionName(), DATA_SIM_POS); t("llRequestSimulatorData");
    s = llXorBase64Strings("AAAA", "AAAA"); t("llXorBase64Strings");
    s = llGetSimulatorHostname(); t("llGetSimulatorHostname");
    l = llGetParcelPrimOwners(llGetPos()); t("llGetParcelPrimOwners");
    l = llGetPrimMediaParams(0, [PRIM_MEDIA_AUTO_PLAY]); t("llGetPrimMediaParams");
    l = llGetLinkMedia(0, 0, [PRIM_MEDIA_AUTO_PLAY]); t("llGetLinkMedia");
    llClearPrimMedia(0); t("llClearPrimMedia");
    llAdjustSoundVolume(1); t("llAdjustSoundVolume");
    llPreloadSound(NULL_KEY); t("llPreloadSound");
    llPreloadSound("nosuch"); t("llPreloadSound nosuch");
    llPlaySound("nosuch", 1); t("llPlaySound nosuch");
    llGiveInventory(NULL_KEY, "nosuch"); t("llGiveInventory nosuch");
    llGiveInventoryList(NULL_KEY, "x", []); t("llGiveInventoryList");
    llRemoveInventory("nosuch"); t("llRemoveInventory nosuch");
    llRezObject("nosuch", llGetPos(), ZERO_VECTOR, ZERO_ROTATION, 0); t("llRezObject nosuch");
    llRezAtRoot("nosuch", llGetPos(), ZERO_VECTOR, ZERO_ROTATION, 0); t("llRezAtRoot nosuch");
    llResetOtherScript("nosuch"); t("llResetOtherScript nosuch");
    llGetScriptState("nosuch"); t("llGetScriptState nosuch");
    llStartAnimation("nosuch"); t("llStartAnimation nosuch");
    llCreateLink(NULL_KEY, TRUE); t("llCreateLink");
    llBreakAllLinks(); t("llBreakAllLinks");
    llSetText("x", <1,1,1>, 1); t("llSetText");
    llParticleSystem([]); t("llParticleSystem");
    llMakeSmoke(0, 1, 1, 1, 1, "", ZERO_VECTOR); t("llMakeSmoke");
    llOwnerSay("DONE");
} }
