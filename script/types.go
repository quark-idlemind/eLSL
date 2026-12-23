package script

// Need to add scoping and variable types

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/quark-idlemind/elsl/script/lslmath"
)

// These are the possible modes to pass to Walk.
const (
	LeafNode   = iota // Passed to walkFn on leaf nodes
	DepthFirst        // Walk current node after children
	SelfFirst         // Walk current node before children
	WalkBoth          // Call parent nodes before and after
)

// These are the possible ways a node can use a variable.
// A nodes value is based on that node and any child nodes.
//
// A variable is referenced if in any branch of the node there was a reference
// prior to an assign, if any.  A variable is assigned only if all branches
// assign the variable prior to any reference.
type VStatus int

const (
	VIgnored    = VStatus(iota) // is not assigned or referenced
	VReferenced                 // any branch is a reference
	VAssigned                   // all branches are an assignment first
	VPartial                    // was assigned in one, but not all branches
)

func (s VStatus) String() string {
	switch s {
	case VIgnored:
		return "VIgnored"
	case VReferenced:
		return "VReferenced"
	case VAssigned:
		return "VAssigned"
	case VPartial:
		return "VPartial"
	default:
		return fmt.Sprintf("V-%d", s)
	}
}

// emitGlobalInit is set while a GLOBAL variable's initializer is being printed
// (see Script.bytes).  SL's grammar for a global initializer admits only
// literals, names, and aggregates of those -- a cast there is a syntax error --
// so FloatConstant.String must not use its byte-saving `((float)-x)` spelling
// at global scope.
//
// It is the one piece of render state still at package scope.  The layout
// (emitLayout) moved onto the compile because it is settled ONCE and then only
// read, so a node can be asked which layout it belongs to; this flag is
// TOGGLED mid-render, per global, and answers a question about WHERE IN THE
// RENDER the printer currently is, which no node can be asked.  Two goroutines
// stringifying different scripts would interleave those writes and the flag
// would leak across, emitting the cast into a global initializer (a syntax
// error SL refuses) or dropping it from a function body (a wasted byte).  So
// Script.Bytes holds formatMu for the whole render; that is the lock that
// covers this variable, and the only thing left that formatMu covers.
var emitGlobalInit bool

// infiniteFloatLiteral is the float literal FloatConstant.String prints for
// +Infinity, in every position.  Any decimal literal whose exponent overflows
// would do; this one overflows a float64 too, so elslc reads its own output
// back as the same infinity.
const infiniteFloatLiteral = "1e3000"

// a walkFn is called when walking the tree.  A walkFn is called exactly once
// for each node except when the walk mode is WalkBoth.  When using the WalkBoth
// mode, the third argument will be one of :
//
//	SelfFirst:  parent node prior to walking children
//	LeafNode: this node is a leaf node
//	DepthFirst:  parent node after walking children
type walkFn func(Node, []Node, int) bool

type Node interface {
	String() string

	// The following methods are automatically generated
	// and are found types_generated.go.
	Walk(int, []Node, walkFn)
	Replace(old, new Node) bool
	Clone() Node
	YY() yySymType
	YYp() *yySymType
	SetYY(*yySymType)
	Parent() Node
	SetParent(Node)
	PrintTree(io.Writer, string, int)
	VariableStatus(UniqueID) VStatus
}

type Skip interface {
	Skip() bool
}

type Elider interface {
	Elide(bool)
	IsElided() bool
	GetName() string
}

type Namer interface {
	GetName() string
}

// WalkCounter is implemented by a node type that counts the walks it has been
// the ROOT of.  Named for what it is rather than as HasWalkCount because the
// single-method capability interfaces here are agent nouns -- Skip, Elider,
// Namer -- and Namer/GetName is the same accessor-behind-a-noun shape.
//
// The accessor is generated, not written: a type opts in by declaring a
// WalkCount int field and gets both the increment in its Walk and this method
// (see generators/generate).  So a caller that reaches the count through this
// interface -- `if wc, ok := n.(WalkCounter); ok` while walking -- keeps working
// when a second type opts in, with no type switch to extend.
//
// One walk is one call to that type's Walk.  Not one node visited: Walk is
// recursive, so a traversal of a subtree is part of the walk that reached it and
// is not counted again.  A walk rooted at the node itself always counts, nested
// inside another walk's callback or not.  Script is the root of the AST, so
// Script.GetWalkCount is the number of WHOLE-PROGRAM traversals -- the number
// Result.WalkCount reports.
//
// For a type below the root the same increment counts every walk that REACHED
// the node: whole-tree walks, walks rooted at the node, and walks rooted at any
// ancestor, less any that pruned (returned false at SelfFirst) or skipped an
// elided node above it.  That is the per-node figure (T28): Function, Event,
// State and Block opt in, so a Block whose count is well above its siblings'
// is a subtree some pass re-walks on its own.  See WalkReport.
//
// The count is history, not structure: Clone starts a fresh node at zero and
// Compare ignores the field.  A subtree a pass cloned into place (an inlined
// body, a stencil instance) therefore counts from the clone, not from the
// original.
type WalkCounter interface {
	GetWalkCount() int
}

type EmptyWalk interface {
	EmptyWalk()
}

type NumericConstant interface {
	Expression
	Float() *FloatConstant
	Int() *IntConstant
	Binop(KeyWord, Expression) Expression
}

type Expression interface {
	Node
	GetType() KeyWord
}

type Statement interface {
	Node
	amStatement()
}

type getSource interface {
	getSource() *Source
	UID() UniqueID
}

type variableStatus interface {
	variableStatus(UniqueID) VStatus
}

// Struct tags:
//
//	decl	Inidicates how many parents above us our scope is
//	order	Order in which we should look at Nodes.  If a Node
//		of level N is assigned or referenced you can ignore
//		levels above N.  Multiple nodes of the same level
//		must be evaluated in parallel.  An order of 0 means
//		the statements should be evaluated serially.

type Alias struct {
	parent Node
	yy     yySymType
	From   string
	To     string
}

func (*Alias) amStatement() {}
func (a *Alias) String() string {
	// Untranslated -- which is what --pp is -- the alias is still live and the
	// name it introduces is still being used, so it has to be spelled out; see
	// prettyPrinting for why this is asked rather than done unconditionally.
	if !ppSourceForm(a) {
		return ""
	}
	l := layoutOf(a)
	return fmt.Sprintf("$alias %s%s=%s%s;"+l.newline, a.From, l.space, l.space, a.To)
}

type AStatement struct {
	parent     Node
	yy         yySymType
	Provenance []Provenance
	Node       Node
}

func (s *AStatement) Skip() bool   { return s.Node == nil }
func (s *AStatement) amStatement() {}
func (s *AStatement) String() string {
	if s.Node == nil {
		return ""
	}
	if _, ok := s.Node.(Statement); ok {
		return s.Node.String()
	}
	return fmt.Sprintf("%v;%s"+layoutOf(s).newline, s.Node, s.ProvComment())
}

func (s *AStatement) variableStatus(uid UniqueID) VStatus {
	if s.Node == nil {
		return VIgnored
	}
	return s.Node.VariableStatus(uid)
}

type Binop struct {
	parent Node
	yy     yySymType
	Op     KeyWord
	Left   Expression
	Right  Expression
}

func (b *Binop) Skip() bool { return b.Left == nil && b.Right == nil }
func (b *Binop) GetType() KeyWord {
	switch {
	case b.Left == nil && b.Right == nil:
		return 0
	case b.Left == nil:
		return b.Right.GetType()
	case b.Right == nil:
		return b.Left.GetType()
	case b.Op == '.':
		return FLOAT
	default:
		return allowedOps[[3]KeyWord{b.Op, b.Left.GetType(), b.Right.GetType()}]
	}
}
func (b *Binop) TreeData() string {
	return fmt.Sprintf(" (%v)", b.Op)
}
func (b *Binop) String() string {
	switch {
	case b.Left == nil && b.Right == nil:
		return ""
	case b.Left == nil:
		return b.Right.String()
	case b.Right == nil:
		return b.Left.String()
	case b.Op == '.':
		// Field access.  The base has to stay an lvalue, so it is never an
		// expression that could need parentheses.
		return fmt.Sprintf("%v%v%v", b.Left, b.Op, b.Right)
	default:
		left := operandString(b.Left, b.Op, false)
		op := b.Op.String()
		right := operandString(b.Right, b.Op, true)
		l := layoutOf(b)
		return left + opSep(l, left, op) + op + opSep(l, op, right) + right
	}
}
func (b *Binop) variableStatus(uid UniqueID) (vs VStatus) {
	if b.Left == nil && b.Right == nil {
		return VIgnored
	}
	if b.Left == nil {
		return b.Right.VariableStatus(uid)
	}
	if b.Right == nil {
		return b.Left.VariableStatus(uid)
	}
	left := b.Left.VariableStatus(uid)
	right := b.Right.VariableStatus(uid)
	if right == VReferenced {
		return VReferenced
	}
	if lv, ok := b.Left.(*LValue); ok && b.Op == '=' && lv.Source != nil && lv.Source.Uid == uid {
		return VAssigned
	}
	if right == VAssigned && left != VReferenced {
		return VAssigned
	}
	return left
}

type Block struct {
	// WalkCount is how many walks have reached this node; see WalkCounter.
	// Per-node, it says WHICH subtrees the pipeline traverses repeatedly
	// (elslc --walks).  Excluded from Clone and Compare, as Script's is.
	WalkCount int

	parent     Node
	yy         yySymType
	Provenance []Provenance
	Statements []Statement
	returns    bool // used when looking for dead code.
	braceless  bool // the parser synthesized this block; the author wrote no braces.
	// Set by blockBody only, for an if/else/while/for/do body that arrived as a
	// bare statement (P1 U8).  It records what e5db0da's wrap discards; it does
	// NOT change the shape, so no pass may branch on it, and a pass that builds
	// a *Block of its own leaves it false because the author wrote none of it.
	// The printer ignores it: emitting a body bracelessly is P2's decision, and
	// it is not always possible -- a pass may have added statements to a body
	// the author wrote without braces.
	sealed bool // written `${ ... }$`: the optimizer leaves it alone; see Sealed.
}

func (*Block) amStatement() {}

// IsSealed reports whether the author wrote this block `${ ... }$`.
func (b *Block) IsSealed() bool { return b != nil && b.sealed }
func getBlock(n Node) *Block {
	// getBlock returns the most deeply nested block in a set of nested
	// blocks.
	switch t := n.(type) {
	case *AStatement:
		return getBlock(t.Node)
	case *Block:
		if len(t.Statements) != 1 {
			return t
		}
		// Under --pp a `${ }$` block is source the printer must write back
		// with its own markers, so it is never unwrapped into or through.
		if b := getBlock(t.Statements[0]); b != nil && !(ppSourceForm(t) && (t.sealed || b.sealed)) {
			return b
		}
		return t
	default:
		return nil
	}
}

// IsBraceless reports whether this *Block was synthesized by the parser for a
// braceless control-flow body (no user-written braces, so no nested scope).
func (b *Block) IsBraceless() bool { return b != nil && b.braceless }

// hasUnscopedLabel reports whether n contains a *Label in the same scope as n
// (i.e. not separated by a user-written braced block).  A jump from the
// enclosing scope can legally target such a label, so passes must not delete
// the enclosing construct or wrap it in braces that would introduce a new scope.
func hasUnscopedLabel(n Node) bool {
	if n == nil {
		return false
	}
	switch t := n.(type) {
	case *Label:
		return true
	case *Block:
		if !t.braceless {
			return false
		}
		for _, s := range t.Statements {
			if hasUnscopedLabel(s) {
				return true
			}
		}
	case *If:
		return hasUnscopedLabel(t.Body) || hasUnscopedLabel(t.Else)
	case *While:
		return hasUnscopedLabel(t.Body)
	case *For:
		return hasUnscopedLabel(t.Body)
	case *Do:
		return hasUnscopedLabel(t.Body)
	}
	return false
}

func (b *Block) String() string {
	// A parser-synthesized braceless body holding an unscoped label (such as
	// `if (n) @L;`) must NOT be wrapped in braces: braces introduce a nested
	// scope in SL and break jumps to @L from the enclosing block.
	if b.braceless && len(b.Statements) == 1 && hasUnscopedLabel(b.Statements[0]) {
		return fmt.Sprintf("%v", b.Statements[0])
	}
	// The brace lines carry this block's own provenance (its enclosing function
	// and the source line of its "{"), captured before getBlock may unwrap to an
	// inner block.  This is correct for inlined bodies too: the cloned block
	// keeps the callee's provenance, whereas its parent would be the host.
	prov := b.ProvComment()
	// outer is the block that actually occupies the parent's body slot; b may
	// be an inner block getBlock unwrapped to.  The closing brace's spacing
	// depends on what this block is the body OF, so it has to ask outer -- an
	// inner block's parent is the wrapper, not the If, and asking it split
	// "} else" across two lines.
	outer := b
	l := layoutOf(b)
	// #pragma show-walks-inline; "" otherwise.  Read from outer, which is the
	// block whose parent says whether this is a function or handler body.
	walks := blockWalkNote(l, outer)
	b = getBlock(b)
	// LSL has no `${`: everywhere but --pp a sealed block is an ordinary one.
	open, close := "{", "}"
	if b.sealed && ppSourceForm(b) {
		open, close = "${", "}$"
	}
	var buf strings.Builder
	fmt.Fprint(&buf, open+walks+prov+l.newline)
	for _, s := range b.Statements {
		fmt.Fprintf(&buf, "%v", l.indented(s))
	}
	i, ok := outer.parent.(*If)
	switch {
	case !ok:
		fmt.Fprint(&buf, close+prov+l.newline)
	case i.Body == Node(outer) && i.Else != nil:
		fmt.Fprint(&buf, close+l.space)
	default:
		fmt.Fprint(&buf, close+prov+l.newline)
	}
	return buf.String()
}
func (b *Block) variableStatus(uid UniqueID) (vs VStatus) {
	partial := false
	for _, s := range b.Statements {
		switch ss := s.VariableStatus(uid); ss {
		case VIgnored:
		case VPartial:
			partial = true
		default:
			return ss
		}
	}
	if partial {
		return VPartial
	}
	return VIgnored
}

type Break struct {
	parent Node
	yy     yySymType
	Label  string
	CaseOf string // keyword of the switch whose case body holds this $break; "" if none.
	// Spelled as the author wrote it ("$switch", "$ifSwitch", "$returnSwitch"),
	// and set by Switch.Expand (markCaseBreaks) on the way past, because after
	// the lowering there is no *Switch left for FixBreaks to see.  Empty for a
	// $break inside a loop nested in the case, which belongs to that loop.
	//
	// It changes no binding -- no switch mode captures a $break -- it only lets
	// FixBreaks name the switch: as the remedy in E4040 when the climb finds no
	// loop, and as W9208 when it does.  Cloned along with the node, which is
	// right: a clone of a case $break is still one.
}

func (*Break) amStatement() {}
func (b *Break) String() string {
	// This should not be called as we should have changed all breaks into jumps already.
	nl := layoutOf(b).newline
	// Except under --pp, where FixBreaks has not run and never will: the source
	// form is the keyword, and `jump NO_LABEL;` is neither what was written nor
	// something that compiles.
	if ppSourceForm(b) {
		return "$break;" + nl
	}
	if b.Label == "" {
		// We probably do not have a lable to assign yet.
		return "jump NO_LABEL;" + nl
	}
	return fmt.Sprintf("jump %s;"+nl, b.Label)
}

type Continue struct {
	parent Node
	yy     yySymType
	Label  string
}

func (*Continue) amStatement() {}
func (c *Continue) String() string {
	// This should not be called as we should have changed all continues into jumps already.
	nl := layoutOf(c).newline
	// See Break.String: under --pp the keyword is the answer.
	if ppSourceForm(c) {
		return "$continue;" + nl
	}
	if c.Label == "" {
		return "jump NO_LABEL;" + nl
	}
	return fmt.Sprintf("jump %s;"+nl, c.Label)
}

type Call struct {
	parent     Node
	yy         yySymType
	Return     KeyWord // filled in once we know
	Name       string
	Parameters []Expression
	Expr       Expression // only used when expanding an inline expression
	Source     *Source
}

func (c *Call) GetType() KeyWord {
	if c.Expr != nil {
		return c.Expr.GetType()
	}
	if c.Return == 0 {
		src := c.yy.Lookup(c.Name)
		if src == nil {
			return 0
		}
		if f, ok := src.Node.(*Function); ok {
			return f.Return
		}
	}
	return c.Return
}
func (c *Call) GetFunction() *Function {
	src := c.yy.Lookup(c.Name)
	if src == nil {
		return nil
	}
	f, _ := src.Node.(*Function)
	return f
}
func (c *Call) TreeData() string { return fmt.Sprintf(" (%s)", c.Name) }
func (c *Call) String() string {
	if c.Expr != nil {
		return c.Expr.String()
	}
	var b strings.Builder
	sp := layoutOf(c).space
	fmt.Fprintf(&b, "%s(", emitNameIn(c, c.Name))
	for i, p := range c.Parameters {
		if i != 0 {
			fmt.Fprint(&b, ","+sp)
		}
		fmt.Fprintf(&b, "%v", p)
	}
	fmt.Fprintf(&b, ")")
	return b.String()
}
func (c *Call) variableStatus(uid UniqueID) VStatus {
	if c.Expr != nil {
		return c.Expr.VariableStatus(uid)
	}
	for _, p := range c.Parameters {
		switch p.VariableStatus(uid) {
		case VReferenced:
			return VReferenced
		case VAssigned:
			return VAssigned
		}
	}
	return VIgnored
}

type Case struct {
	parent     Node
	yy         yySymType
	Exprs      []Expression
	Statements *StatementList
	// isDefault records that this arm was written `$default:` rather than
	// `$case ...:`.  An empty Exprs cannot stand in for it: `$case:` with no
	// expressions parses too (expressionlist admits the empty list), and while
	// CheckSwitchesAndSlices later refuses it (E3040), --pp never gets there --
	// so without this bit a `$case:` would be re-printed as `$default:`, which
	// is a different arm.
	isDefault bool
}

func makeSafe(e Expression) Expression {
	if b, ok := e.(*Binop); ok {
		return &CompoundExpression{
			yy:   b.yy,
			Expr: b,
		}
	}
	return e
}

