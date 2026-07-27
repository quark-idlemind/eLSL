package script

import (
	"strings"
	"testing"
)

// The printers parenthesize their own operands, so a tree an optimizer pass
// spliced together still emits text that reparses to that same tree.  The
// parser never builds these shapes from source -- source parentheses become
// CompoundExpression nodes -- so the corpus tests cannot reach this code and
// the trees are built directly here.

func num(n int32) Expression { return &IntConstant{Val: n} }

func bin(op KeyWord, l, r Expression) Expression {
	return &Binop{Op: op, Left: l, Right: r}
}

func TestBinopStringParenthesizesOperands(t *testing.T) {
	for _, tt := range []struct {
		name string
		expr Expression
		want string
	}{{
		// The motivating case: `x << 2` rewritten to `x * 4` with x = 1 + 2.
		name: "looser left operand",
		expr: bin('*', bin('+', num(1), num(2)), num(4)),
		want: "(1 + 2) * 4",
	}, {
		name: "looser right operand",
		expr: bin('*', num(4), bin('+', num(1), num(2))),
		want: "4 * (1 + 2)",
	}, {
		// Left-associative: the left operand at equal precedence reassociates
		// correctly without help, the right operand does not.
		name: "equal precedence left",
		expr: bin('-', bin('-', num(1), num(2)), num(3)),
		want: "1 - 2 - 3",
	}, {
		name: "equal precedence right",
		expr: bin('-', num(1), bin('-', num(2), num(3))),
		want: "1 - (2 - 3)",
	}, {
		name: "division is not associative",
		expr: bin('*', num(2), bin('/', num(6), num(3))),
		want: "2 * (6 / 3)",
	}, {
		name: "tighter operand needs nothing",
		expr: bin('+', bin('*', num(1), num(2)), num(3)),
		want: "1 * 2 + 3",
	}, {
		// A shift binds looser than +, so it is the shift that needs the
		// parentheses; `1 << 2 + 3` means `1 << (2 + 3)`.
		name: "shift under addition",
		expr: bin('+', bin(SHIFT_LEFT, num(1), num(2)), num(3)),
		want: "(1 << 2) + 3",
	}, {
		name: "addition under shift needs nothing",
		expr: bin(SHIFT_LEFT, bin('+', num(1), num(2)), num(3)),
		want: "1 + 2 << 3",
	}, {
		// && and || are equal precedence in LSL, unlike C.
		name: "boolean operators are equal precedence",
		expr: bin(BOOLEAN_OR, num(1), bin(BOOLEAN_AND, num(2), num(3))),
		want: "1 || (2 && 3)",
	}, {
		name: "assignment right operand",
		expr: bin('=', num(1), bin('=', num(2), num(3))),
		want: "1 = (2 = 3)",
	}, {
		// An explicit CompoundExpression already prints parentheses.
		name: "no double wrapping",
		expr: bin('*', &CompoundExpression{Expr: bin('+', num(1), num(2))}, num(4)),
		want: "(1 + 2) * 4",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.expr.String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPrefixStringParenthesizesOperand(t *testing.T) {
	for _, tt := range []struct {
		name string
		expr Expression
		want string
	}{{
		name: "negated sum",
		expr: &Prefix{Op: '-', Right: bin('+', num(1), num(2))},
		want: "-(1 + 2)",
	}, {
		name: "not a comparison",
		expr: &Prefix{Op: '!', Right: bin(EQ, num(1), num(2))},
		want: "!(1 == 2)",
	}, {
		// Without the parentheses this prints `--1`, which relexes as a single
		// decrement token.  Space is empty in space-stripped output, so a separating
		// space is not enough.
		name: "negated negation does not relex as decrement",
		expr: &Prefix{Op: '-', Right: &Prefix{Op: '-', Right: num(1)}},
		want: "-(-1)",
	}, {
		name: "atom needs nothing",
		expr: &Prefix{Op: '-', Right: num(1)},
		want: "-1",
	}, {
		// A cast binds as tightly as the prefix operator, and `!(integer)x`
		// already parses as `!((integer)x)`.
		name: "cast needs nothing",
		expr: &Prefix{Op: '!', Right: &Typecast{Type: INTEGER, Value: num(1)}},
		want: "!(integer)1",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.expr.String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestPrintedOperandsReparse is the property the parentheses exist for: the
// emitted text, read back by the parser, has to mean what the tree meant.  The
// optimizer folds each expression to a constant, so a re-association shows up
// as a different number.
func TestPrintedOperandsReparse(t *testing.T) {
	for _, tt := range []struct {
		expr Expression
		want string
	}{
		{bin('*', bin('+', num(1), num(2)), num(4)), "12"},
		{bin('-', num(1), bin('-', num(2), num(3))), "2"},
		{bin('*', num(12), bin('/', num(6), num(3))), "24"},
		{bin(SHIFT_LEFT, bin('+', num(1), num(2)), num(3)), "24"},
		{bin('+', bin(SHIFT_LEFT, num(1), num(2)), num(3)), "7"},
		{bin('/', num(100), bin('/', num(10), num(5))), "50"},
		{bin('-', num(10), bin('+', num(1), num(2))), "7"},
		{&Prefix{Op: '-', Right: bin('+', num(1), num(2))}, "-3"},
		{&Prefix{Op: '-', Right: &Prefix{Op: '-', Right: num(1)}}, "1"},
	} {
		printed := tt.expr.String()
		src := "default { state_entry() { llOwnerSay((string)(" + printed + ")); } }"
		var out strings.Builder
		r := New(nil).Parse(&out, "reparse.lsl", []byte(src))
		if r.Fatal || r.Script == nil {
			t.Errorf("%s: does not parse: %v", printed, r.Errors)
			continue
		}
		if want := `llOwnerSay("` + tt.want + `")`; !strings.Contains(r.Script.String(), want) {
			t.Errorf("%s reparsed and folded to:\n%s\nwant it to contain %s",
				printed, r.Script.String(), want)
		}
	}
}
