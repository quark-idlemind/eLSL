package lsl

import (
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

func LLGetListLength(l List) Integer {
	return Integer(len(l))
}

func LLList2String(l List, i Integer) String {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return ""
	}
	return AsString(l[idx])
}

// LLList2Integer converts the element to Integer.  SL does not convert
// freely between types: Integer/Float numerics convert, String prefix-parses
// (ParseLSLInt), and Key/Vector/Quaternion all yield 0 (probed in-world,
// Fix-Plan.md item 2.10).
func LLList2Integer(l List, i Integer) Integer {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return 0
	}
	switch x := l[idx].(type) {
	case Integer:
		return x
	case Float:
		// Out-of-range floats saturate to INT_MIN like every SL float->int
		// conversion; a raw Go conversion is implementation-defined (verified
		// live 2026-07-01, sl_bench/verify-sim-review.lsl P3:
		// llList2Integer([3000000000.0], 0) == -2147483648).
		return SLFloatToInt(x)
	case String:
		return Integer(ParseLSLInt(string(x)))
	}
	return 0
}

// LLList2Float converts the element to Float; same matrix as LLList2Integer.
func LLList2Float(l List, i Integer) Float {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return 0
	}
	switch x := l[idx].(type) {
	case Integer:
		return Float(x)
	case Float:
		return x
	case String:
		return Float(ParseLSLFloat(string(x)))
	}
	return 0
}

// LLList2Vector returns the element only if it is itself a Vector; everything
// else (including a string like "<1,2,3>", which does NOT parse) yields
// ZERO_VECTOR (probed in-world, Fix-Plan.md item 2.10).
func LLList2Vector(l List, i Integer) Vector {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return Vector{}
	}
	if v, ok := l[idx].(Vector); ok {
		return v
	}
	return Vector{}
}

// LLList2Rot returns the element only if it is itself a Quaternion;
// everything else yields <0,0,0,1> (probed in-world, Fix-Plan.md item 2.10).
func LLList2Rot(l List, i Integer) Quaternion {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return Quaternion{S: 1}
	}
	if q, ok := l[idx].(Quaternion); ok {
		return q
	}
	return Quaternion{S: 1}
}

// LLList2Key returns the element's text only if it is a String or Key;
// everything else (and out-of-range) yields "" -- NOT NULL_KEY (probed
// in-world, Fix-Plan.md item 2.10).
func LLList2Key(l List, i Integer) Key {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return ""
	}
	switch x := l[idx].(type) {
	case String:
		return Key(x)
	case Key:
		return x
	}
	return ""
}

func LLList2List(l List, start, end Integer) List {
	n := len(l)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st > en {
		// Inverted ("exclusion") range: prefix[0..end] + suffix[start..n-1],
		// keeping original order (probed in-world, Fix-Plan.md item 2.11).
		result := List{}
		if pe := en; pe >= 0 {
			if pe >= n {
				pe = n - 1
			}
			result = append(result, l[:pe+1]...)
		}
		if ss := st; ss < n {
			if ss < 0 {
				ss = 0
			}
			result = append(result, l[ss:]...)
		}
		return result
	}
	lo, hi, ok := rangeKeep(st, en, n)
	if !ok {
		return List{}
	}
	cp := make(List, hi-lo+1)
	copy(cp, l[lo:hi+1])
	return cp
}

// LLList2ListStrided returns the elements of src whose flat index is a multiple
// of stride and lies within the inclusive range [start, end].  start and end
// are negative-normalized like LLList2List; a stride of 0 is treated as 1 and a
// negative stride as its magnitude.  When start > end the range is reset to the whole list -- NOT an exclusion union as
// the wiki's prose implies (ground-truthed in-world 2026-06-15:
// llList2ListStrided([0..6], 5, 1, 1) == [0..6] and (..., 5, 1, 2) ==
// [0,2,4,6]).  (LSL wiki examples: llList2ListStrided([0..6], 0, -1, 2) ==
// [0,2,4,6]; llList2ListStrided([0..6], 1, -1, 2) == [2,4,6].)
func LLList2ListStrided(src List, start, end, stride Integer) List {
	n := len(src)
	step := int(stride)
	if step < 0 {
		// A negative stride steps as its magnitude does: stride -2 of seven
		// elements is 1,3,5,7 (measured 2026-12-13, audit finding K2, D68).
		step = -step
	}
	if step < 1 {
		step = 1
	}
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st > en {
		st, en = 0, n-1 // inverted range -> whole list
	}
	if st < 0 {
		st = 0
	}
	if en > n-1 {
		en = n - 1
	}
	result := List{}
	i := st
	if r := i % step; r != 0 { // advance to the first multiple of step >= st
		i += step - r
	}
	for ; i <= en; i += step {
		result = append(result, src[i])
	}
	return result
}

