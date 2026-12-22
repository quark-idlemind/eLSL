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
	// (see cseCtx.cacheable)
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
//   - the callee is in cseDeterministicBuiltins, or is a user function that
//     cseUserPurity accepts (S26: deterministic, writes no global, not
//     recursive), and every argument is built from constants, variable reads,
//     non-faulting operators and other such calls (cseCtx.stable), so equal
//     arguments give equal results;
//   - the first occurrence is evaluated unconditionally whenever its statement
//     runs (cseHeadExprs), so the cache is never filled speculatively;
//   - when a user function involved might not return (cseFn.partial: a loop,
//     a jump, a division that may fault), that statement evaluates nothing
//     observable around the call (cseCtx.hoistSafe), so filling the cache
//     ahead of it changes nothing even if the call hangs or halts;
//   - every statement from that one to the last occurrence writes none of the
//     variables the arguments read -- nor the globals a cached user function
//     reads, directly or through its callees -- declares none of their names,
//     holds no label (so nothing can jump into the middle of the region), and
//     -- when any of those is a global -- calls no user function that
//     cseUserPurity did not accept (an accepted one writes no global).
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
	s.reparentIfNeeded() // FoldStructInit moves expressions; see FoldWriteChains

	globals := cilBuildGlobalSrcs(s)
	cx := &cseCtx{user: cseUserPurity(s, globals), globals: globals}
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
			for cx.oneGroup(b, cost) {
				changed = true
			}
		}
		return false
	})
}

// cseCtx carries what one run of CSEPureCalls knows about the script's user
// functions.
type cseCtx struct {
	// user holds every user function whose calls may be cached.  A function
	// absent from the map is not cacheable.  See cseUserPurity.
	user map[*Function]*cseFn
	// globals holds the Source of every global variable, so that telling a
	// global from a local does not rest on parent pointers alone (see
	// cseIsGlobal).
	globals map[*Source]bool
}

// cseIsGlobal reports whether lv names a global variable.  It answers yes if
// either the declaration's parent says so (isGlobalVar) or the declaration is
// one of the script's globals, so a stale parent pointer can only make the
// pass more careful.
func cseIsGlobal(lv *LValue, globals map[*Source]bool) bool {
	return lv.Source != nil && (globals[lv.Source] || isGlobalVar(lv))
}

// cseFn is what cseUserPurity found out about a cacheable user function.
type cseFn struct {
	// reads holds the names of the globals the function reads, directly or
	// through its callees.
	reads map[string]bool
	// partial is set when the function might not return -- it, or a function
	// it calls, has a loop, a jump, or a division that may fault.  See
	// cseCtx.hoistSafe.
	partial bool
}

// userFn returns what is known about the user function c calls, or nil if c is
// not a call to a cacheable user function.
func (cx *cseCtx) userFn(c *Call) *cseFn {
	if !cilCallIsUser(c) {
		return nil
	}
	return cx.user[c.Source.Node.(*Function)]
}

// partial reports whether evaluating e calls a user function that might not
// return.
func (cx *cseCtx) partial(e Expression) bool {
	found := false
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok {
			if fn := cx.userFn(c); fn != nil && fn.partial {
				found = true
			}
		}
		return !found
	})
	return found
}

// hoistSafe reports whether stmt evaluates nothing observable before the
// expression the cache replaces, so computing a call that might not return
// ahead of the statement cannot be told apart from computing it in place.
//
// The cache is filled just before stmt.  For a function that always returns
// and has no effect that move is invisible.  For one that can hang or stop the
// script with a Math Error it is visible when stmt did something first: in
// `n = f(x) + bump()` LSL evaluates bump() before f(x) -- operands run right to
// left -- and if f(x) never returns, the original has bumped and the hoisted
// version has not.  (For a Math Error that is a courtesy rather than a promise:
// optimization need not keep one where it was -- OptimizerSafety.md, "Keeping a
// fault is caution, not a contract".  For a hang it is required.)  So every
// head expression must be free of effects and faults below its root.  The
// root itself is fine: a call runs, and an assignment stores, only after its
// operands are evaluated.  Other copies of the cached call itself (key) are
// fine anywhere: whichever copy runs first, it is the same computation.
func (cx *cseCtx) hoistSafe(stmt Statement, key string) bool {
	for _, e := range cseHeadExprs(stmt) {
		if e == nil {
			continue
		}
		for {
			ce, ok := e.(*CompoundExpression)
			if !ok {
				break
			}
			e = ce.Expr
		}
		var parts []Expression
		switch t := e.(type) {
		case *Call:
			parts = t.Parameters
		case *Binop:
			if assignment[t.Op] {
				if divMayFault(t) {
					return false
				}
				parts = []Expression{t.Right}
			} else {
				parts = []Expression{e}
			}
		default:
			parts = []Expression{e}
		}
		for _, p := range parts {
			if p != nil && !cx.effectFree(p, key) {
				return false
			}
		}
	}
	return true
}

