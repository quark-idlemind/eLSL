// Package xml provides a simpler interface to encoding/xml.
//
// The decoder has special handling for <script> tags.  The value of a <script>
// tag is the raw data up to </script>.  This is necessary as some web pages
// will include a '&' in their text rather than using "&amp;".
//
// # Typical Usage
//
// The XML data is decoded either by calling one of the Decode functions or by
// calling Decode on a decoder returned by one of the NewDeocder functions.
//
// Typically n.Keep("StartElement") is called.  This strips out the comments and
// directives as well as any character data that does not appear to be of a
// value.  An alternative is to call n.TrimSpace which removes any character
// data nodes that contain only white space.
//
// The FindNode and FindNodeIndex methods are useful when searching for a
// specific node.  For example, FindNode("key", "magic") will return the first
// node found that matches "<key>magic</key>".  FindNodeIndex is useful when you
// are interested in the nodes following the found node.
//
//	p, i := n.FindNodeIndex("key", "magic")
//
// returns the parent node.  p.Nodes[i] will be the node that is found.
package xml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"os"
	"strings"
)

// A Decode is used to decode XML data.
type Decoder struct {
	Decoder *xml.Decoder  // The underlying encoding/xml.Decoder
	b       *bytes.Buffer // io.Reader we passed to encoding/xml.NewDecoder
	input   []byte        // The original data
	skipped int           // number of bytes of input we have skipped.
}

// NewDecoder returns a new xml decoder that reads input from r.
// NewDecoder caches the data read from r.
func NewDecoder(r io.Reader) (*Decoder, error) {
	data, err := ioutil.ReadAll(r)
	if err != nil {
		return nil, err
	}
	b := bytes.NewBuffer(data)
	d := xml.NewDecoder(b)
	d.AutoClose = append(d.AutoClose, "meta")
	d.Strict = false
	return &Decoder{
		input:   data,
		b:       b,
		Decoder: d,
	}, nil
}

func DecodeHTTP(path, cache string) (*Node, error) {
	resp, err := http.Get(path)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	if cache != "" {
		os.WriteFile(cache, data, 0600)
	}
	return NewDecoderFromData(data).Decode()
}

// NewDecoderFromData returns a new xml decoder to decode the passed data.
func NewDecoderFromData(data []byte) *Decoder {
	b := bytes.NewBuffer(data)
	d := xml.NewDecoder(b)
	d.AutoClose = append(d.AutoClose, "meta")
	d.Strict = false
	return &Decoder{
		input:   data,
		b:       b,
		Decoder: d,
	}
}

// DecodeFile reads and decodes the contents of path and returns the root Node.
func DecodeFile(path string) (*Node, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeData(data)
}

// DecodeFile decodes data and returns the root Node.
func DecodeData(data []byte) (*Node, error) {
	return NewDecoderFromData(data).Decode()
}

// An Attr is an attribute of an XML element
type Attr struct {
	Name  string
	Value string
}

// FindAttr finds the first occurrence of the attribute name in n's attributes.
func (n *Node) FindAttr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// A Node is an XML node. The following xml:
//
//	<foo attr1=value1...>...</foo>
//
// is represented by a Node named foo.  The Nodes field contains all the notes
// between <foo> and </foo>.  An ending token (e.g., </foo>) is never explicitly
// represented in a Node.
type Node struct {
	Parent *Node      // Node this node is a child of
	Name   xml.Name   // The name of this node (e.g., "span")
	Token  xml.Token  // The Token associated with this node
	Attrs  []xml.Attr // A list of all attributes for the node
	Nodes  []*Node    // A list of all child nodes
	value  *string
}

// Type returns the nodes type as a string.  The possible types are:
// "StartElement", "CharData", "Comment", "Directive", "EndElement", and
// "ProcInst"
func (n *Node) Type() string {
	switch n.Token.(type) {
	case xml.StartElement:
		return "StartElement"
	case xml.CharData:
		return "CharData"
	case xml.Comment:
		return "Comment"
	case xml.Directive:
		return "Directive"
	case xml.EndElement:
		return "EndElement"
	case xml.ProcInst:
		return "ProcInst"
	}
	return "unknown"
}

