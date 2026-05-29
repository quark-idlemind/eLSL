package lsl

import (
	"math"
	"math/rand"
	"sort"
	"strings"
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

func LLList2Integer(l List, i Integer) Integer {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return 0
	}
	return AsInteger(l[idx])
}

func LLList2Float(l List, i Integer) Float {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return 0
	}
	return AsFloat(l[idx])
}

func LLList2Vector(l List, i Integer) Vector {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return Vector{}
	}
	return AsVector(l[idx])
}

func LLList2Rot(l List, i Integer) Quaternion {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return Quaternion{S: 1}
	}
	return AsQuaternion(l[idx])
}

func LLList2Key(l List, i Integer) Key {
	idx := lslIdx(i, len(l))
	if idx < 0 || idx >= len(l) {
		return "00000000-0000-0000-0000-000000000000"
	}
	return AsKey(l[idx])
}

func LLList2List(l List, start, end Integer) List {
	n := len(l)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st < 0 || en < st || st >= n {
		return List{}
	}
	if en >= n {
		en = n - 1
	}
	cp := make(List, en-st+1)
	copy(cp, l[st:en+1])
	return cp
}

func LLListReplaceList(dest, src List, start, end Integer) List {
	n := len(dest)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st < 0 {
		st = 0
	}
	if en >= n {
		en = n - 1
	}
	var result List
	result = append(result, dest[:st]...)
	result = append(result, src...)
	if en+1 < n {
		result = append(result, dest[en+1:]...)
	}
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
	if st < 0 || st > en {
		return append(List{}, l...)
	}
	if en >= n {
		en = n - 1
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

func LLDumpList2String(l List, sep String) String {
	parts := make([]string, len(l))
	for i, v := range l {
		parts[i] = string(AsString(v))
	}
	return String(strings.Join(parts, string(sep)))
}

func LLList2CSV(l List) String {
	parts := make([]string, len(l))
	for i, v := range l {
		parts[i] = string(AsString(v))
	}
	return String(strings.Join(parts, ", "))
}

func LLCSV2List(s String) List {
	parts := strings.Split(string(s), ",")
	vals := make(List, len(parts))
	for i, p := range parts {
		vals[i] = String(strings.TrimSpace(p))
	}
	return vals
}

func LLParseString2List(s String, seps, spacers List) List {
	result := []string{string(s)}
	for _, sep := range seps {
		sepStr := string(AsString(sep))
		if sepStr == "" {
			continue
		}
		var next []string
		for _, part := range result {
			next = append(next, strings.Split(part, sepStr)...)
		}
		result = next
	}
	vals := make(List, 0, len(result))
	for _, r := range result {
		if r != "" {
			vals = append(vals, String(r))
		}
	}
	return vals
}

func LLParseStringKeepNulls(s String, seps, spacers List) List {
	result := []string{string(s)}
	for _, sep := range seps {
		sepStr := string(AsString(sep))
		if sepStr == "" {
			continue
		}
		var next []string
		for _, part := range result {
			next = append(next, strings.Split(part, sepStr)...)
		}
		result = next
	}
	vals := make(List, len(result))
	for i, r := range result {
		vals[i] = String(r)
	}
	return vals
}

func LLListSort(l List, stride, ascending Integer) List {
	cp := make(List, len(l))
	copy(cp, l)
	s := int(stride)
	if s < 1 {
		s = 1
	}
	nChunks := len(cp) / s
	chunks := make([]List, nChunks)
	for i := range chunks {
		chunks[i] = cp[i*s : (i+1)*s]
	}
	asc := ascending != 0
	sort.SliceStable(chunks, func(i, j int) bool {
		a, b := chunks[i][0], chunks[j][0]
		var less bool
		switch ax := a.(type) {
		case Integer:
			less = ax < AsInteger(b)
		case Float:
			less = ax < AsFloat(b)
		default:
			less = string(AsString(a)) < string(AsString(b))
		}
		if asc {
			return less
		}
		return !less
	})
	out := make(List, 0, len(cp))
	for _, chunk := range chunks {
		out = append(out, chunk...)
	}
	return out
}

func LLListRandomize(l List, stride Integer) List {
	cp := make(List, len(l))
	copy(cp, l)
	rand.Shuffle(len(cp), func(i, j int) { cp[i], cp[j] = cp[j], cp[i] })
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
