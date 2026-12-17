//go:generate make

// Package script parses enahanced LSL.  The following fetures have beeen added:
//
// The # operation for generating bitfields (e.g., #2 is equivalent to 4 (1<<2))
//
// Constant expressions evaluation (e.g., ``(1+2)*3'' is replaced with 9)
//
// Unused functions and variables are elided
//
// Impossible to reach statements are elided
//
//	if (0) { x = 1; }  -> ;
//	if (0 && foo()) { x = 1; } -> if (0 && foo()) ;
//
// Missing operators &=. |=, ^=, <<= and >>= are added.
//
// Modern typecasts:
//
//	string s = string(123);
//
// Constant typecases evaluted at compile time.  The above statement becomes:
//
//	string s = "123";
//
// Non-string types are automatically cast to a string when adding to a string.
//
//	llOwnerSay("Vec: " + vec + ", Float: " + f);
// becomes
//	llOwnerSay("Vec: " + (string)vec + ", Float: " + (string)f);
//
// Supported constant typecast evaluations:
//	string(integer)
//	string(string)
//	string(float)
//
//	integer(integer)
//	integer(string)
//	integer(float)
//
//	float(integer)
//	float(string)
//	float(float)
//
// Global variables initialization may refer to previous global variables:
//
//	integer x = 1;
//	integer y = x + 1;  // y is assigned 2
//
// A const syntax for constant expressions
//
//	$const zero = 0;
//	$const onetwothree = [ 1, 2, 3 ];
//	$const alpha = "alphabet";
//	$const ZERO_VECTOR = <0, 0, 0>;
//
//	$const (
//		zero = 0;
//		onetwothree = [ 1, 2, 3 ];
//		alpha = "alphabet";
//		ZERO_VECTOR = <0, 0, 0>;
//	)
//
// Postfix ++ and -- statements are converted to prefix operations, e.g., x++;
// becomes ++x;.  The prefix operator requires less memory space than the
// postfix operator.  This optimization is only done when it will have no side
// effects.
//
// An enum syntax
//
//	$enum (
//		first = 1
//		two
//		three
//	)
//
// The $len function which works on both strings and lists
//
//	list a = [1, 2, 3];
//	string s = "abc"
//	integer n = $len(a);     // will evaluate to 3
//	integer y = $len(s);     // will evaluate to 3
//	integer z = $len("abc"); // will evaluate to 3
//
// A $switch statement is added (either $default or default can be used):
//
//	$switch {
//	$case expr1: statement1a; statement1b;
//	$case expr2: statement2a;
//	default: statement3a;
//	}
//
//	becomes:
//
//	if (expr1) {
//		statement1a();
//		statement1b();
//	} else if (expr2) {
//		statement2a();
//	} else {
//		statement3a();
//	}
//
//	$switch (a) {
//	$case expr1: statement1a; statement1b;
//	$case expr2: statement2a;
//	$default: statement3a;
//	}
//
//	becomes:
//
//	if (a == (expr1)) {
//		statement1a();
//		statement1b();
//	} else if (a == (expr2)) {
//		statement2a();
//	} else {
//		statement3a();
//	}
//
// There is also $ifSwitch (really a series of if statements with no
// else statements and every if gets executed)
//
// Also $returnSwitch in which each case returns from the calling function.
// Useful for handling link messages.
//
// Go inspired for loops:
//
//	for () { ... }   ->  while(1) { ... }
//	for (e) { ... }  ->  while(e) { ... }
//
// Slice operations:
//
//	list a;
//
//	integer x = a[2]; -> integer x = llList2Integer(a, 2)
//	string  s = a[2]; -> integer x = llList2String(a, 2)
//	vector  v = a[2]; -> integer x = llList2Vector(a, 2)
//	list b = a[2];    -> list b = llList2List(a, 2, 2)
//	list b = a[2:4];  -> list b = llList2List(a, 2, 4)
//	b[2] = x;         -> b = llListReplaceList(b, [x], 2, 2)
//	b[2] = a[3];      -> b = llListReplaceList(b, llList2List(a, 3, 3), 2, 2)
//	b[1:2] = a[1:4]   -> b = llListReplaceList(b, llList2List(a, 1, 4), 1, 2)
//
// Added a new type, $map.  A $map is a map of keys to values.  Keys are strings
// and a given key will only exist at most once.  Lists and maps cannot be used
// as map values.  Syntax:
//
//	map m;
//	m = ["a": 1, "b": "hello", k: v]; // k and v are varaiables
//	m -= "a"; // remove key "a"
//
//	// The following two are the same:
//	m += ["a": 1];
//	m["a"] = 1.
//
// A map entry's type is determined by how it is used.  If used where an integer
// would be used it will evaluate as an integer.  Use typecasting to force a
// particular type to be used.
//
// To determine if key k is in map m use ?m["k"].  $len(m) returns the number
// of keys in m.
//
// Note that most map operations are function calls.
//
// Maps are represented as lists in LSL.  For exmaple:
//
//	["a": 1, "b": 2] -> ["a", 1, "b", 2];
//
// Support moderning typcasting, e.g.:  string(1)
//
// Multiple variables may be declared on a single line (excluding assignments):
//
//	integer a, b, c;
//
// All comments starting with "//@" at the beginning of a line are preserved.
//
// Limited inline functionality is included.  Only simple functions should be
// inlined.  Inline functions that return a value must only be one statement, a
// return statement.  Returns are not allowed in other inlined functions.
//
//	integer verbose;
//	$inline sendMessage(integer ch, string msg) {
//		if (verbose) {
//			llOwnerSay(string(ch) + ": " + msg);
//		}
//		llSay(ch, msg);
//	}
//
// Like above but if Debug is false then the llOwnerSay code is not even
// generated:
//
//	$const Debug = FALSE;
//	$inline sendMessage(integer ch, string msg) {
//		if (Debug) {
//			llOwnerSay(string(ch) + ": " + msg);
//		}
//		llSay(ch, msg);
//	}
//
// Inline functions can contain $return which is preserved and causes the
// calling function to return.
//
// C preprocessor like statements
//	#pragma ...
//	#include "path"         includes "path" in its raw form
//	#import "path"          includes "path" after decoding it (.lsl files)
//	#path PATHNAME		use PATHNAME when reporting errors.
//	#error "ERROR"		cause and error with the provided message
//	#define NAME [VALUE]
//	#undef NAME
//	#ifdef NAME
//	#ifndef NAME
//	#else
//	#endif
//	#repeat N		repeat the code up until #endrepeat N times
//	#endrepeat
//
// Supported pragmas
//	show-elides     Add comments for each elided variable or function
//	no-elide        Do not elide variables or functions
//	show-refs       Display reference counts for variables
//	show-source     Display source:line before each global variable, function, and state.
//	show-walks      Display how many AST walks reached each function, handler,
//			state and block (the elslc --walks report) as a comment table
//	show-walks-inline Display each of those counts as a comment on its node
//	print-tree-pre  Display the abstract syntax tree before optimization
//	print-tree-post Display the abstract syntax tree after optimization
//	show-debug      Display some debug output
//	enhanced        Expands to $alias $break $case $const $default $enum
//			$init $inline $int $len $struct $switch
//	$keyword        Make keyword an identifier without the $
//			E.g., you can use switch instead of $switch
// Prepending a - to a pragma name (e.g., -enhanced) disables the pragma.

