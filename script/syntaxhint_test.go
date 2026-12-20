package script

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every syntax error the samples can be broken into -- one punctuation
// character deleted, or doubled -- must replay to the parser's own failure:
// a replay that disagrees means the tables are being read wrongly, and the
// message falls back to goyacc's without saying so.
func TestSyntaxHintReplayAgrees(t *testing.T) {
	files, _ := filepath.Glob("../samples/*.lsl")
	if len(files) == 0 {
		t.Skip("no samples")
	}
	before := syntaxHintFaults.Load()
	errors := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		// Every thirteenth candidate keeps the test to a few seconds; the
		// offsets still land on every kind of punctuation in every sample.
		k := 0
		for i := 0; i < len(src); i++ {
			if !strings.ContainsRune(";(){}[],<>=", rune(src[i])) {
				continue
			}
			if k++; k%13 != 0 {
				continue
			}
			for _, m := range []string{src[:i] + src[i+1:], src[:i+1] + src[i:]} {
				_, errs, p := g3Compile(t, filepath.Base(f), m, nil)
				if p != nil {
					t.Fatalf("%s: mutation at %d panicked: %v", f, i, p)
				}
				for _, e := range errs {
					if strings.Contains(e, "syntax error") {
						errors++
					}
				}
			}
		}
	}
	if n := syntaxHintFaults.Load() - before; n != 0 {
		t.Errorf("%d of %d syntax errors did not replay", n, errors)
	}
	t.Logf("%d syntax errors replayed", errors)
}

// The token groups are found by feeding the parser a probe; a grammar change
// that breaks a probe leaves its group empty, and every message that would
// have named the group lists tokens instead (or, past four, nothing).
func TestSyntaxHintGroupsProbe(t *testing.T) {
	for _, g := range tokenGroups() {
		if len(g.codes) == 0 {
			t.Errorf("the probe for %q no longer parses", g.name)
		}
	}
}
