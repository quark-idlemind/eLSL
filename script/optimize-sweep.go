package script

import (
	"fmt"
	"io"
	"sort"
)

func (s *Script) CountVars() map[*Source]struct{} {
	defer s.TraceIn()()
	// Single walk that lazy-clears each Source the first time it is
	// encountered, then accumulates Read/Write/Refs across all visits.
	// Replaces the previous two-walk version (clear-then-count).
	srcs := map[*Source]struct{}{}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		g, ok := n.(getSource)
		if !ok {
			return true
		}
		src := g.getSource()
		if src == nil {
			return false
		}
		if _, seen := srcs[src]; !seen {
			src.Read = 0
			src.Write = 0
			src.Refs = nil
			srcs[src] = struct{}{}
		}
		loc := n.YY()
		lval := isLValue(n)
		src.Refs = append(src.Refs, Ref{
			File:   loc.file,
			Line:   loc.line,
			Column: loc.column,
			LValue: lval,
		})
		if v, ok := n.(*VariableDecl); ok {
			if v.Value != nil {
				src.Write++
			}
		} else if lval {
			src.Write++
			// A compound assignment whose VALUE is consumed also reads the
			// variable: `integer r = (p += 1);` uses p's old value, so a
			// store to p ahead of it is live (C103).
			if compoundValueRead(n) {
				src.Read++
			}
		} else {
			src.Read++
			// ++/-- also writes back to the variable.  Count the extra
			// write so that a variable modified by ++ or -- is not
			// mistaken for a write-once constant and incorrectly
			// propagated to its initial value.
			if lv, ok2 := n.(*LValue); ok2 {
				if p, ok3 := lv.Parent().(*Postfix); ok3 && (p.Op == INC_OP || p.Op == DEC_OP) {
					src.Write++
				} else if p, ok3 := lv.Parent().(*Prefix); ok3 && (p.Op == INC_OP || p.Op == DEC_OP) {
					src.Write++
				} else if pb, ok3 := lv.Parent().(*Binop); ok3 && pb.Op == '.' && pb.Left == Expression(lv) {
					// v in v.x -- check if the whole field expression is being incremented.
					if pp, ok4 := pb.Parent().(*Postfix); ok4 && (pp.Op == INC_OP || pp.Op == DEC_OP) {
						src.Write++
					} else if pp, ok4 := pb.Parent().(*Prefix); ok4 && (pp.Op == INC_OP || pp.Op == DEC_OP) {
						src.Write++
					}
				}
			}
		}
		return true
	})
	return srcs
}

// compoundValueRead reports whether n is the target of a compound assignment
// (`+=`, `*=`, ...) whose value is consumed -- `integer r = (p += 1);`,
// `say((string)(q += 1))` -- rather than being a statement of its own.
//
// CountVars counts the target of every assignment as a write and nothing
// else, which is right for `p += 1;`: the old value it reads goes only into
// p itself, so if nothing else reads p the whole chain of stores is dead.
// When the assignment's VALUE is used, the old value flows out to the reader,
// so it is a read of p.  Counting it only as a write let CheckVars see p as
// never read and drop the compound STATEMENT before it (`p *= 3;`), changing
// what the consumed assignment computed (C103).
//
// A field target counts the same way: `(v.x += 1)` reads v.x.  The test is
// conservative in one direction only -- anything other than a whole
// statement counts as consumed (a for-clause list, parentheses), which can
// only keep a store, never drop one.
func compoundValueRead(n Node) bool {
	lv, ok := n.(*LValue)
	if !ok {
		return false
	}
	cur := Node(lv)
	for {
		f, ok := cur.Parent().(*Binop)
		if !ok || f.Op != '.' || f.Left != cur {
			break
		}
		cur = f
	}
	b, ok := cur.Parent().(*Binop)
	if !ok || !assignment[b.Op] || b.Op == '=' || Node(b.Left) != cur {
		return false
	}
	_, isStmt := b.Parent().(*AStatement)
	return !isStmt
}

// lineKeyBias makes a line or column number non-negative before countKey
// renders it as fixed-width text.  The builtin table declares itself at a
// negative line, and as text "-3" sorts before "-20".  The addition is done in
// int64 so the bias cannot overflow a 32-bit int.
const lineKeyBias int64 = 1 << 31

