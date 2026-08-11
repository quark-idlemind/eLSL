package script

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func tokCheck(a, b *token) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.kind != b.kind || a.err != b.err || a.i != b.i || a.s != b.s {
		return false
	}
	return math.Abs(a.f-b.f) < .0000001
}

func nextToken(x *yyLex) *token {
	for {
		t := x.nextToken()
		if t == nil || !strings.HasPrefix(t.path, "$") {
			return t
		}
	}

}

func tok(kind int, values ...any) *token {
	t := &token{kind: kind}
	for _, v := range values {
		switch c := v.(type) {
		case string:
			t.s = c
		case int:
			t.i = c
		case float64:
			t.f = c
		default:
			return &token{err: fmt.Sprintf("unsuppoerted type %T", v)}
		}
	}
	return t
}

func TestLexTokens(t *testing.T) {
	type test struct {
		input  string
		output []*token
	}
	for _, tt := range []test{
		{
			input: `"string"`,
			output: []*token{
				tok(STRING_CONSTANT, "string"),
			},
		}, {
			input: "`lit string`",
			output: []*token{
				tok(STRING_CONSTANT, "lit string"),
			},
		}, {
			input: "`" + `\n
\t	string
` + "`",
			output: []*token{
				tok(STRING_CONSTANT, `\\n\n\\t\tstring\n`),
			},
		}, {
			input: `"\n
\t	string
 "`,
			output: []*token{
				tok(STRING_CONSTANT, `\n\n\t\tstring\n `),
			},
		},
		{input: "1234", output: []*token{tok(integer, 1234)}},
		{input: "01234", output: []*token{tok(integer, 1234)}},
		{input: "1234a\n", output: []*token{&token{err: "invalid digit: a"}}},
		{input: "0b10", output: []*token{tok(integer, 2)}},
		{input: "0o12349\n", output: []*token{&token{err: "invalid octal digit: 9"}}},
		{input: "0x1234", output: []*token{tok(integer, 0x1234)}},
		{input: "0x1234g", output: []*token{&token{err: "invalid hex digit: g"}}},
		{input: "0b12", output: []*token{&token{err: "invalid binary digit: 2"}}},
		{input: ".1234", output: []*token{tok(float, .1234)}},
		{input: "12.34", output: []*token{tok(float, 12.34)}},
		{input: "12.34a", output: []*token{&token{err: "invalid digit: a"}}},
		{input: "1.234e1", output: []*token{tok(float, 12.34)}},
		{input: "1.234e-1", output: []*token{tok(float, 0.1234)}},
		{input: "12.34e1a", output: []*token{&token{err: "invalid digit: a"}}},
		{
			input: "-1234", output: []*token{
				tok(minus),
				tok(integer, 1234),
			},
		}, {
			input: "-12.34",
			output: []*token{
				tok(minus),
				tok(float, 12.34),
			},
		},
		{input: "/*comment*/abc", output: []*token{tok(IDENTIFIER, "abc")}},
		{input: "abc/*comment*/", output: []*token{tok(IDENTIFIER, "abc")}},
		{input: "ab/*comment*/c", output: []*token{
			tok(IDENTIFIER, "ab"),
			tok(IDENTIFIER, "c")}},
		{input: "// comment\nx", output: []*token{tok(IDENTIFIER, "x")}},
		{input: "y // comment\nx", output: []*token{
			tok(IDENTIFIER, "y"),
			tok(IDENTIFIER, "x")}},
		{input: "y //\nx", output: []*token{
			tok(IDENTIFIER, "y"),
			tok(IDENTIFIER, "x")}},
		{input: "abc", output: []*token{tok(IDENTIFIER, "abc")}},
		{input: " abc", output: []*token{tok(IDENTIFIER, "abc")}},
		{input: "abc ", output: []*token{tok(IDENTIFIER, "abc")}},
		{input: " abc", output: []*token{tok(IDENTIFIER, "abc")}},

		// Standard LSL identifiers
		{input: "default", output: []*token{tok(STATE_DEFAULT, "default")}},
		{input: "do", output: []*token{tok(DO, "do")}},
		{input: "else", output: []*token{tok(ELSE, "else")}},
		{input: "event", output: []*token{tok(EVENT, "event")}},
		{input: "for", output: []*token{tok(FOR, "for")}},
		{input: "if", output: []*token{tok(IF, "if")}},
		{input: "jump", output: []*token{tok(JUMP, "jump")}},
		{input: "print", output: []*token{tok(PRINT, "print")}},
		{input: "return", output: []*token{tok(RETURN, "return")}},
		{input: "state", output: []*token{tok(STATE, "state")}},
		{input: "while", output: []*token{tok(WHILE, "while")}},

		// Standard LSL types
		{input: "string", output: []*token{tok(STRING, "string")}},
		{input: "key", output: []*token{tok(LLKEY, "key")}},
		{input: "integer", output: []*token{tok(INTEGER, "integer")}},
		{input: "float", output: []*token{tok(FLOAT, "float")}},
		{input: "list", output: []*token{tok(LIST, "list")}},
		{input: "vector", output: []*token{tok(VECTOR, "vector")}},
		{input: "quaternion", output: []*token{tok(QUATERNION, "quaternion")}},
		{input: "rotation", output: []*token{tok(QUATERNION, "rotation")}},

		// enhanced identifiers
		{input: "$alias", output: []*token{tok(ALIAS, "$alias")}},
		{input: "$break", output: []*token{tok(BREAK, "$break")}},
		{input: "$cap", output: []*token{tok(CAP, "$cap")}},
		{input: "$case", output: []*token{tok(CASE, "$case")}},
		{input: "$char", output: []*token{tok(CHAR, "$char")}},
		{input: "$const", output: []*token{tok(CONST, "$const")}},
		{input: "$data", output: []*token{tok(DATA, "$data")}},
		{input: "$find", output: []*token{tok(FIND, "$find")}},
		{input: "$keys", output: []*token{tok(KEYS, "$keys")}},
		{input: "$default", output: []*token{tok(DEFAULT, "$default")}},
		{input: "$delete", output: []*token{tok(DELETE, "$delete")}},
		{input: "$enum", output: []*token{tok(ENUM, "$enum")}},
		{input: "$error", output: []*token{tok(ERROR, "$error")}},
		{input: "$event", output: []*token{tok(EVENT_DECL, "$event")}},
		{input: "$getPrimNames", output: []*token{tok(GETPRIMS, "$getPrimNames")}},
		{input: "$ifSwitch", output: []*token{tok(ISWITCH, "$ifSwitch")}},
		{input: "$init", output: []*token{tok(INIT, "$init")}},
		{input: "$inline", output: []*token{tok(INLINE, "$inline")}},
		{input: "$int", output: []*token{tok(INTEGER, "$int")}},
		{input: "$len", output: []*token{tok(LEN, "$len")}},
		{input: "$return", output: []*token{tok(IRETURN, "$return")}},
		{input: "$returnSwitch", output: []*token{tok(RSWITCH, "$returnSwitch")}},
		{input: "$switch", output: []*token{tok(SWITCH, "$switch")}},
		{input: "$void", output: []*token{tok(VOID, "$void")}},
		{input: "__LINE__", output: []*token{tok(LINE, "__LINE__")}},
		{input: "__PATH__", output: []*token{tok(PATH, "__PATH__")}},
		{input: "__DATE__", output: []*token{tok(DATE, "__DATE__")}},

		{input: " #", output: []*token{tok(mask)}}, // # cannot start in column 1
		{input: ".", output: []*token{tok(PERIOD)}},
		{input: "<=", output: []*token{tok(le)}},
		{input: ">=", output: []*token{tok(ge)}},
		{input: "!=", output: []*token{tok(neq)}},
		{input: "==", output: []*token{tok(equal)}},
		{input: "<<", output: []*token{tok(leftshift)}},
		{input: ">>", output: []*token{tok(rightshift)}},
		{input: "||", output: []*token{tok(boolor)}},
		{input: "&&", output: []*token{tok(booland)}},
		{input: "+=", output: []*token{tok(ADD_ASSIGN)}},
		{input: "-=", output: []*token{tok(SUB_ASSIGN)}},
		{input: "*=", output: []*token{tok(MUL_ASSIGN)}},
		{input: "/=", output: []*token{tok(DIV_ASSIGN)}},
		{input: "%=", output: []*token{tok(MOD_ASSIGN)}},
		{input: "|=", output: []*token{tok(OR_ASSIGN)}},
		{input: "&=", output: []*token{tok(AND_ASSIGN)}},
		{input: "<<=", output: []*token{tok(LSHIFT_ASSIGN)}},
		{input: ">>=", output: []*token{tok(RSHIFT_ASSIGN)}},
		{input: "^=", output: []*token{tok(XOR_ASSIGN)}},
		{input: "++", output: []*token{tok(INC_OP)}},
		{input: "--", output: []*token{tok(DEC_OP)}},
		{input: "//@", output: []*token{tok(MAGIC, "//@")}},
		{input: ":=", output: []*token{tok(VAR_ASSIGN)}},

		{input: ",a", output: []*token{tok(','), tok(IDENTIFIER, "a")}},
		{input: ",]", output: []*token{tok(']')}},

		{input: `%"abc"`, output: []*token{tok(STRING_CONSTANT, "abc")}},
		{input: `%"%{"abc"}"`, output: []*token{
			tok(STRING),
			tok('('),
			tok(STRING_CONSTANT, "abc"),
			tok(')'),
		}},
		{input: `%"a%{b}c"`, output: []*token{
			tok('('),
			tok(STRING_CONSTANT, "a"),
			tok('+'),
			tok(STRING),
			tok('('),
			tok(IDENTIFIER, "b"),
			tok(')'),
			tok('+'),
			tok(STRING_CONSTANT, "c"),
			tok(')'),
		}},

		{input: "#repeat 2\nx\n#endrepeat", output: []*token{tok(IDENTIFIER, "x"), tok(IDENTIFIER, "x")}},
		// Just verifying that these CPP statements are all correctly parsed.
		{input: `#pragma`},
		{input: `#path "abc"`},
		{input: `#line 1`},
		{input: `#include "abc"`},
		{input: `#import "abc"`},
		{input: `#preserved abc`},
		{input: `#define abc`},
		{input: `#undef abc`},

		// Verify cpp lines must be at the start of a line
		{input: ` #pragma`, output: []*token{
			tok('#'),
			tok(IDENTIFIER, "pragma"),
		}},
		{input: "\n #pragma", output: []*token{
			tok('#'),
			tok(IDENTIFIER, "pragma"),
		}},
	} {
		t.Run(tt.input, func(t *testing.T) {
			var output bytes.Buffer
			x := newLexer(&output, "testcase", []byte(tt.input), nil)
			for i, want := range tt.output {
				tok := nextToken(x)
				if !tokCheck(want, tok) {
					t.Errorf("\nIn  : %s[%d]\nGot : %v\nWant: %v", tt.input, i, tok, want)
				}
			}
			for {
				tok := nextToken(x)
				if tok == nil {
					return
				}
				t.Errorf("Extra: %v", tok)
			}
		})
	}
}

