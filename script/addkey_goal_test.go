package script_test

// The GOAL of AddLLOwnerSayPrefix, and the bar it is held to, is: take a valid
// standard LSL script and prepend the prefix to every llOwnerSay call WITHOUT
// MAKING ANY OTHER CHANGE TO THE SOURCE.  That is a much stronger claim than
// "the result compiles", and it cannot be tested by comparing against
// hand-written expected text -- a hand-written expectation only ever checks the
// shapes someone thought of.
//
// So it is MEASURED instead, on the emitted text of the same script compiled
// twice, once with the transform and once without:
//
//   1.  The untransformed token stream must be a SUBSEQUENCE of the transformed
//       one.  Nothing removed, nothing altered, nothing reordered -- the only
//       admissible difference is insertion.  This is the whole of "no other
//       change" in one property, and it is what a hand-written expectation
//       cannot state.
//   2.  Every INSERTED token must be one the prefix operation is allowed to
//       add: the prefix literal, the `+` that joins it, the parentheses the
//       printer puts round a wrapped argument, and the `(string)` cast the
//       maintainer ruled is forced BY the concatenation (llOwnerSay(k) is legal
//       standard LSL because the key converts at the call boundary, but
//       "p" + k is not a legal `+`).  Anything else is a change to the source.
//   3.  Independently of the diff, every llOwnerSay call in the transformed
//       text must open with the prefix literal and a `+`, and the number of
//       llOwnerSay calls must not have changed.  Check 1 says nothing was lost;
//       this says the prefix actually landed, on all of them.
//
// checkGoal is then run over an in-repo corpus of 300-odd real scripts rather
// than over invented ones, because the classes of difference that matter are
// the ones nobody thought to write a case for.  Both this and the hand-written
// cases in addkey_test.go pull their weight: these prove there is no OTHER
// difference, those prove the difference that remains is the right one.
//
// The prefix used here is deliberately unlikely to occur in a script, so a
// prefix literal in the transformed text is unambiguous evidence of an
// insertion and not of source that happened to say the same thing.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	script "github.com/quark-idlemind/elsl/script"
)

// goalPrefix is the prefix every measured case uses.  Nothing in a real script
// spells it, which is the point.
const goalPrefix = "{pfx} "

// goalDiff is what a run of checkGoal measured.
type goalDiff struct {
	Calls    int // llOwnerSay calls found in the untransformed text
	Prefixes int // prefix literals inserted
	Plus     int // `+` inserted
	Parens   int // `(` or `)` inserted
	Casts    int // `string` inserted, i.e. a forced (string) cast
	// Other is every inserted token that is none of the above, with the
	// tokens either side of it for context.  It must be empty.
	Other []string
	// Removed is set when the untransformed token stream is not a
	// subsequence of the transformed one, and names the first token that
	// could not be matched.  It must be empty.
	Removed string
}

// checkGoal compares the emitted text of src with the emitted text of src after
// AddLLOwnerSayPrefix and classifies every difference.  It reports through t and
// returns what it measured so a caller can aggregate over a corpus.
func checkGoal(t *testing.T, name, before, after string) goalDiff {
	t.Helper()
	bt, at := lslTokens(before), lslTokens(after)
	d := goalDiff{Calls: countCalls(bt)}

	// 1.  before must be a subsequence of after.
	ins, bad := subsequence(bt, at)
	if bad >= 0 {
		d.Removed = bt[bad]
		t.Errorf("%s: the untransformed text is not a subsequence of the transformed text: "+
			"token %d (%q) has no match, so something was removed or rewritten, not added",
			name, bad, bt[bad])
		return d
	}

	// 2.  every inserted token must be one the prefix operation may add.
	for _, i := range ins {
		switch tok := at[i]; {
		case tok == `"`+goalPrefix+`"`:
			d.Prefixes++
		case tok == "+":
			d.Plus++
		case tok == "(" || tok == ")":
			d.Parens++
		case tok == "string":
			d.Casts++
		default:
			d.Other = append(d.Other, fmt.Sprintf("%q (at %s)", tok, around(at, i)))
		}
	}
	if len(d.Other) > 0 {
		t.Errorf("%s: the transform inserted tokens the prefix does not account for: %s",
			name, strings.Join(d.Other, ", "))
	}

	// 3.  the prefix landed on every call, and no call was added or lost.
	if got := countCalls(at); got != d.Calls {
		t.Errorf("%s: llOwnerSay call count changed: %d before, %d after", name, d.Calls, got)
	}
	for i := 0; i+2 < len(at); i++ {
		if at[i] != "llOwnerSay" || at[i+1] != "(" {
			continue
		}
		if at[i+2] != `"`+goalPrefix+`"` || i+3 >= len(at) || at[i+3] != "+" {
			t.Errorf("%s: llOwnerSay call at token %d does not open with the prefix: %s",
				name, i, around(at, i))
		}
	}
	if d.Prefixes != d.Calls {
		t.Errorf("%s: inserted %d prefixes for %d llOwnerSay calls", name, d.Prefixes, d.Calls)
	}
	if d.Plus != d.Prefixes {
		t.Errorf("%s: inserted %d prefixes but %d `+`", name, d.Prefixes, d.Plus)
	}
	return d
}

