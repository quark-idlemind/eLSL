package script

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

func readSideEffectList(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	var names []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if name := strings.TrimSpace(sc.Text()); name != "" {
			names = append(names, name)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return names
}

// TestSideEffectListsDisjoint guards against a builtin appearing in both
// NoSideEffect.txt and HasSideEffect.txt.  side-effect.sh emits the
// NoSideEffect declarations first and the HasSideEffect ones second, so a name
// in both silently resolves to HasSideEffect -- masking the intended
// NoSideEffect classification (a missed optimization) or hiding a real
// HasSideEffect behind a stale NoSideEffect line.  llGetLinkKey and
// llGetObjectLinkKey were both duplicated this way.
func TestSideEffectListsDisjoint(t *testing.T) {
	has := map[string]bool{}
	for _, name := range readSideEffectList(t, "HasSideEffect.txt") {
		has[name] = true
	}
	for _, name := range readSideEffectList(t, "NoSideEffect.txt") {
		if has[name] {
			t.Errorf("%s appears in both NoSideEffect.txt and HasSideEffect.txt", name)
		}
	}
}
