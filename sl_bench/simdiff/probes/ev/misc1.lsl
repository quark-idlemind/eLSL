// Time, and events that follow from calls in the same script.
say(string s) { llOwnerSay(s); }
integer t0;
default {
    state_entry() {
        llResetTime(); llSleep(0.55); say("time " + (string)((integer)(llGetTime() * 10)));
        float a = llGetAndResetTime(); say("reset " + (string)((integer)(llGetTime() * 10)) + " " + (string)(a > 0.5));
        llSleep(-1); llSleep(0); say("slept");
        t0 = llGetUnixTime(); llSleep(2.2); say("unix " + (string)(llGetUnixTime() - t0 >= 2));
        say("stamp " + (string)llStringLength(llGetTimestamp()) + " " + (string)llStringLength(llGetDate()));
        say("mem " + (string)(llGetFreeMemory() > 1000) + (string)(llGetUsedMemory() > 100) + " " + (string)llGetMemoryLimit() + " " + (string)llSetMemoryLimit(100000) + (string)llSetMemoryLimit(1) + (string)llSetMemoryLimit(65536));
        say("frand " + (string)llFrand(0) + " " + (string)(llFrand(-1) <= 0) + " " + (string)(llFrand(5) < 5));
        say("name " + (string)(llGetScriptName() != "") + (string)llGetScriptState(llGetScriptName()) + " " + (string)llGetStartParameter());
        key q = llRequestAgentData(llGetOwner(), DATA_ONLINE); say("dataserver key " + (string)(q != NULL_KEY));
        q = llHTTPRequest("bad url", [], ""); say("http " + (string)(q == NULL_KEY));
        say("env " + llGetEnv("nope") + "|" + llGetEnv("") + "|" + (string)(llGetEnv("sim_channel") != ""));
        say("uuid " + (string)llStringLength(llGenerateKey()));
        say("region " + (string)(llGetRegionName() != "") + (string)(llGetRegionFPS() > 1) + (string)llGetRegionFlags());
        say("handles " + (string)llListen(5, "", NULL_KEY, "") + " " + (string)llListen(5, "", NULL_KEY, "") + " " + (string)llListen(6, "", NULL_KEY, ""));
    }
    dataserver(key q, string d) { say("dataserver " + d); llSleep(0.3); say("DONE"); }
}