// effectFree reports whether evaluating e can neither change anything nor stop
// the script: no assignment, ++ or --, no division that may fault, and no call
// other than a built-in classified NoSideEffect or a cacheable user function
// that is not partial.  (Two partial calls swapped could trade a hang for a
// Math Error.)  A call whose cseKey is key is skipped, arguments and all.
func (cx *cseCtx) effectFree(e Expression, key string) bool {
	ok := true
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, isCall := n.(*Call); isCall {
			if k, kok := cseKey(c); kok && k == key {
				return false // skip it and its arguments; ok stays as it is
			}
		}
		switch t := n.(type) {
		case *Binop:
			if assignment[t.Op] || divMayFault(t) {
				ok = false
			}
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				ok = false
			}
		case *Postfix:
			ok = false
		case *Call:
			switch {
			case t.Expr != nil || t.Source == nil:
				ok = false
			case cilCallIsUser(t):
				if fn := cx.userFn(t); fn == nil || fn.partial {
					ok = false
				}
			case t.Source.Declared == HasSideEffect:
				// A script's $hasSideEffect overrides the whitelist below,
				// as it does in stable and cseUserBodyOK.
				ok = false
			case t.Source.SideEffect != NoSideEffect && !cseDeterministicBuiltins[t.Name]:
				ok = false
			}
		}
		return ok
	})
	return ok
}

// oneGroup finds the first group in b whose rewrite the cost model accepts,
// applies it, and reports whether it did.
func (cx *cseCtx) oneGroup(b *Block, cost func() int) bool {
	tried := map[string]bool{}
	for i, stmt := range b.Statements {
		for _, c := range cx.headCalls(stmt) {
			key, ok := cseKey(c)
			if !ok || tried[key] {
				continue
			}
			if cx.partial(c) && !cx.hoistSafe(stmt, key) {
				// Not from here; a later statement holding the same
				// call may still start a group.
				continue
			}
			tried[key] = true
			names, readsGlobal := cx.argNames(c)
			var occ []*Call
			for j := i; j < len(b.Statements); j++ {
				sj := b.Statements[j]
				if !cx.regionSafe(sj, names, readsGlobal) {
					break
				}
				occ = append(occ, cx.find(sj, key)...)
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

// headCalls returns the cacheable calls in stmt's head expressions.
func (cx *cseCtx) headCalls(stmt Statement) []*Call {
	var out []*Call
	for _, e := range cseHeadExprs(stmt) {
		if e == nil {
			continue
		}
		e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if c, ok := n.(*Call); ok && cx.cacheable(c) {
				out = append(out, c)
			}
			return true
		})
	}
	return out
}

// cacheable reports whether c may be cached: a deterministic built-in or
// user function with stable arguments and a non-list, non-void result.
//
// Under keep-precision a float user function must also return float32-narrow
// values.  SL may not narrow a returned float (OptimizerSafety section 68):
// `f() * 3.0` can see the double f computed, and the cache is a float local, a
// float32 store, so caching a wide result would round it.  A built-in's float
// result is narrow.  By default (S29) the last bits are not kept, and the call
// is cached.
func (cx *cseCtx) cacheable(c *Call) bool {
	if isPin(c) { // a `${ }$` block's stand-in call is not a call to cache
		return false
	}
	switch c.GetType() {
	case INTEGER, FLOAT, STRING, LLKEY, VECTOR, QUATERNION:
	default:
		return false
	}
	if c.GetType() == FLOAT && c.yy.lex.keepPrecision() {
		if cx.userFn(c) != nil && !cseNarrowFloatReturns(c.Source.Node.(*Function)) {
			return false
		}
	}
	return cx.stable(c)
}

// cseNarrowFloatReturns reports whether every value float function f returns
// is float32-exact (floatSubstSafe), so that storing a call's result in a
// float local changes nothing.
//
// That includes integer-typed returns.  SL does not narrow a return by its
// type: measured in world (S28, 2026-12-18), a float function hands back a
// returned value narrow when its body is tiny and WIDE when it is not -- an
// integer variable, and even the constant 16777217, included.  So the only
// safe test is on the value: `return 5;` passes, `return 16777217;` and
// `return n;` do not.
func cseNarrowFloatReturns(f *Function) bool {
	narrow := true
	f.Body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if r, ok := n.(*Return); ok && r.Expr != nil && !floatSubstSafe(r.Expr) {
			narrow = false
		}
		return narrow
	})
	return narrow
}

