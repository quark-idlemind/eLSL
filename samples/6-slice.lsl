// Slices are an easy way to extract substrings or sublists

inline say(string m) { llOwnerSay(m); }

list A = [1, 2, 3, 4];
string S = "abcd";

example() {
	int a = A[1];
	string b = A[1];
	list c = A[1];
	int d = int(string(A[1]));

	c = A[1:2];	// c will be [2,3]
	b = S[1:2];	// b will be "bc"
	b += S[1:3];	// Elements 1, 2, and 3
	b += S[:1];	// Elements 0, and 1
	b += S[1:];	// Elements 1 through the end

	// Assignments

	b[1] = "abc";
	b[1:2] = "abc";
	c[1:2] = "abc";
	c[3] = "abc";
	c[3:3] = "abc";

	// Variables must be used otherwise they are elided
	say(%"%{a} %{b} %{c} %{d}");
}

// list A = [1, 2, 3, 4];
// 
// string S = "abcd";
// 
// example() {
//     integer a = llList2Integer(A, 1);
//     string b = llList2String(A, 1);
//     list c = llList2List(A, 1, 1);
//     integer d = (integer)llList2String(A, 1);
//     c = llList2List(A, 1, 2);
//     b = llGetSubString(S, 1, 2);
//     b += llGetSubString(S, 1, 3);
//     b += llGetSubString(S, 0, 1);
//     b += llGetSubString(S, 1, 4294967295);
//     b = llInsertString(llDeleteSubString(b, 1, 1), 1, "abc");
//     b = llInsertString(llDeleteSubString(b, 1, 2), 1, "abc");
//     c = llListReplaceList(c, ["abc"], 1, 2);
//     c = llListReplaceList(c, ["abc"], 3, 3);
//     c = llListReplaceList(c, ["abc"], 3, 3);
//     llOwnerSay((string)a + " " + b + " " + (string)c + " " + (string)d);
// }
