package script

import (
	"bytes"
	"strings"
	"testing"
)

// UnusedParams used to decide what to delete from Source.Read/Source.Write --
// counters that CheckVars/CountVars maintain, from inside Optimize, several
// passes upstream.  Nothing in the pass could tell "nobody reads this
// parameter" from "nobody has counted yet", and the two readings have opposite
// meanings: at their zero value the counters say every parameter in the file is
// dead.  The pass then deleted each one and rewrote the call sites to match, so
// the output re-parsed cleanly and the emitted-code guard saw nothing wrong.
// With CheckVars gated off across the corpus that "saved" 348,877 bytes by
// silently breaking 519 scripts (C58).
//
// These tests reach that state through the shipping compiler rather than
// through a build-time gate: `#pragma no-optimize` runs Translate and skips
// Optimize, and CheckVars is only ever called from Optimize, so a --noopt tree
// is a fully resolved tree on which nothing has counted.  Calling the pass on
// one is the repro.  Each test asserts that precondition before it asserts
// anything else, so it cannot quietly turn into a test of the counted path.
//
// The pass now derives its own liveness over the body it is about to edit, so
// the answer does not depend on which passes have run.  Both directions are
// pinned below: a live parameter survives (the miscompile) and a dead one is
// still removed (the pass acts on its own analysis rather than declining to
// act).

// uncountedScript parses src -- which must carry `#pragma no-optimize` -- and
// returns the translated Script together with the proof that no pass has
// counted a reference on it.
func uncountedScript(t *testing.T, src string) *Script {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "test.lsl", []byte(src))
	if r.Script == nil {
		t.Fatalf("no script: %v", r.Errors)
	}
	if len(r.Errors) != 0 {
		t.Fatalf("parse errors: %v", r.Errors)
	}
	params := 0
	r.Script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		f, ok := n.(*Function)
		if !ok {
			return true
		}
		for _, p := range f.Parameters {
			if p.Source == nil {
				t.Fatalf("%s(): parameter %s has no Source; the tree is not "+
					"resolved and this test would prove nothing", f.Name, p.Name)
			}
			params++
			if p.Source.Read != 0 || p.Source.Write != 0 {
				t.Fatalf("%s(): parameter %s has Read=%d Write=%d, want 0/0 -- "+
					"something now counts references before Optimize, so this "+
					"test no longer exercises the uncounted path (C58)",
					f.Name, p.Name, p.Source.Read, p.Source.Write)
			}
		}
		return true
	})
	if params == 0 {
		t.Fatalf("no function parameters reached the walk")
	}
	return r.Script
}

// TestUnusedParamsUncountedKeepsLiveParams is C58 itself: every parameter here
// is read by its function, and with the counters never computed the old pass
// deleted all of them.
func TestUnusedParamsUncountedKeepsLiveParams(t *testing.T) {
	const src = `#pragma no-optimize unused-params
probe_e2r(vector v)
{
    rotation r = llEuler2Rot(v);
    llOwnerSay((string)r);
}
scratch(integer n)
{
    n = 1;
    llOwnerSay("hi");
}
shadowed(string msg)
{
    string msg = msg + "!";
    llOwnerSay(msg);
}
default
{
    state_entry()
    {
        probe_e2r(<1.0, 2.0, 3.0>);
        scratch(2);
        shadowed("x");
    }
}
`
	s := uncountedScript(t, src)
	before := string(s.Bytes())
	s.UnusedParams()
	after := string(s.Bytes())
	if before != after {
		t.Errorf("UnusedParams changed a script whose parameters are all live, "+
			"with no reference counts to go on (C58)\nbefore:\n%s\nafter:\n%s",
			before, after)
	}
	for _, want := range []string{"probe_e2r(vector v)", "scratch(integer n)", "shadowed(string msg)"} {
		if !strings.Contains(after, want) {
			t.Errorf("%q is gone from the output:\n%s", want, after)
		}
	}
}