func TestLexTokens2(t *testing.T) {

	// These are all symbols that represent themselves.
	for _, c := range "!%&()*+,-/:;<=>?@[]^{|}~" {
		// As the only input
		t.Run(fmt.Sprintf("%c", c), func(t *testing.T) {
			var output bytes.Buffer
			x := newLexer(&output, "testcase", []byte{byte(c)}, nil)
			got := nextToken(x)
			want := &token{kind: int(c)}
			if !tokCheck(got, want) {
				t.Errorf("\nIn  : %c\nGot : %v\nWant: %v", c, got, want)
			}
			for {
				tok := nextToken(x)
				if tok == nil {
					return
				}
				t.Errorf("Extra: %v", tok)
			}
		})
		// test with spaces on either side
		s := fmt.Sprintf(" %c ", c)
		t.Run(s, func(t *testing.T) {
			var output bytes.Buffer
			x := newLexer(&output, "testcase", []byte{' ', byte(c), ' '}, nil)
			got := nextToken(x)
			want := &token{kind: int(c)}
			if !tokCheck(got, want) {
				t.Errorf("\nIn  : %c\nGot : %v\nWant: %v", c, got, want)
			}
			for {
				tok := nextToken(x)
				if tok == nil {
					return
				}
				t.Errorf("Extra: %v", tok)
			}
		})

		// test with identifier on either side
		s = fmt.Sprintf("a%cb", c)
		t.Run(s, func(t *testing.T) {
			var output bytes.Buffer
			x := newLexer(&output, "testcase", []byte{'a', byte(c), 'b'}, nil)
			got := nextToken(x)
			want := tok(IDENTIFIER, "a")
			if !tokCheck(got, want) {
				t.Errorf("\nIn  : %c\nGot : %v\nWant: %v", c, got, want)
			}
			got = nextToken(x)
			want = &token{kind: int(c)}
			if !tokCheck(got, want) {
				t.Errorf("\nIn  : %c\nGot : %v\nWant: %v", c, got, want)
			}
			got = nextToken(x)
			want = tok(IDENTIFIER, "b")
			if !tokCheck(got, want) {
				t.Errorf("\nIn  : %c\nGot : %v\nWant: %v", c, got, want)
			}
			for {
				tok := nextToken(x)
				if tok == nil {
					return
				}
				t.Errorf("Extra: %v", tok)
			}
		})
	}
}

