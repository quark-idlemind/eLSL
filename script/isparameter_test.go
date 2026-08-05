package script

import (
	"bytes"
	"testing"
)

// TestSourceIsParameter pins the population of Source.IsParameter.
//
// Four optimizer guards are spelled as "and it is not a parameter" --
// optimize-math.go's isGlobalVar, both of optimize-varmerge's decl collectors
// and optimize-elidedead's.  The field they read was declared and never
// assigned, so all four disjuncts decided nothing and the passes ran as if no
// variable were ever a parameter (M8).  Scope.add already receives the flag --
// it feeds UniqueID.Param -- so the fix is to record it on the Source as well.
//
// This test is the whole evidence for that population: the three varmerge and
// elidedead sites cannot be reached with a parameter today (they read
// vd.Source off a *VariableDecl, and a parameter's Source hangs off a
// *Variable), so no compiled output distinguishes the field being set from it
// being absent.  What CAN be asserted, and is asserted here, is that the flag
// on the Source now agrees with the flag already in the Uid -- for parameters
// of a function, of an event handler, and for a struct parameter, and not for
// locals or globals.
func TestSourceIsParameter(t *testing.T) {
	const src = `#pragma enhanced no-optimize
$struct Point {
	X integer
	Y integer
}
integer aGlobal;
f(integer aParam, string bParam)
{
	integer aLocal = aParam;
	llOwnerSay(bParam + (string)aLocal + (string)aGlobal);
}
g($struct Point aStructParam)
{
	llOwnerSay((string)aStructParam.X);
}
default
{
	touch_start(integer anEventParam)
	{
		f(anEventParam, "x");
	}
}
`
	want := map[string]bool{
		"aParam":       true,
		"bParam":       true,
		"aStructParam": true,
		"anEventParam": true,
		"aLocal":       false,
		"aGlobal":      false,
	}

	var out bytes.Buffer
	r := New(nil).Parse(&out, "test.lsl", []byte(src))
	if r.Script == nil {
		t.Fatalf("no script: %v", r.Errors)
	}
	if len(r.Errors) != 0 {
		t.Fatalf("parse errors: %v", r.Errors)
	}

	seen := map[string]bool{}
	r.Script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		g, ok := n.(getSource)
		if !ok {
			return true
		}
		src := g.getSource()
		if src == nil {
			return true
		}
		// Every Source minted by Scope.add carries the same answer twice.
		// They are set from one argument in one place; if they ever
		// disagree, one of the two readers is wrong and it is not
		// knowable which.
		if src.Uid.Name != "" && src.IsParameter != src.Uid.Param {
			t.Errorf("%s: IsParameter=%v but Uid.Param=%v",
				src.Name, src.IsParameter, src.Uid.Param)
		}
		w, interesting := want[src.Name]
		if !interesting {
			return true
		}
		seen[src.Name] = true
		if src.IsParameter != w {
			t.Errorf("%s: IsParameter=%v, want %v", src.Name, src.IsParameter, w)
		}
		return true
	})

	for name := range want {
		if !seen[name] {
			t.Errorf("%s: no Source reached the walk", name)
		}
	}
}
