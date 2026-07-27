package sigcomment

import "testing"

func TestStrip(t *testing.T) {
	for _, tt := range []struct{ name, in, want string }{
		{"none", "default { }\n", "default { }\n"},
		{"leading", "//:: a\n//:: b\ndefault { }\n", "default { }\n"},
		{"middle", "x\n//:: a\ny\n", "x\ny\n"},
		{"indented", "\t //:: a\ny\n", "y\n"},
		{"no trailing newline", "//:: a\nx", "x"},
		{"only signatures", "//:: a\n//:: b\n", ""}, // nothing but signatures leaves nothing
		{"not a signature", "// :: a\n//: a\n//::a\n", "// :: a\n//: a\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(Strip([]byte(tt.in))); got != tt.want {
				t.Errorf("Strip(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// Strip must not modify its argument -- the store hashes the stripped form but
// writes the original bytes, so any aliasing would corrupt what is stored.
func TestStripDoesNotMutate(t *testing.T) {
	in := []byte("//:: a\nkeep\n//:: b\n")
	orig := string(in)
	Strip(in)
	if string(in) != orig {
		t.Errorf("Strip mutated its argument: %q, want %q", in, orig)
	}
}
