package script

import (
	"fmt"
	"io"
	"unicode/utf16"
)

// CILCost holds the estimated CIL cost of a single user-defined function.
// The formula and constants are calibrated with autobench on 2026-05-25.
type CILCost struct {
	// CodeSize is the estimated number of IL instruction bytes.
	CodeSize int
	// BodySize is (12 + CodeSize + 3) &^ 3 (fat header + code, 4-aligned).
	BodySize int
	// RuntimeBytes is the estimated Mono heap cost in llGetUsedMemory() units.
	//
	//   RuntimeBytes = 16 + len(Name) + BodySize + N_params*6
	//                + (migrates ? 269 + sum(LocalMigCost[localtype])
	//                            + sum(LocalMigCost[paramtype])
	//                            + sum(LocalMigCost[t] for t in distinct return
	//                                  types of the calls the body makes) : 0)
	//
	// where migrates = HasCalls || HasLoop: a method saves its frame at a
	// migration checkpoint when it makes any call OR contains any loop.
	//
	// RuntimeBytes tracks autobench *copy* (marginal) cost.  It deliberately
	// OMITS the ~20-byte one-time per-distinct-built-in import (the import-table
	// entry, visible only in absolute / `autobench -1` measurement).  That cost
	// is paid once per script no matter how many sites call the built-in, and it
	// is invariant under optimization (inlining or removing a caller does not drop
	// the built-in from the script), so it cancels in every show-savings delta and
	// never changes an inline decision.  Modeling it would only inflate absolute
	// totals.  NB: the 269 migration base and the 31/48 call-site bases are NOT
	// that import -- they are marginal (paid per migrating method / per call site)
	// and ARE modeled.
	RuntimeBytes int
	// InlineCodeSize is the estimated instruction bytes of the body as it
	// appears when INLINED into a caller: parameter accesses are priced as
	// local-variable accesses, because inlining substitutes the argument (a
	// local, a temp local, or a direct expression) for the parameter.
	// CodeSize prices the same accesses at the dearer live parameter rate
	// (see cilParamLoad); using CodeSize on the per-copy side of the
	// break-even would overstate what an inlined copy costs.
	InlineCodeSize int
	// HasCalls is true when the method body contains any call.
	HasCalls bool
	// HasLoop is true when the method body contains any loop.  A method
	// migrates -- pays cilMigrationBase -- when HasCalls || HasLoop.
	HasLoop bool
	// MigLocalBytes is the migration cost of the body's local variables and
	// parameters alone (sum(LocalMigCost[type]), excluding the cilMigrationBase).
	// It is the part of RuntimeBytes that DUPLICATES when the function is
	// inlined: each inlined copy re-instantiates those slots in the caller's
	// frame, whereas the caller's migration base is paid only once.  The
	// auto-inline break-even charges it per copy (see shouldAutoInline).  Zero
	// when the function does not migrate (no calls and no loop).
	MigLocalBytes int
	// RetTypes is the set of DISTINCT return types of the value-returning
	// BUILT-IN calls the body makes, in first-seen order.  The migrating frame
	// holds one migratable temp per entry (C60), which is why RuntimeBytes
	// charges localMigCost for each; it is exported because the temps are a
	// property of the METHOD the calls sit in, so inlining the body somewhere
	// else makes the DESTINATION need them (see autoCallerAccounting, C80).
	// Collected whether or not the body migrates.
	//
	// User calls are NOT in here: their temp measures zero (C87).
	RetTypes []KeyWord
	// Slots is how many migratable slots the frame holds: one per local, one
	// per parameter and one per entry of RetTypes, which are ONE pool (C89).
	// Exported because the two-slot discount is keyed on the count and not on
	// what the slots cost, so anything reasoning about a frame that gains or
	// loses slots needs the count as well as the bytes.  Zero when the function
	// does not migrate.
	Slots int
}

// cilCostCtx carries state through the AST walk.
//
// Variable identity is tracked via *Source pointers (the stable identity for
// both local VariableDecl entries and function parameters).
//
//   - A local VariableDecl node v has its own *Source stored in v.Source.
//     When an LValue in the same scope refers to that local, lval.Source is
//     the same *Source pointer.
//
//   - A function parameter p (*Variable) has p.Source pointing to its *Source.
//     LValues that refer to the parameter share the same *Source.
type cilCostCtx struct {
	localSlot  map[*Source]int     // Source -> CIL slot index (0-based).
	localType  map[*Source]KeyWord // Source -> declared LSL type (for migration cost).
	nextSlot   int                 // next slot to assign.
	paramSrcs  map[*Source]bool    // set of *Sources for function parameters.
	globalSrcs map[*Source]bool    // set of *Sources for script-level global variables.
	hasCalls   bool                // set to true when any call is encountered.
	hasLoop    bool                // set to true when any loop is encountered (loops migrate too).
	hasDo      bool                // set when the body contains a do-while (one-time cilDoTempCost).
	hasRetElse bool                // set when an if/else has BOTH branches terminating: it migrates.
	locals     []KeyWord           // The ordered list of local variable types for migration cost.
	// Order matches slot assignment order.
	inDeclInit bool // true when counting cost inside a VariableDecl.Value.
	// In declaration context, the store does NOT use dup/pop.

	// paramsAsLocals prices parameter accesses as local-variable accesses.
	// Used for CILCost.InlineCodeSize: an inlined copy of the body no longer
	// has parameters, only the substituted arguments (typically locals).
	paramsAsLocals bool

	// live holds the types of the already-evaluated values that sit on the CIL
	// evaluation stack at the moment the expression now being costed starts to
	// evaluate.  Each combining construct pushes them for the operand it
	// evaluates last: a list literal's element i is reached with elements
	// 0..i-1 live, a call's argument i with arguments 0..i-1 (plus 'this',
	// cilThisType, for a user call) live, and a binary operator's LEFT operand
	// with its right operand live (LSL evaluates operands right to left).
	live []KeyWord
	// spillMax is, per type, the most values of that type live at any one
	// preemption point (any Call) in the callable -- see noteSpill.
	spillMax map[KeyWord]int
	// maxSpill is the spill charge: cilCallSpill per slot of spillMax.  It is
	// charged ONCE per callable, not once per site: see noteSpill and
	// cilCallableCost.
	maxSpill int

	// retTypes is the set of DISTINCT return types of the value-returning calls
	// the callable makes, in first-seen order (a handful of entries at most, so
	// a slice beats a map and keeps the walk deterministic).  Each one costs the
	// callable one migratable temp slot, once -- see noteReturnType and the
	// migration block of cilCallableCost (C60).
	retTypes []KeyWord
}

// cilCallIsUser reports whether c calls a user-defined function rather than a
// built-in library function.  Both resolve to a *Function, but a built-in is a
// signature only (nil Body) while a user function has a body.
//
// An UNRESOLVED call (no Source) counts as a built-in, which is what callCost
// has always assumed for the call base and keeps the two uses in step.
func cilCallIsUser(c *Call) bool {
	if c == nil || c.Source == nil || c.Source.Node == nil {
		return false
	}
	f, ok := c.Source.Node.(*Function)
	return ok && f.Body != nil
}

// noteReturnType records that the callable makes a BUILT-IN call returning type
// t, so that its frame holds a migratable temp of that type.
//
// The charge is per DISTINCT TYPE, not per call and not per method: a second
// call returning the same type reuses the temp, a call returning a different
// type needs its own (C60, measured live 2026-08-12 -- `llGetFreeMemory()` four
// times costs one slot, four calls of four different types cost four).
//
// A call to a USER function carries NO such temp: measured live 2026-08-13 at
// 0.0 bytes per method over 96 methods, byte-exact, discarded and consumed alike
// (C87).  C60 charged both kinds, but every one of its probes was a built-in and
// its own entry recorded the user-call case as inferred rather than measured.
// Callers gate on cilCallIsUser before reaching here.
func (ctx *cilCostCtx) noteReturnType(t KeyWord) {
	if t == 0 {
		return // void call: nothing comes back, so nothing is held
	}
	for _, have := range ctx.retTypes {
		if have == t {
			return
		}
	}
	ctx.retTypes = append(ctx.retTypes, t)
}

// cilThisType stands for the 'this' reference a user call pushes before its
// arguments; it is spilled like any other live value and is its own type.
const cilThisType KeyWord = -1

// noteSpill records that a preemption point -- a call -- is reached with the
// values in ctx.live on the evaluation stack.
//
// The charge is NOT accumulated per site.  A method's migration frame holds
// spill storage once, and it is allocated PER TYPE: enough slots of each type
// for the most values of that type live at any one preemption point.  A second
// statement spilling no more of any type raises nothing (C62, measured live
// 2026-08-12).
//
// Per type, not per depth: measured live 2026-12-12 with slbench, a method
// with one call site spilling (this, integer, integer) and another spilling
// (this, integer, string) pays for FOUR slots -- re-ordering both down to
// (this, integer) saved 88 bytes, where one site alone saved 40-44 and two
// all-integer sites saved 48.  Two sites spilling (this, integer, string) and
// (this, string, integer) cost the same as two of the first shape (1908 both),
// so the stack position does not matter, only the count per type.  This is
// what made the model credit the spill reordering in samples/optimizer-test.lsl
// with 40 bytes where SL measured 96.
func (ctx *cilCostCtx) noteSpill() {
	if len(ctx.live) == 0 {
		return
	}
	counts := map[KeyWord]int{}
	for _, t := range ctx.live {
		counts[t]++
	}
	if ctx.spillMax == nil {
		ctx.spillMax = map[KeyWord]int{}
	}
	grew := false
	for t, n := range counts {
		if n > ctx.spillMax[t] {
			ctx.spillMax[t] = n
			grew = true
		}
	}
	if grew {
		slots := 0
		for _, n := range ctx.spillMax {
			slots += n
		}
		ctx.maxSpill = slots * cilCallSpill
	}
}

// exprCostLive costs e with values of the given types further live on the
// evaluation stack -- i.e. e is evaluated after siblings whose results must
// survive any call inside e.  Restores the stack before returning.
func (ctx *cilCostCtx) exprCostLive(e Expression, live ...KeyWord) int {
	n := len(ctx.live)
	ctx.live = append(ctx.live, live...)
	cost := ctx.exprCost(e)
	ctx.live = ctx.live[:n]
	return cost
}

