// Constants and enumerations

inline say(string m) { llOwnerSay(m); }

$const One = 1;		// Simple constant assignment
$const One ?= 11;	// Conditional assignemnt, does not override previous
$const Two ?= 2;	// Conditional assigned with no previous

// Enhanced LSL supports compile time constant expression evaluation
$const Four = 2 * One + Two;

// Can be any type
const Hello = "Hello World";
const V0 = <0, 0, 0>;
const Q0 = <0, 0, 0, 1>;
const L = [1, 2, 3, 4];

// Consts can be in blocks
const (
	C1 = "a"
	C2 = "b"
)

// Enumeration
enum (
	First = 1
	Second
	Third
)

example() {
	say(%"One is %{One}, Two is %{Two}, Three is %{One+Two}, Four is %{Four}");
	say(%"V0 is %{V0}, Q0 is %{Q0}");
	say(%"L is %{L}");
	say(%"%{First} %{Second} %{Third}");
}

// example() {
//     llOwnerSay("One is 1, Two is 2, Three is 3, Four is 4");
//     llOwnerSay("V0 is " + (string)(<0.0, 0.0, 0.0>) + ", Q0 is " + (string)(<0.0, 0.0, 0.0, 1.0>));
//     llOwnerSay("L is " + (string)([1, 2, 3, 4]));
//     llOwnerSay("1 2 3");
// }
