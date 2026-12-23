package simulator

import (
	"errors"
	"fmt"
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

// SL works on the text of a JSON document and never parses it into a tree: a
// value is a piece of the text, kept as it was written, and only what a path
// passes through is taken apart.  Everything below was measured in Second Life,
// some 600 calls on 2026-12-22 (json1.probe to json3.probe in
// sl_bench/simdiff), and sections 6.1 to 6.9 of SL-Differences.md describe it.

// jsonSpace is what counts as white space around a value.
const jsonSpace = " \t\n\v\f\r"

func jtrim(s string) string { return strings.Trim(s, jsonSpace) }

// jwrapped reports whether s begins with open and ends with close.
func jwrapped(s string, open, close byte) bool {
	return len(s) >= 2 && s[0] == open && s[len(s)-1] == close
}

// jtype is the type of the value written as s, as the JSON_* constant
// llJsonValueType returns.  Only the first and last characters of an object, an
// array and a string are looked at.
func jtype(s string) string {
	switch {
	case jwrapped(s, '{', '}'):
		return jsonObject
	case jwrapped(s, '[', ']'):
		return jsonArray
	case jwrapped(s, '"', '"'):
		return jsonString
	case s == "true" || s == jsonTrue:
		return jsonTrue
	case s == "false" || s == jsonFalse:
		return jsonFalse
	case s == "null" || s == jsonNull:
		return jsonNull
	case jnumber(s):
		return jsonNumber
	}
	return jsonInvalid
}

// jnumber reports whether SL takes s for a number.  It is laxer than JSON about
// a missing part (-, ., 5., 1e+ and even 1e5.5 are numbers) and as strict about
// a leading zero.
func jnumber(s string) bool {
	if s == "" {
		return false
	}
	digits := strings.TrimPrefix(s, "-")
	if len(digits) > 1 && digits[0] == '0' && digits[1] >= '0' && digits[1] <= '9' {
		return false
	}
	var digit, dot, exp bool
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			digit = true
		case c == '.' && !dot:
			dot = true
		case (c == 'e' || c == 'E') && digit && !exp:
			exp = true
		case c == '-' && i == 0:
		case (c == '-' || c == '+') && i > 0 && (s[i-1] == 'e' || s[i-1] == 'E'):
		default:
			return false
		}
	}
	return true
}

// jdoc is an array or an object taken apart: the text of each value, and of an
// object the decoded key before it.
type jdoc struct {
	object bool
	keys   []string
	vals   []string
}

// jsplit takes apart the array or object s.  It fails on a colon or a comma that
// is out of place; what the values themselves look like does not matter.
//
// The scan is SL's, faults included: brackets inside a nested value are counted
// without regard to strings, a string begins its value anew ([a"b"] holds "b"),
// it ends at the first quote that has no backslash before it, one that does not
// end takes the closing bracket of the document with it, and a nested value that
// does not end is dropped.
func jsplit(s string) (*jdoc, bool) {
	d := &jdoc{object: s[0] == '{'}
	end := len(s) - 1
	if end == 1 {
		return d, true
	}
	key, hasKey := "", false
	start, open := 1, true // open: a value is still to be added at the end
	add := func(v string) {
		if d.object {
			d.keys = append(d.keys, key)
		}
		d.vals = append(d.vals, v)
		key, hasKey = "", false
	}
	for i := 1; i < end; i++ {
		switch c := s[i]; c {
		case '"':
			start = i
			for i++; i < end && (s[i] != '"' || s[i-1] == '\\'); i++ {
			}
			if i >= end {
				add(s[start:])
				open = false
			}
		case '[', '{':
			nested, depth := i, 1
			for i++; i < end; i++ {
				if s[i] == c {
					depth++
				} else if s[i] == c+2 { // ']' or '}'
					if depth--; depth == 0 {
						break
					}
				}
			}
			if i >= end {
				add(jtrim(strings.TrimRight(s[start:nested], jsonSpace+"]}")))
				open = false
			}
		case ',':
			if d.object && !hasKey {
				return nil, false
			}
			add(jtrim(s[start:i]))
			start = i + 1
		case ':':
			k := jtrim(s[start:i])
			if !d.object || hasKey || !jwrapped(k, '"', '"') {
				return nil, false
			}
			key, hasKey = junescape(k[1:len(k)-1]), true
			start = i + 1
		}
	}
	if open {
		add(jtrim(s[start:end]))
	}
	return d, true
}