// goalRun compiles src twice -- once plain, once with the prefix applied --
// and hands both emitted texts to checkGoal.  The transformed text is also put
// through VerifyOutput, because "no other change" is worthless if the result is
// not a legal program: a consumer that skips that guard ships broken code
// silently, and this is the guard it would be skipping.
func goalRun(t *testing.T, name, src string) (goalDiff, bool) {
	t.Helper()
	parse := func() (*script.LSLParse, *script.Script, bool) {
		p := script.New(nil)
		p.Pragmas = []string{"no-optimize"}
		var out bytes.Buffer
		r := p.Parse(&out, name, []byte(src))
		if r.Fatal || r.Script == nil {
			return nil, nil, false
		}
		return p, r.Script, true
	}
	_, plain, ok := parse()
	if !ok {
		return goalDiff{}, false
	}
	p, s, ok := parse()
	if !ok {
		return goalDiff{}, false
	}
	if err := s.AddLLOwnerSayPrefix(goalPrefix); err != nil {
		t.Errorf("%s: AddLLOwnerSayPrefix: %v", name, err)
		return goalDiff{}, false
	}
	before, after := plain.String(), s.String()
	if errs := p.VerifyOutput(name, []byte(after)); len(errs) > 0 {
		t.Errorf("%s: transformed text is not legal LSL: %v\n%s", name, errs, after)
		return goalDiff{}, false
	}
	return checkGoal(t, name, before, after), true
}

// TestAddLLOwnerSayPrefixGoal measures the goal on shapes chosen because each
// one is a way the transform could touch something it should not: an argument
// that must be parenthesised, an argument that forces the cast, a call in a
// position the walk reaches by a different arm, and a script with no llOwnerSay
// at all, where the admissible difference is nothing.
func TestAddLLOwnerSayPrefixGoal(t *testing.T) {
	for _, tc := range []struct {
		name  string
		src   string
		calls int
		casts int
	}{
		{"atomic argument", `default{state_entry(){llOwnerSay("a");}}`, 1, 0},
		{"argument is a concat", `integer n;default{state_entry(){llOwnerSay("n="+(string)n);}}`, 1, 0},
		{"argument is a call", `default{state_entry(){llOwnerSay(llGetScriptName());}}`, 1, 0},
		{"key forces a cast", `key k;default{state_entry(){llOwnerSay(k);}}`, 1, 1},
		{"key expression forces a cast",
			`default{state_entry(){llOwnerSay(llGetOwner());}}`, 1, 1},
		{"list is not a string either",
			`default{state_entry(){llOwnerSay(llDumpList2String([1,2],","));}}`, 1, 0},
		{"calls in a function, a loop, a branch and a second state",
			`f(){llOwnerSay("f");}
			 default{state_entry(){integer i;f();
			   for(i=0;i<2;++i){if(i){llOwnerSay("odd");}else{llOwnerSay("even");}}
			   state two;}}
			 state two{state_entry(){llOwnerSay("two");}}`, 4, 0},
		{"no llOwnerSay at all",
			`f(string m){llSay(0,m);}default{state_entry(){f("q");llWhisper(0,"q");}}`, 0, 0},
		{"a string that looks like source",
			`default{state_entry(){llOwnerSay("a\"b\\c\td");}}`, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, ok := goalRun(t, "goal.lsl", tc.src)
			if !ok {
				t.Fatalf("fixture did not compile")
			}
			if d.Calls != tc.calls {
				t.Errorf("llOwnerSay calls = %d, want %d", d.Calls, tc.calls)
			}
			if d.Casts != tc.casts {
				t.Errorf("forced (string) casts = %d, want %d", d.Casts, tc.casts)
			}
		})
	}
}

