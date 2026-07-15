// Command gen is a differential fuzzer for the llLinksetData regex matcher
// (llLinksetDataFindKeys / DeleteFound / CountFound). It emits N random Boost-
// style patterns into a single LSL script (patterns stored as a list, looped
// over a fixed keyset) plus a patterns.tsv sidecar mapping index -> pattern.
//
// Run the script live in Second Life and in the simulator and diff the RESULT
// lines; any mismatch is a Boost-vs-RE2 divergence. The recorded live-SL results
// are the golden corpus in ../lsd_regex_golden.tsv, replayed by
// TestLsdRegexGolden. This file lives under testdata/ so the Go toolchain
// ignores it; run it explicitly with `go run gen.go`.
//
// Usage:
//
//	go run gen.go [seed] [count]      # default seed 1, count 250
//
// writes ./fuzz-re.lsl and ./patterns.tsv to the current directory.
//
// Regenerating the golden corpus (do this only when the matcher's INTENDED
// behavior changes -- live SL is the oracle):
//
//  1. In a scratch dir, for each seed S in a spread (e.g. 2 3 4 5), run
//     `go run /path/to/gen.go S 200` and `cp patterns.tsv patterns_S.tsv`.
//  2. Run the script BOTH ways, using an ABSOLUTE path to fuzz-re.lsl:
//     `automate --timeout 5m "$PWD/fuzz-re.lsl"  | sed -E 's#^[^:]*: ##' > gS_live.txt`
//     `automate --sim      "$PWD/fuzz-re.lsl"  | sed -E 's#^[^:]*: ##' > gS_sim.txt`
//     HARNESS TRAP: a RELATIVE path makes automate print "no such file"; both
//     captures then hold the same error and a diff shows a FALSE "0 divergences".
//     Always pass an absolute path and sanity-check the live line count == count.
//  3. Investigate `diff gS_live.txt gS_sim.txt`; fix simulator/builtins.go until
//     clean (or a divergence is a documented residual -- e.g. \< / \>).
//  4. Rebuild the corpus by joining each seed's patterns with its LIVE results:
//     awk -F'\t' 'NR==FNR{p[$1]=$2;next}{l=$0;s=index(l," ");i=substr(l,1,s-1);
//     r=substr(l,s+1); if(i in p) print p[i] "\t" r}' patterns_S.tsv gS_live.txt
//     concatenate over seeds, `sort -u -t$'\t' -k1,1`, write to
//     ../lsd_regex_golden.tsv.
//
// The keyset below MUST stay identical to lsdFuzzKeyset in
// ../../lsdregex_internal_test.go, or the golden results won't line up.
package main

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
)

var rng *rand.Rand

// litRunes are characters emitted unescaped (no ", no backslash, no controls;
// regex metacharacters are added separately). The multibyte runes exercise the
// simulator's byte-oriented matching.
var litRunes = []string{
	"a", "b", "c", "A", "B", "0", "1", "_", " ", "-", "<", ">", ".", "e",
	"é", "Ω", "日",
}

var escapes = []string{`\l`, `\u`, `\e`, `\d`, `\w`, `\s`, `\<`, `\>`, `\b`, `\B`, `\A`, `\z`, `\Z`,
	`\1`, `\.`, `\-`, `\q`, `\y`, `\k`, `\m`, `\n`, `\t`, `\+`, `\*`, `\\`, `\/`, `\a`}
var posix = []string{`[[:alpha:]]`, `[[:digit:]]`, `[[:upper:]]`, `[[:lower:]]`, `[[:space:]]`, `[[:punct:]]`, `[[:alnum:]]`}
var quant = []string{"*", "+", "?", "{2}", "{1,3}", "{0,2}", "{2,}"}

// atom returns a single matchable unit (no quantifier).
func atom(depth int) string {
	switch rng.Intn(10) {
	case 0:
		return "."
	case 1:
		return escapes[rng.Intn(len(escapes))]
	case 2:
		return posix[rng.Intn(len(posix))]
	case 3:
		return charClass()
	case 4:
		if depth < 3 {
			return "(" + alt(depth+1) + ")"
		}
		return litRunes[rng.Intn(len(litRunes))]
	default:
		return litRunes[rng.Intn(len(litRunes))]
	}
}

