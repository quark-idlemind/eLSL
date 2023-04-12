// This is a sample script written in Enhances LSL.  It is only meannt to
// demonstrate many of the features of LSL.
#pragma enhanced

// Formatted strings
//
// A Formated string is a string that starts with % and contains %{expr}:
//
//	%"N is %{n}, O is %{o}, Sum is %{n+o}"

// Literal strings
//
// A literal string uses a ` instead of a ".  There is no escape expansion.
// The next ` always closes a literal string (i.e., you cannot have a ` inside
// a literal string.  Literal strings may also be formatted as above.
//	`"Quotes" and \`

// Inline functions:

inline say(string m) { llOwnerSay(m); }
inline integer addOne(int m) { return m + 1; }

// Constants
const One = 1;		// Simple assignment
const (				// Block assignment (no semicolons)
	Two = 2
	Three = 3
)
const Four ?= 4;		// Conditional assignment
const One ?= 2;			// Will not change previous assignment of One.
const Eight = #3;		// Same a 1 << 3
const TwoFiveSix = ##3;	// same as (1 << (1 << 3))

const Hello = "Hello World";	// String contant
const List = [One, 1];

// Typecasts
const TOne = (int)"1";
const TTwo = int("2");

showConsts(){
	say(%"Consts: %{One} %{Two} %{Three} %{Four} %{Eight} %{TwoFiveSix}");
say(%`
%{Hello} [%{len(Hello)}]
%{List}  [%{len(List)}]
`);
}

// Init's are called at the start of default's state_entry.
init {
	showConsts();
}

const A = #4; // Equivalent to 1 << 4
const (
	B = 2
	C = 3 * B	// Evaluated at compile time to 6

	// One = (string)1	// Old style typecasts
	// Two = string(2)	// Modern style typecasts

	Greeting = ["Hello", "World"]
)
enum (
	First = 100
	Second		// Evaluates to 101
	Third		// Evaluates to 102
)

init unusedFuctionsAreElided {
	llOwnerSay("This init will be removed because it's function wasn't called");
}
unusedFuctionsAreElided() {
	llOwnerSay("This function will be elided");
}

int unusedVariablesAreElided;


int chat(string msg) {
	llSay(0, msg);
	return 0;
}

int v1 = 1;
int v2 = v1 + 1; // Evaluated at compile time to 2

init {
	say("I am said when the scripts start running");
}

float pi;

init Pi {
	// This will be run when the script starts
	// if the function Pi is used.
	pi = 3.14159;
}

float Pi() {
	return pi;
}

// Create the variables facePrim and backPrim and assign them
// to the link numbers associated with them.  "Face" must be found
// while "Back" is optional.
// Only one call to $getPrimNames is supported.
$getPrimNames(! "Face" facePrim, "Back" backPrim);

default {
	state_entry() {
		if (0) {
			say("This block will be elided");
		}
		if (0 && chat("this will be displayed second")
		      && chat("this will be displayed first")) {
			say("This code wil be elided");
		}
		int x = 42;
		string s = "Hi " + x;
		say("Adding an integer to a string " + s);
		// The following is commented out due to a bug:
		// say("Adding an integer to a string " + x);

		x++; // this will be converted to the more efficient ++x;
		if (x++ == 43) {
			say("That x++ was not converted");
		}

		string hello = "Hello World";
		say("Extract first 5 letters: " + hello[:4]);
		say("Extract last 5 letters: " + hello[-5:]);
		say("Extract the lo: " + hello[3:4]);

		int n = len(hello); // This is tranlsated to llStringLength(hello)
		n += len(Greeting); // This is tranlsated to n += 2
		list a = Greeting;
		n += len(a); // This is translated to llGetListLength(a)

#define H "Hello"
#define N 1

#ifdef N
		say("This message will be displayed");
#else
		say("This message will be removed");
#endif
#ifndef U
		say("This message will also be displayed");
#endif
#repeat 2
		say("This message will said twice");
#endrepeat

		// This disappears
		int neverRead;
		neverRead += 1;

		int b = 2;
		s = "abc";
		switch {
		case s == "xyz":
			say("This does not match");
		case b == 2:
			say("this will be run");
		default:
			say("We won't get here");
		}

		switch (len(s)) {
		case 0:
			say("S is zero length");
		case 1:
			say("S is length 1");
		case 2:
			say("S is length 2");
		case 3:
			say("S is length 3 and we get printed");
		}

		x = 0;
		for () {
			x++;
			if (x == 2) {
				break;
			}
		}

		x = 0;
		for (1) {
			x++;
			if (x == 2) {
				break;
			}
		}

		list a = ["one", "two", "three", 4, 5, 6];
		s = "hello";

		s[0] = "H";
		say("two is " + a[1]);
		x += a[3];
		a[1:3] = ["Two", "Three"];
		a[0] = "Three";

		map m; // = [ "One": 1, "Two": 2 ];
		m["One"] = 1;
		m["Two"] = 2;
		if (?m["Three"]) {
			say("I am not printed beause the above is false");
		}

		int d, e, f;
		d = -1;
		e -= d;
		f -= e;
		// For simple if statements ()'s are not needed.
		if f {
			say("Negative numbers become positive!");
		}
		s = `This is a "literal" string`;
		say(%"S is %{s}, f is %{f}");

		say(%"Pi is %{Pi()}");
	}
}
