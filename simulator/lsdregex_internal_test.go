package simulator

import (
	"os"
	"sort"
	"strings"
	"testing"
)

// lsdFuzzKeyset is the fixed keyset the differential fuzzer wrote before running
// its patterns (scratchpad/fuzzre/gen.go). The golden file's expected values
// were captured against exactly these keys on live SL, so this must match the
// generator verbatim.
var lsdFuzzKeyset = []string{
	"a", "abc", "ABC", "a1b2", "hello world", "foo_bar", "aaa", "AbC",
	"007", "x-y", "<tag>", ".dot", "café", "Ω", "ω", "日本", "😀",
	"aXbXc", "  ", "UPPER", "under_score", "MiXeD123", "e", ".", "\\",
}

// lsdFindKeysResult reproduces llLinksetDataFindKeys(pattern, 0, 0) over keys:
// compile, match each key, byte-sort, and format like the probe script's
// "[k1,k2,...]" (an unparseable pattern -> "[]", as SL yields an empty list).
func lsdFindKeysResult(pattern string, keys []string) string {
	var matched []string
	if re, err := lsdCompile(pattern); err == nil {
		for _, k := range keys {
			if lsdMatch(re, k) {
				matched = append(matched, k)
			}
		}
		sort.Strings(matched)
	}
	return "[" + strings.Join(matched, ",") + "]"
}

// TestLsdRegexGolden replays the differential-fuzz corpus (testdata/
// lsd_regex_golden.tsv: "pattern<TAB>[live-SL result]", captured on Agni
// 2026-07-15) through the simulator's regex pipeline and asserts every result
// still matches live SL. This guards the many Boost-vs-RE2 rules (byte matching,
// match_not_null, leftmost-longest, escape translation, grammar rejections)
// against regressions without needing in-world access. Regenerate the corpus
// with scratchpad/fuzzre/gen.go if the pipeline's intended behavior changes.
func TestLsdRegexGolden(t *testing.T) {
	data, err := os.ReadFile("testdata/lsd_regex_golden.tsv")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	mism := 0
	for _, line := range lines {
		tab := strings.IndexByte(line, '\t')
		if tab < 0 {
			continue
		}
		pattern, want := line[:tab], line[tab+1:]
		if got := lsdFindKeysResult(pattern, lsdFuzzKeyset); got != want {
			mism++
			if mism <= 20 {
				t.Errorf("pattern %q:\n  got  %s\n  want %s", pattern, got, want)
			}
		}
	}
	if mism > 0 {
		t.Fatalf("%d of %d golden fuzz patterns diverged from live SL", mism, len(lines))
	}
}

// FuzzLsdRegex checks crash-safety of the llLinksetData regex pipeline: for any
// pattern, lsdCompile (which runs lsdBoostRejects + translateBoostRegex before
// regexp.Compile) must not panic, and a pattern that compiles must match any
// key without panicking. Semantics are validated separately by the golden
// corpus above and the differential fuzzer; this target only guards against
// panics / invalid generated RE2 on adversarial input.
func FuzzLsdRegex(f *testing.F) {
	seeds := []string{
		"", ".*", `\<a\>`, `[\e]`, `(?i)x`, `a(?i)b`, `\b{2,}`, `0*`,
		`[[:lower:]]`, `\q`, `[a-`, `\`, `x*|abc`, `[^a-c\e]{1,3}`, `[[:<:]]`,
	}
	for _, s := range seeds {
		f.Add(s, "abc")
	}
	f.Fuzz(func(t *testing.T, pattern, key string) {
		re, err := lsdCompile(pattern)
		if err != nil {
			return
		}
		_ = lsdMatch(re, key)
	})
}