func (c *Case) ExpandWith(e Expression, code int) Expression {
	// Checked for both forms: with a switch expression the comparison below
	// indexes c.Exprs[0] (CodeReview G2.17).  CheckSwitchesAndSlices refuses
	// an empty `$case:` before Expand runs, so this is a backstop.
	if len(c.Exprs) == 0 {
		c.yy.Errorf(-code, "No expressions!")
		return nil
	}
	if e == nil {
		if len(c.Exprs) == 1 {
			return c.Exprs[0]
		}
		e = makeSafe(c.Exprs[0])
		for _, expr := range c.Exprs[1:] {
			expr = makeSafe(expr)
			e = &Binop{
				yy:    expr.YY(),
				Op:    BOOLEAN_OR,
				Right: expr,
				Left:  e,
			}
		}
		return e
	}
	// The switch expression `e` is shared by Switch.Expand across every case and
	// is used here once per case value.  Each EQ comparison must get its OWN
	// copy: a single Node placed in multiple AST slots has one parent pointer,
	// so a later pass that rewrites one occurrence (e.g. CheckVars propagating a
	// write-once-constant switch value) corrupts the others and Replace panics.
	// Clone at every use; see the same invariant in Range.Expand.
	b := makeSafe(&Binop{
		yy:    c.Exprs[0].YY(),
		Op:    EQ,
		Left:  e.Clone().(Expression),
		Right: makeSafe(c.Exprs[0]),
	})
	for _, expr := range c.Exprs[1:] {
		expr = makeSafe(expr)
		nb := &Binop{
			yy: expr.YY(),
			Op: BOOLEAN_OR,
			Right: makeSafe(&Binop{
				yy:    expr.YY(),
				Op:    EQ,
				Left:  e.Clone().(Expression),
				Right: expr,
			}),
			Left: b,
		}
		b = nb
	}
	return b
}
func (c *Case) AsBlock(mode int32) *Block {
	switch mode {
	case SWITCH, ISWITCH:
		return &Block{
			yy:         c.yy,
			Statements: c.Statements.Statements,
		}
	case RSWITCH:
		return &Block{
			yy:         c.yy,
			Statements: append(c.Statements.Statements, &Return{yy: c.yy}),
		}
	default:
		c.yy.Errorf(E2012, "Unuspported type %v", mode)
		return &Block{
			yy:         c.yy,
			Statements: c.Statements.Statements,
		}
	}
}

// String prints one arm of a $switch, label and body.  Outside --pp it keeps the
// old marker text: a *Case reaching the emitter means Switch.Expand did not run,
// which is a compiler defect, and the marker is what says so.
func (c *Case) String() string {
	if !ppSourceForm(c) {
		return "case statement was found"
	}
	l := layoutOf(c)
	var b strings.Builder
	if c.isDefault {
		fmt.Fprint(&b, "$default:"+l.newline)
	} else {
		fmt.Fprint(&b, "$case ")
		for i, e := range c.Exprs {
			if i != 0 {
				fmt.Fprint(&b, ","+l.space)
			}
			fmt.Fprintf(&b, "%v", e)
		}
		fmt.Fprint(&b, ":"+l.newline)
	}
	if c.Statements != nil {
		fmt.Fprint(&b, l.indented(c.Statements))
	}
	return b.String()
}

type Comment struct {
	parent Node
	yy     yySymType
	Val    string
}

func (c *Comment) String() string {
	// A comment runs to the end of the line, so it needs a real "\n" after it
	// even under a layout that does not emit one between statements.
	if layoutOf(c).newline != "\n" {
		return c.Val + "\n"
	}
	return c.Val
}

type CompoundExpression struct {
	parent Node
	yy     yySymType
	Expr   Expression
}

func (c *CompoundExpression) Skip() bool       { return c.Expr == nil }
func (c *CompoundExpression) GetType() KeyWord { return c.Expr.GetType() }
func (c *CompoundExpression) String() string {
	if c.Expr == nil {
		return ""
	}
	return fmt.Sprintf("(%v)", c.Expr)
}
func (c *CompoundExpression) variableStatus(uid UniqueID) VStatus {
	return c.Expr.VariableStatus(uid)
}

// Sealed stands, during Optimize only, where the author wrote a `${ ... }$`
// block: a block in every way like `{ ... }` -- scope included -- except that
// the optimizer leaves what is inside it alone.  SealBlocks (optimize-sealed.go)
// puts one in place of each such *Block when Optimize starts, and UnsealBlocks
// puts the block back before the output is checked, renamed and printed.
//
// THE BARRIER IS ABSENCE, as $no_fold's is.  The block is held in body, an
// unexported field, and the generated Walk, Replace and the passes built on them
// do not visit unexported fields.  So no pass -- including one written after
// this -- can fold, propagate into, inline, cache, hoist out of, merge, reorder
// or delete anything inside: it cannot see it.  That is the design choice, in
// preference to a flag on Block that every pass would have to test: a flag is
// one forgotten `if` away from being ignored, and a pass that ignores it fails
// silently, where a pass that cannot reach the code cannot fail at all.
//
// What the passes outside DO need is the block's effect on everything else, and
// Pins is that, computed from the body when it is sealed and spelled as the
// ordinary statements every pass already understands:
//
//   - `v = $no_fold(v);` for each variable declared outside the block that
//     the block names, read or written.  The block "may read and write anything
//     it references": the read keeps a store before the block and keeps v
//     declared, and the write tells every pass that v's value afterwards is
//     unknown and that v is not a write-once constant.  (The $no_fold keeps
//     Rewrite from collapsing the self-assignment.)
//   - a call to each user function the block calls, with zero arguments of the
//     parameter types, so the function stays reached, counted and impure in the
//     same way the real call makes it.
//   - `state S;` for each state the block changes to, so S stays reached.
//
// The pins are never emitted and nothing may change them: CheckSealed compares
// each one, and the body, with what was sealed, and a pass that rewrote a pin
// (substituting a constant into it, removing it as a dead store) gets an
// internal error rather than a silently wrong script.  The passes that act on
// call sites and stores skip them (isPin).  Sealed also reports a
// side effect unconditionally (hasSideEffect), so it is never removed as dead
// code while it can run, and nothing is moved across it.
type Sealed struct {
	parent Node
	yy     yySymType
	Pins   []Statement
	body   *Block // the `${ }$` block, out of every walk's reach
	whole  bool   // body is a function's entire body: `f() ${ ... }$`
	id     int    // index into Script.sealed; a clone keeps it, see CheckSealed
}

func (*Sealed) amStatement() {}

// String prints the block, not the pins: if a Sealed is ever printed it must
// still print the code the author wrote.  UnsealBlocks means none is.
func (n *Sealed) String() string {
	if n.body == nil {
		return ""
	}
	return n.body.String()
}

// variableStatus is what Block.variableStatus asks each statement: the block
// reads (and may write) every variable it is pinned to, so for those it is a
// read before any write.
func (n *Sealed) variableStatus(uid UniqueID) VStatus {
	for _, p := range n.Pins {
		if as, ok := p.(*AStatement); ok {
			if b, ok := as.Node.(*Binop); ok {
				if lv, ok := b.Left.(*LValue); ok && lv.Source != nil && lv.Source.Uid == uid {
					return VReferenced
				}
			}
		}
	}
	return VIgnored
}

// NoFold wraps an expression the optimizer must not fold, propagate, or treat as
// constant.  It exists for tests: a test that needs a value the optimizer cannot
// see through had no way to say so, and the idiom in use --
// `llGetUnixTime() * 0 + N` -- does not work, because `* 0` legally collapses for
// a side-effect-free operand.
//
// It is PURE-TRANSPARENT but CONSTANT-OPAQUE, and those are separate properties:
//
//   - Side-effect status passes through untouched, because hasSideEffect walks the
//     tree generically and the generated Walk descends into Expr.  Treating a
//     NoFold as side-effecting would suppress unrelated optimizations and make
//     every test using it measure the wrong thing.
//   - Constant-ness does not pass through, and this needs no code anywhere: every
//     constant evaluator in the package -- isConstant, isTrue, isFalse,
//     constEval, globalEval, keyOrStringConst -- is a type switch whose default
//     refuses an unrecognized node.  So the barrier is the ABSENCE of a case, in
//     six places.
//
// That last point would be the fragile part -- adding `case *NoFold:` to any of
// those switches destroys the feature -- except that all six are pinned by
// nofold_test.go, and each has been verified by mutation: adding the case to
// isConstant, isTrue, isFalse, constEval, globalEval or keyOrStringConst fails the
// suite.  Treat those tests as the specification of the barrier.
//
// CheckNoFold (optimize-nofold.go) is the other half and answers a DIFFERENT
// question: it detects a barrier that was BYPASSED -- unwrapped, or dropped by a
// pass that rebuilt its parent from the child -- which the six unit tests cannot
// see, because every fold site still behaves correctly in isolation.
//
// It compares CHILD IDENTITY, not counts, and that distinction is not academic: a
// count-based version made valid programs fail to compile, because dead-code
// elimination legitimately deletes a $no_fold along with the statement holding it
// (`list l = $no_fold([1]);` with l unused).  A bypass leaves the guarded
// expression in the tree with no wrapper above it; a deletion takes the child too.
//
// Only the BOUNDARY is sealed: the interior of a composite may still be
// simplified, so `$no_fold(2 + 3)` emits `5`.  The idiom is to wrap the LEAVES --
// `$no_fold(2) + $no_fold(3)` -- which leaves the whole expression standing,
// because a Binop with a non-constant operand cannot fold.  That is clearer and
// strictly more precise than wrapping a composite, so the limit costs nothing.
//
// The wrapper is erased at emission.  Standard LSL performs no constant folding
// at all, so elslc is the only folder in the pipeline and stopping elslc is the
// whole barrier -- what the test gets in-world is simply an unfolded program.
// One consequence to know: the opacity is NOT preserved across a recompile of
// elslc's own output, since the wrapper is gone by then.  That does not affect SL
// or the dual run, only a harness leg that re-parses emitted text.
type NoFold struct {
	parent Node
	yy     yySymType
	Expr   Expression
}

func (n *NoFold) Skip() bool       { return n.Expr == nil }
func (n *NoFold) GetType() KeyWord { return n.Expr.GetType() }

// String erases the wrapper, parenthesising only when dropping it would change
// how the text reparses: `$no_fold(a + b) * 2` must not become `a + b * 2`.
// wrapExpr is the existing discipline for that question and is used here as the
// oracle -- if it would wrap, parenthesise -- rather than duplicating its rules.
func (n *NoFold) String() string {
	if n.Expr == nil {
		return ""
	}
	if wrapExpr(n.Expr) != n.Expr {
		return fmt.Sprintf("(%v)", n.Expr)
	}
	return fmt.Sprintf("%v", n.Expr)
}

func (n *NoFold) variableStatus(uid UniqueID) VStatus {
	return n.Expr.VariableStatus(uid)
}

type Const struct {
	parent Node
	yy     yySymType
	Name   string
	Value  Expression
	// internal marks a $const the compiler declared for itself, from a
	// "$"-named pseudo-file, rather than one the script wrote.
	internal bool
	// defaulted records that the author wrote `?=` and not `=`.  It is the one
	// bit of a $const's SPELLING that changes its MEANING: `?=` declares the
	// name only if it is free, so re-printing it as `=` turns a silent no-op
	// into a redeclaration error.  Block-vs-single grouping, by contrast, is
	// layout, and is deliberately not recorded.
	defaulted bool
}

func (c *Const) Internal() bool   { return c.internal }
func (*Const) amStatement()       {}
func (c *Const) GetType() KeyWord { return c.Value.GetType() }
func (c *Const) TreeData() string { return fmt.Sprintf(" (%s = %v)", c.Name, c.Value) }
func (c *Const) String() string {
	if ppSourceForm(c) {
		// --pp returns before Translate, so ExpandConst has not run: every use
		// still spells the NAME (an *LValue whose Source is this node) and the
		// declaration still holds the expression the author wrote.  Print the
		// declaration and the two halves fit back together; print nothing and
		// the uses are left referring to a name no longer declared.
		//
		// An internal $const -- the built-in imports declare a wall of them --
		// is NOT the author's text and still prints as nothing; ppSourceForm is
		// where that is decided, and it asks the same question c.internal
		// records.
		l := layoutOf(c)
		eq := "="
		if c.defaulted {
			eq = "?="
		}
		// c.Name, not emitName(c.Name): see emitNameIn.  A dotted name here is
		// a $stencil member being printed inside its own $stencil, where the
		// dot is the source spelling.
		return fmt.Sprintf("$const %s%s%s%s%v;"+l.newline, c.Name, l.space, eq, l.space, c.Value)
	}
	if !c.yy.lex.verbose {
		return ""
	}
	return fmt.Sprintf("/* const %s = %v */"+layoutOf(c).newline, c.Name, c.Value)
}

type Consts struct {
	parent Node
	yy     yySymType
	Consts []*Const
}

func (*Consts) amStatement() {}

// String prints each member as its own `$const NAME = VALUE;`.  The `$const (
// ... )` grouping is layout, not meaning, and is deliberately not reconstructed.
//
// This node is STILL unreachable -- no grammar action builds one, `$const (...)`
// yields a *GlobalList of *Const -- so nothing but a hand-built tree exercises
// this.  It is written because Consts is the node the group WOULD be if anything
// built it, and a printer that exists is one fewer silent drop if it ever does.
func (c *Consts) String() string {
	if !ppSourceForm(c) {
		return ""
	}
	var b strings.Builder
	for _, k := range c.Consts {
		if k != nil {
			fmt.Fprintf(&b, "%v", k)
		}
	}
	return b.String()
}

type Do struct {
	parent        Node
	yy            yySymType
	Provenance    []Provenance
	Expr          Expression
	Body          Node
	Label         string
	ContinueLabel string
}

func (*Do) amStatement() {}
func (d *Do) String() string {
	var b strings.Builder
	l := layoutOf(d)
	prov := d.ProvComment()
	fmt.Fprintf(&b, "do %vwhile(%v);%s"+l.newline,
		bracedBody(l, d.Body, prov, prov+l.newline), d.Expr, prov)
	if d.Label != "" {
		fmt.Fprintf(&b, "@%s;%s"+l.newline, d.Label, d.ProvComment())
	}
	return b.String()
}

// A do-while body always runs, so unlike For and While it can report its body's
// status verbatim: "assigned before any read" really does hold by the time the
// loop is over.  The OTHER half of C92 -- a read the body's own first assignment
// masks, fed again by the back edge -- is not a question this summary can
// answer for any construct, and is settled by referencesVar in optimize-vars.go
// instead.
func (d *Do) variableStatus(uid UniqueID) VStatus {
	if s := d.Body.VariableStatus(uid); s != VIgnored {
		return s
	}
	return d.Expr.VariableStatus(uid)
}

type EmptyStatement struct {
	parent Node
	yy     yySymType
}

func (*EmptyStatement) amStatement()     {}
func (e *EmptyStatement) String() string { return ";" + layoutOf(e).newline }

type Enum struct {
	parent Node
	yy     yySymType
	Enums  []*Const
}

func (e *Enum) amStatement() {}

// isZeroLiteral reports whether e is the integer literal 0 -- the value the
// parser synthesizes for the first member of a valueless $enum.  It is asked of
// a node, not of a folded value, on purpose: an author who WROTE `A = 0` gets
// the valueless form back, which means the same thing, while `A = OFFSET` keeps
// its expression.
func isZeroLiteral(e Expression) bool {
	i, ok := e.(*IntConstant)
	return ok && i.Val == 0
}

// String prints an $enum.  It has a source form for the same reason $const does,
// and it is NOT an extra: an $enum's members are *Const nodes, so before $const
// became printable every $enum in the corpus was refused by CheckPrettyPrintable
// as a run of `$const NAME` errors.  Making $const printable without this would
// have turned that refusal into a silent drop -- the whole declaration gone at
// exit 0, which is the failure E4065 exists to prevent.
//
// The grammar has two forms and this prints ONE of them, chosen by whether the
// first member's value is the implicit 0:
//
//	$enum (        $enum (
//	    A              A = 0x10
//	    B              B
//	)              )
//
// The second form is what the parser builds for `$enum (A = expr <nl> B ...)`:
// only the FIRST member may carry a value, the rest are derived, and that is
// exactly what is re-emitted.  A bare `$enum (A <nl> B)` reaches here with
// synthesized 0,1,2... literals and prints as the first form, which re-parses to
// the same values.  A single-member enum always has value 0 (the grammar's
// second form needs at least two names), so the two cases cannot collide.
func (e *Enum) String() string {
	if ppSourceForm(e) {
		l := layoutOf(e)
		var b strings.Builder
		fmt.Fprint(&b, "$enum ("+l.newline)
		for i, c := range e.Enums {
			fmt.Fprintf(&b, "%s%s", l.indent, c.Name)
			if i == 0 && !isZeroLiteral(c.Value) {
				fmt.Fprintf(&b, "%s=%s%v", l.space, l.space, c.Value)
			}
			fmt.Fprint(&b, l.newline)
		}
		fmt.Fprint(&b, ")"+l.newline)
		return b.String()
	}
	if !e.yy.lex.verbose {
		return ""
	}
	var b strings.Builder
	nl := layoutOf(e).newline
	fmt.Fprint(&b, "/* $enum ("+nl)
	for _, c := range e.Enums {
		fmt.Fprintf(&b, "    %s = %v"+nl, c.Name, c.Value)
	}
	fmt.Fprint(&b, ") */"+nl)
	return b.String()
}

type Event struct {
	// WalkCount is how many walks have reached this node; see WalkCounter.
	// Per-node, it says WHICH subtrees the pipeline traverses repeatedly
	// (elslc --walks).  Excluded from Clone and Compare, as Script's is.
	WalkCount int

	parent     Node
	yy         yySymType
	Provenance []Provenance
	Name       string
	Parameters []*Variable
	Body       *Block
	ElideEmpty bool
}

// ElidesToNothing reports whether String will print nothing for e -- the `%'
// marker asked for the handler to disappear once its body was empty, and it is.
//
// Split out of String so that CheckEmptyStates can ask the same question of the
// tree it is about to hand to the printer.  The two must not drift: a state
// every one of whose handlers elides prints as `default {\n}', which is not a
// form LSL has (SL answers "Syntax error"), and the whole point of that check is
// to predict this predicate exactly.
func (e *Event) ElidesToNothing() bool {
	return e.ElideEmpty && (e.Body == nil || len(e.Body.Statements) == 0)
}

func (e *Event) String() string {
	var b strings.Builder
	if e.ElidesToNothing() {
		return ""
	}

	sp := layoutOf(e).space
	// The `%` prefix asks for the handler to disappear once its body is empty.
	// It is a property of the DECLARATION, not of the body, so a handler that
	// still has statements prints without it in ordinary output -- there is
	// nothing left to elide by then -- but --pp has done no eliding at all and
	// must hand the marker back or the request is lost.
	if e.ElideEmpty && ppSourceForm(e) {
		fmt.Fprint(&b, "%")
	}
	fmt.Fprintf(&b, "%s(", e.Name)
	for i, p := range e.Parameters {
		if i != 0 {
			fmt.Fprint(&b, ","+sp)
		}
		fmt.Fprintf(&b, "%v", p)
	}
	fmt.Fprintf(&b, ")")
	fmt.Fprintf(&b, sp+"%v", e.Body)
	return b.String()
}

type EventDecl struct {
	parent     Node
	yy         yySymType
	Name       string
	Parameters []*Variable
	Source     *Source
}

func (*EventDecl) EmptyWalk()       {}
func (*EventDecl) String() string   { return "" }
func (*EventDecl) GetType() KeyWord { return 0 }

type Events struct {
	parent Node
	yy     yySymType
	Events []*Event
}

func (e *Events) String() string {
	return fmt.Sprintf("%v", e.Events)
}

type ExprList struct {
	parent Node
	yy     yySymType
	Exprs  []Expression
}

