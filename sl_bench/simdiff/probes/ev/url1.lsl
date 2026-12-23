// llRequestURL: the answer, its order, a second one, release.
key A; key B; string U; integer N;
s(string x) { llOwnerSay(x); }
default {
    state_entry() { integer n = llGetFreeURLs(); A = llRequestURL(); llMessageLinked(LINK_THIS, 0, "lm", ""); s("asked " + (string)(llGetFreeURLs() - n)); llSetTimerEvent(6.0); }
    link_message(integer x, integer y, string m, key k) { s(m); }
    http_request(key id, string method, string body) { s((string)(id == A) + (string)(id == B) + method + " " + llGetSubString(body, 0, 6)); if (++N == 1) { U = body; B = llHTTPRequest(U + "/pa/th?q=1&r=%20", [HTTP_METHOD, "POST", HTTP_CUSTOM_HEADER, "X-One", "1"], "bo dy"); return; }
        s(llGetHTTPHeader(id, "x-path-info") + "|" + llGetHTTPHeader(id, "x-query-string") + "|" + llGetHTTPHeader(id, "x-one") + "|" + llGetHTTPHeader(id, "nosuch") + "|" + llGetHTTPHeader(id, "content-type") + "|" + (string)(llGetHTTPHeader(id, "x-script-url") == U) + "|" + body);
        llHTTPResponse(id, 201, "ans"); llHTTPResponse(id, 202, "twice"); }
    http_response(key id, integer st, list meta, string body) { s("resp " + (string)(id == B) + (string)st + (string)llGetListLength(meta) + body); llReleaseURL(U); B = llHTTPRequest(U, [], ""); state two; }
    timer() { s("timer"); s("DONE"); }
}
state two { state_entry() { llSetTimerEvent(6.0); } http_response(key id, integer st, list meta, string body) { s("gone " + (string)(id == B) + (string)st); } timer() { llSetTimerEvent(0); s("DONE"); } }
