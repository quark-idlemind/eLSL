// One sensor at a time, each kind; three seconds for an answer.
list Q = ["no such name", AGENT, 5.0, PI, "", AGENT, 0.0, PI, "", AGENT, 5.0, 0.0, "zz", SCRIPTED, 1.0, 0.0, "zz", 6, 10.0, PI, "zz", 0, 10.0, PI];
integer I; integer Got;
ask() { Got = 0; integer j = I * 4; if (j >= llGetListLength(Q)) { llOwnerSay("DONE"); return; }
    llSensor(llList2String(Q, j), "", llList2Integer(Q, j + 1), llList2Float(Q, j + 2), llList2Float(Q, j + 3)); llSetTimerEvent(3.0); }
default {
    state_entry() { ask(); }
    no_sensor() { ++Got; llOwnerSay((string)I + " none"); }
    sensor(integer n) { ++Got; llOwnerSay((string)I + " found " + (string)(n > 0)); }
    timer() { if (!Got) llOwnerSay((string)I + " silent"); ++I; ask(); }
}
