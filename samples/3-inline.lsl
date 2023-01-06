// Inline functions can have at most one return statement.

inline say(string m) { llOwnerSay(m); }
inline $int addOne(int i) { return i + 1; }

$int DEBUG = FALSE;

inline debug(string m) {
	if (DEBUG) {
		say(m);
	}
}

example() {
	int i;
	say("Hello World");
	i = addOne(i);
	say(string(i));
	debug("example");
}

// integer DEBUG = 0;
// 
// example() {
//     integer i;
//     llOwnerSay("Hello World");
//     i = (i + 1);
//     llOwnerSay((string)i);
//     if (DEBUG)
//         llOwnerSay("example");
// }