// New identifiers
//	$alias
//	$break
//	$case
//	$const
//	$default
//	$enum
//	$error
//	$ifSwitch
//	$init
//	$inline
//	$int
//	$len
//	$return
//	$returnSwitch
//	$struct
//	$switch
//	$void		Internally used when declaring builtin functions
//	$event		Internally used when declaring events
//	__PATH__	Constant string of the file name
//	__LINE__	Constant integer of the line number
//	__DATE__	Constant string of date and time file was processed.
//
// New builtin constants:
//
//	SEPARATOR "\001"
//	SEPARATOR "\001",
//	SEPARATOR1 "\001",
//	SEPARATOR2 "\002",
//	SEPARATOR3 "\003",
//	SEPARATOR4 "\004",

// Added support for $break in do, for, and while statements.  A $switch does
// not capture it -- there is no fallthrough, so a case ends by itself and a
// $break in a case leaves the loop AROUND the switch (BNF.md 5.4).
//
// Lists can have a trailing ,
//
//	list L =[1,2,];
//
// $error directive to induce errors
//
//	if (MUST_BE_ZERO) {
//		$error("MUST_BE_ZERO not 0");
//	}
//
// Pragma $keyword make keyword operate like $keyword:
//
//	#pragma $switch $case $break
//
//	while (more) {
//		switch (a) {
//		case 1:
//			if (done) {
//				break;		// leaves the while, not the switch
//			}
//		}
//	}
//
// You can use any type with boolean operations and the not operator.  Examples:
//
//	string s, t;
//
//	if (!s) -> if (s == "")
//	if (s && t) -> if ((s != "") && (t != "")
//	if (s && !t) -> if ((s != "") && (t == "")
//
// All constant integers are presented as positive numbers.  Negative numbers
// are slower and require an extra byte (apparently they actually negate the
// number in code rather than in the compiler).
//
// String literals are supported between back quotes (`).  The following
// translations are done when generating the string for LSL
//
//	NEWLINE		\n
//	TAB		\t
//	"		\"
//	\		\\
//
// Variables can be declared with :=
//
//	i := 1;
//
// becomes
//
//	integer i = 1;
//
// New builtin function _ListIndex
//
//	integer _ListIndex(list A, <any> B);
//
// converts to llListFindList with B turned into a list if not already a list.
//
// Identifier aliasing (only at the global level):
//
//	$alias ListIndex = _ListIndex;
//
// Makes the identifier ListIndex appear as _ListIndex.
//
// Added initializing functions.  Syntax:
//
//	$init name { statements; }
//
// The statements will be called once when the script starts if a function by
// the same name is called.  If name is omitted then the statements are executed
// no matter what.  There can be multiple $init blocks on the same name.
//
// If an event is declared with a % prefix and the event has no statements, it
// is elided.
//
// Added the builtin function printf that gets mapped into llOwnerSay.  The
// format string must be a string constant.  For example:
//
//	printf("string %s int %d float %f", s, i, f);
//
// maps to
//
//	llOwnerSay("string " + s + " int " + (string)i +  " float " + (string)f);
//
// though by hand you might write the following due to the automatic type
// casting to strings.:
//
//	llOwnerSay("string " + s + " int " + i +  " float " + f);
//
// Also, "a%{x}b" maps to "a" + (string)x + "b"
//
// %"data" is a formatted string.
//
//	%"hello %{str} %{i+1}"
//
// would expand to:
//
//	"hello " + str + " " + (string)(i+1)
//
// The global statement $getPrimNames is used top assign variables to the
// prim index of names prims.  The parameters to $getPrimName are one of:
//
//	"NAME" VARIABLE
//	! "NAME" VARIABLE
//
// In both cases a global integer variable named VARIABLE is declared and when
// the default script_entry() is run it will assign VARIABLE with the prim
// number of the prim named NAME.  If the prim is not found then 0 is assigned.
// If ! preceeds NAME and there is no prim named NAME then the following is run:
//
//	llOwnerSay("Required prim 'NAME' is missing);
//
// In addition, the integer variable "missingPrims" will be assigned the number
// of prims that were not found.
//
// Examples:
//
//	$getPrimNames("Face" facePrim, "Back" backPrim);
//	$getPrimNames(! "Face" facePrim, "Back" backPrim);
//
// # Structures
//
// The $struct keyword declares a compile-time struct type.  A struct is a
// fixed-width collection of primitive fields (integer, float, string, key,
// vector, rotation) laid out as a flat LSL list at runtime.  The list is
// generated by the compiler and the $struct declaration itself emits nothing.
//
// Singleton variable (one struct instance):
//
//	$struct Point {
//	    X integer
//	    Y integer
//	}
//
//	$struct Point p;                          // list p = [0, 0];
//	$struct Point p = $struct Point{X: 3, Y: 4}; // list p = [3, 4];
//
//	p.X = 10;                                 // p = llListReplaceList(p, [10], 0, 0);
//	integer n = p.Y;                          // integer n = llList2Integer(p, 1);
//
// Array variable (a sequence of struct instances):
//
//	$struct Point []points;                   // list points = [];
//	points += $struct Point{X: 1, Y: 2};     // points += [1, 2];
//	integer x = points[0].X;                 // integer x = llList2Integer(points, 0);
//	integer y = points[1].Y;                 // integer y = llList2Integer(points, 3);
//
// The element count of an array struct variable is $len(var) / Nfields,
// where Nfields is the number of fields in the declaration.
//
// Field initializers may be in any order; omitted fields receive the zero
// value for their type ("", 0, 0.0, (key)"", ZERO_VECTOR, ZERO_ROTATION).
//
// Limitations (first implementation):
//   - Field types must be primitive: integer, float, string, key, vector,
//     rotation.  list and nested $struct are not allowed.
//   - No struct-typed function parameters or return values.
//   - No direct assignment between two struct variables (copy field-by-field
//     manually if needed).
//
// The bare keyword "struct" can be enabled with "#pragma $struct" (or
// "#pragma enhanced").  Without the pragma, only the $struct spelling works.
//
// Optimizations:
package script
