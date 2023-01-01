//@ lib: stdlib.h

#pragma $len $switch $case $int $const

$alias strcmp = strCmp;
$alias strlen = strLen;
$alias strreplace = strReplace;
$alias listFind = _ListFind;

$inline list Fields(string a, string s) {
	return llParseStringKeepNulls(a, [s], []);
}

$inline string trimSpace(string s) {
    return llStringTrim(s, STRING_TRIM);
}

$inline string getDesc(integer prim) {
    return string(llGetLinkPrimitiveParams(prim, [PRIM_DESC]));
}

$inline setDesc(integer prim, string desc) {
    llSetLinkPrimitiveParamsFast(prim, [PRIM_DESC, desc]);
}

$inline string strReplace(string str, string old, string new) {
    return llDumpList2String(llParseStringKeepNulls(str, [old], []), new);
}

$inline randomCh() {
	return integer(llFrand(0x7fffffff) | 0x80000000);
}

integer strCmp(string a, string b) {
    if (a == b) {
        return 0;
    }
    if (a == llList2String(llListSort([a, b], 1, TRUE), 0)) {
        return -1;
    }
    return 1;
}

integer strLen(string msg) {
    string msg = llEscapeURL(msg);
    string t = (string)llParseString2List(msg,["%"],[]);
    return $len(t) * 2 - $len(msg);
}
