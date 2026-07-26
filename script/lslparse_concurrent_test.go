package script_test

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	script "github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// TestConcurrentParse runs the same inputs in parallel to verify that
// distinct *LSLParse instances do not share mutable state.
// Run with: go test -race -run TestConcurrentParse
func TestConcurrentParse(t *testing.T) {
	defs, err := definitions.Load(definitions.Source, definitions.Cache, time.Hour*24)
	if err != nil {
		t.Fatal(err)
	}

	inputs := []string{
		`default { state_entry() { llOwnerSay("a"); } }`,
		`default { state_entry() { llOwnerSay("b"); } }`,
		// enhanced pragma mutates the per-yyLex identifier copy;
		// this verifies that the copy is isolated from concurrent peers.
		"#pragma enhanced\ndefault { state_entry() { integer i = 1; llOwnerSay((string)i); } }",
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		for _, in := range inputs {
			wg.Add(1)
			go func(src string) {
				defer wg.Done()
				p := script.New(defs)
				var output bytes.Buffer
				r := p.Parse(&output, "test.lsl", []byte(src))
				if r.Fatal {
					t.Errorf("parse failed for %q: %v", src, r.Errors)
				}
			}(in)
		}
	}
	wg.Wait()
}

// TestConcurrentRenderGlobalInit covers RENDERING concurrently, which
// TestConcurrentParse above does not: it never calls String() on its results,
// so it could not see state that only exists while printing.
//
// A negative float constant is normally emitted as `((float)-2.5)`, one Mono
// byte cheaper than `-2.5`.  That spelling is illegal in a global initializer
// -- SL's grammar there admits only literals, names and aggregates -- so the
// printer suppresses it via the package-level emitGlobalInit, toggled per
// global as the render walks.  Toggling a package-level flag mid-render means
// two goroutines printing different scripts can leak it across, and the two
// ways it can leak are both bugs a user sees:
//
//	the flag leaks ON  -> a function body loses the cheaper cast (a wasted byte)
//	the flag leaks OFF -> `float A = ((float)-2.5);`, which SL answers with
//	                      "Syntax error" -- the script will not upload
//
// -race is what makes this reliable: it reports the unsynchronized access on
// every run (verified by removing the lock).  The value assertions below are a
// backstop -- the leak window is narrow enough that they fire only
// occasionally, so do not read a plain `go test` pass as evidence the lock is
// still there.
func TestConcurrentRenderGlobalInit(t *testing.T) {
	defs, err := definitions.Load(definitions.Source, definitions.Cache, time.Hour*24)
	if err != nil {
		t.Fatal(err)
	}

	// `llFrand` keeps the value live so the global survives to the output; a
	// folded-away constant would make the test vacuous.
	const globalSrc = `float A = -2.5;
default { state_entry() { A += llFrand(1.0); llOwnerSay((string)A); } }`
	const bodySrc = `default { state_entry() { llOwnerSay((string)(llFrand(1.0) + -2.5)); } }`

	render := func(src string) string {
		p := script.New(defs)
		var output bytes.Buffer
		r := p.Parse(&output, "test.lsl", []byte(src))
		if r.Fatal || r.Script == nil {
			t.Errorf("parse failed for %q: %v", src, r.Errors)
			return ""
		}
		return r.Script.String()
	}

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := render(globalSrc); strings.Contains(got, "(float)-2.5") {
				t.Errorf("global initializer kept the cast spelling;"+
					" SL rejects it with \"Syntax error\"\n%s", got)
			}
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := render(bodySrc); got != "" && !strings.Contains(got, "(float)-2.5") {
				t.Errorf("function body lost the cheaper cast spelling\n%s", got)
			}
		}()
	}
	wg.Wait()
}