func (*ExprList) GetType() KeyWord { return 0 }
func (e *ExprList) String() string {
	var b strings.Builder
	sp := layoutOf(e).space
	for i, e := range e.Exprs {
		if i != 0 {
			fmt.Fprint(&b, ","+sp)
		}
		fmt.Fprint(&b, e)
	}
	return b.String()
}
func (e *ExprList) variableStatus(uid UniqueID) VStatus {
	for _, e := range e.Exprs {
		if s := e.VariableStatus(uid); s != VIgnored {
			return s
		}
	}
	return VIgnored
}

type FloatConstant struct {
	parent Node
	yy     yySymType
	Val    float64
	Text   string // source spelling (`.5`, `1e3`), pretty-print only; see sourceText
}

func (f *FloatConstant) Float() *FloatConstant { return f }
func (f *FloatConstant) Int() *IntConstant {
	return &IntConstant{parent: f.parent, yy: f.YY(), Val: int32(f.Val)}
}
func (*FloatConstant) GetType() KeyWord { return FLOAT }
func (f *FloatConstant) Binop(op KeyWord, e Expression) Expression {
	if !isConstant(e) {
		return nil
	}
	// SL evaluates float arithmetic at DOUBLE precision (D46, bit-proven:
	// intermediates are not rounded per-op; narrowing happens only at
	// float32 stores).  Fold in float64 -- but only MATERIALIZE the result
	// when it is float32-exact: a source literal is narrowed to float32 by
	// SL's compiler, so a non-exact double intermediate has no literal
	// representation and must stay in source form.  foldFloatBoundary picks
	// those up wherever the expression reaches a narrowing boundary.
	//
	// tof returns nil (an untyped nil Expression, not a nil *FloatConstant
	// wrapped in an interface) for a non-representable result: the caller
	// (doBinop) falls back to the unfolded Binop form rather than emit an
	// unparseable or wrong constant (Report2 E1; D46).
	tof := func(x float64) Expression {
		if nonFiniteAsFloat32(x) || !f32Exact(x) {
			return nil
		}
		return &FloatConstant{yy: f.yy, Val: x}
	}
	if f2, ok := e.(NumericConstant); ok {
		boolInt := func(b bool) *IntConstant {
			if b {
				return &IntConstant{yy: f.yy, Val: 1}
			}
			return &IntConstant{yy: f.yy, Val: 0}
		}
		// Comparisons run on the doubles (both operands here are
		// float32-exact by the FloatConstant invariant, for which a double
		// compare and a float32 compare agree; wide intermediates are
		// compared by mathBinop's wide-comparison fold).  `>=` and `<=` are
		// SL's, which are TRUE with a NaN operand (lslmath.FloatGE, A-F4).
		a, b := f.Val, f2.Float().Val
		switch op {
		case EQ:
			return boolInt(a == b)
		case NEQ:
			return boolInt(a != b)
		case '>':
			return boolInt(a > b)
		case '<':
			return boolInt(a < b)
		case GEQ:
			return boolInt(lslmath.FloatGE(a, b))
		case LEQ:
			return boolInt(lslmath.FloatLE(a, b))
		case '+':
			return tof(a + b)
		case '-':
			return tof(a - b)
		case '*':
			return tof(a * b)
		case '/':
			if b == 0 {
				// Float /0 is a runtime Math Error in SL; keep the
				// source form so the error still happens (Round 133).
				return nil
			}
			return tof(a / b)
		default:
			return nil
		}
	}
	// The only scalar-on-the-left aggregate operation LSL has is
	// float * vector (and integer * vector, which IntConstant.Binop forwards
	// here).  float + vector, float + rotation and float * rotation are not
	// operations at all; folding them per component turned a type error into
	// a value wherever a fold ran before BasicChecks -- a stencil default or
	// argument (CodeReview G2.16).  Decline them, and let the type check say so.
	if op != '*' {
		return nil
	}
	// float * vector folds per component.  A component lands in a float32
	// slot of the result vector, so each component is computed at double
	// precision and ALWAYS narrowed -- exactly SL's store semantics (unlike
	// scalar folds, which must bail when not float32-exact).
	comp := func(c Expression) Expression {
		cv := c.(NumericConstant).Float().Val
		r := f32Store(f.Val * cv)
		if nonFiniteAsFloat32(r) {
			return nil
		}
		return &FloatConstant{yy: f.yy, Val: r}
	}
	switch t := e.(type) {
	case *Vector:
		x, y, z := comp(t.X), comp(t.Y), comp(t.Z)
		if x == nil || y == nil || z == nil {
			return nil
		}
		return &Vector{yy: t.YY(), X: x, Y: y, Z: z}
	}
	return nil
}
func (f *FloatConstant) TreeData() string { return fmt.Sprintf(" (%s)", f.String()) }
func (f *FloatConstant) String() string {
	// Ahead of the non-finite arms below, and deliberately: `$Inf` and `$NaN`
	// are the source spellings SL has no literal for, and printing back what
	// was written is more faithful than the `(float)"nan"` cast the emitter
	// needs when there is no spelling to return to.  Both re-lex to the same
	// value; the position-dependence the arms below manage is about a MINUS
	// that only exists once the spelling is gone.
	if s, ok := sourceText(f.Text); ok {
		return s
	}
	// An infinity is a decimal literal too large for a float, which SL's
	// compiler saturates to +/-Infinity: `float f = 1e3000;` stores +Infinity
	// and `-1e3000` stores -Infinity, measured in world both as a global
	// initializer and in a function body (test-global-init-infinity, T26).
	// The exponent is out of range for a float64 as well, so a re-parse of
	// this text reads back the same infinity rather than a merely-huge finite
	// double, which matters for the wide-float model (D46).
	//
	// The literal EVERYWHERE, not just at global scope where a cast is a
	// syntax error (see emitGlobalInit).  T26 printed `(float)"inf"` in a body
	// on the grounds that a cast is legal there, which it is -- but it is a
	// string load and a conversion where the literal is a constant the Mono
	// compiler folds, six source bytes longer, and by the CIL cost model four
	// runtime bytes dearer per occurrence (C46).
	//
	// NaN has no literal spelling at all, in any position, so the cast SL's
	// runtime evaluates is all there is (Report3,
	// sl_bench/verify-inf-nan.lsl); CheckGlobalInitLiterals refuses a NaN
	// global rather than let this print one where a cast cannot go.
	switch nonFiniteLSLString(f.Val) {
	case "Infinity":
		return infiniteFloatLiteral
	case "-Infinity":
		// Position-dependent for the same two reasons the negative-finite arm
		// below is.  A bare `-1e3000` in a body is a leading minus sign, and
		// `Prefix.String` prints its operator flush against its operand, so
		// `-(-Infinity)` -- reachable from plain LSL as `float n = -1.0e40;
		// ... -n` -- came out as `--1e3000` and re-lexed as a decrement token.
		// SL refused the upload and elslc's own re-parse refused the output
		// (C71).  A body form that opens with `(` cannot paste onto anything,
		// and it is a Mono byte cheaper besides (measured: CodeSize 29 vs 30,
		// exactly as for the finite case).  A cast is a syntax error in a
		// global initializer, so that position keeps the bare literal -- where
		// no unary minus can meet it, because the grammar folds `-` onto a
		// float constant before it is ever printed.
		if emitGlobalInit {
			return "-" + infiniteFloatLiteral
		}
		return "((float)-" + infiniteFloatLiteral + ")"
	case "NaN":
		// The sign bit of a NaN survives into llList2CSV's glibc formatting
		// ("-nan"), so it has to survive the round-trip through the literal
		// too -- (string) alone cannot see it, both spellings print "NaN".
		if math.Signbit(f.Val) {
			return `(float)"-nan"`
		}
		return `(float)"nan"`
	}
	if math.Signbit(f.Val) {
		// Signbit, not `f.Val < 0`, so a NEGATIVE ZERO takes this arm too.  It
		// is a negative float in every way that matters here: it needs the
		// minus printed, and it pays the same Mono byte for the bare spelling
		// that every other negative does.  `f.Val < 0` is false for -0.0, so
		// it used to fall through to formatFloat, which prints "-0.0"
		// correctly but one byte dearer than it needs to.  The NaN arm above
		// already tests Signbit, for the same reason: a sign bit that survives
		// into the output is a sign bit the spelling has to carry.
		//
		// `((float)-0.0)` really does preserve the sign -- verified in world
		// rather than assumed, since the sign being observable is the whole
		// reason it matters: `float f2 = ((float)-0.0);` gives "-0.000000"
		// through llList2CSV and through (string), and
		// `<((float)-0.0), 1.0, 2.0>` prints "<-0.00000, 1.00000, 2.00000>".
		//
		// `((float)-x)` is one Mono byte cheaper than `-x`, but a cast is not
		// legal in a global initializer -- SL answers `float A = ((float)-2.5);`
		// with "Syntax error".  Fall back to the plain literal there.
		if emitGlobalInit {
			return "-" + formatFloat(-f.Val)
		}
		return fmt.Sprintf("((float)-%s)", formatFloat(-f.Val))
	}
	return formatFloat(f.Val)
}