// String writes the document again, its values as they were and, for an object,
// the keys in order and only the last of two that are equal.
func (d *jdoc) String() string {
	if !d.object {
		return "[" + strings.Join(d.vals, ",") + "]"
	}
	last := map[string]string{}
	for i, k := range d.keys {
		last[k] = d.vals[i]
	}
	keys := make([]string, 0, len(last))
	for k := range last {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		keys[i] = jquote(k) + ":" + last[k]
	}
	return "{" + strings.Join(keys, ",") + "}"
}

// jescapes are the characters written as a backslash and a letter, but for the
// ones that stand for themselves after it.
var jescapes = map[byte]byte{'\b': 'b', '\f': 'f', '\n': 'n', '\r': 'r', '\t': 't', '"': '"', '\\': '\\', '/': '/'}

// jquote writes s as a JSON string literal.  Unlike encoding/json it does not
// HTML-escape <, >, & -- LSL keeps those literal.  SL DOES escape forward slash
// as \/ (D7, verified live 2026-06-20: llList2Json(JSON_OBJECT,["k","a/b"]) ->
// {"k":"a\/b"}).
func jquote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		if c, ok := jescapes[s[i]]; ok {
			b.WriteByte('\\')
			b.WriteByte(c)
		} else {
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}

// junescape undoes jquote for the text between the quotes.  A backslash before
// any other character is dropped, so \u0041 reads as u0041.
func junescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// jindex reads a string used as the index of an array: digits, with space or a
// plus before them and anything after them.
func jindex(s string) (int, bool) {
	s = strings.TrimPrefix(strings.TrimLeft(s, jsonSpace), "+")
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	i, err := strconv.Atoi(s[:n])
	return i, err == nil
}

// jnavigate follows a path from the document s and returns the text it leads
// to.  An array takes an integer, or a string that jindex reads; an object
// takes a string, or an integer as its digits.  Nothing else finds anything.
func jnavigate(s string, specs []Value) (string, bool) {
	s = jtrim(s)
	for _, sp := range specs {
		t := jtype(s)
		if t != jsonArray && t != jsonObject || sp.kind != KInt && sp.kind != KString && sp.kind != KKey {
			return "", false
		}
		d, ok := jsplit(s)
		if !ok {
			return "", false
		}
		if !d.object {
			i := int(sp.ival)
			if sp.kind != KInt {
				if i, ok = jindex(sp.sval); !ok {
					return "", false
				}
			}
			if i < 0 || i >= len(d.vals) {
				return "", false
			}
			s = d.vals[i]
			continue
		}
		i := len(d.keys) - 1 // the last of two equal keys counts
		for i >= 0 && d.keys[i] != sp.String() {
			i--
		}
		if i < 0 {
			return "", false
		}
		s = d.vals[i]
	}
	return s, true
}

func jsonValueType(s string, specs []Value) string {
	v, ok := jnavigate(s, specs)
	if !ok {
		return jsonInvalid
	}
	return jtype(v)
}

func jsonGetValue(s string, specs []Value) string {
	v, ok := jnavigate(s, specs)
	if !ok {
		return jsonInvalid
	}
	switch t := jtype(v); t {
	case jsonString:
		return junescape(v[1 : len(v)-1])
	case jsonNumber, jsonObject, jsonArray:
		return v
	default:
		return t
	}
}

