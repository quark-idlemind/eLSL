package script

import (
	"reflect"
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