// TestLexMarkedIdentifiers exercises the `.Name` marked-identifier rule:
// active only inside a $stencil body, and only when the '.' is not glued to
// a preceding identifier, ')' or ']'.  Outside a stencil body tokenization
// is completely unchanged.
func TestLexMarkedIdentifiers(t *testing.T) {
	type test struct {
		name   string
		input  string
		output []*token
	}
	for _, tt := range []test{
		{
			// Outside any stencil body: '.' + name is PERIOD + IDENTIFIER,
			// exactly as before.
			name:  "outside-body-unchanged",
			input: ".Foo a.b .5",
			output: []*token{
				tok(PERIOD),
				tok(IDENTIFIER, "Foo"),
				tok(IDENTIFIER, "a"),
				tok(PERIOD),
				tok(IDENTIFIER, "b"),
				tok(float, .5),
			},
		},
		{
			name:  "marked-inside-body",
			input: "$stencil d() { .Chan }",
			output: []*token{
				tok(STENCIL, "$stencil"),
				tok(IDENTIFIER, "d"),
				tok('('),
				tok(')'),
				tok('{'),
				tok(MARKED_IDENTIFIER, ".Chan"),
				tok('}'),
			},
		},
		{
			// Component access keeps its PERIOD reading inside a body: the
			// '.' is glued to a preceding identifier or ']'/')'.
			name:  "component-access-unchanged-inside-body",
			input: "$stencil d() { v.x }",
			output: []*token{
				tok(STENCIL, "$stencil"),
				tok(IDENTIFIER, "d"),
				tok('('),
				tok(')'),
				tok('{'),
				tok(IDENTIFIER, "v"),
				tok(PERIOD),
				tok(IDENTIFIER, "x"),
				tok('}'),
			},
		},
		{
			name:  "float-literal-unchanged-inside-body",
			input: "$stencil d() { .5 }",
			output: []*token{
				tok(STENCIL, "$stencil"),
				tok(IDENTIFIER, "d"),
				tok('('),
				tok(')'),
				tok('{'),
				tok(float, .5),
				tok('}'),
			},
		},
		{
			// Marked identifiers work at any nesting depth inside the body,
			// and after an operator (not glued to an identifier).
			name:  "nested-braces-and-operator",
			input: "$stencil d() { { x = y + .Chan; } }",
			output: []*token{
				tok(STENCIL, "$stencil"),
				tok(IDENTIFIER, "d"),
				tok('('),
				tok(')'),
				tok('{'),
				tok('{'),
				tok(IDENTIFIER, "x"),
				tok('='),
				tok(IDENTIFIER, "y"),
				tok('+'),
				tok(MARKED_IDENTIFIER, ".Chan"),
				tok(';'),
				tok('}'),
				tok('}'),
			},
		},
		{
			// A ')' does not glue: a cast followed by a member reference
			// stays a marked identifier.  (No valid construct ever puts
			// PERIOD directly after a ')'.)
			name:  "cast-then-member",
			input: "$stencil d() { (string).x }",
			output: []*token{
				tok(STENCIL, "$stencil"),
				tok(IDENTIFIER, "d"),
				tok('('),
				tok(')'),
				tok('{'),
				tok('('),
				tok(STRING, "string"),
				tok(')'),
				tok(MARKED_IDENTIFIER, ".x"),
				tok('}'),
			},
		},
		{
			// A ']' still glues: arr[0].y keeps its PERIOD reading (field
			// access on a slice element) inside a body.
			name:  "bracket-glues-period",
			input: "$stencil d() { a[0].y }",
			output: []*token{
				tok(STENCIL, "$stencil"),
				tok(IDENTIFIER, "d"),
				tok('('),
				tok(')'),
				tok('{'),
				tok(IDENTIFIER, "a"),
				tok('['),
				tok(integer, 0),
				tok(']'),
				tok(PERIOD),
				tok(IDENTIFIER, "y"),
				tok('}'),
			},
		},
		{
			// The body's closing brace ends the region: a following .Foo is
			// PERIOD + IDENTIFIER again.
			name:  "after-body-unchanged",
			input: "$stencil d() { .A } .Foo",
			output: []*token{
				tok(STENCIL, "$stencil"),
				tok(IDENTIFIER, "d"),
				tok('('),
				tok(')'),
				tok('{'),
				tok(MARKED_IDENTIFIER, ".A"),
				tok('}'),
				tok(PERIOD),
				tok(IDENTIFIER, "Foo"),
			},
		},
		{
			// The marked region opens at the $stencil keyword itself, so
			// formals are marked identifiers too.
			name:  "formals-are-marked",
			input: "$stencil d(integer .base = .5) { }",
			output: []*token{
				tok(STENCIL, "$stencil"),
				tok(IDENTIFIER, "d"),
				tok('('),
				tok(INTEGER, "integer"),
				tok(MARKED_IDENTIFIER, ".base"),
				tok('='),
				tok(float, .5),
				tok(')'),
				tok('{'),
				tok('}'),
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			x := newLexer(&output, "testcase", []byte(tt.input), nil)
			for i, want := range tt.output {
				tok := nextToken(x)
				if !tokCheck(want, tok) {
					t.Errorf("\nIn  : %s[%d]\nGot : %v\nWant: %v", tt.input, i, tok, want)
				}
			}
			for {
				tok := nextToken(x)
				if tok == nil {
					return
				}
				t.Errorf("Extra: %v", tok)
			}
		})
	}
}

