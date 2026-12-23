// When an answer joins the queue: before or after what the next event queues?
integer n;
string log;
go() { log = ""; llMessageLinked(LINK_THIS, 1, "", ""); }
default {
    state_entry() { llSetTimerEvent(0); llSleep(0.5); llSensor("", NULL_KEY, AGENT, 0.1, 0.1); go(); }
    link_message(integer f, integer k, string s, key id) {
        log += " lm" + (string)k;
        if (k < 6) llMessageLinked(LINK_THIS, k + 1, "", "");
        else {
            llOwnerSay((string)n + log);
            if (++n == 1) { llSetColor(<1,0,0>, 0); go(); }
            else if (n == 2) { go(); llSetColor(<1,0,0>, 0); }
            else if (n == 3) { go(); llSensor("", NULL_KEY, AGENT, 0.1, 0.1); }
            else if (n == 4) { llSetTimerEvent(0.01); go(); }
            else if (n == 5) { llSetTimerEvent(0.05); go(); }
            else if (n == 6) { llSetTimerEvent(0); llSensorRepeat("", NULL_KEY, AGENT, 0.1, 0.1, 0.01); go(); }
            else llOwnerSay("DONE");
        }
    }
    no_sensor() { log += " sensor"; }
    changed(integer c) { log += " changed"; }
    timer() { log += " timer"; }
}