// exprTypes returns the result types of es, in order.
func exprTypes(es []Expression) []KeyWord {
	ts := make([]KeyWord, len(es))
	for i, e := range es {
		if e != nil {
			ts[i] = e.GetType()
		}
	}
	return ts
}

// buildSlotMapParts assigns a CIL slot number to every local VariableDecl in
// body (excluding params) and returns an initialized cilCostCtx.
// The caller must populate ctx.globalSrcs before the cost walk.
func buildSlotMapParts(params []*Variable, body *Block) *cilCostCtx {
	ctx := &cilCostCtx{
		localSlot:  make(map[*Source]int),
		localType:  make(map[*Source]KeyWord),
		paramSrcs:  make(map[*Source]bool),
		globalSrcs: make(map[*Source]bool),
	}
	// Record parameter Sources so we can distinguish them from locals.
	for _, p := range params {
		if p.Source != nil {
			ctx.paramSrcs[p.Source] = true
		}
	}
	// Walk the body to assign CIL slot numbers to local VariableDecl nodes.
	if body != nil {
		body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			vd, ok := n.(*VariableDecl)
			if !ok || vd.Source == nil {
				return true
			}
			// Skip parameters (they are args, not locals).
			if ctx.paramSrcs[vd.Source] {
				return true
			}
			// Assign slot only once (handles re-declarations in inner scopes).
			if _, already := ctx.localSlot[vd.Source]; !already {
				ctx.localSlot[vd.Source] = ctx.nextSlot
				ctx.localType[vd.Source] = vd.Type
				ctx.nextSlot++
				ctx.locals = append(ctx.locals, vd.Type)
			}
			return true
		})
	}
	return ctx
}

// buildSlotMap is a convenience wrapper around buildSlotMapParts for functions.
func buildSlotMap(f *Function) *cilCostCtx {
	return buildSlotMapParts(f.Parameters, f.Body)
}

// storeBySlot returns the byte count of the stloc instruction for slot.
func storeBySlot(slot int) int {
	if slot <= 3 {
		return 1 // stloc.0 .. stloc.3
	}
	return 2 // stloc.s N
}

// loadBySlot returns the byte count of the ldloc instruction for slot.
func loadBySlot(slot int) int {
	if slot <= 3 {
		return 1 // ldloc.0 .. ldloc.3
	}
	return 2 // ldloc.s N
}

// storeSrc returns the store instruction size for the given source.
func (ctx *cilCostCtx) storeSrc(src *Source) int {
	slot, ok := ctx.localSlot[src]
	if !ok {
		return 2 // unknown local: use 2-byte form as conservative estimate
	}
	return storeBySlot(slot)
}

// loadSrc returns the load instruction size for the given source.
func (ctx *cilCostCtx) loadSrc(src *Source) int {
	slot, ok := ctx.localSlot[src]
	if !ok {
		return 2
	}
	return loadBySlot(slot)
}

// exprStmtCost returns the cost of evaluating e in statement position, where
// any value it leaves on the stack is discarded with a 'pop'.  Used for
// expression statements (via stmtCost), for-loop init and post expressions,
// and the elements of an ExprList (each sub-expression of a comma list is a
// discarded statement).  Returns 0 for nil.
func (ctx *cilCostCtx) exprStmtCost(e Expression) int {
	if e == nil {
		return 0
	}
	// An ExprList is itself a sequence of discarded statements; delegate so
	// each sub-expression pays its own discard and we don't add an extra pop
	// on top.
	if el, ok := e.(*ExprList); ok {
		total := 0
		for _, sub := range el.Exprs {
			total += ctx.exprStmtCost(sub)
		}
		return total
	}
	cost := ctx.exprCost(e)
	if e.GetType() != 0 {
		cost++ // discard the result
	}
	return cost
}

// exprCost returns the estimated CIL bytes needed to push the result of e onto
// the evaluation stack.  It does NOT include any subsequent store instruction.
func (ctx *cilCostCtx) exprCost(e Expression) int {
	if e == nil {
		return 0
	}
	switch e := e.(type) {
	case *IntConstant:
		return 5 // ldc.i4 N (Linden compiler always uses the 5-byte long form)

	case *FloatConstant:
		return 9 // ldc.r8 (64-bit double)

	case *StringConstant, *StringLiteral:
		// ldstr <token>.  The characters themselves are NOT here: they live
		// once per script in the PE user-string heap, charged by
		// cilStringHeap from CILScriptCost.  Charging them here would invent
		// a per-occurrence cost that interning does not levy, and would bias
		// shouldAutoInline against string-heavy helpers (C61).
		return 5

	case *LValue:
		return ctx.lvalueCost(e)

	case *CompoundExpression:
		if e.Expr != nil {
			return ctx.exprCost(e.Expr)
		}
		return 0

	case *Binop:
		return ctx.binopCost(e)

	case *Prefix:
		return ctx.prefixCost(e)

	case *Postfix:
		return ctx.postfixCost(e)

	case *Call:
		ctx.hasCalls = true
		// The call is a preemption point reached with the ctx.live values
		// live; that is what the method's frame may have to spill.  The charge
		// is levied once per method, on the maximum -- see noteSpill.
		ctx.noteSpill()
		return ctx.callCost(e)

	case *Typecast:
		return ctx.typecastCost(e)

	case *Vector:
		// <x, y, z>: load each component + call CreateVector (5 bytes)
		return ctx.exprCost(e.X) + ctx.exprCost(e.Y) + ctx.exprCost(e.Z) + 5

	case *Quaternion:
		// <x, y, z, s>: load each component + call CreateQuaternion (5 bytes)
		return ctx.exprCost(e.X) + ctx.exprCost(e.Y) + ctx.exprCost(e.Z) + ctx.exprCost(e.S) + 5

	case *List:
		// [] or [expr, ...]: newobj ArrayList (5) + per-element add.  Each
		// element is dup + load + (box) + callvirt Add; value types pay an
		// extra box, so the overhead is 10 for int/float/vector/rotation and
		// 5 for the already-boxed string/key/list.
		//
		// A call in element i is a preemption point reached with the i
		// already-evaluated elements live, so it spills all of them (noteSpill,
		// via the pushed live types).  Element 0 is free, which is why moving the
		// only call-valued element to the front of a literal is worth ~40 bytes
		// an element -- measured in live SL, table in cilcost_spill_test.go.
		cost := 5
		for i, elem := range e.Exprs {
			cost += ctx.exprCostLive(elem, exprTypes(e.Exprs[:i])...) + listElemOverhead(elem.GetType())
		}
		return cost

	case *ExprList:
		// Comma-separated expression list used in for-loop init/post.  Each
		// sub-expression is evaluated as a statement: its value is discarded
		// with a 'pop' added by exprStmtCost.
		total := 0
		for _, expr := range e.Exprs {
			total += ctx.exprStmtCost(expr)
		}
		return total
	}

	// Unknown expression node: conservative overestimate.
	return 10
}

// nodeStmtCost returns the estimated CIL byte cost of a Node that is expected
// to be a Statement (e.g. an if/while/for body stored as Node).
func (ctx *cilCostCtx) nodeStmtCost(n Node) int {
	if n == nil {
		return 0
	}
	if stmt, ok := n.(Statement); ok {
		return ctx.stmtCost(stmt)
	}
	return 5 // conservative fallback
}

// lvalueCost returns the byte count of loading LValue lv onto the stack.
func (ctx *cilCostCtx) lvalueCost(lv *LValue) int {
	// When an LValue has a substituted Expr (from inline expansion),
	// delegate to that expression.
	if lv.Expr != nil {
		return ctx.exprCost(lv.Expr)
	}
	if lv.Source == nil {
		return 5 // unknown: conservative
	}
	if ctx.globalSrcs[lv.Source] {
		return 6 // ldarg.0 (1) + ldfld (5)
	}
	if ctx.paramSrcs[lv.Source] {
		if ctx.paramsAsLocals {
			return 2 // substituted argument: approximate as a local load
		}
		// autobench 2026-08-08: a live parameter read costs 5, not the 2 a
		// bare ldarg.s would.  Measured at statement level: `j;` = 6 (load +
		// pop), `j+j;` = 12, `x = j >> 2;` = 22 = 5+5+5+6+1 -- Linden's
		// codegen does something fatter than clean CIL for parameters.
		return cilParamLoad
	}
	return ctx.loadSrc(lv.Source) // 1 (slot 0-3) or 2 (slot 4+)
}

// assignStoreCost returns the byte count of the store sequence for an
// assignment to LValue lv (NOT in a VariableDecl initializer, so a 'dup' is
// emitted to leave the assigned value on the stack as the expression's
// result).  Per the exprCost contract the result is left on the stack; the
// statement-level discard 'pop' is added once by stmtCost and is NOT
// included here.
// fieldStoreCost is what storing into ONE COMPONENT of a vector or rotation
// costs -- `v.x = f` -- where fb is the `.` operator on the left of the store.
//
// It is a read-modify-write and not a store: the whole value is loaded, one
// component replaced, and the whole value written back.  Until 2026-08-25 this
// fell through the `*LValue` type assertion above and was charged a flat 5,
// with the base never costed at all.  Forty stores into a LOCAL vector measured
// 9 bytes each above that, and forty into a GLOBAL 17 -- so the base's own
// access is in there too, which is why the two differ by the same 8 that
// separates a global field access from a local slot elsewhere in this file.
//
// A component of a PARAMETER is charged as a local: no probe covers it, and the
// parameter penalties elsewhere are already in exprCost for the base.
func (ctx *cilCostCtx) fieldStoreCost(fb *Binop) int {
	base, ok := fb.Left.(*LValue)
	if !ok || base.Source == nil {
		return cilFieldStore
	}
	if ctx.globalSrcs[base.Source] {
		return cilFieldStoreGlobal
	}
	return cilFieldStore
}