// stable reports whether e always yields the same value from the same variable
// values (and, through a user call, the same values of the globals that
// function reads), cannot fail, and writes nothing.
func (cx *cseCtx) stable(e Expression) bool {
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
		return t.Expr != nil && cx.stable(t.Expr)
	case *Typecast:
		return t.Value != nil && cx.stable(t.Value)
	case *Prefix:
		switch t.Op {
		case '-', '!', '~':
			return cx.stable(t.Right)
		}
		return false
	case *Binop:
		switch t.Op {
		case '.':
			lv, ok := t.Right.(*LValue)
			return ok && lv.Source == nil && cx.stable(t.Left)
		case '+', '-', '*', '&', '|', '^', SHIFT_LEFT, SHIFT_RIGHT,
			EQ, NEQ, '<', '>', LEQ, GEQ, BOOLEAN_AND, BOOLEAN_OR:
			return cx.stable(t.Left) && cx.stable(t.Right)
		}
		return false
	case *List:
		for _, x := range t.Exprs {
			if !cx.stable(x) {
				return false
			}
		}
		return true
	case *Vector:
		return cx.stable(t.X) && cx.stable(t.Y) && cx.stable(t.Z)
	case *Quaternion:
		return cx.stable(t.X) && cx.stable(t.Y) && cx.stable(t.Z) && cx.stable(t.S)
	case *Call:
		if t.Expr != nil || t.Source == nil {
			return false
		}
		if cilCallIsUser(t) {
			if cx.userFn(t) == nil {
				return false
			}
		} else if !cseDeterministicBuiltins[t.Name] || t.Source.Declared == HasSideEffect {
			// $hasSideEffect on a built-in overrides the list.
			return false
		}
		for _, p := range t.Parameters {
			if !cx.stable(p) {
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

// argNames returns the names of the variables c's value depends on -- those
// its arguments read, and the globals read by every user function among c and
// the calls in its arguments -- and whether any of them is a global.
func (cx *cseCtx) argNames(c *Call) (map[string]bool, bool) {
	names := map[string]bool{}
	global := false
	c.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *LValue:
			if t.Source != nil {
				names[t.Name] = true
				if cseIsGlobal(t, cx.globals) {
					global = true
				}
			}
		case *Call:
			if fn := cx.userFn(t); fn != nil && len(fn.reads) > 0 {
				for name := range fn.reads {
					names[name] = true
				}
				global = true
			}
		}
		return true
	})
	return names, global
}

// regionSafe reports whether running stmt leaves the values of the variables in
// names unchanged and gives no way into the middle of a region.
func (cx *cseCtx) regionSafe(stmt Statement, names map[string]bool, readsGlobal bool) bool {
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
			// A built-in cannot write a script global.  A user function
			// can, unless it is one cseUserPurity accepted: those write
			// nothing but their own locals.
			if readsGlobal && (t.Source == nil || cilCallIsUser(t) && cx.userFn(t) == nil) {
				safe = false
			}
		}
		return safe
	})
	return safe
}

// find returns the calls in stmt whose key is key.
func (cx *cseCtx) find(stmt Statement, key string) []*Call {
	var out []*Call
	stmt.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok {
			if k, ok := cseKey(c); ok && k == key && cx.cacheable(c) {
				out = append(out, c)
				return false
			}
		}
		return true
	})
	return out
}

// cseUserPurity returns the user functions whose calls CSEPureCalls may cache,
// each with the names of the globals it reads (directly or through its
// callees).  A call to one of them can be computed once and reused while its
// arguments and those globals are unwritten, exactly like a call to a
// cseDeterministicBuiltins entry -- which is the bar: no side effect is not
// enough.  A function qualifies when, transitively through every function it
// calls:
//
//   - it writes nothing but its own parameters and locals: no global
//     assignment, no state change;
//   - it calls only cseDeterministicBuiltins entries and other qualifying user
//     functions, so its result depends on its arguments and the globals it
//     reads and on nothing else -- not on llFrand, llGetTime, llGetPos or any
//     other world state;
//   - it is not recursive, directly or mutually: a call cycle may never end;
//   - it is not marked $hasSideEffect, nor is any built-in it calls.
//
// A function that might not return -- it has a loop, a jump, or a division or
// modulo that may divide by zero (a Math Error) -- still qualifies, marked
// partial.  Caching computes the value just before the first use's statement,
// which may move the call ahead of parts of that statement evaluated before
// it; for a function that always returns that move is unobservable, and for a
// partial one CSEPureCalls also requires cseCtx.hoistSafe.
//
// $noSideEffect neither qualifies nor disqualifies a function.  It asserts
// that a call whose result is unused may be dropped; it does not assert that
// two calls return the same value -- a function that reads llGetTime or bumps
// a counter is commonly marked so -- and the body is right here to check, so
// the body decides.  $hasSideEffect asserts something the compiler may not be
// able to see, so it is honoured: a function so marked, or one calling it, is
// never cached.
func cseUserPurity(s *Script, globals map[*Source]bool) map[*Function]*cseFn {
	out := map[*Function]*cseFn{}
	if s.Globals == nil {
		return out
	}
	const (
		unseen = iota
		busy
		bad
		good
	)
	mark := map[*Function]int{}
	var visit func(f *Function) bool
	visit = func(f *Function) bool {
		switch mark[f] {
		case busy, bad: // busy: a call cycle, so possibly unbounded
			return false
		case good:
			return true
		}
		mark[f] = busy
		fn := &cseFn{reads: map[string]bool{}}
		// A `f() ${ }$` function's calls stay calls.  (Its body would be
		// refused below anyway: a *Sealed is not a node cseUserBodyOK knows.)
		ok := f.Body != nil && f.Inits == nil && f.Source != nil && !isSealedFunction(f) &&
			f.Source.Declared != HasSideEffect &&
			cseUserBodyOK(f.Body, fn, globals, visit, out)
		if ok {
			mark[f] = good
			out[f] = fn
		} else {
			mark[f] = bad
		}
		return ok
	}
	for _, n := range s.Globals.Globals {
		if f, ok := n.(*Function); ok {
			visit(f)
		}
	}
	return out
}