func TestLexErrors(t *testing.T) {
	type test struct {
		input  string
		errors []string
	}
	for _, tt := range []test{
		{input: "#error foo", errors: []string{"ERROR: foo"}},
		{input: "#foo", errors: []string{"unknown directive: #foo"}},
		{input: "#pragma foo", errors: []string{"Unknown pragma: foo"}},
		{input: "#else", errors: []string{"#else with no #ifdef"}},
		{input: "#endif", errors: []string{"#endif with no #ifdef"}},
		{input: "#pragma", errors: []string{}},
		// Disable forms of the lex-time pragmas must be accepted (they undo the
		// enable so a pragma set in .elslrc can be turned off at the top of a
		// script); they were previously rejected as "Unknown pragma".
		{input: "#pragma -enhanced", errors: []string{}},
		{input: "#pragma -show-debug", errors: []string{}},
		// obfuscate/relabel were removed; their names are now unknown pragmas.
		{input: "#pragma obfuscate", errors: []string{"Unknown pragma: obfuscate"}},
		{input: "#pragma relabel", errors: []string{"Unknown pragma: relabel"}},
		{input: "#pragma -obfuscate", errors: []string{"Unknown pragma: -obfuscate"}},
		{input: "#ifdef", errors: []string{"#ifdef requires a name"}},
		{input: "#ifndef", errors: []string{"#ifdef requires a name"}},
		{input: "#undef", errors: []string{"Usage: #undef NAME"}},
		{input: "#repeat", errors: []string{"#repeat: invalid count: "}},
		{input: "#repeat 2\n", errors: []string{"#repeat missing #endrepeat"}},
	} {

		t.Run("errors", func(t *testing.T) {
			var output bytes.Buffer
			x := newLexer(&output, "testcase", []byte(tt.input), nil)
			for x.nextToken() != nil {
			}
			for i, want := range tt.errors {
				if i >= len(x.errors) {
					t.Errorf("Did not get error %q", want)
				} else if x.errors[i].Message != want {
					t.Errorf("Got message %q, want %q", x.errors[i].Message, want)
				}
			}
			for i := len(tt.errors); i < len(x.errors); i++ {
				t.Errorf("Extra error %q", x.errors[i].Message)
			}
		})
	}
}