func (ctx *cilCostCtx) assignStoreCost(lv *LValue) int {
	if lv.Source == nil {
		return 4
	}
	if ctx.globalSrcs[lv.Source] {
		// ldarg.0(1) + stfld(5) + ldarg.0(1) + ldfld(5) = 12
		return 12
	}
	if ctx.paramSrcs[lv.Source] {
		if ctx.paramsAsLocals {
			return 3 // substituted argument: approximate as a local store
		}
		// autobench 2026-08-08: a live parameter store in an assignment costs
		// 6, not dup+starg's 3 (`x = 0;` = 12 = 5+6+1).
		return cilParamStore
	}
	// local: dup(1) + stloc.N(1-2)
	return 1 + ctx.storeSrc(lv.Source)
}

// arithOpCost returns the byte cost of an arithmetic operator (+, -, *, /, %,
// or the matching op-assign form) given its operator and operands.  Any string,
// list, vector, or rotation operand makes the operator a runtime call (~5
// bytes): string/list concatenation, vector/rotation arithmetic, and the vector
// dot/cross products (which take vector operands even when the result is a
// float).  For native integer/float operands, autobench shows +/*/their
// op-assigns compile to a 1-byte opcode, but -, /, % cost ~4 bytes more (the
// subtract/divide/modulo runtime paths -- e.g. `p / 10` measures 4 bytes over
// `p + 10` at every storage class).
func arithOpCost(op KeyWord, left, right Expression) int {
	if isCallTypedOperand(left) || isCallTypedOperand(right) {
		return 5
	}
	switch op {
	case '-', '/', '%', SUB_ASSIGN, DIV_ASSIGN, MOD_ASSIGN:
		return 5
	}
	return 1
}

// exprContainsCall reports whether evaluating e performs a function call.
// Used to charge cilCallSpill on value-producing operators that combine a
// call result (see binopCost).
func exprContainsCall(e Expression) bool {
	if e == nil {
		return false
	}
	found := false
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if _, ok := n.(*Call); ok {
			found = true
		}
		return !found // prune once a call is found
	})
	return found
}

// callSpillCost returns the spill charge for an expression that is evaluated
// with nLive values already on the evaluation stack.
//
// A call is a preemption point in Mono LSL: everything already on the stack has
// to be spilled to migration-safe storage across it and reloaded after.  The
// charge is therefore proportional to how MANY values are live at that point --
// not a flat per-call constant, which is what this model charged until
// 2026-08-06.
//
// It is also paid ONCE PER METHOD, on the deepest preemption point, not once
// per site (C62, measured 2026-08-12): the method-level walk therefore does not
// call this at all -- it tracks cilCostCtx.live and takes the per-type maximum
// in noteSpill.  What is left here is the STATEMENT-level view, which is what
// ListChainDelta needs: it compares two spellings of one statement, where the
// live count at the statement's own preemption points is exactly this.
//
// Measured in live Second Life 2026-08-06 with llGetUsedMemory (60 copies of a
// 20-element list literal whose only call-valued element moves along the list;
// elements evaluate left to right, so element i is reached with i live):
//
//	element index of the call    0      5     10
//	measured bytes over no-call  34    239    435
//
// which is the call's own cost plus 41.0 and 39.2 bytes per preceding element.
// The mirror-image measurement on a `(list)a + b + ...` chain, where operands
// evaluate RIGHT to left so the spilled siblings are the ones AFTER the call,
// gives 41.3 and 44.6 per operator (see binopCost, which gets the same effect
// for free from the nesting).
func callSpillCost(nLive int, e Expression) int {
	if nLive <= 0 || !exprContainsCall(e) {
		return 0
	}
	return nLive * cilCallSpill
}

// isCallTypedOperand reports whether an operand's type makes an arithmetic
// operator compile to a runtime call rather than a native opcode.
func isCallTypedOperand(e Expression) bool {
	if e == nil {
		// Defensive: an elided assignment's operand can be nil (see
		// binopCost, which already handles that case before reaching here).
		return false
	}
	switch e.GetType() {
	case STRING, LLKEY, LIST, VECTOR, QUATERNION:
		return true
	}
	return false
}

// listElemOverhead returns the per-element byte cost of appending a value of
// the given type to a list literal, excluding the cost of evaluating the
// element itself.  Value types are boxed (overhead 10); reference types
// (string/key/list) are not (overhead 5).
func listElemOverhead(t KeyWord) int {
	switch t {
	case STRING, LLKEY, LIST:
		return 5
	default:
		return 10
	}
}

// ListChainDelta returns the modelled CIL byte cost of the
// `(list)e0 + e1 + ...` chain form MINUS the `[e0, e1, ...]` literal form of
// the same elements.  Positive means the chain is the more expensive spelling
// and the literal should be kept.
//
// leftIsList says the literal is the right operand of a list-typed `+` whose
// left operand is also list-typed -- `X + [e...]`.  tightenListChains rewrites
// that shape to `((X + e0) + e1) + ...`, dropping the (list) cast and folding
// the append into the chain, so the two forms being compared are different
// there.  leftHasCall reports whether X itself contains a call; it is ignored
// unless leftIsList.
//
// Only the STRUCTURE is priced.  The elements' own evaluation costs are
// identical in the two forms and cancel exactly, so this needs no cilCostCtx
// and -- more importantly -- it is immune to every per-method term in the
// model: the migration base, the per-local migration cost and the one-time
// per-method offset of C60 are all paid once by the enclosing method whichever
// spelling it contains.  What is left is the part the model was validated on
// against live Second Life: the per-element overheads and the spill slopes.
//
// The two forms spill OPPOSITE halves of the list across a call, which is what
// makes this comparison worth making at all.  A list literal evaluates its
// elements left to right, so a call in element i is reached with the i
// preceding elements live; a `+` chain evaluates operands right to left, so the
// same call is reached with the n-1-i FOLLOWING elements live.  For a call near
// the front of a long list that turns a cheap spelling into an expensive one:
// measured 657 heap bytes on a 20-element list whose element 0 was a call
// (S19), which this model puts at 665.
func ListChainDelta(elems []Expression, leftIsList, leftHasCall bool) int {
	n := len(elems)
	if n == 0 {
		return 0
	}
	calls := make([]bool, n)
	for i, e := range elems {
		calls[i] = exprContainsCall(e)
	}

	// Literal form: newobj ArrayList (5) plus, per element, the boxing/Add
	// overhead and the spill of every element already evaluated before it.
	lit := 5
	for i, e := range elems {
		lit += listElemOverhead(e.GetType())
		lit += callSpillCost(i, e)
	}

	// Chain form: the (list) cast on the head element, then one list `+` per
	// remaining element.  Each `+` holds its already-evaluated right-hand
	// operand across everything to its left, so once any element to the left
	// contains a call, every `+` above it spills -- which is exactly what
	// binopCost charges through the nesting.
	chain := 0
	live := false
	// The (list) cast on the head element costs exactly one list append of a
	// value of that type -- see typecastCost.
	cast := listElemOverhead(elems[0].GetType())
	if leftIsList {
		// tightenListChains removes the cast, but only when the head element is
		// not itself a list (`X + (list)L` is not the same expression as
		// `X + L`).  The append's own `+` becomes the chain's first link, so
		// the chain is one operator longer and the append operator that the
		// literal form paid drops out; both cancel.  What does NOT cancel is X:
		// a call in X now spills at every link instead of only at the append.
		live = leftHasCall
		if elems[0].GetType() == LIST {
			chain += cast
		}
	} else {
		chain += cast
	}
	live = live || calls[0]
	for j := 1; j < n; j++ {
		chain += 5 // list `+` is a runtime call, not an opcode
		if live {
			chain += cilCallSpill
		}
		live = live || calls[j]
	}
	return chain - lit
}