// LLList2ListSlice returns the sliceIndex'th element of each stride-wide row in
// src.  Rows step by stride; the normal case (start <= end) walks rows from
// start_norm while the row start is <= end_norm.  When start > end the range
// splits into a prefix (rows from index 0 while <= end_norm) and a suffix (rows
// from start_norm to the end of the list) -- NOT the whole-list reset that
// llList2ListStrided uses (in-world confirmed 2026-06-15:
// llList2ListSlice([0..6], 5, 1, 2, 0) == [0,5]).  start/end are
// negative-normalized; stride < 1 is treated as 1; a negative sliceIndex counts
// from the end of its stride.  A row contributes src[rowStart+offset] only when
// that index is in range.
func LLList2ListSlice(src List, start, end, stride, sliceIndex Integer) List {
	n := len(src)
	step := int(stride)
	if step < 1 {
		step = 1
	}
	off := int(sliceIndex)
	if off < 0 {
		off += step
	}
	if off < 0 || off >= step {
		return List{} // sliceIndex out of range for stride: empty result
	}
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	result := List{}
	emit := func(rowStart, last int) {
		for r := rowStart; r <= last; r += step {
			if idx := r + off; idx >= 0 && idx < n {
				result = append(result, src[idx])
			}
		}
	}
	if st > en {
		emit(0, en)   // prefix: rows from the front through end
		emit(st, n-1) // suffix: rows from start through the back
	} else {
		if st < 0 {
			st = 0
		}
		if en > n-1 {
			en = n - 1
		}
		emit(st, en)
	}
	return result
}

// LLListReplaceList implements SL's edge-case behavior for out-of-range and
// inverted start/end (probed in-world, Fix-Plan.md item 2.12):
//
//  1. end still negative after wrapping -> dest unchanged, src dropped.
//  2. start >= len(dest) -> append src (end ignored).
//  3. start > end (inverted, in range) -> dest[end+1..start-1] + src.
//  4. normal -> dest[0..start-1] + src + dest[end+1..], clamping start >= 0
//     and end <= len(dest)-1 (the start<0-but-end>=0 combination is UNPROBED;
//     this clamp is the conservative guess).
//
// LLListReplaceList replaces the slice [start,end] of dest with src.  The edge
// behavior is in-world-validated (sl_bench/verify-listreplace-*): each index is
// normalized once (a single +len for negatives, leaving it possibly still <0 or
// >=len), the range deletes exactly as llDeleteSubList does, and src is spliced
// at the deletion point -- but src is DISCARDED when start is more negative than
// -len (normalizes < 0).  With an empty src this reduces to LLDeleteSubList for
// every index, which the optimizer's llListReplaceList->llDeleteSubList rewrite
// relies on.
func LLListReplaceList(dest, src List, start, end Integer) List {
	n := len(dest)
	s := lslIdx(start, n)
	e := lslIdx(end, n)
	clamp := func(i int) int {
		if i < 0 {
			return 0
		}
		if i > n {
			return n
		}
		return i
	}
	dropSrc := s < 0 // start before the list start: src is discarded
	var result List
	if s > e {
		// Inverted range: keep the middle [e+1 .. s-1], then src.
		result = append(result, dest[clamp(e+1):clamp(s)]...)
		if !dropSrc {
			result = append(result, src...)
		}
		return result
	}
	// Forward range: prefix [0 .. s-1] + src + suffix [e+1 .. ].
	result = append(result, dest[:clamp(s)]...)
	if !dropSrc {
		result = append(result, src...)
	}
	result = append(result, dest[clamp(e+1):]...)
	return result
}

