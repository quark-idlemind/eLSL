package script

import "fmt"

// Printed-operator precedence.
//
// Optimizer passes routinely splice an existing expression in as an operand of
// a NEW operator, or rewrite a node's operator in place.  The resulting tree is
// correct, but printing operands bare lets the emitted source re-associate:
// `x << 2` rewritten to `x * 4` would print `a + b * 4` when x is `a + b`, and
// the re-parsed program means something different from the tree that produced
// it.  The first two legs of a RESULT test run the TREE, so neither can see
// this -- only the emitted text is wrong.  The third leg re-parses the emission
// and runs THAT (runEmittedLeg, grammar_test.go), which is what makes this file
// reachable from a case in test_cases/ at all.
//
// The guard is in the printer, not in the passes: Binop.String and
// Prefix.String route every operand through operandString or unaryOperand, so
// the emitted text reparses to the tree that printed it no matter what a pass
// splices where.  parenOperand does the same job at the tree level, for a pass
// that wants the parentheses to be a real node.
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
	if !needsParens(e, outer, right) {
		return e
	}
	return &CompoundExpression{yy: e.YY(), Expr: e}
}

// needsParens reports whether printing e bare as an operand of outer would let
// the emitted text re-associate.  See parenOperand for the meaning of right.
func needsParens(e Expression, outer KeyWord, right bool) bool {
	p, o := exprPrec(e), opPrec(outer)
	return !(p > o || (p == o && !right))
}

// operandString prints e as an operand of the binary operator outer, adding
// parentheses when the bare text would re-associate.  right marks the
// right-hand operand.  An operand that is already a CompoundExpression prints
// its own parentheses and counts as an atom, so nothing is double-wrapped.
func operandString(e Expression, outer KeyWord, right bool) string {
	if e == nil {
		return ""
	}
	s := fmt.Sprintf("%v", e)
	if needsParens(e, outer, right) {
		return "(" + s + ")"
	}
	return s
}

// pastes reports whether a token ending in byte l, emitted immediately before a
// token starting with byte r (no separating space), would let the lexer read a
// single longer token across the boundary -- e.g. '+' before '+' becomes "++",
// so `a + ++b` printed as `a+++b` relexes as `(a++) + b`, and '/' before '*'
// opens a comment.  The pairs mirror the multi-character tokens the lexer
// recognises.  Only relevant when Space is "" (space-stripped output).
func pastes(l, r byte) bool {
	switch l {
	case '+':
		return r == '+' || r == '='
	case '-':
		return r == '-' || r == '='
	case '*':
		return r == '='
	case '/':
		return r == '=' || r == '/' || r == '*'
	case '%':
		return r == '='
	case '=', '!':
		return r == '='
	case '<':
		return r == '=' || r == '<'
	case '>':
		return r == '=' || r == '>'
	case '&':
		return r == '&'
	case '|':
		return r == '|'
	}
	return false
}

// opSep returns the separator to place between adjacent emitted pieces a and b
// under layout l.  It is l's ordinary space, except that in space-stripped
// output (l.space == "") it forces a single space where the boundary would
// otherwise paste into one token (see pastes) -- the parenthesisation in
// operandString/unaryOperand guards against RE-ASSOCIATION, but two operators
// printed flush against each other are a purely lexical hazard that needs a
// space, not a paren.
func opSep(l emitLayout, a, b string) string {
	if l.space != "" || a == "" || b == "" {
		return l.space
	}
	if pastes(a[len(a)-1], b[0]) {
		return " "
	}
	return ""
}

// unaryOperand prints e as the operand of the prefix operator spelled op
// (! ~ - ++ --), which binds tighter than every binary operator, so anything
// with a printed binary operator on top needs parentheses.  A nested *Prefix is
// parenthesized too even though it binds tightly enough: `- -a` would otherwise
// print as `--a` and relex as a single decrement token, and Space is empty
// under space-stripped output so a separating space cannot be relied on.
//
// The nested-*Prefix rule is a special case of a lexical one, and the general
// case is what the third test enforces: parenthesize whenever the operator's
// last byte would paste onto the operand's first byte (see pastes).  A nested
// prefix is not the only operand that can begin with an operator character --
// a FloatConstant printing an infinity begins with `-`, and `-(-Infinity)`
// shipped as `--1e3000`, which SL refused to compile (C71).  Unlike Binop,
// which puts opSep on both boundaries, Prefix.String emits no space at all
// (`-x`, not `- x`), so a paren is the only remedy available here.
func unaryOperand(op string, e Expression) string {
	if e == nil {
		return ""
	}
	s := fmt.Sprintf("%v", e)
	if _, isPrefix := e.(*Prefix); isPrefix || exprPrec(e) < precUnary {
		return "(" + s + ")"
	}
	if op != "" && s != "" && pastes(op[len(op)-1], s[0]) {
		return "(" + s + ")"
	}
	return s
}
