package script

import (
	"fmt"
	"math"
	"strings"
)

// cseDeterministicBuiltins lists built-in functions whose result depends ONLY
// on their arguments: no side effect, no dependence on time, randomness, the
// object, the region or any other world state, and no runtime error for any
// argument value.  Two calls with equal arguments therefore return equal
// values, and evaluating one earlier than written is unobservable.
//
// NoSideEffect is not enough for this list: llFrand and llGetTime have no side
// effect and are neither deterministic nor invariant, and llModPow sleeps.
// Keep the list to pure string, list and math functions.
var cseDeterministicBuiltins = map[string]bool{
	// list element access and search
	"llList2String": true, "llList2Integer": true, "llList2Float": true,
	"llList2Key": true, "llList2Vector": true, "llList2Rot": true,
	"llGetListEntryType": true, "llListFindList": true,
	"llListStatistics": true, "llDumpList2String": true, "llList2CSV": true,
	// list builders: allowed inside an argument; a LIST result is never cached
	// (see cseCacheable)
	"llList2List": true, "llDeleteSubList": true, "llParseString2List": true,
	"llParseStringKeepNulls": true, "llCSV2List": true,
	"llList2ListStrided": true, "llListReplaceList": true,
	"llListInsertList": true,
	// strings
	"llGetSubString": true, "llDeleteSubString": true, "llInsertString": true,
	"llStringLength": true, "llSubStringIndex": true, "llToLower": true,
	"llToUpper": true, "llStringTrim": true, "llEscapeURL": true,
	"llUnescapeURL": true, "llMD5String": true, "llSHA1String": true,
	"llIntegerToBase64": true, "llBase64ToInteger": true,
	"llStringToBase64": true, "llBase64ToString": true, "llXorBase64": true,
	"llChar": true, "llOrd": true, "llReplaceSubString": true,
	"llJsonGetValue": true, "llJsonValueType": true,
	// math
	"llAbs": true, "llFabs": true, "llSqrt": true, "llPow": true,
	"llLog": true, "llLog10": true, "llSin": true, "llCos": true,
	"llTan": true, "llAsin": true, "llAcos": true, "llAtan2": true,
	"llFloor": true, "llCeil": true, "llRound": true,
	"llVecMag": true, "llVecNorm": true, "llVecDist": true,
	"llRot2Euler": true, "llEuler2Rot": true, "llRot2Fwd": true,
	"llRot2Left": true, "llRot2Up": true, "llAxes2Rot": true,
	"llRotBetween": true, "llAngleBetween": true, "llAxisAngle2Rot": true,
	"llRot2Axis": true, "llRot2Angle": true,
}

// cseMinSaving is the smallest model-predicted saving, in llGetUsedMemory
// bytes, for which CSEPureCalls keeps a rewrite.  The model tracks SL within
// about 20 bytes on the measured cases (see CSEPureCalls); a small positive
// margin keeps the pass from acting on noise.
const cseMinSaving = 8

