// Round 2b: state transitions.  Verifies (a) code after `state X;` does NOT
// run, (b) old state_exit fires then new state_entry, (c) globals persist
// across state changes.  Diffed UNSORTED so emission order is also checked.

integer counter;

default {
    state_entry() {
        counter = 7;
        llOwnerSay("\nRESULT: a_default_entry=1");
        state second;
        llOwnerSay("\nRESULT: b_unreachable=1");   // must NOT appear
    }
    state_exit() {
        llOwnerSay("\nRESULT: c_default_exit=1");
    }
}

state second {
    state_entry() {
        llOwnerSay("\nRESULT: d_second_entry=1");
        llOwnerSay("\nRESULT: e_global_persist=" + (string)counter);
        llOwnerSay("DONE");
    }
}
