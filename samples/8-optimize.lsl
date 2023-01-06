// Optimizations

inline say(string m) { llOwnerSay(m); }

int isay(string m) {
	say(m);
	return 0;
}

int unusedVariable1;
int unusedVariable2 = 42;
int usedVariable = unusedVariable2 + 1; // computed at runtime

onevercalled() {
	say("this will go away as it is never called");
}

eliding() {
	unusedVariable2 = unusedVariable1 + usedVariable + 1;
	if FALSE {
		say("This code is removed");
	} else {
		say("This code stays");
	}
	if (FALSE && isay("still said")) {
		say("not said");
	}
	say(string(usedVariable));

	if (usedVariable == usedVariable) {
		say("always said");
	}
	if (usedVariable != usedVariable) {
		say("never said");
	}
	return;
	say("removed as unreachable");
}

int returnI() { return 1; }
float returnF() { return 1.0; }

optimizing() {
	int i, j;
	float f, g;

	say("Self assignment does nothing.");
	i = i;
	f = f;
	i = j + (i = i);
	f = g + (f = f);

	say("Divide by 1 does nothing.");
	i = j / 1;
	f = g / 1;

	say("Multiply by 1 does nothing.");
	i = j * 1;
	f = g * 1;
	i = 1 * j;
	f = 1 * g;

	say("Zero divided by X = 0");
	i = 0 / j;
	f = 0 / g;

	say("multiply by 0 is zero unless there are side effect");
	i = 0 * j;
	i = j * 0;
	i = 0 * returnI();

	f = returnF() * 0;
	f = 0 * g;
	f = g * 0;
	f = 0 * returnF();
	f = returnF() * 0;

	say("integer divide by power of 2 becomes a shift");
	i = j / 8;

	say("float divide by constant becomes a multiplication");
	f = f / 3; // multiplication is faster

	say("Negative numbers are replaced by unsigned positive numbers");
	i = -1;
}

default {
	state_entry() {
		eliding();
		optimizing();
	}
}

// integer isay(string m) {
//     llOwnerSay(m);
//     return 0;
// }
// 
// 
// integer usedVariable = 43;
// 
// eliding() {
//     llOwnerSay("This code stays");
//     isay("still said");
//     llOwnerSay((string)usedVariable);
//     llOwnerSay("always said");
//     return;
// }
// 
// 
// integer returnI() {
//     return 1;
// }
// 
// 
// float returnF() {
//     return 1.0;
// }
// 
// 
// optimizing() {
//     integer i;
//     integer j;
//     float f;
//     float g;
//     llOwnerSay("Self assignment does nothing.");
//     i = j + i;
//     f = g + f;
//     llOwnerSay("Divide by 1 does nothing.");
//     i = j;
//     f = g;
//     llOwnerSay("Multiply by 1 does nothing.");
//     i = j;
//     f = g;
//     i = j;
//     f = g;
//     llOwnerSay("Zero divided by X = 0");
//     i = 0;
//     f = 0;
//     llOwnerSay("multiply by 0 is zero unless there are side effect");
//     i = 0;
//     i = 0;
//     i = 0 * returnI();
//     f = returnF() * 0;
//     f = 0;
//     f = 0;
//     f = 0 * returnF();
//     f = returnF() * 0;
//     llOwnerSay("integer divide by power of 2 becomes a shift");
//     i = j >> 3;
//     llOwnerSay("float divide by constant becomes a multiplication");
//     f = f * 0.33333334;
//     llOwnerSay("Negative numbers are replaced by unsigned positive numbers");
//     i = 4294967295;
// }
// 
// 
// default {
//     state_entry() {
//         eliding();
//         optimizing();
//     }
// }