// formatFloat formats a non-negative float64 as an LSL float literal.
func formatFloat(v float64) string {
	var s string
	if v < 1 || v > 99999999999 {
		s = fmt.Sprintf("%v", float32(v))
		if i := strings.IndexAny(s, "eE"); i > 0 {
			if strings.Contains(s, ".") {
				return s
			}
			return s[:i] + ".0" + s[i:]
		}
	} else {
		s = fmt.Sprintf("%.8f", float32(v))
	}
	if !strings.Contains(s, ".") {
		return s + ".0"
	}
	for strings.HasSuffix(s, "0") {
		if s[len(s)-2] == '.' {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}

type For struct {
	parent        Node
	yy            yySymType
	Provenance    []Provenance
	Expr1         Expression
	Expr2         Expression
	Expr3         Expression
	Body          Node
	Label         string
	ContinueLabel string
}

func (*For) amStatement() {}
func (f *For) String() string {
	var b strings.Builder
	// The braced body already ends in a newline, so the statement is terminated.
	l := layoutOf(f)
	prov := f.ProvComment()
	// The eLSL forms `for ()` and `for (expr)` leave Expr1 and Expr3 nil; the
	// three-clause form always fills both, so a nil says which was written.
	// Only Translate fills them in, and --pp does not run it, so a nil
	// Expression renders through %v as the literal text "<nil>".
	//
	// The single-clause form is what goes back out, not `for (; expr; )`.  Both
	// parse, but only the one-clause spelling re-builds the same TREE: an empty
	// clause is an empty *ExprList, not a nil, and ExpandForSimple tests for the nil
	// -- so `for ()` came back as `for (; 1; )` where the source compiled to
	// `while (1)`.  Same program, different output, and the round-trip check
	// caught it.
	if ppSourceForm(f) && f.Expr1 == nil && f.Expr3 == nil {
		fmt.Fprintf(&b, "for%s(%v)%s%v", l.space, f.Expr2, l.space,
			bracedBody(l, f.Body, prov, prov+l.newline))
	} else {
		fmt.Fprintf(&b, "for%s(%v;%s%v;%s%v)%s%v", l.space, f.Expr1, l.space, f.Expr2, l.space, f.Expr3, l.space,
			bracedBody(l, f.Body, prov, prov+l.newline))
	}
	if f.Label != "" {
		fmt.Fprintf(&b, "@%s;%s"+l.newline, f.Label, f.ProvComment())
	}
	return b.String()
}

// A for or while body is CONDITIONAL: it may run zero times, so it cannot
// report VAssigned or VPartial the way a straight-line block can.  Returning the
// body's status verbatim -- what this used to do -- miscompiled this shape under
// #pragma elide-assignments (C92):
//
//	id = llGetOwner();
//	for (i = 0; i < llGetListLength(l); ++i) { id = llList2Key(l, i); }
//	say(id);
//
// The loop answered VAssigned, so ElideUnusedAssignments read it as "the
// following statements overwrite id before anyone reads it" and deleted the
// first assignment.  With an empty list the loop never runs and say() then saw
// NULL_KEY instead of the owner.
//
// Expr1 runs once before the loop and Expr2 runs before the first pass through
// the body, so their statuses are exact and are still returned verbatim -- an
// induction variable set in Expr1 still reports VAssigned.  Anything only the
// body or the increment touches degrades to VReferenced, which is the answer
// If-without-else has always given for the same "may not run" reason.
func (f *For) variableStatus(uid UniqueID) VStatus {
	if s := f.Expr1.VariableStatus(uid); s != VIgnored {
		return s
	}
	if s := f.Expr2.VariableStatus(uid); s != VIgnored {
		return s
	}
	if f.Body.VariableStatus(uid) != VIgnored || f.Expr3.VariableStatus(uid) != VIgnored {
		return VReferenced
	}
	return VIgnored
}

type Function struct {
	// WalkCount is how many walks have reached this node; see WalkCounter.
	// Per-node, it says WHICH subtrees the pipeline traverses repeatedly
	// (elslc --walks).  Excluded from Clone and Compare, as Script's is.
	WalkCount int

	parent     Node
	yy         yySymType
	Provenance []Provenance
	Name       string
	Return     KeyWord
	Parameters []*Variable
	Body       *Block
	Source     *Source
	Inits      *StatementList
	Inlined    bool
	NoInline   bool
	Elided     bool
}

func (f *Function) Elide(v bool)     { f.Elided = v }
func (f *Function) IsElided() bool   { return f.Elided }
func (f *Function) GetName() string  { return f.Name }
func (*Function) amStatement()       {}
func (f *Function) Skip() bool       { return f.Body == nil }
func (f *Function) GetType() KeyWord { return f.Return }
func (f *Function) TreeData() string { return fmt.Sprintf(" (%s)", f.Name) }
func (f *Function) String() string {
	pp := ppSourceForm(f)
	if f.Inlined && !pp { // || f.Body == nil {
		return ""
	}
	var b strings.Builder
	if f.Body == nil {
		fmt.Fprintf(&b, "// ")
	}
	if pp {
		// --pp inlines nothing, so the keyword has to survive.  Without
		// `$inline` the function prints as an ordinary one AND its call sites
		// are already emitted as calls, so the output silently means something
		// else; without `$no_inline` the output is a function the optimizer is
		// newly free to inline, which is the same loss in the other direction.
		switch {
		case f.Inlined:
			fmt.Fprint(&b, "$inline ")
		case f.NoInline:
			fmt.Fprint(&b, "$no_inline ")
		}
	}
	if f.Return != 0 {
		fmt.Fprintf(&b, "%v ", f.Return)
	}
	fmt.Fprintf(&b, "%s(", emitNameIn(f, f.Name))
	for i, p := range f.Parameters {
		if i != 0 {
			fmt.Fprintf(&b, ", ")
		}
		fmt.Fprintf(&b, "%v", p)
	}
	l := layoutOf(f)
	if f.Body != nil {
		fmt.Fprintf(&b, ")%s%v"+l.newline, l.space, f.Body)
	} else {
		fmt.Fprint(&b, ");"+f.ProvComment()+l.newline)
	}
	return b.String()
}
func (f *Function) Same(f2 *Function) bool {
	switch {
	case f.Body != nil && f2.Body != nil:
	case f.Inlined:
	case f.Name != f2.Name:
	case f.Return != f2.Return:
	case len(f.Parameters) != len(f2.Parameters):
	default:
		for i, p := range f.Parameters {
			p2 := f2.Parameters[i]
			if p.Type != p2.Type {
				return false
			}
		}
		return true
	}
	return false
}

type GlobalList struct {
	parent  Node
	yy      yySymType
	Globals []Node
}

func (g *GlobalList) Skip() bool { return g == nil }
func (g *GlobalList) String() string {
	var b strings.Builder
	for _, g := range g.Globals {
		if g != nil {
			fmt.Fprintf(&b, "%v", g)
		}
	}
	return b.String()
}

const (
	IdempotentNever  = iota // This function is never idempotent
	IdempotentAlways        // This function is always idempotent
	IdempotentRezzed        // This function is idempotent while rezzed
)

type IdempotentDecl struct {
	parent   Node
	yy       yySymType
	FuncName string
	State    int
}

func (*IdempotentDecl) amStatement() {}
func (d *IdempotentDecl) String() string {
	if !ppSourceForm(d) {
		return ""
	}
	state := "never"
	switch d.State {
	case IdempotentAlways:
		state = "always"
	case IdempotentRezzed:
		state = "rezzed"
	}
	l := layoutOf(d)
	return fmt.Sprintf("$idempotent(%s,%s%s);"+l.newline, d.FuncName, l.space, state)
}

// annotationString spells one of the `$keyword(name);` function annotations for
// --pp.  They carry no code, but each one changes what the optimizer is allowed
// to do to the named function -- drop a $noSideEffect and calls that were
// elidable stop being elidable -- so dropping one silently is a change of
// meaning even though nothing about the output looks different.
func annotationString(n Node, keyword, name string) string {
	if !ppSourceForm(n) {
		return ""
	}
	return fmt.Sprintf("%s(%s);"+layoutOf(n).newline, keyword, name)
}

type Init struct {
	parent Node
	yy     yySymType
	Name   string
	Block  *Block
}

func (*Init) amStatement() {}

// String prints `$init NAME { ... }`.  A $init is the one entry in
// CheckPrettyPrintable's list that is user CODE rather than a declaration:
// CollectInits splices the block into state_entry, and that runs in Translate,
// which --pp does not, so an unprinted $init loses a whole block of statements.
func (i *Init) String() string {
	if !ppSourceForm(i) {
		return ""
	}
	l := layoutOf(i)
	if i.Name == "" {
		return fmt.Sprintf("$init%s%v"+l.newline, l.space, i.Block)
	}
	return fmt.Sprintf("$init %s%s%v"+l.newline, i.Name, l.space, i.Block)
}

// IReturn is $return which is only valid in inlines functions that have no
// return value.  These are used to cause the inlined function to return from
// the callint state/function.
type IReturn struct {
	parent Node
	yy     yySymType
}

func (*IReturn) amStatement() {}
func (r *IReturn) String() string {
	// `$return` is not `return`.  Inside an $inline it returns from the CALLER,
	// and inlineForced() is what turns it into control flow that says so -- a
	// Translate-time pass --pp does not run.  Printing it as `return;` would
	// leave an $inline function returning from itself.
	if ppSourceForm(r) {
		return "$return;" + layoutOf(r).newline
	}
	return "return;" + layoutOf(r).newline
}

type If struct {
	parent      Node
	yy          yySymType
	Provenance  []Provenance
	Expr        Expression
	Body        Node
	LeftToRight bool // If true, operate left to right with short circuit
	Else        Node
}

func isIf(n Node) bool {
	_, ok := n.(*If)
	return ok
}

func (*If) amStatement() {}

// bracedBody prints the body of a compound statement -- an if arm, or a while,
// for or do body -- inside braces, always.  A braceless body does not reparse
// to the tree that printed it: an else-less if at the end of one captures a
// following "else" (the classic dangling-else), and a body that a later pass
// splices a second statement into silently leaves that statement outside the
// construct.  Braces compile to nothing, so the fidelity costs no bytecode.
//
// A *Block prints its own braces, and knows to close them with a space when an
// else follows, so it is emitted unchanged; every other body is wrapped here.
// prov is the enclosing statement's provenance comment, and tail is emitted
// after the closing brace.  l is the layout of the ENCLOSING statement, not of
// body: a *Block asks for its own, and a wrapped single statement has to be
// laid out to match the construct that is wrapping it.
func bracedBody(l emitLayout, body Node, prov, tail string) string {
	if _, ok := body.(*Block); ok {
		return fmt.Sprintf("%v", body)
	}
	if body == nil {
		return "{" + prov + l.newline + "}" + tail
	}
	return "{" + prov + l.newline + l.indented(body) + "}" + tail
}

func (i *If) String() string {
	var b strings.Builder
	l := layoutOf(i)
	prov := i.ProvComment()
	tail := prov + l.newline
	if i.Else != nil {
		tail = l.space
	}
	fmt.Fprintf(&b, "if%s(%v)%s%v", l.space, i.Expr, l.space, bracedBody(l, i.Body, prov, tail))
	switch {
	case i.Else == nil:
	case isIf(i.Else):
		// An "else if" chain prints flat.  This if has already consumed the
		// else keyword, so the nested if cannot capture it, and the braced
		// spelling would nest one level deeper for every arm.
		fmt.Fprintf(&b, "else %v", i.Else)
	default:
		fmt.Fprintf(&b, "else%s%v", l.space, bracedBody(l, i.Else, prov, prov+l.newline))
	}
	return b.String()
}
func (i *If) variableStatus(uid UniqueID) VStatus {
	if s := i.Expr.VariableStatus(uid); s != VIgnored {
		return s
	}
	if i.Else == nil {
		if i.Body.VariableStatus(uid) != VIgnored {
			return VReferenced
		}
		return VIgnored
	}
	if i.Body == nil {
		if i.Else.VariableStatus(uid) != VIgnored {
			return VReferenced
		}
		return VIgnored
	}
	bs := i.Body.VariableStatus(uid)
	es := i.Else.VariableStatus(uid)
	switch {
	case bs == es:
		return bs
	case bs == VReferenced || es == VReferenced:
		return VReferenced
	case bs == VAssigned || es == VAssigned:
		return VPartial
	case bs != VIgnored:
		return bs
	default:
		return es
	}
}

// unwrapExpr strips any chain of CompoundExpression wrappers from expr.
func unwrapExpr(expr Expression) Expression {
	for {
		ce, ok := expr.(*CompoundExpression)
		if !ok {
			return expr
		}
		expr = ce.Expr
	}
}

// isAndOnly returns true when expr contains no BOOLEAN_OR node.
// CompoundExpression wrappers are stripped before inspection.
// Comparison and arithmetic Binops are treated as leaves.
func isAndOnly(expr Expression) bool {
	expr = unwrapExpr(expr)
	b, ok := expr.(*Binop)
	if !ok {
		return true
	}
	if b.Op == BOOLEAN_OR {
		return false
	}
	if b.Op == BOOLEAN_AND {
		return isAndOnly(b.Left) && isAndOnly(b.Right)
	}
	return true
}

// isOrOnly returns true when expr contains no BOOLEAN_AND node.
// CompoundExpression wrappers are stripped before inspection.
// Comparison and arithmetic Binops are treated as leaves.
func isOrOnly(expr Expression) bool {
	expr = unwrapExpr(expr)
	b, ok := expr.(*Binop)
	if !ok {
		return true
	}
	if b.Op == BOOLEAN_AND {
		return false
	}
	if b.Op == BOOLEAN_OR {
		return isOrOnly(b.Left) && isOrOnly(b.Right)
	}
	return true
}

// expandL2RAnd converts an AND-rooted expression into nested if statements.
// For non-AND expressions it wraps them in a single If.
func expandL2RAnd(expr Expression, body Statement, yy yySymType) Statement {
	expr = unwrapExpr(expr)
	if b, ok := expr.(*Binop); ok && b.Op == BOOLEAN_AND {
		inner := expandL2RAnd(b.Right, body, yy)
		return expandL2RAnd(b.Left, inner, yy)
	}
	return &If{yy: yy, Expr: expr, Body: body}
}

// newLabel allocates a fresh label, registers it in scope, and returns both
// the name and the Label node ready to place in the tree.
func newLabel(yy yySymType) (string, *Label) {
	name := yy.lex.nextLabel()
	lbl := &Label{yy: yy, Name: name}
	lbl.Source = yy.scope.Add(&yy, 0, name, lbl)
	return name, lbl
}

// genFalseJump returns statements that fall through when expr is true,
// and jump to falseLabel when expr is false.
func genFalseJump(expr Expression, falseLabel string, yy yySymType) []Statement {
	expr = unwrapExpr(expr)
	b, ok := expr.(*Binop)
	if !ok || (b.Op != BOOLEAN_AND && b.Op != BOOLEAN_OR) {
		return []Statement{&If{yy: yy, Expr: &Prefix{yy: yy, Op: '!', Right: expr}, Body: &Jump{yy: yy, Name: falseLabel}}}
	}
	if b.Op == BOOLEAN_AND {
		return append(genFalseJump(b.Left, falseLabel, yy), genFalseJump(b.Right, falseLabel, yy)...)
	}
	// OR(A, B): jump to trueLabel if A is true, else check B
	trueName, trueLbl := newLabel(yy)
	var stmts []Statement
	stmts = append(stmts, genTrueJump(b.Left, trueName, yy)...)
	stmts = append(stmts, genFalseJump(b.Right, falseLabel, yy)...)
	stmts = append(stmts, trueLbl)
	return stmts
}

// genTrueJump returns statements that jump to trueLabel when expr is true,
// and fall through when expr is false.
func genTrueJump(expr Expression, trueLabel string, yy yySymType) []Statement {
	expr = unwrapExpr(expr)
	b, ok := expr.(*Binop)
	if !ok || (b.Op != BOOLEAN_AND && b.Op != BOOLEAN_OR) {
		return []Statement{&If{yy: yy, Expr: expr, Body: &Jump{yy: yy, Name: trueLabel}}}
	}
	if b.Op == BOOLEAN_OR {
		return append(genTrueJump(b.Left, trueLabel, yy), genTrueJump(b.Right, trueLabel, yy)...)
	}
	// AND(A, B): if A is false bail out, else check B
	falseName, falseLbl := newLabel(yy)
	var stmts []Statement
	stmts = append(stmts, genFalseJump(b.Left, falseName, yy)...)
	stmts = append(stmts, genTrueJump(b.Right, trueLabel, yy)...)
	stmts = append(stmts, falseLbl)
	return stmts
}

// collectOrTerms flattens an OR chain into a slice of leaf expressions.
// CompoundExpression wrappers are stripped at each level.
func collectOrTerms(expr Expression) []Expression {
	expr = unwrapExpr(expr)
	b, ok := expr.(*Binop)
	if !ok || b.Op != BOOLEAN_OR {
		return []Expression{expr}
	}
	return append(collectOrTerms(b.Left), collectOrTerms(b.Right)...)
}

// genOrDeMorgan generates the De Morgan negation shell for an OR chain.
// Falls through to body when expr is true; jumps to endLabel when expr is false.
// Requires that expr is OR-only (no AND nodes).
func genOrDeMorgan(expr Expression, endLabel string, yy yySymType) []Statement {
	terms := collectOrTerms(expr)
	// Build inside-out: innermost term jumps, each outer wraps in if (!term).
	n := len(terms)
	stmts := []Statement{&If{yy: yy, Expr: &Prefix{yy: yy, Op: '!', Right: terms[n-1]}, Body: &Jump{yy: yy, Name: endLabel}}}
	for i := n - 2; i >= 0; i-- {
		stmts = []Statement{&If{yy: yy, Expr: &Prefix{yy: yy, Op: '!', Right: terms[i]}, Body: &Block{yy: yy, Statements: stmts}}}
	}
	return stmts
}

// Expand converts an L2R if into standard nested ifs/jumps.
// Returns nil when LeftToRight is false.
func (i *If) Expand() Statement {
	if !i.LeftToRight {
		return nil
	}

	body := i.Body.(Statement)

	if i.Else == nil {
		if isAndOnly(i.Expr) {
			return expandL2RAnd(i.Expr, body, i.yy)
		}
		endName, endLbl := newLabel(i.yy)
		var cond []Statement
		if isOrOnly(i.Expr) {
			cond = genOrDeMorgan(i.Expr, endName, i.yy)
		} else {
			cond = genFalseJump(i.Expr, endName, i.yy)
		}
		var stmts []Statement
		stmts = append(stmts, cond...)
		stmts = append(stmts, body, endLbl)
		return &Block{yy: i.yy, Statements: stmts}
	}

	// Else case
	elseName, elseLbl := newLabel(i.yy)
	endName, endLbl := newLabel(i.yy)

	cond := genFalseJump(i.Expr, elseName, i.yy)
	var stmts []Statement
	stmts = append(stmts, cond...)
	stmts = append(stmts, body)
	stmts = append(stmts, &Jump{yy: i.yy, Name: endName})
	stmts = append(stmts, elseLbl)
	stmts = append(stmts, i.Else.(Statement))
	stmts = append(stmts, endLbl)
	return &Block{yy: i.yy, Statements: stmts}
}

// Used is the $used(function) weak-reference predicate: an integer
// expression that resolves, once optimization has converged, to TRUE if the
// named user function is still in use (called from reachable code, or
// inlined into it) and FALSE if it was elided as unused.  The reference is
// weak -- it does not itself keep the function alive.  Until resolution it
// is an opaque, pure, non-constant expression, so guarded code and its
// callees survive the optimizer; resolution and re-optimization are driven
// from optimize-used.go.  Under #pragma no-optimize nothing is ever elided,
// so every $used resolves to TRUE.
type Used struct {
	parent Node
	yy     yySymType
	Name   string
}

func (*Used) GetType() KeyWord { return INTEGER }
func (u *Used) String() string { return "$used(" + u.Name + ")" }

// LineConstant is `__LINE__`: the source line the token was written on, kept as
// the author's own spelling until ExpandLen lowers it to that number (P1/U5).
// The parser used to build the *IntConstant directly, so the one thing in the
// script whose whole meaning is WHERE it was written could not be printed back.
//
// The line number is captured at PARSE time and carried in Val, which is what
// makes the node position-independent afterwards: by the time ExpandLen runs the
// tree has been through ExpandStencils, ExpandAlias and ExpandConst, all of
// which CLONE, so a lowering that read the node's position instead would report
// whichever line the clone's yy happens to name.  This is how $char carries its
// code point (an *IntConstant argument built from the literal token) rather than
// re-deriving it, and it is the same reason.
//
// It is deliberately NOT a constant to isConstant: that predicate means "a
// literal the emitter can write", and __LINE__ is not one until it is lowered.
// constEval and isConstExpr do answer for it, so a $const or an $enum start
// value can still be `__LINE__` -- those ask for the VALUE, which is known from
// the parse onward.
type LineConstant struct {
	parent Node
	yy     yySymType
	Val    int32 // line the __LINE__ token was written on, captured at parse time
}

// No Int() / Float() / Binop() here: those three are the NumericConstant
// interface, and a node that answers them is one every fold treats as a value it
// may compute with.  A __LINE__ is lowered rather than computed with; giving it
// the interface would let a fold reach past ExpandLen's single lowering point.
func (*LineConstant) GetType() KeyWord   { return INTEGER }
func (*LineConstant) String() string     { return "__LINE__" }
func (l *LineConstant) TreeData() string { return fmt.Sprintf(" (%d)", l.Val) }

type IntConstant struct {
	parent Node
	yy     yySymType
	Val    int32
	Text   string // source spelling (`0x8392015f`, `'A'`), pretty-print only; see sourceText
}

func (*IntConstant) GetType() KeyWord { return INTEGER }
func (i *IntConstant) Float() *FloatConstant {
	return &FloatConstant{parent: i.parent, yy: i.yy, Val: float64(i.Val)}
}
func (i *IntConstant) Int() *IntConstant { return i }
func (i *IntConstant) Binop(op KeyWord, e Expression) Expression {
	if !isConstant(e) {
		return nil
	}
	switch t := e.(type) {
	case *FloatConstant, *Vector, *Quaternion:
		return i.Float().Binop(op, e)
	case *IntConstant:
		switch op {
		case '+':
			return &IntConstant{yy: i.yy, Val: i.Val + t.Int().Val}
		case '-':
			return &IntConstant{yy: i.yy, Val: i.Val - t.Int().Val}
		case '*':
			return &IntConstant{yy: i.yy, Val: i.Val * t.Int().Val}
		case '|':
			return &IntConstant{yy: i.yy, Val: i.Val | t.Int().Val}
		case '&':
			return &IntConstant{yy: i.yy, Val: i.Val & t.Int().Val}
		case '^':
			return &IntConstant{yy: i.yy, Val: i.Val ^ t.Int().Val}
		case '/':
			if t.Int().Val == 0 {
				// `c / 0` is a runtime Math Error in SL (script death),
				// not a value -- and Go panics on integer division by
				// zero. Return nil so the caller (doBinop) leaves the
				// Binop unfolded; the source form preserves the crash
				// (Report2 E5).
				return nil
			}
			return &IntConstant{yy: i.yy, Val: i.Val / t.Int().Val}
		case '%':
			if t.Int().Val == 0 {
				return nil
			}
			return &IntConstant{yy: i.yy, Val: i.Val % t.Int().Val}
		case SHIFT_LEFT:
			// SL/Mono mask the shift count to its low 5 bits
			// (count & 31): counts >= 32 wrap (1<<32 == 1) and a
			// negative count is taken unsigned (-1 -> 31). int32 <<
			// wraps mod 2^32, matching SL. (Round 115 in-world.)
			return &IntConstant{yy: i.yy, Val: i.Val << uint(t.Int().Val&31)}
		case SHIFT_RIGHT:
			// Arithmetic (sign-extending) right shift, count masked to
			// low 5 bits like SHIFT_LEFT; int32 >> is arithmetic in Go.
			return &IntConstant{yy: i.yy, Val: i.Val >> uint(t.Int().Val&31)}
		case BOOLEAN_OR:
			if i.Val != 0 || t.Int().Val != 0 {
				return &IntConstant{yy: i.yy, Val: 1}
			}
			return &IntConstant{yy: i.yy, Val: 0}
		case BOOLEAN_AND:
			if i.Val != 0 && t.Int().Val != 0 {
				return &IntConstant{yy: i.yy, Val: 1}
			}
			return &IntConstant{yy: i.yy, Val: 0}
		case EQ:
			if i.Val == t.Int().Val {
				return &IntConstant{yy: i.yy, Val: 1}
			}
			return &IntConstant{yy: i.yy, Val: 0}
		case NEQ:
			if i.Val != t.Int().Val {
				return &IntConstant{yy: i.yy, Val: 1}
			}
			return &IntConstant{yy: i.yy, Val: 0}
		case GEQ:
			if i.Val >= t.Int().Val {
				return &IntConstant{yy: i.yy, Val: 1}
			}
			return &IntConstant{yy: i.yy, Val: 0}
		case LEQ:
			if i.Val <= t.Int().Val {
				return &IntConstant{yy: i.yy, Val: 1}
			}
			return &IntConstant{yy: i.yy, Val: 0}
		case '>':
			if i.Val > t.Int().Val {
				return &IntConstant{yy: i.yy, Val: 1}
			}
			return &IntConstant{yy: i.yy, Val: 0}
		case '<':
			if i.Val < t.Int().Val {
				return &IntConstant{yy: i.yy, Val: 1}
			}
			return &IntConstant{yy: i.yy, Val: 0}
		}
	}
	return nil
}
func (i *IntConstant) TreeData() string { return fmt.Sprintf(" (%s)", i.String()) }
func (i *IntConstant) String() string {
	if s, ok := sourceText(i.Text); ok {
		return s
	}
	return fmt.Sprintf("%v", uint32(i.Val))
}

// sourceText returns a literal's own source spelling, and whether it has one.
// IntConstant, FloatConstant and StringConstant each consult it first and fall
// back to their normalized spelling when it answers false.
//
// WHY IT IS ASKED INSIDE String() AND NOT BY A DISPATCHER OUTSIDE IT.  The
// emitter does not recurse through explicit String() calls -- it recurses
// through `%v` in Sprintf, which fmt resolves on a Node by calling String()
// through fmt.Stringer, and there are a hundred such verbs in this file against
// twenty-seven explicit call sites.  `Binop.String` is the shape:
// `fmt.Sprintf("%v%v%v", b.Left, b.Op, b.Right)`.  An external "print this node
// from source if it has source" function would therefore fire at the ROOT of
// whatever tree it was handed and nowhere else; every nested constant would
// print through its parent's `%v` with the dispatcher never consulted.  Here
// the existing recursion carries it for free.
//
// WHY IT IS SAFE FOR EVERY CALLER, not just the pretty-printer.  Text is set
// only by grammar.y, and only where $N is the literal token itself;
// Script.ClearSourceText then wipes it as the first action of Translate, which
// --pp returns before.  So a compile has no node carrying Text by the time any
// pass, check or emitter that matters to output runs, and --pp has them all.
// The gate is structural rather than a mode flag precisely so that no optimizer
// pass can ever observe a spelling, and so no fold can leave a stale one behind
// -- there is nothing to leave.  See Documentation/OptimizerSafety.md.
//
// The one place a spelling IS observed before Translate is a parse-time
// diagnostic that interpolates a node with %v (E1040/E1041 and friends), which
// then quotes what the author wrote instead of the normalized form.  That is an
// improvement, and it is pinned by the last case of test_cases/test-source-text.
func sourceText(text string) (string, bool) {
	return text, text != ""
}

type Jump struct {
	parent     Node
	yy         yySymType
	Provenance []Provenance
	Name       string
}

func (*Jump) amStatement()       {}
func (j *Jump) TreeData() string { return fmt.Sprintf(" (%s)", j.Name) }
func (j *Jump) String() string {
	return fmt.Sprintf("jump %s;%s"+layoutOf(j).newline, j.Name, j.ProvComment())
}
func (j *Jump) variableStatus(uid UniqueID) VStatus {
	// We have no idea what the jump will do so we just say it
	// references our variable.
	return VReferenced
}

type KeyWord int

func (k KeyWord) Replace(old, new Node) bool          { return false }
func (k KeyWord) Walk(m int, chain []Node, wf walkFn) {}
func (k KeyWord) String() string {
	if k > ' ' && k <= '~' {
		return fmt.Sprintf("%c", int(k))
	}
	switch k {
	case 0:
		return "void"
	case INC_OP:
		return "++"
	case DEC_OP:
		return "--"
	case ADD_ASSIGN:
		return "+="
	case SUB_ASSIGN:
		return "-="
	case MUL_ASSIGN:
		return "*="
	case DIV_ASSIGN:
		return "/="
	case MOD_ASSIGN:
		return "%="
	case AND_ASSIGN:
		return "&="
	case OR_ASSIGN:
		return "|="
	case XOR_ASSIGN:
		return "^="
	case LSHIFT_ASSIGN:
		return "<<="
	case RSHIFT_ASSIGN:
		return ">>="
	case VAR_ASSIGN:
		return ":="
	case EQ:
		return "=="
	case NEQ:
		return "!="
	case GEQ:
		return ">="
	case LEQ:
		return "<="
	case BOOLEAN_AND:
		return "&&"
	case BOOLEAN_OR:
		return "||"
	case SHIFT_LEFT:
		return "<<"
	case SHIFT_RIGHT:
		return ">>"
	}
	// Keyword tokens take their spelling from the lexer's identifiers table
	// (inverted into keyWordName at init), so a new keyword names itself
	// here without a hand-written case.
	if name, ok := keyWordName[k]; ok {
		return name
	}
	return fmt.Sprintf("T%d", k)
}

type LValue struct {
	parent Node
	yy     yySymType
	Type   KeyWord
	Name   string
	Source *Source
	Expr   Expression // filled in by inline expansion
}

func (l *LValue) GetType() KeyWord { return l.Type }
func (l *LValue) TreeData() string { return fmt.Sprintf(" (%s)", l.Name) }
func (l *LValue) String() string {
	if l.Expr != nil {
		return l.Expr.String()
	}
	return emitNameIn(l, l.Name)
}
func (n *LValue) isField() bool {
	switch n.Name {
	case "x", "y", "z", "s":
	default:
		return false
	}
	if op, ok := n.Parent().(*Binop); ok {
		if op.Op == '.' && n == op.Right {
			n.Type = FLOAT
			return true
		}
	}
	return false
}
func (n *LValue) variableStatus(uid UniqueID) VStatus {
	if n == nil {
		return VIgnored
	}
	// An inline-expansion overlay (n.Expr, filled in by auto-inline when a
	// callee parameter is substituted with the caller's argument) replaces
	// this LValue's identity in the emitted code: String() prints n.Expr and
	// Walk descends into it, so the variables actually referenced are those in
	// n.Expr, not n.Source.  Mirror that here -- ignoring the overlay hid an
	// argument threaded through an inlined parameter from liveness analysis and
	// let merge-vars reuse a still-live parameter's slot (a miscompile).
	if n.Expr != nil {
		return n.Expr.VariableStatus(uid)
	}
	if n.Source == nil {
		return VIgnored
	}
	if n.Source.Uid != uid {
		return VIgnored
	}
	return VReferenced
}

type Label struct {
	parent     Node
	yy         yySymType
	Provenance []Provenance
	Name       string
	Source     *Source
}

func (*Label) amStatement()       {}
func (*Label) GetType() KeyWord   { return 0 }
func (l *Label) TreeData() string { return fmt.Sprintf(" (%s)", l.Name) }
func (l *Label) String() string {
	return fmt.Sprintf("@ %s;%s"+layoutOf(l).newline, l.Name, l.ProvComment())
}

type List struct {
	parent Node
	yy     yySymType
	Exprs  []Expression
}

func (*List) GetType() KeyWord { return LIST }
func (l *List) Binop(op KeyWord, e Expression) Expression {
	if !isConstant(e) || !isConstant(l) {
		return nil
	}
	// In LSL, list != list2 returns len(list) - len(list2), not a boolean.
	// Handle NEQ specially so constant folding produces an integer result.
	if op == NEQ {
		if other, ok := e.(*List); ok {
			return &IntConstant{yy: l.yy, Val: int32(len(l.Exprs) - len(other.Exprs))}
		}
		return nil
	}
	// In LSL, list == list2 returns 1 if both have the same length.
	if op == EQ {
		if other, ok := e.(*List); ok {
			v := int32(0)
			if len(l.Exprs) == len(other.Exprs) {
				v = 1
			}
			return &IntConstant{yy: l.yy, Val: v}
		}
		return nil
	}
	// Only '+' is valid for list concatenation.
	if op != '+' {
		return nil
	}
	switch t := e.(type) {
	case *List:
		return &List{
			yy:    l.yy,
			Exprs: append(append([]Expression{}, l.Exprs...), t.Exprs...),
		}
	default:
		return &List{
			yy:    l.yy,
			Exprs: append(append([]Expression{}, l.Exprs...), t),
		}
	}
}
func (l *List) String() string {
	return "[" + l.exprsString(layoutOf(l)) + "]"
}

// exprsString is the comma-separated element text, without the brackets, so a
// caller that has to wrap the same elements in something else can.  The one
// caller is VariableDecl's --pp form for `$struct N []v = { {...}, ... }`, whose
// braces are not brackets.
func (l *List) exprsString(lay emitLayout) string {
	var b strings.Builder
	for i, e := range l.Exprs {
		if i != 0 {
			fmt.Fprint(&b, ","+lay.space)
		}
		fmt.Fprintf(&b, "%v", e)
	}
	return b.String()
}
func (l *List) variableStatus(uid UniqueID) VStatus {
	for _, e := range l.Exprs {
		if s := e.VariableStatus(uid); s != VIgnored {
			return s
		}
	}
	return VIgnored
}

type NoStatement struct {
	parent Node
	yy     yySymType
}

func (*NoStatement) EmptyWalk()     {}
func (*NoStatement) amStatement()   {}
func (*NoStatement) String() string { return "" }

// DeprecatedDecl is `$deprecated(name);`.  It marks a USER function the way the
// definitions file marks a deprecated builtin, so a library can warn its own
// callers -- the same diagnostic, sourced from the script instead of upstream.
type DeprecatedDecl struct {
	parent   Node
	yy       yySymType
	FuncName string
}

func (*DeprecatedDecl) amStatement()     {}
func (d *DeprecatedDecl) String() string { return annotationString(d, "$deprecated", d.FuncName) }

type NoSideEffectDecl struct {
	parent   Node
	yy       yySymType
	FuncName string
}

func (*NoSideEffectDecl) amStatement()     {}
func (d *NoSideEffectDecl) String() string { return annotationString(d, "$noSideEffect", d.FuncName) }

type HasSideEffectDecl struct {
	parent   Node
	yy       yySymType
	FuncName string
}

func (*HasSideEffectDecl) amStatement()     {}
func (d *HasSideEffectDecl) String() string { return annotationString(d, "$hasSideEffect", d.FuncName) }

type ReferenceDecl struct {
	parent   Node
	yy       yySymType
	FuncName string
}

func (*ReferenceDecl) amStatement()     {}
func (d *ReferenceDecl) String() string { return annotationString(d, "$reference", d.FuncName) }

type Postfix struct {
	parent Node
	yy     yySymType
	Op     KeyWord
	Left   Expression
}

func (p *Postfix) GetType() KeyWord { return p.Left.GetType() }
func (p *Postfix) String() string {
	return fmt.Sprintf("%v%v", p.Left, p.Op)
}
func (p *Postfix) variableStatus(uid UniqueID) VStatus {
	return p.Left.VariableStatus(uid)
}

type Prefix struct {
	parent Node
	yy     yySymType
	Op     KeyWord
	Right  Expression
}

// GetType: `++x`, `--x` and `-x` yield the operand's own type, but `!x` and
// `~x` yield an INTEGER whatever the operand is -- `!` is a truth test and `~`
// is a bitwise complement.  Returning the operand's type was wrong in both
// directions, and BasicChecks -- which runs before any lowering -- is where it
// showed (C17):
//
//	integer f(string s) { return !s; }  E3004 "integer f() has string return"
//	integer g(float x)  { return ~x; }  E3004 "integer g() has float return"
//
// The first is valid eLSL -- `!s` is emitted as `s == ""` -- so that was a
// working script refused.  The second is not valid, but the author deserves to
// be told that `~` needs an integer, not that the function returns a float.
func (p *Prefix) GetType() KeyWord {
	switch p.Op {
	case '!', '~':
		return INTEGER
	}
	return p.Right.GetType()
}

func (p *Prefix) String() string {
	op := fmt.Sprintf("%v", p.Op)
	return op + unaryOperand(op, p.Right)
}
func (p *Prefix) variableStatus(uid UniqueID) VStatus {
	return p.Right.VariableStatus(uid)
}

type Quaternion struct {
	parent Node
	yy     yySymType
	X      Expression
	Y      Expression
	Z      Expression
	S      Expression
}

// foldedVector assembles a folded vector result, or nil when ANY component
// failed to fold.
//
// A nil component is the documented "not representable as a literal" signal
// from FloatConstant.Binop (see the tof comment there): SL narrows source
// literals to float32, so a non-float32-exact double intermediate has no
// literal spelling and the expression must stay in source form.  doBinop
// honours that by rebuilding the unfolded Binop when it gets nil back -- but
// only if the nil actually reaches it.  Storing a nil component into a Vector
// and returning that non-nil Vector defeats the fallback and emits Go's
// "<nil>" into the generated LSL, where "<<nil>" lexes as "<<":
//
//	<0.1, 0.2, 0.3> * 3   ->   <<nil>, <nil>, 0.90000004>
//	                           "internal error: ... unexpected SHIFT_LEFT"
//
// All-or-nothing is required, not merely tidy: a partially folded vector would
// mix a folded component with an unfolded one.
func foldedVector(yy yySymType, x, y, z Expression) Expression {
	if x == nil || y == nil || z == nil {
		return nil
	}
	return &Vector{yy: yy, X: x, Y: y, Z: z}
}

// foldedQuaternion is foldedVector for rotations; same contract.
func foldedQuaternion(yy yySymType, x, y, z, s Expression) Expression {
	if x == nil || y == nil || z == nil || s == nil {
		return nil
	}
	return &Quaternion{yy: yy, X: x, Y: y, Z: z, S: s}
}

func (*Quaternion) GetType() KeyWord { return QUATERNION }
func (q *Quaternion) Binop(op KeyWord, e Expression) Expression {
	if !isConstant(e) || !isConstant(q) {
		return nil
	}
	switch t := e.(type) {
	case *IntConstant, *FloatConstant:
		// rotation OP scalar is not a valid LSL operation for ANY operator
		// (real SL rejects `rotation * float`, `rotation / integer`, ...).
		// Declining to fold it leaves the invalid Binop in place so BasicChecks
		// reports "rotation OP scalar: invalid type combination" instead of the
		// folder silently computing a component-wise result SL would refuse.
		if allowedOps[[3]KeyWord{op, QUATERNION, t.GetType()}] == 0 {
			return nil
		}
		return foldedQuaternion(q.yy,
			foldComponent(q.X, op, t),
			foldComponent(q.Y, op, t),
			foldComponent(q.Z, op, t),
			foldComponent(q.S, op, t))
	case *Quaternion:
		switch op {
		case EQ:
			r := &IntConstant{yy: t.YY(), Val: 1}
			v := constEval(&Binop{
				Op:    EQ,
				Left:  t.X,
				Right: q.X,
			})
			if ic, ok := v.(*IntConstant); !ok || ic.Val != 1 {
				r.Val = 0
			}
			v = constEval(&Binop{
				Op:    EQ,
				Left:  t.Y,
				Right: q.Y,
			})
			if ic, ok := v.(*IntConstant); !ok || ic.Val != 1 {
				r.Val = 0
			}
			v = constEval(&Binop{
				Op:    EQ,
				Left:  t.Z,
				Right: q.Z,
			})
			if ic, ok := v.(*IntConstant); !ok || ic.Val != 1 {
				r.Val = 0
			}
			v = constEval(&Binop{
				Op:    EQ,
				Left:  t.S,
				Right: q.S,
			})
			if ic, ok := v.(*IntConstant); !ok || ic.Val != 1 {
				r.Val = 0
			}
			return r
		case '+', '-':
			return foldedQuaternion(q.yy,
				q.X.(NumericConstant).Float().Binop(op, t.X),
				q.Y.(NumericConstant).Float().Binop(op, t.Y),
				q.Z.(NumericConstant).Float().Binop(op, t.Z),
				q.S.(NumericConstant).Float().Binop(op, t.S))
		}
	}
	return nil
}
func (q *Quaternion) String() string {
	sp := layoutOf(q).space
	return fmt.Sprintf("<%v,%s%v,%s%v,%s%v>", q.X, sp, q.Y, sp, q.Z, sp, q.S)
}
func (q *Quaternion) variableStatus(uid UniqueID) VStatus {
	if s := q.X.VariableStatus(uid); s != VIgnored {
		return s
	}
	if s := q.Y.VariableStatus(uid); s != VIgnored {
		return s
	}
	if s := q.Z.VariableStatus(uid); s != VIgnored {
		return s
	}
	return q.S.VariableStatus(uid)
}

// A Range has the following syntax:
//
//	[I], Target = Range(List, [Stride, [Index]]) { Body }
type Range struct {
	parent  Node
	Source  *Source
	yy      yySymType
	Target  *LValue
	I       *LValue
	List    Expression
	Stride  Expression
	Index   Expression
	Reverse bool
	Body    *Block
}

func (*Range) amStatement() {}

// String prints `for [i, ]v = $range(list[, stride[, index]]) { ... }`, or
// $egnar when Reverse.  Outside --pp it keeps the marker text: a *Range that
// reaches the emitter means ExpandRange did not run, which is a compiler defect.
//
// A discarded target is spelled `$_`, which is what the grammar accepts and what
// leaves the field nil.  The one-target form and a two-target form whose index
// is `$_` bind the same way -- Target is the ELEMENT in both -- so a nil I
// prints as the one-target form without changing what the loop means.
func (r *Range) String() string {
	if !ppSourceForm(r) {
		return "range statement was found" + layoutOf(r).newline
	}
	l := layoutOf(r)
	kw := "$range"
	if r.Reverse {
		kw = "$egnar"
	}
	name := func(lv *LValue) string {
		if lv == nil {
			return "$_"
		}
		return fmt.Sprintf("%v", lv)
	}
	var b strings.Builder
	fmt.Fprint(&b, "for ")
	if r.I != nil {
		fmt.Fprintf(&b, "%s,%s", name(r.I), l.space)
	}
	fmt.Fprintf(&b, "%s%s=%s%s(%v", name(r.Target), l.space, l.space, kw, r.List)
	if r.Stride != nil {
		fmt.Fprintf(&b, ",%s%v", l.space, r.Stride)
	}
	if r.Index != nil {
		fmt.Fprintf(&b, ",%s%v", l.space, r.Index)
	}
	fmt.Fprintf(&b, ")%s%v"+l.newline, l.space, r.Body)
	return b.String()
}
func (r Range) variableStatus(uid UniqueID) VStatus {
	if s := r.Target.VariableStatus(uid); s != VIgnored {
		return s
	}
	if s := r.List.VariableStatus(uid); s != VIgnored {
		return s
	}
	if s := r.Stride.VariableStatus(uid); s != VIgnored {
		return s
	}
	if s := r.Index.VariableStatus(uid); s != VIgnored {
		return s
	}
	return r.Body.variableStatus(uid)
}

func (r *Range) Expand() Statement {
	// $range over a forward-declared global list must work.  ExpandRange runs
	// before BasicChecks, so a bare list-variable LValue here is still
	// unresolved (Type 0, nil Source) when it names a global declared later in
	// the file.  Resolve it from scope now -- $len(list) and the element
	// Slice's Type both read the list type at expansion time.  Mutating r.List
	// in place also covers reverseExpand, which reads the same node.
	if lv, ok := r.List.(*LValue); ok && lv.Type == 0 {
		if src := lv.yy.lookupForward(lv.Name); src != nil {
			switch v := src.Node.(type) {
			case *Variable, *VariableDecl:
				lv.Source = src
				lv.Type = src.Node.GetType()
			case *Const:
				// A forward reference to a $const list: ExpandConst has
				// already run and skips nil-Source LValues, so substitute the
				// value here -- the same result the backward (declared-first)
				// form gets when ExpandConst expands the reference before
				// ExpandRange reaches it.
				r.List = cloneExpr(v.Value)
			default:
				// Binding it anyway would emit an identifier that does not
				// exist in the output (e.g. a function name used bare).
				lv.yy.Errorf(E1054, "%s: not a variable, is %s%s", lv.Name, userKind(v), declaredWhere(v))
			}
		}
	}
	// A $struct array carries its own record width: $len(array) already counts
	// structs and the element Slice auto-scales the index by the field count, so
	// the loop index is a struct index.  An explicit stride would then be a
	// struct stride (skipping whole structs) and an explicit start index would
	// be in the wrong units -- both silent foot-guns.  Reject them: a struct
	// array may only be iterated as $range(array) / $egnar(array).  (ExpandRange
	// runs before ExpandStructs clears StructName/IsArray, so the info is still
	// present here.)
	if lv, ok := r.List.(*LValue); ok {
		src := lv.Source
		if src == nil {
			src = lv.yy.Lookup(lv.Name)
		}
		if src != nil {
			if name, isArray := structNodeInfo(src.Node); isArray && name != "" {
				if r.Stride != nil || r.Index != nil {
					kw := "$range"
					if r.Reverse {
						kw = "$egnar"
					}
					r.yy.Errorf(E4062, "%s over struct array %q takes no stride or start index; write %s(%s)", kw, lv.Name, kw, lv.Name)
					// Fall back to the plain form so expansion does not also
					// emit the broken strided code on top of the error.
					r.Stride = nil
					r.Index = nil
				}
			}
		}
	}
	if r.Reverse {
		return r.reverseExpand()
	}
	block := &Block{
		yy:     r.yy,
		parent: r.parent,
	}

	list := r.List
	if _, ok := list.(*LValue); !ok {
		lt := r.List.GetType()
		if lt == 0 {
			lt = LIST
		}
		nld := &VariableDecl{
			yy:    r.yy,
			Type:  lt,
			Name:  "__list__",
			Value: r.List,
		}

		list = &LValue{
			yy:     r.yy,
			Type:   nld.Type,
			Name:   nld.Name,
			Source: r.yy.scope.Add(&nld.yy, nld.Type, nld.Name, nld),
		}
		block.Statements = []Statement{nld}
	}

	nvd := &VariableDecl{
		yy:   r.yy,
		Type: INTEGER,
		Name: "__n__",
		Value: &Call{
			yy:         r.yy,
			Name:       "$len",
			Parameters: []Expression{list},
		},
	}
	n := &LValue{
		yy:     r.yy,
		Type:   nvd.Type,
		Name:   nvd.Name,
		Source: r.yy.scope.Add(&nvd.yy, nvd.Type, nvd.Name, nvd),
	}

	block.Statements = append(block.Statements, nvd)

	if r.I == nil {
		vd := &VariableDecl{
			yy:   r.yy,
			Type: INTEGER,
			Name: "__i__",
		}
		src := r.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)

		block.Statements = append(block.Statements, vd)
		r.I = &LValue{
			yy:     r.yy,
			Type:   INTEGER,
			Name:   "__i__",
			Source: src,
		}
	}
	if r.Index == nil {
		r.Index = r.yy.lex.ZeroInt()
	}
	if r.Stride == nil {
		r.Stride = r.yy.lex.One()
	}
	// r.I and list are placed into multiple slots below.  Each slot needs
	// its own *LValue node: every Node has a single .parent pointer, so
	// sharing one node across Expr1/Expr2/Expr3 (and the Slice bounds)
	// makes isLValue/Parent ambiguous depending on which slot last set
	// .parent.  CountVars then misjudges read/write counts for the
	// variable (e.g. it can see __i__ as write-only and elide the loop's
	// init/increment, producing an infinite loop).
	block.Statements = append(block.Statements, &For{
		yy: r.yy,
		Expr1: &Binop{
			yy:    r.I.YY(),
			Op:    '=',
			Left:  r.I.Clone().(*LValue),
			Right: r.Index,
		},
		Expr2: &Binop{
			yy:    r.I.YY(),
			Op:    '<',
			Left:  r.I.Clone().(*LValue),
			Right: n,
		},
		Expr3: &Binop{
			yy:    r.I.YY(),
			Op:    KeyWord(ADD_ASSIGN),
			Left:  r.I.Clone().(*LValue),
			Right: r.Stride,
		},
		Body: r.Body,
	})

	if r.Target != nil {
		// Start and Stop must be the same node (not just equal values): the
		// Slice.Expand single-index check below compares them by identity.
		idx := r.I.Clone().(*LValue)
		r.Body.Statements = append([]Statement{
			&AStatement{
				yy: r.I.YY(),
				Node: &Binop{
					yy:   r.I.YY(),
					Op:   KeyWord('='),
					Left: r.Target,
					Right: &Slice{
						yy:    r.yy,
						Type:  list.GetType(),
						RType: r.Target.GetType(),
						LHS:   list.Clone().(Expression),
						Start: idx,
						Stop:  idx,
					},
				},
			},
		}, r.Body.Statements...)
	}
	return block
}

func (r *Range) reverseExpand() Statement {
	block := &Block{
		yy:     r.yy,
		parent: r.parent,
	}

	list := r.List
	if _, ok := list.(*LValue); !ok {
		lt := r.List.GetType()
		if lt == 0 {
			lt = LIST
		}
		nld := &VariableDecl{
			yy:    r.yy,
			Type:  lt,
			Name:  "__list__",
			Value: r.List,
		}

		list = &LValue{
			yy:     r.yy,
			Type:   nld.Type,
			Name:   nld.Name,
			Source: r.yy.scope.Add(&nld.yy, nld.Type, nld.Name, nld),
		}
		block.Statements = []Statement{nld}
	}

	if r.I == nil {
		vd := &VariableDecl{
			yy:   r.yy,
			Type: INTEGER,
			Name: "__i__",
		}
		src := r.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)

		block.Statements = append(block.Statements, vd)
		r.I = &LValue{
			yy:     r.yy,
			Type:   INTEGER,
			Name:   "__i__",
			Source: src,
		}
	}

	// See the comment in Expand: each slot below needs its own *LValue (and
	// list expression) node since .parent is a single pointer per node.
	block.Statements = append(block.Statements, &For{
		yy: r.yy,
		Expr1: &Binop{
			yy:   r.I.YY(),
			Op:   '=',
			Left: r.I.Clone().(*LValue),
			Right: &Call{
				yy:         r.yy,
				Name:       "$len",
				Parameters: []Expression{list},
			},
		},
		Expr2: &Binop{
			yy:    r.I.YY(),
			Op:    '>',
			Left:  r.I.Clone().(*LValue),
			Right: r.yy.lex.ZeroInt(),
		},
		// The decrement is the FIRST body statement, not the loop's post-step
		// (left empty): the index counts len-1 .. 0, so reading list[i] must
		// see the already-decremented value.  A post-step "i -= 1" would index
		// list[len] (out of bounds) down to list[1] and skip list[0].
		Expr3: &ExprList{yy: r.yy},
		Body:  r.Body,
	})

	if r.Target != nil {
		// Start and Stop must be the same node (not just equal values): the
		// Slice.Expand single-index check below compares them by identity.
		idx := r.I.Clone().(*LValue)
		r.Body.Statements = append([]Statement{
			&AStatement{
				yy: r.I.YY(),
				Node: &Binop{
					yy:   r.I.YY(),
					Op:   KeyWord('='),
					Left: r.Target,
					Right: &Slice{
						yy:    r.yy,
						Type:  list.GetType(),
						RType: r.Target.GetType(),
						LHS:   list.Clone().(Expression),
						Start: idx,
						Stop:  idx,
					},
				},
			},
		}, r.Body.Statements...)
	}

	// Decrement at the top of the body (before any target extraction above, so
	// prepended last).  Runs every iteration regardless of whether a value
	// target is present, since it is the loop's counter step.
	r.Body.Statements = append([]Statement{
		&AStatement{
			yy: r.I.YY(),
			Node: &Binop{
				yy:    r.I.YY(),
				Op:    KeyWord(SUB_ASSIGN),
				Left:  r.I.Clone().(*LValue),
				Right: r.yy.lex.One(),
			},
		},
	}, r.Body.Statements...)
	return block
}