func TestLexCommentf(t *testing.T) {
	x := newLexer(nil, "testcase", []byte{}, nil)
	x.Commentf("Hello World")
	x.Commentf("%s World", "Goodbye")
	want := []string{
		"Hello World",
		"Goodbye World",
	}
	if !reflect.DeepEqual(x.comments, want) {
		t.Errorf("Got %+v, want %+v", x.comments, want)
	}
}

// TestConvertFloat covers SL's (float)"..." string-cast semantics
// (Report3, sl_bench/verify-float-exp-nodecimal.lsl,
// sl_bench/verify-float-negfrac.lsl, sl_bench/verify-inf-nan-prefix.lsl).
func TestConvertFloat(t *testing.T) {
	cases := []struct {
		s    string
		want float64
	}{
		{"1.5", 1.5},
		// Exponent suffix without a preceding decimal point.
		{"1e5", 100000},
		{"2e3", 2000},
		{"-1e2", -100},
		// Negative fraction: the sign applies to the whole value.
		{"-1.5", -1.5},
		{"-0.25", -0.25},
		{"-1.5e2", -150},
		{"-2.75", -2.75},
		// SL's (float) cast skips leading ASCII whitespace (explore Round 146).
		{"  3.14", 3.14},
		{"\t3.5", 3.5},
		{"  1e3", 1000},
	}
	for _, c := range cases {
		if got := convertFloat(c.s); got != c.want {
			t.Errorf("convertFloat(%q) = %v, want %v", c.s, got, c.want)
		}
	}
}