// CSEPureCalls caches a repeated call to a deterministic built-in in a local:
//
//	if (llList2String(L, i) == "a") ...; else if (llList2String(L, i) == "b") ...
//	->  string __v_00001 = llList2String(L, i);
//	    if (__v_00001 == "a") ...; else if (__v_00001 == "b") ...
//
// Measured in SL with slbench, 2026-12-12 (code bytes for the function):
//
//	else-if chain on llList2String(L, i), 2 calls     804 -> 756  (-48)
//	                                     3 calls     916 -> 820  (-96)
//	llGetSubString(s,0,2) twice in one expression    664 -> 568  (-96)
//	llAbs(n) in two statements                       544 -> 564  (+20)
//	llFabs(x) in two statements                      588 -> 596   (+8)
//
// so whether it pays depends on the call and its context, and the pass keeps
// a rewrite only when the cost model says the enclosing function or event gets
// at least cseMinSaving smaller.  On those five pairs the model predicts
// -43, -94, -73, +7 and +10.
//
// The context includes the REST of the callable, through the call-spill term.
// This pass runs before ReorderForSpills, so a test written
// `llList2String(L, i) == "a"` still holds "a" on the stack across the call
// and the model charges the callable one string spill slot (cilCallSpill, 40).
// Caching the call removes that preemption point; if no other statement needs
// a string slot, the slot goes and the rewrite is credited with it.  If one
// does -- an else-if chain `h(n) == "x"` on a user function later in the same
// body, say -- the slot stays and only the cache's own price is left, which
// for a two-call chain is about +4 (S27).  That is the right answer: SL
// measured the two-call chain in a function on a global list (slbench,
// 2026-12-17) at 624 bytes cached and 624 uncached once ReorderForSpills has
// commuted the test to `"a" == llList2String(L, i)` (672 left uncommuted), so
// there is nothing to win.  The chain standing alone is cached only on the
// strength of the spill credit, which ReorderForSpills would have collected
// anyway; SL prices that rewrite at 0, so it is neutral rather than a loss.
// Three or more calls pay on their own (-96 above).
//
// Safety, for a group of structurally equal calls in one block:
//   - the callee is in cseDeterministicBuiltins and every argument is built
//     from constants, variable reads, non-faulting operators and other such
//     calls (cseStable), so equal arguments give equal results and the call
//     cannot fail;
//   - the first occurrence is evaluated unconditionally whenever its statement
//     runs (cseHeadExprs), so the cache is never filled speculatively;
//   - every statement from that one to the last occurrence writes none of the
//     variables the arguments read, declares none of their names, holds no
//     label (so nothing can jump into the middle of the region), and -- when
//     an argument reads a global -- calls no user function.
//
// The cached value is computed just before the first occurrence's statement.
// A LIST result is never cached, because the local would keep the whole list
// alive for the rest of the block.
func (s *Script) CSEPureCalls() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
			s.needsReparent = true
		}
	}()

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		var body *Block
		var cost func() int
		switch t := n.(type) {
		case *Function:
			if t.Body == nil {
				return false
			}
			body = t.Body
			cost = func() int { return CILFunctionCost(s, t).RuntimeBytes }
		case *Event:
			if t.Body == nil {
				return false
			}
			var st *State
			for i := len(chain) - 1; i >= 0; i-- {
				if x, ok := chain[i].(*State); ok {
					st = x
					break
				}
			}
			body = t.Body
			cost = func() int { return CILEventCost(s, st, t).RuntimeBytes }
		default:
			return true
		}
		var blocks []*Block
		body.Walk(SelfFirst, nil, func(m Node, _ []Node, _ int) bool {
			if b, ok := m.(*Block); ok && !b.braceless && b.yy.scope != nil {
				blocks = append(blocks, b)
			}
			return true
		})
		for _, b := range blocks {
			for cseOneGroup(b, cost) {
				changed = true
			}
		}
		return false
	})
}

// cseOneGroup finds the first group in b whose rewrite the cost model accepts,
// applies it, and reports whether it did.
func cseOneGroup(b *Block, cost func() int) bool {
	tried := map[string]bool{}
	for i, stmt := range b.Statements {
		for _, c := range cseHeadCalls(stmt) {
			key, ok := cseKey(c)
			if !ok || tried[key] {
				continue
			}
			tried[key] = true
			names, readsGlobal := cseArgNames(c)
			var occ []*Call
			for j := i; j < len(b.Statements); j++ {
				sj := b.Statements[j]
				if !cseRegionSafe(sj, names, readsGlobal) {
					break
				}
				occ = append(occ, cseFind(sj, key)...)
			}
			if len(occ) < 2 || occ[0] != c && !cseContains(occ, c) {
				continue
			}
			if cseApply(b, i, c, occ, cost) {
				return true
			}
		}
	}
	return false
}

func cseContains(occ []*Call, c *Call) bool {
	for _, o := range occ {
		if o == c {
			return true
		}
	}
	return false
}