type Return struct {
	parent     Node
	yy         yySymType
	Provenance []Provenance
	Expr       Expression
}

func (*Return) amStatement() {}
func (r *Return) String() string {
	nl := layoutOf(r).newline
	if r.Expr == nil {
		return "return;" + r.ProvComment() + nl
	}
	return fmt.Sprintf("return %v;%s"+nl, r.Expr, r.ProvComment())
}
func (r Return) variableStatus(uid UniqueID) VStatus {
	if r.Expr == nil {
		return VIgnored
	}
	return r.Expr.VariableStatus(uid)
}

type Script struct {
	// WalkCount is how many times this tree has been walked: one per call to
	// Script.Walk, incremented by the generated Walk itself.  Script is the
	// root of the AST, so its count is the number of WHOLE-TREE traversals --
	// see Result.WalkCount for the definition a consumer reads, and
	// generators/generate for how another node type opts in (it declares the
	// field; nothing else).  Function, Event, State and Block do (T28).
	//
	// Excluded from Clone and Compare, deliberately: a cloned tree has not
	// been walked, and two structurally identical trees are equal however
	// often either of them was traversed.
	WalkCount int

	parent        Node
	yy            yySymType
	Globals       *GlobalList
	GlobalElided  []Node
	States        *States
	Failed        bool
	Elided        []ElidedNode
	Inits         []*Init            // unnamed $init blocks; a named one lives on its Function
	Structs       map[string]*Struct // struct type table, populated by ExpandStructs
	Instances     map[string]bool    // stencil instance names, populated by ExpandStencils
	badStructs    map[string]bool    // struct type names already reported unknown; see reportUnknownStruct
	changed       bool
	needsReparent bool
	lexer         *yyLex
}

