package simulator

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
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
// HTML-escape <, >, & -- LSL keeps those literal.  SL DOES escape forward slash
// as \/ (D7, verified live 2026-06-20: llList2Json(JSON_OBJECT,["k","a/b"]) ->
// {"k":"a\/b"}).
func jquote(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		case '/':
			b.WriteString("\\/")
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

// jempty reports whether s is empty or only JSON whitespace.  SL treats such a
// document as nothing at all, not as invalid JSON: llJson2List gives an empty
// list and llJsonSetValue builds the value from scratch (measured 2026-12-13,
// audit finding K2, D70: llJson2List("") and llJson2List(" ") are empty,
// llJsonSetValue("", ["a"], "1") is {"a":1}, ("", [0], "1") is [1],
// ("", [], "5") is 5, and deleting from "" is JSON_INVALID).
func jempty(s string) bool {
	return strings.Trim(s, " \t\r\n") == ""
}

func jsonSetValue(s string, specs []Value, val string) string {
	var root *jnode
	del := val == jsonDelete
	if jempty(s) {
		if del {
			return jsonInvalid
		}
	} else {
		var ok bool
		if root, ok = jparse(s); !ok {
			return jsonInvalid
		}
	}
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
	// llJsonSetValue re-serializes with object keys sorted alphabetically -- and
	// the sort is over the WHOLE tree, not just the touched object (D4, verified
	// live 2026-06-20: setting z.c re-sorted the outer object too).  Case-
	// sensitive ASCII ascending ("A","B","a","b").  llList2Json (build) and
	// llJsonGetValue both PRESERVE order, so only this path sorts.
	jsortKeys(newRoot)
	return jserialize(newRoot)
}

// jsortKeys recursively sorts every object's members by key (case-sensitive
// ASCII ascending), with values following their keys.
func jsortKeys(n *jnode) {
	if n == nil {
		return
	}
	switch n.kind {
	case 'o':
		idx := make([]int, len(n.keys))
		for i := range idx {
			idx[i] = i
			jsortKeys(n.vals[i])
		}
		sort.SliceStable(idx, func(a, b int) bool { return n.keys[idx[a]] < n.keys[idx[b]] })
		keys := make([]string, len(n.keys))
		vals := make([]*jnode, len(n.vals))
		for i, j := range idx {
			keys[i] = n.keys[j]
			vals[i] = n.vals[j]
		}
		n.keys, n.vals = keys, vals
	case 'a':
		for _, v := range n.vals {
			jsortKeys(v)
		}
	}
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

// jsonElemString renders a list element the way SL's JSON conversion does:
// floats and the components of vectors/rotations use the 6-decimal float format
// (NOT the 5-decimal (string)-vector cast), matching llList2Json's vector output
// (in-world confirmed: a <1,2,3> element becomes "<1.000000, 2.000000,
// 3.000000>").
// jsonFloatString formats a float as a JSON NUMBER.  This is SL's third float
// text path (D8): the full float32 value at %.6f -- NOT the 7-significant-figure
// (string) cast -- and, like glibc %f, it keeps the sign of -0.0 AND of a tiny
// negative that rounds to zero (verified live 2026-06-20: [1.0e20] ->
// [100000002004087734272.000000], [16777216.0] -> [16777216.000000] (not the G7
// 16777220), [-0.0] and [-1e-7] both -> [-0.000000]).  Non-finite values are not
// valid JSON numbers; leave them on the unverified word path.
func jsonFloatString(f float64) string {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return formatFloat(f)
	}
	return strconv.FormatFloat(float64(float32(f)), 'f', 6, 64)
}

func jsonElemString(v Value) string {
	switch v.kind {
	case KInt:
		return strconv.FormatInt(int64(v.ival), 10)
	case KFloat:
		return jsonFloatString(v.fval)
	case KString, KKey:
		return v.sval
	case KVector:
		return fmt.Sprintf("<%s, %s, %s>", formatFloat(v.vval[0]), formatFloat(v.vval[1]), formatFloat(v.vval[2]))
	case KRotation:
		return fmt.Sprintf("<%s, %s, %s, %s>", formatFloat(v.rval[0]), formatFloat(v.rval[1]), formatFloat(v.rval[2]), formatFloat(v.rval[3]))
	}
	return ""
}

// listElemToJNode converts one llList2Json value to a JSON node (in-world
// confirmed 2026-06-15).  Integers and floats become JSON numbers.  Any other
// value is taken as a string: "true"/"false"/"null" (or the JSON_TRUE/FALSE/NULL
// constants) become those literals; a string that parses as a JSON object,
// array, or quoted string is embedded as-is; everything else (including a string
// that merely looks like a number) is stored as a whitespace-trimmed JSON
// string.
func listElemToJNode(v Value) *jnode {
	if v.kind == KInt || v.kind == KFloat {
		return &jnode{kind: 'n', text: jsonElemString(v)}
	}
	s := jsonElemString(v)
	switch s {
	case "true", jsonTrue:
		return &jnode{kind: 't'}
	case "false", jsonFalse:
		return &jnode{kind: 'f'}
	case "null", jsonNull:
		return &jnode{kind: 'z'}
	}
	if node, ok := jparse(s); ok && (node.kind == 'o' || node.kind == 'a' || node.kind == 's') {
		return node
	}
	return &jnode{kind: 's', text: strings.TrimSpace(s)}
}

// jsonList2Json implements llList2Json: typ is JSON_ARRAY or JSON_OBJECT (any
// other value, an odd element count for an object, or a key that is not a
// string yields JSON_INVALID).
func jsonList2Json(typ string, values []Value) string {
	switch typ {
	case jsonArray:
		n := &jnode{kind: 'a'}
		for _, v := range values {
			n.vals = append(n.vals, listElemToJNode(v))
		}
		return jserialize(n)
	case jsonObject:
		if len(values)%2 != 0 {
			return jsonInvalid
		}
		n := &jnode{kind: 'o'}
		for i := 0; i < len(values); i += 2 {
			// Every key must be a string; an integer, float, vector, rotation
			// or key in a key slot makes the whole result JSON_INVALID
			// (measured 2026-12-13, D70).
			if values[i].kind != KString {
				return jsonInvalid
			}
			n.keys = append(n.keys, jsonElemString(values[i]))
			n.vals = append(n.vals, listElemToJNode(values[i+1]))
		}
		return jserialize(n)
	}
	return jsonInvalid
}

// jsonNumberValue types a JSON number the way llJson2List does (in-world
// confirmed): a plain integer text becomes an Integer; a number with a decimal
// point or exponent becomes a Float.
func jsonNumberValue(text string) Value {
	if strings.ContainsAny(text, ".eE") {
		f, _ := strconv.ParseFloat(text, 64)
		return FloatVal(f)
	}
	i, err := strconv.ParseInt(text, 10, 32)
	if err != nil {
		f, _ := strconv.ParseFloat(text, 64)
		return FloatVal(f)
	}
	return IntVal(int32(i))
}

// jNodeToValue converts one JSON node to a list element for llJson2List: numbers
// are typed, strings stay strings, true/false/null become the JSON_TRUE/FALSE/
// NULL constants, and nested objects/arrays become their JSON text.
func jNodeToValue(n *jnode) Value {
	switch n.kind {
	case 'n':
		return jsonNumberValue(n.text)
	case 's':
		return StringVal(n.text)
	case 't':
		return StringVal(jsonTrue)
	case 'f':
		return StringVal(jsonFalse)
	case 'z':
		return StringVal(jsonNull)
	case 'o', 'a':
		return StringVal(jserialize(n))
	}
	return StringVal("")
}

// jsonJson2List implements llJson2List: an array yields its elements, an object
// yields a flat key,value,... list, a scalar yields a one-element list, and a
// string that is not valid JSON yields a one-element list of the raw input
// (in-world confirmed: llJson2List("not json") == ["not json"]).
func jsonJson2List(src string) []Value {
	if jempty(src) {
		return []Value{}
	}
	root, ok := jparse(src)
	if !ok {
		return []Value{StringVal(src)}
	}
	switch root.kind {
	case 'a':
		out := []Value{}
		for _, e := range root.vals {
			out = append(out, jNodeToValue(e))
		}
		return out
	case 'o':
		out := []Value{}
		for i, k := range root.keys {
			out = append(out, StringVal(k), jNodeToValue(root.vals[i]))
		}
		return out
	}
	return []Value{jNodeToValue(root)}
}
