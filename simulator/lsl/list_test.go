package lsl

import (
	"math"
	"testing"
)

// TestCSVNonFiniteSpelling locks in D3: llList2CSV ALONE spells non-finite floats
// in glibc form (inf/-inf and sign-aware nan/-nan), while llDumpList2String and
// the (string)list cast keep the words Infinity/-Infinity/NaN.  Verified live
// 2026-06-20 (explore/exp-d3-verify*.lsl) -- see ../../explore/lslsim-divergences.md D3.
func TestCSVNonFiniteSpelling(t *testing.T) {
	inf := Float(math.Inf(1))
	ninf := Float(math.Inf(-1))
	nan := Float(math.NaN())                     // sign bit clear
	nnan := Float(math.Copysign(math.NaN(), -1)) // sign bit set

	// llList2CSV: glibc forms, NaN sign bit observable.
	if got := string(LLList2CSV(List{inf, ninf, nan})); got != "inf, -inf, nan" {
		t.Errorf("LLList2CSV([inf,-inf,nan]) = %q, want %q", got, "inf, -inf, nan")
	}
	if got := string(LLList2CSV(List{nnan})); got != "-nan" {
		t.Errorf("LLList2CSV([-nan]) = %q, want %q", got, "-nan")
	}
	// llSqrt(-1) is a domain error -> sign-set NaN -> "-nan" through CSV.
	if got := string(LLList2CSV(List{LLSqrt(-1)})); got != "-nan" {
		t.Errorf("LLList2CSV([llSqrt(-1)]) = %q, want %q", got, "-nan")
	}
	// (float)"-nan" sets the sign bit; (float)"nan" leaves it clear.
	if got := string(LLList2CSV(List{Float(ParseLSLFloat("-nan"))})); got != "-nan" {
		t.Errorf(`LLList2CSV([(float)"-nan"]) = %q, want %q`, got, "-nan")
	}
	if got := string(LLList2CSV(List{Float(ParseLSLFloat("nan"))})); got != "nan" {
		t.Errorf(`LLList2CSV([(float)"nan"]) = %q, want %q`, got, "nan")
	}

	// The glibc spelling reaches INSIDE vector/rotation components too (verified
	// live: CSV[<inf,-inf,nan>] -> "<inf, -inf, nan>"), sign-aware, with finite
	// components in the 6-decimal list form.
	if got := string(LLList2CSV(List{Vector{inf, ninf, nan}})); got != "<inf, -inf, nan>" {
		t.Errorf("LLList2CSV([<inf,-inf,nan>]) = %q, want %q", got, "<inf, -inf, nan>")
	}
	if got := string(LLList2CSV(List{Vector{nnan, LLSqrt(-1), 1.5}})); got != "<-nan, -nan, 1.500000>" {
		t.Errorf("LLList2CSV([<-nan,sqrt(-1),1.5>]) = %q, want %q", got, "<-nan, -nan, 1.500000>")
	}
	if got := string(LLList2CSV(List{Quaternion{inf, ninf, nan, nnan}})); got != "<inf, -inf, nan, -nan>" {
		t.Errorf("LLList2CSV([<inf,-inf,nan,-nan>]) = %q, want %q", got, "<inf, -inf, nan, -nan>")
	}

	// llDumpList2String and (string)list cast keep the WORDS (sign normalized),
	// including inside vectors.
	if got := string(LLDumpList2String(List{inf, ninf, nan}, ", ")); got != "Infinity, -Infinity, NaN" {
		t.Errorf("LLDumpList2String([inf,-inf,nan]) = %q, want %q", got, "Infinity, -Infinity, NaN")
	}
	if got := string(LLDumpList2String(List{Vector{inf, ninf, nan}}, "|")); got != "<Infinity, -Infinity, NaN>" {
		t.Errorf("LLDumpList2String([<inf,-inf,nan>]) = %q, want %q", got, "<Infinity, -Infinity, NaN>")
	}
	if got := string(AsString(nnan)); got != "NaN" {
		t.Errorf("AsString(-nan) = %q, want %q", got, "NaN")
	}
}

