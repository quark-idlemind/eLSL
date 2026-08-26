package script

import (
	"io"
	"testing"

	"github.com/quark-idlemind/elsl/script/definitions"
)

// The show-size pragma is a marker for the tooling: the compiler's whole
// obligation is to accept it -- in both its forms, like any other pragma --
// and report it in Result.Pragmas, where cmd/elslc turns it into the
// "//# show-size" line elslhelper acts on.
func TestShowSizePragmaIsAcceptedAndReported(t *testing.T) {
	defs, err := definitions.Load(definitions.Source, definitions.Cache, 1<<62)
	if err != nil {
		t.Skip(err)
	}
	parse := func(src string) Result {
		p := New(defs)
		r := p.Parse(io.Discard, "showsize.lsl", []byte(src))
		if len(r.Errors) > 0 {
			t.Fatalf("errors: %v", r.Errors)
		}
		return r
	}
	has := func(r Result, name string) bool {
		for _, pr := range r.Pragmas {
			if pr == name {
				return true
			}
		}
		return false
	}
	on := parse("#pragma show-size\ndefault { state_entry() { } }\n")
	if !has(on, "show-size") {
		t.Errorf("show-size missing from Result.Pragmas: %v", on.Pragmas)
	}
	off := parse("#pragma show-size\n#pragma -show-size\ndefault { state_entry() { } }\n")
	if has(off, "show-size") {
		t.Errorf("-show-size did not clear the pragma: %v", off.Pragmas)
	}
}