func LLListInsertList(dest, src List, pos Integer) List {
	n := len(dest)
	p := int(pos)
	if p < 0 {
		p = n + p
	}
	if p < 0 {
		p = 0
	}
	if p > n {
		p = n
	}
	var result List
	result = append(result, dest[:p]...)
	result = append(result, src...)
	result = append(result, dest[p:]...)
	return result
}

func LLDeleteSubList(l List, start, end Integer) List {
	n := len(l)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st > en {
		// Inverted ("exclusion") range: deleting prefix[0..end]+suffix[start..]
		// keeps the complement [end+1..start-1] (probed in-world,
		// Fix-Plan.md item 2.11).
		lo, hi := en+1, st-1
		if lo < 0 {
			lo = 0
		}
		if hi >= n {
			hi = n - 1
		}
		if lo > hi || lo >= n || hi < 0 {
			return List{}
		}
		cp := make(List, hi-lo+1)
		copy(cp, l[lo:hi+1])
		return cp
	}
	if st < 0 {
		st = 0
	}
	if en >= n {
		en = n - 1
	}
	if st > en {
		return append(List{}, l...)
	}
	var result List
	result = append(result, l[:st]...)
	if en+1 < n {
		result = append(result, l[en+1:]...)
	}
	return result
}

func LLListFindList(haystack, needle List) Integer {
	if len(needle) == 0 {
		return 0
	}
	for i := 0; i <= len(haystack)-len(needle); i++ {
		match := true
		for j, v := range needle {
			if !lslEqual(haystack[i+j], v) {
				match = false
				break
			}
		}
		if match {
			return Integer(i)
		}
	}
	return -1
}

// listMatchesAt reports whether test occurs contiguously (type-sensitively)
// in src starting at flat index i.
func listMatchesAt(src, test List, i int) bool {
	if i < 0 || i+len(test) > len(src) {
		return false
	}
	for j, v := range test {
		if !lslEqual(src[i+j], v) {
			return false
		}
	}
	return true
}

// LLListFindStrided returns the FLAT index of the first contiguous,
// type-sensitive match of test in src, checking only the flat positions
// start, start+stride, start+2*stride, ... that are <= end.  start and end
// are negative-normalized like LLList2List (end inclusive); start > end (or
// an empty test) returns 0 if test is empty, else -1 if not found.  An empty
// test always matches at index 0 (probed in-world, 2026-06-11).
func LLListFindStrided(src, test List, start, end, stride Integer) Integer {
	if len(test) == 0 {
		return 0
	}
	n := len(src)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st < 0 {
		st = 0
	}
	if en > n-1 {
		en = n - 1
	}
	if st > en {
		return -1
	}
	step := int(stride)
	if step < 1 {
		step = 1
	}
	for i := st; i <= en; i += step {
		if listMatchesAt(src, test, i) {
			return Integer(i)
		}
	}
	return -1
}

// LLListFindListNext returns the flat index of the instance-th contiguous,
// type-sensitive match of test in src (0 = first match, -1 = last, ...).  An
// empty test matches at index 0.  Returns -1 if test is not found.  For an
// out-of-range instance (positive or negative), returns len(src) if the last
// match starts at index len(src)-1, else -1 (D34: probed in-world 2026-06-29;
// the rule is symmetric for both positive and negative OOB).
func LLListFindListNext(src, test List, instance Integer) Integer {
	if len(test) == 0 {
		return 0
	}
	var matches []int
	for i := 0; i <= len(src)-len(test); i++ {
		if listMatchesAt(src, test, i) {
			matches = append(matches, i)
		}
	}
	if len(matches) == 0 {
		return -1
	}
	idx := int(instance)
	if idx < 0 {
		idx += len(matches)
	}
	if idx < 0 || idx >= len(matches) {
		// Out-of-range: returns len(src) when the last match exhausted the
		// scan (starts at the final position len(src)-1), else -1.
		if matches[len(matches)-1] == len(src)-1 {
			return Integer(len(src))
		}
		return -1
	}
	return Integer(matches[idx])
}