// TestList2X_conversionMatrix checks SL's strict element-conversion rules,
// ground-truthed in-world (see ../Fix-Plan.md item 2.10): types do not
// convert freely except for the documented numeric/string-prefix-parse cases.
func TestList2X_conversionMatrix(t *testing.T) {
	if got := LLList2Key(List{}, 0); got != "" {
		t.Errorf("LLList2Key([], 0) = %q, want \"\"", got)
	}
	if got := LLList2Key(List{Integer(5)}, 0); got != "" {
		t.Errorf("LLList2Key([5], 0) = %q, want \"\"", got)
	}
	if got := LLList2Vector(List{String("<1,2,3>")}, 0); got != (Vector{}) {
		t.Errorf("LLList2Vector([\"<1,2,3>\"], 0) = %v, want zero vector", got)
	}
	if got := LLList2Rot(List{String("<1,2,3,4>")}, 0); got != (Quaternion{S: 1}) {
		t.Errorf("LLList2Rot([\"<1,2,3,4>\"], 0) = %v, want <0,0,0,1>", got)
	}
	if got := LLList2Integer(List{String("12abc")}, 0); got != 12 {
		t.Errorf("LLList2Integer([\"12abc\"], 0) = %d, want 12", got)
	}
	if got := LLList2Float(List{String("3.5x")}, 0); got != 3.5 {
		t.Errorf("LLList2Float([\"3.5x\"], 0) = %v, want 3.5", got)
	}
	if got := LLList2String(List{Vector{1, 2, 3}}, 0); got != "<1.000000, 2.000000, 3.000000>" {
		t.Errorf("LLList2String([<1,2,3>], 0) = %q, want \"<1.000000, 2.000000, 3.000000>\"", got)
	}
}

// TestInvertedRanges_list checks SL's start>end "exclusion" range semantics
// for llList2List/llDeleteSubList, ground-truthed in-world (see
// ../Fix-Plan.md item 2.11).
func TestInvertedRanges_list(t *testing.T) {
	src := List{Integer(0), Integer(1), Integer(2), Integer(3), Integer(4), Integer(5)}
	got := LLList2List(src, 4, 1)
	want := List{Integer(0), Integer(1), Integer(4), Integer(5)}
	if !equalLists(got, want) {
		t.Errorf("LLList2List(0..5, 4, 1) = %v, want %v", got, want)
	}
	got = LLDeleteSubList(src, 4, 1)
	want = List{Integer(2), Integer(3)}
	if !equalLists(got, want) {
		t.Errorf("LLDeleteSubList(0..5, 4, 1) = %v, want %v", got, want)
	}
}

