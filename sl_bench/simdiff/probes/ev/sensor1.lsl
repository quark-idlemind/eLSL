// Sensors that find nothing, and what is detected in no_sensor.
integer N;
s(string x) { llOwnerSay(x); }
default {
    state_entry() { llSensor("no such name", NULL_KEY, AGENT, 5.0, PI); llSensor("other", "", SCRIPTED, 1.0, 0.0); llMessageLinked(LINK_THIS, 1, "lm", ""); s("asked"); }
    link_message(integer a, integer b, string c, key d) { s(c); }
    no_sensor() { s("none " + (string)llDetectedKey(0) + (string)llDetectedType(0)); if (++N == 1) state two; }
    sensor(integer n) { s("found"); }
}
state two {
    state_entry() { N = 0; llSensorRepeat("no such name", "", AGENT, 5.0, PI, 0.5); }
    no_sensor() { s("rep " + (string)(++N)); if (N == 3) { llSensorRemove(); llSetTimerEvent(1.2); } }
    timer() { s("timer"); llSetTimerEvent(0); state three; }
}
state three {
    state_entry() { N = 0; llSensorRepeat("no such name", "", AGENT, 5.0, PI, 0.3); llSleep(1.0); s("slept"); }
    no_sensor() { s("late " + (string)(++N)); if (N == 1) state four; }
}
state four { state_entry() { llSetTimerEvent(0.8); } no_sensor() { s("carried"); } timer() { s("DONE"); } }