// reparentIfNeeded does a full-tree reparent only if some pass has marked
// the tree dirty since the last reparent.  Use this at the start of any
// pass whose rules read Parent() and require it to be current; it
// replaces an unconditional `reparent(s)`.
func (s *Script) reparentIfNeeded() {
	if s.needsReparent {
		reparent(s)
		s.needsReparent = false
	}
}

type ElidedNode struct {
	parent  Node
	yy      yySymType
	Node    Node
	Message string
}

func (e ElidedNode) Elided() bool {
	el, ok := e.Node.(Elider)
	return !ok || el.IsElided()
}
func (e ElidedNode) String() string { return "" }

func (s *Script) Skip() bool { return s == nil }

// HasStates returns true if s has states.
// An lsl script must have states in order to compile.
func (s *Script) HasStates() bool {
	return s.States != nil
}
func (s *Script) String() string { return string(s.Bytes()) }

// Bytes renders s as LSL source.
//
// It holds formatMu for the whole render because rendering READS the
// package-level layout vars and WRITES emitGlobalInit as it goes; see the
// comment on that variable.  Callers already inside the lock (FormatAttributed)
// must use bytes() instead, or they deadlock.
func (s *Script) Bytes() []byte {
	if s == nil {
		return nil
	}
	formatMu.Lock()
	defer formatMu.Unlock()
	return s.bytes()
}

// bytes is Bytes without the lock, for callers that already hold formatMu.
func (s *Script) bytes() []byte {
	if s == nil {
		return nil
	}
	// Restored by defer rather than by an assignment after the render: a panic
	// inside a child String() on a malformed AST would otherwise leave the flag
	// set for every later render in the process.
	defer func() { emitGlobalInit = false }()
	var b bytes.Buffer
	// Read once, before the loops below shadow s.
	nl := layoutOf(s).newline
	showSource := s.lexer.pragmas["show-source"]
	// --pp writes back the #pragma lines its source gave; see pp-source.go.
	if s.lexer.pragmas["pretty-print"] {
		s.lexer.writeSourcePragmas(&b, nl)
	}
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if el, ok := g.(Elider); ok && el.IsElided() {
				continue
			}
			if showSource {
				fmt.Fprintf(&b, "// %s:%d"+nl, g.YY().file, g.YY().line)
			}
			// Only a variable declaration carries a global initializer;
			// the other entries here are functions, whose bodies are
			// ordinary code where the cast spelling is both legal and
			// cheaper.  See emitGlobalInit.
			_, emitGlobalInit = g.(*VariableDecl)
			s := fmt.Sprintf("%v", g)
			emitGlobalInit = false
			if s != "" {
				fmt.Fprintf(&b, "%v"+nl, s)
			}
		}
	}
	if s.States != nil {
		for _, s := range s.States.States {
			if showSource {
				fmt.Fprintf(&b, "// %s:%d"+nl, s.YY().file, s.YY().line)
			}
			fmt.Fprintf(&b, "%v"+nl, s)
		}
	}
	if nl != "\n" {
		fmt.Fprintln(&b)
	}
	return b.Bytes()
}

type Slice struct {
	parent      Node
	yy          yySymType
	Type        KeyWord
	RType       KeyWord
	LHS         Expression
	Start       Expression
	Stop        Expression
	Value       Expression
	Source      *Source
	InlineStart bool // true when Start is `(__v = idx)` from hoistSliceIndexInline
	// HoistedIndex is set when a hoist replaced the one node a single-index
	// slice held in both Start and Stop by a read of an index temp, so
	// `Start == Stop` no longer says "one index".  The hoist guesses the
	// slice's result type before its neighbours are expanded and can guess
	// a list read where Expand finds a scalar one (`"a" + L[1] + L[f()]`).
	HoistedIndex bool
}

func (s *Slice) GetType() KeyWord {
	// The element type is the backing list/string variable's type.  The parser
	// caches it (checkSlice/checkList), but bails to 0 for a forward-declared
	// global that is not yet in scope at parse time.  Recover it lazily from the
	// LHS, which is resolved by the time any checker reads a slice's type (the
	// LHS LValue is a descendant, so BasicChecks resolves it earlier in the same
	// walk).  Expand() performs the identical self-heal; doing it here too lets
	// the checks that run before expansion accept a forward-referenced slice.
	if s.Type == 0 && s.LHS != nil {
		s.Type = s.LHS.GetType()
	}
	return s.Type
}

func (s *Slice) debugf(format string, v ...interface{}) {
	if filepath.Base(s.yy.file) == "test-pass-slice12" {
		if s.yy.lex != nil {
			fmt.Fprintf(s.yy.lex.output, format, v...)
		} else {
			fmt.Printf(format, v...)
		}
	}
}

// duplicatedAssignIndex returns the index expression that Expand() will place
// into two slots of the lowered slice (so a side-effecting one would be
// evaluated twice), or nil if no index is duplicated.  Mirrors all branches of
// Expand:
//   - L[i] = v / L[i] = [v]  (single-index list write): s.Start == s.Stop feeds
//     both llListReplaceList index slots.
//   - s[i] = ""              (single-index string delete): s.Start == s.Stop
//     feeds both llDeleteSubString index slots.
//   - s[b:e] = "x" / s[i] = "x" (string replace): s.Start feeds both
//     llDeleteSubString and llInsertString.
//   - s[i]                   (single-index string read): s.Start == s.Stop
//     feeds both llGetSubString index slots.
//   - L[i] in list context   (single-index list read, RType == LIST):
//     s.Start == s.Stop feeds both llList2List index slots.
//
// A list range, a non-list single-index list read (llList2Integer/String/etc.,
// which takes Start once), and a string range delete (s[b:e] = "") do not
// duplicate an index.  Used by HoistSliceAssignIndices to decide which index
// needs a temp.
func (s *Slice) duplicatedAssignIndex() Expression {
	if s.Value == nil {
		if s.Start != s.Stop {
			return nil
		}
		switch s.GetType() {
		case STRING:
			return s.Start
		case LIST:
			if s.inferRType(false) == LIST {
				return s.Start
			}
		}
		return nil
	}
	switch s.GetType() {
	case LIST:
		if s.Start == s.Stop {
			return s.Start
		}
	case STRING:
		if v, ok := s.Value.(*StringConstant); ok && v.Val == "" {
			if s.Start == s.Stop {
				return s.Start // single-index delete: Start == Stop used twice
			}
			return nil // range delete: each bound appears once
		}
		return s.Start
	}
	return nil
}

// inferRType walks the parent chain of a slice to determine its expected result
// type (for list reads, distinguishing llList2List from llList2Integer/etc.).
// Shared between duplicatedAssignIndex (pre-expansion) and Slice.Expand so both
// always agree.
func (s *Slice) inferRType(reportErr bool) KeyWord {
	if s.Type == 0 {
		s.Type = s.LHS.GetType()
	}
	parent := s.parent
	var me Node = s
	var rtype KeyWord
Loop:
	for rtype == 0 && parent != nil {
		switch t := parent.(type) {
		case *AStatement:
		case *Block:
			rtype = s.Type
			// s.yy.Errorf(E7029, "could not find type of slice")
			break Loop
		case *If:
			if me == t.Expr {
				rtype = INTEGER
			}
		case *While:
			if me == t.Expr {
				rtype = INTEGER
			}
		case *Do:
			if me == t.Expr {
				rtype = INTEGER
			}
		case *For:
			if me == t.Expr2 {
				rtype = INTEGER
			}
		case *Return:
			if me == t.Expr {
				for p := t.Parent(); p != nil; p = p.Parent() {
					if f, ok := p.(*Function); ok {
						rtype = f.Return
						break
					}
				}
			}
		case *Call:
			f := t.GetFunction()
			if f == nil {
				break
			}
			for i, p := range t.Parameters {
				if p == me && i < len(f.Parameters) {
					rtype = f.Parameters[i].GetType()
				}
			}
		case *Vector, *Quaternion:
			rtype = FLOAT
		case *Binop:
			switch me {
			case t.Left:
				rtype = t.Right.GetType()
			case t.Right:
				rtype = t.Left.GetType()
			default:
				if reportErr {
					s.yy.Errorf(E7030, "%s", "I am neither right nor left!\n")
				}
			}
		case *Slice:
			if me == t.Start || me == t.Stop {
				rtype = INTEGER
			}
		case Expression:
			rtype = t.GetType()
		}
		me = parent
		parent = parent.Parent()
	}
	return rtype
}

// dupSliceStop returns the Stop bound for a lowered slot, copying it when it is
// the very same node as Start.
//
// `a[1]` deliberately stores one node in both Slice.Start and Slice.Stop:
// `Start == Stop` is how the tree says "one index, not a range", and the slice
// type rules, the llListReplaceList lowering, optimize-expand.go and
// optimize-expand-struct.go all test that pointer identity.  That sharing must
// stay -- cloning it makes `a[1]` read as `a[1:1]`, which is rejected.  It is
// confined to the *Slice node: once the bound is copied into two argument slots
// of the CALL the slice lowers to, nothing tests identity any more and the
// hazard is the ordinary one, so the second slot gets its own node.
func dupSliceStop(s *Slice) Expression {
	if s.Stop == s.Start {
		return dupForSlot(s.Stop)
	}
	return s.Stop
}

