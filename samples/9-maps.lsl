// Maps are lists, though they are not super efficient.

inline say(string m) { llOwnerSay(m); }

example() {
	map m = [["a": 1]];
	map n;

	m["a"] = 1;
	m += [["b": 2]];
	m -= "b";
	m += n;
	if ?m["a"] {
		say("a is in map");
	}
	say(%"%{m} %{len(m)}");
}

// example() {
//     list m = ["a", 1];
//     list n;
//     m = __mapAdd(m, ["a", 1]);
//     m = __mapAdd(m, ["b", 2]);
//     m = __mapDelete(m, "b");
//     m = __mapAdd(m, n);
//     if (__mapExists(m, "a"))
//         llOwnerSay("a is in map");
//     llOwnerSay(__mapString(m) + " " + (string)(llGetListLength(m) >> 1));
// }
// 
// 
// list __mapAdd(list a, list b) {
//     integer i;
//     integer N = llGetListLength(b);
//     list keys = llList2ListStrided(a, 0, 4294967295, 2);
//     for (i = 0; i < N; i += 2) {
//         string k = llList2String(b, i);
//         integer x = llListFindList(keys, [k]) * 2 + 1;
//         if (x >= 0)
//             a = llListReplaceList(a, llList2List(b, i + 1, i + 1), x, x);
//         else
//             a += llList2List(b, i, i + 1);
//     }
//     
//     return a;
// }
// 
// 
// list __mapDelete(list a, string b) {
//     integer i = llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) * 2;
//     if (i >= 0)
//         return llDeleteSubList(a, i, i + 1);
//     return a;
// }
// 
// 
// integer __mapExists(list a, string b) {
//     return llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) >= 0;
// }
// 
// 
// string __mapString(list a) {
//     list l = a;
//     integer N = llGetListLength(l);
//     integer i;
//     list result;
//     string value;
//     integer ivalue;
//     float fvalue;
//     vector vvalue;
//     rotation qvalue;
//     for (i = 0; i < N; i += 2) {
//         string Key = llList2String(l, i);
//         value = llList2String(l, i + 1);
//         if ((qvalue = (rotation)value) != <0.0, 0.0, 0.0, 1.0>)
//             value = (string)qvalue;
//         else if ((vvalue = (vector)value) != <0.0, 0.0, 0.0>)
//             value = (string)vvalue;
//         else if ((fvalue = (float)value) != 0) {
//             ivalue = (integer)value;
//             if ((float)ivalue == fvalue)
//                 value = (string)ivalue;
//             else
//                 value = (string)fvalue;
//         } else if (value != "0" && value != "0.000000")
//             value = "\"" + value + "\"";
//         result += ["\"" + Key + "\": " + value];
//     }
//     
//     return "[" + llDumpList2String(result, ", ") + "]";
// }