var validTypes = map[string]bool{
	"StartElement": true,
	"CharData":     true,
	"Comment":      true,
	"Directive":    true,
	"EndElement":   true,
	"ProcInst":     true,
}

// Strip removes all nodes from n's decendents that match one of the listed types.
// An error is returned if an unknown type if provided.
func (n *Node) Strip(types ...string) error {
	return n.doSK(false, types...)
}

// Keep removes all nodes from n's decendents that do not match one of the listed types.
// An error is returned if an unknown type if provided.
func (n *Node) Keep(types ...string) error {
	return n.doSK(true, types...)
}

func (n *Node) doSK(which bool, types ...string) error {
	m := map[string]bool{}
	for _, k := range types {
		if !validTypes[k] {
			return fmt.Errorf("%s: invalid type", k)
		}
		m[k] = true
	}
	n.stripKeep(m, which)
	return nil
}

func (n *Node) stripKeep(types map[string]bool, which bool) {
	var newNodes []*Node
	n.Value()
	for _, child := range n.Nodes {
		if types[child.Type()] != which {
			continue
		}
		newNodes = append(newNodes, child)
		child.stripKeep(types, which)
	}
	n.Nodes = newNodes
}

func (n *Node) evaluate() {
	for _, child := range n.Nodes {
		child.evaluate()
	}
	n.Value()
}

// TrimSpace removes all decendents of n that are just strings of
// whitespace.
func (n *Node) TrimSpace() {
	var newNodes []*Node
	for _, child := range n.Nodes {
		child.TrimSpace()
		if b, ok := child.Token.(xml.CharData); ok {
			v := bytes.TrimSpace(([]byte)(b))
			if len(v) == 0 {
				continue
			}
		}
		newNodes = append(newNodes, child)
	}
	n.Nodes = newNodes
}

// Value returns the string value of a node.  For example, the node read from:
//
//	<string>some string</string>
//
// Value returns true if an obvious string value was found, false otherwise.
// If n has multiple child Nodes then false is returned.
func (n *Node) Value() (string, bool) {
	if n == nil {
		return "", false
	}
	if n.value != nil {
		return *n.value, true
	}
	switch len(n.Nodes) {
	case 0:
		switch t := n.Token.(type) {
		case xml.CharData:
			v := string(t)
			n.value = &v
			return *n.value, true
		case xml.StartElement:
			return "", true
		default:
			return "", false
		}
	case 1:
		v, ok := n.Nodes[0].Value()
		if !ok {
			return "", false
		}
		n.value = &v
		return *n.value, true
	default:
		return "", false
	}
}

// MustValue returns the value of n.  If n has no value then "" is returned.
func (n *Node) MustValue() string {
	s, _ := n.Value()
	return s
}

// An Element is an Element in an XML map.
type Element struct {
	Key   string
	Value *Node
}

// A Map contains a series of elements.
type Map struct {
	Elements []Element
}

// Lookup returns the first occurance of name in m.
// Note that values can be nil.
// Lookup returns false if name is not found.
func (m *Map) Lookup(name string) (*Node, bool) {
	for _, e := range m.Elements {
		if e.Key == name {
			return e.Value, true
		}
	}
	return nil, false
}

// LookupAll returns all the occurances of name in m.
// Note that values can be nil.
func (m *Map) LookupAll(name string) []*Node {
	var nodes []*Node
	for _, e := range m.Elements {
		if e.Key == name {
			nodes = append(nodes, e.Value)
		}
	}
	return nodes
}