func (s *Slice) Expand() Expression {
	s.RType = s.inferRType(true)
	if t := s.Start.GetType(); t != INTEGER {
		s.Start.YYp().Errorf(E2013, "indicies must be integers, not %v (%v)", t, s.Start.YYp().nanExpr(s))
		return nil
	}
	if t := s.Stop.GetType(); t != INTEGER {
		s.Stop.YYp().Errorf(E2014, "indicies must be integers, not %v (%v)", t, s.Stop.YYp().nanExpr(s))
		return nil
	}

	var left, right KeyWord

	left = s.GetType()
	switch left {
	case LIST:
	case STRING:
	default:
		s.yy.Errorf(E7031, "cannot slice type %v", left)
		return nil
	}
	if s.Value != nil {
		right = s.Value.GetType()
		switch {
		case left == LIST && right == 0:
			s.yy.Errorf(E2015, "invalid member assignment: %v", s.RType)
			return nil
		case (left == STRING || left == STRING_CONSTANT) && right != STRING:
			s.yy.Errorf(E2016, "invalid string assignment: %v", s.RType)
			return nil
		}
	}

	// A single-index list slice (write or list-typed read) aliases the SAME
	// index node into both index slots, so a side-effecting index would be
	// evaluated twice.  HoistSliceAssignIndices (run earlier in Translate)
	// captures any such index into a temp, so by now a non-simple-math index
	// only survives when it could not be hoisted (e.g. not inside a block);
	// error in that case rather than silently double-evaluate.  A pure
	// simple-math index (i + 1) is left aliased -- duplicating its evaluation
	// is harmless.
	if left == LIST && (s.Value != nil || s.RType == LIST) && s.Start == s.Stop &&
		!indexIsSimpleMath(s.Start) {
		kind := "list slice index"
		if s.Value != nil {
			kind = "list slice assignment index"
		}
		s.Start.YYp().Errorf(E2017, "%s has potential side effects; hoist it to a temporary variable: %v", kind, s.Start)
		return nil
	}
	var secondStart Expression
	if left == STRING {
		if s.InlineStart {
			secondStart = inlineIndexAssignVar(s.Start)
		}
		if secondStart == nil && s.duplicatedAssignIndex() != nil && !indexIsSimpleMath(s.Start) {
			kind := "string slice index"
			if s.Value != nil {
				kind = "string slice assignment index"
			}
			s.Start.YYp().Errorf(E2020, "%s has potential side effects; hoist it to a temporary variable: %v", kind, s.Start)
			return nil
		}
	}

	switch {
	case left == LIST && right == LIST:
		// s.name[...] = []value
		return &Binop{
			yy:   s.yy,
			Op:   '=',
			Left: s.LHS,
			Right: &Call{
				yy:     s.yy,
				Return: LIST,
				Name:   "llListReplaceList",
				Parameters: []Expression{
					dupForSlot(s.LHS),
					s.Value,
					s.Start,
					dupSliceStop(s),
				},
			},
		}
	case left == LIST && right != 0:
		// s.name[...] = value
		return &Binop{
			yy:   s.yy,
			Op:   '=',
			Left: s.LHS,
			Right: &Call{
				yy:     s.yy,
				Return: LIST,
				Name:   "llListReplaceList",
				Parameters: []Expression{
					dupForSlot(s.LHS),
					&List{
						yy:    s.yy,
						Exprs: []Expression{s.Value},
					},
					s.Start,
					dupSliceStop(s),
				},
			},
		}
	case left == LIST:
		var name string
		var ret KeyWord
		switch s.RType {
		case LIST:
			name = "llList2List"
			ret = LIST
		case STRING:
			name = "llList2String"
			ret = STRING
		case INTEGER:
			name = "llList2Integer"
			ret = INTEGER
		case FLOAT:
			name = "llList2Float"
			ret = FLOAT
		case QUATERNION:
			name = "llList2Rot"
			ret = QUATERNION
		case VECTOR:
			name = "llList2Vector"
			ret = VECTOR
		case LLKEY:
			name = "llList2Key"
			ret = LLKEY
		default:
			s.yy.Errorf(E2018, "invalid member assignment: %v", s.RType)
		}
		c := &Call{
			yy:     s.yy,
			Return: ret,
			Name:   name,
			Parameters: []Expression{
				s.LHS,
				s.Start,
			},
		}
		if s.RType == LIST {
			c.Parameters = append(c.Parameters, dupSliceStop(s))
		} else if s.Stop != s.Start && !s.HoistedIndex {
			s.Stop.YYp().Errorf(E2019, "only a single index value allowed %v[%v:%v]", s.LHS, s.Start, s.Stop)
		}
		return c
	case left == STRING && right != 0:
		if v, ok := s.Value.(*StringConstant); ok && v.Val == "" {
			// This is a straight delete.
			return &Binop{
				yy:   s.yy,
				Op:   '=',
				Left: s.LHS,
				Right: &Call{
					yy:     s.yy,
					Return: STRING,
					Name:   "llDeleteSubString",
					Parameters: []Expression{
						dupForSlot(s.LHS),
						s.Start,
						dupSliceStop(s),
					},
				},
			}
		}
		// Now we are replacing part of a string, so we want:
		//
		// s = llInsertString(llDeleteSubString(s, b, e), pos, value)
		//
		// b (s.Start) is duplicated.  HoistSliceAssignIndices captures a
		// side-effecting start index into a temp earlier in Translate (either
		// a statement before anchor, or `(__v = idx)` inline in Start when the
		// slice lives in a repeating loop header); any unhoisted non-simple-math
		// index was already rejected by the E2020 guard above.  A pure
		// simple-math index is left duplicated -- harmless.
		if secondStart == nil {
			// A CLONE, not the same node again: sharing one Node
			// between two AST slots means a later pass that rewrites
			// the expression through Parent() patches only the slot
			// the parent pointer names and leaves the other stale.
			// That emitted a reference to an index temp in one slot
			// and the original expression in the other, which SL
			// rejects ("Name not defined within scope").  Duplicating
			// the VALUE is already safe here -- indexIsSimpleMath
			// above guarantees the index has no side effects.
			secondStart = s.Start.Clone().(Expression)
		}
		// llInsertString clamps any negative position to 0 rather than
		// indexing from the end of the string like llDeleteSubString does.
		// When Start is known non-negative, pass it directly; when known
		// negative, add llStringLength(s); when dynamic, add
		// (start < 0) * llStringLength(s) so negative indices resolve from
		// the end of the original string.
		insertPos := secondStart
		mkStrLen := func() *Call {
			return &Call{
				yy:         s.yy,
				Return:     INTEGER,
				Name:       "llStringLength",
				Parameters: []Expression{dupForSlot(s.LHS)},
			}
		}
		if ic, ok := constEval(secondStart).(*IntConstant); ok {
			if ic.Val < 0 {
				insertPos = &Binop{
					yy:    s.yy,
					Op:    '+',
					Left:  mkStrLen(),
					Right: secondStart,
				}
			}
		} else {
			insertPos = &Binop{
				yy:   s.yy,
				Op:   '+',
				Left: secondStart,
				Right: &Binop{
					yy: s.yy,
					Op: '*',
					Left: &CompoundExpression{
						yy: s.yy,
						Expr: &Binop{
							yy:    s.yy,
							Op:    '<',
							Left:  secondStart.Clone().(Expression),
							Right: &IntConstant{yy: s.yy, Val: 0},
						},
					},
					Right: mkStrLen(),
				},
			}
		}
		return &Binop{
			yy:   s.yy,
			Op:   '=',
			Left: s.LHS,
			Right: &Call{
				yy:     s.yy,
				Return: STRING,
				Name:   "llInsertString",
				Parameters: []Expression{
					&Call{
						yy:     s.yy,
						Return: STRING,
						Name:   "llDeleteSubString",
						Parameters: []Expression{
							dupForSlot(s.LHS),
							s.Start,
							dupSliceStop(s),
						},
					},
					insertPos,
					s.Value,
				},
			},
		}
	case left == STRING:
		// the string s.name[...]
		return &Call{
			yy:     s.yy,
			Return: STRING,
			Name:   "llGetSubString",
			Parameters: []Expression{
				s.LHS,
				s.Start,
				dupSliceStop(s),
			},
		}
	default:
		s.yy.Errorf(E2021, "unexpected slice combination of %v and %v", left, right)
		return nil
	}
}
func (s *Slice) String() string {
	// The comment form below is a marker for a slice that survived ExpandSlices,
	// which should not happen and which the emitter has no expression for.  It
	// is the wrong answer for --pp, where NOTHING has been expanded and every
	// slice is still here: `s[0] != "0"` came out as `/* s[0] */ != "0"`, which
	// is a syntax error, and that single node accounted for more --pp failures
	// than every empty String() put together.
	//
	// All four spellings the grammar accepts round-trip through these two
	// branches.  `a[i]` is the SAME node in Start and Stop (see grammar.y's
	// slice rules, which rely on that pointer identity), so it is not mistaken
	// for a range; the open-ended forms are synthesized at parse time as
	// `[a:-1]` and `[0:b]`, so printing the bounds gives back a tree identical
	// to the one the open form built.
	if ppSourceForm(s) {
		idx := fmt.Sprintf("%v", s.Start)
		if s.Start != s.Stop {
			idx = fmt.Sprintf("%v:%v", s.Start, s.Stop)
		}
		// Only four things may carry a slice unparenthesized (grammar.y: a
		// name, a call, a stencil member, a string literal).  Anything else got
		// here through `'(' expression ')' slice` -- `([a, b, c])[:n]` is the
		// case in the corpus -- and the parentheses are part of the syntax, not
		// decoration: without them the emitted text is `[a, b, c][:n]`, which
		// does not parse.
		lhs := fmt.Sprintf("%v", s.LHS)
		switch s.LHS.(type) {
		case *LValue, *Call, *StringConstant, *StructFieldRef:
		default:
			lhs = "(" + lhs + ")"
		}
		if s.Value == nil {
			return fmt.Sprintf("%s[%s]", lhs, idx)
		}
		l := layoutOf(s)
		return fmt.Sprintf("%s[%s]%s=%s%v", lhs, idx, l.space, l.space, s.Value)
	}
	if s.Start == s.Stop {
		return fmt.Sprintf("/* %v[%v] */", s.LHS, s.Start)
	}
	return fmt.Sprintf("/* %v[%v:%v] */", s.LHS, s.Start, s.Stop)
}

type State struct {
	// WalkCount is how many walks have reached this node; see WalkCounter.
	// Per-node, it says WHICH subtrees the pipeline traverses repeatedly
	// (elslc --walks).  Excluded from Clone and Compare, as Script's is.
	WalkCount int

	parent     Node
	yy         yySymType
	Provenance []Provenance
	Name       string
	Events     *Events
}

func (*State) GetType() KeyWord   { return 0 }
func (s *State) TreeData() string { return fmt.Sprintf(" (%s)", s.Name) }
func (s *State) String() string {
	var b strings.Builder
	l := layoutOf(s)
	walks := stateWalkNote(l, s) // #pragma show-walks-inline; "" otherwise
	if s.Name == "default" {
		fmt.Fprintf(&b, "default%s{%s%s"+l.newline, l.space, walks, s.ProvComment())
	} else {
		fmt.Fprintf(&b, "state %v%s{%s%s"+l.newline, s.Name, l.space, walks, s.ProvComment())
	}
	for _, e := range s.Events.Events {
		fmt.Fprintf(&b, "%v", l.indented(e))
	}
	fmt.Fprint(&b, "}"+s.ProvComment()+l.newline)
	return b.String()
}

type StatementList struct {
	parent     Node
	yy         yySymType
	Statements []Statement
}

func (s *StatementList) String() string {
	var b strings.Builder
	for _, s := range s.Statements {
		fmt.Fprintf(&b, "%v", s)
	}
	return b.String()
}
func (s *StatementList) variableStatus(uid UniqueID) VStatus {
	for _, s := range s.Statements {
		if ss := s.VariableStatus(uid); ss != VIgnored {
			return ss
		}
	}
	return VIgnored
}

type States struct {
	parent Node
	yy     yySymType
	States []*State
}

func (s *States) Skip() bool { return s == nil }
func (s *States) String() string {
	var parts []string
	for _, w := range s.States {
		parts = append(parts, fmt.Sprintf("%v", w))
	}
	return strings.Join(parts, ""+layoutOf(s).newline)
}

// KeyWord does not have its Walk or Replace methods automatically created.
type StringConstant struct {
	parent Node
	yy     yySymType
	Val    string
	Text   string // source spelling, QUOTES INCLUDED (`` `t` ``, `"a\tb"`); see sourceText
}

func (*StringConstant) GetType() KeyWord { return STRING }
func (s *StringConstant) Binop(op KeyWord, e Expression) Expression {
	es, ok := e.(*StringConstant)
	if !ok {
		// Only two literals concatenate.  There used to be a second arm here
		// (P1 item 9) that turned `"a" + ("b" + expr)` into `"ab" + expr` by
		// REWRITING the right operand in place -- `es.Val = s.Val + es.Val;
		// bo.Left = es; return bo` -- inside a method whose whole contract is
		// to evaluate and return a fresh node.  It was deleted as dead code
		// (see binopnomutate_test.go for the reachability measurement and
		// Documentation/OptimizerSafety.md section 29 for why re-adding it in
		// this shape would be unsafe): the only caller is binop(), which asks
		// for a fold from three sites, and none of them can present a bare
		// `*Binop` here.  `+` is %left and no grammar production builds a
		// `*Binop` with Op '+' except the `expression '+' expression` rule
		// itself, so a right-nested `+` is always parenthesised and arrives as
		// a *CompoundExpression; constEval's and mathBinop's fold sites both
		// gate on isConstant(right), which has no *Binop arm.
		//
		// No optimization went with it, because it never performed one:
		// `"a" + ("b" + x)` emits unchanged with the optimizer on, before and
		// after the deletion.  mathBinop's mirror rule -- `(x + "a") + "b"` ->
		// `x + "ab"` -- is the one that actually fires, and the A + (B + C)
		// left-rotations in mathBinop and tightenListChains are LIST-only.  If
		// the string rotation is ever wanted it belongs there, as a Replace
		// with fresh nodes, and it is a new optimization with its own bytes to
		// measure rather than a relocation.
		return nil
	}
	switch op {
	case '+':
		return &StringConstant{yy: s.yy, Val: s.Val + es.Val}
	case EQ:
		v := int32(0)
		if decodeLSLString(s.Val) == decodeLSLString(es.Val) {
			v = 1
		}
		return &IntConstant{yy: s.yy, Val: v}
	}
	return nil
}

func (s *StringConstant) TreeData() string {
	return fmt.Sprintf(" (%v)", s.String())
}

func (s *StringConstant) String() string {
	// Text carries the quotes, so it is a drop-in for the whole expression
	// below and not just for Val: a backquoted literal stays backquoted, an
	// escape stays unexpanded, and a raw tab stays a raw tab.  That last one
	// un-accepts, FOR --pp ONLY, the permanent loss recorded in
	// script/plans/p1-faithful-ast.md section 8 and in LOCAL/open/P2.md.
	if t, ok := sourceText(s.Text); ok {
		return t
	}
	r := strings.ReplaceAll(`"`+s.Val+`"`, "\n", `\n`)
	return strings.ReplaceAll(r, "\t", `\t`)
}

type StringLiteral struct {
	parent Node
	yy     yySymType
	Val    string
}

func (*StringLiteral) GetType() KeyWord { return STRING }
func (s *StringLiteral) String() string { return s.Val }

type Switch struct {
	parent  Node
	yy      yySymType
	Cases   []*Case
	Default *Case
	Expr    Expression
	Mode    int32
}

func (s *Switch) amStatement() {}

// Expand lowers a $switch/$ifSwitch/$returnSwitch to plain LSL: an if/else-if
// chain for $switch, independent ifs for the other two.
//
// It does NOT touch $break.  A $switch is a GO-STYLE switch -- there is no
// fallthrough, so only the first matching case runs and a $break at the end of a
// case would be redundant with the end of the case.  $break and $continue
// therefore apply to the immediately enclosing LOOP and never to a switch
// (BNF.md 5.4); capturing $break here would buy only the ability to skip the
// rest of a case, which an `if` already expresses, and would cost the ability to
// leave the enclosing loop from inside a switch, which eLSL has no labelled
// break to say any other way.
//
// Nothing has to be done to get that.  ExpandSwitchAndSlice runs before
// FixBreaks, so by the time a $break is looked at, the switch around it is an
// If/Block like any other and FixBreaks' climb to the innermost *For/*Do/*While
// passes straight through it.  With no loop to find it reports E4040, which is
// the right refusal: eLSL has nowhere for that $break to go.
//
// What it does do is MARK those $breaks (markCaseBreaks), which changes no
// binding and only lets FixBreaks say "$switch" in a message about one.
func (s *Switch) Expand() Statement {
	if len(s.Cases) == 0 && s.Default == nil {
		return nil
	}
	s.markCaseBreaks()
	if s.Mode == ISWITCH && s.Default != nil {
		s.Default.yy.Errorf(E2022, "default statement in ifSwitch")
	}
	if len(s.Cases) == 0 {
		return s.Default.AsBlock(s.Mode)
	}
	var expr Expression
	var vd *VariableDecl

	b := &Block{
		yy: s.yy,
	}

	for {
		ce, ok := s.Expr.(*CompoundExpression)
		if !ok || hasSideEffect(s.Expr) {
			break
		}
		s.Expr = ce.Expr
	}

	switch t := s.Expr.(type) {
	case nil:
		expr = nil
	case *LValue:
		expr = t
	case *IntConstant, *FloatConstant:
		expr = t
	default:
		vd = &VariableDecl{
			yy:    s.Expr.YY(),
			Type:  s.Expr.GetType(),
			Name:  "__sw__",
			Value: s.Expr,
		}
		if vd.yy.lex == nil {
			panic("nil lex")
		}
		src := b.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)
		expr = &LValue{
			yy:     vd.yy,
			Type:   vd.Type,
			Name:   vd.Name,
			Source: src,
		}
		b.Statements = append(b.Statements, &AStatement{
			yy:   vd.yy,
			Node: vd,
		})

	}

	switch s.Mode {
	case ISWITCH:
		for _, c := range s.Cases {
			b.Statements = append(b.Statements, &If{
				yy:   c.yy,
				Expr: c.ExpandWith(expr, E7032),
				Body: c.AsBlock(s.Mode),
			})
		}
	case RSWITCH:
		for _, c := range s.Cases {
			b.Statements = append(b.Statements, &If{
				yy:   c.yy,
				Expr: c.ExpandWith(expr, E7033),
				Body: c.AsBlock(s.Mode),
			})
		}
		if s.Default != nil {
			b.Statements = append(b.Statements, s.Default.AsBlock(s.Mode))
		}
	default:
		var fif, lif *If
		for _, c := range s.Cases {
			nif := &If{
				yy:   c.yy,
				Expr: c.ExpandWith(expr, E7034),
				Body: c.AsBlock(s.Mode),
			}
			if fif == nil {
				fif = nif
				lif = nif
			} else {
				// Chain directly, not through a Block: a switch IS an
				// else-if chain, and saying so in the tree is what lets it
				// print as one.  Wrapping each arm in a Block asks the
				// printer to emit `else { if ... }` -- correct, but a
				// pyramid one level deeper per case.
				lif.Else = nif
				lif = nif
			}
		}
		if s.Default != nil {
			lif.Else = s.Default.AsBlock(s.Mode)
		}
		b.Statements = append(b.Statements, fif)
	}
	reparent(s.Parent().Parent())
	return b
}

// markCaseBreaks sets Break.CaseOf on every $break this switch lowers PAST --
// one written in a case (or default) body, which is the C idiom and the shape a
// C programmer expects to end the case.  It rewrites nothing; the mark is read
// only by FixBreaks, to name the switch in E4040's remedy or in W9208.
//
// The walk STOPS at a nested for/do/while, and that stop is the whole rule: a
// $break inside a loop inside a case belongs to that loop, is neither a mistake
// nor a surprise, and must not be marked or it would be warned about.  This is
// the same stop the deleted retargetBreaks made, for the same reason -- see
// OptimizerSafety.md, "The lowering does not touch $break or $continue".
//
// A nested $switch needs no stop.  ExpandSwitchAndSlice walks DepthFirst, so an
// inner switch is already an If/Block by the time the outer one gets here and
// its case breaks are already marked.  An already-marked $break keeps the name
// it has, so the INNERMOST switch is the one named -- that is the case the
// $break appears to end, and the keyword the author is looking at.
func (s *Switch) markCaseBreaks() {
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *For, *Do, *While:
			return false
		case *Break:
			if t.CaseOf == "" {
				t.CaseOf = s.keyword()
			}
		}
		return true
	})
}

// keyword spells this switch's mode the way the source did, for a message that
// has to name it.  A $ifSwitch author told that "$switch" does something is
// being pointed at a keyword they did not write, which is the misdirection C65
// is about in the first place.
func (s *Switch) keyword() string {
	switch s.Mode {
	case ISWITCH:
		return "$ifSwitch"
	case RSWITCH:
		return "$returnSwitch"
	}
	return "$switch"
}

// String prints the whole $switch.  Under --pp nothing has been lowered, so the
// arms are still in Cases in source order -- Default is filled by Expand and is
// still nil here, and a `$default:` arm is one of the Cases with isDefault set.
func (s *Switch) String() string {
	if !ppSourceForm(s) {
		return "Switch statement was found"
	}
	l := layoutOf(s)
	var b strings.Builder
	if s.Expr != nil {
		fmt.Fprintf(&b, "%s%s(%v)%s{"+l.newline, s.keyword(), l.space, s.Expr, l.space)
	} else {
		fmt.Fprintf(&b, "%s%s{"+l.newline, s.keyword(), l.space)
	}
	for _, c := range s.Cases {
		fmt.Fprintf(&b, "%v", c)
	}
	if s.Default != nil {
		fmt.Fprintf(&b, "%v", s.Default)
	}
	fmt.Fprint(&b, "}"+l.newline)
	return b.String()
}

type SwitchState struct {
	parent     Node
	yy         yySymType
	Provenance []Provenance
	Name       string
}

func (*SwitchState) amStatement()       {}
func (s *SwitchState) TreeData() string { return fmt.Sprintf(" (%s)", s.Name) }
func (s *SwitchState) String() string {
	return fmt.Sprintf("state %s;%s"+layoutOf(s).newline, s.Name, s.ProvComment())
}

type Typecast struct {
	parent Node
	yy     yySymType
	Type   KeyWord
	Value  Expression
}

func (t *Typecast) GetType() KeyWord { return t.Type }
func (t *Typecast) String() string {
	s := t.Value.String()
	// An inlined parameter prints as its argument, so the argument decides
	// whether parentheses are needed.
	value := t.Value
	for {
		lv, ok := value.(*LValue)
		if !ok || lv.Expr == nil {
			break
		}
		value = lv.Expr
	}
	switch value.(type) {
	case NumericConstant:
		// Some NumericConstants emit as a cast expression: a NaN, which has no
		// literal spelling, is `(float)"nan"`.  `(list)(float)"nan"` is a syntax
		// error in SL because two consecutive cast tokens are not valid.  Wrap
		// with parens in that case.  (An infinity used to need this too, and
		// stopped when it started printing as the literal 1e3000 -- C46.)
		if s != "" && s[0] == '(' {
			return fmt.Sprintf("(%v)(%v)", t.Type, s)
		}
		return fmt.Sprintf("(%v)%v", t.Type, s)
	case *LValue, *StringConstant, *Call, *CompoundExpression:
		return fmt.Sprintf("(%v)%v", t.Type, s)
	default:
		return fmt.Sprintf("(%v)(%v)", t.Type, s)
	}
}
func (t *Typecast) variableStatus(uid UniqueID) VStatus {
	return t.Value.VariableStatus(uid)
}

