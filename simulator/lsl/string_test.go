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