// TestListReplaceList_edgeCases checks SL's edge-case behavior for
// out-of-range and inverted start/end, ground-truthed in-world (see
// ../Fix-Plan.md item 2.12).
func TestListReplaceList_edgeCases(t *testing.T) {
	dest3 := List{Integer(0), Integer(1), Integer(2)}
	got := LLListReplaceList(dest3, List{Integer(9)}, 5, 6)
	want := List{Integer(0), Integer(1), Integer(2), Integer(9)}
	if !equalLists(got, want) {
		t.Errorf("LLListReplaceList([0,1,2], [9], 5, 6) = %v, want %v", got, want)
	}

	dest4 := List{Integer(0), Integer(1), Integer(2), Integer(3)}
	got = LLListReplaceList(dest4, List{Integer(9)}, 3, 0)
	want = List{Integer(1), Integer(2), Integer(9)}
	if !equalLists(got, want) {
		t.Errorf("LLListReplaceList([0,1,2,3], [9], 3, 0) = %v, want %v", got, want)
	}

	got = LLListReplaceList(dest3, List{Integer(9)}, -7, -5)
	want = List{Integer(0), Integer(1), Integer(2)}
	if !equalLists(got, want) {
		t.Errorf("LLListReplaceList([0,1,2], [9], -7, -5) = %v, want %v", got, want)
	}

	// Cases that distinguished the old (buggy) model from real SL, ground-
	// truthed in-world (sl_bench/verify-listreplace-*):
	dest5 := List{Integer(10), Integer(20), Integer(30), Integer(40), Integer(50)}

	// start past the end with an inverted range keeps the exclusion and
	// appends src (the old code returned dest+src unchanged).
	got = LLListReplaceList(dest5, List{Integer(97), Integer(98)}, 7, 2)
	want = List{Integer(40), Integer(50), Integer(97), Integer(98)}
	if !equalLists(got, want) {
		t.Errorf("LLListReplaceList([10..50], [97,98], 7, 2) = %v, want %v", got, want)
	}

	// start normalizing < 0 discards src and just deletes the range (the old
	// code clamped start to 0 and inserted src).
	got = LLListReplaceList(dest5, List{Integer(97), Integer(98)}, -6, 0)
	want = List{Integer(20), Integer(30), Integer(40), Integer(50)}
	if !equalLists(got, want) {
		t.Errorf("LLListReplaceList([10..50], [97,98], -6, 0) = %v, want %v", got, want)
	}

	// Empty src is exactly llDeleteSubList for every index (the optimizer's
	// rewrite relies on this); here end is before the list start.
	got = LLListReplaceList(dest5, List{}, 0, -6)
	if !equalLists(got, LLDeleteSubList(dest5, 0, -6)) {
		t.Errorf("LLListReplaceList([10..50], [], 0, -6) = %v, want == llDeleteSubList = %v",
			got, LLDeleteSubList(dest5, 0, -6))
	}
}

// TestListSort checks SL's llListSort semantics, ground-truthed in-world
// (see ../Fix-Plan.md item 2.13): stride remainders are kept unchanged,
// type classes do not cross-sort, vectors sort by magnitude, and descending
// reverses the comparison.
func TestListSort(t *testing.T) {
	got := LLListSort(List{Integer(3), Integer(1), Integer(2)}, 2, 1)
	want := List{Integer(3), Integer(1), Integer(2)}
	if !equalLists(got, want) {
		t.Errorf("LLListSort([3,1,2], 2, 1) = %v, want %v (unchanged)", got, want)
	}

	got = LLListSort(List{Vector{10, 0, 0}, Vector{9, 0, 0}}, 1, 1)
	want = List{Vector{9, 0, 0}, Vector{10, 0, 0}}
	if !equalLists(got, want) {
		t.Errorf("LLListSort([<10,0,0>,<9,0,0>], 1, 1) = %v, want %v", got, want)
	}

	got = LLListSort(List{Integer(2), Float(1.9)}, 1, 1)
	want = List{Integer(2), Float(1.9)}
	if !equalLists(got, want) {
		t.Errorf("LLListSort([2, 1.9], 1, 1) = %v, want %v (no cross-type sort)", got, want)
	}

	got = LLListSort(List{Integer(3), Float(0.5), Integer(1)}, 1, 1)
	want = List{Integer(1), Float(0.5), Integer(3)}
	if !equalLists(got, want) {
		t.Errorf("LLListSort([3, 0.5, 1], 1, 1) = %v, want %v", got, want)
	}

	got = LLListSort(List{Integer(1), Integer(3), Integer(2)}, 1, 0)
	want = List{Integer(3), Integer(2), Integer(1)}
	if !equalLists(got, want) {
		t.Errorf("LLListSort([1,3,2], 1, 0) = %v, want %v (descending)", got, want)
	}

	got = LLListSort(List{String("b"), String("A"), String("a")}, 1, 1)
	want = List{String("A"), String("a"), String("b")}
	if !equalLists(got, want) {
		t.Errorf("LLListSort([b,A,a], 1, 1) = %v, want %v (ordinal)", got, want)
	}
}

