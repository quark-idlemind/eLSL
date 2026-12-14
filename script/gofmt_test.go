package script

import (
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGofmt keeps `gofmt -l .` usable as a branch-review gate.
//
// It exists because the gate silently stopped working. On 2026-08-04 two files
// were unformatted on main at once -- one of them from the commit that added
// SkipName to Test above, where a wider field left the run of field comments
// misaligned and gofmt realigns the whole run. Neither was noticed, and while
// `gofmt -l .` prints something on a clean checkout nobody can tell whether a
// branch's output is theirs or was already there. That is the failure this
// guards: not ugly code, but a check that cannot answer the question it is run
// to answer.
//
// The whole repository is walked, not just this package, because that is the
// scope the gate is quoted at. Generated files are included deliberately --
// grammar.go and types_generated.go are both piped through gofmt by their
// generators, so a diff here means the generator or its pipeline changed, which
// is worth hearing about.
//
// LOCAL/ is skipped: it is a separate repository that merely lives inside this
// one's working tree, and its formatting is not this suite's business.  .claude/
// is skipped for the same reason: it holds agent worktrees -- other checkouts,
// often mid-edit -- under .claude/worktrees/.
func TestGofmt(t *testing.T) {
	// Tests run in the package directory; the repository root is one up.
	root := ".."

	var bad []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			switch info.Name() {
			case ".git", ".claude", "LOCAL", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		want, err := format.Source(src)
		if err != nil {
			// Not parseable is a different failure and a louder one; let the
			// build report it rather than blaming formatting for it.
			return nil
		}
		if string(want) != string(src) {
			bad = append(bad, filepath.Clean(path))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	if len(bad) > 0 {
		t.Errorf("%d file(s) are not gofmt-clean; run `gofmt -w` on them:\n\t%s",
			len(bad), strings.Join(bad, "\n\t"))
	}
}
