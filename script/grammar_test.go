package script_test

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"

	script "github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

var tests = map[string]bool{}
var verbose bool

func TestMain(m *testing.M) {
	var testNames string
	// The verify-output guard is opt-in for users and ON here: the suite is
	// where an emitted-code defect should be caught, and where a false
	// positive costs a red build and nothing more.  The flag exists to turn
	// the guard OFF -- for a timing run, or to isolate a failure -- which is
	// why it defaults to true.  See LOCAL/open/T21.md.
	verifyOutput := true
	flag.StringVar(&testNames, "tests", "", "only run these tests")
	flag.BoolVar(&verbose, "verbose", false, "more verbose results")
	flag.BoolVar(&verifyOutput, "verify-output", true,
		"re-check every compile's generated code (-verify-output=false to disable)")
	// verify-tree likewise: per pass, CheckYY checks every node's lexer,
	// scope and -- on a tree no pass has marked dirty -- parent pointer
	// (I17).  A stale parent is a silent miscompile waiting for the next
	// Replace, and only the per-pass check sees one that a later pass's
	// reparent repairs before the coarse points look.  It is opt-in for
	// users because it adds a walk per pass to every compile; here it adds
	// about 4% to the suite's wall time (measured 2026-12-13).
	verifyTree := true
	flag.BoolVar(&verifyTree, "verify-tree", true,
		"check the tree invariant after every pass (-verify-tree=false to disable)")
	flag.Parse()
	script.ForceVerifyOutput(verifyOutput)
	script.ForceVerifyTree(verifyTree)
	if testNames != "" {
		for _, n := range strings.Split(testNames, ",") {
			tests[n] = true
		}
	}
	os.Exit(m.Run())
}

func trim(in string) string {
	var b strings.Builder
	inSpace := false
	for _, c := range in {
		if c == ' ' || c == '\t' || c == '\n' {
			inSpace = true
		} else {
			if inSpace {
				b.WriteString(" ")
				inSpace = false
			}
			b.WriteString(string(c))
		}
	}
	return b.String()
}

const (
	KeepMe  = false
	SkipMe  = true
	Default = KeepMe
)

func readTest(path string) ([]*script.Test, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return script.DecodeTest(data)
}

// TestNoDeadTestFiles guards against a silent failure mode of DecodeTest: when
// the first non-comment line of a file is not a recognized section keyword
// (NAME:/INPUT:), DecodeTest returns no tests AND no error, so the file is
// skipped without warning.  Several files written in a legacy column-0 "#pragma
// + bare code" style decoded to zero tests and never ran.  Every file in
// test_cases/ whose name begins with "test" is meant to contain at least one
// test case; assert that it does.
func TestNoDeadTestFiles(t *testing.T) {
	fd, err := os.Open("test_cases")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fd.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if !strings.HasPrefix(name, "test") {
			continue
		}
		tests, err := readTest("test_cases/" + name)
		if err != nil {
			t.Errorf("%s: decode error: %v", name, err)
			continue
		}
		if len(tests) == 0 {
			t.Errorf("%s: decoded to 0 tests -- it is silently skipped by the "+
				"harness (its first non-comment line is probably not NAME:/INPUT:)", name)
		}
	}
}

// TestNoMisnamedTestFiles closes the blind spot in the two guards around it.
//
// TestBasic only runs files whose name begins with "test" (see the prefix check
// above), and TestNoDeadTestFiles and TestNoVacuousErrorAssertions skip on that
// same prefix -- so the guard against silently-skipped files could not see the
// most likely way a file gets silently skipped, which is being named something
// else.  A misnamed file with a perfectly good NAME:/INPUT:/RESULT: never runs,
// and the whole suite stays green: verified by dropping a `zz-misnamed-probe`
// whose RESULT could not possibly match, and watching it pass.
//
// So: any file in test_cases/ that does NOT start with "test" must not look like
// a test case.  A NAME: or INPUT: line at column 0 is the signature.
//
// This is a naming guard, not a content guard -- it deliberately says nothing
// about whether such a file is otherwise valid, because the point is that the
// harness will never read it.  Rename it to start with "test" and the other two
// guards take over.
func TestNoMisnamedTestFiles(t *testing.T) {
	fd, err := os.Open("test_cases")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fd.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	for _, name := range names {
		if strings.HasPrefix(name, "test") {
			continue
		}
		data, err := os.ReadFile("test_cases/" + name)
		if err != nil {
			continue // a directory, or unreadable; not our business
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "NAME:") || strings.HasPrefix(line, "INPUT:") {
				t.Errorf("test_cases/%s looks like a test case (%q at column 0) but "+
					"does not start with \"test\", so TestBasic never runs it and the "+
					"other two guards skip it -- rename it",
					name, strings.SplitN(line, ":", 2)[0]+":")
				break
			}
		}
	}
}