// binopCost returns the CIL byte cost for a Binop expression.
func (ctx *cilCostCtx) binopCost(b *Binop) int {
	// elideAssignments nils the Left of an assignment Binop to mark the store
	// as dead: only its Right is still evaluated (for side effects).  This
	// mirrors Binop.String/GetType, which emit/type just the surviving side.
	// Honour the same convention here so the operator switch below never
	// dereferences a nil operand (arithOpCost -> isCallTypedOperand).
	switch {
	case b.Left == nil && b.Right == nil:
		return 0
	case b.Left == nil:
		return ctx.exprCost(b.Right)
	case b.Right == nil:
		return ctx.exprCost(b.Left)
	}

	// A value-producing operator raises the live depth of its LEFT operand by
	// one.  LSL evaluates operands right-to-left, so for "A op B" the model
	// evaluates B first (its result sits on the stack) and A second; a call
	// inside A is therefore reached with B's already-computed value live and
	// spills it.  A call in the right operand runs first with nothing held
	// across it, so it adds no depth.  (The plain '=' store and the '.' field
	// read never spill.)  The charge itself is levied once per method on the
	// deepest such point -- see noteSpill.
	switch b.Op {
	case '=':
		// Assignment expression: evaluate rhs, then store.  No spill: the
		// result is stored directly, not fed to another operator.
		ec := ctx.exprCost(b.Right)
		if lv, ok := b.Left.(*LValue); ok {
			return ec + ctx.assignStoreCost(lv)
		}
		if fb, ok := b.Left.(*Binop); ok && fb.Op == '.' {
			return ec + ctx.fieldStoreCost(fb)
		}
		return ec + 5

	case '+', '-', '*', '/', '%':
		// left operand + right operand + operator.  Integer/float +/* are a
		// 1-byte opcode; -, /, % cost more, and string/list/vector/rotation
		// operands make it a call (see arithOpCost).
		return ctx.exprCostLive(b.Left, b.Right.GetType()) + ctx.exprCost(b.Right) + arithOpCost(b.Op, b.Left, b.Right)

	case '&', '|', '^':
		return ctx.exprCostLive(b.Left, b.Right.GetType()) + ctx.exprCost(b.Right) + 1

	case SHIFT_LEFT, SHIFT_RIGHT:
		// shl / shr: the LSL compiler masks the shift count before shifting,
		// so the measured op cost is 5 bytes, not the bare 1-byte opcode.
		return ctx.exprCostLive(b.Left, b.Right.GetType()) + ctx.exprCost(b.Right) + 5

	case '<', '>':
		// reversed operands + clt/cgt (2-byte 0xFE prefix opcode)
		return ctx.exprCost(b.Right) + ctx.exprCostLive(b.Left, b.Right.GetType()) + 2

	case LEQ, GEQ:
		// reversed + cgt/clt (2) + NOT (ldc.i4.0(1) + ceq(2)) = +5
		return ctx.exprCost(b.Right) + ctx.exprCostLive(b.Left, b.Right.GetType()) + 5

	case EQ:
		// ceq (2 bytes)
		return ctx.exprCostLive(b.Left, b.Right.GetType()) + ctx.exprCost(b.Right) + 2

	case NEQ:
		// ceq(2) + ldc.i4.0(1) + ceq(2) = +5
		return ctx.exprCostLive(b.Left, b.Right.GetType()) + ctx.exprCost(b.Right) + 5

	case BOOLEAN_AND:
		// short-circuit && materializing a 0/1 result; measured op overhead
		// (branches + result) is 10 bytes beyond the operands.  No call spill:
		// the operands are branched on, not combined while one is held live
		// across the other's call.
		return ctx.exprCost(b.Left) + ctx.exprCost(b.Right) + 10

	case BOOLEAN_OR:
		// short-circuit ||; measured op overhead is 7 bytes.  No call spill
		// (see BOOLEAN_AND).
		return ctx.exprCost(b.Left) + ctx.exprCost(b.Right) + 7

	case '.':
		// Vector/rotation field read: ldloca.s (2) + ldfld (5) = 7.
		// The left-side ldloc is replaced by ldloca.s (same 2 bytes regardless
		// of slot), so we do not add the left operand's exprCost.
		return 7

	case ADD_ASSIGN, SUB_ASSIGN, MUL_ASSIGN, DIV_ASSIGN, MOD_ASSIGN:
		// op-assign: load lvalue, load rhs, op, then store.  As with the
		// plain arithmetic ops, the operator is a call for string, list,
		// vector, and rotation operands and a 1-byte opcode otherwise.
		op := arithOpCost(b.Op, b.Left, b.Right)
		lv, ok := b.Left.(*LValue)
		if !ok {
			return ctx.exprCostLive(b.Left, b.Right.GetType()) + ctx.exprCost(b.Right) + op + 5
		}
		// The lvalue is loaded after the right-hand side, so a call in a
		// substituted lvalue expression is reached with the rhs live.
		loadCost := ctx.exprCostLive(lv, b.Right.GetType())
		storeCost := ctx.assignStoreCost(lv)
		return loadCost + ctx.exprCost(b.Right) + op + storeCost
	}

	// Unrecognised operator: conservative fallback.
	return ctx.exprCost(b.Left) + ctx.exprCost(b.Right) + 1
}

// incDecCost returns the CIL byte cost for a prefix or postfix
// increment/decrement on LValue lv.  The full statement sequence is:
//
//	ldloc.N, ldloc.N, ldc.i4.1, add/sub, dup, stloc.N, pop, pop
//
// Per the exprCost contract this returns the value-on-stack cost (one 'pop'
// removed); the statement-level discard 'pop' is added once by stmtCost.
func (ctx *cilCostCtx) incDecCost(lv *LValue) int {
	if lv == nil || lv.Source == nil {
		return 9
	}
	if ctx.globalSrcs[lv.Source] {
		// Global ++/-- approximate: 19 bytes (value-on-stack form).
		return 19
	}
	if ctx.paramSrcs[lv.Source] {
		if ctx.paramsAsLocals {
			return 10 // substituted argument: the old ldarg-based estimate
		}
		// autobench 2026-08-08: `++x;` on a parameter measures 14 as a
		// statement, so 13 in value-on-stack form (the statement pop is
		// added by stmtCost).
		return 13
	}
	load := ctx.loadSrc(lv.Source)   // 1 or 2
	store := ctx.storeSrc(lv.Source) // 1 or 2
	// ldloc + ldloc + ldc.i4.1 + add/sub + dup + stloc + pop
	return load + load + 1 + 1 + 1 + store + 1
}

// prefixCost returns the CIL byte cost for a prefix expression (++i, --i,
// unary -, !, ~).
func (ctx *cilCostCtx) prefixCost(p *Prefix) int {
	switch p.Op {
	case INC_OP, DEC_OP:
		lv, ok := p.Right.(*LValue)
		if !ok {
			return 10
		}
		return ctx.incDecCost(lv)
	case '!':
		// boolean NOT: ldc.i4.0(1) + ceq(2) = 3 extra bytes after operand
		return ctx.exprCost(p.Right) + 3
	case '-':
		// unary minus: neg (1 byte)
		return ctx.exprCost(p.Right) + 1
	case '~':
		// bitwise NOT: not (1 byte)
		return ctx.exprCost(p.Right) + 1
	}
	return ctx.exprCost(p.Right) + 1
}

// postfixCost returns the CIL byte cost for a postfix increment/decrement
// (i++ or i--).
//
// Postfix is NOT the same cost as prefix, contrary to what this said until
// 2026-08-08: autobench measures `x++;` at 20 against `++x;` at 14 as
// statements (parameter x), a consistent +6 for keeping the old value
// around.  Only the parameter case has been measured; the surcharge is
// applied to every storage class pending a local/global measurement.
func (ctx *cilCostCtx) postfixCost(p *Postfix) int {
	lv, ok := p.Left.(*LValue)
	if !ok {
		return 10 + cilPostfixExtra
	}
	return ctx.incDecCost(lv) + cilPostfixExtra
}

// callCost returns the CIL byte cost for a Call expression.
//
// Per-argument cost is the argument expression's own load cost (exprCost),
// which autobench confirms is exactly right (e.g. +6 per global-int argument
// for both built-in and user calls).  The error in the old model was the call
// BASE: it charged only the bare call opcode (5), but a call site in Mono LSL
// carries substantial fixed overhead -- argument marshalling, the runtime
// dispatch wrapper, and a per-call migration checkpoint.  autobench measures a
// 0-arg call base of ~31 bytes (built-in) and ~48 bytes (user), and a
// value-returning call costs ~10 (built-in) / ~13 (user) more than a void one
// to bring the result back onto the evaluation stack.  (The result's
// subsequent store/discard is counted by assignStoreCost / the statement pop,
// not here.)
func (ctx *cilCostCtx) callCost(c *Call) int {
	// A user-defined function is an instance method of the script class;
	// built-in library functions are static calls.  Both resolve to a
	// *Function, but a built-in is a signature only (nil Body) while a user
	// function has a body.
	user := cilCallIsUser(c)
	base, ret := cilBuiltinCallBase, cilBuiltinCallRet
	if user {
		base, ret = cilUserCallBase, cilUserCallRet
	}
	if c.GetType() == 0 {
		ret = 0 // void call leaves nothing on the stack
	}
	// A BUILT-IN's returned value lands in a migratable temp of its own type,
	// one per distinct return type per method; the charge is levied in
	// cilCallableCost's migration block, not here (a bump to `ret` would be per
	// call, which the C60 probes rule out).  Noted whether the result is
	// consumed or discarded.
	//
	// A USER call is noted for NOTHING: the temp is measured at exactly zero for
	// it (C87, 2026-08-13).  The per-call `ret` above is unaffected -- that is
	// the value coming back onto the evaluation stack, which does happen.
	if !user {
		ctx.noteReturnType(c.GetType())
	}
	// Nested-call spill: a call inside an argument is a preemption point, and
	// what it costs is the number of values already on the stack when it is
	// reached.  LSL evaluates call arguments LEFT TO RIGHT, so argument i is
	// reached with i arguments live.  A user function is an INSTANCE method, so
	// its 'this' is pushed before argument 0 and is live too; a built-in is
	// static and pushes nothing.  Hence the cilThisType prefix.
	//
	// The first argument of a BUILT-IN call therefore costs no spill at all --
	// the very common `llOwnerSay((string)llGetOwner())` shape.  Charging it one
	// (as this did until 2026-08-06) overstated such a call site by ~40 bytes,
	// which made call sites look twice as expensive as they are; that is exactly
	// the number shouldAutoInline and the CSE threshold are decided on.
	//
	// Measured in live SL 2026-08-06; both cases are in cilcost_spill_test.go.
	// The two shapes that separate them, at 100 copies:
	//
	//	llOwnerSay((string)llGetOwner())  vs cached  measured delta   0  (no spill)
	//	g_0(llGetFreeMemory())            vs cached  measured delta  +5  (one spill)
	var prefix []KeyWord
	if user {
		prefix = []KeyWord{cilThisType}
	}
	argCost := 0
	for i, a := range c.Parameters {
		argCost += ctx.exprCostLive(a, append(prefix, exprTypes(c.Parameters[:i])...)...)
	}
	return argCost + base + ret
}

