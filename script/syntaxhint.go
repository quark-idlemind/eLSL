package script

import (
	"bytes"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// This file turns goyacc's syntax error -- "unexpected IDENTIFIER, expecting
// '('" -- into one that says what is wrong in the author's terms and, where it
// can tell, why: "`key` is a type, not a value".
//
// goyacc hands yyLex.Error a finished string and nothing else: not the parser
// state, not the stack.  The tables that drive the parser are package
// variables, though, and the parser decides nothing except from them and the
// token codes, so replaying the tokens the lexer delivered (yyLex.seen) through
// the same tables reaches the same state the parser was in when it failed.
// From that state the questions a better message needs can be answered
// exactly rather than guessed from the text:
//
//   - which tokens WOULD have been accepted -- all of them, where goyacc gives
//     up on its list once there are more than four;
//   - whether one inserted token (a `;`, a `)`) would have let the parse go on,
//     which is what "missing `;`" means;
//   - whether a different token in the PREVIOUS position (a type for an
//     unknown name) would have.
//
// Two more sources fill in what the parser alone cannot say: the tokens past
// the failure, scanned from the raw input without disturbing the lexer
// (peekTokens), so a repair is tried against more than one token; and
// the indentation, which says which `{` lost its `}`, or which `}` is extra,
// when the parser only finds out at the end of the file (misalignedPair).
//
// The replay sees what the parser saw and nothing more, so a message built
// here never depends on anything the parse did not.  When the replay does not
// end in the same failure -- it always should; the check is what makes a
// mistake here harmless -- the message falls back to goyacc's own.
//
// Messages keep the "syntax error: " prefix: tools and tests match on it.
// A position inside a message is written "line N", the form withoutPositions
// already reduces, so two parses of one program at different line numbers
// still produce messages that compare equal.

// syntaxHintFaults counts syntax errors whose replay did not reproduce the
// parser's failure, or whose explanation panicked.  Either leaves goyacc's
// message in place, so the author loses nothing, but each is a bug here; the
// tests hold it at zero.
var syntaxHintFaults atomic.Int64

// seenToken is one token as the parser received it from yyLex.Lex.
type seenToken struct {
	code int    // the token code Lex returned (0 is end of input)
	text string // the source spelling, or the name for a synthesized token
	path string
	line int
	col  int // where the token starts, counting from 0
}

// syntaxHintLimit caps the tokens yyLex.seen keeps.  The replay must start
// from the first token, so a script longer than this simply keeps goyacc's
// message.  No LSL script comes near it: SL's 64 KiB of compiled code is a few
// tens of thousands of tokens.
const syntaxHintLimit = 1 << 20

// recordToken appends the token Lex is about to return.
func (x *yyLex) recordToken(code int, yylval *yySymType) {
	if len(x.seen) >= syntaxHintLimit {
		return
	}
	t := seenToken{code: code, text: yylval.text, path: yylval.file, line: yylval.line, col: yylval.column}
	if code <= 0 {
		t = seenToken{path: x.path, line: x.line, col: x.col}
	} else if t.text == "" {
		switch code {
		case IDENTIFIER, MARKED_IDENTIFIER, MAGIC:
			t.text = yylval.sval
		}
	}
	x.seen = append(x.seen, t)
}

// ---------------------------------------------------------------------------
// The LR replay.

// yyInternal translates a token code Lex returns into the parser's internal
// numbering -- the yylex1 mapping, without the call to Lex.
func yyInternal(char int) int {
	token := 0
	switch {
	case char <= 0:
		token = int(yyTok1[0])
	case char < len(yyTok1):
		token = int(yyTok1[char])
	case char >= yyPrivate && char < yyPrivate+len(yyTok2):
		token = int(yyTok2[char-yyPrivate])
	default:
		for i := 0; i < len(yyTok3); i += 2 {
			if int(yyTok3[i]) == char {
				token = int(yyTok3[i+1])
				break
			}
		}
	}
	if token == 0 {
		token = int(yyTok2[1]) // unknown char
	}
	return token
}

// yyExternal is the inverse of yyInternal: internal token number -> the code
// Lex returns for it.
var yyExternal = map[int]int{}

func init() {
	for c := range yyTok1 {
		if c > 0 {
			if t := int(yyTok1[c]); t != 0 {
				yyExternal[t] = c
			}
		}
	}
	for i := range yyTok2 {
		if t := int(yyTok2[i]); t != 0 {
			if _, ok := yyExternal[t]; !ok {
				yyExternal[t] = yyPrivate + i
			}
		}
	}
	for i := 0; i+1 < len(yyTok3); i += 2 {
		yyExternal[int(yyTok3[i+1])] = int(yyTok3[i])
	}
	yyExternal[int(yyTok1[0])] = 0
}

// lrFeed runs the parser tables from the state stack st on the internal token
// tok, through every reduction tok causes, and reports the stack once tok is
// shifted -- or ok false when tok is a syntax error there.  An accepted end of
// input counts as shifted.  st is not modified.
//
// This is goyacc's driver loop with the semantic actions and the error
// recovery left out; the grammar has no `error` productions, so the parser
// stops at the first syntax error and recovery never runs.
func lrFeed(st []int, tok int) (_ []int, ok bool) {
	st = append([]int(nil), st...)
	for steps := 0; steps < 100000 && len(st) > 0; steps++ {
		state := st[len(st)-1]
		if n := int(yyPact[state]); n > yyFlag {
			n += tok
			if n >= 0 && n < yyLast {
				if s := int(yyAct[n]); int(yyChk[s]) == tok {
					return append(st, s), true
				}
			}
		}
		n := int(yyDef[state])
		if n == -2 {
			xi := 0
			for yyExca[xi] != -1 || int(yyExca[xi+1]) != state {
				xi += 2
			}
			for xi += 2; ; xi += 2 {
				if n = int(yyExca[xi]); n < 0 || n == tok {
					break
				}
			}
			if n = int(yyExca[xi+1]); n < 0 {
				return st, true // accept
			}
		}
		if n == 0 {
			return nil, false
		}
		if len(st) <= int(yyR2[n]) {
			return nil, false
		}
		st = st[:len(st)-int(yyR2[n])]
		lhs := int(yyR1[n])
		g := int(yyPgo[lhs])
		next := int(yyAct[g])
		if j := g + st[len(st)-1] + 1; j < yyLast {
			if s := int(yyAct[j]); int(yyChk[s]) == -lhs {
				next = s
			}
		}
		st = append(st, next)
	}
	return nil, false
}

// lrStackAt replays toks[:i] from the start state and returns the stack, or
// nil if some token in that prefix is not accepted.
func lrStackAt(toks []seenToken, i int) []int {
	st := []int{0}
	for _, t := range toks[:i] {
		var ok bool
		if st, ok = lrFeed(st, yyInternal(t.code)); !ok {
			return nil
		}
	}
	return st
}

// lrAccepts reports whether the codes, fed one after another from st, are all
// accepted.
func lrAccepts(st []int, codes ...int) bool {
	for _, c := range codes {
		var ok bool
		if st, ok = lrFeed(st, yyInternal(c)); !ok {
			return false
		}
	}
	return true
}

// lrExpected returns the codes (as Lex returns them) the parser would accept
// next from st.
func lrExpected(st []int) map[int]bool {
	out := map[int]bool{}
	for tok := 1; tok <= len(yyToknames); tok++ {
		if tok == yyErrCode || tok == yyErrCode+1 { // error, $unk
			continue
		}
		if _, ok := lrFeed(st, tok); ok {
			if c, ok := yyExternal[tok]; ok {
				out[c] = true
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Spelling tokens the way the author wrote them.

var typeTokens = []int{INTEGER, FLOAT, STRING, LLKEY, VECTOR, QUATERNION, LIST}

func isTypeToken(code int) bool {
	for _, t := range typeTokens {
		if t == code {
			return true
		}
	}
	return false
}

// isOperand reports whether a token is a whole value by itself: a name or a
// literal.
func isOperand(code int) bool {
	switch code {
	case IDENTIFIER, MARKED_IDENTIFIER, INTEGER_CONSTANT, FP_CONSTANT, STRING_CONSTANT:
		return true
	}
	return false
}

// spellCode spells a token code with no source text: `;`, `integer`, `==`.
func spellCode(code int) string {
	switch code {
	case 0:
		return "end of file"
	case '\n':
		return "end of line"
	case IDENTIFIER, MARKED_IDENTIFIER:
		return "a name"
	case INTEGER_CONSTANT, FP_CONSTANT:
		return "a number"
	case STRING_CONSTANT:
		return "a string"
	case STATE_DEFAULT:
		return "`default`"
	case SEALED_OPEN:
		return "`${`"
	case SEALED_CLOSE:
		return "`}$`"
	case PERIOD:
		return "`.`"
	case MAGIC:
		return "a special comment"
	}
	s := KeyWord(code).String()
	if strings.HasPrefix(s, "T") && s != "T" {
		// No spelling: fall back on the grammar's own name for it.
		if t := yyInternal(code); t >= 1 && t <= len(yyToknames) {
			return yyToknames[t-1]
		}
	}
	return "`" + s + "`"
}

// spell spells a token from the source: what the author wrote, quoted.
func (t seenToken) spell() string {
	if t.code <= 0 {
		return "end of file"
	}
	if t.code == '\n' {
		return "end of line"
	}
	// Only a name, a keyword or a literal is spelled from the source; the
	// excerpt behind a punctuation token can carry the blanks after it.
	text := strings.TrimSpace(t.text)
	if text != "" && isWordStart(text[0]) && !strings.ContainsAny(text, "\n\r`") {
		if r := []rune(text); t.code == STRING_CONSTANT && len(r) > 24 {
			text = string(r[:20]) + `..."`
		}
		return "`" + text + "`"
	}
	return spellCode(t.code)
}

// isWordStart reports whether b can begin a name, keyword or literal.
func isWordStart(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' ||
		b == '_' || b == '$' || b == '"' || b == '.'
}

// tokenGroup is a set of tokens named by what they begin -- "an expression"
// -- rather than listed one by one.
type tokenGroup struct {
	name string
	// codes must all be acceptable for the group to be named; covers are
	// the tokens it then stands for, which is codes and possibly more.
	codes, covers map[int]bool
}

// tokenGroups are found by asking the parser: each probe is a token sequence
// that leaves it where exactly one kind of thing may come next, and what it
// accepts there, less the closer the probe also allows, is the group.  Asked
// rather than written down, so a new eLSL expression keyword joins "an
// expression" without anyone remembering to add it.  A probe the grammar no
// longer accepts gives an empty group, and the tokens are then listed.
var tokenGroups = sync.OnceValue(func() []tokenGroup {
	accepted := func(codes ...int) map[int]bool {
		st := []int{0}
		for _, c := range codes {
			var ok bool
			if st, ok = lrFeed(st, yyInternal(c)); !ok {
				return nil
			}
		}
		return lrExpected(st)
	}
	without := func(m map[int]bool, codes ...int) map[int]bool {
		for _, c := range codes {
			delete(m, c)
		}
		return m
	}
	group := func(name string, codes map[int]bool) tokenGroup {
		return tokenGroup{name: name, codes: codes, covers: codes}
	}
	event := []int{STATE_DEFAULT, '{', IDENTIFIER, '(', ')', '{'}
	call := append(event, IDENTIFIER, '(')
	gs := []tokenGroup{
		group("a statement", without(accepted(event...), '}')),
		group("an expression", without(accepted(call...), ')')),
		group("a type", without(accepted(STATE_DEFAULT, '{', IDENTIFIER, '('), ')')),
		group("a declaration", accepted()),
		{
			// What may follow a value is the binary operators; what may
			// follow a NAME adds assignment, `++`, `.`, `[` and a call's
			// `(`.  Either reads as "an operator".
			name:   "an operator",
			codes:  without(accepted(append(call, INTEGER_CONSTANT)...), ')', ','),
			covers: without(accepted(append(event, IDENTIFIER)...), ';', ',', ':', VAR_ASSIGN),
		},
	}
	for i := range gs {
		for c := range gs[i].codes {
			gs[i].covers[c] = true
		}
	}
	// A larger group is tried first: a statement can begin with an
	// expression, and a global with a type.
	sort.SliceStable(gs, func(a, b int) bool { return len(gs[a].codes) > len(gs[b].codes) })
	return gs
})

// describeExpected renders the tokens the parser would have accepted, or ""
// when there are too many to be worth listing.
func describeExpected(expected map[int]bool) string {
	if len(expected) == 0 {
		return ""
	}
	exp := make(map[int]bool, len(expected))
	for k := range expected {
		exp[k] = true
	}
	var items []string
	for _, g := range tokenGroups() {
		if len(g.codes) == 0 {
			continue
		}
		all, fresh := true, false
		for c := range g.codes {
			all = all && expected[c]
			fresh = fresh || exp[c]
		}
		// A group inside one already named adds nothing.
		if all && fresh {
			items = append(items, g.name)
			for c := range g.covers {
				delete(exp, c)
			}
		}
	}
	if exp[IDENTIFIER] || exp[MARKED_IDENTIFIER] {
		items = append(items, "a name")
		delete(exp, IDENTIFIER)
		delete(exp, MARKED_IDENTIFIER)
	}
	if exp[INTEGER_CONSTANT] || exp[FP_CONSTANT] {
		items = append(items, "a number")
		delete(exp, INTEGER_CONSTANT)
		delete(exp, FP_CONSTANT)
	}
	var rest []int
	for c := range exp {
		rest = append(rest, c)
	}
	sort.Ints(rest)
	for _, c := range rest {
		items = append(items, spellCode(c))
	}
	if len(items) > 4 {
		return ""
	}
	return orList(items)
}

// orList joins items as "a, b or c".
func orList(items []string) string { return joinList(items, "or") }

// joinList joins items as a list in words: "a", "a and b", "a, b and c".
func joinList(items []string, conj string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " " + conj + " " + items[len(items)-1]
}

// ---------------------------------------------------------------------------
// The explanation.

// typeTypos maps names written where a type belongs to the LSL type meant.
var typeTypos = map[string]string{
	"int": "integer", "bool": "integer", "boolean": "integer", "long": "integer",
	"short": "integer", "char": "string", "str": "string", "String": "string",
	"double": "float", "real": "float", "number": "float",
	"uuid": "key", "UUID": "key", "Key": "key",
	"rot": "rotation", "quat": "rotation", "Rotation": "rotation",
	"vec": "vector", "vec3": "vector", "Vector": "vector",
	"array": "list", "List": "list",
	"Integer": "integer", "Float": "float",
}

// openBracket is an unmatched `(`, `[` or `{` before the failing token.
type openBracket struct {
	i    int // index in toks
	code int // `(`, `[` or `{`; a `${` is a `{` here
}

// spellOpen is how the opener was written: `${` for a sealed block.
func (c *syntaxContext) spellOpen(b openBracket) string {
	if c.toks[b.i].code == SEALED_OPEN {
		return "`${`"
	}
	return fmt.Sprintf("`%c`", rune(b.code))
}

// syntaxContext is what the rules look at: the tokens, the replayed parser
// stacks, and facts derived from them.
type syntaxContext struct {
	toks []seenToken
	la   seenToken // the token the parser failed on
	// next is the token after la, when peekTokens could tell; code -1 when
	// it could not.
	next seenToken
	// after is next and the plain tokens that follow it, as far as
	// peekTokens could tell; empty when next is unknown.
	after  []seenToken
	prev   seenToken // the one before it; code -1 when there is none
	before []int     // the stack just before la
	exp    map[int]bool
	open   []openBracket // unmatched openers before la, outermost first
	// braces are the matched `{`...`}` pairs before la, as indexes in toks.
	braces [][2]int
	// stateSeen is set once a state has begun at the top level.
	stateSeen bool
	// known reports whether a name is declared where the parse stopped: a
	// builtin, or a function, variable or constant of the script's.
	known func(name string) bool
	// keyword reports whether a word is a keyword in this parse.
	keyword func(word string) bool
	// standard is set under #pragma standard, where no eLSL spelling exists.
	standard bool
}

func (c *syntaxContext) prevIs(codes ...int) bool {
	for _, k := range codes {
		if c.prev.code == k {
			return true
		}
	}
	return false
}

// innermost returns the innermost unmatched opener of kind code, or nil.
func (c *syntaxContext) innermost(code int) *openBracket {
	for i := len(c.open) - 1; i >= 0; i-- {
		if c.open[i].code == code {
			return &c.open[i]
		}
	}
	return nil
}

// tokenBefore returns the code of the token before toks[i], or -1.
func (c *syntaxContext) tokenBefore(i int) int {
	if i <= 0 {
		return -1
	}
	return c.toks[i-1].code
}

// inStateBody reports whether the innermost open brace is a state's.
func (c *syntaxContext) inStateBody() bool {
	if len(c.open) == 0 {
		return false
	}
	b := c.open[len(c.open)-1]
	if b.code != '{' {
		return false
	}
	switch c.tokenBefore(b.i) {
	case STATE_DEFAULT:
		return true
	case IDENTIFIER:
		return c.tokenBefore(b.i-1) == STATE
	}
	return false
}

// braceDepth is the number of open braces before la.
func (c *syntaxContext) braceDepth() int {
	n := 0
	for _, b := range c.open {
		if b.code == '{' {
			n++
		}
	}
	return n
}

// explainSyntaxError returns the message for the syntax error goyacc reported
// as msg at the last token in x.seen.
func (x *yyLex) explainSyntaxError(msg string) (out string) {
	// A fault here must never cost the author the error itself.
	defer func() {
		if r := recover(); r != nil {
			syntaxHintFaults.Add(1)
			out = msg
		}
	}()
	c, ok := newSyntaxContext(x.seen)
	if !ok {
		if len(x.seen) < syntaxHintLimit {
			syntaxHintFaults.Add(1)
		}
		return msg
	}
	if c.after = x.peekTokens(8); len(c.after) > 0 {
		c.next = c.after[0]
	}
	c.standard = x.standard()
	c.keyword = func(word string) bool {
		_, ok := x.identifiers[word]
		return ok
	}
	c.known = func(name string) bool {
		for s := x.scope; s != nil; s = s.parent {
			if s.Lookup(name) != nil {
				return true
			}
		}
		return false
	}
	if why := c.explain(); why != "" {
		return "syntax error: " + why
	}
	return msg
}

func newSyntaxContext(toks []seenToken) (*syntaxContext, bool) {
	n := len(toks)
	if n == 0 || n >= syntaxHintLimit {
		return nil, false
	}
	c := &syntaxContext{toks: toks, la: toks[n-1], prev: seenToken{code: -1}, next: seenToken{code: -1}}
	if n >= 2 {
		c.prev = toks[n-2]
	}
	c.before = lrStackAt(toks, n-1)
	if c.before == nil || lrAccepts(c.before, c.la.code) {
		// The replay disagrees with the parser; say nothing it did not.
		return nil, false
	}
	c.exp = lrExpected(c.before)
	for i, t := range toks[:n-1] {
		switch t.code {
		case '(', '[', '{', SEALED_OPEN:
			code := t.code
			if code == SEALED_OPEN {
				code = '{'
			}
			// `default {` or `state name {` at the top level.
			if code == '{' && c.braceDepth() == 0 &&
				(c.tokenBefore(i) == STATE_DEFAULT || c.tokenBefore(i) == IDENTIFIER && c.tokenBefore(i-1) == STATE) {
				c.stateSeen = true
			}
			c.open = append(c.open, openBracket{i: i, code: code})
		case ')', ']', '}', SEALED_CLOSE:
			want := map[int]int{')': '(', ']': '[', '}': '{', SEALED_CLOSE: '{'}[t.code]
			if k := len(c.open); k > 0 && c.open[k-1].code == want {
				if want == '{' {
					c.braces = append(c.braces, [2]int{c.open[k-1].i, i})
				}
				c.open = c.open[:k-1]
			}
		}
	}
	return c, true
}

// explain tries each rule in turn: the specific ones first, because a repair
// that "works" is not always the right one -- `key + 1` parses as soon as a
// `(` is inserted after `key`, and `key(+1)` is not what the author meant.
func (c *syntaxContext) explain() string {
	for _, rule := range []func(*syntaxContext) string{
		ruleDisabledKeyword,
		ruleElse,
		ruleTypedHeader,
		ruleUnmatchedCloser,
		ruleTopLevelOrder,
		ruleCastParen,
		ruleTypeAsValue,
		ruleKeywordAsName,
		ruleUnknownType,
		ruleNameForType,
		ruleBareIf,
		ruleMissingOperator,
		ruleTripleEquals,
		ruleMissingOperand,
		ruleCommaInParens,
		ruleStrayComma,
		ruleCastValue,
		ruleStatementOutside,
		ruleConditionParen,
		ruleConditional,
		ruleEventParams,
		ruleEmptyState,
		ruleSemicolonAfterBrace,
		ruleExtraSemicolon,
		ruleTrailingComma,
		ruleEndOfFile,
		ruleForHeader,
		ruleIncDec,
		ruleNoBody,
		ruleReturnType,
		ruleParamTypes,
		ruleNestedFunction,
		ruleMissingToken,
	} {
		if s := rule(c); s != "" {
			return s
		}
	}
	return c.generic()
}

// generic is goyacc's message, with the tokens spelled as written and the
// expected ones listed in full (or named by what they begin).
func (c *syntaxContext) generic() string {
	s := "unexpected " + strings.TrimPrefix(c.la.spell(), "a ")
	if e := describeExpected(c.exp); e != "" {
		s += ", expecting " + e
	}
	return s
}

// `key + 1`, `for (integer i = 0; ...)`: a type where a value belongs.  The
// parser takes a type in an expression as the start of a conversion, `key(x)`,
// so all it can say is that it wanted a `(`.
func ruleTypeAsValue(c *syntaxContext) string {
	if !isTypeToken(c.prev.code) || c.la.code == '(' || !c.exp['('] || c.exp[IDENTIFIER] {
		return ""
	}
	if c.la.code == IDENTIFIER {
		if s := c.missingSemicolonBefore(len(c.toks) - 2); s != "" {
			return s
		}
		// `foo(integer a` inside a body: a function header, not a call.
		if b := c.innermost('('); b != nil && c.braceDepth() > 0 && !c.inStateBody() && c.headerAt(b.i) {
			return c.nestedFunction(c.headerStart(b.i))
		}
		if b := c.innermost('('); b != nil && c.tokenBefore(b.i) == FOR {
			return fmt.Sprintf("a `for` header cannot declare a variable: declare %s before the loop", c.la.spell())
		}
		return fmt.Sprintf("%s %s declares a variable, which is not allowed here", c.prev.spell(), c.la.spell())
	}
	return fmt.Sprintf("unexpected %s after %s: a type is not a value (a cast is written `(%s)x`)",
		c.la.spell(), c.prev.spell(), KeyWord(c.prev.code))
}

// `integer state = 1;`
//
// Only where nothing but a name can follow -- after a type, `state`, `jump` or
// `@` -- since a keyword at the start of a statement or a global is usually
// the keyword, misplaced.
func ruleKeywordAsName(c *syntaxContext) string {
	if !c.exp[IDENTIFIER] || c.la.code == IDENTIFIER || c.la.text == "" || !isWordStart(c.la.text[0]) {
		return ""
	}
	if !isTypeToken(c.prev.code) && !c.prevIs(STATE, JUMP, '@') {
		return ""
	}
	return fmt.Sprintf("%s is a keyword and cannot be used as a name", c.la.spell())
}

// `bool done;`, `foo(int a)`: a name where a type belongs.
func ruleUnknownType(c *syntaxContext) string {
	if c.prev.code != IDENTIFIER || c.la.code != IDENTIFIER || c.prev.line != c.la.line {
		return ""
	}
	// `llOwnerSay x)` is a missing `(`, not a type named llOwnerSay.
	if c.known != nil && c.known(c.prev.text) {
		return ""
	}
	st := lrStackAt(c.toks, len(c.toks)-2)
	if st == nil || !c.continues(st, INTEGER) {
		return ""
	}
	return c.notAType(c.prev)
}

// notAType says a name is not a type, and which type was likely meant.  (An
// `int` that would parse as one is ruleDisabledKeyword's.)
func (c *syntaxContext) notAType(t seenToken) string {
	s := fmt.Sprintf("%s is not a type", t.spell())
	if m, ok := typeTypos[t.text]; ok {
		s += fmt.Sprintf("; did you mean `%s`?", m)
	}
	return s
}

// `a = a b;`: two values in a row on one line.
func ruleMissingOperator(c *syntaxContext) string {
	if !isOperand(c.prev.code) || !isOperand(c.la.code) || c.prev.line != c.la.line {
		return ""
	}
	comma := c.continues(c.before, ',')
	semi := c.continues(c.before, ';')
	op := c.continues(c.before, '+')
	switch {
	case comma:
		return fmt.Sprintf("missing `,` between %s and %s", c.prev.spell(), c.la.spell())
	case semi && op:
		return fmt.Sprintf("missing `;` or an operator between %s and %s", c.prev.spell(), c.la.spell())
	case op:
		return fmt.Sprintf("missing an operator between %s and %s", c.prev.spell(), c.la.spell())
	}
	return ""
}

// `if a == 1`
func ruleConditionParen(c *syntaxContext) string {
	if !c.prevIs(IF, WHILE, FOR, SWITCH, RSWITCH, ISWITCH) || c.la.code == '(' || !c.exp['('] {
		return ""
	}
	what := "condition"
	if c.prev.code == FOR {
		what = "header"
	}
	return fmt.Sprintf("%s must be followed by `(`: its %s goes in parentheses", c.prev.spell(), what)
}

func ruleElse(c *syntaxContext) string {
	if c.la.code != ELSE {
		return ""
	}
	// `if (x) { a; else`: the if's block is still open.
	if c.continues(c.before, '}') {
		return "missing `}` before `else`"
	}
	if c.prev.code == '}' {
		return "`else` without an `if`" + c.extraBrace()
	}
	return "`else` without an `if`"
}

// `integer g;` after the states, `state foo { ... }` before `default`.
func ruleTopLevelOrder(c *syntaxContext) string {
	if c.braceDepth() != 0 || len(c.open) != 0 {
		return ""
	}
	if c.la.code == STATE && !c.stateSeen {
		return "the first state must be `default`"
	}
	if c.stateSeen && c.la.code != STATE && c.la.code > 0 && c.la.code != '}' {
		// Indented, it was meant to be inside the state.
		if _, _, d, ok := c.misalignedPair(-1); ok && d > 0 && c.la.col > 0 {
			return "a statement or event outside any state" + c.extraBrace()
		}
		return fmt.Sprintf("unexpected %s after a state: globals and functions must come before the first state", c.la.spell())
	}
	return ""
}

// `a ? b : c`
func ruleConditional(c *syntaxContext) string {
	if c.la.code != '?' {
		return ""
	}
	return "LSL has no `?:` operator; use `if`"
}

// `state_entry { ... }`
func ruleEventParams(c *syntaxContext) string {
	if c.prev.code != IDENTIFIER || c.la.code != '{' || !c.exp['('] || !c.inStateBody() {
		return ""
	}
	return fmt.Sprintf("%s needs a parameter list, even an empty one: `%s()`", c.prev.spell(), c.prev.text)
}

// `default { }`
func ruleEmptyState(c *syntaxContext) string {
	if c.la.code != '}' || c.prev.code != '{' || !c.inStateBody() {
		return ""
	}
	return "a state must have at least one event handler"
}

// `foo() { };` at the top level, or after an event.
func ruleSemicolonAfterBrace(c *syntaxContext) string {
	if c.la.code != ';' || c.prev.code != '}' {
		return ""
	}
	return "no `;` belongs after this `}`"
}

// `llSetText("x", <1, 1, 1>, 1.0,)`
func ruleTrailingComma(c *syntaxContext) string {
	if c.prev.code != ',' || (c.la.code != ')' && c.la.code != ']') {
		return ""
	}
	return fmt.Sprintf("unexpected %s: a `,` must be followed by another value", c.la.spell())
}

func ruleEndOfFile(c *syntaxContext) string {
	if c.la.code > 0 {
		return ""
	}
	if b := c.innermost('{'); b != nil {
		if i := c.misindentedBrace(b.i); i >= 0 {
			return fmt.Sprintf("unexpected end of file: a `}` is missing, going by the indentation for the `{` on %s", c.where(c.toks[i]))
		}
		return fmt.Sprintf("unexpected end of file: the %s on %s is never closed", c.spellOpen(*b), c.where(c.toks[b.i]))
	}
	if b := c.innermost('('); b != nil {
		return fmt.Sprintf("unexpected end of file: the `(` on %s is never closed", c.where(c.toks[b.i]))
	}
	return ""
}

// `for (i = 0, i < 3, i++)`
func ruleForHeader(c *syntaxContext) string {
	b := c.innermost('(')
	if b == nil || c.tokenBefore(b.i) != FOR || c.la.code != ')' || !c.exp[';'] {
		return ""
	}
	return "a `for` header has three parts, separated by `;`: for (start; condition; step)"
}

// `1++`
func ruleIncDec(c *syntaxContext) string {
	if c.la.code != INC_OP && c.la.code != DEC_OP {
		return ""
	}
	return fmt.Sprintf("%s needs a variable", c.la.spell())
}

// `foo(a) { }` at the top level: an untyped parameter makes the header a call.
func ruleParamTypes(c *syntaxContext) string {
	if c.la.code != '{' || c.prev.code != ')' || len(c.open) != 0 {
		return ""
	}
	return "a function's parameters each need a type, as in `foo(integer a)`"
}

// `foo() { bar() { } }`
func ruleNestedFunction(c *syntaxContext) string {
	if c.la.code != '{' || c.prev.code != ')' || c.braceDepth() == 0 {
		return ""
	}
	i := c.matchOpen(len(c.toks) - 2)
	if i < 0 || !c.headerAt(i) {
		return ""
	}
	return c.nestedFunction(c.headerStart(i))
}

// nestedFunction is the message for a function or event header met inside a
// body, which is almost always a `}` left out above it.
//
// header is the index of the header's first token.  When no `}` before it is
// misaligned, the `}` left out is the last of a block, and the block is the
// outermost open one indented at least as deeply as the header: a header at
// the left margin cannot be inside a function written at the left margin.
func (c *syntaxContext) nestedFunction(header int) string {
	s := "a function or event cannot be defined inside another one"
	b := c.innermost('{')
	if b == nil {
		return s
	}
	i := c.misindentedBrace(b.i)
	if i < 0 && header >= 0 {
		if c.lineStart(header) == header {
			for _, o := range c.open {
				if o.code != '{' || c.toks[o.i].path != c.toks[header].path {
					continue
				}
				if c.toks[c.lineStart(o.i)].col >= c.toks[header].col {
					i = o.i
					break
				}
			}
		}
	}
	if i >= 0 {
		return s + fmt.Sprintf(" -- a `}` is missing, going by the indentation for the `{` on %s", c.where(c.toks[i]))
	}
	return s + " (is a `}` missing above it?)"
}

// headerStart returns the index of the first token of the header whose `(` is
// at toks[i]: the name, or the return type before it.
func (c *syntaxContext) headerStart(i int) int {
	if i >= 2 && isTypeToken(c.toks[i-2].code) {
		return i - 2
	}
	return i - 1
}

// headerAt reports whether the `(` at toks[i] follows a name that begins a
// statement: `foo(` or `integer foo(` -- what a function header looks like.
func (c *syntaxContext) headerAt(i int) bool {
	if i < 1 || c.toks[i-1].code != IDENTIFIER {
		return false
	}
	switch k := c.tokenBefore(i - 1); {
	case k == ';' || k == '{' || k == '}':
		return true
	case isTypeToken(k):
		switch c.tokenBefore(i - 2) {
		case ';', '{', '}':
			return true
		}
	}
	return false
}

// `llOwnerSay("x"));`, a `}` too many.
func ruleUnmatchedCloser(c *syntaxContext) string {
	opener := map[int]int{')': '(', ']': '[', '}': '{'}[c.la.code]
	if opener == 0 || c.innermost(opener) != nil {
		return ""
	}
	s := fmt.Sprintf("%s has no matching `%c`", c.la.spell(), rune(opener))
	if c.la.code == '}' {
		if _, cl, d, ok := c.misalignedPair(-1); ok && d > 0 {
			s += fmt.Sprintf(" -- going by the indentation, the `}` on %s is the one too many", c.where(c.toks[cl]))
		}
	}
	return s
}

// A single missing token: the one insertion that lets the parse go on.
func ruleMissingToken(c *syntaxContext) string {
	if c.prev.code < 0 {
		return ""
	}
	var works []int
	for _, k := range []int{';', ')', ']', '}', ',', '('} {
		if k != c.la.code && c.continues(c.before, k) {
			works = append(works, k)
		}
	}
	newLine := c.la.line > c.prev.line || c.la.path != c.prev.path
	for _, k := range works {
		if k == ';' && (newLine || len(works) == 1) {
			if newLine {
				return fmt.Sprintf("missing `;` after %s at the end of %s", c.prev.spell(), c.where(c.prev))
			}
			return fmt.Sprintf("missing `;` before %s", c.la.spell())
		}
	}
	if len(works) != 1 {
		return ""
	}
	k := works[0]
	if k == ')' {
		if b := c.innermost('('); b != nil && b.i > 0 && c.toks[b.i-1].code == IDENTIFIER {
			return fmt.Sprintf("missing `)` before %s, to close `%s(`", c.la.spell(), c.toks[b.i-1].text)
		}
	}
	if k == '(' && c.prev.code == IDENTIFIER {
		return fmt.Sprintf("missing `(` after %s", c.prev.spell())
	}
	return fmt.Sprintf("missing `%c` before %s", rune(k), c.la.spell())
}

// matchOpen returns the index of the `(` that the `)` at toks[i] closes, or -1.
func (c *syntaxContext) matchOpen(i int) int {
	depth := 0
	for ; i >= 0; i-- {
		switch c.toks[i].code {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// `(string 1`
func ruleCastParen(c *syntaxContext) string {
	n := len(c.toks)
	if !isTypeToken(c.prev.code) || c.tokenBefore(n-2) != '(' || !c.exp[')'] || c.la.code == ')' {
		return ""
	}
	return fmt.Sprintf("missing `)` after %s: a cast is written `(%s)x`", c.prev.spell(), KeyWord(c.prev.code))
}

// `if a == 1 llOwnerSay("x");`: eLSL takes `if cond { ... }`, so the parser
// reads on through the condition and only fails when no `{` comes.
func ruleBareIf(c *syntaxContext) string {
	if !c.exp['{'] || c.la.code == '{' {
		return ""
	}
	depth := 0
	for i := len(c.toks) - 2; i >= 0; i-- {
		switch k := c.toks[i].code; k {
		case ')', ']':
			depth++
		case '(', '[':
			depth--
		case ';', '{', '}':
			if depth <= 0 {
				return ""
			}
		case IF:
			if depth == 0 && i+1 < len(c.toks) && c.toks[i+1].code != '(' {
				return "put the `if` condition in parentheses, or follow it with a `{` block"
			}
			return ""
		}
		if depth < 0 {
			return ""
		}
	}
	return ""
}

// `else }`, `if (x) }`
func ruleNoBody(c *syntaxContext) string {
	// A statement is what the parser wants -- for a `do ... while (x)` it
	// wants a `;` instead, and that is left to ruleMissingToken.
	if c.la.code != '}' || !c.exp[IF] {
		return ""
	}
	if c.prev.code == ELSE {
		return "`else` must be followed by a statement"
	}
	if c.prev.code == ')' {
		if i := c.matchOpen(len(c.toks) - 2); i > 0 {
			switch k := c.toks[i-1].code; k {
			case IF, WHILE, FOR:
				return fmt.Sprintf("`%s (...)` must be followed by a statement", KeyWord(k))
			}
		}
	}
	return ""
}

// `foo() integer { ... }`
func ruleReturnType(c *syntaxContext) string {
	if len(c.open) != 0 || c.prev.code != ')' || !isTypeToken(c.la.code) {
		return ""
	}
	return fmt.Sprintf("a function's return type goes before its name, as in `%s foo()`", KeyWord(c.la.code))
}

// binaryOps are the operators that need a value on each side.
var binaryOps = map[int]bool{
	'+': true, '-': true, '*': true, '/': true, '%': true, '<': true, '>': true,
	'&': true, '|': true, '^': true, '=': true, EQ: true, NEQ: true, LEQ: true,
	GEQ: true, BOOLEAN_AND: true, BOOLEAN_OR: true, SHIFT_LEFT: true,
	SHIFT_RIGHT: true, ADD_ASSIGN: true, SUB_ASSIGN: true, MUL_ASSIGN: true,
	DIV_ASSIGN: true, MOD_ASSIGN: true, OR_ASSIGN: true, AND_ASSIGN: true,
	XOR_ASSIGN: true, LSHIFT_ASSIGN: true, RSHIFT_ASSIGN: true,
}

// `a === 1`
func ruleTripleEquals(c *syntaxContext) string {
	if c.prev.code != EQ || c.la.code != '=' {
		return ""
	}
	return "LSL has no `===`; use `==`"
}

// `x = a + ;`, `f(a >, b)`
func ruleMissingOperand(c *syntaxContext) string {
	if !binaryOps[c.prev.code] || !c.exp[IDENTIFIER] {
		return ""
	}
	switch c.la.code {
	case ')', ']', ',', ';', '}', 0:
	default:
		return ""
	}
	s := fmt.Sprintf("missing a value after %s", c.prev.spell())
	if c.prev.code == '>' {
		// `[PRIM_COLOR, ALL_SIDES <1, 1, 1>, 1.0]`: with no `,` before it
		// the vector's `<` is a less-than, and its `>` a greater-than.
		if i := c.lessThanBefore(len(c.toks) - 2); i >= 0 {
			s += fmt.Sprintf(" (is a `,` missing before the `<` on %s?)", c.where(c.toks[i]))
		}
	}
	return s
}

// lessThanBefore returns the index of a `<` in the same bracket level as
// toks[end], after a value, or -1.
func (c *syntaxContext) lessThanBefore(end int) int {
	depth := 0
	for i := end - 1; i > 0; i-- {
		switch c.toks[i].code {
		case ')', ']':
			depth++
		case '(', '[':
			if depth--; depth < 0 {
				return -1
			}
		case ';', '{', '}':
			return -1
		case '<':
			if p := c.toks[i-1].code; depth == 0 && (isOperand(p) || p == ')' || p == ']') {
				return i
			}
		}
	}
	return -1
}

// `list l = (1, 2);`
func ruleCommaInParens(c *syntaxContext) string {
	if c.la.code != ',' {
		return ""
	}
	b := c.innermost('(')
	if b == nil || (len(c.open) > 0 && c.open[len(c.open)-1] != *b) {
		return ""
	}
	// Only a `(` that begins a value -- `= (1, 2)`, `return (1, 2)` -- reads
	// as an attempt at a list; `((0, x)` is a stray `(`.
	switch c.tokenBefore(b.i) {
	case '=', RETURN, ADD_ASSIGN:
	default:
		return ""
	}
	return "a `,` cannot separate values inside `( )`: a list is written `[a, b]`"
}

// `link_message(int n, ...)`: a name where only a type can go.
func ruleNameForType(c *syntaxContext) string {
	if c.la.code != IDENTIFIER || c.exp[IDENTIFIER] || !c.exp[INTEGER] {
		return ""
	}
	return c.notAType(c.la)
}

// missingSemicolonBefore says a `;` is missing before toks[i] when one there
// lets the parse take toks[i] and the token after it.
func (c *syntaxContext) missingSemicolonBefore(i int) string {
	if i < 1 || i+1 >= len(c.toks) {
		return ""
	}
	st := lrStackAt(c.toks, i)
	codes := []int{';'}
	for _, t := range c.toks[i:] {
		codes = append(codes, t.code)
	}
	if c.next.code >= 0 && c.la.code > 0 {
		codes = append(codes, c.next.code)
	}
	if st == nil || !lrAccepts(st, codes...) {
		return ""
	}
	if p := c.toks[i-1]; p.line < c.toks[i].line || p.path != c.toks[i].path {
		return fmt.Sprintf("missing `;` after %s at the end of %s", p.spell(), c.where(p))
	}
	return fmt.Sprintf("missing `;` before %s", c.toks[i].spell())
}

// `x = a, b;`: a `,` inside no brackets.
func ruleStrayComma(c *syntaxContext) string {
	if c.la.code != ',' {
		return ""
	}
	if len(c.open) > 0 && c.open[len(c.open)-1].code != '{' {
		return ""
	}
	return "unexpected `,` outside any `( )` or `[ ]`"
}

// `(string))`: a cast with nothing to cast.
func ruleCastValue(c *syntaxContext) string {
	n := len(c.toks)
	if c.prev.code != ')' || n < 4 || !isTypeToken(c.toks[n-3].code) || c.toks[n-4].code != '(' {
		return ""
	}
	switch c.la.code {
	case ')', ']', ',', ';', '}', 0:
		return fmt.Sprintf("missing a value after the cast `(%s)`", KeyWord(c.toks[n-3].code))
	}
	return ""
}

// A statement among a state's events, or after the states: almost always a
// `}` too many above it, which closed the event or the state early.
//
// Recognized by where the parser is, not by the statement: at a point where it
// wants the next event (or state), a token that cannot begin one; or a name
// there that goes on as something other than an event header.
func ruleStatementOutside(c *syntaxContext) string {
	n := len(c.toks)
	// `state foo {` met inside a state: that one is a `}` short.
	if c.continues(c.before, '}') {
		return ""
	}
	switch {
	case c.eventStart(n - 1):
		// A lone `;` there is ruleSemicolonAfterBrace's or
		// ruleExtraSemicolon's.
		if c.la.code == IDENTIFIER || c.la.code == '}' || c.la.code == ';' || c.la.code == 0 {
			return ""
		}
	case c.topStart(n - 1):
		switch c.la.code {
		case IF, FOR, WHILE, DO, RETURN, JUMP, SWITCH, RSWITCH, ISWITCH, BREAK, CONTINUE, '{', '@', INC_OP, DEC_OP:
		default:
			return ""
		}
	case c.prev.code == IDENTIFIER && (c.eventStart(n-2) || c.topStart(n-2)):
		// `x = 1;`, `x++;`, `llOwnerSay("x");` where an event belongs.
		if c.la.code == '{' {
			return "" // `state_entry {`: see ruleEventParams
		}
		if c.la.code == '(' {
			return ""
		}
		if c.innermost('(') == nil && !binaryOps[c.la.code] && c.la.code != INC_OP && c.la.code != DEC_OP && c.la.code != PERIOD && c.la.code != '[' {
			return ""
		}
	case c.prev.code == '(' && n >= 3 && c.toks[n-3].code == IDENTIFIER && (c.eventStart(n-3) || c.topStart(n-3)):
		// `llOwnerSay("x")` there: read as an event whose parameters
		// should be types.
		if c.la.code == ')' || isTypeToken(c.la.code) || c.la.code == IDENTIFIER {
			return ""
		}
	default:
		if len(c.open) != 0 {
			return ""
		}
		switch c.la.code {
		case IF, FOR, WHILE, DO, RETURN, JUMP, SWITCH, RSWITCH, ISWITCH, BREAK, CONTINUE:
		default:
			return ""
		}
	}
	s := "a statement outside any function or event"
	if _, _, d, ok := c.misalignedPair(-1); ok && d > 0 {
		return s + c.extraBrace()
	}
	if c.prev.code == '}' || c.prev.code == IDENTIFIER && c.tokenBefore(n-2) == '}' ||
		c.prev.code == '(' && n >= 4 && c.toks[n-4].code == '}' {
		return s + c.extraBrace()
	}
	return s
}

// eventStart reports whether the parser, having taken toks[:i], is where a
// state's next event handler would begin.
func (c *syntaxContext) eventStart(i int) bool {
	if i < 0 {
		return false
	}
	st := lrStackAt(c.toks, i)
	if st == nil {
		return false
	}
	exp := lrExpected(st)
	return exp['}'] && exp[IDENTIFIER] && !exp[IF] && !exp[INTEGER]
}

// topStart reports whether toks[i] would begin a global, function or state:
// it is outside every bracket, and what comes before it ends something.  i is
// la or the token just before it, so the brackets open before la are the ones
// that count.
func (c *syntaxContext) topStart(i int) bool {
	if i < 0 || len(c.open) != 0 {
		return false
	}
	switch c.tokenBefore(i) {
	case -1, ';', '}', MAGIC:
		return true
	}
	return false
}

// `integer a;;` at the top level, or between events.
func ruleExtraSemicolon(c *syntaxContext) string {
	if c.la.code != ';' || (len(c.open) != 0 && !c.inStateBody()) {
		return ""
	}
	return "an extra `;`: only a statement inside a function or event can be empty"
}

// continues reports whether, from st, the tokens given and then la -- and the
// token after it, when that is known -- are all accepted.  Checking one token
// past la is what tells `foo x)` (a missing `(`) from `foo x;` (a missing `;`
// or operator).
func (c *syntaxContext) continues(st []int, codes ...int) bool {
	codes = append(append([]int(nil), codes...), c.la.code)
	if c.next.code >= 0 && c.la.code > 0 {
		codes = append(codes, c.next.code)
	}
	return lrAccepts(st, codes...)
}

// peekTokens scans, without consuming anything, up to max tokens after the
// one the parser failed on, so that a suggested repair can be tried against
// more than one token.  The parser has stopped, but the lexer must not be
// advanced: reading a token can run a directive, expand a macro or record a
// finding, and none of that may happen twice or out of order.  So this is a
// separate scan of the raw bytes, and it stops at anything that is not plain:
// a directive, a macro name, an operator, a `$` keyword, the end of an
// #include'd file, or a lexer in a special mode.  It also stops after a
// number or a string, whose extent it does not work out, and after the end of
// the file.
func (x *yyLex) peekTokens(max int) []seenToken {
	if len(x.pushedTokens) > 0 || x.repuse || x.repcnt != 0 || x.inFormat || x.newlines {
		return nil
	}
	var out []seenToken
	i, line := x.i, x.line
	for len(out) < max {
		t, j, l, more, ok := x.scanToken(i, line)
		if !ok {
			break
		}
		out = append(out, t)
		if !more {
			break
		}
		i, line = j, l
	}
	return out
}

// scanToken scans the plain token at x.data[i:], line being the line i is on.
// It returns the token, the position and line after it, and more false when
// the scan cannot go on past it; ok false when there is no plain token there.
func (x *yyLex) scanToken(i, line int) (_ seenToken, _, _ int, more, ok bool) {
	d := x.data
	for i < len(d) {
		b := d[i]
		switch {
		case b == '\n':
			line++
			i++
			continue
		case b == ' ' || b == '\t' || b == '\r':
			i++
			continue
		case b == '/' && i+1 < len(d) && d[i+1] == '/':
			if (i == 0 || d[i-1] == '\n') && i+2 < len(d) && d[i+2] == '@' && !x.standard() {
				return seenToken{}, 0, 0, false, false // a `//@` line is a token
			}
			for i < len(d) && d[i] != '\n' {
				i++
			}
			continue
		case b == '/' && i+1 < len(d) && d[i+1] == '*':
			j := bytes.Index(d[i+2:], []byte("*/"))
			if j < 0 {
				return seenToken{}, 0, 0, false, false
			}
			line += bytes.Count(d[i:i+2+j], []byte("\n"))
			i += j + 4
			continue
		}
		break
	}
	if i >= len(d) {
		if len(x.stack) > 0 {
			return seenToken{}, 0, 0, false, false // the next token is in the including file
		}
		return seenToken{code: 0, line: line}, i, line, false, true
	}
	b := d[i]
	switch {
	case strings.IndexByte(";(){}[],", b) >= 0:
		if b == '}' && i+1 < len(d) && d[i+1] == '$' {
			return seenToken{}, 0, 0, false, false
		}
		return seenToken{code: int(b), line: line}, i + 1, line, true, true
	case b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_':
		j := i
		for j < len(d) && (d[j] >= 'a' && d[j] <= 'z' || d[j] >= 'A' && d[j] <= 'Z' || d[j] >= '0' && d[j] <= '9' || d[j] == '_') {
			j++
		}
		w := string(d[i:j])
		if _, ok := x.defines[w]; ok {
			return seenToken{}, 0, 0, false, false
		}
		code := IDENTIFIER
		if k, ok := x.identifiers[w]; ok {
			code = k
		}
		return seenToken{code: code, text: w, line: line}, j, line, true, true
	case b >= '0' && b <= '9':
		return seenToken{code: INTEGER_CONSTANT, line: line}, i, line, false, true
	case b == '"':
		return seenToken{code: STRING_CONSTANT, line: line}, i, line, false, true
	}
	return seenToken{}, 0, 0, false, false
}

// where names the line of t: "line 12", or "lib.lsl:12" when t is in a
// different file from the token the parser failed on.  Both forms are ones
// withoutPositions reduces.
func (c *syntaxContext) where(t seenToken) string {
	if t.path == c.la.path {
		return fmt.Sprintf("line %d", t.line)
	}
	return fmt.Sprintf("%s:%d", filepath.Base(t.path), t.line)
}

// misalignedPair finds the first `}` -- first by position -- that does not
// line up with the line its `{` is on, among the pairs whose `{` comes after
// toks[after].  delta is the `}`'s indentation less the `{` line's: negative
// when the `}` sits further left, positive when further right.
//
// That is how a brace left out or doubled shows itself in a file indented
// consistently.  With one left out, the next `}` closes the block that was
// meant to stay open, and every one after it closes a block one level further
// out than its indentation says: the first misaligned `}` sits to the LEFT of
// its `{`, and the `{` is where the missing one belongs.  With one too many,
// it closes the enclosing block early: the first misaligned `}` sits to the
// RIGHT of its `{`, and is the extra one.  A file indented any other way
// defeats it, so the callers offer only a guess, and only when the direction
// matches the fault.
func (c *syntaxContext) misalignedPair(after int) (open, close, delta int, ok bool) {
	for _, p := range c.braces {
		o, cl := c.toks[p[0]], c.toks[p[1]]
		if p[0] <= after || o.path != cl.path || (ok && p[1] >= close) {
			continue
		}
		if !c.leadsLine(p[1]) {
			continue
		}
		if d := c.toks[c.lineStart(p[1])].col - c.toks[c.lineStart(p[0])].col; d != 0 {
			open, close, delta, ok = p[0], p[1], d, true
		}
	}
	return
}

// leadsLine reports whether nothing but other `}` comes before toks[i] on its
// line, so the line's indentation is the `}`'s own.
func (c *syntaxContext) leadsLine(i int) bool {
	for j := c.lineStart(i); j < i; j++ {
		if c.toks[j].code != '}' {
			return false
		}
	}
	return true
}

// misindentedBrace returns the index of the `{`, inside the unclosed one at
// toks[outer], that by the indentation is missing its `}`, or -1.
func (c *syntaxContext) misindentedBrace(outer int) int {
	if o, _, d, ok := c.misalignedPair(outer); ok && d < 0 && c.toks[o].path == c.toks[outer].path {
		return o
	}
	return -1
}

// extraBrace is the hint for an error caused by a `}` too many: the `}` the
// indentation says is extra, or a question when it cannot tell.
func (c *syntaxContext) extraBrace() string {
	if _, cl, d, ok := c.misalignedPair(-1); ok && d > 0 {
		return fmt.Sprintf(" -- going by the indentation, the `}` on %s is one too many", c.where(c.toks[cl]))
	}
	return " (is there one `}` too many above it?)"
}

// lineStart returns the index of the first token on the line of toks[i].
func (c *syntaxContext) lineStart(i int) int {
	t := c.toks[i]
	for i > 0 && c.toks[i-1].line == t.line && c.toks[i-1].path == t.path {
		i--
	}
	return i
}

// `integer bar(` inside a body: a declaration of bar, as the parser reads
// it, and the `(` cannot follow -- but it is the header of a function.
func ruleTypedHeader(c *syntaxContext) string {
	n := len(c.toks)
	if c.la.code != '(' || c.prev.code != IDENTIFIER || n < 3 || !isTypeToken(c.toks[n-3].code) {
		return ""
	}
	if c.braceDepth() == 0 || c.inStateBody() || !c.headerAt(n-1) {
		return ""
	}
	return c.nestedFunction(n - 3)
}

// ruleDisabledKeyword: a word that #pragma enhanced makes a keyword, used as
// one without the pragma -- `switch (x) { ... }`, `const integer N = 3;`,
// `int i;` -- where it is an ordinary name.  The hint is given only when the
// statement would parse with the keyword in force: the names in it that
// enhanced turns into keywords are replaced by those keywords and the
// statement replayed through la and the tokens peekTokens can see after it.  So `const;`, a
// function named `const`, or `const integer N = 3;` (a `$const` takes no type)
// is not blamed on the pragma.  Single words are tried
// first, then all of them together, for `const int N = 3;`.
func ruleDisabledKeyword(c *syntaxContext) string {
	if c.keyword == nil || c.standard {
		return ""
	}
	// The statement begins after a `;`, a brace, a `//@` line, or the
	// preamble or #include'd file before this one.
	n := len(c.toks)
	start := n - 1
	for start > 0 {
		k := c.toks[start-1].code
		if k == ';' || k == '{' || k == '}' || k == MAGIC || c.toks[start-1].path != c.toks[start].path {
			break
		}
		start--
	}
	var cands []int
	for j := start; j < n; j++ {
		t := c.toks[j]
		if t.code != IDENTIFIER || !enhancedWord[t.text] || c.keyword(t.text) {
			continue
		}
		if c.known != nil && c.known(t.text) {
			continue // a variable or function of that name
		}
		cands = append(cands, j)
	}
	if len(cands) == 0 {
		return ""
	}
	st := lrStackAt(c.toks, start)
	if st == nil {
		return ""
	}
	parses := func(sub []int) bool {
		toks := append([]seenToken(nil), c.toks[start:n]...)
		for _, j := range sub {
			toks[j-start].code = identifiers["$"+c.toks[j].text]
		}
		if c.la.code > 0 {
			// The tokens after la are keywords too if they are among the
			// words: `switch (x) { case`.
			for _, t := range c.after {
				if w := t.text; t.code == IDENTIFIER && enhancedWord[w] && !c.keyword(w) && (c.known == nil || !c.known(w)) {
					t.code = identifiers["$"+w]
				}
				toks = append(toks, t)
			}
		}
		return lrAccepts(st, withNewlines(toks)...)
	}
	use := func(sub []int) string {
		var words, fixes []string
		for _, j := range sub {
			t := c.toks[j]
			words = append(words, t.spell())
			if t.text == "int" {
				fixes = append(fixes, "`integer`")
			} else {
				fixes = append(fixes, "`$"+t.text+"`")
			}
		}
		if len(sub) == 1 && c.toks[sub[0]].text == "int" {
			return "`int` is a type only under `#pragma enhanced`; without it, write `integer`"
		}
		are := "is a keyword"
		if len(sub) > 1 {
			are = "are keywords"
		}
		return fmt.Sprintf("%s %s only under `#pragma enhanced`; without it, write %s",
			joinList(words, "and"), are, joinList(fixes, "and"))
	}
	for _, j := range cands {
		if parses([]int{j}) {
			return use([]int{j})
		}
	}
	if len(cands) > 1 && parses(cands) {
		return use(cands)
	}
	return ""
}

// withNewlines returns the codes of toks with the '\n' tokens the lexer would
// have sent among them.  Inside the brackets of `$enum (...)`, `$const (...)`
// and `$struct name {...}` the grammar puts the lexer into newline mode, where
// a line break is a token -- the names of a `$enum` are one per line.  A
// script written without #pragma enhanced was lexed with those words as
// names, so the replay puts the line breaks back: one '\n' before each token
// on a later line than the one before it, from the token after `(` (after the
// first field, for a `$struct`, whose mode starts a token later) through the
// closing bracket.  A line break after a `,` is not sent, as the lexer eats it.
func withNewlines(toks []seenToken) []int {
	active := make([]bool, len(toks))
	mark := func(open, from int) {
		depth := 0
		for k := open; k < len(toks); k++ {
			if k >= from {
				active[k] = true
			}
			switch toks[k].code {
			case '(', '{', '[':
				depth++
			case ')', '}', ']':
				if depth--; depth == 0 {
					return
				}
			}
		}
	}
	for i := range toks {
		switch k := toks[i].code; {
		case (k == ENUM || k == CONST) && i+1 < len(toks) && toks[i+1].code == '(':
			mark(i+1, i+2)
		case k == STRUCT && i+2 < len(toks) && toks[i+1].code == IDENTIFIER && toks[i+2].code == '{':
			mark(i+2, i+4)
		}
	}
	codes := make([]int, 0, len(toks))
	for i, t := range toks {
		if active[i] && i > 0 && t.line > toks[i-1].line && toks[i-1].code != ',' {
			codes = append(codes, '\n')
		}
		codes = append(codes, t.code)
	}
	return codes
}

// enhancedWord holds the bare words #pragma enhanced makes keywords.
var enhancedWord = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range enhancedIdentifiers {
		m[w[1:]] = true
	}
	return m
}()