// TestNoStandardModeNameTrap guards the third way a test's NAME leaks into its
// own behaviour.
//
// runScriptTest passes the NAME to Parse as the source path, and standard() exempts
// any source whose path begins with "$" -- that is how the built-in definition
// files are allowed to use extended syntax.  So a case whose NAME starts with "$"
// is NOT in standard mode however loudly its INPUT says `#pragma standard`, and a
// standard-mode rejection test named that way passes while testing nothing.
//
// Found the hard way: "$no_fold is refused in standard mode" compiled clean.
//
// The other two leaks of this shape are an ERROR:/WARN: assertion that appears in
// its own NAME (TestNoVacuousErrorAssertions) and a file whose name does not start
// with "test" (TestNoMisnamedTestFiles).  Anything that consumes the NAME as data
// is a candidate for the next one.
func TestNoStandardModeNameTrap(t *testing.T) {
	fd, err := os.Open("test_cases")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fd.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	for _, name := range names {
		if !strings.HasPrefix(name, "test") {
			continue
		}
		tests, err := readTest("test_cases/" + name)
		if err != nil {
			continue // TestNoDeadTestFiles reports decode errors
		}
		for _, tc := range tests {
			if !strings.HasPrefix(tc.Name, "$") {
				continue
			}
			if strings.Contains(tc.Input, "#pragma standard") {
				t.Errorf("%s: %q asks for standard mode but its NAME starts with \"$\", "+
					"so standard() exempts it as an internal source and the pragma has no "+
					"effect -- rename the case", name, tc.Name)
			}
		}
	}
}

// TestNoVacuousErrorAssertions guards a second silent failure mode, this one in
// the ERROR:/WARN: assertions themselves.  runScriptTest calls Parse with the
// test's NAME as the source filename, so every diagnostic is formatted as
// "<name>:<line>:<col> <message>", and an ERROR:/WARN: line is a substring match
// over that whole string -- the name included.  An assertion whose text also
// appears in the NAME is therefore satisfied by its own title, and keeps passing
// no matter what the compiler says.
//
// That is not hypothetical: test-inline-failure-reasons asserted `loop
// condition` under the NAME "...is refused as a loop condition" and went on
// passing after the message stopped containing the phrase.
//
// Keep the asserted text disjoint from the NAME.  Quoting the real message is
// usually the fix, and is a stronger assertion anyway.
//
// The check covers the name and its trailing colon, which is the part of the
// prefix an author controls.  It cannot catch an assertion that matches only the
// ":<line>:<col>" digits, since those are not known statically -- but no
// plausible assertion text looks like that.
func TestNoVacuousErrorAssertions(t *testing.T) {
	fd, err := os.Open("test_cases")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fd.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	for _, name := range names {
		if !strings.HasPrefix(name, "test") {
			continue
		}
		tests, err := readTest("test_cases/" + name)
		if err != nil {
			continue // TestNoDeadTestFiles reports decode errors
		}
		for _, tc := range tests {
			for _, kind := range []struct {
				section string
				lines   []string
			}{{"ERROR", tc.Errors}, {"WARN", tc.Warns}} {
				for _, want := range kind.lines {
					if want == "" || !strings.Contains(tc.Name+":", want) {
						continue
					}
					t.Errorf("%s: %q\n\t%s: %q is a substring of the NAME, so the "+
						"assertion is satisfied by its own title and passes whatever "+
						"the compiler emits -- assert text disjoint from the NAME",
						name, tc.Name, kind.section, want)
				}
			}
		}
	}
}

