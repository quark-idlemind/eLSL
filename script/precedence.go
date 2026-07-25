package script

// Printed-operator precedence.
//
// Optimizer passes routinely splice an existing expression in as an operand of
// a NEW operator, or rewrite a node's operator in place.  The resulting tree is
// correct, but Binop.String() prints operands without any parentheses, so the
// emitted source can re-associate: `x << 2` rewritten to `x * 4` prints
// `a + b * 4` when x is `a + b`, and the re-parsed program means something
// different from the tree that produced it.  lslsim runs the tree, so a
// RESULT test cannot see this -- only the emitted text is wrong.
//
// parenOperand is the guard: use it whenever a pass makes an arbitrary
// expression an operand of an operator it was not already an operand of.
//
// The table mirrors the %left/%right declarations at the end of the
// declarations block in grammar.y (lowest binding first).  Keep the two in
// step; grammar.y is the source of truth.
const (
	precAssign         = iota + 1 // = += -= *= /= %= |= ^= &= <<= >>=   (right)
	precLogical                   // && ||  -- equal precedence in LSL, unlike C
	precBitOr                     // |
	precBitXor                    // ^
	precBitAnd                    // &
	precEquality                  // == !=
	precRelational                // < <= > >=
	precShift                     // << >>
	precAdditive                  // + -
	precMultiplicative            // * / %
	precUnary                     // ! ~ ++ -- and type casts   (right)
	precAtom                      // literals, names, calls, (parenthesized)
)

// opPrec returns the binding strength of a binary operator.
func opPrec(op KeyWord) int {
	switch op {
	case '=', MUL_ASSIGN, DIV_ASSIGN, MOD_ASSIGN, ADD_ASSIGN, SUB_ASSIGN,
		OR_ASSIGN, XOR_ASSIGN, AND_ASSIGN, LSHIFT_ASSIGN, RSHIFT_ASSIGN:
		return precAssign
	case BOOLEAN_AND, BOOLEAN_OR:
		return precLogical
	case '|':
		return precBitOr
	case '^':
		return precBitXor
	case '&':
		return precBitAnd
	case EQ, NEQ:
		return precEquality
	case '<', LEQ, '>', GEQ:
		return precRelational
	case SHIFT_LEFT, SHIFT_RIGHT:
		return precShift
	case '+', '-':
		return precAdditive
	case '*', '/', '%':
		return precMultiplicative
	}
	return precAtom
}

// exprPrec returns the binding strength of e's top-level PRINTED operator, or
// precAtom for anything that prints as a primary.  A CompoundExpression prints
// its own parentheses, so it is already an atom.
func exprPrec(e Expression) int {
	switch t := e.(type) {
	case *Binop:
		// A half-empty Binop prints as the surviving operand alone.
		switch {
		case t.Left == nil && t.Right == nil:
			return precAtom
		case t.Left == nil:
			return exprPrec(t.Right)
		case t.Right == nil:
			return exprPrec(t.Left)
		}
		return opPrec(t.Op)
	case *Prefix:
		return precUnary
	case *Typecast:
		return precUnary
	}
	return precAtom
}

// parenOperand returns e wrapped in explicit parentheses when using it as an
// operand of outer would let the emitted text re-associate.
//
// right marks the right-hand operand.  It needs parentheses at EQUAL precedence
// too, because LSL's binary operators are left-associative: `a - (b - c)` is
// not `a - b - c`, and `n * (a / b)` is not `n * a / b`.  Parentheses cost no
// bytecode, so when in doubt this errs toward keeping them.
func parenOperand(e Expression, outer KeyWord, right bool) Expression {
	if e == nil {
		return nil
	}
	p, o := exprPrec(e), opPrec(outer)
	if p > o || (p == o && !right) {
		return e
	}
	return &CompoundExpression{yy: e.YY(), Expr: e}
}