// TestCastStringToInt covers SL's runtime (integer)"..." cast semantics, which
// differ from the source lexer: leading whitespace is skipped, a sign forces
// the decimal path (so "0x" after a sign is not hex), there is no octal/binary
// form, the magnitude saturates to 0xFFFFFFFF (= -1) on overflow ignoring the
// sign, and an in-range value wraps two's-complement.  All values were verified
// against live SL (explore Round 146).
func TestCastStringToInt(t *testing.T) {
	cases := []struct {
		s    string
		want int32
	}{
		{"42", 42},
		{" 42", 42},                 // leading space trimmed
		{"\t42", 42},                // leading tab trimmed
		{" \t 9", 9},                // mixed leading whitespace
		{"  7 ", 7},                 // trailing space ignored
		{"42abc", 42},               // partial parse
		{"abc", 0},                  // no digits
		{"", 0},                     // empty
		{"-5", -5},                  // signed decimal
		{"+5", 5},                   // explicit plus
		{"0x1F", 31},                // hex
		{"0xff", 255},               // lowercase hex
		{"0xFFFFFFFF", -1},          // hex at the 32-bit boundary
		{"0b101", 0},                // no binary form: "0" then stop at 'b'
		{"0o17", 0},                 // no octal form: "0" then stop at 'o'
		{"-0x10", 0},                // sign blocks hex: reads "-0" -> 0
		{"+0x10", 0},                // sign blocks hex: reads "+0" -> 0
		{"3000000000", -1294967296}, // in-range -> two's-complement wrap
		{"-3000000000", 1294967296}, // signed in-range
		{"999999999999", -1},        // overflow -> saturate to -1
		{"9999999999", -1},          // overflow -> -1
		{"4294967296", -1},          // 2^32 overflow -> -1
		{"-9999999999", -1},         // overflow ignores sign
		{"0x1FFFFFFFF", -1},         // hex overflow -> -1
		{"-0x1FFFFFFFF", 0},         // signed -> decimal "-0" -> 0

		// Leading WHITESPACE blocks hex exactly as a sign does: the hex form
		// is only recognised when "0x" starts the string.  Whitespace is still
		// skipped for the decimal path.  All confirmed in world 2026-07-25;
		// the fold used to trim first and then still honour hex, so
		// (integer)"  0x10" produced 16 where SL produces 0.
		{"0x10", 16},   // hex at position 0
		{"0X10", 16},   // uppercase X, position 0
		{"0x10 ", 16},  // trailing space does not matter
		{" 0x10", 0},   // one leading space blocks hex -> reads "0"
		{"  0x1F", 0},  // more leading space, same
		{"\t0x10", 0},  // leading tab blocks hex too
		{"  12", 12},   // decimal still skips leading whitespace
		{" 12abc", 12}, // ...and still stops at the first non-digit
		{"0x", 0},      // "0x" with no digits
	}
	for _, c := range cases {
		if got := castStringToInt(c.s); got != c.want {
			t.Errorf("castStringToInt(%q) = %d, want %d", c.s, got, c.want)
		}
	}
}

