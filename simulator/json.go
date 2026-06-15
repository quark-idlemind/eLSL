package simulator

import (
	"encoding/json"
	"io"
	"strings"
)

// LSL JSON type constants (Unicode noncharacters U+FDD0..U+FDD8).  These are
// the values the parser assigns to JSON_INVALID/OBJECT/... so the strings
// returned here compare equal to those constants inside a script.
const (
	jsonInvalid = "﷐"
	jsonObject  = "﷑"
	jsonArray   = "﷒"
	jsonNumber  = "﷓"
	jsonString  = "﷔"
	jsonNull    = "﷕"
	jsonTrue    = "﷖"
	jsonFalse   = "﷗"
	jsonDelete  = "﷘"
)

// jnode is an order-preserving JSON tree.  LSL preserves object member order
// and round-trips number text verbatim, so encoding/json's map (unordered) is
// unsuitable; we walk the token stream instead.
type jnode struct {
	kind byte     // 'o' object, 'a' array, 'n' number, 's' string, 't' true, 'f' false, 'z' null
	text string   // number: raw text; string: decoded content
	keys []string // object member keys (parallel to vals)
	vals []*jnode // object member values / array elements
}

// jparse parses the entire string as a single JSON value.  Trailing content
// makes it invalid.
func jparse(s string) (*jnode, bool) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	n, err := jparseValue(dec)
	if err != nil {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF { // reject trailing tokens
		return nil, false
	}
	return n, true
}

func jparseValue(dec *json.Decoder) (*jnode, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '{' {
			n := &jnode{kind: 'o'}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := jparseValue(dec)
				if err != nil {
					return nil, err
				}
				n.keys = append(n.keys, kt.(string))
				n.vals = append(n.vals, v)
			}
			dec.Token() // consume '}'
			return n, nil
		}
		// '['
		n := &jnode{kind: 'a'}
		for dec.More() {
			v, err := jparseValue(dec)
			if err != nil {
				return nil, err
			}
			n.vals = append(n.vals, v)
		}
		dec.Token() // consume ']'
		return n, nil
	case json.Number:
		return &jnode{kind: 'n', text: string(t)}, nil
	case string:
		return &jnode{kind: 's', text: t}, nil
	case bool:
		if t {
			return &jnode{kind: 't'}, nil
		}
		return &jnode{kind: 'f'}, nil
	case nil:
		return &jnode{kind: 'z'}, nil
	}
	return nil, io.ErrUnexpectedEOF
}

func jserialize(n *jnode) string {
	var b strings.Builder
	jwrite(&b, n)
	return b.String()
}

func jwrite(b *strings.Builder, n *jnode) {
	switch n.kind {
	case 'o':
		b.WriteByte('{')
		for i, k := range n.keys {
			if i > 0 {
				b.WriteByte(',')
			}
			jquote(b, k)
			b.WriteByte(':')
			jwrite(b, n.vals[i])
		}
		b.WriteByte('}')
	case 'a':
		b.WriteByte('[')
		for i, v := range n.vals {
			if i > 0 {
				b.WriteByte(',')
			}
			jwrite(b, v)
		}
		b.WriteByte(']')
	case 'n':
		b.WriteString(n.text)
	case 's':
		jquote(b, n.text)
	case 't':
		b.WriteString("true")
	case 'f':
		b.WriteString("false")
	case 'z':
		b.WriteString("null")
	}
}