// TestCSV2List checks SL's llCSV2List angle-bracket protection and
// one-space rule, ground-truthed in-world (see ../Fix-Plan.md item 2.14).
func TestCSV2List(t *testing.T) {
	got := LLCSV2List("<1,2,3>, a")
	want := List{String("<1,2,3>"), String("a")}
	if !equalLists(got, want) {
		t.Errorf("LLCSV2List(\"<1,2,3>, a\") = %v, want %v", got, want)
	}

	got = LLCSV2List(" a , b ")
	want = List{String("a "), String("b ")}
	if !equalLists(got, want) {
		t.Errorf("LLCSV2List(\" a , b \") = %v, want %v", got, want)
	}

	got = LLCSV2List("  a  ,b")
	want = List{String(" a  "), String("b")}
	if !equalLists(got, want) {
		t.Errorf("LLCSV2List(\"  a  ,b\") = %v, want %v", got, want)
	}
}

// TestParseString2List checks SL's spacer handling and empty-part dropping,
// ground-truthed in-world (see ../Fix-Plan.md item 2.15).
func TestParseString2List(t *testing.T) {
	got := LLParseString2List("1+2-3", List{String("+")}, List{String("-")})
	want := List{String("1"), String("2"), String("-"), String("3")}
	if !equalLists(got, want) {
		t.Errorf(`LLParseString2List("1+2-3", ["+"], ["-"]) = %v, want %v`, got, want)
	}

	got = LLParseString2List("aXbXXc", List{String("X")}, List{})
	want = List{String("a"), String("b"), String("c")}
	if !equalLists(got, want) {
		t.Errorf(`LLParseString2List("aXbXXc", ["X"], []) = %v, want %v`, got, want)
	}

	got = LLParseStringKeepNulls("aXbXXc", List{String("X")}, List{})
	want = List{String("a"), String("b"), String(""), String("c")}
	if !equalLists(got, want) {
		t.Errorf(`LLParseStringKeepNulls("aXbXXc", ["X"], []) = %v, want %v`, got, want)
	}
}

func equalLists(a, b List) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestList2ListStrided checks llList2ListStrided's "index is a multiple of
// stride within [start, end]" semantics, including negative-index
// normalization, stride < 1, and the start > end exclusion union (signature
// and the first two examples are from the LSL wiki).
func TestList2ListStrided(t *testing.T) {
	src := List{Integer(0), Integer(1), Integer(2), Integer(3), Integer(4), Integer(5), Integer(6)}

	cases := []struct {
		start, end, stride Integer
		want               List
		desc               string
	}{
		{0, -1, 2, List{Integer(0), Integer(2), Integer(4), Integer(6)}, "wiki example 1"},
		{1, -1, 2, List{Integer(2), Integer(4), Integer(6)}, "wiki example 2: first multiple >= start"},
		{0, -1, 3, List{Integer(0), Integer(3), Integer(6)}, "stride 3"},
		{0, -1, 0, src, "stride < 1 treated as 1"},
		{2, 4, 1, List{Integer(2), Integer(3), Integer(4)}, "stride 1 sub-range"},
		{0, 0, 2, List{Integer(0)}, "single element"},
		{5, 1, 1, List{Integer(0), Integer(1), Integer(2), Integer(3), Integer(4), Integer(5), Integer(6)}, "start>end resets to whole list, stride 1"},
		{5, 1, 2, List{Integer(0), Integer(2), Integer(4), Integer(6)}, "start>end resets to whole list, stride 2"},
	}
	for _, c := range cases {
		got := LLList2ListStrided(src, c.start, c.end, c.stride)
		if !equalLists(got, c.want) {
			t.Errorf("LLList2ListStrided(0..6, %d, %d, %d) = %v, want %v (%s)",
				c.start, c.end, c.stride, got, c.want, c.desc)
		}
	}

	// Negative indices and an empty result for an out-of-range window.
	neg := List{Integer(10), Integer(11), Integer(12), Integer(13)}
	if got := LLList2ListStrided(neg, -4, -1, 2); !equalLists(got, List{Integer(10), Integer(12)}) {
		t.Errorf("negative start: got %v, want [10,12]", got)
	}
	if got := LLList2ListStrided(neg, 2, 1, 0); !equalLists(got, List{Integer(10), Integer(11), Integer(12), Integer(13)}) {
		t.Errorf("inverted range resets to whole list: got %v", got)
	}
}

