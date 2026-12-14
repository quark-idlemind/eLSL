package script

import (
	"fmt"
	"path/filepath"
)

// #pragma bounds-check -- run-time index checking for struct arrays (C120).
//
// A struct array is one flat list, N entries per element, and an index that is
// out of range is not caught by anything: a read past the end gives the zero
// value, and a FIELD WRITE past the end is an llListReplaceList past the end of
// the list, which appends the one value and breaks the stride for every element
// after it.  Checking costs a call per access, so it is a debugging aid and off
// by default; without the pragma nothing in this file runs and the emitted code
// is what it always was.
//
// Under the pragma every single-element access of a struct array goes through
// one of two generated helpers, each emitted once per script and only when used:
//
//	list __struct_get__(list a, integer k, integer n, string w)
//	list __struct_set__(list a, list v, integer k, integer n, integer f, integer m, string w)
//
// get returns element k (its n entries), or [] after reporting when k is out of
// range; a field read takes llList2X of that sublist, so an out-of-range read
// gives the field type's zero value exactly as it did unchecked.  set replaces
// the m entries at offset f of element k by v, or reports and returns a
// unchanged -- the write is skipped.
//
// The valid range is 0 <= k < $len(arr).  A negative index is reported even
// when it is within -$len(arr), where unchecked it names an element counted
// from the end: the usual way to get one is a $find that found nothing (-1),
// which unchecked silently addresses the LAST element, and that is the mistake
// this pragma exists to show.
//
// The report is an llOwnerSay, the run-time report the compiler already
// generates ($getPrimNames' "Required prim ... is missing"), naming the array,
// the index, the element count and the source line.  The script is not halted:
// LSL's only halt is llSetScriptState(llGetScriptName(), FALSE), which also
// stops the developer seeing the next report, and a skipped write leaves the
// array well formed, so carrying on is safe.

// boundsCheckPragma is the pragma's name, in the kebab-case of the others.
const boundsCheckPragma = "bounds-check"

const (
	structGetHelperName = "__struct_get__"
	structSetHelperName = "__struct_set__"
)

// structBoundsState is ExpandStructs' bookkeeping under the pragma.
type structBoundsState struct {
	get, set *Function
	// unchecked holds the field reads that are the READ half of a
	// read-modify-write (`arr[k].F += v`, `arr[k].F++`, `arr[k].V.x = e`).  The
	// write half checks the same index and reports; checking the read too
	// would report one mistake twice.  Unchecked, the read gives the zero value
	// (or, for a negative k, the field of an element counted from the end), and
	// the write that would store it is skipped either way.
	unchecked map[*StructFieldRef]bool
	mainFile  string
}

// boundsCheckOn reports whether struct-array accesses are checked in this
// compile.
func (s *Script) boundsCheckOn() bool {
	return s.lexer != nil && s.lexer.structBounds != nil
}

// startStructBounds sets up the bookkeeping when the pragma is on.
func (s *Script) startStructBounds() {
	// Idempotent: a second run of the pass must find the helpers it already
	// built rather than build them again.
	if s.lexer == nil || s.lexer.structBounds != nil || !s.lexer.pragmas[boundsCheckPragma] {
		return
	}
	s.lexer.structBounds = &structBoundsState{
		unchecked: map[*StructFieldRef]bool{},
		mainFile:  s.lexer.basePath,
	}
}

// boundsWhere is the text a report names the access by: the source line and
// the array, `line 12: pts`.  A line in an included file carries the file's
// base name, since a bare line number would point into the main file.
func (s *Script) boundsWhere(yy yySymType, array Expression) Expression {
	pos := fmt.Sprintf("line %d", yy.line)
	if yy.file != "" && s.lexer.structBounds != nil && yy.file != s.lexer.structBounds.mainFile {
		pos = fmt.Sprintf("%s:%d", filepath.Base(yy.file), yy.line)
	}
	return &StringConstant{yy: yy, Val: fmt.Sprintf("%s: %v", pos, array)}
}

// boundsGetCall is `__struct_get__(arr, k, N, "where")`: element k of arr,
// checked.
func (s *Script) boundsGetCall(yy yySymType, arr, k Expression, N int) *Call {
	h := s.ensureStructBoundsHelper(yy, false)
	return &Call{
		yy:     yy,
		Return: LIST,
		Name:   h.Name,
		Source: h.Source,
		Parameters: []Expression{
			arr,
			k,
			&IntConstant{yy: yy, Val: int32(N)},
			s.boundsWhere(yy, arr),
		},
	}
}

// boundsSetAssign is `arr = __struct_set__(arr, v, k, N, f, m, "where")`.
func (s *Script) boundsSetAssign(yy yySymType, arr *LValue, v, k Expression, N, f, m int) *Binop {
	h := s.ensureStructBoundsHelper(yy, true)
	return &Binop{
		yy:   yy,
		Op:   '=',
		Left: arr,
		Right: &Call{
			yy:     yy,
			Return: LIST,
			Name:   h.Name,
			Source: h.Source,
			Parameters: []Expression{
				dupForSlot(arr),
				v,
				k,
				&IntConstant{yy: yy, Val: int32(N)},
				&IntConstant{yy: yy, Val: int32(f)},
				&IntConstant{yy: yy, Val: int32(m)},
				s.boundsWhere(yy, arr),
			},
		},
	}
}