// jquote writes s as a JSON string literal.  Unlike encoding/json it does not
// HTML-escape <, >, & -- LSL keeps those literal.
func jquote(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		case '\n':
			b.WriteString("\\n")
		case '\t':
			b.WriteString("\\t")
		case '\r':
			b.WriteString("\\r")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

// jnavigate descends through specs (integer = array index, string = object key)
// returning the addressed node.
func jnavigate(n *jnode, specs []Value) (*jnode, bool) {
	cur := n
	for _, sp := range specs {
		if cur == nil {
			return nil, false
		}
		if sp.kind == KInt {
			if cur.kind != 'a' {
				return nil, false
			}
			idx := int(sp.ival)
			if idx < 0 || idx >= len(cur.vals) {
				return nil, false
			}
			cur = cur.vals[idx]
			continue
		}
		key := sp.String()
		if cur.kind != 'o' {
			return nil, false
		}
		found := false
		for i, k := range cur.keys {
			if k == key {
				cur = cur.vals[i]
				found = true
				break
			}
		}
		if !found {
			return nil, false
		}
	}
	return cur, true
}

func jsonValueType(s string, specs []Value) string {
	root, ok := jparse(s)
	if !ok {
		return jsonInvalid
	}
	node, ok := jnavigate(root, specs)
	if !ok {
		return jsonInvalid
	}
	switch node.kind {
	case 'o':
		return jsonObject
	case 'a':
		return jsonArray
	case 'n':
		return jsonNumber
	case 's':
		return jsonString
	case 't':
		return jsonTrue
	case 'f':
		return jsonFalse
	case 'z':
		return jsonNull
	}
	return jsonInvalid
}

func jsonGetValue(s string, specs []Value) string {
	root, ok := jparse(s)
	if !ok {
		return jsonInvalid
	}
	node, ok := jnavigate(root, specs)
	if !ok {
		return jsonInvalid
	}
	switch node.kind {
	case 's':
		return node.text
	case 'n':
		return node.text
	case 't':
		return jsonTrue
	case 'f':
		return jsonFalse
	case 'z':
		return jsonNull
	case 'o', 'a':
		return jserialize(node)
	}
	return jsonInvalid
}

// jvalueFromString interprets a value string the way llJsonSetValue does: the
// JSON_TRUE/FALSE/NULL constants map to those literals; otherwise if the string
// is itself valid JSON (number, object, array) it is embedded as that; failing
// all that it is stored as a string.
func jvalueFromString(val string) *jnode {
	switch val {
	case jsonTrue:
		return &jnode{kind: 't'}
	case jsonFalse:
		return &jnode{kind: 'f'}
	case jsonNull:
		return &jnode{kind: 'z'}
	}
	if n, ok := jparse(val); ok {
		return n
	}
	return &jnode{kind: 's', text: val}
}

func jsonSetValue(s string, specs []Value, val string) string {
	root, ok := jparse(s)
	if !ok {
		return jsonInvalid
	}
	del := val == jsonDelete
	var vnode *jnode
	if !del {
		vnode = jvalueFromString(val)
	}
	newRoot, ok := jsetRec(root, specs, vnode, del)
	if !ok {
		return jsonInvalid
	}
	if newRoot == nil {
		return jsonInvalid
	}
	return jserialize(newRoot)
}

// jsetRec applies a set/delete at the path specs within n, returning the new
// node (nil means "delete me", handled by the caller).
func jsetRec(n *jnode, specs []Value, vnode *jnode, del bool) (*jnode, bool) {
	if len(specs) == 0 {
		if del {
			return nil, true
		}
		return vnode, true
	}
	sp := specs[0]
	rest := specs[1:]

	if sp.kind == KInt {
		if n == nil {
			n = &jnode{kind: 'a'}
		}
		if n.kind != 'a' {
			return n, false
		}
		idx := int(sp.ival)
		if idx == -1 { // JSON_APPEND
			idx = len(n.vals)
		}
		if idx < 0 || idx > len(n.vals) {
			return n, false
		}
		if idx == len(n.vals) { // append a new element
			if del {
				return n, false
			}
			child, ok := jsetRec(nil, rest, vnode, del)
			if !ok {
				return n, false
			}
			if child != nil {
				n.vals = append(n.vals, child)
			}
			return n, true
		}
		child, ok := jsetRec(n.vals[idx], rest, vnode, del)
		if !ok {
			return n, false
		}
		if child == nil {
			n.vals = append(n.vals[:idx], n.vals[idx+1:]...)
		} else {
			n.vals[idx] = child
		}
		return n, true
	}

	// object key
	if n == nil {
		n = &jnode{kind: 'o'}
	}
	if n.kind != 'o' {
		return n, false
	}
	key := sp.String()
	for i, k := range n.keys {
		if k == key {
			child, ok := jsetRec(n.vals[i], rest, vnode, del)
			if !ok {
				return n, false
			}
			if child == nil {
				n.keys = append(n.keys[:i], n.keys[i+1:]...)
				n.vals = append(n.vals[:i], n.vals[i+1:]...)
			} else {
				n.vals[i] = child
			}
			return n, true
		}
	}
	// key not present
	if del {
		return n, true
	}
	child, ok := jsetRec(nil, rest, vnode, del)
	if !ok {
		return n, false
	}
	if child != nil {
		n.keys = append(n.keys, key)
		n.vals = append(n.vals, child)
	}
	return n, true
}