// TestAddLLOwnerSayPrefixGoalOverCorpus runs the same measurement over every
// script in sl_bench, which is 300-odd real programs written for another purpose
// entirely and using llOwnerSay heavily.  A corpus is the only instrument that
// can find a class of difference nobody thought of, which is precisely what the
// goal forbids.
//
// The floors below are what stops this degrading silently: a corpus test that
// finds no files, or files with no llOwnerSay in them, passes just as loudly as
// one that measured everything.
func TestAddLLOwnerSayPrefixGoalOverCorpus(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "sl_bench", "*.lsl"))
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		name    string
		d       goalDiff
		ok      bool
		badRead error
	}
	// Each script is an independent compile, and there are enough of them
	// that doing this serially costs more than the rest of the package put
	// together.  t.Errorf is safe from another goroutine; t.Fatal is not, so
	// nothing below reports that way.
	results := make([]result, len(paths))
	work := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				name := filepath.Base(paths[i])
				src, err := os.ReadFile(paths[i])
				if err != nil {
					results[i] = result{name: name, badRead: err}
					continue
				}
				d, ok := goalRun(t, name, string(src))
				results[i] = result{name: name, d: d, ok: ok}
			}
		}()
	}
	for i := range paths {
		work <- i
	}
	close(work)
	wg.Wait()

	var files, calls, casts int
	var skipped []string
	for _, r := range results {
		switch {
		case r.badRead != nil:
			t.Errorf("%s: %v", r.name, r.badRead)
		case !r.ok:
			skipped = append(skipped, r.name)
		default:
			files++
			calls += r.d.Calls
			casts += r.d.Casts
		}
	}
	t.Logf("%d scripts measured, %d llOwnerSay calls prefixed, %d forced casts; "+
		"%d did not compile: %s", files, calls, casts, len(skipped), strings.Join(skipped, " "))
	if files < 300 {
		t.Errorf("only %d of %d corpus scripts were measured; the corpus has gone missing "+
			"or stopped compiling, and this test is no longer measuring anything", files, len(paths))
	}
	if calls < 1000 {
		t.Errorf("only %d llOwnerSay calls prefixed across %d scripts; too few to be measuring "+
			"the transform", calls, files)
	}
	// Check 2 admits a (string) cast, because the goal admits the one the
	// concat forces.  It cannot tell a forced cast from a gratuitous one, and
	// a gratuitous one IS a change to the source.  Every llOwnerSay in this
	// corpus is already passed a string, so the correct number here is zero
	// and an implementation that casts more freely has nowhere to hide.
	if casts != 0 {
		t.Errorf("%d (string) casts inserted, want 0: every llOwnerSay in this corpus is "+
			"already passed a string, so no cast is forced and any cast is an unrequested "+
			"edit to the source", casts)
	}
}

// countCalls counts `llOwnerSay (` in a token stream.
func countCalls(toks []string) (n int) {
	for i := 0; i+1 < len(toks); i++ {
		if toks[i] == "llOwnerSay" && toks[i+1] == "(" {
			n++
		}
	}
	return n
}

// around renders a token and its neighbours, so a reported difference can be
// found in the emitted text by eye.
func around(toks []string, i int) string {
	lo, hi := i-3, i+4
	if lo < 0 {
		lo = 0
	}
	if hi > len(toks) {
		hi = len(toks)
	}
	return strings.Join(toks[lo:hi], " ")
}

// subsequence matches before against after greedily from the left.  It returns
// the indices of the tokens of after that were NOT consumed -- the insertions --
// and bad = -1.  If before is not a subsequence of after it returns the index in
// before of the first token that could not be matched, which is the strongest
// signal this file produces: it means the transform did not merely add.
//
// Greedy leftmost is exact for subsequence testing, so a negative answer here is
// a fact about the two texts and not an artefact of the matching order.
func subsequence(before, after []string) (ins []int, bad int) {
	b := 0
	for a := 0; a < len(after); a++ {
		if b < len(before) && before[b] == after[a] {
			b++
			continue
		}
		ins = append(ins, a)
	}
	if b < len(before) {
		return nil, b
	}
	return ins, -1
}

// lslTokens splits emitted LSL into tokens.  It is deliberately crude -- both
// texts it compares come from the same emitter, so any consistent split is a
// valid basis for comparison -- but it must get three things exactly right, or
// the comparison stops meaning what it says:
//
//   - a string literal is ONE token, including its quotes and escapes, so a
//     changed string is a changed token rather than a shifted alignment;
//   - a comment is a token too, so a lost comment counts as a removal;
//   - `(`, `)`, `+` and identifiers are separate tokens, because those are
//     exactly the insertions being classified.
func lslTokens(src string) (toks []string) {
	isIdent := func(c byte) bool {
		return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9'
	}
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				j = len(src) - i
			}
			toks = append(toks, strings.TrimRight(src[i:i+j], " \t\r"))
			i += j
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			j := strings.Index(src[i+2:], "*/")
			if j < 0 {
				toks = append(toks, src[i:])
				i = len(src)
				break
			}
			toks = append(toks, src[i:i+2+j+2])
			i += 2 + j + 2
		case c == '"':
			j := i + 1
			for j < len(src) && src[j] != '"' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j < len(src) {
				j++
			}
			toks = append(toks, src[i:j])
			i = j
		case isIdent(c):
			j := i
			for j < len(src) && (isIdent(src[j]) || src[j] == '.') {
				j++
			}
			toks = append(toks, src[i:j])
			i = j
		default:
			toks = append(toks, src[i:i+1])
			i++
		}
	}
	return toks
}
