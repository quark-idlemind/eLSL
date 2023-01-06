// Example of strings in ehnanced LSL

showStrings() {
	llOwnerSay("Regular string");
	llOwnerSay(`A "litteral" string, \ is not special
newlines are allowed.  There is no escape for a back-quote.`);
}

// Formatted strings are prefixed by a % and evaluates %{expr} into
// a string.
formattedStrings() {
	integer n = 1;
	integer o = 2;
	string hello = "Hello";
	llOwnerSay(%"n %{n} + o %{o} is %{n+o}");
	llOwnerSay(%`the string is "%{hello}"`);
}

// showStrings() {
//     llOwnerSay("Regular string");
//     llOwnerSay("A \"litteral\" string, \\ is not special\nnewlines are allowed.  There is no escape for a back-quote.");
// }
// 
// 
// formattedStrings() {
//     integer n = 1;
//     integer o = 2;
//     string hello = "Hello";
//     llOwnerSay("n " + (string)n + " + o " + (string)o + " is " + (string)(n + o));
//     llOwnerSay("the string is \"" + hello + "\"");
// }