// TestUnusedParamsUncountedStillRemovesDeadParams pins the other half: with no
// counters to read the pass must ACT on its own analysis, not decline to act.
// A guard that simply refused to run without fresh counters would pass the test
// above and fail this one.
func TestUnusedParamsUncountedRemovesDeadParams(t *testing.T) {
	const src = `#pragma no-optimize unused-params
report(integer live, integer dead)
{
    llOwnerSay((string)live);
}
default
{
    state_entry()
    {
        report(1, 2);
    }
}
`
	s := uncountedScript(t, src)
	s.UnusedParams()
	got := string(s.Bytes())
	if strings.Contains(got, "dead") {
		t.Errorf("the unread parameter survived:\n%s", got)
	}
	if !strings.Contains(got, "report(integer live)") {
		t.Errorf("the read parameter did not survive:\n%s", got)
	}
	if !strings.Contains(got, "report(1)") {
		t.Errorf("the call site was not rewritten to match:\n%s", got)
	}
}

// TestUnusedParamsStaleCountsKeepLiveParams is the same failure from the other
// end.  Here the counters HAVE been computed -- the full pipeline ran -- and are
// then set to the value that says "droppable" for every parameter, as a pass
// that rewrote the tree without re-counting would leave them.  A stale count
// must not be able to delete a parameter the body still reads.
func TestUnusedParamsStaleCountsKeepLiveParams(t *testing.T) {
	const src = `#pragma unused-params
probe_e2r(vector v)
{
    rotation r = llEuler2Rot(v);
    llOwnerSay((string)r);
}
default
{
    state_entry()
    {
        probe_e2r(<1.0, 2.0, 3.0>);
    }
}
`
	var out bytes.Buffer
	r := New(nil).Parse(&out, "test.lsl", []byte(src))
	if r.Script == nil || len(r.Errors) != 0 {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	s := r.Script
	// Read == 1 and Write == 0 is exactly what a parameter that only the
	// declaration node itself was counted for looks like, which is what the old
	// pass took as its licence to delete.
	lied := 0
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		f, ok := n.(*Function)
		if !ok {
			return true
		}
		for _, p := range f.Parameters {
			if p.Source != nil {
				p.Source.Read, p.Source.Write = 1, 0
				lied++
			}
		}
		return true
	})
	if lied == 0 {
		t.Fatalf("no parameter survived the pipeline; nothing was staled")
	}
	before := string(s.Bytes())
	s.UnusedParams()
	after := string(s.Bytes())
	if before != after {
		t.Errorf("stale counters deleted a live parameter (C58)\nbefore:\n%s\nafter:\n%s",
			before, after)
	}
}

// TestCollectBodyUsesRecordsBothKeys pins the two keys the decision is made on.
// They are redundant on a healthy tree, which is why a program-level test cannot
// distinguish them: this one asserts each is present on its own.
func TestCollectBodyUsesRecordsBothKeys(t *testing.T) {
	const src = `#pragma no-optimize unused-params
f(integer a, integer b)
{
    integer c = a + b;
    llOwnerSay((string)c);
}
default
{
    state_entry()
    {
        f(1, 2);
    }
}
`
	s := uncountedScript(t, src)
	var fn *Function
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if f, ok := n.(*Function); ok && f.Name == "f" {
			fn = f
		}
		return true
	})
	if fn == nil {
		t.Fatal("function f not found")
	}
	uses := collectBodyUses(fn.Body)
	for _, p := range fn.Parameters {
		if !uses.srcs[p.Source] {
			t.Errorf("parameter %s: its Source is not among the body's uses", p.Name)
		}
		if !uses.names[p.Name] {
			t.Errorf("parameter %s: its name is not among the body's uses", p.Name)
		}
		if uses.unused(p) {
			t.Errorf("parameter %s: reported unused, but the body reads it", p.Name)
		}
	}
	// A parameter with no Source is never dropped: the pass cannot reason about
	// a binding that name resolution did not make.
	if uses.unused(&Variable{Name: "nosuch"}) {
		t.Error("a parameter with no Source was reported unused")
	}
}