// dumpFloatString formats a float for llDumpList2String, which strips the sign
// of ANY all-zero float -- even a genuine -0.0 (D6, NegZeroStrip; verified live
// 2026-06-20: llDumpList2String([-0.0]) == "0.000000", whereas the (string)list
// cast and llList2String keep it).  Non-finite floats use the words (D3).
func dumpFloatString(f Float) string {
	return FormatFloatPrecZ(float64(f), 6, NegZeroStrip)
}

func LLDumpList2String(l List, sep String) String {
	parts := make([]string, len(l))
	for i, v := range l {
		// Float/vector/rotation components use the strip-all negative-zero rule
		// (above); other element kinds defer to AsString.
		switch x := v.(type) {
		case Float:
			parts[i] = dumpFloatString(x)
		case Vector:
			parts[i] = "<" + dumpFloatString(x.X) + ", " + dumpFloatString(x.Y) + ", " + dumpFloatString(x.Z) + ">"
		case Quaternion:
			parts[i] = "<" + dumpFloatString(x.X) + ", " + dumpFloatString(x.Y) + ", " + dumpFloatString(x.Z) + ", " + dumpFloatString(x.S) + ">"
		default:
			parts[i] = string(AsString(v))
		}
	}
	return String(strings.Join(parts, string(sep)))
}

// csvFloatString formats a float for llList2CSV, which behaves like glibc
// printf("%f") for every float.  Unlike every other list/string path (bare
// (string), (string)list cast, llDumpList2String -- all of which spell non-finite
// floats with the words Infinity/-Infinity/NaN), llList2CSV emits the glibc forms
// inf/-inf/nan, with the leading '-' on nan following the IEEE sign bit (D3,
// verified live: (float)"nan" -> "nan", (float)"-nan" and llSqrt(-1) -> "-nan").
// Finite values use the 6-decimal list form, and -- like glibc %f -- show a '-'
// for ANY negative that rounds to zero, including a genuine -0.0 (D6,
// NegZeroSign: CSV[-0.0] and CSV[-1e-7] are both "-0.000000").
func csvFloatString(f Float) string {
	d := float64(f)
	switch {
	case math.IsInf(d, 1):
		return "inf"
	case math.IsInf(d, -1):
		return "-inf"
	case math.IsNaN(d):
		if math.Signbit(d) {
			return "-nan"
		}
		return "nan"
	}
	// llList2CSV goes through the C library's %f, NOT Mono's float.ToString:
	// a finite float prints as the PLAIN 6-decimal rendering of its float32
	// value with no 7-significant-digit truncation (D47; found by slfuzz seed
	// 12 on 2026-07-09: real SL CSV shows -102.474976 where the G7 form would
	// be -102.475000).  This is the same glibc path that gives CSV its
	// inf/-inf/nan spellings above.
	return strconv.FormatFloat(d, 'f', 6, 64)
}

func LLList2CSV(l List) String {
	parts := make([]string, len(l))
	for i, v := range l {
		// llList2CSV applies the glibc non-finite spelling to EVERY float
		// component, scalars and vector/rotation components alike (verified live
		// 2026-06-20: CSV[<inf,-inf,nan>] -> "<inf, -inf, nan>",
		// CSV[<-nan,llSqrt(-1),1.5>] -> "<-nan, -nan, 1.500000>").  Finite
		// components keep the 6-decimal list form.  Every other path (bare
		// (string), (string)list cast, llDumpList2String) uses the words.
		switch x := v.(type) {
		case Float:
			parts[i] = csvFloatString(x)
		case Vector:
			parts[i] = "<" + csvFloatString(x.X) + ", " + csvFloatString(x.Y) + ", " + csvFloatString(x.Z) + ">"
		case Quaternion:
			parts[i] = "<" + csvFloatString(x.X) + ", " + csvFloatString(x.Y) + ", " + csvFloatString(x.Z) + ", " + csvFloatString(x.S) + ">"
		default:
			parts[i] = string(AsString(v))
		}
	}
	return String(strings.Join(parts, ", "))
}