// cseApply rewrites the group, keeps it if the cost model agrees, and undoes
// it otherwise.
func cseApply(b *Block, at int, first *Call, occ []*Call, cost func() int) bool {
	before := cost()
	typ := first.GetType()
	name := first.yy.lex.nextVar()
	vd := &VariableDecl{yy: first.yy, Type: typ, Name: name}
	vd.yy.scope = b.yy.scope
	trial := &Source{Type: typ, Name: name, Node: vd, Scope: b.yy.scope}
	vd.Source = trial
	lvs := make([]*LValue, len(occ))
	for k, c := range occ {
		lv := &LValue{yy: c.yy, Type: typ, Name: name, Source: trial}
		if !Replace(c, lv) {
			for m := 0; m < k; m++ {
				Replace(lvs[m], occ[m])
			}
			return false
		}
		lvs[k] = lv
	}
	vd.Value = first
	first.SetParent(vd)
	decl := &AStatement{yy: first.yy, Node: vd}
	vd.SetParent(decl)
	decl.SetParent(b)
	stmts := make([]Statement, 0, len(b.Statements)+1)
	stmts = append(stmts, b.Statements[:at]...)
	stmts = append(stmts, decl)
	stmts = append(stmts, b.Statements[at:]...)
	old := b.Statements
	b.Statements = stmts

	if after := cost(); before-after >= cseMinSaving {
		src := b.yy.scope.Add(&vd.yy, typ, name, vd)
		for _, lv := range lvs {
			lv.Source = src
		}
		return true
	}
	b.Statements = old
	for k, lv := range lvs {
		Replace(lv, occ[k])
	}
	return false
}

// cseHeadExprs returns the expressions stmt evaluates unconditionally, first,
// every time it runs.  LSL's && and || do not short-circuit and it has no
// conditional operator, so a whole expression qualifies.
func cseHeadExprs(stmt Statement) []Expression {
	switch t := stmt.(type) {
	case *AStatement:
		switch v := t.Node.(type) {
		case *VariableDecl:
			if v.Value != nil {
				return []Expression{v.Value}
			}
		case Expression:
			return []Expression{v}
		}
	case *Return:
		if t.Expr != nil {
			return []Expression{t.Expr}
		}
	case *If:
		// LeftToRight marks an eLSL short-circuit condition: a call in it
		// may not run, so it is not a head.
		if !t.LeftToRight {
			return []Expression{t.Expr}
		}
	case *While:
		return []Expression{t.Expr}
	}
	return nil
}

// cseHeadCalls returns the cacheable calls in stmt's head expressions.
func cseHeadCalls(stmt Statement) []*Call {
	var out []*Call
	for _, e := range cseHeadExprs(stmt) {
		if e == nil {
			continue
		}
		e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if c, ok := n.(*Call); ok && cseCacheable(c) {
				out = append(out, c)
			}
			return true
		})
	}
	return out
}

// cseCacheable reports whether c may be cached: a deterministic built-in with
// stable arguments and a non-list, non-void result.
func cseCacheable(c *Call) bool {
	switch c.GetType() {
	case INTEGER, FLOAT, STRING, LLKEY, VECTOR, QUATERNION:
	default:
		return false
	}
	return cseStable(c)
}

// cseStable reports whether e always yields the same value from the same
// variable values, cannot fail, and writes nothing.
func cseStable(e Expression) bool {
	switch t := e.(type) {
	case *IntConstant, *FloatConstant, *StringConstant, *StringLiteral:
		return true
	case *LValue:
		if t.Source == nil || t.Expr != nil {
			return false
		}
		switch t.Source.Node.(type) {
		case *VariableDecl, *Variable:
			return true
		}
		return false
	case *CompoundExpression:
		return t.Expr != nil && cseStable(t.Expr)
	case *Typecast:
		return t.Value != nil && cseStable(t.Value)
	case *Prefix:
		switch t.Op {
		case '-', '!', '~':
			return cseStable(t.Right)
		}
		return false
	case *Binop:
		switch t.Op {
		case '.':
			lv, ok := t.Right.(*LValue)
			return ok && lv.Source == nil && cseStable(t.Left)
		case '+', '-', '*', '&', '|', '^', SHIFT_LEFT, SHIFT_RIGHT,
			EQ, NEQ, '<', '>', LEQ, GEQ, BOOLEAN_AND, BOOLEAN_OR:
			return cseStable(t.Left) && cseStable(t.Right)
		}
		return false
	case *List:
		for _, x := range t.Exprs {
			if !cseStable(x) {
				return false
			}
		}
		return true
	case *Vector:
		return cseStable(t.X) && cseStable(t.Y) && cseStable(t.Z)
	case *Quaternion:
		return cseStable(t.X) && cseStable(t.Y) && cseStable(t.Z) && cseStable(t.S)
	case *Call:
		if t.Expr != nil || cilCallIsUser(t) || t.Source == nil || !cseDeterministicBuiltins[t.Name] {
			return false
		}
		for _, p := range t.Parameters {
			if !cseStable(p) {
				return false
			}
		}
		return true
	}
	return false
}

