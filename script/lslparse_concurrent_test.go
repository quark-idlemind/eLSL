package script_test

import (
	"bytes"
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