// countKey is the total order DisplayCounts sorts its input by.  It is computed
// once per Source, before any comparison, so neither the dump's order nor which
// lines of DisplayCounts execute depends on the order Go hands back the keys of
// a map.
//
// That mattered: the comparator this replaced tested si.Node and sj.Node
// inline, so whether those two branches ran depended on where randomised map
// iteration happened to place the one Source that has no Node.  The block was
// covered on some runs and not others, which moved the project's uncovered
// count by one between identical runs of the same commit (T12).
//
// The order encoded here is the old comparator's: sources that have a Node come
// first, ordered by file, then by name, then by declaration line; sources
// without one go last.  The fields after that are tie-breaks the old comparator
// did not have.  They decide nothing a reader can see -- two sources that agree
// on file, name and line print adjacent either way -- and exist only so that no
// two keys can compare equal and be left in map order.
func countKey(src *Source) string {
	// Rank 1 sorts after rank 0, which is where the old comparator's two nil
	// guards put a Source with no Node: at the end, under its own "// File
	// nil:" header.
	rank, file, line, column := 1, "", 0, 0
	if src.Node != nil {
		yy := src.Node.YY()
		rank, file, line, column = 0, yy.file, yy.line, yy.column
	}
	return fmt.Sprintf("%d\x00%s\x00%s\x00%010d\x00%010d\x00%s\x00%s\x00%v",
		rank, file, src.Name, int64(line)+lineKeyBias, int64(column)+lineKeyBias,
		src.Uid.Scope, src.Uid.Name, src.Uid.Param)
}

func DisplayCounts(w io.Writer, srcs map[*Source]struct{}) {
	type keyed struct {
		src *Source
		key string
	}
	srcList := make([]keyed, 0, len(srcs))
	for src := range srcs {
		srcList = append(srcList, keyed{src, countKey(src)})
	}
	sort.Slice(srcList, func(i, j int) bool {
		return srcList[i].key < srcList[j].key
	})

	lastfile := "\000"
	for _, ks := range srcList {
		src := ks.src
		var ref yySymType
		ref.file = "nil"
		var annotate string

		// No name means we are most likely a parameter to
		// a call.  Probably should look at all the locations
		// that assing a new source.
		if src.Name == "" {
			continue
		}
		if src.Node != nil {
			ref = src.Node.YY()
			switch src.Node.(type) {
			case *Function:
				annotate = "()"
			}
		}
		if ref.file != lastfile {
			if lastfile != "\000" {
				fmt.Fprintln(w, "//")
			}
			lastfile = ref.file
			if ref.file != "~" {
				fmt.Fprintf(w, "// File %s:\n", ref.file)
			} else {
				fmt.Fprintf(w, "// Builtins:\n")
			}
		}
		if ref.line < 0 {
			fmt.Fprintf(w, "//     %-8v %s%s [%d,%d]", src.Type, src.Name, annotate, src.Write, src.Read)
		} else {
			fmt.Fprintf(w, "// %3d %-8v %s%s [%d,%d]", ref.line, src.Type, src.Name, annotate, src.Write, src.Read)
		}
		for _, r := range src.Refs {
			var file string
			if r.File != lastfile {
				file = r.File + ":"
			}
			if r.LValue {
				fmt.Fprintf(w, " &%s%d", file, r.Line)
			} else {
				fmt.Fprintf(w, " %s%d", file, r.Line)
			}
		}
		fmt.Fprintln(w)
	}
}

func removeIdentifier(n Node, s *Source) {
	for p := n.Parent(); p != nil; p = p.Parent() {
		b, ok := p.(*Block)
		if !ok {
			continue
		}
		if b.yy.scope.Identifiers[s.Name] == s {
			delete(b.yy.scope.Identifiers, s.Name)
		}
	}
}

// isReached reports whether n has been marked reached in the current
// reachEpoch.  Mark is per-pass; the global lex.reachEpoch counter is
// incremented at the start of Sweep / WalkStates so all previously-set
// 'reached' values are automatically stale on entry.
func isReached(n Node) bool {
	yy := n.YYp()
	return yy.reached == yy.lex.reachEpoch
}

// markReached records n as reached in the current reachEpoch.
func markReached(n Node) {
	yy := n.YYp()
	yy.reached = yy.lex.reachEpoch
}

// unmarkReached clears n's mark in the current reachEpoch.
func unmarkReached(n Node) {
	yy := n.YYp()
	yy.reached = yy.lex.reachEpoch - 1
}

