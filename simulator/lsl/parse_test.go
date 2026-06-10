package lsl

import "testing"

// TestParseLSLFloat checks SL's (float)"..." prefix-parse semantics,
// ground-truthed in-world (see ../Fix-Plan.md item 2.8).
func TestParseLSLFloat(t *testing.T) {
	cases := []struct {
		s    string
		want float32
	}{
		{"3.5x", 3.5},
		{"0x1A", 26.0},
		{"3.5x", 3.5},
		{"", 0},
		{"abc", 0},
		{"  -2.5", -2.5},
		{".5", 0.5},
	}
	for _, c := range cases {
		got := ParseLSLFloat(c.s)
		if got != c.want {
			t.Errorf("ParseLSLFloat(%q) = %v, want %v", c.s, got, c.want)
		}
	}
}

// TestParseLSLInt checks SL's (integer)"..." prefix-parse semantics.
func TestParseLSLInt(t *testing.T) {
	cases := []struct {
		s    string
		want int32
	}{
		{"12abc", 12},
		{"0x1A", 26},
		{"", 0},
		{"abc", 0},
		{"  -5", -5},
	}
	for _, c := range cases {
		got := ParseLSLInt(c.s)
		if got != c.want {
			t.Errorf("ParseLSLInt(%q) = %v, want %v", c.s, got, c.want)
		}
	}
}

// TestAsIntegerAsFloat_String checks lsl.AsInteger / lsl.AsFloat for the
// llList2Integer/llList2Float prefix-parse cases (Fix-Plan.md 2.8/2.10).
func TestAsIntegerAsFloat_String(t *testing.T) {
	if got := AsInteger(String("12abc")); got != 12 {
		t.Errorf("AsInteger(\"12abc\") = %v, want 12", got)
	}
	if got := AsInteger(String("0x1A")); got != 26 {
		t.Errorf("AsInteger(\"0x1A\") = %v, want 26", got)
	}
	if got := AsFloat(String("3.5x")); got != 3.5 {
		t.Errorf("AsFloat(\"3.5x\") = %v, want 3.5", got)
	}
}