// TestNonFiniteFloatValuePrefix covers SL's prefix-match for "inf"/"nan" in
// (float)"..." string casts: any string starting with "inf" (after an
// optional sign) becomes +/-Infinity regardless of trailing characters, and
// any string starting with "nan" becomes NaN even with a leading "-"
// (sl_bench/verify-inf-nan-prefix.lsl).
func TestNonFiniteFloatValuePrefix(t *testing.T) {
	cases := []struct {
		s       string
		wantOK  bool
		wantInf int // +1, -1, or 0 (not infinite)
		wantNaN bool
	}{
		{"infx", true, 1, false},
		{"-infx", true, -1, false},
		{"infinityblah", true, 1, false},
		{"infinit", true, 1, false},
		{"nanblah", true, 0, true},
		{"-nanblah", true, 0, true},
		{"naan", false, 0, false},
	}
	for _, c := range cases {
		v, ok := nonFiniteFloatValue(c.s)
		if ok != c.wantOK {
			t.Errorf("nonFiniteFloatValue(%q) ok = %v, want %v", c.s, ok, c.wantOK)
			continue
		}
		if !ok {
			continue
		}
		if c.wantNaN {
			if !math.IsNaN(v) {
				t.Errorf("nonFiniteFloatValue(%q) = %v, want NaN", c.s, v)
			}
			continue
		}
		if !math.IsInf(v, c.wantInf) {
			t.Errorf("nonFiniteFloatValue(%q) = %v, want Inf(%d)", c.s, v, c.wantInf)
		}
	}
}