// typecastCost returns the CIL byte cost for a Typecast expression.
func (ctx *cilCostCtx) typecastCost(t *Typecast) int {
	inner := ctx.exprCost(t.Value)
	// The parser never builds a cast of nothing, but a pass rewriting one
	// could leave it; price it as a cast from an unknown type rather than
	// panic (G4.7).
	var srcType KeyWord
	if t.Value != nil {
		srcType = t.Value.GetType()
	}
	switch t.Type {
	case INTEGER:
		switch srcType {
		case FLOAT:
			return inner + 1 // conv.i4
		default:
			return inner + 5 // call parse / static method
		}
	case FLOAT:
		switch srcType {
		case INTEGER:
			return inner + 1 // conv.r8
		default:
			return inner + 5
		}
	case STRING:
		// The free case is a string SOURCE, not a key one (C90, measured live
		// 2026-08-14 by the C89 vernier -- one more `llOwnerSay(X);` statement
		// in a method that already makes that call, so the call site itself
		// cancels and only the conversion is left):
		//
		//	llOwnerSay(s);            string local        28
		//	llOwnerSay((string)s);    ... cast anyway     28   identical, byte for byte
		//	llOwnerSay((string)k);    key local           36
		//	llOwnerSay(k);            ... cast omitted    36   identical, byte for byte
		//	llOwnerSay((string)x);    integer local       36
		//	llOwnerSay((string)f);    float local         36
		//
		// So a key is NOT a string at runtime: converting one costs the same 5
		// as converting an integer or a float, and writing the cast or leaving
		// it implicit makes no difference to what SL emits.  What is free is
		// (string) on something already a string, which this arm used to charge.
		// (The implicit form is still uncharged here -- llOwnerSay(k) carries no
		// Typecast node -- so the model reads 4 low on it; see CILCostModel.md.)
		switch srcType {
		case STRING:
			return inner // already a string: nothing is emitted
		default:
			return inner + 5 // call toString variant
		}
	case LLKEY:
		return inner // a (key) cast of a string: unmeasured, left at 0
	case VECTOR:
		return inner + 5
	case QUATERNION:
		return inner + 5
	case LIST:
		// `(list)x` is exactly the one-element literal `[x]` less the 5-byte
		// newobj, i.e. it costs one list APPEND of a value of x's type and
		// nothing else -- so it is 5 for the already-boxed string/key/list and
		// 10 for a boxed value type, the same split listElemOverhead makes.
		//
		// This was a flat 15 until 2026-08-06, which made the cast look 10 bytes
		// dearer than it is for a reference type and 5 for a value type, and that
		// is the whole cost difference between a list literal and the
		// `(list)a + b + ...` chain RewriteListLiterals builds from it.  Measured
		// in live SL with llGetUsedMemory over 512 copies (1-byte resolution),
		// chain minus literal:
		//
		//	elements   1     2     3      model was    model now
		//	string    -5    -5    -5           +5           -5
		//	integer   -5   -10   -15        0/-5/-10   -5/-10/-15
		//
		// Both slopes were already right; only this intercept was wrong.
		return inner + listElemOverhead(srcType)
	default:
		return inner + 5
	}
}

// stmtCost returns the estimated CIL byte cost of a Statement.
func (ctx *cilCostCtx) stmtCost(s Statement) int {
	if s == nil {
		return 0
	}
	switch s := s.(type) {
	case *AStatement:
		if s.Node == nil {
			return 0
		}
		// AStatement may wrap a VariableDecl (declaration-as-statement).
		if vd, ok := s.Node.(*VariableDecl); ok {
			return ctx.varDeclCost(vd)
		}
		if e, ok := s.Node.(Expression); ok {
			// A value-producing expression used as a statement leaves its
			// result on the stack (exprCost contract); exprStmtCost adds the
			// single 'pop' that discards it.  assignStoreCost and incDecCost
			// deliberately omit that pop so this is the only place it lives.
			return ctx.exprStmtCost(e)
		}
		// AStatement may also wrap a nested Statement, e.g. a Block used as
		// the body of an if/while/for.
		if st, ok := s.Node.(Statement); ok {
			return ctx.stmtCost(st)
		}
		return 5

	case *VariableDecl:
		return ctx.varDeclCost(s)

	case *Return:
		if s.Expr != nil {
			return ctx.exprCost(s.Expr) + 1 // expr + ret(1)
		}
		return 1 // ret

	case *Sealed:
		// What is emitted is the block, not its pins.
		return ctx.stmtCost(s.body)

	case *Block:
		total := 0
		for _, stmt := range s.Statements {
			total += ctx.stmtCost(stmt)
		}
		return total

	case *If:
		// condition + brfalse(5) + then_body [+ br(5) + else_body]
		cost := ctx.exprCost(s.Expr) + 5 + ctx.nodeStmtCost(s.Body)
		if s.Else != nil {
			cost += 5 + ctx.nodeStmtCost(s.Else)
			// An if/else whose BOTH branches terminate costs two things the
			// model would otherwise miss.  It makes the method MIGRATE -- a
			// bare `integer f(integer a){ if (a>0) { return a; } else { return
			// 1; } }` measured 424 bytes a copy against 96 modelled, and the
			// gap scales with the frame's slots (three parameters instead of
			// one adds 96, three locals add 107), which is the signature of a
			// migrating frame and not of a constant.  And it costs
			// cilReturnElsePenalty on top, which is what a method that ALREADY
			// migrates pays for one: 485 measured against 467 without it.
			//
			// BOTH branches, not just the then.  A then that returns beside an
			// else that assigns needs neither: 88 measured against 84.
			if stmtTerminates(s.Body) && stmtTerminates(s.Else) {
				ctx.hasRetElse = true
				cost += cilReturnElsePenalty
			}
		}
		return cost

	case *While:
		// LabelTop: condition + brfalse(5) + body + back-edge.  autobench shows
		// the back-edge region costs cilLoopBack (~30), not a bare br(5): Mono
		// inserts a per-iteration event/time-slice checkpoint at every loop.
		ctx.hasLoop = true
		return ctx.exprCost(s.Expr) + 5 + ctx.nodeStmtCost(s.Body) + cilLoopBack

	case *Do:
		// LabelTop: body + condition + conditional back-edge (cilDoBack).
		// A do-while also holds one migratable temp for the method, paid once
		// -- see cilDoTempCost.
		ctx.hasLoop = true
		ctx.hasDo = true
		return ctx.nodeStmtCost(s.Body) + ctx.exprCost(s.Expr) + cilDoBack

	case *For:
		// For.Expr1 = init ExprList (may be nil) -- discarded statement
		// For.Expr2 = condition expression (may be nil) -- value tested by brfalse
		// For.Expr3 = post ExprList (may be nil) -- discarded statement
		// For.Body  = body Node
		ctx.hasLoop = true
		initCost := ctx.exprStmtCost(s.Expr1)
		condCost := ctx.exprCost(s.Expr2)
		postCost := ctx.exprStmtCost(s.Expr3)
		// init + LabelTop: condition + brfalse(5) + body + post + back-edge
		return initCost + condCost + 5 + ctx.nodeStmtCost(s.Body) + postCost + cilLoopBack

	case *Jump:
		return 5 // br LabelN (long form)

	case *Label:
		return 0 // labels occupy no CIL bytes

	case *EmptyStatement:
		return 0

	case *IReturn:
		return 1 // ret
	}

	// Conservative fallback for unrecognised statement types.
	return 5
}

// varDeclCost returns the estimated CIL byte cost of a VariableDecl.
func (ctx *cilCostCtx) varDeclCost(vd *VariableDecl) int {
	if vd.Source == nil {
		return 0
	}
	if ctx.globalSrcs[vd.Source] {
		// Global variable initialisation happens in .ctor, not in this function.
		return 0
	}
	if vd.Value == nil {
		// No explicit initializer: compiler emits the type's zero value.
		switch vd.Type {
		case INTEGER:
			// ldc.i4.0 (1) + stloc.N
			return 1 + ctx.storeSrc(vd.Source)
		case FLOAT:
			// ldc.r8 0.0 (9) + stloc.N
			return 9 + ctx.storeSrc(vd.Source)
		case STRING:
			// ldstr "" (5) + stloc.N
			return 5 + ctx.storeSrc(vd.Source)
		case LLKEY:
			// ldnull (1) + stloc.N.  NOT the ldstr "" (5) a string gets: C89's
			// closed form for k key locals, `48k + 4 + 2*(k odd)`, has a 4-byte
			// body-padding bump every SECOND declaration, which is two code
			// bytes per declaration and not six (C90).
			return 1 + ctx.storeSrc(vd.Source)
		case VECTOR:
			// A bare vector local costs MORE than `= <0, 0, 0>`: measured
			// live 2026-12-12 at +10 a declaration (migrating, non-migrating
			// and event bodies alike), so the literal's cost plus 10.
			// CanonicalZeroInits emits the literal for that reason.
			return 9*3 + 5 + 10 + ctx.storeSrc(vd.Source)
		case QUATERNION:
			// Likewise +12 over `= <0, 0, 0, 1>` (measured 2026-12-12).
			return 9*4 + 5 + 12 + ctx.storeSrc(vd.Source)
		case LIST:
			// newobj ArrayList (5) + stloc.N
			return 5 + ctx.storeSrc(vd.Source)
		default:
			return 5 + ctx.storeSrc(vd.Source)
		}
	}
	// Explicit initializer: declaration context uses no dup/pop.
	prev := ctx.inDeclInit
	ctx.inDeclInit = true
	cost := ctx.exprCost(vd.Value) + ctx.storeSrc(vd.Source)
	ctx.inDeclInit = prev
	return cost
}

// Migration cost table (per local variable type, when the method has calls).
//
// LLKEY was 40 until C90 (2026-08-14).  C89's vernier put the marginal cost of
// the k-th key local at 54 30 66 46 50 46 50 46 for k = 1..8, whose closed form
// is `cum(k) = 48k + 4 + 2*(k odd)`: a flat 48 per key, of which 2 are the
// declaration's code bytes (the `2*(k odd)` is those two bytes hitting the
// body's 4-byte padding every second declaration).  That leaves 46 for the slot
// itself.  The model had 40 here and 6 code bytes in varDeclCost, which summed
// to the right 46-per-key ON AVERAGE but put the padding bump in the wrong
// place, so a single key local read 6 low in exactly the phase most one- and
// two-key methods land in -- the whole of the C90 family.  With both halves
// right the model reproduces C89's key series to a cumulative 388 against a
// measured 388, and six of the eight marginals to the byte.
var cilLocalMigCost = map[KeyWord]int{
	INTEGER:    37,
	FLOAT:      40,
	STRING:     36,
	LLKEY:      46,
	VECTOR:     40,
	QUATERNION: 40,
	LIST:       36,
}

// twoSlotDiscount returns what a frame holding n migratable slots pays LESS
// than the sum of those n slots: 16 bytes when n is exactly two, and nothing
// otherwise (C89).  See cilTwoSlotDiscount for the measurement.
// slicesContains reports whether ts holds t.  Spelled out rather than pulled
// from the standard library because retTypes is a handful of entries and this
// file has no other need of the import.
func slicesContains(ts []KeyWord, t KeyWord) bool {
	for _, x := range ts {
		if x == t {
			return true
		}
	}
	return false
}

func twoSlotDiscount(n int) int {
	if n == 2 {
		return cilTwoSlotDiscount
	}
	return 0
}

