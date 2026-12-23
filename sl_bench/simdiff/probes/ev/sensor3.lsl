// Two llSensor calls in one handler; a repeat and a single one together.
integer N;
default {
    state_entry() { llSensor("aa", "", AGENT, 5.0, PI); llSensor("bb", "", AGENT, 5.0, PI); llSetTimerEvent(3.0); }
    no_sensor() { ++N; }
    timer() { llOwnerSay("two calls: " + (string)N); state two; }
}
state two {
    state_entry() { N = 0; llSensorRepeat("aa", "", AGENT, 5.0, PI, 1.0); llSensor("bb", "", AGENT, 5.0, PI); llSetTimerEvent(3.5); }
    no_sensor() { ++N; }
    timer() { llOwnerSay("repeat and one: " + (string)N); state three; }
}
state three {
    state_entry() { N = 0; llSetTimerEvent(2.2); }
    no_sensor() { ++N; }
    timer() { llOwnerSay("after the state change: " + (string)N); state four; }
}
state four {
    state_entry() { N = 0; llSensor("aa", "", AGENT, 5.0, PI); llSensorRemove(); llSetTimerEvent(2.2); }
    no_sensor() { ++N; }
    timer() { llOwnerSay("removed: " + (string)N); llOwnerSay("DONE"); }
}
