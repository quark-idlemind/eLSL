// Init functions are inserted at the start of the default state_entry.
// the syntax is:
//
// init { STATEMENTS }
// init NAME  { STATEMENTS }
//
// The first init is always included in state_entry.  When the init has a
// NAME then it is only included if a function named NAME is called.

init {
	say("Called at start of state_entry");
}

init foo {
	say("included because foo is called");
}

foo() {
	say("foo");
}

init bar {
	say("not included because bar is not called");
}

bar() {
	say("bar");
}



default {
	state_entry(){
		foo();
	}
}

// foo() {
//     llOwnerSay("foo");
// }
// 
// 
// default {
//     state_entry() {
//         llOwnerSay("Called at start of state_entry");
//         llOwnerSay("included because foo is called");
//         foo();
//     }
// }
