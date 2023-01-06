// Switch statments
//
inline say(string m) { llOwnerSay(m); }

example() {
	int i, j;

	say("Example of switch on true");
	switch {
	case i == 1: say("i is one");
	case j == 1: say("j is one");
	default:     say("neither is one");
	}

	say("Example of switch on value");
	switch (i) {
	case 1: say("i is one");
	case 2: say("i is two");
	case 3, 4: say("i is three or four");
	// A default case is optional
	}
	
	say("example of ifSwitch");
	$ifSwitch(i) {
	case 1: say("i is one");
	case 2: say("i is two");
	}

	say("example of returnSwitch");
	$returnSwitch(i) {
	case 1: say("i is one");
	case 2: say("i is two");
	}
}

// example() {
//     integer i;
//     integer j;
//     llOwnerSay("Example of switch on true");
//     if (i == 1)
//         llOwnerSay("i is one");
//     else if (j == 1)
//         llOwnerSay("j is one");
//     else
//         llOwnerSay("neither is one");
//     llOwnerSay("Example of switch on value");
//     if (i == 1)
//         llOwnerSay("i is one");
//     else if (i == 2)
//         llOwnerSay("i is two");
//     else if ((i == 3) || (i == 4))
//         llOwnerSay("i is three or four");
//     llOwnerSay("example of ifSwitch");
//     if (i == 1)
//         llOwnerSay("i is one");
//     if (i == 2)
//         llOwnerSay("i is two");
//     llOwnerSay("example of returnSwitch");
//     if (i == 1) {
//         llOwnerSay("i is one");
//         return;
//     }
//     if (i == 2) {
//         llOwnerSay("i is two");
//         return;
//     }
// }