// localMigCost returns the per-variable migration state-save cost for a
// variable of the given type when the method makes any call.  Parameters
// incur this cost too, at the same per-type rate as locals.
func localMigCost(t KeyWord) int {
	if c, ok := cilLocalMigCost[t]; ok {
		return c
	}
	return 40 // conservative for unknown types
}

const (
	cilNameBase = 16 // fixed per-method PE metadata overhead
	// cilReturnElsePenalty is what an if/else with BOTH branches terminating
	// costs beyond making the method migrate (see stmtCost *If).
	cilReturnElsePenalty = 24

	cilMigrationBase = 269 // migration checkpoint base when the method migrates

	// cilRetTempCost is the migratable slot a method holds for each DISTINCT
	// return type among its BUILT-IN calls (C60/C87).  It is flat: unlike a
	// local, a return temp costs the same whatever the type (C88, live
	// 2026-08-13 -- see cilcost_spill_test.go's C88 rows, where one call each of
	// four differently-typed built-ins read byte-identical).  Fitted at 35.8-36.7
	// from the same round: the void-call method base is 308.9 per copy, a
	// value-returning built-in call 38.4 and a void one 28.2.
	cilRetTempCost = 36

	// cilTwoSlotDiscount is what a method holding EXACTLY TWO migratable slots
	// pays less than the sum of those two slots (C89, live 2026-08-14).
	//
	// The slots are counted together whatever fills them -- locals, parameters
	// and built-in return temps are one pool, which is why this is levied here
	// and not inside either of the per-carrier terms.  Measured by a vernier on
	// the 512-byte quantiser (sl_bench/kthv.py: hold the copy count fixed and
	// substitute one shape for the other, so the STEP SPACING of the staircase
	// measures the increment; every figure below is bounded to under a byte and
	// resolves to a single integer).  Marginal cost of the k-th slot:
	//
	//	int locals   41 25 53 37 37 41 37 37 37 41   (k = 1..10)
	//	key locals   54 30 66 46 50 46 50 46         (k = 1..8)
	//	return temps 41 22 49 33 38 42 38            (k = 1..7)
	//
	// (Four of those figures had a bound spanning two integers; the value shown
	// is the one the closed form below picks, and the bound admits it.)
	//
	// Every one of those series is a constant per-slot rate plus a 4-byte
	// sawtooth -- the method body's 4-byte padding, one code byte per int
	// declaration and two per key one, so the bump falls every 4th slot for
	// integers and every 2nd for keys -- EXCEPT that k=2 is 16 low and k=3 is
	// 16 high, so the running total is back on the line from three slots on.
	// Only k=2 is off it.  For the running total over a 0-slot frame,
	//
	//	integer  cum(k) = 37k + 4 + 4*ceil((k-1)/4)   k = 1 and 3..10
	//	key      cum(k) = 48k + 4 + 2*(k odd)         k = 1 and 3..8
	//
	// reproduce every count to the BYTE, and k=2 lands 16 below both.  Ten
	// counts for the integer series on purpose: a dip at exactly two is only
	// worth believing if the line continues past it, and it does.
	//
	// It is one pool and not three: an int local added to a method that already
	// holds a return temp costs 21, not the 41 it costs alone; added to a method
	// that already holds a temp AND a local it costs 53, the third-slot price.
	// A method with a parameter pays 25 for its first local, the second-slot
	// price.  The mixed-type pair confirms the frame is a plain sum otherwise:
	// key-then-int and int-then-key both total 75.
	cilTwoSlotDiscount = 16

	cilParamCost = 6 // PE Param table row cost per explicit parameter

	// Live parameter access (autobench 2026-08-08, statement-mode marginals
	// against Agni; see slgo/doc/memory2.md and testdata/autobench-atoms.json).
	// A parameter read measures 5 and an assignment store 6 -- well above the
	// bare ldarg.s(2)/dup+starg(3) this model assumed before calibration.
	// The old values remain in use for InlineCodeSize, where they stand in
	// for the substituted argument's local access.
	cilParamLoad  = 5
	cilParamStore = 6

	// cilPostfixExtra is what x++ costs over ++x (autobench 2026-08-08:
	// 20 vs 14 as parameter statements).
	cilPostfixExtra = 6

	// Call-site costs (autobench-calibrated 2026-06-02).  The base is the
	// 0-argument call cost; arguments are added separately as their own load
	// cost.  ret is the extra cost a value-returning call pays to bring its
	// result onto the evaluation stack (0 for void).
	cilBuiltinCallBase = 31
	cilBuiltinCallRet  = 10
	cilUserCallBase    = 48
	cilUserCallRet     = 13

	// Loop back-edge cost (autobench-calibrated 2026-06-02, then trimmed 1
	// byte 2026-08-25): the per-iteration region after a loop body costs far
	// more than a bare br(5) because Mono inserts an event/time-slice
	// checkpoint at every back-edge.  while/for pay cilLoopBack; do-while's
	// single bottom test pays cilDoBack.  Forty empty `while (u0 > n) {}`
	// against one, sized to the byte, were 1.03 bytes a copy over the old 31;
	// the same shape of `for` and the extra copies of `do` agreed.  The 4-byte
	// BodySize quantum absorbs a 1-byte CodeSize change on a single loop and
	// shows it on many, which is why the 2026-06-02 autobench of one loop
	// could not have seen this.
	cilLoopBack = 30
	cilDoBack   = 37

	// cilDoTempCost is what a method holding any do-while pays once, on top
	// of the per-loop IL.  Measured live 2026-08-25: the first `do {} while
	// (u0 > 0)` in extra() cost 36 bytes over the matching `while`, and a
	// 40th do over the first cost only the per-loop 50 (model 51, the same
	// 1-byte overcharge as while/for).  An int local already in the frame
	// did not eat it -- still +36 -- so this is not a slot in the C89 pool
	// and does not take the two-slot discount.  It is per method, not per
	// loop, which is why sl_bench's statement-marginal do-vs-while of +2
	// (the IL difference) never saw it.
	cilDoTempCost = 36

	// cilFieldStore and cilFieldStoreGlobal are what `v.x = f` costs, for a
	// local and a global base.  A component store is a read-modify-write of
	// the whole vector, so it is dearer than a plain store; measured live
	// 2026-08-25 at 9 and 17 bytes above the flat 5 this used to be charged.
	cilFieldStore       = 14
	cilFieldStoreGlobal = 22

	// cilCallSpill is what ONE live value costs when a call preempts the method
	// with that value on the evaluation stack: it is spilled to migration-safe
	// storage and reloaded.  It is charged per LIVE VALUE, not per call -- see
	// callSpillCost for the argument and list-element cases, and binopCost,
	// which gets the same effect from operator nesting because operands
	// evaluate right to left.
	//
	// autobench 2026-06-02: `x = call + 1` costs ~40 more than `x = var + 1`,
	// and each further operator over a call-containing expression adds another
	// ~40 (`call*a+b` -> ~80).  Live SL 2026-08-06 puts it at 39.2-44.6 across
	// six independent points, so 40 stands.
	cilCallSpill = 40

	// CILCallOverhead is the per-call-site overhead removed when a user-defined
	// function is inlined: the call base.  Inlining a call site replaces
	// "evaluate args; call f" with f's body acting on those args, so the args
	// remain but this fixed call cost disappears.  cilCallOverhead adds the
	// value-return cost for a value-returning function.
	CILCallOverhead = cilUserCallBase
)

// cilCallOverhead returns the per-call-site cost removed when user function f
// is inlined: the call base, plus -- for a value-returning function -- the cost
// of bringing the result onto the evaluation stack.  Argument evaluation
// happens in both the called and inlined forms, so it is not part of the
// removed overhead.
func cilCallOverhead(f *Function) int {
	if f != nil && f.Return != 0 {
		return cilUserCallBase + cilUserCallRet
	}
	return cilUserCallBase
}

// stmtTerminates reports whether executing n always transfers control away
// (via return) so that control cannot fall through to the following
// instruction.  When a function body terminates, the compiler does not append
// a trailing 'ret' -- the returns already emit one on every path.  An if
// terminates only when it has an else and both arms terminate; an if that can
// fall through (no else, or a non-terminating arm) does not.
//
// This is SL's own syntactic "all code paths return a value" rule, so it has
// two callers: the cost model (which mirrors what the real compiler emits) and
// TerminateFallThroughFunctions (which has to predict what the real compiler
// will REJECT).
//
// *Jump is absent on purpose.  SL does not follow jumps, so a path ending in
// one does not return as far as its check is concerned -- which is exactly the
// property TerminateFallThroughFunctions exists to compensate for.  Do not
// "fix" that by conflating this with returns() in optimize-check.go, which
// deliberately answers the opposite way; see the note there.
func stmtTerminates(n Node) bool {
	switch s := n.(type) {
	case *Return, *IReturn:
		return true
	case *AStatement:
		return stmtTerminates(s.Node)
	case *Sealed:
		return stmtTerminates(s.body)
	case *Block:
		// Skip a trailing NoStatement (see blockTail): it emits nothing, so
		// SL's syntactic check sees the statement before it as the block's
		// tail.  Without this a block ending in `<returning block>; NoStatement`
		// looks non-terminating and TerminateFallThroughFunctions appends a
		// dead `return`, which SL warns about as unreachable code (R1).
		if tail := blockTail(s); tail != nil {
			return stmtTerminates(tail)
		}
		return false
	case *If:
		return s.Else != nil && stmtTerminates(s.Body) && stmtTerminates(s.Else)
	}
	return false
}

// CILFunctionCost estimates the CIL memory cost of user-defined function f
// within script s.  It returns a zero CILCost for functions with no body.
//
// The estimate is suitable for the auto-inline break-even formula:
//
//	Inline when N*(C-I) < D, where:
//	  D = cost.RuntimeBytes   -- cost of keeping the definition
//	  C = cost.CodeSize       -- instruction bytes of the function body
//	  I = CILCallOverhead     -- bytes removed per call site when inlined
//	  N = number of call sites
//
// cilBuildGlobalSrcs returns a set of *Source for every top-level
// *VariableDecl in s.Globals.  Used to populate cilCostCtx.globalSrcs.
func cilBuildGlobalSrcs(s *Script) map[*Source]bool {
	globalSrcs := map[*Source]bool{}
	if s != nil && s.Globals != nil {
		for _, g := range s.Globals.Globals {
			vd, ok := g.(*VariableDecl)
			if !ok || vd.Source == nil {
				continue
			}
			globalSrcs[vd.Source] = true
		}
	}
	return globalSrcs
}

