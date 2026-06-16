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