// cseKey returns a canonical key for a stable expression: equal keys mean the
// same operation on the same variables (by declaration) and constants.
func cseKey(e Expression) (string, bool) {
	var b strings.Builder
	ok := cseKeyTo(&b, e)
	return b.String(), ok
}

func cseKeyTo(b *strings.Builder, e Expression) bool {
	switch t := e.(type) {
	case *IntConstant:
		fmt.Fprintf(b, "i%d", t.Val)
	case *FloatConstant:
		fmt.Fprintf(b, "f%x", math.Float64bits(t.Val))
	case *StringConstant:
		fmt.Fprintf(b, "s%q", t.Val)
	case *StringLiteral:
		fmt.Fprintf(b, "S%q", t.Val)
	case *LValue:
		if t.Source == nil {
			fmt.Fprintf(b, "m%s", t.Name)
		} else {
			fmt.Fprintf(b, "v%p", t.Source)
		}
	case *CompoundExpression:
		return cseKeyTo(b, t.Expr)
	case *Typecast:
		fmt.Fprintf(b, "c%d(", t.Type)
		if !cseKeyTo(b, t.Value) {
			return false
		}
		b.WriteByte(')')
	case *Prefix:
		fmt.Fprintf(b, "p%d(", t.Op)
		if !cseKeyTo(b, t.Right) {
			return false
		}
		b.WriteByte(')')
	case *Binop:
		fmt.Fprintf(b, "b%d(", t.Op)
		if !cseKeyTo(b, t.Left) {
			return false
		}
		b.WriteByte(',')
		if !cseKeyTo(b, t.Right) {
			return false
		}
		b.WriteByte(')')
	case *List:
		return cseKeyList(b, "[", t.Exprs)
	case *Vector:
		return cseKeyList(b, "<", []Expression{t.X, t.Y, t.Z})
	case *Quaternion:
		return cseKeyList(b, "q", []Expression{t.X, t.Y, t.Z, t.S})
	case *Call:
		return cseKeyList(b, t.Name+"(", t.Parameters)
	default:
		return false
	}
	return true
}

func cseKeyList(b *strings.Builder, open string, es []Expression) bool {
	b.WriteString(open)
	for _, x := range es {
		if x == nil || !cseKeyTo(b, x) {
			return false
		}
		b.WriteByte(',')
	}
	b.WriteByte(')')
	return true
}

// cseArgNames returns the names of the variables c's arguments read, and
// whether any of them is a global.
func cseArgNames(c *Call) (map[string]bool, bool) {
	names := map[string]bool{}
	global := false
	for _, p := range c.Parameters {
		p.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if lv, ok := n.(*LValue); ok && lv.Source != nil {
				names[lv.Name] = true
				if isGlobalVar(lv) {
					global = true
				}
			}
			return true
		})
	}
	return names, global
}

// cseRegionSafe reports whether running stmt leaves the values of the variables
// in names unchanged and gives no way into the middle of a region.
func cseRegionSafe(stmt Statement, names map[string]bool, readsGlobal bool) bool {
	safe := true
	writes := func(target Expression) {
		for name := range exprNameSet(target) {
			if names[name] {
				safe = false
			}
		}
	}
	stmt.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if !safe {
			return false
		}
		switch t := n.(type) {
		case *Label:
			safe = false
		case *VariableDecl:
			if names[t.Name] {
				safe = false
			}
		case *Binop:
			if assignment[t.Op] {
				writes(t.Left)
			}
		case *Postfix:
			writes(t.Left)
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				writes(t.Right)
			}
		case *Call:
			if readsGlobal && (t.Source == nil || cilCallIsUser(t)) {
				safe = false
			}
		}
		return safe
	})
	return safe
}

// cseFind returns the calls in stmt whose key is key.
func cseFind(stmt Statement, key string) []*Call {
	var out []*Call
	stmt.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok {
			if k, ok := cseKey(c); ok && k == key && cseCacheable(c) {
				out = append(out, c)
				return false
			}
		}
		return true
	})
	return out
}