// cilCallableCost computes the CILCost for a callable (function or event)
// given its parameters, body, and name length.
func cilCallableCost(params []*Variable, body *Block, nameLen int, globalSrcs map[*Source]bool) CILCost {
	ctx := buildSlotMapParts(params, body)
	ctx.globalSrcs = globalSrcs

	codeSize := 0
	for _, stmt := range body.Statements {
		codeSize += ctx.stmtCost(stmt)
	}
	// The compiler appends a final 'ret' only when control can fall off the
	// end of the body.  A body that always returns (a trailing return, or an
	// if/else whose arms all return) emits that 'ret' itself on every path
	// (counted by stmtCost), so adding one here would double it.
	if !stmtTerminates(body) {
		codeSize++
	}
	// The call spill is charged ONCE per method, sized by the deepest
	// preemption point in it (C62): the migration frame has to be able to hold
	// the largest live set any one call presents, and it is allocated once.
	// Two equally deep statements cost one spill, and a shallower statement
	// beside a deeper one costs none.
	codeSize += ctx.maxSpill

	// Second walk with parameters priced as locals: the body as an inlined
	// copy would cost it.  Same slot map, fresh flags; the hasCalls/hasLoop
	// results are identical by construction so the first walk's are kept.
	inlineCtx := buildSlotMapParts(params, body)
	inlineCtx.globalSrcs = globalSrcs
	inlineCtx.paramsAsLocals = true
	inlineSize := 0
	for _, stmt := range body.Statements {
		inlineSize += inlineCtx.stmtCost(stmt)
	}
	if !stmtTerminates(body) {
		inlineSize++
	}
	// One copy of the body brings its own deepest preemption point with it.
	// (Two copies in one caller do not cost two spills -- the max absorbs the
	// second -- so this overstates a body inlined at several sites into the
	// SAME caller by up to one spill; see Documentation/CILCostModel.md.)
	inlineSize += inlineCtx.maxSpill

	bodySize := (12 + codeSize + 3) &^ 3

	// Compute migration cost.  A method migrates (saves its frame at a
	// checkpoint) when it makes any call OR contains any loop -- autobench
	// shows a loop-only, call-free function still pays the full migration base
	// (a call-free `for`/`while` function costs ~270 more than an equivalent
	// straight-line one).  Both locals and parameters occupy migratable slots
	// at the same per-type rate; parameters additionally pay the PE Param row
	// counted below.
	migration := 0
	migLocals := 0
	slots := 0
	if ctx.hasCalls || ctx.hasLoop || ctx.hasRetElse {
		for _, t := range ctx.locals {
			migLocals += localMigCost(t)
		}
		for _, p := range params {
			migLocals += localMigCost(p.GetType())
		}
		// A value-returning BUILT-IN call brings its result back into a
		// migratable temp slot, and the method holds ONE such slot per DISTINCT
		// return type -- not one per call site, and not one per method (C60,
		// measured live 2026-08-12; the table is in cilcost_spill_test.go under
		// "the RETURN TEMP").  A user call brings back no temp at all (C87,
		// measured live 2026-08-13), so ctx.retTypes holds built-in return
		// types only.
		//
		// The slot costs the SAME for every return type (C88, measured live
		// 2026-08-13), which is why this is cilRetTempCost and not
		// localMigCost(t): localMigCost prices a LOCAL, and locals genuinely do
		// differ by type -- one int local measures +40.96 on this rig and one
		// key local +51.20.  A temp does not: one call each of llGetFreeMemory,
		// llGetOwner, llGetObjectName and llGetTime read BYTE-IDENTICAL at 100
		// copies (42788 all four), and so did two calls of each (46372).
		//
		// The temp does not share the local pool: a method holding int and key
		// temps still pays full price for an int and a key local added beside
		// them, so this sums on top of migLocals.
		//
		// It is deliberately NOT added to migLocals, which is MigLocalBytes --
		// the part of the frame an inlined copy re-instantiates PER COPY.  A
		// temp is per distinct type per method, so a second copy in the same
		// destination needs no second slot; charging it per copy would be the
		// over-correction this measurement rules out.
		migTemps := len(ctx.retTypes) * cilRetTempCost
		migration = cilMigrationBase + migLocals + migTemps
		// A do-while holds one extra migratable temp for the method, paid
		// once, not in the C89 slot pool (see cilDoTempCost).
		// ...and it SHARES the pool a value-returning built-in fills, so a
		// method that already holds an int temp gets the do-while's for
		// nothing.  Measured twice on two harnesses: `do { a = a - 1; } while
		// (a > 0)` costs 25 bytes over the matching `while` in a bare frame and
		// NOTHING at all -- 537 against 537 -- in one that already calls llAbs
		// (slbench 2026-08-25); a padding-crossing pair of empty loops gave 40
		// and 4 for the same two cases.
		if ctx.hasDo && !slicesContains(ctx.retTypes, INTEGER) {
			migration += cilDoTempCost
		}

		// Locals, parameters and return temps occupy ONE pool of migratable
		// slots, and a frame holding exactly two of them costs 16 less than
		// the two slots' own prices (C89).  Measured across all three carriers
		// and every mixture of them; see cilTwoSlotDiscount.  It is levied on
		// the whole frame, so it belongs here rather than in migLocals (which
		// is MigLocalBytes, a per-copy quantity) or in migTemps.
		slots = len(ctx.locals) + len(params) + len(ctx.retTypes)
		migration -= twoSlotDiscount(slots)
	}

	nParams := len(params)
	runtimeBytes := cilNameBase + nameLen + bodySize + nParams*cilParamCost + migration

	return CILCost{
		CodeSize:       codeSize,
		InlineCodeSize: inlineSize,
		BodySize:       bodySize,
		RuntimeBytes:   runtimeBytes,
		HasCalls:       ctx.hasCalls,
		HasLoop:        ctx.hasLoop,
		MigLocalBytes:  migLocals,
		Slots:          slots,
		RetTypes:       ctx.retTypes,
	}
}

func CILFunctionCost(s *Script, f *Function) CILCost {
	if f == nil || f.Body == nil {
		return CILCost{}
	}
	return cilCallableCost(f.Parameters, f.Body, len(f.Name), cilBuildGlobalSrcs(s))
}

// CILEventCost estimates the CIL memory cost of event handler e in state,
// using the same model as CILFunctionCost.  The CIL method name is derived
// from the state and event names (e.g. "default_state_entry").
func CILEventCost(s *Script, state *State, e *Event) CILCost {
	if e == nil || e.Body == nil {
		return CILCost{}
	}
	nameLen := len(e.Name)
	if state != nil {
		nameLen += 1 + len(state.Name)
	}
	return cilCallableCost(e.Parameters, e.Body, nameLen, cilBuildGlobalSrcs(s))
}

// CILItemCost holds the estimated CIL cost of one named script element.
type CILItemCost struct {
	Name         string // function/event name, or global variable name
	RuntimeBytes int    // estimated Mono heap bytes
}

// ScriptCILCost holds a per-element breakdown of estimated script size.
// All costs are in estimated Mono heap bytes as returned by llGetUsedMemory().
// The estimate omits chunk-alignment effects (512-byte steps) and the
// invisible overhead injected by the SL server compiler (.ctor preamble,
// dispatch tables, PE assembly header), so absolute totals will differ from
// llGetUsedMemory(); deltas between two ScriptCILCost values are accurate.
type ScriptCILCost struct {
	Globals   []CILItemCost // one entry per non-elided global variable
	Functions []CILItemCost // one entry per non-elided user-defined function
	Events    []CILItemCost // one entry per event handler, named "state.event"
	// UserStrings is the PE user-string-heap (#US) storage for the script's
	// DISTINCT string literals -- see cilStringHeap.  It is script-wide and
	// deliberately not attributable to any one function: identical literals
	// intern, so no per-function share of it is well defined.
	UserStrings int
	Total       int // sum of all RuntimeBytes plus UserStrings
}

func (c *ScriptCILCost) Print(w io.Writer) {
	t := 0
	for _, ci := range c.Globals {
		t += ci.RuntimeBytes
		fmt.Fprintf(w, "%s(): %d\n", ci.Name, ci.RuntimeBytes)
	}
	fmt.Fprintf(w, "Globals: %d\n", t)
	t = 0
	for _, ci := range c.Functions {
		t += ci.RuntimeBytes
		fmt.Fprintf(w, "%s(): %d\n", ci.Name, ci.RuntimeBytes)
	}
	fmt.Fprintf(w, "Functions: %d\n", t)
	t = 0
	for _, ci := range c.Events {
		t += ci.RuntimeBytes
		fmt.Fprintf(w, "%s(): %d\n", ci.Name, ci.RuntimeBytes)
	}
	fmt.Fprintf(w, "Events: %d\n", t)
	fmt.Fprintf(w, "Strings: %d\n", c.UserStrings)
	fmt.Fprintf(w, "Total: %d\n", c.Total)
}

// cilGlobalSectionBase is the one-time .ctor method + globals-table overhead
// paid when any global variable exists, calibrated from sl_bench results.
const cilGlobalSectionBase = 500

