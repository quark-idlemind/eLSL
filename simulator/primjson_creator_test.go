package simulator

import (
	"strings"
	"testing"
)

// A prim's creator comes from the world file, defaults to its owner, and is
// saved only when it differs from the owner.
func TestPrimJSONCreator(t *testing.T) {
	src := `{"objects": [{"prims": [
		{"type": "box", "name": "A", "owner": "o1"},
		{"type": "box", "name": "B", "owner": "o1", "creator": "c1"}]}]}`
	objs, _, err := ParseWorld([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	prims := objs[0].Prims
	if got := prims[0].Base().Creator; got != "o1" {
		t.Errorf("default creator = %q, want the owner o1", got)
	}
	if got := prims[1].Base().Creator; got != "c1" {
		t.Errorf("creator = %q, want c1", got)
	}
	out, err := MarshalWorld(objs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(out), `"creator"`); n != 1 {
		t.Errorf("saved %d creator fields, want 1:\n%s", n, out)
	}
	if !strings.Contains(string(out), `"creator": "c1"`) {
		t.Errorf("saved world lacks the creator c1:\n%s", out)
	}
}