// TestListSortStrided checks llListSortStrided: chunked sort keyed by the
// element at stride_index, negative key-index wrap, ascending/descending, the
// non-multiple-length passthrough, and equivalence to llListSort at index 0.
func TestListSortStrided(t *testing.T) {
	// stride 2, key index 0 (the record's leading integer key).
	recs := List{Integer(3), Integer(30), Integer(1), Integer(10), Integer(2), Integer(20)}
	got := LLListSortStrided(recs, 2, 0, 1)
	want := List{Integer(1), Integer(10), Integer(2), Integer(20), Integer(3), Integer(30)}
	if !equalLists(got, want) {
		t.Errorf("sort by key 0 asc = %v, want %v", got, want)
	}

	// stride 2, key index 1 (sort by the trailing value column).
	recs2 := List{String("a"), Integer(3), String("b"), Integer(1), String("c"), Integer(2)}
	got = LLListSortStrided(recs2, 2, 1, 1)
	want = List{String("b"), Integer(1), String("c"), Integer(2), String("a"), Integer(3)}
	if !equalLists(got, want) {
		t.Errorf("sort by key 1 asc = %v, want %v", got, want)
	}

	// Negative key index -1 == last element of the chunk (same as index 1 here).
	got = LLListSortStrided(recs2, 2, -1, 1)
	if !equalLists(got, want) {
		t.Errorf("sort by key -1 = %v, want %v", got, want)
	}

	// Descending (ascending != TRUE).
	got = LLListSortStrided(recs, 2, 0, 0)
	want = List{Integer(3), Integer(30), Integer(2), Integer(20), Integer(1), Integer(10)}
	if !equalLists(got, want) {
		t.Errorf("sort by key 0 desc = %v, want %v", got, want)
	}

	// Length not a multiple of stride -> returned unchanged.
	odd := List{Integer(1), Integer(2), Integer(3)}
	if got := LLListSortStrided(odd, 2, 0, 1); !equalLists(got, odd) {
		t.Errorf("non-multiple length: got %v, want unchanged %v", got, odd)
	}

	// Out-of-range key index -> an empty list (measured 2026-12-22).
	if got := LLListSortStrided(recs, 2, 5, 1); !equalLists(got, List{}) {
		t.Errorf("out-of-range key index: got %v, want []", got)
	}

	// stride_index 0 must match llListSort exactly.
	probe := List{Integer(5), Integer(50), Integer(2), Integer(20), Integer(9), Integer(90), Integer(1), Integer(10)}
	if a, b := LLListSortStrided(probe, 2, 0, 1), LLListSort(probe, 2, 1); !equalLists(a, b) {
		t.Errorf("llListSortStrided(.,2,0,1)=%v != llListSort(.,2,1)=%v", a, b)
	}

	// Descending equal-key stability: SL's descending sort behaves like an
	// ascending stable sort followed by a full reversal, so records with EQUAL
	// keys come out in REVERSED input order (explore Round 148, in-world).
	dup := List{
		String("a"), Integer(2), String("a"), Integer(4), String("a"), Integer(5),
		String("b"), Integer(1), String("b"), Integer(3), String("b"), Integer(6),
	}
	// ascending keeps equal-key records in input order.
	gotAsc := LLListSort(dup, 2, 1)
	wantAsc := List{
		String("a"), Integer(2), String("a"), Integer(4), String("a"), Integer(5),
		String("b"), Integer(1), String("b"), Integer(3), String("b"), Integer(6),
	}
	if !equalLists(gotAsc, wantAsc) {
		t.Errorf("equal-key asc = %v, want %v", gotAsc, wantAsc)
	}
	// descending reverses the whole (record) order.
	gotDesc := LLListSort(dup, 2, 0)
	wantDesc := List{
		String("b"), Integer(6), String("b"), Integer(3), String("b"), Integer(1),
		String("a"), Integer(5), String("a"), Integer(4), String("a"), Integer(2),
	}
	if !equalLists(gotDesc, wantDesc) {
		t.Errorf("equal-key desc = %v, want %v", gotDesc, wantDesc)
	}
}