// cilGlobalTypeCost is the per-field cost (field metadata plus the .ctor
// zero-init code) for each LSL type, NOT counting the field's name.  The name
// costs a byte a character in SL but is deliberately left uncharged; see the one
// call site below and SLMemoryModel.md.
//
// Sized on the grid 2026-08-25 with `slbench --extra=0`, laddering the number of
// globals of one type and fitting the slope, so the figure is the marginal cost
// of one more global and not an intercept that a one-count probe would confuse
// with the type's once-per-script registration:
//
//	type       ladder counts   grid slope   was
//	integer    1,2,4,8               16     20
//	float      1,4                   26     20
//	string     4,8                   18     20
//	key        1,2,3,4,6,8           24     20
//	vector     1,2,3,4,6,8           45     59
//	rotation   1,4,8                 56     73
//	list       1,4,8                 20     22
//
// The previous figures had every scalar at 20 on the grounds that int, float,
// string and key all measured about 19.5.  They do not: a float field is ten
// bytes dearer than an integer one (`float g;` 36 against `integer g;` 24, same
// slot, same name length), and key is dearer again.  quaternion and list said in
// this comment that they were estimated rather than measured; they are measured
// now, and both estimates were high.
//
// vector and rotation were high by 14 and 17 a global.  That is why a vector
// ladder looked correct at four globals -- the slope was over by 14 each while
// the intercept was under by 48, and at n=4 the two cancel.  Fitting a slope
// rather than reading one count is what separated them.
var cilGlobalTypeCost = map[KeyWord]int{
	INTEGER:    16,
	FLOAT:      26,
	STRING:     18,
	LLKEY:      24,
	VECTOR:     45,
	QUATERNION: 56,
	LIST:       20,
}

// CILScriptCost computes the estimated Mono heap cost for every element of s.
// Call it once after Translate and once after Optimize; subtract totals to
// measure savings.  Elided functions and globals are excluded.
// cilOrigStateName recovers the original state name before ShrinkNames
// renamed it.  State.add() registers the state in the root scope under the
// original name; ShrinkNames mutates State.Name but not the Identifiers key,
// so we can find the original by searching for a Source whose Node is this
// state.  Falls back to the current name if not found.
func cilOrigStateName(state *State) string {
	scope := state.yy.scope
	for scope != nil && scope.parent != nil {
		scope = scope.parent
	}
	if scope == nil {
		return state.Name
	}
	for origName, src := range scope.Identifiers {
		if st, ok := src.Node.(*State); ok && st == state {
			return origName
		}
	}
	return state.Name
}

// cilStringHeapBytes returns the estimated PE user-string-heap (#US) cost of
// ONE distinct string literal whose DECODED value is s.
//
// The `ldstr` instruction that exprCost charges 5 bytes for is only a token
// pointing into that heap; the characters are stored once per assembly, as a
// blob of a compressed-integer length prefix, the UTF-16 code units, and one
// terminal byte (ECMA-335 II.24.2.4).  So a literal's storage is
//
//	prefix(2*units+1) + 2*units + 1     == 2*units + 2 for units <= 63
//
// Fitted to two independent in-world differential measurements, both of which
// hold everything but the literal constant and vary only whether the literal is
// the same in every copy (interned, marginal cost 0) or distinct per copy
// (LOCAL/autobench-survey share-literal series P01-P04, autobench copy mode,
// padding 389):
//
//	string sCNT="AAAA";     48 shared, 58 distinct -> 10 == 2*4  + 2  (resid 0)
//	string sCNT="A"x32;    104 shared, 170 distinct -> 66 == 2*32 + 2  (resid 0)
//
// and re-measured live in a different (function-body) shape by S17:
// `f_CNT(){string x; x="skkk";}` 49 vs `x="sCNT";` 59, again 10.  The slope of
// 2 bytes per code unit is pinned over 4..32 units and the intercept of 2 is
// exact at both; 2*units+1 would be one byte low at both lengths and 2*units
// two bytes low.  The two- and four-byte length prefixes are ECMA-335, not
// measurement -- no probe used a literal longer than 32 characters.
//
// The empty string costs nothing: #US always opens with an empty blob at
// offset 0 and every `ldstr ""` points at it.  (Consistent with, but not proven
// by, the survey's K03 `string gCNT;` and K11 `string gCNT="";` both measuring
// 40.)
//
// The unit is the UTF-16 CODE UNIT, not the character: a non-BMP rune is a
// surrogate pair and costs 4 bytes.  Every measurement in the series was ASCII,
// where the two agree, so this half rests on the storage format rather than on
// a probe.
func cilStringHeapBytes(s string) int {
	if s == "" {
		return 0
	}
	units := 0
	for _, r := range s {
		n := utf16.RuneLen(r)
		if n < 0 {
			// Unpaired surrogate or an invalid UTF-8 byte (range yields
			// RuneError per byte): one replacement unit each.
			n = 1
		}
		units += n
	}
	blob := 2*units + 1 // UTF-16 data plus the terminal byte
	switch {
	case blob < 0x80:
		return 1 + blob
	case blob < 0x4000:
		return 2 + blob
	default:
		return 4 + blob
	}
}

// cilStringHeap accumulates the DISTINCT string literals of a whole script and
// their total user-string-heap cost.
//
// Why script-wide and not per function (C61): identical literals INTERN to one
// #US blob per assembly, so the cost is per distinct literal per script, not
// per occurrence.  In particular shouldAutoInline duplicates a function body at
// every call site, duplicating its literals -- which then intern back down to
// one copy and cost nothing extra.  A per-occurrence term in CILFunctionCost
// would therefore invent a cost that does not exist and would bias inlining
// against exactly the string-heavy helpers that inline best.
type cilStringHeap struct {
	seen  map[string]bool // decoded literal values already charged
	Bytes int             // total #US bytes for the distinct set
}

func newCILStringHeap() *cilStringHeap {
	return &cilStringHeap{seen: map[string]bool{}}
}

// add charges every string literal in the subtree rooted at n that is not
// already in the set.  Call it on exactly the nodes CILScriptCost charges code
// for (a non-elided global's initializer, a non-elided function or event body):
// a literal in an elided element is not emitted and must not be counted.
func (h *cilStringHeap) add(n Node) {
	if h == nil || n == nil {
		return
	}
	n.Walk(SelfFirst, nil, func(sub Node, _ []Node, _ int) bool {
		switch s := sub.(type) {
		case *StringConstant:
			h.addValue(s.Val)
		case *StringLiteral:
			h.addValue(s.Val)
		}
		return true
	})
}

// addValue charges the source-spelled literal src if its decoded value is new.
//
// The interning key is the DECODED value, not the source text, because that is
// what the emitted assembly holds: `"\t"` and four spaces are the same four
// characters to SL (a tab in a literal is four spaces -- C56), `"\n"` is one
// character and not two, and two spellings that decode alike share one blob.
// Decoding is also what makes the length right: the escaped text is longer than
// the string it denotes.
func (h *cilStringHeap) addValue(src string) {
	dec := decodeLSLString(src)
	if h.seen[dec] {
		return
	}
	h.seen[dec] = true
	h.Bytes += cilStringHeapBytes(dec)
}

func (s *Script) CILScriptCost() *ScriptCILCost {
	var result ScriptCILCost
	if s == nil {
		return nil
	}

	globalSrcs := cilBuildGlobalSrcs(s)
	hasGlobals := false
	strHeap := newCILStringHeap()

	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			switch n := g.(type) {
			case *VariableDecl:
				if n.IsElided() || n.Name == "" {
					continue
				}
				if !hasGlobals {
					hasGlobals = true
					// One-time .ctor method + globals-table overhead.
					item := CILItemCost{Name: "global.ctor", RuntimeBytes: cilGlobalSectionBase}
					result.Globals = append(result.Globals, item)
					result.Total += cilGlobalSectionBase
				}
				cost := cilGlobalTypeCost[n.Type]
				if cost == 0 {
					cost = 20 // conservative fallback for unknown types
				}
				// The field's NAME is deliberately NOT charged, though it costs.
				// SL keeps global symbol names in the script the way it keeps
				// method names, measured a byte a character: `integer a;` is 24
				// and `integer aaaaaaaaaaaaaaaaaaaa;` is 44, and a function name
				// stretched the same way moves by the same 20 (the model charges
				// that one, cilNameBase + nameLen).  Adding it here made real
				// scripts WORSE -- sample.lsl went from 97 bytes over to 186 --
				// because the model already over-charges the median script by
				// about 83 bytes; see SLMemoryModel.md, "What a global still
				// costs that the model does not charge" (d616ff2, G4.5).
				// Non-zero initializer: add expression evaluation bytes in .ctor.
				if n.Value != nil {
					ctx := &cilCostCtx{
						localSlot:  make(map[*Source]int),
						localType:  make(map[*Source]KeyWord),
						paramSrcs:  make(map[*Source]bool),
						globalSrcs: globalSrcs,
						inDeclInit: true,
					}
					cost += ctx.exprCost(n.Value)
					// Globals initialise in .ctor; charge this initializer's own
					// deepest preemption point once.  LSL forbids a call in a
					// global initializer, so this is normally zero.
					cost += ctx.maxSpill
					strHeap.add(n.Value)
				}
				// Use Uid.Name: ShrinkNames mutates Source.Name but never Uid.Name.
				origName := n.Name
				if n.Source != nil {
					origName = n.Source.Uid.Name
				}
				result.Globals = append(result.Globals, CILItemCost{Name: origName, RuntimeBytes: cost})
				result.Total += cost

			case *Function:
				if n.IsElided() || n.Body == nil {
					continue
				}
				fc := CILFunctionCost(s, n)
				strHeap.add(n.Body)
				origName := n.Name
				if n.Source != nil {
					origName = n.Source.Uid.Name
				}
				result.Functions = append(result.Functions, CILItemCost{Name: origName, RuntimeBytes: fc.RuntimeBytes})
				result.Total += fc.RuntimeBytes
			}
		}
	}

	if s.States != nil {
		for _, state := range s.States.States {
			if state.Events == nil {
				continue
			}
			for _, e := range state.Events.Events {
				if e.Body == nil {
					continue
				}
				if e.ElidesToNothing() {
					continue
				}
				ec := CILEventCost(s, state, e)
				strHeap.add(e.Body)
				name := cilOrigStateName(state) + "." + e.Name
				result.Events = append(result.Events, CILItemCost{Name: name, RuntimeBytes: ec.RuntimeBytes})
				result.Total += ec.RuntimeBytes
			}
		}
	}

	// The user-string heap is a property of the whole script, so it is added
	// once here rather than shared out among the elements above.
	result.UserStrings = strHeap.Bytes
	result.Total += strHeap.Bytes

	return &result
}
