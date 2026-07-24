package lsl

import "testing"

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
