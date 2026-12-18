package script

import (
	"testing"
)

// concatFoldSites parses src unoptimized and returns every `"a" + "b"`
// concatenation of two literals in it, in source order.
func concatFoldSites(t *testing.T, src string) (*Script, []*Binop) {
	t.Helper()
	s := cilParseScript(t, src)
	var sites []*Binop
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if b, ok := n.(*Binop); ok && b.Op == '+' {
			_, l := unwrapExpr(b.Left).(*StringConstant)
			_, r := unwrapExpr(b.Right).(*StringConstant)
			if l && r {
				sites = append(sites, b)
			}
		}
		return true
	})
	return s, sites
}

// TestConcatFoldGrows prices the fold of the first two-literal concatenation in
// each script (S25): declined when its operands outlive it and the joined
// literal costs more than the 10 bytes of code saved, allowed otherwise.
func TestConcatFoldGrows(t *testing.T) {
	const long = `"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopq"` // 43 characters
	for _, c := range []struct {
		name string
		src  string
		want bool
	}{
		{"operand used elsewhere", `default { state_entry() {
			llOwnerSay(` + long + `); llOwnerSay(` + long + ` + " 1"); } }`, true},
		{"operands used nowhere else", `default { state_entry() {
			llOwnerSay(` + long + ` + " 1"); } }`, false},
		{"result already in the script", `default { state_entry() {
			llOwnerSay(` + long + `); llOwnerSay("abcdefghijklmnopqrstuvwxyzabcdefghijklmnopq 1");
			llOwnerSay(` + long + ` + " 1"); } }`, false},
		{"short joined literal", `default { state_entry() {
			llOwnerSay("ab"); llOwnerSay("ab" + "c"); } }`, false},
		{"identical copies priced together", `default { state_entry() {
			llOwnerSay(` + long + ` + " 1"); llOwnerSay(` + long + ` + " 1"); } }`, false},
		{"a use in an elided function does not count", `f() { llOwnerSay(` + long + `); }
			default { state_entry() { llOwnerSay(` + long + ` + " 1"); } }`, false},
		{"a use in a global initializer counts", `string G = ` + long + `;
			default { state_entry() { llOwnerSay(G); llOwnerSay(` + long + ` + " 1"); } }`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, sites := concatFoldSites(t, c.src)
			// The elided-function case: nothing calls f, so mark it the way
			// the optimizer would before asking.
			for _, g := range s.Globals.Globals {
				if f, ok := g.(*Function); ok && f.Name == "f" {
					f.Elided = true
				}
			}
			var site *Binop
			for _, b := range sites {
				if scriptOfBodyExpr(b) != nil {
					site = b
					break
				}
			}
			if site == nil {
				t.Fatal("no concatenation of two literals in a body")
			}
			folded := foldBinop(site.yy, '+', site.Left, site.Right)
			if got := concatFoldGrows(site, folded); got != c.want {
				t.Errorf("concatFoldGrows = %v, want %v", got, c.want)
			}
		})
	}
}

// TestConcatFoldGlobalInitializerNotGated: a global initializer must fold to a
// literal to be legal LSL, so the gate never declines one.  Translate folds
// one before the optimizer sees it, so the unfolded initializer is put back by
// hand.
func TestConcatFoldGlobalInitializerNotGated(t *testing.T) {
	const long = "abcdefghijklmnopqrstuvwxyzabcdefghijklmnopq"
	s := cilParseScript(t, `string H = "";
		default { state_entry() { llOwnerSay("`+long+`"); llOwnerSay(H); } }`)
	var decl *VariableDecl
	for _, g := range s.Globals.Globals {
		if d, ok := g.(*VariableDecl); ok && d.Name == "H" {
			decl = d
		}
	}
	if decl == nil {
		t.Fatal("no global H")
	}
	site := &Binop{yy: decl.yy, Op: '+',
		Left:  &StringConstant{yy: decl.yy, Val: long},
		Right: &StringConstant{yy: decl.yy, Val: " 1"}}
	decl.Value = site
	reparent(decl)
	site.SetParent(decl)
	root := Node(site)
	for root.Parent() != nil {
		root = root.Parent()
	}
	if root != Node(s) {
		t.Fatalf("the initializer is not attached to the script (root %T)", root)
	}
	if got := scriptOfBodyExpr(site); got != nil {
		t.Fatal("a global initializer was taken for a body")
	}
	if concatFoldGrows(site, foldBinop(site.yy, '+', site.Left, site.Right)) {
		t.Error("the global initializer's fold was declined")
	}
}

// TestStringLiteralCensusMatchesHeap keeps the gate's census in step with the
// estimate it prices against: the heap bytes of the census's distinct literals
// are CILScriptCost's UserStrings.
func TestStringLiteralCensusMatchesHeap(t *testing.T) {
	for _, src := range []string{
		`default { state_entry() { llOwnerSay("a"); llOwnerSay("a" + "bc"); } }`,
		`string G = "glob"; f() { llOwnerSay("fn" + G); }
		 default { state_entry() { f(); llOwnerSay("\t"); llOwnerSay("    "); llOwnerSay(""); } }`,
		`string G = "glob"; f() { llOwnerSay("unused"); }
		 default { state_entry() { llOwnerSay(G); } } state other { touch_start(integer n) { llOwnerSay("x"); } }`,
	} {
		s := cilParseScript(t, src)
		census, _ := s.stringLiteralCensus(nil)
		got := 0
		for k := range census {
			got += cilStringHeapBytes(k)
		}
		if want := s.CILScriptCost().UserStrings; got != want {
			t.Errorf("%s:\ncensus prices %d bytes, CILScriptCost %d", src, got, want)
		}
	}
}
