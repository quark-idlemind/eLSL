// Enhanced LSL can be tuned by using #pragma
//
//	#pragma word [...]
//
// Supported pragmas
//
//	show-elides     Add comments for each elided variable or function
//	no-elide        Do not elide variables or functions
//	show-refs       Display reference counts for variables
//	show-source     Display source:line before each global variable, function, and state.
//	print-tree-pre  Display the abstract syntax tree before optimization
//	print-tree-post Display the abstract syntax tree after optimization
//	show-debug      Display some debug output
//	enhanced        Expands to $alias $break $case $const $default $enum
//					$init $inline $int $len $switch
//					Enabled by default.
//	$keyword        Make keyword an identifier without the $
//					E.g., you can use switch instead of $switch
// Prepending a - to a pragma name (e.g., -enhanced) disables the pragma.


// New identifiers start with a $ or _:
//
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
//	$return
//	$returnSwitch
//	$switch
//	$void		Internally used when declaring builtin functions
//	$event		Internally used when declaring events
//
// New builtin constants
//	__PATH__	Constant string of the file name
//	__LINE__	Constant integer of the line number
//	__DATE__	Constant string of date and time file was processed.
//
// New builtin functions
//	_ListIndex	Usage: integer _ListIndex(list A, <any> B);
//	$len		Length of a string or list.

// New _ListIndexFunction:
//
// integer _ListIndex(list A, <any> B)/	
//
// Shorthand for llListFindList(A, [B]);
//
// New $len function
//
// Returns the length of a string or list.
//
// An alias can be used at the global level
$alias index = _ListIndex;

examples() {
	list a;
	string s;
	$int i = _ListIndex(a, 1);
	i += index(a, "two");
	i += index(a, [1,2]);
	i += len(a);
	i += len(s);
	// The next two are evaluated at compile time
	i += len("Hello");
	i += len(["Hello", "World"]);
	llOwnerSay(string(i));
}

// examples() {
//     list a;
//     string s;
//     integer i = llListFindList(a, [1]);
//     i += llListFindList(a, ["two"]);
//     i += llListFindList(a, [1, 2]);
//     i += llGetListLength(a);
//     i += llStringLength(s);
//     i += 5;
//     i += 2;
//     llOwnerSay((string)i);
// }
