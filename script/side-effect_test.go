package script

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/quark-idlemind/elsl/script/definitions"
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

// TestSideEffectListsResolve guards the two .txt lists against a typo.
//
// ExpandPragmas used to error on a generated $noSideEffect/$hasSideEffect naming
// an identifier the definitions table does not define, which caught a misspelled
// entry -- but it also made every compile depend on the user's definitions cache
// being complete, which is not something a user can fix and which made the cmd
// tests non-hermetic.  That error is now suppressed for the generated
// declarations (see generatedSideEffectDecl), so the typo check lives here
// instead, where it belongs.
//
// A misspelled entry is not a miscompile -- the builtin just keeps the default
// side-effecting classification, costing an optimization -- but it is silent, so
// it needs a test.
//
// Skipped when no definitions cache is present, which keeps the package
// hermetic: the check is only meaningful against a real definitions file.
func TestSideEffectListsResolve(t *testing.T) {
	defs := definitions.CheckCache(definitions.Cache, 365*24*time.Hour)
	if defs == nil {
		t.Skipf("no definitions cache at %s; nothing to resolve against", definitions.Cache)
	}
	for _, list := range []string{"HasSideEffect.txt", "NoSideEffect.txt"} {
		for _, name := range readSideEffectList(t, list) {
			if _, ok := defs.Functions[name]; !ok {
				t.Errorf("%s: %q is not a function in the definitions table "+
					"(typo, or a builtin removed upstream)", list, name)
			}
		}
	}
}
