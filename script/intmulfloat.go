package script

// `integer *= float`: the one compound assignment SL accepts with an integer
// target and a float operand.  Measured in Second Life with slrun, 3 of 3 runs,
// every value fed in at run time (S31 follow-up, LOCAL/inworld-tasks/
// S31-followups-probe):
//
//   - SL's compiler accepts `i *= f`, and refuses `i /= f`, `i += f`, `i -= f`,
//     `i %= f` and `i = f` ("Type mismatch").
//   - The VARIABLE gets (integer) of the product, as the (integer) cast gives
//     it: rounded to float32 first, truncated toward zero, and -2147483648 when
//     out of range at either sign.  7 * 1.5 is 10, -7 * 1.5 is -10, 16777217 *
//     1.0 is 16777216, 2^30 * 4.0 is -2147483648.
//   - The EXPRESSION is typed float: SL refuses `integer k = (i *= f);`,
//     `llAbs(i *= f)`, `(i *= f) % 2`, `~(i *= f)` and returning it from an
//     integer function, and accepts `float x = (i *= f);`.
//   - Its VALUE cannot be used.  The function or event handler that uses it
//     anywhere -- in (string), arithmetic, a comparison, a condition, a list, a
//     vector, a call argument, a float store, even behind a condition that is
//     never true -- stops when it is called, before its first statement runs,
//     with "System.InvalidProgramException: Invalid IL code" (20 forms).  Only
//     two uses run: as a statement or a `for` clause, where the value is
//     discarded, and as what a float function returns, where the caller gets
//     NaN (every one of 4200 readings; `return (i *= f)`, `return (float)(i *=
//     f)` and `return -(i *= f)`).
//
// Not measured, only read from the lslcomp port of an old Linden compiler,
// which may differ from the one SL runs: why.  It types the expression float,
// then emits `ldloc f; ldloc i; conv.r8; mul; call ToInteger(float32); dup;
// stloc i`, which leaves an int32 where every consumer expects a float.  Mono
// refuses that IL when it compiles the method, which is at its first call; a
// `pop` or a `ret` does not care what it pops or returns.

// IntMulFloatUse says what is done with the value of an expression, as far as
// SL's code for `integer *= float` cares.
type IntMulFloatUse int

const (
	NotIntMulFloat   IntMulFloatUse = iota // not an `integer *= float`
	IntMulFloatDrop                        // the value is discarded: SL runs it
	IntMulFloatRet                         // a float function returns it: SL hands back NaN
	IntMulFloatFault                       // anything else: SL's method fails on entry
)

// ClassifyIntMulFloat answers IntMulFloatUse for n.  The value is looked for
// through parentheses, a (float) cast and a unary minus: SL's code for the
// first two is nothing and for the third a `neg`, which an int32 survives, so
// what decides is the consumer above them.  Through a (float) cast or a minus
// into a `return` was measured (NaN); into a statement was not.
func ClassifyIntMulFloat(n Node) IntMulFloatUse {
	b, ok := n.(*Binop)
	if !ok || b.Op != MUL_ASSIGN || b.Left == nil || b.Right == nil ||
		b.Left.GetType() != INTEGER || b.Right.GetType() != FLOAT {
		return NotIntMulFloat
	}
	var c Node = b
	for {
		switch p := c.Parent().(type) {
		case *CompoundExpression:
			c = p
			continue
		case *Typecast:
			if p.Type == FLOAT {
				c = p
				continue
			}
		case *Prefix:
			if p.Op == '-' {
				c = p
				continue
			}
		case *AStatement:
			return IntMulFloatDrop
		case *ExprList:
			if f, ok := p.Parent().(*For); ok && (Node(f.Expr1) == Node(p) || Node(f.Expr3) == Node(p)) {
				return IntMulFloatDrop
			}
		case *For:
			if Node(p.Expr1) == c || Node(p.Expr3) == c {
				return IntMulFloatDrop
			}
		case *Return:
			return IntMulFloatRet
		}
		return IntMulFloatFault
	}
}

// FirstInvalidIntMulFloat returns the first `integer *= float` under body
// whose value SL cannot use (IntMulFloatFault), or nil.  A function or event
// handler whose body has one stops on entry in SL.
func FirstInvalidIntMulFloat(body Node) Node {
	var found Node
	if body == nil {
		return nil
	}
	body.Walk(SelfFirst, nil, func(m Node, _ []Node, _ int) bool {
		if found != nil {
			return false
		}
		if ClassifyIntMulFloat(m) == IntMulFloatFault {
			found = m
			return false
		}
		return true
	})
	return found
}