type Variable struct {
	parent     Node
	yy         yySymType
	Type       KeyWord
	Name       string
	Source     *Source
	Elided     bool
	StructName string // non-empty when this param is a struct-backed list
	IsArray    bool   // true when declared as $struct T []name
}

func (v *Variable) Elide(e bool)     { v.Elided = e }
func (v *Variable) IsElided() bool   { return v.Elided }
func (v *Variable) GetName() string  { return v.Name }
func (v *Variable) GetType() KeyWord { return v.Type }
func (v *Variable) TreeData() string { return fmt.Sprintf(" (%s)", v.Name) }
func (v *Variable) String() string {
	// A $struct parameter is a LIST that remembers its struct type only in
	// StructName, as a struct-backed VariableDecl does, and --pp does not run
	// the ExpandStructs that makes `list p` correct: printed that way, `p.X`
	// in the body no longer re-parses (CodeReview G2.13).
	if v.StructName != "" && ppSourceForm(v) {
		if v.IsArray {
			return fmt.Sprintf("$struct %s []%s", v.StructName, v.Name)
		}
		return fmt.Sprintf("$struct %s %s", v.StructName, v.Name)
	}
	return fmt.Sprintf("%v %v", v.Type, v.Name)
}

type VariableDecl struct {
	parent     Node
	yy         yySymType
	Provenance []Provenance
	Type       KeyWord
	Name       string
	Source     *Source
	Value      Expression
	Elided     bool
	StructName string // non-empty when this var is a struct-backed list
	IsArray    bool   // true when declared as struct N []v
	IsPointer  bool   // true when declared as struct N *v (pointer-style, init = [])
	// StructArrayInit records that the initializer was written in the braced
	// array form, `= { {F:V}, {F:V} }`, rather than as an expression.  Both
	// build a *List of struct literals, so nothing in the VALUE distinguishes
	// them, and only the spelling that was written re-parses: `{...}` is not an
	// expression and `[...]` is not a struct_array_init.
	StructArrayInit bool
}

func (v *VariableDecl) Elide(e bool)     { v.Elided = e }
func (v *VariableDecl) IsElided() bool   { return v.Elided }
func (v *VariableDecl) GetType() KeyWord { return v.Type }
func (v *VariableDecl) Skip() bool       { return v.Name == "" }
func (*VariableDecl) amStatement()       {}
func (v *VariableDecl) GetName() string  { return v.Name }
func (v *VariableDecl) TreeData() string {
	return fmt.Sprintf(" (%v %v)", v.Type, v.Name)
}
func (v *VariableDecl) String() string {
	l := layoutOf(v)
	if v.Name != "" && v.Type == 0 && v.Value != nil && ppSourceForm(v) {
		// The type-inferring declaration, `name := expr;` -- the grammar builds
		// a VariableDecl with no Type and lets a later pass work it out.  The
		// ordinary form prints a KeyWord of 0, which renders as `void`, and
		// `void name = ...;` is not a declaration in any dialect.
		//
		// `:=` and not `=`: the operator is what DECLARES.  Printed as `=` the
		// line re-parses as an assignment to a name nothing declared, which is
		// how this was found (E1005: r4: undefined).
		return fmt.Sprintf("%v%s:=%s%v;%s"+l.newline,
			emitNameIn(v, v.Name), l.space, l.space, v.Value, v.ProvComment())
	}
	if v.Name != "" && v.StructName != "" && ppSourceForm(v) {
		// A struct-backed variable is a LIST by the time it is declared -- the
		// grammar builds `Type: LIST` and remembers the struct type only in
		// StructName -- so the ordinary form above prints `list it;` and loses
		// the type the author declared.  ExpandStructs is what makes that
		// correct, and it runs in Translate, which --pp does not.
		decl := "$struct " + v.StructName + " "
		switch {
		case v.IsPointer:
			decl += "*"
		case v.IsArray:
			decl += "[]"
		}
		decl += v.Name
		if v.Value == nil {
			return fmt.Sprintf("%s;%s"+l.newline, decl, v.ProvComment())
		}
		if v.StructArrayInit {
			if list, ok := v.Value.(*List); ok {
				return fmt.Sprintf("%s%s=%s{%s};%s"+l.newline,
					decl, l.space, l.space, list.exprsString(l), v.ProvComment())
			}
		}
		return fmt.Sprintf("%s%s=%s%v;%s"+l.newline, decl, l.space, l.space, v.Value, v.ProvComment())
	}
	switch {
	case v.Name == "":
		return ""
	case v.Value != nil:
		return fmt.Sprintf("%v %v%s=%s%v;%s"+l.newline, v.Type, emitNameIn(v, v.Name), l.space, l.space, v.Value, v.ProvComment())
	default:
		return fmt.Sprintf("%v %v;%s"+l.newline, v.Type, emitNameIn(v, v.Name), v.ProvComment())
	}
}
func (v *VariableDecl) variableStatus(uid UniqueID) VStatus {
	// We can ignore our own declaration.
	if v.Source != nil && v.Source.Uid == uid {
		return VIgnored
	}
	if v.Value == nil {
		return VIgnored
	}
	return v.Value.VariableStatus(uid)
}

type Vector struct {
	parent Node
	yy     yySymType
	X      Expression
	Y      Expression
	Z      Expression
}

func (*Vector) GetType() KeyWord { return VECTOR }
func (v *Vector) Binop(op KeyWord, e Expression) Expression {
	if !isConstant(e) || !isConstant(v) {
		return nil
	}
	switch t := e.(type) {
	case *IntConstant, *FloatConstant:
		// Only vector * scalar and vector / scalar are valid LSL; vector +/-/%
		// scalar are not (real SL rejects them).  Fold only the allowed combos so
		// a constant `<..> + 2` is not silently computed component-wise before
		// BasicChecks can reject it (the same fold-before-check hazard fixed for
		// Quaternion.Binop).
		if allowedOps[[3]KeyWord{op, VECTOR, t.GetType()}] == 0 {
			return nil
		}
		if op == '/' {
			// SL divides a vector by multiplying it by the float32
			// reciprocal (A-F3), not component by component.  The divisor
			// is the narrowed value of the scalar; a zero one is a Math
			// Error at run time, which the unfolded form keeps.
			f := float32(t.(NumericConstant).Float().Val)
			if f == 0 {
				return nil
			}
			r := &FloatConstant{yy: t.YY(), Val: float64(lslmath.VectorDivisor(f))}
			return foldedVector(t.YY(),
				foldComponent(v.X, '*', r),
				foldComponent(v.Y, '*', r),
				foldComponent(v.Z, '*', r))
		}
		return foldedVector(t.YY(),
			foldComponent(v.X, op, t),
			foldComponent(v.Y, op, t),
			foldComponent(v.Z, op, t))
	case *Vector:
		switch op {
		case EQ:
			r := &IntConstant{yy: t.YY(), Val: 1}
			eq := constEval(&Binop{
				Op:    EQ,
				Left:  t.X,
				Right: v.X,
			})
			if ic, ok := eq.(*IntConstant); !ok || ic.Val != 1 {
				r.Val = 0
			}
			eq = constEval(&Binop{
				Op:    EQ,
				Left:  t.Y,
				Right: v.Y,
			})
			if ic, ok := eq.(*IntConstant); !ok || ic.Val != 1 {
				r.Val = 0
			}
			eq = constEval(&Binop{
				Op:    EQ,
				Left:  t.Z,
				Right: v.Z,
			})
			if ic, ok := eq.(*IntConstant); !ok || ic.Val != 1 {
				r.Val = 0
			}
			return r
		case '+', '-':
			return foldedVector(t.YY(),
				foldComponent(v.X, op, t.X),
				foldComponent(v.Y, op, t.Y),
				foldComponent(v.Z, op, t.Z))
		}
	}
	return nil
}
func (v *Vector) String() string {
	sp := layoutOf(v).space
	return fmt.Sprintf("<%v,%s%v,%s%v>", v.X, sp, v.Y, sp, v.Z)
}
func (v *Vector) variableStatus(uid UniqueID) VStatus {
	if s := v.X.VariableStatus(uid); s != VIgnored {
		return s
	}
	if s := v.Y.VariableStatus(uid); s != VIgnored {
		return s
	}
	return v.Z.VariableStatus(uid)
}

// Stencil is a "$stencil NAME(formals) { body }" declaration: a named,
// parameterized bundle of top-level declarations stamped out once per
// instance at compile time (Documentation/Stencil-Design.md).  The body is
// ordinary parsed LSL whose per-instance symbols carry the leading-dot
// marker (".Chan"); it is never emitted or type-checked directly --
// ExpandStencils clones it per instantiation and only the stamped clones
// flow through the pipeline.  EmptyWalk keeps generic passes out of the
// unstamped body.
type Stencil struct {
	parent  Node
	yy      yySymType
	Name    string
	Formals []*StencilFormal
	Body    *GlobalList
}

func (*Stencil) EmptyWalk()        {}
func (s *Stencil) GetName() string { return s.Name }
func (*Stencil) GetType() KeyWord  { return 0 }

// String prints the whole declaration, formals and body.  The body is a
// *GlobalList of ordinary declarations, so it prints itself -- the nesting costs
// nothing here BECAUSE it is done by rendering, not by walking: Stencil,
// StencilFormal and StencilInstantiation are EmptyWalk nodes whose generated
// Walk visits nothing at all, so a pass that tried to reach in with a walk would
// see an empty stencil (see ClearSourceText, which was bitten by exactly that).
//
// The dotted member names inside are printed as the author wrote them; see
// emitNameIn for why the LSL respelling is off under --pp.
func (s *Stencil) String() string {
	if !ppSourceForm(s) {
		return ""
	}
	l := layoutOf(s)
	var b strings.Builder
	fmt.Fprintf(&b, "$stencil %s(", s.Name)
	for i, f := range s.Formals {
		if i != 0 {
			fmt.Fprintf(&b, ",%s", l.space)
		}
		fmt.Fprintf(&b, "%v", f)
	}
	if s.Body == nil || len(s.Body.Globals) == 0 {
		fmt.Fprintf(&b, ")%s{}"+l.newline, l.space)
		return b.String()
	}
	fmt.Fprintf(&b, ")%s{"+l.newline+"%s}"+l.newline, l.space, l.indented(s.Body))
	return b.String()
}
func (s *Stencil) TreeData() string { return fmt.Sprintf(" (%s)", s.Name) }

// StencilFormal is one constant formal of a $stencil declaration
// ("integer .base = 0x80000"): a per-instance constant member whose value
// is bound at instantiation.  Name keeps the marker form (".base").
type StencilFormal struct {
	parent  Node
	yy      yySymType
	Name    string
	Type    KeyWord
	Default Expression // nil when the formal has no default
}

func (*StencilFormal) EmptyWalk()       {}
func (*StencilFormal) GetType() KeyWord { return 0 }
func (f *StencilFormal) String() string {
	if !ppSourceForm(f) {
		return ""
	}
	if f.Default == nil {
		return fmt.Sprintf("%v %s", f.Type, f.Name)
	}
	l := layoutOf(f)
	return fmt.Sprintf("%v %s%s=%s%v", f.Type, f.Name, l.space, l.space, f.Default)
}
func (f *StencilFormal) TreeData() string { return fmt.Sprintf(" (%s %v)", f.Name, f.Type) }

// StencilInstantiation is a "stencilName(Instance, args...);" statement at
// global scope: it declares Instance by stamping one copy of the named
// stencil, with args bound to the stencil's const formals.
type StencilInstantiation struct {
	parent  Node
	yy      yySymType
	Stencil string    // the $stencil declaration's name
	Name    string    // the instance name being declared
	Args    *ExprList // constant arguments for the const formals; may be nil
}

func (*StencilInstantiation) EmptyWalk()        {}
func (n *StencilInstantiation) GetName() string { return n.Name }
func (*StencilInstantiation) GetType() KeyWord  { return 0 }
func (n *StencilInstantiation) String() string {
	if !ppSourceForm(n) {
		return ""
	}
	l := layoutOf(n)
	if n.Args == nil {
		return fmt.Sprintf("%s(%s);"+l.newline, n.Stencil, n.Name)
	}
	return fmt.Sprintf("%s(%s,%s%v);"+l.newline, n.Stencil, n.Name, l.space, n.Args)
}
func (n *StencilInstantiation) TreeData() string { return fmt.Sprintf(" (%s %s)", n.Stencil, n.Name) }

// StructFieldDecl is one field in a $struct declaration.
// Using a proper Node type (with parent/yy) so the generator handles it correctly.
type StructFieldDecl struct {
	parent Node
	yy     yySymType
	Name   string
	Type   KeyWord
}

func (*StructFieldDecl) EmptyWalk()       {}
func (*StructFieldDecl) GetType() KeyWord { return 0 }

// String prints a field.  The two spellings are NOT the same order: the source
// is `name type` (grammar.y, struct_fields), while the form this has always
// returned is `type name`, which reads like a declaration and is what a
// diagnostic wants.  Only the source order re-parses, so --pp gets that one and
// everything else keeps the old text.
func (f *StructFieldDecl) String() string {
	if ppSourceForm(f) {
		return fmt.Sprintf("%s %v", f.Name, f.Type)
	}
	return fmt.Sprintf("%v %s", f.Type, f.Name)
}
func (f *StructFieldDecl) TreeData() string { return fmt.Sprintf(" (%s %v)", f.Name, f.Type) }

// Struct is a compile-time struct declaration.
// It appears in Script.Globals but emits nothing to generated LSL.
type Struct struct {
	parent Node
	yy     yySymType
	Name   string
	Fields []*StructFieldDecl
}

func (*Struct) EmptyWalk()        {}
func (*Struct) Skip() bool        { return false }
func (s *Struct) GetName() string { return s.Name }
func (*Struct) GetType() KeyWord  { return 0 }

// String prints `$struct NAME { <field> ... }`, one field per line, because the
// grammar separates fields with a newline and nothing else.
func (s *Struct) String() string {
	if !ppSourceForm(s) {
		return ""
	}
	l := layoutOf(s)
	var b strings.Builder
	fmt.Fprintf(&b, "$struct %s%s{"+l.newline, s.Name, l.space)
	for _, f := range s.Fields {
		fmt.Fprintf(&b, "%s%v"+l.newline, l.indent, f)
	}
	fmt.Fprint(&b, "}"+l.newline)
	return b.String()
}
func (s *Struct) TreeData() string { return fmt.Sprintf(" (%s)", s.Name) }

// StructLiteral is a "$struct NAME { Field: Value, ... }" expression.
// It is lowered into a concatenated list before code generation.
// Names uses *StringConstant so the generator can walk/clone them correctly.
type StructLiteral struct {
	parent     Node
	yy         yySymType
	StructName string            // struct type name
	Names      []*StringConstant // field names in user source order
	Values     []Expression      // corresponding initializer values
}

func (*StructLiteral) GetType() KeyWord { return 0 }
func (s *StructLiteral) String() string {
	var b strings.Builder
	// The SHORT form, `= {f: v, ...}`, leaves StructName empty -- the type comes
	// from the enclosing declaration -- and `$struct {` is not a spelling the
	// grammar accepts.  Emitting the braces alone is what re-parses.
	if s.StructName == "" && ppSourceForm(s) {
		fmt.Fprint(&b, "{")
	} else {
		fmt.Fprintf(&b, "$struct %s{", s.StructName)
	}
	for i, name := range s.Names {
		if i != 0 {
			fmt.Fprint(&b, ", ")
		}
		fmt.Fprintf(&b, "%s: %v", name.Val, s.Values[i])
	}
	fmt.Fprint(&b, "}")
	return b.String()
}

// StructFieldRef represents var.Field (singleton) or var[i].Field (array).
// It is lowered into an llList2X call (read) or llListReplaceList (write).
type StructFieldRef struct {
	parent     Node
	yy         yySymType
	Var        *LValue    // backing list variable
	Index      Expression // nil for singleton; integer expression for array
	Field      string
	StructName string // struct type name; resolved during ExpandStructs
}

func (s *StructFieldRef) GetType() KeyWord { return 0 } // resolved during ExpandStructs
func (s *StructFieldRef) String() string {
	if s.Index == nil {
		return fmt.Sprintf("%s.%s", s.Var, s.Field)
	}
	return fmt.Sprintf("%s[%v].%s", s.Var, s.Index, s.Field)
}

// StructFind represents "$find(arr, Field: value)": locates the first entry
// in the struct array arr whose Field equals value.  As an expression it
// yields the matched N-element entry slice (or [] if not found).  It is
// lowered during ExpandStructs into a call to a shared generated helper
// function.  Also used as the RHS of StructFindBind.
type StructFind struct {
	parent     Node
	yy         yySymType
	Array      *LValue    // struct array variable
	Field      string     // field name to match
	Value      Expression // value to search for
	StructName string     // struct type name; resolved at parse time
}

func (*StructFind) GetType() KeyWord { return LIST }
func (f *StructFind) String() string {
	return fmt.Sprintf("$find(%s, %s: %v)", f.Array, f.Field, f.Value)
}

// StructFindBind represents the two-target "idx, e = $find(arr, Field: value);"
// statement, binding the matched element's index and/or entry slice.  Either
// target may be nil (a "$_"/"_" discard).  Lowered during ExpandStructs into
// inline statements that call llListFindStrided exactly once.
type StructFindBind struct {
	parent      Node
	yy          yySymType
	IndexTarget *LValue // nil if discarded
	EntryTarget *LValue // nil if discarded
	Find        *StructFind
}

func (*StructFindBind) amStatement() {}
func (b *StructFindBind) String() string {
	idx := "$_"
	if b.IndexTarget != nil {
		idx = b.IndexTarget.String()
	}
	ent := "$_"
	if b.EntryTarget != nil {
		ent = b.EntryTarget.String()
	}
	return fmt.Sprintf("%s, %s = %v;"+layoutOf(b).newline, idx, ent, b.Find)
}

type While struct {
	parent        Node
	yy            yySymType
	Provenance    []Provenance
	Expr          Expression
	Body          Node
	Label         string
	ContinueLabel string
}

func (*While) amStatement() {}
func (w *While) String() string {
	var b strings.Builder
	l := layoutOf(w)
	// The braced body already ends in a newline, so the statement is terminated.
	prov := w.ProvComment()
	fmt.Fprintf(&b, "while%s(%v)%s%v", l.space, w.Expr, l.space,
		bracedBody(l, w.Body, prov, prov+l.newline))
	if w.Label != "" {
		fmt.Fprintf(&b, "@%s;%s"+l.newline, w.Label, w.ProvComment())
	}
	return b.String()
}

// The condition runs before the first pass through the body, so its status is
// exact; the body may run zero times, so everything it touches degrades to
// VReferenced.  See For.variableStatus for the miscompile the old "return the
// body's status" answer produced (C92).
func (w *While) variableStatus(uid UniqueID) VStatus {
	if s := w.Expr.VariableStatus(uid); s != VIgnored {
		return s
	}
	if w.Body.VariableStatus(uid) != VIgnored {
		return VReferenced
	}
	return VIgnored
}