// cseUserBodyOK walks a user function's body for cseUserPurity, recording in
// fn the globals it reads and whether it might not return.  It accepts only
// node types it knows to be deterministic and free of effects outside the
// function; anything else -- including any construct added to the language
// later -- refuses.
func cseUserBodyOK(body *Block, fn *cseFn, globals map[*Source]bool,
	visit func(*Function) bool, done map[*Function]*cseFn) bool {
	ok := true
	// localTarget reports whether an assignment target names no global: the
	// variable it writes is a parameter or local of this function.  (The
	// walk below has already refused any target it does not understand.)
	localTarget := func(e Expression) bool {
		good := true
		e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if lv, ok := n.(*LValue); ok && cseIsGlobal(lv, globals) {
				good = false
			}
			return good
		})
		return good
	}
	body.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if !ok {
			return false
		}
		switch t := n.(type) {
		case *Block, *AStatement, *NoStatement, *EmptyStatement, *Comment,
			*If, *CompoundExpression, *NoFold, *Typecast, *List, *Vector,
			*Quaternion, *IntConstant, *FloatConstant, *StringConstant,
			*StringLiteral, *VariableDecl, *ExprList, *Return:
		case *While, *Do, *For, *Jump, *Label, *Break, *Continue:
			// Control flow inside the function: the result is still
			// determined by the inputs, but it may never arrive.
			fn.partial = true
		case *LValue:
			switch {
			case t.Expr != nil:
				ok = false
			case t.Source == nil:
				// Only the component name in `v.x` has no Source.
				var op *Binop
				if len(chain) > 0 {
					op, _ = chain[len(chain)-1].(*Binop)
				}
				if op == nil || op.Op != '.' || op.Right != Expression(t) {
					ok = false
				}
			case cseIsGlobal(t, globals):
				fn.reads[t.Name] = true
			default:
				switch t.Source.Node.(type) {
				case *VariableDecl, *Variable:
				default:
					ok = false
				}
			}
		case *Binop:
			switch {
			case assignment[t.Op]:
				if !localTarget(t.Left) {
					ok = false
				}
				if divMayFault(t) {
					fn.partial = true
				}
			case t.Op == '/' || t.Op == '%':
				if divMayFault(t) {
					fn.partial = true
				}
			default:
				switch t.Op {
				case '.', '+', '-', '*', '&', '|', '^', SHIFT_LEFT, SHIFT_RIGHT,
					EQ, NEQ, '<', '>', LEQ, GEQ, BOOLEAN_AND, BOOLEAN_OR:
				default:
					ok = false
				}
			}
		case *Prefix:
			switch t.Op {
			case '-', '!', '~':
			case INC_OP, DEC_OP:
				if !localTarget(t.Right) {
					ok = false
				}
			default:
				ok = false
			}
		case *Postfix:
			if !localTarget(t.Left) {
				ok = false
			}
		case *Call:
			switch {
			case t.Expr != nil || t.Source == nil:
				ok = false
			case cilCallIsUser(t):
				g := t.Source.Node.(*Function)
				if !visit(g) {
					ok = false
				} else {
					for name := range done[g].reads {
						fn.reads[name] = true
					}
					fn.partial = fn.partial || done[g].partial
				}
			case !cseDeterministicBuiltins[t.Name] || t.Source.Declared == HasSideEffect:
				ok = false
			}
		default:
			ok = false
		}
		return ok
	})
	return ok
}