// ensureStructBoundsHelper returns the get (set == false) or set helper,
// building it and appending it to the globals the first time.  Like
// ensureFindEntryHelper it picks a name nothing in the script uses, and is
// cached by pointer so a user function of the same name is never taken for it.
func (s *Script) ensureStructBoundsHelper(yy yySymType, set bool) *Function {
	st := s.lexer.structBounds
	cached := &st.get
	base := structGetHelperName
	if set {
		cached = &st.set
		base = structSetHelperName
	}
	if *cached != nil {
		return *cached
	}

	lex := s.lexer
	root := yy.scope
	for root.parent != nil {
		root = root.parent
	}
	used := collectScriptNames(s)
	name := base
	for i := 1; used[name] || root.Lookup(name) != nil; i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}

	savedScope := lex.scope
	lex.scope = root
	fnScope := lex.newScope()
	lex.scope = savedScope
	fyy := yySymType{lex: lex, scope: fnScope, file: yy.file, line: yy.line}

	srcs := map[string]*Source{}
	types := map[string]KeyWord{}
	param := func(t KeyWord, n string) *Variable {
		v := &Variable{Type: t, Name: n}
		fnScope.Add(&fyy, t, n, v)
		srcs[n], types[n] = v.Source, t
		return v
	}
	ref := func(n string) *LValue {
		return &LValue{yy: fyy, Type: types[n], Name: n, Source: srcs[n]}
	}
	ic := func(v int) *IntConstant { return &IntConstant{yy: fyy, Val: int32(v)} }
	bin := func(op KeyWord, l, r Expression) *Binop {
		return &Binop{yy: fyy, Op: op, Left: l, Right: r}
	}
	cat := func(parts ...Expression) Expression {
		e := parts[0]
		for _, p := range parts[1:] {
			e = bin('+', e, p)
		}
		return e
	}
	str := func(v string) *StringConstant { return &StringConstant{yy: fyy, Val: v} }
	toStr := func(e Expression) *Typecast { return &Typecast{yy: fyy, Type: STRING, Value: e} }

	var params []*Variable
	params = append(params, param(LIST, "a"))
	if set {
		params = append(params, param(LIST, "v"))
	}
	params = append(params, param(INTEGER, "k"), param(INTEGER, "n"))
	if set {
		params = append(params, param(INTEGER, "f"), param(INTEGER, "m"))
	}
	params = append(params, param(STRING, "w"))

	// integer c = llGetListLength(a) / n;
	cDecl := &VariableDecl{
		yy:   fyy,
		Type: INTEGER,
		Name: "c",
		Value: bin('/', &Call{yy: fyy, Return: INTEGER, Name: "llGetListLength",
			Parameters: []Expression{ref("a")}}, ref("n")),
	}
	cDecl.Source = fnScope.Add(&fyy, INTEGER, "c", cDecl)
	srcs["c"], types["c"] = cDecl.Source, INTEGER

	what, failed := "read as empty", Expression(&List{yy: fyy})
	if set {
		what, failed = "write skipped", ref("a")
	}
	// if (k < 0 || k >= c) { llOwnerSay(...); return <failed>; }
	report := &If{
		yy:   fyy,
		Expr: bin(BOOLEAN_OR, bin('<', ref("k"), ic(0)), bin(GEQ, ref("k"), ref("c"))),
		Body: &Block{yy: fyy, Statements: []Statement{
			&AStatement{yy: fyy, Node: &Call{yy: fyy, Name: "llOwnerSay", Parameters: []Expression{
				cat(str("bounds-check: "), ref("w"), str("["), toStr(ref("k")),
					str("] is out of range ("), toStr(ref("c")), str(" elements); "+what)),
			}}},
			&Return{yy: fyy, Expr: failed},
		}},
	}

	// k = k * n [+ f];
	start := Expression(bin('*', ref("k"), ref("n")))
	width := Expression(ref("n"))
	ret := "llList2List"
	args := []Expression{ref("a")}
	if set {
		start = bin('+', start, ref("f"))
		width = ref("m")
		ret = "llListReplaceList"
		args = append(args, ref("v"))
	}
	// return llList2List(a, k, k + n - 1);  /  llListReplaceList(a, v, k, k + m - 1)
	args = append(args, ref("k"), bin('-', bin('+', ref("k"), width), ic(1)))
	body := &Block{yy: fyy, Statements: []Statement{
		&AStatement{yy: fyy, Node: cDecl},
		report,
		&AStatement{yy: fyy, Node: bin('=', ref("k"), start)},
		&Return{yy: fyy, Expr: &Call{yy: fyy, Return: LIST, Name: ret, Parameters: args}},
	}}

	f := &Function{
		yy:         fyy,
		Name:       name,
		Return:     LIST,
		Parameters: params,
		Body:       body,
	}
	root.Add(&fyy, LIST, name, f)
	s.Globals.Globals = append(s.Globals.Globals, f)
	s.needsReparent = true
	*cached = f
	return f
}