// TestWarnAssertionsNameTheirCode requires every WARN: line to lead with the
// code of the warning it means -- `W9204: code after this call`.
//
// Prose alone is the shape that motivated numbering in the first place.  Two
// different origins say nearly the same words here: W9200 (an $inline moved a
// state change into a function) and W9204 (a call to a state-changing function
// with code after it) both talk about code after a call not running, and
// test-inline-tail-state asserts both in the same file.  A bare phrase cannot
// say which, and a subset match means the OTHER one satisfies it.
//
// ERROR: needs no equivalent rule: an error prints its code immediately before
// its message, so an assertion that wants to pin the origin just quotes both.
func TestWarnAssertionsNameTheirCode(t *testing.T) {
	fd, err := os.Open("test_cases")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fd.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	for _, name := range names {
		if !strings.HasPrefix(name, "test") {
			continue
		}
		tests, err := readTest("test_cases/" + name)
		if err != nil {
			continue // TestNoDeadTestFiles reports decode errors
		}
		for _, tc := range tests {
			for _, want := range tc.Warns {
				if warnAssertion.MatchString(want) {
					continue
				}
				t.Errorf("%s: %q\n\tWARN: %q does not name a code -- write "+
					"\"W92nn: <text>\" so the assertion pins the ORIGIN and not "+
					"just a phrase two origins can both satisfy", name, tc.Name, want)
			}
		}
	}
}

// simOwnerSay runs scr through the simulator and returns all llOwnerSay output,
// trimmed and joined.  Use it to compare behaviour before and after optimization.
func simOwnerSay(scr *script.Script) string {
	var buf bytes.Buffer
	sim := simulator.New(scr, nil, &buf)
	sim.Prim.Scripts = []*simulator.Sim{sim}
	// DrainTimed, so a timer the script sets is delivered (on the virtual
	// clock, with no waiting) as it would be in Second Life.
	sim.DrainTimed("default", simulator.DefaultRunLimit)
	return strings.TrimSpace(buf.String())
}

// safeSimOwnerSay runs simOwnerSay but converts a simulator panic into a
// returned error instead of crashing the whole test binary.  The simulator
// implements jump/break/return via panic(signal); a miscompile that emits an
// unbalanced jump (or a runtime fault) would otherwise abort every test.
func safeSimOwnerSay(scr *script.Script) (out string, panicked interface{}) {
	defer func() {
		if r := recover(); r != nil {
			panicked = r
		}
	}()
	out = simOwnerSay(scr)
	return
}

func runTest(name string) bool {
	if len(tests) == 0 {
		return true
	}
	if tests[name] {
		tests[name] = false
		return true
	}
	return false
}

