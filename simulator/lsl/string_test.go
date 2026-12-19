package lsl

import (
	"strconv"
	"strings"
	"testing"
)

// TestLLChar checks SL's llChar semantics, ground-truthed in-world (see
// ../Fix-Plan.md item 2.3).
func TestLLChar(t *testing.T) {
	cases := []struct {
		n    Integer
		want String
	}{
		{0, ""},
		{65, "A"},
		{0xD800, "�"},
		{-1, "�"},
	}
	for _, c := range cases {
		got := LLChar(c.n)
		if got != c.want {
			t.Errorf("LLChar(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

// TestInvertedRanges checks SL's start>end "exclusion" range semantics for
// llGetSubString/llDeleteSubString, ground-truthed in-world (see
// ../Fix-Plan.md item 2.11).
func TestInvertedRanges(t *testing.T) {
	if got := LLGetSubString("abcdef", 4, 1); got != "abef" {
		t.Errorf("LLGetSubString(\"abcdef\", 4, 1) = %q, want \"abef\"", got)
	}
	if got := LLDeleteSubString("abcdef", 4, 1); got != "cd" {
		t.Errorf("LLDeleteSubString(\"abcdef\", 4, 1) = %q, want \"cd\"", got)
	}
}

// TestUnescapeURLMalformed checks that llUnescapeURL stops at the first
// malformed % escape and returns the prefix decoded so far, matching SL (D20,
// in-world Round 124 / explore exp-124b).
func TestUnescapeURLMalformed(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ab%ZZcd", "ab"},  // non-hex after %
		{"ab%2", "ab"},     // truncated escape at end
		{"ab%", "ab"},      // lone %
		{"%41%ZZ%42", "A"}, // decode %41, stop at %ZZ, drop %42
		{"ok%20here", "ok here"},
		{"a+b", "a+b"}, // '+' is literal (not space)
		// A decoded NUL terminates the C string (D27, Round 149): the rest is
		// dropped, including a trailing valid escape.
		{"a%00b", "a"},
		{"%00xyz", ""},
		{"a%20%00%20b", "a "},
	}
	for _, c := range cases {
		if got := string(LLUnescapeURL(String(c.in))); got != c.want {
			t.Errorf("LLUnescapeURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestStringTrim checks SL's llStringTrim bitmask semantics, ground-truthed
// in-world (see ../Fix-Plan.md item 2.16).
func TestStringTrim(t *testing.T) {
	if got := LLStringTrim(" x ", 0); got != " x " {
		t.Errorf(`LLStringTrim(" x ", 0) = %q, want " x " (no-op)`, got)
	}
	if got := LLStringTrim(" x ", 1); got != "x " {
		t.Errorf(`LLStringTrim(" x ", 1) = %q, want "x "`, got)
	}
	if got := LLStringTrim(" x ", 2); got != " x" {
		t.Errorf(`LLStringTrim(" x ", 2) = %q, want " x"`, got)
	}
	if got := LLStringTrim(" x ", 3); got != "x" {
		t.Errorf(`LLStringTrim(" x ", 3) = %q, want "x"`, got)
	}
	// Full C isspace() ASCII set is trimmed -- including vertical tab (0x0B)
	// and form feed (0x0C) -- but no Unicode whitespace (explore Round 147).
	if got := LLStringTrim("\v\f\r\t\n X \n\t\r\f\v", 3); got != "X" {
		t.Errorf(`LLStringTrim(all-ws) = %q, want "X"`, got)
	}
	if got := LLStringTrim("\u00a0X\u00a0", 3); got != "\u00a0X\u00a0" {
		t.Errorf(`LLStringTrim(NBSP) = %q, want NBSP (U+00A0) unchanged`, got)
	}
}

// TestLLOrd checks SL's llOrd semantics, ground-truthed in-world (see
// ../Fix-Plan.md item 2.3).
func TestLLOrd(t *testing.T) {
	cases := []struct {
		s    String
		pos  Integer
		want Integer
	}{
		{"abc", -1, 99},
		{"abc", -4, 0},
		{"abc", 3, 0},
		{"", 0, 0},
	}
	for _, c := range cases {
		got := LLOrd(c.s, c.pos)
		if got != c.want {
			t.Errorf("LLOrd(%q, %d) = %d, want %d", c.s, c.pos, got, c.want)
		}
	}
}

// TestSHA1String checks llSHA1String returns the lowercase 40-hex SHA-1 of the
// UTF-8 bytes of the input.  The "Hello, Avatar!" digest is the wiki example
// value (lowercased; SL returns lowercase hex like llMD5String).
func TestSHA1String(t *testing.T) {
	cases := map[string]string{
		"":               "da39a3ee5e6b4b0d3255bfef95601890afd80709",
		"abc":            "a9993e364706816aba3e25717850c26c9cd0d89d",
		"Hello, Avatar!": "2e73318e547af1b28cc0c96f95ddc9b1ee906b8d",
	}
	for in, want := range cases {
		if got := LLSHA1String(String(in)); string(got) != want {
			t.Errorf("LLSHA1String(%q) = %q, want %q", in, got, want)
		}
	}
	// Non-ASCII is hashed as UTF-8 bytes (Go strings are already UTF-8).
	if got := LLSHA1String(String("é")); len(string(got)) != 40 {
		t.Errorf("LLSHA1String(non-ascii) length = %d, want 40", len(string(got)))
	}
}

// TestXorBase64 checks llXorBase64: cyclic-key XOR of the decoded bytes,
// re-encoded to base64, with the self-inverse property and the empty-key edge.
func TestXorBase64(t *testing.T) {
	// Known one-byte vector: 0xFF ("/w==") XOR 0x0F ("Dw==") = 0xF0 ("8A==").
	if got := LLXorBase64("/w==", "Dw=="); string(got) != "8A==" {
		t.Errorf("LLXorBase64(/w==, Dw==) = %q, want \"8A==\"", got)
	}

	// XOR is self-inverse for a fixed key, including when the key is shorter
	// than the data and must cycle.
	for _, tc := range []struct{ data, key string }{
		{"Hello, world!", "secret"},
		{"the quick brown fox", "AB"},
		{"x", "abcdefghij"}, // key longer than data
	} {
		a := string(LLStringToBase64(String(tc.data)))
		k := string(LLStringToBase64(String(tc.key)))
		once := LLXorBase64(String(a), String(k))
		twice := LLXorBase64(once, String(k))
		if got := string(LLBase64ToString(twice)); got != tc.data {
			t.Errorf("XOR round-trip for %q with key %q = %q, want original", tc.data, tc.key, got)
		}
		// XOR with the key must actually change the data (keys here are non-zero).
		if string(once) == a {
			t.Errorf("XOR with key %q left %q unchanged", tc.key, tc.data)
		}
	}

	// An empty key leaves the data unchanged (re-encoded str1), confirmed
	// in-world -- NOT empty as the wiki PHP reference implies.
	if got := LLXorBase64("/w==", ""); string(got) != "/w==" {
		t.Errorf("LLXorBase64(/w==, \"\") = %q, want \"/w==\"", got)
	}
}

// TestXorBase64StringsCorrect asserts the exact values captured from live
// Second Life (sl_bench/verify-xor-strings.lsl, 2026-06-16): identical to
// LLXorBase64 except the decoded key is truncated at its first NUL byte.
func TestXorBase64StringsCorrect(t *testing.T) {
	cases := []struct{ data, key, want string }{
		{"AQIDBAUG", "/w==", "/v38+/r5"},     // [01..06] ^ [FF]
		{"AQIDBAUG", "ECA=", "ESITJBUm"},     // ^ [10,20]
		{"AQIDBAUG", "EAAg", "ERITFBUW"},     // key [10,00,20] -> truncated to [10]
		{"AQIDBAUG", "AA==", "AQIDBAUG"},     // key [00] -> empty -> passthrough
		{"QUJDREU=", "QUIAQw==", "AAACBgQ="}, // key "AB"NUL"C" -> "AB"
		{"AQIDBAUG", "", "AQIDBAUG"},         // empty key -> passthrough
	}
	for _, tc := range cases {
		if got := string(LLXorBase64StringsCorrect(String(tc.data), String(tc.key))); got != tc.want {
			t.Errorf("LLXorBase64StringsCorrect(%q, %q) = %q, want %q", tc.data, tc.key, got, tc.want)
		}
	}
}

// TestXorBase64Strings asserts the exact values captured from live Second Life
// (sl_bench/verify-xor-{strings,old}.lsl, 2026-06-16): the deprecated function
// XORs 6-bit base64 SYMBOLS, so XORing all-zero data echoes the key's base64
// characters cycled.
func TestXorBase64Strings(t *testing.T) {
	cases := []struct{ data, key, want string }{
		{"AQIDBAUG", "/w==", "/g3z+wr2"}, // symbol-level, not byte-level
		{"AQIDBAUG", "ECA=", "ESIHDAQE"},
		{"AQIDBAUG", "EAAg", "EQIjFAUm"},     // no NUL handling at symbol level
		{"QUJDREU=", "QUI=", "AABTFME="},     // trailing '=' passes through
		{"QUJDREU=", "QUIAQw==", "AABDB0E="}, // full key symbols used
		{"AQIDBAUG", "", "AQIDBAUG"},         // empty key -> str1 unchanged
		{"AAAAAAAA", "/w==", "/w/w/w/w"},     // zero data echoes key chars cycled
		{"AAAAAAAA", "ECA=", "ECAECAEC"},
		{"AAAA", "/w==", "/w/w"},
	}
	for _, tc := range cases {
		if got := string(LLXorBase64Strings(String(tc.data), String(tc.key))); got != tc.want {
			t.Errorf("LLXorBase64Strings(%q, %q) = %q, want %q", tc.data, tc.key, got, tc.want)
		}
	}
}

// The following assert the exact values captured from live Second Life
// (sl_bench/verify-pureB-*.lsl, 2026-06-15).

func TestSHA256String(t *testing.T) {
	if got := LLSHA256String("abc"); string(got) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("LLSHA256String(abc) = %q", got)
	}
}

func TestMD5String(t *testing.T) {
	if got := LLMD5String("Hello, Avatar!", 0); string(got) != "112abd47ceaae1c05a826828650434a6" {
		t.Errorf("LLMD5String(Hello, 0) = %q", got)
	}
	if got := LLMD5String("test", 42); string(got) != "db0a3a3f0f0820a664ad7bd31e26710f" {
		t.Errorf("LLMD5String(test, 42) = %q", got)
	}
}

func TestComputeHash(t *testing.T) {
	want := map[string]string{
		"md5":      "900150983cd24fb0d6963f7d28e17f72",
		"md5_sha1": "900150983cd24fb0d6963f7d28e17f72a9993e364706816aba3e25717850c26c9cd0d89d",
		"sha1":     "a9993e364706816aba3e25717850c26c9cd0d89d",
		"sha224":   "23097d223405d8228642a477bda255b32aadbce4bda0b3f7e36c9da7",
		"sha256":   "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"sha384":   "cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7",
		"sha512":   "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
	}
	for algo, w := range want {
		if got := LLComputeHash("abc", String(algo)); string(got) != w {
			t.Errorf("LLComputeHash(abc, %s) = %q, want %q", algo, got, w)
		}
	}
	if got := LLComputeHash("abc", "bogus"); got != "" {
		t.Errorf("unknown algorithm = %q, want empty", got)
	}
}

func TestHMAC(t *testing.T) {
	if got := LLHMAC("secret key", "Hello, Avatar!", "sha1"); string(got) != "ffCDntkagRO5mIEtd2tYzM2Bg8I=" {
		t.Errorf("LLHMAC sha1 = %q", got)
	}
	if got := LLHMAC("key", "The quick brown fox", "sha256"); string(got) != "ID0eXO3S0Y+MWjvv8L2cHry5cJffyyiMRrAMkif94sA=" {
		t.Errorf("LLHMAC sha256 = %q", got)
	}
	if got := LLHMAC("k", "m", "bogus"); got != "" {
		t.Errorf("unknown algorithm = %q, want empty", got)
	}
}

func TestHash(t *testing.T) {
	want := map[string]Integer{"": 0, "a": 97, "ab": 6363201, "abc": 807794786, "A": 65, "Hello": -1421493998}
	for in, w := range want {
		if got := LLHash(String(in)); got != w {
			t.Errorf("LLHash(%q) = %d, want %d", in, got, w)
		}
	}
}

func TestIntegerBase64(t *testing.T) {
	rt := map[Integer]string{1: "AAAAAQ==", 255: "AAAA/w==", -1: "/////w==", 305419896: "EjRWeA=="}
	for n, b := range rt {
		if got := LLIntegerToBase64(n); string(got) != b {
			t.Errorf("LLIntegerToBase64(%d) = %q, want %q", n, got, b)
		}
		if got := LLBase64ToInteger(String(b)); got != n {
			t.Errorf("LLBase64ToInteger(%q) = %d, want %d", b, got, n)
		}
	}
	if got := LLBase64ToInteger("3q0AAA=="); got != -559087616 {
		t.Errorf("LLBase64ToInteger(3q0AAA==) = %d", got)
	}
	if got := LLBase64ToInteger("AAAAAAAAAAAA"); got != 0 { // > 8 chars -> 0
		t.Errorf("LLBase64ToInteger(>8 chars) = %d, want 0", got)
	}
}

// TestBase64MissingPadding locks in D9: SL decodes a base64 string whose '='
// padding is missing, taking the bits the final partial group carries (verified
// live 2026-06-20, explore/exp-d9-verify.lsl).
func TestBase64MissingPadding(t *testing.T) {
	str := map[string]string{
		"SGk":     "Hi",    // 3 symbols -> 2 bytes (was the D9 repro)
		"SGk=":    "Hi",    // padded baseline, unchanged
		"SGVsbG8": "Hello", // 4+3 symbols, full group + partial
		"SG":      "H",     // 2 symbols -> 1 byte
		"Q":       "",      // 1 symbol -> 0 bytes
		"":        "",
	}
	for in, want := range str {
		if got := string(LLBase64ToString(String(in))); got != want {
			t.Errorf("LLBase64ToString(%q) = %q, want %q", in, got, want)
		}
	}
	// shared integer path: partial group fills the high (big-endian) bytes.
	ints := map[string]Integer{
		"AAAAAQ": 1,        // 4+2 symbols -> [0,0,0,1]
		"Aw":     50331648, // 2 symbols -> 1 byte [3] -> 0x03000000
	}
	for in, want := range ints {
		if got := LLBase64ToInteger(String(in)); got != want {
			t.Errorf("LLBase64ToInteger(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestReplaceSubString(t *testing.T) {
	s := String("red foxes, red hens, red turnips")
	if got := LLReplaceSubString(s, "red", "yellow", 0); string(got) != "yellow foxes, yellow hens, yellow turnips" {
		t.Errorf("count 0: %q", got)
	}
	if got := LLReplaceSubString(s, "red", "blue", 2); string(got) != "blue foxes, blue hens, red turnips" {
		t.Errorf("count 2: %q", got)
	}
	if got := LLReplaceSubString(s, "red", "green", -1); string(got) != "red foxes, red hens, green turnips" {
		t.Errorf("count -1: %q", got)
	}
	if got := LLReplaceSubString("abc", "x", "y", 0); string(got) != "abc" {
		t.Errorf("no match: %q", got)
	}
}

func TestEscapeURL(t *testing.T) {
	cases := map[string]string{
		"Hello World!":  "Hello%20World%21",
		"a/b?c=d&e+f":   "a%2Fb%3Fc%3Dd%26e%2Bf",
		"~_-.abcXYZ123": "%7E%5F%2D%2EabcXYZ123",
		"café":          "caf%C3%A9",
		"*()'!":         "%2A%28%29%27%21",
	}
	for in, want := range cases {
		if got := LLEscapeURL(String(in)); string(got) != want {
			t.Errorf("LLEscapeURL(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestCaseFoldExclusions verifies the three code points SL leaves unchanged
// that Go's unicode tables would over-convert (D19, in-world Round 117).
func TestCaseFoldExclusions(t *testing.T) {
	// LLToLower: U+0130 (İ) and U+1E9E (ẞ) must stay unchanged.
	if got := string(LLToLower("İ")); got != "İ" {
		t.Errorf("LLToLower(İ) = %q, want %q", got, "İ")
	}
	if got := string(LLToLower("ẞ")); got != "ẞ" {
		t.Errorf("LLToLower(ẞ) = %q, want %q", got, "ẞ")
	}
	// LLToUpper: U+0131 (ı) must stay unchanged.
	if got := string(LLToUpper("ı")); got != "ı" {
		t.Errorf("LLToUpper(ı) = %q, want %q", got, "ı")
	}
	// Normal Latin-1 still converts.
	if got := string(LLToUpper("hello")); got != "HELLO" {
		t.Errorf("LLToUpper(hello) = %q, want HELLO", got)
	}
	if got := string(LLToLower("WORLD")); got != "world" {
		t.Errorf("LLToLower(WORLD) = %q, want world", got)
	}
	// ß stays ß (no SS expansion) -- Go's simple map agrees, just confirm.
	if got := string(LLToUpper("ß")); got != "ß" {
		t.Errorf("LLToUpper(ß) = %q, want ß (no SS expansion)", got)
	}
}

func TestUnescapeURL(t *testing.T) {
	cases := map[string]string{
		"Hello%20World%21": "Hello World!",
		"caf%C3%A9":        "café",
		"a%2fb":            "a/b", // lowercase hex accepted
		"a+b":              "a+b", // '+' is not decoded
		"100%":             "100", // SL stops at a malformed trailing '%' (D20, in-world)
	}
	for in, want := range cases {
		if got := LLUnescapeURL(String(in)); string(got) != want {
			t.Errorf("LLUnescapeURL(%q) = %q, want %q", in, got, want)
		}
	}
	// Round trip through escape.
	for _, s := range []string{"Hello, World!", "a/b?c=d", "café ~ test"} {
		if got := LLUnescapeURL(LLEscapeURL(String(s))); string(got) != s {
			t.Errorf("round trip %q = %q", s, got)
		}
	}
}

// In-world probed 2026-07-23: SL computes the forward-range count
// end-start+1 in int32; an overflowed count selects nothing.
func TestSubstringCountOverflow(t *testing.T) {
	if got := LLGetSubString("abc", 0, 0x7FFFFFFF); got != "" {
		t.Errorf("GetSubString(0, MAX) = %q, want \"\"", got)
	}
	if got := LLGetSubString("abc", 1, 0x7FFFFFFF); got != "bc" {
		t.Errorf("GetSubString(1, MAX) = %q, want \"bc\"", got)
	}
	if got := LLGetSubString("abc", 2, 0x7FFFFFFF); got != "c" {
		t.Errorf("GetSubString(2, MAX) = %q, want \"c\"", got)
	}
	if got := LLGetSubString("abc", 3, 0x7FFFFFFF); got != "" {
		t.Errorf("GetSubString(3, MAX) = %q, want \"\"", got)
	}
	if got := LLGetSubString("abc", 0, 0x7FFFFFFE); got != "abc" {
		t.Errorf("GetSubString(0, MAX-1) = %q, want \"abc\"", got)
	}
	if got := LLDeleteSubString("abc", 0, 0x7FFFFFFF); got != "abc" {
		t.Errorf("DeleteSubString(0, MAX) = %q, want \"abc\"", got)
	}
	if got := LLDeleteSubString("abc", 0, 0x7FFFFFFE); got != "" {
		t.Errorf("DeleteSubString(0, MAX-1) = %q, want \"\"", got)
	}
}

// In-world probed 2026-12-19: SL counts the forward range from the start AFTER
// a negative start is clamped to 0, so [0x80000000, -1] counts 3 and selects all
// of "abc"; the only overflowing range has a clamped start of 0 and an end of
// 0x7FFFFFFF.  Every row is SL's own answer for "abc".
func TestSubstringCountOverflowClampedStart(t *testing.T) {
	for _, c := range []struct {
		start, end Integer
		get, del   String
	}{
		{0, 2147483647, "", "abc"},
		{1, 2147483647, "bc", "a"},
		{2, 2147483647, "c", "ab"},
		{3, 2147483647, "", "abc"},
		{-1, 2147483647, "c", "ab"},
		{-4, 2147483647, "", "abc"},
		{-2147483648, -1, "abc", ""},
		{-2147483648, -2, "ab", "c"},
		{-2147483648, -3, "a", "bc"},
		{-2147483648, -4, "", "abc"},
		{-2147483648, 0, "a", "bc"},
		{-2147483648, 1, "ab", "c"},
		{-2147483648, 2, "abc", ""},
		{-2147483648, 2147483647, "", "abc"},
		{-2147483647, -1, "abc", ""},
		{-2147483646, -1, "abc", ""},
		{-2147483647, 0, "a", "bc"},
		{-2147483648, -2147483648, "", "abc"},
		{-4, -1, "abc", ""},
		{-5, 2, "abc", ""},
		{-2147483647, 2147483647, "", "abc"},
		{-2, 2147483646, "bc", "a"},
		{0, 2147483646, "abc", ""},
		{-2147483646, 2147483646, "abc", ""},
	} {
		if got := LLGetSubString("abc", c.start, c.end); got != c.get {
			t.Errorf("GetSubString(%d, %d) = %q, want %q", c.start, c.end, got, c.get)
		}
		if got := LLDeleteSubString("abc", c.start, c.end); got != c.del {
			t.Errorf("DeleteSubString(%d, %d) = %q, want %q", c.start, c.end, got, c.del)
		}
	}
}

// ordsOf renders a string as its code points, the way llOrd would read it.
func ordsOf(s String) string {
	var b strings.Builder
	for i, r := range []rune(string(s)) {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Itoa(int(r)))
	}
	return b.String()
}

// TestBase64ToStringSemantics states each rule llBase64ToString follows, all
// of them measured in-world 2026-08-12.  The headline is that this is NOT the
// inverse of llStringToBase64: the decode scrubs the C0 controls that XML
// cannot carry, and its scrub loop stops one character short, so whether a
// byte survives depends on where in the string it sits.
func TestBase64ToStringSemantics(t *testing.T) {
	cases := []struct{ in, want, why string }{
		{"SGVsbG8=", "72,101,108,108,111", "plain ASCII is untouched"},
		{"AQ==", "1", "a lone control byte IS the last character: kept"},
		{"QQE=", "65,1", "trailing control byte: kept"},
		{"AQID", "63,63,3", "01 02 03: only the last one survives"},
		{"QQIC", "65,63,2", "same byte, replaced at 1 and kept at 2"},
		{"QQlB", "65,9,65", "tab is whitelisted anywhere"},
		{"QQ1B", "65,63,65", "CR is not"},
		{"f0E=", "127,65", "DEL is above the scrub range"},
		{"wp9B", "159,65", "U+009F is a C1 control and is NOT scrubbed"},
		{"QQAAQQ==", "65,63,63,65", "embedded NULs become '?' and do not truncate"},
		{"QQA=", "65", "a trailing NUL escapes the scrub, then terminates"},
		{"AA==", "", "so a lone NUL yields the empty string"},
		{"7aCAQQ==", "63,63,63,65", "surrogate ED A0 80: one '?' per byte"},
		{"9Y+/v0E=", "63,63,63,63,65", "F5 8F BF BF is out of range: per byte"},
		{"wK9B", "63,65", "overlong C0 AF: a single '?'"},
		{"4ICvQQ==", "63,65", "overlong E0 80 AF: a single '?'"},
		{"4oJB", "63,65", "truncated E2 82: a single '?'"},
		{"QcI=", "65,63", "invalid UTF-8 is replaced even at the end"},
		{"8J+YgEE=", "128512,65", "astral characters survive"},
		{"QfCfmIA=", "65,128512", "including as the final character"},
	}
	for _, c := range cases {
		if got := ordsOf(LLBase64ToString(String(c.in))); got != c.want {
			t.Errorf("LLBase64ToString(%q) = [%s], want [%s] -- %s", c.in, got, c.want, c.why)
		}
	}
}

// TestBase64ToStringInWorld replays fuzz vectors captured from Second Life
// (2026-08-12: 480 random byte strings, of which these are the ones that
// exercise the scrub or the UTF-8 repair, plus a sample of clean ones).  The
// model these pin down was fitted on half the corpus and then predicted the
// other half with no mismatches.
func TestBase64ToStringInWorld(t *testing.T) {
	cases := []struct{ in, want string }{
		{"h7z/62U=", "63,63,63,63,101"},
		{"hg==", "63"},
		{"DImI", "63,63,63"},
		{"KgcZ8gs=", "42,63,63,63,11"},
		{"6qiQ84q/gA==", "43536,831424"},
		{"Og==", "58"},
		{"8aaAhOOoIg==", "417796,63,34"},
		{"odLzAw==", "63,63,63,3"},
		{"85Omm/OTnY7dug==", "866715,866126,1914"},
		{"JQ==", "37"},
		{"bMOJ", "108,201"},
		{"zKJB8ouvng==", "802,65,572382"},
		{"tQ4PCg==", "63,63,63,10"},
		{"oBstB64H", "63,63,45,63,63,7"},
		{"7YOW15I=", "53462,1490"},
		{"xqQCJw==", "420,63,39"},
		{"HdiKzKA=", "63,1546,800"},
		{"G8257YCf", "63,889,53279"},
		{"8oChl8yD3Zo=", "526423,771,1882"},
		{"KDA=", "40,48"},
		{"DqM=", "63,63"},
		{"Jofm", "38,63,63"},
		{"GA==", "24"},
		{"Bg==", "6"},
		{"Iw==", "35"},
		{"6B7XBB5y", "63,63,63,63,63,114"},
		{"xIAQdpc=", "256,63,118,63"},
		{"xScSqA==", "63,39,63,63"},
		{"87WUoA==", "1004832"},
		{"8xKIo/OOoK4=", "63,63,63,63,845870"},
		{"DuuvjQE=", "63,48077,1"},
		{"HvSOnIg=", "63,1107720"},
		{"hfA=", "63,63"},
		{"Efs=", "63,63"},
		{"FYzfrao=", "63,63,2029,63"},
		{"ynT8", "63,116,63"},
		{"WvmP", "90,63"},
		{"Yg==", "98"},
		{"cxVM", "115,63,76"},
		{"3ZwcoaCR", "1884,63,63,63,63"},
		{"9qaIgWE=", "63,63,63,63,97"},
		{"7g==", "63"},
		{"s/hE", "63,63,68"},
		{"4oij85Wkow4=", "8739,874787,14"},
		{"A6qMCA==", "63,63,63,8"},
		{"5oOAUQ==", "24768,81"},
		{"RKTa", "68,63,63"},
		{"FAQ=", "63,4"},
		{"8r6LoA==", "778976"},
		{"3wMDiJWc", "63,63,63,63,63,63"},
		{"ANYLNg==", "63,63,63,54"},
		{"8qupqeWikvGUnYM=", "703081,22674,345923"},
		{"rYtZ1M0X", "63,63,89,63,63,23"},
		{"FKKFLg==", "63,63,63,46"},
		{"hzHv4V7N", "63,49,63,63,94,63"},
		{"/gM=", "63,3"},
		{"1rU=", "1461"},
		{"Gg==", "26"},
		{"ORIY", "57,63,24"},
		{"E/EXgg==", "63,63,63,63"},
		{"aRCySPKg", "105,63,63,72,63"},
		{"jEwX", "63,76,23"},
		{"xqLwlqCx0bM=", "418,92209,1139"},
		{"KBECEA==", "40,63,63,16"},
		{"8Km5rg==", "171630"},
		{"BIR7h8CU", "63,63,123,63,63"},
		{"WgY0", "90,63,52"},
		{"8q2//Q==", "63,63"},
		{"aXHxqbOm", "105,113,433382"},
		{"ZOgS7BI=", "100,63,63,63,18"},
		{"74W/z50R", "61823,989,17"},
		{"/54IklU=", "63,63,63,63,85"},
		{"wg==", "63"},
		{"8Jyd8w==", "63,63"},
		{"NfYJpLg=", "53,63,9,63,63"},
		{"AssZ", "63,63,25"},
		{"pQ9zLg==", "63,63,115,46"},
		{"dPug9QE=", "116,63,63,1"},
		{"54ex", "29169"},
		{"0rnq17c=", "1209,63,1527"},
		{"BMA=", "63,63"},
		{"AQy4yviq", "63,63,63,63,63"},
		{"FesrpcW3", "63,63,43,63,375"},
		{"yxrnClg=", "63,63,63,10,88"},
		{"EQ==", "17"},
		{"igr8Fhih", "63,10,63,63,63,63"},
		{"8hwg/iM=", "63,63,32,63,35"},
		{"EvKTqbLnt5Q=", "63,604786,32212"},
		{"JAoPEyyk", "36,10,63,63,44,63"},
		{"77Go1Ks=", "64616,1323"},
		{"z6byo7qZzY4=", "998,671385,846"},
		{"SPKRuKLxk5aG", "72,597538,341382"},
		{"2Ex2", "63,76,118"},
		{"81urEw==", "63,91,63,19"},
		{"m9YM", "63,63,12"},
		{"Fxn0VA==", "63,63,63,84"},
		{"DgVOoIE=", "63,63,78,63,63"},
		{"qQ==", "63"},
		{"yPOKFL2x", "63,63,63,63,63"},
		{"348xx7M=", "1999,49,499"},
		{"6bio", "40488"},
		{"JxI=", "39,18"},
		{"8buhlt6fcA==", "505942,1951,112"},
		{"ipkUZw==", "63,63,63,103"},
		{"u4g9WzOq", "63,63,61,91,51,63"},
		{"Agg=", "63,8"},
		{"Aa8=", "63,63"},
		{"wrnUn/Glk4U=", "185,1311,414917"},
		{"TK/klZ8=", "76,63,17759"},
		{"3Ku3pJ8=", "1835,63,63,63"},
		{"6KUg8Li3ow==", "63,32,232931"},
		{"842DuOulsA==", "839928,47472"},
		{"ruN5Bg==", "63,63,121,6"},
		{"ChKM", "10,63,63"},
		{"p8ltFa4=", "63,63,109,63,63"},
		{"HVk=", "63,89"},
		{"W68=", "91,63"},
		{"uuc=", "63,63"},
		{"0+EJqA==", "63,63,9,63"},
		{"cmyejQ==", "114,108,63,63"},
		{"0po=", "1178"},
		{"+xLV", "63,63,63"},
		{"SciY55aY", "73,536,30104"},
		{"ExLn8g==", "63,63,63,63"},
		{"FhWsHx8R", "63,63,63,63,63,17"},
		{"FxcNLA==", "63,63,63,44"},
		{"CA+Kgnc=", "63,63,63,63,119"},
		{"826iovC1h4su", "63,110,63,63,217547,46"},
		{"wu0=", "63,63"},
		{"qg==", "63"},
		{"7Ya186CktQ==", "53685,919861"},
		{"T5+Oza7ytYa9", "79,63,63,878,741821"},
		{"ye/XrOOvlg==", "63,63,1516,15318"},
		{"jTP5FQ==", "63,51,63,21"},
		{"wXoA", "63,122"},
		{"b+aUtPSH07A=", "111,25908,63,1264"},
		{"CxMU", "63,63,20"},
		{"TLI=", "76,63"},
		{"GrK/CQ==", "63,63,63,9"},
		{"CqOK", "10,63,63"},
		{"/8Cqqw==", "63,63,63"},
		{"7CEn/w==", "63,33,39,63"},
		{"7hNu", "63,63,110"},
		{"p64dAg==", "63,63,63,2"},
		{"JuqhovCWork=", "38,43106,92345"},
		{"5Zkw", "63,48"},
		{"FhPhvqE=", "63,63,8097"},
		{"VUTniq4=", "85,68,29358"},
		{"FjKY", "63,50,63"},
		{"3J++", "1823,63"},
	}
	for _, c := range cases {
		if got := ordsOf(LLBase64ToString(String(c.in))); got != c.want {
			t.Errorf("LLBase64ToString(%q) = [%s], want [%s]", c.in, got, c.want)
		}
	}
}

// TestUnescapeURLUTF8 covers the other decoder.  llUnescapeURL shares the
// UTF-8 repair but NOT the control scrub, and it counts a bad sequence
// differently: one '?' per byte where llBase64ToString collapses a truncated
// or overlong sequence to one.  Both halves are measured (2026-08-12).
func TestUnescapeURLUTF8(t *testing.T) {
	cases := []struct{ in, want, why string }{
		{"%01A", "1,65", "no control scrub here, unlike llBase64ToString"},
		{"A%01", "65,1", "at either end"},
		{"%00A", "", "a decoded NUL still terminates (D27)"},
		{"%FFA", "63,65", "but invalid UTF-8 is still replaced"},
		{"%C3%A9A", "233,65", "well-formed UTF-8 decodes"},
	}
	for _, c := range cases {
		if got := ordsOf(LLUnescapeURL(String(c.in))); got != c.want {
			t.Errorf("LLUnescapeURL(%q) = [%s], want [%s] -- %s", c.in, got, c.want, c.why)
		}
	}
}

// TestUnescapeURLInWorld replays the llUnescapeURL fuzz vectors.
func TestUnescapeURLInWorld(t *testing.T) {
	cases := []struct{ in, want string }{
		{"%B0%92%B9", "63,63,63"},
		{"%93%BE%B2%11%62", "63,63,63,17,98"},
		{"%DE%F2", "63,63"},
		{"%E4", "63"},
		{"%89", "63"},
		{"%FF%DB%00%CF%0C%60", "63,63"},
		{"%0F%AD%F3%DE", "15,63,63,63"},
		{"%B8%0B", "63,11"},
		{"%A3%EC%66%21%3B", "63,63,102,33,59"},
		{"%48%0B%0A%0E%13", "72,11,10,14,19"},
		{"%CE%58%F0%B0%AC%87%EF%99%8D", "63,88,199431,63053"},
		{"%E9%40%03%83%04%E5", "63,64,3,63,4,63"},
		{"%A9%FE%18%9B%11%40", "63,63,24,63,17,64"},
		{"%3E%F2%AA%8F%B8%DE%24", "62,697336,63,36"},
		{"%FA%A8", "63,63"},
		{"%FD", "63"},
		{"%E2%88%A3%F3%95%A4%A3%0E", "8739,874787,14"},
		{"%26%EA%A1%A2%F0%96%A2%B9", "38,43106,92345"},
		{"%99%05", "63,5"},
		{"%45", "69"},
		{"%D7%1B%6D%C7%FF", "63,27,109,63,63"},
		{"%E1%B3%F6%00", "63,63,63"},
		{"%27%AC%28", "39,63,40"},
		{"%F1%7E%98%A9%4A", "63,126,63,63,74"},
		{"%DA%B8%48%D3%02", "1720,72,63,2"},
		{"%3A%BB%09%BF%0E%13", "58,63,9,63,14,19"},
		{"%5B%CA%9F", "91,671"},
		{"%5B%E4%82%89", "91,16521"},
		{"%BF%73", "63,115"},
		{"%84", "63"},
		{"%E2%A0%9D%CF%89", "10269,969"},
		{"%0C%8D%BB", "12,63,63"},
		{"%F0%98%A9%B4%D4%A4%D7%A1", "100980,1316,1505"},
		{"%B0%12%01%E8%AF%0B", "63,18,1,63,63,11"},
		{"%EB%8D%A3%ED%9C%83%EF%C5%A2", "45923,55043,63,354"},
		{"%CC%A2%41%F2%8B%AF%9E", "802,65,572382"},
		{"%47%B2", "71,63"},
		{"%F7%FD%88%0C%DF", "63,63,63,12,63"},
		{"%08%3A%2D%C7", "8,58,45,63"},
		{"%C3%A0", "224"},
		{"%CB%94%F1%A2%B1%9B", "724,404571"},
		{"%A0%04%16%F9", "63,4,22,63"},
		{"%EF%B1%A8%D4%AB", "64616,1323"},
		{"%E6%B6%A4%D1%73%D2%B0", "28068,63,115,1200"},
		{"%E7%80%91%EB%BE%96", "28689,49046"},
		{"%51%67%C3%91%FF%0C", "81,103,209,63,12"},
		{"%F3%77%17%07", "63,119,23,7"},
		{"%8A%19", "63,25"},
		{"%7F%92%95%5A", "127,63,63,90"},
		{"%DE", "63"},
		{"%18%F2%A0%B3%B9", "24,658681"},
		{"%A4", "63"},
		{"%F3%AB%EC%75%F6%14", "63,63,63,117,63,20"},
		{"%4F%AB", "79,63"},
		{"%C6%4C%0F%B3%97%11", "63,76,15,63,63,17"},
		{"%EF%1D%83", "63,29,63"},
		{"%ED%9D%89%B8%83%92", "55113,63,63,63"},
		{"%AE%2D%00%0F%39%F2", "63,45"},
		{"%F6%E1%F2", "63,63,63"},
		{"%68", "104"},
	}
	for _, c := range cases {
		if got := ordsOf(LLUnescapeURL(String(c.in))); got != c.want {
			t.Errorf("LLUnescapeURL(%q) = [%s], want [%s]", c.in, got, c.want)
		}
	}
}

// TestBase64ToStringCorners covers the cases the random fuzz did not reach:
// the obsolete 5- and 6-byte lead forms, and NUL next to a scrubbed control.
// All measured in-world 2026-08-12.
func TestBase64ToStringCorners(t *testing.T) {
	cases := []struct{ in, want, why string }{
		{"+IiAgIBB", "63,63,63,63,63,65", "complete 5-byte form: one '?' per byte"},
		{"/ISAgICAQQ==", "63,63,63,63,63,63,65", "complete 6-byte form likewise"},
		{"AAA=", "63", "00 00: the first is scrubbed, the last terminates"},
		{"AQA=", "63", "01 00: scrubbed, then terminated"},
		{"AQIA", "63,63", "01 02 00: both scrubbed, then terminated"},
		{"AAE=", "63,1", "00 01: scrubbed NUL, kept trailing control"},
	}
	for _, c := range cases {
		if got := ordsOf(LLBase64ToString(String(c.in))); got != c.want {
			t.Errorf("LLBase64ToString(%q) = [%s], want [%s] -- %s", c.in, got, c.want, c.why)
		}
	}
}

// TestLLCharNonCharacters pins the two code points SL rewrites to U+FFFD but
// Go does not, and the neighbours it leaves alone (in-world 2026-08-12).
func TestLLCharNonCharacters(t *testing.T) {
	cases := []struct {
		n    Integer
		want rune
	}{
		{0xFFFD, 0xFFFD}, {0xFFFE, 0xFFFD}, {0xFFFF, 0xFFFD},
		{0xFDD0, 0xFDD0}, {0xFDEF, 0xFDEF},
		{0x1FFFE, 0x1FFFE}, {0x1FFFF, 0x1FFFF}, {0x10FFFE, 0x10FFFE},
	}
	for _, c := range cases {
		if got := ordsOf(LLChar(c.n)); got != strconv.Itoa(int(c.want)) {
			t.Errorf("LLChar(%#x) = [%s], want [%d]", c.n, got, c.want)
		}
	}
}

// TestToUpperToLowerSLTables pins characters where Second Life's case tables
// differ from Go's (D69, read out of the grid 2026-12-13).
func TestToUpperToLowerSLTables(t *testing.T) {
	up := map[string]string{
		"ÿµ":          "Ÿµ", // U+00B5 stays; U+00FF goes to U+0178
		"ı":           "ı",
		"ẞ":           "ẞ",
		"ა":           "ა",          // Georgian: nothing in SL's table
		"\U00010428":  "\U00010428", // outside the BMP: never changes
		"abcXYZ019 é": "ABCXYZ019 É",
		"σς":          "ΣΣ", // final sigma does map
	}
	for in, want := range up {
		if got := LLToUpper(String(in)); string(got) != want {
			t.Errorf("LLToUpper(%q) = %q, want %q", in, got, want)
		}
	}
	low := map[string]string{
		"İ":          "İ",
		"ẞ":          "ẞ",
		"K":          "K", // Kelvin sign: unchanged
		"\U00010400": "\U00010400",
		"ABCxyz ÉŸ":  "abcxyz éÿ",
	}
	for in, want := range low {
		if got := LLToLower(String(in)); string(got) != want {
			t.Errorf("LLToLower(%q) = %q, want %q", in, got, want)
		}
	}
}