func charClass() string {
	var b strings.Builder
	b.WriteByte('[')
	if rng.Intn(3) == 0 {
		b.WriteByte('^')
	}
	n := 1 + rng.Intn(3)
	for i := 0; i < n; i++ {
		switch rng.Intn(4) {
		case 0:
			b.WriteString("a-c")
		case 1:
			b.WriteString("0-9")
		case 2:
			b.WriteString(escapes[rng.Intn(4)]) // \l \u \e \d in-class
		default:
			b.WriteString(litRunes[rng.Intn(6)])
		}
	}
	b.WriteByte(']')
	return b.String()
}

// piece is an atom with an optional quantifier.
func piece(depth int) string {
	a := atom(depth)
	if rng.Intn(2) == 0 {
		a += quant[rng.Intn(len(quant))]
	}
	return a
}

// concat is a sequence of pieces with optional ^ / $ anchors and (?i) prefix.
func concat(depth int) string {
	var b strings.Builder
	if rng.Intn(6) == 0 {
		b.WriteString("(?i)")
	}
	if rng.Intn(4) == 0 {
		b.WriteByte('^')
	}
	n := 1 + rng.Intn(4)
	for i := 0; i < n; i++ {
		b.WriteString(piece(depth))
	}
	if rng.Intn(4) == 0 {
		b.WriteByte('$')
	}
	return b.String()
}

// alt joins concats with |.
func alt(depth int) string {
	parts := []string{concat(depth)}
	for rng.Intn(3) == 0 {
		parts = append(parts, concat(depth))
	}
	return strings.Join(parts, "|")
}

// lslEscape doubles backslashes so the runtime LSL string equals pattern.
func lslEscape(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }

func main() {
	seed := int64(1)
	n := 250
	if len(os.Args) > 1 {
		s, _ := strconv.Atoi(os.Args[1])
		seed = int64(s)
	}
	if len(os.Args) > 2 {
		n, _ = strconv.Atoi(os.Args[2])
	}
	rng = rand.New(rand.NewSource(seed))

	var pats []string
	seen := map[string]bool{}
	for len(pats) < n {
		p := alt(0)
		if p == "" || seen[p] || strings.Contains(p, `"`) {
			continue
		}
		seen[p] = true
		pats = append(pats, p)
	}

	// patterns.tsv sidecar: index<TAB>pattern.
	var tsv strings.Builder
	for i, p := range pats {
		fmt.Fprintf(&tsv, "%d\t%s\n", i, p)
	}
	if err := os.WriteFile("patterns.tsv", []byte(tsv.String()), 0644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// The LSL script: seed the keyset, store patterns in a list, loop FindKeys.
	// KEEP THIS KEYSET IN SYNC WITH lsdFuzzKeyset in the internal test.
	var b strings.Builder
	b.WriteString("list P = [\n")
	for i, p := range pats {
		b.WriteString(`    "` + lslEscape(p) + `"`)
		if i < len(pats)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("];\n\n")
	b.WriteString(`default {
    state_entry() {
        llLinksetDataReset();
        list keys = ["a","abc","ABC","a1b2","hello world","foo_bar","aaa",
            "AbC","007","x-y","<tag>",".dot","café","Ω","ω","日本","😀",
            "aXbXc","  ","UPPER","under_score","MiXeD123","e",".","\\"];
        integer i;
        for (i = 0; i < llGetListLength(keys); i++)
            llLinksetDataWrite(llList2String(keys, i), "v");
        integer n = llGetListLength(P);
        for (i = 0; i < n; i++) {
            list k = llLinksetDataFindKeys(llList2String(P, i), 0, 0);
            llOwnerSay("\nRESULT: " + (string)i + " [" + llDumpList2String(k, ",") + "]");
        }
        llOwnerSay("DONE");
    }
}
`)
	if err := os.WriteFile("fuzz-re.lsl", []byte(b.String()), 0644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("generated %d patterns (seed %d) -> ./fuzz-re.lsl + ./patterns.tsv\n", len(pats), seed)
}