// TestList2ListSlice checks llList2ListSlice (in-world confirmed 2026-06-15):
// the normal case walks rows from start by stride; start>end splits into a
// prefix [0,end] and a suffix [start,len-1]; a negative slice counts from the
// end of its stride.
func TestList2ListSlice(t *testing.T) {
	L := List{Integer(0), Integer(1), Integer(2), Integer(3), Integer(4), Integer(5), Integer(6)}
	cases := []struct {
		start, end, stride, slice Integer
		want                      List
		desc                      string
	}{
		{0, -1, 3, 0, List{Integer(0), Integer(3), Integer(6)}, "col 0"},
		{0, -1, 3, 1, List{Integer(1), Integer(4)}, "col 1 (no row 7)"},
		{0, -1, 3, -1, List{Integer(2), Integer(5)}, "negative slice = end of stride"},
		{1, -1, 2, 0, List{Integer(1), Integer(3), Integer(5)}, "rows step from start"},
		{2, -1, 2, 0, List{Integer(2), Integer(4), Integer(6)}, "start 2"},
		{1, 6, 3, 0, List{Integer(1), Integer(4)}, "explicit end"},
		{5, 1, 2, 0, List{Integer(0), Integer(5)}, "inverted: prefix+suffix"},
		{5, 1, 2, 1, List{Integer(1), Integer(6)}, "inverted col 1"},
		{4, 2, 2, 0, List{Integer(0), Integer(2), Integer(4), Integer(6)}, "inverted covering all"},
		{6, 0, 3, 0, List{Integer(0), Integer(6)}, "inverted single rows"},
		{5, 1, 3, 0, List{Integer(0), Integer(5)}, "inverted stride 3"},
		// D41: sliceIndex >= stride must return empty (not read adjacent elements)
		{0, 3, 1, 1, List{}, "stride=1 slice=1 out of range"},
		{0, 6, 2, 2, List{}, "stride=2 slice=2 out of range"},
	}
	for _, c := range cases {
		got := LLList2ListSlice(L, c.start, c.end, c.stride, c.slice)
		if !equalLists(got, c.want) {
			t.Errorf("LLList2ListSlice(0..6, %d, %d, %d, %d) = %v, want %v (%s)",
				c.start, c.end, c.stride, c.slice, got, c.want, c.desc)
		}
	}
}

// TestLLList2IntegerFloatSaturation locks in D44: an out-of-range (or
// non-finite) float element saturates to INT_MIN like every SL float->int
// conversion, instead of Go's implementation-defined conversion (verified live
// 2026-07-01, sl_bench/verify-sim-review.lsl P3: llList2Integer(
// [3000000000.0], 0) == -2147483648).
func TestLLList2IntegerFloatSaturation(t *testing.T) {
	l := List{Float(3e9), Float(2.9), Float(-2.9), Float(math.Inf(1)), Float(math.NaN())}
	want := []Integer{-2147483648, 2, -2, -2147483648, -2147483648}
	for i, w := range want {
		if got := LLList2Integer(l, Integer(i)); got != w {
			t.Errorf("LLList2Integer(l, %d) = %v, want %v", i, got, w)
		}
	}
}