// intMulFloatBodies calls fn for each function and event handler body in the
// script, with the name a message gives it.
func (s *Script) intMulFloatBodies(fn func(body *Block, what string)) {
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			if t.Body != nil {
				fn(t.Body, t.Name+"()")
			}
			return false
		case *Event:
			if t.Body != nil {
				fn(t.Body, "the "+t.Name+" event handler")
			}
			return false
		}
		return true
	})
}

// intMulFloatUses returns the uses under body of an `integer *= float` value
// that SL does not discard: the ones that stop the method (IntMulFloatFault)
// and the ones a float function returns (IntMulFloatRet).
func intMulFloatUses(body Node) []*Binop {
	var uses []*Binop
	body.Walk(SelfFirst, nil, func(m Node, _ []Node, _ int) bool {
		switch ClassifyIntMulFloat(m) {
		case IntMulFloatFault, IntMulFloatRet:
			uses = append(uses, m.(*Binop))
		}
		return true
	})
	return uses
}

// CheckIntMulFloat warns about every use of the value of an `integer *= float`
// in the source: SL compiles it, but the method that holds it stops on entry,
// or, returned from a float function, hands back NaN (see the top of this
// file).  It runs in every mode, right after CheckAsWritten, so --noopt warns
// too.  It refuses nothing: SL accepts the script, and a method that is never
// called works there.
func (s *Script) CheckIntMulFloat() {
	defer s.TraceIn()()
	s.reparentIfNeeded()
	s.intMulFloatBodies(func(body *Block, what string) {
		for _, b := range intMulFloatUses(body) {
			if s.lexer.warnSuppressed(b.yy.file, b.yy.line) {
				continue
			}
			if ClassifyIntMulFloat(b) == IntMulFloatRet {
				s.lexer.Warnf(W9215, "%s:%d: %s returns the value of integer *= float, "+
					"which SL hands back as NaN (the target still gets the integer "+
					"product); elslc leaves %s as written",
					b.yy.file, b.yy.line, what, what)
				continue
			}
			s.lexer.Warnf(W9214, "%s:%d: the value of integer *= float is used: SL "+
				"compiles this, but %s then stops with \"Invalid IL code\" as soon "+
				"as it is called; write `i *= f;` as a statement and read i after "+
				"it.  elslc leaves %s as written",
				b.yy.file, b.yy.line, what, what)
		}
	})
}

// sealIntMulFloatBodies seals, as if the author had written `${ ... }$`, the
// body of every function and event handler that uses the value of an
// `integer *= float` (intMulFloatUses).  It runs first in Optimize, just
// before SealBlocks.
//
// The optimizer must not change what such a method does in SL: stop on entry,
// or return NaN.  Left open to it, it could: drop the use as dead code, so the
// method no longer stops; inline the method, so its CALLER stops on entry
// instead, before its own first statement; or splice a returned `(i *= f)`
// into a caller, so a method that returned NaN now stops.  The auto-inliner
// did the last.  Sealing the body leaves it exactly as written, keeps it from
// being inlined or its calls cached (isSealedFunction), and costs nothing a
// working script needs: SL runs no such method but the NaN-returning one.
func (s *Script) sealIntMulFloatBodies() {
	defer s.TraceIn()()
	s.reparentIfNeeded()
	s.intMulFloatBodies(func(body *Block, _ string) {
		if !body.sealed && len(intMulFloatUses(body)) > 0 {
			body.sealed = true
		}
	})
}

// checkIntMulFloatSealed is the guard behind sealIntMulFloatBodies, on the
// optimized tree: a use of an `integer *= float` value outside a sealed body
// is one the optimizer made, which would change what SL does with the script.
func (s *Script) checkIntMulFloatSealed() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	s.intMulFloatBodies(func(body *Block, what string) {
		if body.sealed {
			return
		}
		for _, b := range intMulFloatUses(body) {
			b.yy.Errorf(E7048, "internal error: the optimizer made %s use the value "+
				"of integer *= float, which SL does not run", what)
			return
		}
	})
}