// GetMap returns an XML map for the map node n.  Nil is returned if n is not a map.
// The map is returned as a list rather than go map as order may be important.
// Multiple elements with the same key are allowed.
//
// n.TrimSpace() and n.Keep("StartElement") should be called prior to calling
// n.GetMap().
//
// An XML map looks like:
//
//	<map>
//	  <key>name1</key>
//	  <node>...</node>
//	  <key>name2</key>
//	  text
//	  <key>name3</key>
//	  <node>...</node>
//	  ...
//	</map>
func (n *Node) GetMap() (m *Map) {
	if n.Name.Local != "map" {
		return nil
	}
	m = &Map{}
	defer func() {
		if p := recover(); p != nil {
			if s, ok := p.(string); !ok || s != "EOF" {
				panic(p)
			}
		}
	}()
	nodes := n.Nodes
	var pushed *Node
	nextNode := func() *Node {
		if pushed != nil {
			n := pushed
			pushed = nil
			return n
		}
		if len(nodes) == 0 {
			panic("EOF")
		}
		n := nodes[0]
		nodes = nodes[1:]
		return n
	}
	for {
		n := nextNode()
		switch n.Name.Local {
		case "key":
			nn := nextNode()
			if nn.Name.Local == "key" {
				pushed = nn
				nn = nil
			}
			m.Elements = append(m.Elements, Element{
				Key:   n.MustValue(),
				Value: nn,
			})
		}
	}
}

// Print writes a textual representation the XML node tree starting at n.
// Each line is preceeded by indent.
func (n *Node) Print(w io.Writer, indent string) {
	if n == nil {
		return
	}
	value, ok := n.Value()
	if ok {
		value = " " + value
	}
	switch t := n.Token.(type) {
	case xml.StartElement:
		fmt.Fprintf(w, "%s<%s>%s\n", indent, t.Name.Local, value)
	case xml.CharData:
		fmt.Fprintf(w, "%sCharData: %q\n", indent, t)
	case xml.Comment:
		fmt.Fprintf(w, "%sComment: %q\n", indent, t)
	case xml.Directive:
		fmt.Fprintf(w, "%sDirective: %q\n", indent, t)
	case xml.EndElement:
		fmt.Fprintf(w, "%sUnexpected End Element %s\n", indent, t.Name.Local)
	case xml.ProcInst:
		fmt.Fprintf(w, "%sProcInst Target %s: %q\n", indent, t.Target, t.Inst)
	default:
		if t != nil || n.Name.Local != "root" {
			fmt.Fprintf(w, "%sUnexpected Element type %T in %s\n", indent, t, n.Name.Local)
		}
	}
	// fmt.Fprintf(w, "%s  Lineage: %s\n", indent, n.Lineage())
	for _, attr := range n.Attrs {
		fmt.Fprintf(w, "%s  Attr: %q=%q\n", indent, attr.Name.Local, attr.Value)
	}
	// fmt.Fprintf(w, "%s  Children: %d\n", indent, len(n.Nodes))
	for _, node := range n.Nodes {
		node.Print(w, indent+"  ")
	}
}
func (n *Node) Lineage() string {
	var s string
	for {
		n = n.Parent
		if n == nil {
			return s
		}
		s = n.Name.Local + "." + s
	}
}

// Decode returns the decoded XML tree or an error.
func (d *Decoder) Decode() (*Node, error) {
	n, err := d.decode(&Node{
		Name: xml.Name{Local: "root"},
	})
	if err != nil {
		return n, err
	}
	if n.Name.Local == "root" && len(n.Nodes) == 1 {
		n = n.Nodes[0]
	}
	return n, nil
}

func (d *Decoder) decode(node *Node) (*Node, error) {
	for {
		rt, err := d.Decoder.Token()
		if err != nil {
			if err == io.EOF {
				return node, nil
			}
			fmt.Fprintln(os.Stderr, err)
			continue
			return node, fmt.Errorf("Token: %v", err)
		}
		// Always dup the token as it may be corrupted when we
		// call Token() again.
		rt = xml.CopyToken(rt)
		switch t := rt.(type) {
		case xml.StartElement:
			nnode := &Node{
				Name:  t.Name,
				Token: rt,
				Attrs: t.Attr,
			}
			// The XML parser does not work well with <script> taggs.
			// If we hit one then skip until </script>"
			if t.Name.Local == "script" {
				offset := int(d.Decoder.InputOffset()) + d.skipped
				x := bytes.Index(d.input[offset:], ([]byte)("</script"))
				if x < 0 {
					return node, nil
				}
				buf := make([]byte, x)
				d.skipped += x
				d.b.Read(buf)
				// Make all the data CharData verbatim
				nnode.Nodes = []*Node{&Node{Token: xml.CharData(buf)}}
			}
			sn, err := d.decode(nnode)
			if sn != nil {
				node.Nodes = append(node.Nodes, sn)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					// return node, fmt.Errorf("decode: %v", err)
				}
			}
		case xml.EndElement:
			for _, nn := range node.Nodes {
				nn.Parent = node
			}
			return node, nil
		default:
			node.Nodes = append(node.Nodes, &Node{Token: rt})
		}
	}
}