// LLCSV2List splits on commas that are not nested inside angle brackets
// (so a vector/rotation literal like "<1,2,3>" stays a single element), then
// strips at most one leading space from each element -- trailing whitespace
// and any extra leading whitespace is kept (probed in-world, Fix-Plan.md
// item 2.14).
func LLCSV2List(s String) List {
	str := string(s)
	var parts []string
	depth := 0
	last := 0
	for i, c := range str {
		switch c {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, str[last:i])
				last = i + 1
			}
		}
	}
	parts = append(parts, str[last:])

	vals := make(List, len(parts))
	for i, p := range parts {
		vals[i] = String(strings.TrimPrefix(p, " "))
	}
	return vals
}

// parseStringList implements the shared scan for llParseString2List and
// llParseStringKeepNulls (probed in-world, Fix-Plan.md item 2.15): a single
// left-to-right scan over s, testing each separator (in list order) then
// each spacer (in list order) at every position.  The first match wins;
// separators are discarded, spacers are emitted as their own element.  Only
// the first 8 non-empty separators and first 8 non-empty spacers are used.
// llParseString2List drops empty parts; llParseStringKeepNulls keeps them
// (spacer elements are never empty since empty spacers are ignored).
func parseStringList(s String, seps, spacers List, keepNulls bool) List {
	str := string(s)

	var sepStrs, spacerStrs []string
	for _, sep := range seps {
		if len(sepStrs) >= 8 {
			break
		}
		if ss := string(AsString(sep)); ss != "" {
			sepStrs = append(sepStrs, ss)
		}
	}
	for _, sp := range spacers {
		if len(spacerStrs) >= 8 {
			break
		}
		if ss := string(AsString(sp)); ss != "" {
			spacerStrs = append(spacerStrs, ss)
		}
	}

	var vals List
	tokenStart := 0
	for i := 0; i < len(str); {
		rest := str[i:]
		matched := false
		for _, sep := range sepStrs {
			if strings.HasPrefix(rest, sep) {
				vals = append(vals, String(str[tokenStart:i]))
				i += len(sep)
				tokenStart = i
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		for _, sp := range spacerStrs {
			if strings.HasPrefix(rest, sp) {
				vals = append(vals, String(str[tokenStart:i]), String(sp))
				i += len(sp)
				tokenStart = i
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		_, size := utf8.DecodeRuneInString(rest)
		i += size
	}
	vals = append(vals, String(str[tokenStart:]))

	if keepNulls {
		return vals
	}
	out := make(List, 0, len(vals))
	for _, v := range vals {
		if v.(String) != "" {
			out = append(out, v)
		}
	}
	return out
}

func LLParseString2List(s String, seps, spacers List) List {
	return parseStringList(s, seps, spacers, false)
}

func LLParseStringKeepNulls(s String, seps, spacers List) List {
	return parseStringList(s, seps, spacers, true)
}

// listTypeClass groups elements for llListSort: only elements whose head
// class matches are reordered relative to each other (probed in-world,
// Fix-Plan.md item 2.13 -- e.g. llListSort([2, 1.9], 1, 1) == [2, 1.9]
// because Integer and Float are separate classes).
func listTypeClass(v any) int {
	switch v.(type) {
	case Integer:
		return 0
	case Float:
		return 1
	case String:
		return 2
	case Vector:
		return 3
	case Key:
		return 4
	case Quaternion:
		return 5
	case List:
		return 6
	}
	return -1
}

// listLess compares two head elements of the same type class for ascending
// order (probed in-world, Fix-Plan.md item 2.13).  Quaternion and List
// classes are left in their original relative order: rotation ordering is
// UNPROBED and lists-of-lists were not probed either.
func listLess(class int, a, b any) bool {
	switch class {
	case 0:
		return a.(Integer) < b.(Integer)
	case 1:
		return a.(Float) < b.(Float)
	case 2:
		return string(a.(String)) < string(b.(String))
	case 3:
		return LLVecMag(a.(Vector)) < LLVecMag(b.(Vector))
	case 4:
		// Key ordering is UNPROBED; assume ordinal string comparison.
		return string(a.(Key)) < string(b.(Key))
	}
	return false
}

// LLListSort sorts l in chunks of size stride, grouping chunks by the type
// class of their first element and sorting only within each class (probed
// in-world, Fix-Plan.md item 2.13).  If len(l) is not a multiple of stride,
// l is returned unchanged (the prior implementation silently dropped the
// remainder).
func LLListSort(l List, stride, ascending Integer) List {
	s := int(stride)
	if s < 1 {
		s = 1
	}
	if len(l)%s != 0 {
		return append(List{}, l...)
	}
	return sortStrided(l, s, 0, ascending != 0)
}

// LLListSortStrided sorts l in chunks of size stride, keyed by the element at
// position strideIndex within each chunk (0-based; negative wraps within the
// stride, -1 = last element of the chunk).  Like LLListSort it groups chunks by
// the type class of the key element and sorts only within each class.  If
// len(l) is not a multiple of stride, or strideIndex is out of range for the
// stride, l is returned unchanged.  (Signature from the LSL wiki:
// llListSortStrided(list src, integer stride, integer stride_index,
// integer ascending); with strideIndex 0 this is identical to llListSort.)
//
// Note: SL documents llListSortStrided as an unstable O(N^2) sort, whereas this
// implementation reuses LLListSort's stable within-class ordering.  The two
// differ only in the relative order of chunks with equal keys, which scripts
// are not expected to depend on; the homogeneous-key case is exact.
func LLListSortStrided(l List, stride, strideIndex, ascending Integer) List {
	s := int(stride)
	if s < 1 {
		s = 1
	}
	if len(l)%s != 0 {
		return append(List{}, l...)
	}
	ki := int(strideIndex)
	if ki < 0 {
		ki += s // negative index counts back from the end of the chunk
	}
	if ki < 0 || ki >= s {
		return append(List{}, l...)
	}
	return sortStrided(l, s, ki, ascending != 0)
}

// sortStrided sorts l in chunks of size s, using the element at position
// keyIndex within each chunk as the sort key.  Chunks are grouped by the type
// class of their key element and only sorted within each class (probed
// in-world for llListSort, Fix-Plan.md item 2.13); Quaternion/List/unknown key
// classes are left in their original relative positions.  Callers guarantee
// s >= 1, len(l) is a multiple of s, and 0 <= keyIndex < s.
func sortStrided(l List, s, keyIndex int, asc bool) List {
	nChunks := len(l) / s
	chunks := make([]List, nChunks)
	for i := range chunks {
		chunks[i] = l[i*s : (i+1)*s]
	}

	// Group chunk indices by the type class of their key element.
	groups := map[int][]int{}
	for i, chunk := range chunks {
		class := listTypeClass(chunk[keyIndex])
		groups[class] = append(groups[class], i)
	}

	out := make([]List, nChunks)
	copy(out, chunks)
	for class, indices := range groups {
		if class == 5 || class == 6 || class == -1 || len(indices) < 2 {
			// Quaternion/List/unknown classes: leave unsorted within class.
			continue
		}
		group := make([]List, len(indices))
		for i, idx := range indices {
			group[i] = chunks[idx]
		}
		sort.SliceStable(group, func(i, j int) bool {
			return listLess(class, group[i][keyIndex], group[j][keyIndex])
		})
		if !asc {
			// SL's descending llListSort behaves like an ascending stable sort
			// followed by a full reversal, so records with EQUAL keys come out
			// in reversed input order (explore Round 148, strided probe). A
			// reversed comparator would instead keep equal-key records in input
			// order, which diverges from SL.  Reversing the already-ascending
			// group reproduces SL's order; for records with distinct keys this
			// is byte-identical to the reversed-comparator result.
			for i, j := 0, len(group)-1; i < j; i, j = i+1, j-1 {
				group[i], group[j] = group[j], group[i]
			}
		}
		for i, idx := range indices {
			out[idx] = group[i]
		}
	}

	result := make(List, 0, len(l))
	for _, chunk := range out {
		result = append(result, chunk...)
	}
	return result
}

// LLListRandomize shuffles l in stride-sized chunks, keeping each chunk's
// elements together (the prior implementation ignored stride entirely).
func LLListRandomize(l List, stride Integer) List {
	s := int(stride)
	if s < 1 {
		s = 1
	}
	if len(l)%s != 0 {
		return append(List{}, l...)
	}
	nChunks := len(l) / s
	order := make([]int, nChunks)
	for i := range order {
		order[i] = i
	}
	rand.Shuffle(nChunks, func(i, j int) { order[i], order[j] = order[j], order[i] })
	cp := make(List, 0, len(l))
	for _, idx := range order {
		cp = append(cp, l[idx*s:(idx+1)*s]...)
	}
	return cp
}

func LLListStatistics(op Integer, l List) Float {
	// Collect the numeric (integer/float) entries; non-numeric entries are
	// ignored, matching LSL.
	var nums []float64
	for _, e := range l {
		switch v := e.(type) {
		case Integer:
			nums = append(nums, float64(v))
		case Float:
			nums = append(nums, float64(v))
		}
	}
	n := len(nums)
	if n == 0 {
		return 0
	}
	switch op {
	case 8: // LIST_STAT_NUM_COUNT
		return Float(n)
	case 6: // LIST_STAT_SUM
		s := 0.0
		for _, x := range nums {
			s += x
		}
		return Float(s)
	case 7: // LIST_STAT_SUM_SQUARES
		s := 0.0
		for _, x := range nums {
			s += x * x
		}
		return Float(s)
	case 3: // LIST_STAT_MEAN
		s := 0.0
		for _, x := range nums {
			s += x
		}
		return Float(s / float64(n))
	case 1: // LIST_STAT_MIN
		m := nums[0]
		for _, x := range nums {
			if x < m {
				m = x
			}
		}
		return Float(m)
	case 2: // LIST_STAT_MAX
		m := nums[0]
		for _, x := range nums {
			if x > m {
				m = x
			}
		}
		return Float(m)
	case 0: // LIST_STAT_RANGE
		mn, mx := nums[0], nums[0]
		for _, x := range nums {
			if x < mn {
				mn = x
			}
			if x > mx {
				mx = x
			}
		}
		return Float(mx - mn)
	case 4: // LIST_STAT_MEDIAN
		sorted := append([]float64(nil), nums...)
		sort.Float64s(sorted)
		if n%2 == 1 {
			return Float(sorted[n/2])
		}
		return Float((sorted[n/2-1] + sorted[n/2]) / 2.0)
	case 5: // LIST_STAT_STD_DEV
		if n < 2 {
			return 0
		}
		mean := 0.0
		for _, x := range nums {
			mean += x
		}
		mean /= float64(n)
		ss := 0.0
		for _, x := range nums {
			d := x - mean
			ss += d * d
		}
		return Float(math.Sqrt(ss / float64(n-1))) // sample std dev (n-1)
	case 9: // LIST_STAT_GEOMETRIC_MEAN
		prod := 1.0
		for _, x := range nums {
			prod *= x
		}
		return Float(math.Pow(prod, 1.0/float64(n)))
	}
	return 0
}

func LLGetListEntryType(l List, i Integer) Integer {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return 0 // TYPE_INVALID
	}
	switch l[idx].(type) {
	case Integer:
		return 1 // TYPE_INTEGER
	case Float:
		return 2 // TYPE_FLOAT
	case String:
		return 3 // TYPE_STRING
	case Key:
		return 4 // TYPE_KEY
	case Vector:
		return 5 // TYPE_VECTOR
	case Quaternion:
		return 6 // TYPE_ROTATION
	case List:
		return 7 // TYPE_LIST
	}
	return 0
}

// lslEqual reports whether two LSL typed values are equal.
func lslEqual(a, b any) bool {
	switch ax := a.(type) {
	case Integer:
		bx, ok := b.(Integer)
		return ok && ax == bx
	case Float:
		bx, ok := b.(Float)
		return ok && ax == bx
	case String:
		bx, ok := b.(String)
		return ok && ax == bx
	case Key:
		bx, ok := b.(Key)
		return ok && ax == bx
	case Vector:
		bx, ok := b.(Vector)
		return ok && ax == bx
	case Quaternion:
		bx, ok := b.(Quaternion)
		return ok && ax == bx
	}
	return false
}
