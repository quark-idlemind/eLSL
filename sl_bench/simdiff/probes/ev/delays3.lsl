// The second a missing asset costs: which functions, and which names count.
t(string w) { llOwnerSay(w + " " + (string)llRound(llGetAndResetTime() * 10)); }
default { state_entry() {
    list l; string s; key k;
    llSleep(0.5); llGetAndResetTime();
    llSetLinkTexture(0, "nosuch", 0); t("llSetLinkTexture nosuch");
    llSetTexture("", 0); t("llSetTexture empty");
    llSetTexture(NULL_KEY, 0); t("llSetTexture null");
    llSetLinkPrimitiveParamsFast(0, [PRIM_TEXTURE, 0, "nosuch", <1,1,0>, ZERO_VECTOR, 0.0]); t("fast PRIM_TEXTURE nosuch");
    llSetLinkPrimitiveParamsFast(0, [PRIM_NORMAL, 0, "nosuch", <1,1,0>, ZERO_VECTOR, 0.0]); t("fast PRIM_NORMAL nosuch");
    llSetLinkPrimitiveParamsFast(0, [PRIM_RENDER_MATERIAL, 0, "nosuch"]); t("fast PRIM_RENDER_MATERIAL nosuch");
    llSetRenderMaterial("nosuch", 0); t("llSetRenderMaterial nosuch");
    llSetLinkRenderMaterial(0, "nosuch", 0); t("llSetLinkRenderMaterial nosuch");
    llSetLinkPrimitiveParamsFast(0, [999]); t("fast bad code");
    llSetLinkPrimitiveParamsFast(0, [PRIM_SIZE, 1]); t("fast bad type");
    llPlaySound(NULL_KEY, 1); t("llPlaySound null");
    llPlaySound("", 1); t("llPlaySound empty");
    llPlaySound("5748decc-f629-461c-9a36-a35a221fe21f", 0.01); t("llPlaySound uuid");
    llPreloadSound("5748decc-f629-461c-9a36-a35a221fe21f"); t("llPreloadSound uuid");
    llTriggerSound("nosuch", 1); t("llTriggerSound nosuch");
    llTriggerSoundLimited("nosuch", 1, ZERO_VECTOR, ZERO_VECTOR); t("llTriggerSoundLimited nosuch");
    llLoopSound("nosuch", 1); t("llLoopSound nosuch");
    llLoopSoundMaster("nosuch", 1); t("llLoopSoundMaster nosuch");
    llLoopSoundSlave("nosuch", 1); t("llLoopSoundSlave nosuch");
    llPlaySoundSlave("nosuch", 1); t("llPlaySoundSlave nosuch");
    llLinkPlaySound(0, "nosuch", 1, 0); t("llLinkPlaySound nosuch");
    llCollisionSound("nosuch", 1); t("llCollisionSound nosuch");
    llCollisionSprite("nosuch"); t("llCollisionSprite nosuch");
    llParticleSystem([PSYS_SRC_TEXTURE, "nosuch"]); t("llParticleSystem nosuch");
    llRezObjectWithParams("nosuch", []); t("llRezObjectWithParams nosuch");
    llGiveInventory(llGetOwner(), "nosuch"); t("llGiveInventory nosuch");
    llGiveInventoryList(llGetOwner(), "x", ["nosuch"]); t("llGiveInventoryList nosuch");
    k = llGetInventoryKey("nosuch"); t("llGetInventoryKey nosuch");
    k = llGetInventoryCreator("nosuch"); t("llGetInventoryCreator nosuch");
    integer i = llGetInventoryPermMask("nosuch", MASK_OWNER); t("llGetInventoryPermMask nosuch");
    s = llGetNotecardLineSync("nosuch", 0); t("llGetNotecardLineSync nosuch");
    llStartObjectAnimation("nosuch"); t("llStartObjectAnimation nosuch");
    llStopAnimation("nosuch"); t("llStopAnimation nosuch");
    llSetScriptState("nosuch", FALSE); t("llSetScriptState nosuch");
    llRemoteLoadScriptPin(NULL_KEY, "nosuch", 1, 1, 1); t("llRemoteLoadScriptPin nosuch");
    llOwnerSay("DONE");
} }
