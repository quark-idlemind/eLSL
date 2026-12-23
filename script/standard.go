package script

import (
	"bytes"
	"sort"
	"strings"

	"github.com/quark-idlemind/elsl/script/definitions"
)

// CheckStandard lists what is wrong with src, the source of s in the file path, for
// Second Life's compiler but not for this parser's standard mode: source that SL refuses
// and that would otherwise run in elslsim.  It is for a script parsed in standard
// mode and without the optimizer.  elslc does not call it.
//
// Each rule was measured (sl_bench/simdiff/probes/refuse.probe, 2026-12-22).  The
// messages are the ones SL gives.
func (s *Script) CheckStandard(defs *definitions.Definitions, path string, src []byte) []Error {
	var errs []Error
	add := func(n Node, msg string) {
		yy := n.YYp()
		errs = append(errs, Error{Line: yy.line, Message: msg})
	}
	// value complains of an expression that is used for its value and has none:
	// a call of a function that returns nothing.
	value := func(e Expression) {
		if c, ok := e.(*Call); ok && c.GetType() == 0 {
			add(c, "Type mismatch: "+c.Name+"() returns nothing")
		}
	}
	// number is a component of a vector or rotation.
	number := func(e Expression) {
		value(e)
		switch t := e.GetType(); t {
		case STRING, LLKEY, LIST, VECTOR, QUATERNION:
			add(e, "Type mismatch: "+t.String()+" as a component of a vector or rotation")
		}
	}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch n := n.(type) {
		case *If:
			value(n.Expr)
			if sw := shielded(n); sw != nil {
				add(sw, "Global functions can't change state")
			}
		case *While:
			value(n.Expr)
		case *Do:
			value(n.Expr)
		case *For:
			value(n.Expr2)
		case *Return:
			value(n.Expr)
		case *VariableDecl:
			value(n.Value)
		case *Typecast:
			value(n.Value)
		case *Binop:
			value(n.Left)
			value(n.Right)
		case *List:
			for _, e := range n.Exprs {
				value(e)
			}
		case *Vector:
			number(n.X)
			number(n.Y)
			number(n.Z)
		case *Quaternion:
			number(n.X)
			number(n.Y)
			number(n.Z)
			number(n.S)
		}
		return true
	})
	errs = append(errs, checkTokens(defs, src)...)
	for i := range errs {
		errs[i].File = path
	}
	sort.SliceStable(errs, func(i, j int) bool { return errs[i].Line < errs[j].Line })
	return errs
}

// shielded returns the state change that ShieldStateChanges put n around, or nil
// if n is an `if` of the author's.  It made n from the state change, position and
// all.
func shielded(n *If) *SwitchState {
	b, ok := n.Body.(*Block)
	if !ok || len(b.Statements) != 1 {
		return nil
	}
	sw, ok := b.Statements[0].(*SwitchState)
	if !ok || sw.yy.line != n.yy.line || sw.yy.column != n.yy.column {
		return nil
	}
	return sw
}

// checkTokens finds what the tree no longer shows, for the parser puts braces
// around a lone declaration and replaces a constant with its value:
//
//	if (x) integer y = 2;     and after else, do, while (x) and for (;;)
//	ZERO_VECTOR.x
func checkTokens(defs *definitions.Definitions, src []byte) []Error {
	var errs []Error
	toks := scanStandard(src)
	parens := 0        // open parentheses
	var heads []int    // the depths at which the ( of an if, while or for opened
	var alone = false  // the next token begins the body of one
	prev := stdToken{} // the token before this one
	for i, t := range toks {
		if alone {
			switch t.text {
			case "integer", "float", "string", "key", "vector", "rotation", "quaternion", "list":
				errs = append(errs, Error{Line: t.line, Message: "Declaration requires a new scope -- use { and }"})
			}
		}
		alone = false
		switch t.text {
		case "(":
			parens++
			if prev.text == "if" || prev.text == "while" || prev.text == "for" {
				heads = append(heads, parens)
			}
		case ")":
			if n := len(heads); n > 0 && heads[n-1] == parens {
				heads = heads[:n-1]
				alone = true // `do ... while (x);` has a ; here
			}
			parens--
		case "else", "do":
			alone = true
		case ".":
			c, ok := defs.Constants[prev.text]
			if ok && (c.Type == "vector" || c.Type == "rotation") && i+1 < len(toks) {
				errs = append(errs, Error{Line: t.line, Message: "Syntax error: " + prev.text + " is a constant, which has no ." + toks[i+1].text})
			}
		}
		prev = t
	}
	return errs
}

// A stdToken is a word or a single other character of LSL source.
type stdToken struct {
	text string
	line int
}

// scanStandard splits LSL source into tokens, close enough for checkTokens:
// comments, strings and preprocessor lines are left out.
func scanStandard(src []byte) []stdToken {
	var toks []stdToken
	line := 1
	word := func(c byte) bool {
		return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
	}
	for i := 0; i < len(src); {
		skip := 1 // how much of src this token takes
		rest := src[i:]
		switch c := src[i]; {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
		case bytes.HasPrefix(rest, []byte("//")), c == '#' && atLineStart(src, i):
			if skip = bytes.IndexByte(rest, '\n'); skip < 0 {
				skip = len(rest)
			}
		case bytes.HasPrefix(rest, []byte("/*")):
			if skip = bytes.Index(rest[2:], []byte("*/")) + 4; skip < 4 {
				skip = len(rest)
			}
		case c == '"':
			for skip < len(rest) && rest[skip] != '"' {
				if rest[skip] == '\\' {
					skip++
				}
				skip++
			}
			skip = min(skip+1, len(rest))
			toks = append(toks, stdToken{`""`, line})
		case word(c):
			for skip < len(rest) && word(rest[skip]) {
				skip++
			}
			toks = append(toks, stdToken{string(rest[:skip]), line})
		default:
			toks = append(toks, stdToken{string(c), line})
		}
		line += bytes.Count(rest[:skip], []byte("\n"))
		i += skip
	}
	return toks
}

// atLineStart reports whether only blanks precede src[i] on its line.
func atLineStart(src []byte, i int) bool {
	start := bytes.LastIndexByte(src[:i], '\n') + 1
	return strings.TrimSpace(string(src[start:i])) == ""
}