// Sweep the script looking for any statements that can never be called.
// Only do this if we have states.
func (s *Script) Sweep() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	// Bump the epoch -- previous "reached" values become automatically
	// stale.  This replaces an O(tree-size) clear walk.
	s.lexer.reachEpoch++

	// Sweep each event handler
	if s.States != nil {
		for _, n := range s.States.States {
			if n.Events != nil {
				for _, n := range n.Events.Events {
					Sweep(n.Body)
				}
			}
		}
	}
	// Sweep the unnamed inits; a named one is reached through its function,
	// in the *Function arm of Sweep below.
	for _, n := range s.Inits {
		Sweep(n.Block)
	}
	if s.Globals != nil {
		for _, n := range s.Globals.Globals {
			// A global *Const is skipped, and this is the whole of the
			// reason: Sweep has no *Const arm, so all it does to one is
			// markReached, and the only reader of that mark is the block
			// scan below -- which looks at (*Block).Statements and nothing
			// else.  A member of Globals is a child of the *GlobalList, not
			// of a *Block, so its mark is never read and setting it cannot
			// change what this pass concludes.
			//
			// It is skipped HERE rather than in Sweep because a $const CAN
			// be a block statement (`$const a = 1;` inside a function body),
			// and that one arrives through SweepBlock, must still be marked,
			// and is untouched by this.
			//
			// The reason to bother: Globals holds the builtin constant table,
			// so this loop is ~317 constants and ~1 of anything else, and
			// Optimize1 calls Sweep once per iteration.  Over the test suite
			// that was 3,234,633 calls that did nothing, of 3,246,993 the
			// loop made in total.
			if _, ok := n.(*Const); ok {
				continue
			}
			Sweep(n)
		}
	}

	// Now walk through looking for any statement in a block that has not
	// been reached.  If we find a statemet then we substitute in a
	// NoStatement.  This will be cleaned on the next optimization pass.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if f, ok := n.(*Function); ok {
			if f.Inlined {
				return false
			}
		}
		b, ok := n.(*Block)
		if !ok {
			return true
		}
		for i, st := range b.Statements {
			if !isReached(st) {
				if keepSkippedDecl(b, i) {
					continue
				}
				s.elide(st, "unreachable code")
				// Carry the replaced statement's yy so the placeholder has a
				// valid lexer: a later isReached/markReached on it (before the
				// next pass drops NoStatements) would otherwise nil-deref.
				b.Statements[i] = &NoStatement{yy: st.YY()}
			}
		}
		return true
	})
}

// keepSkippedDecl decides the fate of an unreachable statement b.Statements[i]
// when it is a local declaration that a LATER statement of the same block
// names.  Control cannot reach the declaration, but it can reach the code
// after it through a label (`jump L; integer d = 1; @L; say(d);`), and that
// code needs the name in scope: deleting the declaration emits a script SL
// refuses with "Name not defined within scope" (C105).
//
// So the declaration stays where it is, still skipped, and only its
// initializer goes: the initializer never runs, in SL or here, so dropping it
// changes nothing but the size.  Leaving the declaration IN PLACE rather than
// moving it to where it would run is what keeps the value SL gives the
// skipped variable: a skipped integer reads as 0, but a skipped string or
// list is NULL and the script dies on its first use (both measured; see
// Documentation/OptimizerSafety.md section 71).  A declaration that executed
// would quietly hand out "" or [] instead.
//
// The statement is marked reached, so the elision that follows the sweep
// keeps it; the caller must not replace it.  When nothing after it names the
// variable this returns false and the declaration is elided with the rest.
func keepSkippedDecl(b *Block, i int) bool {
	as, ok := b.Statements[i].(*AStatement)
	if !ok {
		return false
	}
	vd, ok := as.Node.(*VariableDecl)
	if !ok || vd.Source == nil {
		return false
	}
	named := false
	for _, later := range b.Statements[i+1:] {
		if referencesVar(later, vd.Source.Uid, nil) {
			named = true
			break
		}
	}
	if !named {
		return false
	}
	vd.Value = nil
	markReached(as)
	markReached(vd)
	return true
}