func TestBasic(t *testing.T) {
	fd, err := os.Open("test_cases")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fd.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	var fmu sync.Mutex
	failed := map[string]bool{}
	var wg sync.WaitGroup
	throttle := make(chan struct{}, runtime.NumCPU())
	cnt := 1
	for _, name := range names {
		if !strings.HasPrefix(name, "test") {
			continue
		}
		if !runTest(name) {
			continue
		}

		tests, err := readTest("test_cases/" + name)
		if err != nil {
			fmu.Lock()
			failed[name] = true
			fmu.Unlock()
			t.Fatal(err)
		}
		for i, tt := range tests {
			throttle <- struct{}{}
			wg.Add(1)
			cnt++
			go func() {
				defer func() { <-throttle; wg.Done() }()
				myname := tt.Name
				if myname == "" {
					if len(tests) > 1 {
						myname = fmt.Sprintf("%s-%d", name, i+1)
					} else {
						myname = name
					}
				}
				t.Run(name+":"+myname, func(t *testing.T) {
					if runScriptTest(tt, myname, t) == false {
						fmu.Lock()
						failed[name] = true
						fmu.Unlock()
					}
				})
			}()
		}
	}
	wg.Wait()
	for n, v := range tests {
		if v {
			t.Errorf("unknown test: %s", n)
		}
	}
	if len(failed) == 0 {
		return
	}
	names = nil
	for name := range failed {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Printf("Failed tests:\n%s\n", strings.Join(names, " "))
}

func runSimTest(tt *script.Test, name string, t *testing.T) bool {
	if len(tt.Errors) > 0 {
		t.Errorf("internal error: RESULT cannot be combined with ERROR")
		return false
	}
	want := strings.TrimSpace(tt.Result)
	pass := true
	for _, pragmas := range [][]string{{"no-optimize"}, nil} {
		label := "optimized"
		if len(pragmas) > 0 {
			label = "no-optimize"
		}
		pp := script.New(nil)
		pp.Pragmas = pragmas
		var output bytes.Buffer
		r := pp.Parse(&output, name, []byte(tt.Input))
		if r.Fatal || r.Script == nil {
			for _, e := range r.Errors {
				t.Errorf("%s parse: %v", label, e)
			}
			t.Errorf("%s: parse failed", label)
			return false
		}
		// Check the diagnostics on the OPTIMIZED run only.  Under
		// #pragma no-optimize the passes that emit them (CheckStateAfterCall,
		// CheckDeprecated, the inliner's warnings, show-inlines) either do not
		// run or see a different tree, so asserting both ways would demand two
		// different expectations for one section.  The optimized run is the one
		// a WARN:/COMMENTS: is written about.
		if len(pragmas) == 0 {
			checkDiagnostics(tt, r, t)
		}
		checkShared(r, label, name, t)

		got, panicked := safeSimOwnerSay(r.Script)
		if panicked != nil {
			// A simulator panic (e.g. an unbalanced jump/break or a runtime
			// math error) must not abort the whole test binary -- report it as
			// a failure for this case and keep going.
			t.Errorf("%s: simulator panicked: %v", label, panicked)
			pass = false
			continue
		}
		if got != want {
			t.Errorf("%s:\nGot:  %q\nWant: %q", label, got, want)
			pass = false
		}
		// When OUTPUT is provided and we are on the optimized path,
		// also verify the optimizer produced the expected LSL code.
		if tt.Output != "" && len(pragmas) == 0 {
			gotCode := strings.TrimSpace(trim(r.Script.String()))
			wantCode := strings.TrimSpace(trim(tt.Output))
			if gotCode != wantCode {
				t.Errorf("optimized code:\nGot:  %s\nWant: %s", gotCode, wantCode)
				pass = false
			}
		}
		if len(pragmas) == 0 && !tt.NoParse {
			if !runEmittedLeg(r, want, name, t) {
				pass = false
			}
		}
	}
	return pass
}

// runEmittedLeg is the third leg of a RESULT test: it runs the simulator over
// what elslc EMITS, rather than over the tree elslc emitted from.
//
// The other two legs both hand `r.Script` -- an AST -- straight to the
// simulator, so a defect that lives only in the PRINTER is invisible to them by
// construction.  Only the emitted text is uploaded to Second Life, so if the
// tree means one thing and the text elslc prints for it means another, the text
// is the one that is wrong and nothing here noticed.  The re-association class
// precedence.go exists to prevent is exactly that shape, and until this leg the
// only tests that could see it were the hand-built unit tests in
// precedence_test.go -- no case in test_cases/ could, whatever it asserted.
//
// This is NOT the same check as the emitted-code guard inside the compiler
// (LSLParse.verify, forced on for the suite by TestMain).  That one asks whether
// the emitted text still PARSES and passes the semantic checks; this one asks
// whether it still MEANS the same thing.  A re-association parses perfectly.
//
// The re-parse is deliberately run under `no-optimize`: the question is what the
// emitted text means, and optimizing it again would answer a different one
// (whether a second optimizer pass over already-optimized code is sound).  The
// emitted text is plain LSL, so the enhanced-syntax lowering has nothing to do
// on it either way.
//
// Skipped for NOPARSE:, whose OUTPUT is documented not to re-parse at all.  No
// case currently combines NOPARSE: with RESULT:, so the guard is inert today and
// kept because the one case that would need it -- $event -- is the same case
// NOPARSE: was invented for.  There is no skip list beyond it: all 988 RESULT
// cases run this leg.
func runEmittedLeg(r script.Result, want, name string, t *testing.T) bool {
	emitted := r.Script.String()
	var output bytes.Buffer
	pp := script.New(nil)
	pp.Pragmas = []string{"no-optimize"}
	// The path is PREFIXED, not suffixed: standard() exempts a source whose
	// path starts with "$" as an internal definition file, and plenty of cases
	// are named for the $-directive they exercise.  It makes no difference
	// while this parse does not ask for standard mode, and it is the shape
	// TestNoStandardModeNameTrap exists to stop someone rediscovering.
	er := pp.Parse(&output, "emitted-"+name, []byte(emitted))
	if er.Fatal || er.Script == nil || len(er.Errors) > 0 {
		for _, e := range er.Errors {
			t.Errorf("emitted: parse: %v", e)
		}
		t.Errorf("emitted: elslc's own output does not re-parse:\n%s", emitted)
		return false
	}
	got, panicked := safeSimOwnerSay(er.Script)
	if panicked != nil {
		t.Errorf("emitted: simulator panicked: %v\nEmitted:\n%s", panicked, emitted)
		return false
	}
	if got != want {
		t.Errorf("emitted:\nGot:  %q\nWant: %q\nEmitted:\n%s", got, want, emitted)
		return false
	}
	return true
}

// warnAssertion splits a WARN: line into the code it pins and the text it
// expects.  A warning prints as "W9204: file:line: message", so the code and the
// message are NOT adjacent and a plain substring cannot name both -- hence the
// split form.  An ERROR: assertion needs no such thing: an error prints as
// "file:line:col E1234: message", so quoting "E1234: message" already pins it.
var warnAssertion = regexp.MustCompile(`^(W\d{4}): (.*)$`)

// checkDiagnostics compares the WARN: and COMMENTS: sections against what the
// compile actually produced.  Both are substring matches per line, like ERROR:.
//
// A WARN: line may LEAD with a diagnostic code -- `W9204: still runs` -- and
// then asserts two things: that a warning came from THAT ORIGIN, and that its
// text contains the rest.  That is the whole reason warnings were numbered
// (T9): byte-identical prose gave an assertion no way to say which site it
// meant, and W9200 and W9204 both say "code after the call ... will not run".
// TestWarnAssertionsNameTheirCode requires the form of every WARN: line.
//
// Called from BOTH paths.  It used to live only in runScriptTest, after the
// early return for RESULT: -- so a test with RESULT: had its WARN:/COMMENTS:
// silently skipped, sitting in the file looking like an assertion while
// asserting nothing.  That is exactly the state COMMENTS: was added to end
// (I11).
func checkDiagnostics(tt *script.Test, r script.Result, t *testing.T) {
	t.Helper()
	for _, want := range tt.Warns {
		code, text := "", want
		if m := warnAssertion.FindStringSubmatch(want); m != nil {
			code, text = m[1]+": ", m[2]
		}
		found := false
		for _, got := range r.Warnings {
			if strings.HasPrefix(got, code) && strings.Contains(got, text) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing warning %q; got %q", want, r.Warnings)
		}
	}
	for _, want := range tt.Comments {
		found := false
		for _, got := range r.Comments {
			if strings.Contains(got, want) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing comment %q; got %q", want, r.Comments)
		}
	}
}

// checkShared fails the case if any AST node in the compiled tree is reachable
// through two slots.  A Node carries a single .parent, so a node in two slots
// is a latent miscompile: whichever pass rewrites or reparents it through one
// use silently changes the other ("One node, one parent" in
// Documentation/OptimizerSafety.md), and that class has produced real bugs here
// -- the string slice replace emitted an index temp in one slot and the
// original expression in the other, a name SL rejects.
//
// It runs over every case in test_cases, on BOTH legs of a RESULT test, because
// a lowering that shares a node may only run under one of them.  There is no
// skip list: the one deliberate sharing (a one-index slice's `Start == Stop`)
// is exempted inside SharedNodes itself, so every report reaching here is a
// defect.  A tree whose parse failed is not walked -- Parse can return a
// partial tree, and a shared node in one is a diagnosis of the error, not a
// bug.
func checkShared(r script.Result, label, name string, t *testing.T) {
	t.Helper()
	if r.Script == nil || len(r.Errors) > 0 {
		return
	}
	if shared := r.Script.SharedNodes(); len(shared) > 0 {
		t.Errorf("%s: %s: nodes reachable through two AST slots:\n  %s",
			name, label, strings.Join(shared, "\n  "))
	}
}

func runScriptTest(tt *script.Test, name string, t *testing.T) bool {
	if tt.Skip {
		return true
	}
	if tt.Result != "" {
		return runSimTest(tt, name, t)
	}
	var output bytes.Buffer
	r := script.New(nil).Parse(&output, name, []byte(tt.Input))
	for _, err := range r.Errors {
		t.Logf("Error: %v", err)
	}
	checkDiagnostics(tt, r, t)
	checkShared(r, "optimized", name, t)

	switch {
	case len(tt.Errors) > 0 && len(tt.Output) > 0:
		t.Errorf("internal error, have both ERROR and OUTPUT")
		return true
	case len(tt.Errors) == 0 && len(r.Errors) == 0:
		got := r.Script.String()
		sgot := strings.TrimSpace(trim(got))
		swant := strings.TrimSpace(trim(tt.Output))
		if sgot != swant {
			t.Errorf("\nGot:  %s\nWant: %s", sgot, swant)
			if verbose {
				t.Errorf("Formatted Got:\n%s\n", r.Script)
				t.Errorf("Formatted Want:\n%s\n", tt.Output)
			}
		}
		if tt.NoParse {
			// The test of $event produces results that will
			// not parse, but is correct anyhow.  That should
			// be the only test that defines NOPARSE.
			return sgot == swant
		}
		var output bytes.Buffer
		if r := script.New(nil).Parse(&output, name+".out", []byte(got)); len(r.Errors) != 0 {
			t.Errorf("Result does not parse\n%s", got)
			for _, e := range r.Errors {
				t.Error(e)
			}
			return false
		}
		if sgot == swant {
			return true
		}
		wp := script.New(nil)
		wp.Pragmas = r.Pragmas
		want := wp.Parse(&output, name+".out", []byte(tt.Output))
		if len(want.Errors) != 0 {
			t.Errorf("Want does not parse\n%s", tt.Output)
			for _, e := range r.Errors {
				t.Error(e)
			}
			return false
		}
		diffs := want.Script.Compare(r.Script)
		if len(diffs) == 0 {
			if sgot != swant {
				return false
			}
			return true
		}
		if verbose {
			t.Errorf("GOT: %v\n", r.Script)
			t.Errorf("GOT: %v\n", sgot)
			r.Script.PrintTree(os.Stdout, "GOT", 0)
			fmt.Println()
			want.Script.PrintTree(os.Stdout, "WANT", 0)
			t.Errorf("WANT: %v\n", want.Script)
			t.Errorf("WANT: %v\n", swant)
			fmt.Println()
		}
		for _, line := range diffs {
			t.Error(line)
		}
		return false
	case len(tt.Errors) == 0:
		if r.Fatal {
			t.Error("Fatal errors")
		} else {
			t.Error("errors not marked as fatal")
		}
		return false
	case len(r.Errors) == 0:
		for _, err := range tt.Errors {
			t.Errorf("Did not get error %q", err)
		}
		return false
	case len(tt.Errors) > 0 && len(r.Errors) == 0:
		if r.Fatal {
			t.Error("Fatal errors")
		} else {
			t.Error("errors not marked as fatal")
		}
		return false
	default:
		var b strings.Builder
		for _, err := range r.Errors {
			fmt.Fprintf(&b, "%v\n", err)
		}
		errors := b.String()
		ret := true
		for _, err := range tt.Errors {
			if !strings.Contains(errors, err) {
				ret = false
				t.Errorf("Did not get error %q", err)
			}
		}
		return ret
	}
}