// jstringValue is the text a string becomes as a value, in llJsonSetValue and
// llList2Json: nothing at all for JSON_INVALID, true, false and null (or their
// constants), and anything already between {}, [] or "" as it is.  Number says
// whether text that is a number becomes one; it does only in llJsonSetValue.
func jstringValue(s string, number bool) string {
	s = jtrim(s)
	if s == jsonInvalid {
		return ""
	}
	switch jtype(s) {
	case jsonTrue:
		return "true"
	case jsonFalse:
		return "false"
	case jsonNull:
		return "null"
	case jsonObject, jsonArray, jsonString:
		return s
	case jsonNumber:
		if number {
			return s
		}
	}
	return jquote(s)
}

func jsonSetValue(s string, specs []Value, val string) string {
	if len(specs) == 0 && val == jsonDelete {
		return jsonDelete
	}
	r, ok := jset(jtrim(s), specs, val)
	if !ok {
		return jsonInvalid
	}
	return r
}

// jset is the text s with val stored at the path, or taken out for JSON_DELETE.
// Whatever stands in the way of the path -- a value that is not a container, the
// wrong container, one that jsplit cannot read or that holds nothing but a
// single empty value -- is replaced by an empty one.
// It fails for an index past the end and for deleting what is not there.
func jset(s string, specs []Value, val string) (string, bool) {
	if len(specs) == 0 {
		return jstringValue(val, true), true
	}
	sp := specs[0]
	t := jtype(s)
	var d *jdoc
	if t == jsonArray || t == jsonObject {
		if p, ok := jsplit(s); ok && !(len(p.vals) == 1 && p.vals[0] == "") {
			d = p
		}
	}
	at := -1
	switch sp.kind {
	case KInt:
		if d == nil || d.object {
			d = &jdoc{}
		}
		at = int(sp.ival)
		if at == -1 { // JSON_APPEND
			at = len(d.vals)
		}
		if at < 0 || at > len(d.vals) {
			return "", false
		}
	case KString, KKey:
		if d == nil || !d.object {
			d = &jdoc{object: true}
		}
		for i, k := range d.keys {
			if k == sp.sval {
				at = i
			}
		}
		if at < 0 {
			at = len(d.vals)
		}
	default:
		// A path element of another type changes nothing, but the container it
		// was meant for is written again.
		if d == nil {
			return s, true
		}
		return d.String(), true
	}
	isNew := at == len(d.vals)
	if val == jsonDelete {
		if isNew {
			return "", false
		}
		if len(specs) == 1 {
			if d.object {
				// Every member of that name goes: an earlier one must not come back.
				key := d.keys[at]
				old := *d
				d = &jdoc{object: true}
				for i, k := range old.keys {
					if k != key {
						d.keys = append(d.keys, k)
						d.vals = append(d.vals, old.vals[i])
					}
				}
			} else {
				d.vals = append(d.vals[:at], d.vals[at+1:]...)
			}
			return d.String(), true
		}
	}
	old := ""
	if !isNew {
		old = d.vals[at]
	}
	v, ok := jset(old, specs[1:], val)
	if !ok {
		return "", false
	}
	if isNew {
		d.vals = append(d.vals, v)
		if d.object {
			d.keys = append(d.keys, sp.sval)
		}
	} else {
		d.vals[at] = v
	}
	return d.String(), true
}

// jsonFloatString formats a float as a JSON NUMBER.  This is SL's third float
// text path (D8): the full float32 value at %.6f -- NOT the 7-significant-figure
// (string) cast -- and, like glibc %f, it keeps the sign of -0.0 AND of a tiny
// negative that rounds to zero (verified live 2026-06-20: [1.0e20] ->
// [100000002004087734272.000000], [16777216.0] -> [16777216.000000] (not the G7
// 16777220), [-0.0] and [-1e-7] both -> [-0.000000]).  Infinity and NaN are C's
// inf and nan, which make no JSON number.
func jsonFloatString(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	return strconv.FormatFloat(float64(float32(f)), 'f', 6, 64)
}