// FindNode returns the first node found that has the provided name and value
// (<name>value</name).  FindNode decends into n's children in order.
func (n *Node) FindNode(name, value string) *Node {
	if n == nil {
		return nil
	}
	v, ok := n.Value()
	if n.Name.Local == name && ok && v == value {
		return n
	}
	for _, n := range n.Nodes {
		if nn := n.FindNode(name, value); nn != nil {
			return nn
		}
	}
	return nil
}

func (n *Node) FindNodeContains(name, value string) *Node {
	if n == nil {
		return nil
	}
	v, ok := n.Value()
	if n.Name.Local == name && ok && strings.Contains(v, value) {
		return n
	}
	for _, n := range n.Nodes {
		if nn := n.FindNodeContains(name, value); nn != nil {
			return nn
		}
	}
	return nil
}

var SkipChildren = errors.New("skip")

func (n *Node) Walk(f func(n *Node) error) error {
	if err := f(n); err != nil {
		return err
	}
	for _, nn := range n.Nodes {
		if err := nn.Walk(f); err != nil && err != SkipChildren {
			return err
		}
	}
	return nil
}

func (n *Node) GetAttr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// FindNodeAttr returns the first node found that has the provided attribute
// with the provied value.  FindNodeAttr decends into n's children in order.
func (n *Node) FindNodeAttr(name, attr, value string) *Node {
	if n == nil {
		return nil
	}
	if n.Name.Local == name {
		for _, a := range n.Attrs {
			if a.Name.Local == attr && a.Value == value {
				return n
			}
		}
	}
	for _, n := range n.Nodes {
		if nn := n.FindNodeAttr(name, attr, value); nn != nil {
			return nn
		}
	}
	return nil
}

// FindAllNodeAttr returns a slice of all nodes found that have the provided
// attribute with the provied value.  FindAllNodeAttr decends into n's children
// in order.
func (n *Node) FindAllNodeAttr(name, attr, value string) []*Node {
	if n == nil {
		return nil
	}
	var nodes []*Node
	if n.Name.Local == name {
		for _, a := range n.Attrs {
			if a.Name.Local == attr && a.Value == value {
				nodes = append(nodes, n)
			}
		}
	}
	for _, n := range n.Nodes {
		if nn := n.FindAllNodeAttr(name, attr, value); nn != nil {
			nodes = append(nodes, nn...)
		}
	}
	return nodes
}

// FindNodeIndex returns the parent node that the provided name and value
// (<name>value</name) and an index in Nodes to the found node.
func (n *Node) FindNodeIndex(name, value string) (*Node, int) {
	n = n.FindNode(name, value)
	if n == nil || n.Parent == nil {
		return nil, 0
	}
	for i, child := range n.Parent.Nodes {
		if child == n {
			return n.Parent, i
		}
	}
	return nil, 0
}

type Location struct {
	Parent *Node
	Index  int
}

func (l Location) Node() *Node {
	return l.Parent.Nodes[l.Index]
}

func (n *Node) FindNodeIndices(name, value string) []Location {
	if n == nil {
		return nil
	}
	var locations []Location
	v, ok := n.Value()
	if n.Name.Local == name && ok && v == value {
		for i, child := range n.Parent.Nodes {
			if child == n {
				return []Location{{Parent: n.Parent, Index: i}}
			}
		}
		return nil
	}
	for _, n := range n.Nodes {
		locations = append(locations, n.FindNodeIndices(name, value)...)
	}
	return locations
}
