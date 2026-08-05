package script

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestGenerated(t *testing.T) {
	ty := reflect.TypeOf(AllTypes{})
	n := ty.NumField()
	uid := reflect.ValueOf(NullUniqueID)
	var as Node
	as = &AStatement{}
	parent := reflect.ValueOf(as)
	noargs := []reflect.Value{}
	for i := 0; i < n; i++ {
		sf := ty.Field(i)
		v := reflect.New(sf.Type.Elem())
		if !v.IsValid() {
			continue
		}
		t.Logf("Looking at %v", sf.Type)
		v.MethodByName("YY").Call(noargs)
		v.MethodByName("YYp").Call(noargs)
		v.MethodByName("Parent").Call(noargs)
		v.MethodByName("Clone").Call(noargs)
		v.MethodByName("SetParent").Call([]reflect.Value{parent})
		_ = uid
	}
}

// TestPrintTreeNilSliceElement calls the generated PrintTree of every node type
// that holds a slice of children, with a nil in that slice.
//
// PrintTree is the dump you reach for when a pass has left a tree
// half-rewritten, so it is the one traversal that must survive a tree that is
// already broken.  Walk's generated slice arm has always skipped a nil element;
// PrintTree's dereferenced it, on EVERY container type, because the guard was
// missing from one arm of one generator (T16).  So the interesting assertion is
// not "Block survives" but "all of them do", which is why this drives the type
// list rather than naming a type.
//
// Reverting the generator's slice arm turns each of these into a nil-pointer
// panic, caught by the recover below and reported per type.
func TestPrintTreeNilSliceElement(t *testing.T) {
	nodeType := reflect.TypeOf((*Node)(nil)).Elem()
	ty := reflect.TypeOf(AllTypes{})
	tested := 0
	for i := 0; i < ty.NumField(); i++ {
		sf := ty.Field(i)
		st := sf.Type.Elem()
		for j := 0; j < st.NumField(); j++ {
			f := st.Field(j)
			if f.PkgPath != "" || f.Type.Kind() != reflect.Slice {
				continue
			}
			if !f.Type.Elem().Implements(nodeType) {
				continue
			}
			// One element wide, left at the zero value: a nil interface in a
			// slot the tree walker is entitled to assume holds a child.
			v := reflect.New(st)
			v.Elem().Field(j).Set(reflect.MakeSlice(f.Type, 1, 1))
			n, ok := v.Interface().(Node)
			if !ok {
				t.Errorf("%s does not implement Node", sf.Name)
				continue
			}
			tested++
			var buf bytes.Buffer
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("(*%s).PrintTree panicked on a nil %s: %v", sf.Name, f.Name, r)
					}
				}()
				n.PrintTree(&buf, "root", 0)
			}()
			// The hole is reported, not skipped.  A dropped element would
			// leave the reader of a dump of a broken tree with nothing to
			// see, which is the opposite of what the dump is for.
			want := fmt.Sprintf("[0]%s: <nil>", f.Name)
			if !strings.Contains(buf.String(), want) {
				t.Errorf("(*%s).PrintTree did not report the nil %s:\nwant a line containing %q\ngot:\n%s",
					sf.Name, f.Name, want, buf.String())
			}
		}
	}
	// Not an exact count -- a new container type is welcome -- but zero would
	// mean the reflection above stopped selecting anything and the test had
	// quietly become a no-op.
	if tested < 20 {
		t.Errorf("only %d node slices exercised; the type selection above has stopped matching", tested)
	}
	t.Logf("exercised %d node slices", tested)
}

/*
func (n *AStatement) YY() yySymType    { return n.yy }
func (n *AStatement) YYp() *yySymType  { return &n.yy }
func (n *AStatement) Parent() Node     { return n.parent }
func (n *AStatement) SetParent(p Node) { n.parent = p }
func (n *AStatement) Clone() Node {

func (n *AStatement) VariableStatus(uid UniqueID) VStatus {
func (n *AStatement) Walk(m int, chain []Node, wf walkFn) {
func (n *AStatement) PrintTree(name string, depth int) {
func (n *AStatement) Replace(old, new Node) bool {
*/
