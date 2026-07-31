package script

import "testing"

// TestShrinkIdxToName pins the name sequence documented above shrinkIdxToName.
//
// The two-character half of the sequence (index 52 and up) had no coverage at
// all: a script has to hand out 53 names before the generator gets there, which
// no case file did.  test-shrink-name-supply now drives a 52-parameter function
// through the pass to prove the tip-over really happens, and this test pins the
// arithmetic itself -- including the two places it is easy to get wrong, the
// lowercase/uppercase seam at 25/26 and the second-character wrap at 103/104.
//
// Internal test (package script) because shrinkIdxToName is unexported.
func TestShrinkIdxToName(t *testing.T) {
	for _, tc := range []struct {
		idx  int
		want string
	}{
		{0, "a"},
		{1, "b"},
		{25, "z"},
		{26, "A"},
		{51, "Z"},
		{52, "aa"},  // first two-character name
		{53, "ab"},
		{77, "az"},
		{78, "aA"},
		{103, "aZ"}, // last name with 'a' as first character
		{104, "ba"},
		{2755, "ZZ"}, // 52 + 52*52 - 1, the last name the scheme can make
	} {
		if got := shrinkIdxToName(tc.idx); got != tc.want {
			t.Errorf("shrinkIdxToName(%d) = %q, want %q", tc.idx, got, tc.want)
		}
	}

	// The names must be distinct: two identifiers handed the same name is a
	// redeclaration SL refuses, and the generator has no collision check of
	// its own beyond the forbidden set.
	seen := map[string]int{}
	for i := 0; i < 2756; i++ {
		n := shrinkIdxToName(i)
		if prev, dup := seen[n]; dup {
			t.Fatalf("shrinkIdxToName(%d) = %q, already produced by index %d", i, n, prev)
		}
		seen[n] = i
	}
}