// jsonElemString is the text of a list element before it becomes a value.  The
// components of a vector or a rotation are written in full like a float, not to
// the seven digits of a (string) cast.
func jsonElemString(v Value) string {
	switch v.kind {
	case KInt:
		return strconv.FormatInt(int64(v.ival), 10)
	case KFloat:
		return jsonFloatString(v.fval)
	case KString, KKey:
		return v.sval
	case KVector:
		return fmt.Sprintf("<%s, %s, %s>", jsonFloatString(v.vval[0]), jsonFloatString(v.vval[1]), jsonFloatString(v.vval[2]))
	case KRotation:
		return fmt.Sprintf("<%s, %s, %s, %s>", jsonFloatString(v.rval[0]), jsonFloatString(v.rval[1]), jsonFloatString(v.rval[2]), jsonFloatString(v.rval[3]))
	}
	return ""
}

// jelement is the text llList2Json writes for one value.  An integer or a float
// is a number; a string that looks like a number is a string; and a key goes
// between quotes just as it is, neither trimmed nor escaped.
func jelement(v Value) string {
	switch v.kind {
	case KInt, KFloat:
		return jsonElemString(v)
	case KKey:
		return `"` + v.sval + `"`
	}
	return jstringValue(jsonElemString(v), false)
}

// jsonList2Json implements llList2Json: typ is JSON_ARRAY or JSON_OBJECT (any
// other value, an odd element count for an object, or a key that is not a
// string yields JSON_INVALID).
func jsonList2Json(typ string, values []Value) string {
	var parts []string
	switch typ {
	case jsonArray:
		for _, v := range values {
			parts = append(parts, jelement(v))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case jsonObject:
		if len(values)%2 != 0 {
			return jsonInvalid
		}
		for i := 0; i < len(values); i += 2 {
			// Every key must be a string; an integer, float, vector, rotation
			// or key in a key slot makes the whole result JSON_INVALID
			// (measured 2026-12-13, D70).
			if values[i].kind != KString {
				return jsonInvalid
			}
			parts = append(parts, jquote(values[i].sval)+":"+jelement(values[i+1]))
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	return jsonInvalid
}

// jsonNumberValue types a JSON number the way llJson2List does (in-world
// confirmed): a plain integer text becomes an Integer, held to the 32-bit range;
// a number with a decimal point or exponent becomes a Float, read as far as it
// makes sense (1e+ is 1.0).
func jsonNumberValue(text string) Value {
	if !strings.ContainsAny(text, ".eE") {
		i, _ := strconv.ParseInt(text, 10, 32) // out of range: the nearest limit
		return IntVal(int32(i))
	}
	for n := len(text); n > 0; n-- {
		f, err := strconv.ParseFloat(text[:n], 64)
		if err == nil || errors.Is(err, strconv.ErrRange) {
			return FloatVal(f)
		}
	}
	return FloatVal(0)
}

// jlistValue is what llJson2List makes of the text of one value.  Text that is
// no JSON value stays as it is.
func jlistValue(s string) Value {
	switch t := jtype(s); t {
	case jsonNumber:
		return jsonNumberValue(s)
	case jsonString:
		return StringVal(junescape(s[1 : len(s)-1]))
	case jsonTrue, jsonFalse, jsonNull:
		return StringVal(t)
	}
	return StringVal(s)
}

// jsonJson2List implements llJson2List: an array yields its elements, an object
// yields a flat key,value,... list, and anything else a one-element list
// (in-world confirmed: llJson2List("not json") == ["not json"]).
func jsonJson2List(src string) []Value {
	s := jtrim(src)
	if s == "" {
		return []Value{}
	}
	if t := jtype(s); t != jsonArray && t != jsonObject {
		if s == "[" || s == "{" {
			return []Value{StringVal(jsonInvalid)}
		}
		return []Value{jlistValue(s)}
	}
	d, ok := jsplit(s)
	if !ok {
		return []Value{StringVal(jsonInvalid)}
	}
	out := []Value{}
	for i, v := range d.vals {
		if d.object {
			out = append(out, StringVal(d.keys[i]))
		}
		out = append(out, jlistValue(v))
	}
	return out
}