func Sweep(n Node) {
	//
	if n == nil {
		return
	}
	// Blocks can soometime be nil, I assume when they are being
	// elided from a cannot reach zone.  Don't panic on them.
	switch t := n.(type) {
	case *Call:
		if t == nil {
			return
		}
	case *Block:
		if t == nil {
			return
		}
	case Statement:
	default:
		// Only *Call and statements can be swept normally.
		return
	}
	// Don't loop from Jumps!
	if isReached(n) {
		return
	}
	if c, ok := n.(*Call); ok {
		markReached(n)
		for _, p := range c.Parameters {
			Sweep(p)
		}
		if c.Source != nil {
			Sweep(c.Source.Node)
		}
		return
	}
	markReached(n)

	switch t := n.(type) {
	case *Init:
		Sweep(t.Block)
	case *AStatement:
		SweepExpr(t.Node)
	case *VariableDecl:
		SweepExpr(t.Value)
	case *Function:
		if !t.Inlined {
			Sweep(t.Body)
		}
		if t.Inits != nil {
			for _, init := range t.Inits.Statements {
				Sweep(init)
			}
		}
	case *Block:
		SweepBlock(t, 0)
	case *Do:
		SweepExpr(t.Expr)
		Sweep(t.Body)
	case *For:
		SweepExpr(t.Expr1)
		SweepExpr(t.Expr2)
		SweepExpr(t.Expr3)
		Sweep(t.Body)
	case *If:
		SweepExpr(t.Expr)
		Sweep(t.Body)
		Sweep(t.Else)
	case *While:
		SweepExpr(t.Expr)
		Sweep(t.Body)
	case *Jump:
		src := t.yy.Lookup(t.Name)
		if src == nil {
			return
		}
		markReached(src.Node)
		b, ok := src.Node.Parent().(*Block)
		if ok {
			for i, s := range b.Statements {
				if lbl, ok := s.(*Label); ok && lbl.Name == t.Name {
					SweepBlock(b, i)
					if b.braceless {
						sweepUnbracedExit(b)
					}
					return
				}
			}
		}
		t.yy.Errorf(E7024, "Unable to find jump target %s", t.Name)
	}
}

// sweepUnbracedExit propagates reachability out of a parser-synthesized
// braceless block entered via jump (e.g. `jump L; if (n) @L; after();`).
// It marks each enclosing braceless block and compound statement reached,
// sweeps header/loop expressions that remain in the emitted code or run on
// the back edge, and resumes sweeping after the construct in the enclosing
// non-braceless block.
//
// A loop on the way out runs its WHOLE body again on the back edge, not just
// the part after the label.  Sweep(loop.Body) alone does not do that: the
// constructs between the label and the loop were marked reached here without
// being swept, and Sweep stops at a node already marked, so in
//
//	jump L; while (n) if (n-- == 1) helper(); else @L;
//
// the if was skipped, its then-arm never reached and helper() deleted (N2).
// So the marks this climb set are cleared before the body is swept, and set
// again afterwards in case the re-sweep does not pass through all of them.
func sweepUnbracedExit(b *Block) {
	var cur Node = b
	// path holds the constructs this climb marked without sweeping them.
	var path []Node
	mark := func(n Node) {
		markReached(n)
		path = append(path, n)
	}
	resweep := func(body Node) {
		for _, n := range path {
			unmarkReached(n)
		}
		Sweep(body)
		for _, n := range path {
			markReached(n)
		}
	}
	for {
		if blk, ok := cur.(*Block); ok {
			if !blk.braceless {
				return
			}
			mark(blk)
		}
		parent := cur.Parent()
		if parent == nil {
			return
		}
		switch p := parent.(type) {
		case *Block:
			for j, st := range p.Statements {
				if Node(st) == cur {
					SweepBlock(p, j+1)
					break
				}
			}
			if !p.braceless {
				return
			}
		case *If:
			mark(p)
			SweepExpr(p.Expr)
		case *While:
			SweepExpr(p.Expr)
			resweep(p.Body)
			mark(p)
		case *Do:
			SweepExpr(p.Expr)
			resweep(p.Body)
			mark(p)
		case *For:
			SweepExpr(p.Expr1)
			SweepExpr(p.Expr2)
			SweepExpr(p.Expr3)
			resweep(p.Body)
			mark(p)
		default:
			return
		}
		cur = parent
	}
}

func SweepBlock(b *Block, start int) {
	for _, s := range b.Statements[start:] {
		Sweep(s)
		switch s.(type) {
		case *Break, *Jump, *Return:
			return
		}
		// A *SwitchState is NOT in that list, though nothing after a state
		// change runs.  SL's all-paths-return check is syntactic and does not
		// know that: sweeping the code after a state change removes the very
		// `return` the check is looking for, and
		//
		//	integer f(integer x) { if (1) { state two; } return 1; }
		//
		// compiles in SL while the same function without that return does not
		// (both measured in-world 2026-07-27).  eLSL lets a state change appear
		// anywhere in a function (see ShieldStateChanges), so this is reachable
		// from ordinary code, and the cost of keeping it is a few dead bytes in
		// the rare function that writes code after a state change.
	}
}

func SweepExpr(n Node) {
	if _, ok := n.(Expression); !ok {
		return
	}
	if isReached(n) {
		return
	}
	n.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if c, ok := n.(*Call); ok {
			Sweep(c)
		}
		markReached(n)
		return true
	})
}