// TestIncludeAbsolutePath checks that an absolute #include names the file
// itself.  The search joins each directory onto the name, which for an
// absolute name yields "<dir>/abs/path" -- so without the IsAbs case the file
// is unfindable no matter how the include paths are set.
func TestIncludeAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	inc := filepath.Join(dir, "lib.h")
	if err := os.WriteFile(inc, []byte("integer included;\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(inc) {
		t.Fatalf("%s is not an absolute path", inc)
	}

	// The lexer's own file lives in an unrelated directory and no import paths
	// are set, so the header is reachable only by its absolute name.
	var output bytes.Buffer
	main := filepath.Join(t.TempDir(), "main.lsl")
	x := newLexer(&output, main, []byte(`#include "`+inc+`"`), nil)

	var got []int
	for {
		tk := nextToken(x)
		if tk == nil {
			break
		}
		got = append(got, tk.kind)
	}
	if s := output.String(); s != "" {
		t.Fatalf("lexer wrote %q, want no diagnostic", s)
	}
	// "integer included;" -- the include was pulled in and lexed.
	want := []int{INTEGER, IDENTIFIER, ';'}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tokens = %v, want %v (the absolute include was not read)", got, want)
	}
}

// TestIncludeRelativeToIncludingFile checks that an include is resolved
// against the directory of the file doing the including, not just the main
// file or the import paths: when foo/bar.h includes "foobar.h", foo/foobar.h
// wins over a foobar.h sitting on the search path.
func TestIncludeRelativeToIncludingFile(t *testing.T) {
	root := t.TempDir()
	foo := filepath.Join(root, "foo")
	other := filepath.Join(root, "other")
	for _, d := range []string{foo, other} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, contents string) {
		if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	// The decoy is on the import path; the real one sits beside bar.h.
	write(filepath.Join(other, "foobar.h"), "integer decoy;\n")
	write(filepath.Join(foo, "foobar.h"), "integer nested;\n")
	write(filepath.Join(foo, "bar.h"), "#include \"foobar.h\"\n")

	var output bytes.Buffer
	x := newLexer(&output, filepath.Join(root, "main.lsl"), []byte(`#include "foo/bar.h"`), nil)
	x.importPaths = []string{other}

	var got []*token
	for {
		tk := nextToken(x)
		if tk == nil {
			break
		}
		got = append(got, tk)
	}
	if s := output.String(); s != "" {
		t.Fatalf("lexer wrote %q, want no diagnostic", s)
	}
	// Which foobar.h was read is visible in the declared name.
	var names []string
	for _, tk := range got {
		if tk.kind == IDENTIFIER {
			names = append(names, tk.s)
		}
	}
	if len(names) != 1 || names[0] != "nested" {
		t.Errorf("identifiers = %v, want [nested]: the foobar.h beside bar.h must win over the one on the import path", names)
	}
}

// TestPragmaListIsSorted pins the order of Result.Pragmas.  It is built from a
// map, and was returned in that map's iteration order, which Go randomizes per
// range statement -- so an exported field of an exported type handed every
// caller a different order (H18).  No in-repo consumer reads it for order
// today; the sort is there so the next one can.
//
// Eight pragmas and eight parses: with the map order restored, a run agreeing
// with the sorted order is about one in eight, and eight parses in one process
// are eight independent orders, since Go re-randomizes per range execution.
func TestPragmaListIsSorted(t *testing.T) {
	names := []string{
		"auto-inline", "elide-assignments", "escapes", "hoist",
		"merge-vars", "provenance", "reorder-decls", "unused-params",
	}
	var src strings.Builder
	for _, n := range names {
		fmt.Fprintf(&src, "#pragma %s\n", n)
	}
	src.WriteString("default { state_entry() { } }\n")
	want := append([]string{}, names...)
	sort.Strings(want)
	for i := 0; i < 8; i++ {
		var out bytes.Buffer
		r := New(nil).Parse(&out, "pragmas.lsl", []byte(src.String()))
		if len(r.Errors) != 0 {
			t.Fatalf("parse %d: %v", i+1, r.Errors)
		}
		if !reflect.DeepEqual(r.Pragmas, want) {
			t.Fatalf("parse %d: Pragmas = %v, want %v", i+1, r.Pragmas, want)
		}
	}
}
