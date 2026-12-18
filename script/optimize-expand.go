package script

import (
	"strings"
	"unicode/utf8"
)

// aliasDecl returns the name and the scope entry of n when n is one of the
// DECLARATION kinds $alias renames, and ok=false otherwise.
//
// $alias renames IDENTIFIERS, not uses: the feature began life as a lexer
// substitution (getAlias, called from yyLex.token before the parser ever saw
// the identifier), so a declaration was rewritten exactly like a read of it,
// and the README still describes it as making one name "a synonym for
// [another] everywhere in the script".  Uses-only would be a MISCOMPILE, not a
// narrowing: with
//
//	integer myVar;
//	$alias V = myVar;
//	integer twice(integer V) { return V * 2; }
//
// leaving the parameter's own declaration spelled V while its body's reads
// become myVar silently redirects the body to the GLOBAL, and twice(21)
// returns 0 (test-expand-alias-len-andif asserts the 42).
//
// So the three kinds below are exactly the declaration arms of the
// substitution walk.  *Call and *LValue are uses and carry no scope entry of
// their own; *Const, *Struct, *State and *Label are declarations the
// substitution does NOT rename, so they are deliberately absent -- flagging a
// collision for a name that is never rewritten would refuse a working program.
func aliasDecl(n Node) (name string, src *Source, ok bool) {
	switch t := n.(type) {
	case *Variable:
		return t.Name, t.Source, true
	case *VariableDecl:
		return t.Name, t.Source, true
	case *Function:
		return t.Name, t.Source, true
	}
	return "", nil, false
}

// aliasFinalName is the name a scope entry will be EMITTED under once the
// aliases have been substituted: the alias target for a declaration kind the
// substitution rewrites, and the registered name for everything else.
//
// It has to be the final name rather than the registered one, or a chain would
// be refused for a clash that never happens.  With
//
//	integer a; integer b;  $alias a = b;  $alias b = c;
//
// `b` is occupied at the moment `a` is renamed onto it, but `b` is on its way to
// `c`, and the pair emits as `b` and `c`.  Refusing that would be the worse of
// the two mistakes available here: silent invalid output is caught on upload, a
// refusal of valid input stops a working script compiling.
func aliasFinalName(aliases map[string]string, src *Source) string {
	if src == nil {
		return ""
	}
	switch src.Node.(type) {
	case *Variable, *VariableDecl, *Function:
		if to, ok := aliases[src.Name]; ok {
			return to
		}
	}
	return src.Name
}

// aliasOccupant returns the OTHER scope entry that will be emitted under the
// name `to`, or nil when the name is free.  Ties are broken by registered name
// so the diagnostic cannot depend on Go's map iteration order.
func aliasOccupant(aliases map[string]string, sc *Scope, src *Source, to string) *Source {
	// An event name is reserved in every scope -- declaring one is E1042 --
	// so no rename may land on one either.
	if ev := sc.lex.eventSources[to]; ev != nil && ev != src {
		return ev
	}
	var best *Source
	for _, other := range sc.Identifiers {
		if other == src || aliasFinalName(aliases, other) != to {
			continue
		}
		if best == nil || other.Name < best.Name {
			best = other
		}
	}
	return best
}

// checkAliasCollisions reports every alias that would rename a declaration onto
// a name another declaration in the SAME scope will be emitted under, and
// deletes those aliases from the map so no rename happens for them.
//
// Renaming the declaration is the whole point (see aliasDecl), so an alias onto
// an OCCUPIED name produces two declarations with one name -- which is not eLSL
// output that Second Life would reject for being eLSL, it is plain LSL that SL
// rejects for being wrong.  `$alias a = b` with both `a` and `b` declared
// globally emitted `integer b = 1; integer b = 2;` at exit 0 (C36); the same
// shape with two parameters of one function reached the re-parse guard and
// blamed the compiler (E1043 "internal error") for a mistake in the source; and
// two aliases sharing one free target (`$alias a = z; $alias b = z;`) got there
// without either target ever being declared at all.
//
// SAME SCOPE, no parent walk, because that is precisely the test
// _addIdentifier applies to a declaration the user wrote.
// Matching it means the alias path refuses what the direct spelling refuses and
// accepts what it accepts: a parameter or local renamed onto a name declared in
// an ENCLOSING scope is shadowing, which LSL allows and elslc already allows.
func (s *Script) checkAliasCollisions(aliases map[string]string, decls map[string]*Alias) {
	reported := map[string]bool{}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		name, src, ok := aliasDecl(n)
		if !ok {
			return true
		}
		to, aliased := aliases[name]
		if !aliased || to == name || reported[name] || src == nil || src.Scope == nil {
			return true
		}
		other := aliasOccupant(aliases, src.Scope, src, to)
		if other == nil {
			return true
		}
		// Both halves of a two-aliases-one-target pair see each other, so
		// whichever the walk reaches first is the one that reports.
		if reported[other.Name] {
			return true
		}
		reported[name] = true
		a := decls[name]
		if a == nil {
			return true
		}
		if otherTo, ok := aliases[other.Name]; ok && otherTo == to {
			a.yy.Errorf(E1056, "$alias %s = %s: %s is aliased to %s as well, so both declarations would be named %s -- alias one of them to a different name%s",
				name, to, other.Name, to, to, declaredAt(other.Node))
			return true
		}
		a.yy.Errorf(E1055, "$alias %s = %s cannot rename the declaration of %s: %s is declared in the same scope%s -- remove one of the two declarations",
			name, to, name, to, declaredAt(other.Node))
		return true
	})
	for name := range reported {
		delete(aliases, name)
	}
}

func (s *Script) ExpandAlias() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	aliases := map[string]string{}
	decls := map[string]*Alias{}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		a, ok := n.(*Alias)
		if !ok {
			return true
		}
		if _, exists := aliases[a.From]; exists {
			a.yy.Errorf(E1018, "%s already aliased", a.From)
			return true
		}
		aliases[a.From] = a.To
		decls[a.From] = a
		Replace(a, &EmptyStatement{yy: a.yy})
		return true
	})
	if len(aliases) == 0 {
		return
	}
	s.checkAliasCollisions(aliases, decls)
	if len(aliases) == 0 {
		s.reparentIfNeeded()
		return
	}
	substitute := func(name string) string {
		if to, ok := aliases[name]; ok {
			return to
		}
		return name
	}
	// A renamed DECLARATION has to take its scope entry with it.  The scope
	// table is built at parse time from the names the author wrote, so
	// renaming only the tree leaves yy.Lookup answering about a variable that
	// no longer exists under that name -- ExpandStructs looks its operand up
	// by name and reported `E1011: renamed: undefined` for a struct array the
	// alias had merely renamed.  Re-keying keeps the two halves agreeing,
	// which is what makes the collision check above sufficient: the TO slot is
	// known free by the time anything is moved into it.
	rename := func(name string, src *Source) string {
		to := substitute(name)
		if to == name || src == nil || src.Scope == nil {
			return to
		}
		if src.Scope.Identifiers[name] == src {
			delete(src.Scope.Identifiers, name)
		}
		src.Scope.Identifiers[to] = src
		src.Name = to
		return to
	}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			t.Name = substitute(t.Name)
		case *LValue:
			t.Name = substitute(t.Name)
		case *Variable:
			t.Name = rename(t.Name, t.Source)
		case *VariableDecl:
			t.Name = rename(t.Name, t.Source)
		case *Function:
			t.Name = rename(t.Name, t.Source)
		// The side-effect and reference pragmas name an identifier in a plain
		// string field rather than through an LValue, and ExpandPragmas
		// resolves it by name in the very next pass.  Substituting here is
		// what "everywhere in the script" means for them, and it is also what
		// keeps the re-keying above from breaking a pragma that names the
		// alias's FROM: `$alias a = b; $noSideEffect(a);` would otherwise stop
		// finding `a` in the scope table.
		case *NoSideEffectDecl:
			t.FuncName = substitute(t.FuncName)
		case *HasSideEffectDecl:
			t.FuncName = substitute(t.FuncName)
		case *DeprecatedDecl:
			t.FuncName = substitute(t.FuncName)
		case *ReferenceDecl:
			t.FuncName = substitute(t.FuncName)
		case *IdempotentDecl:
			t.FuncName = substitute(t.FuncName)
		case *Init:
			if t.Name != "" {
				t.Name = substitute(t.Name)
			}
		case *Used:
			t.Name = substitute(t.Name)
		}
		return true
	})
	s.reparentIfNeeded()
}

// generatedSideEffectDecl reports whether yy came from the built-in side-effect
// declarations (side-effect.go, pushed under sideEffectSource) rather than from
// user source.
//
// Those declarations name every builtin the compiled-in HasSideEffect.txt /
// NoSideEffect.txt lists know about, but the identifiers they resolve against
// come from lsl_definitions.yaml, which is fetched and cached independently and
// may legitimately not define one of them -- an older cache predating a new
// builtin, or a deliberately small one.  There is nothing a user could fix, so
// an unresolved GENERATED declaration is silently skipped: the builtin simply
// keeps the default (side-effecting) classification, which is the safe one.
// A declaration the user wrote still errors, so a typo is still caught.
func generatedSideEffectDecl(yy yySymType) bool {
	return yy.file == sideEffectSource
}

func (s *Script) ExpandPragmas() {
	defer s.TraceIn()()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *NoSideEffectDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.SideEffect = NoSideEffect
				if !generatedSideEffectDecl(t.yy) {
					src.Declared = NoSideEffect
				}
			} else if !generatedSideEffectDecl(t.yy) {
				t.yy.Errorf(E1019, "$noSideEffect: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		case *HasSideEffectDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.SideEffect = HasSideEffect
				if !generatedSideEffectDecl(t.yy) {
					src.Declared = HasSideEffect
				}
			} else if !generatedSideEffectDecl(t.yy) {
				t.yy.Errorf(E1020, "$hasSideEffect: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		case *DeprecatedDecl:
			// Same map the definitions file feeds, so CheckDeprecated warns on
			// a user function exactly as it does on a deprecated builtin.
			if src := t.yy.Lookup(t.FuncName); src != nil {
				if s.lexer.deprecatedBy == nil {
					s.lexer.deprecatedBy = map[string]bool{}
				}
				s.lexer.deprecatedBy[t.FuncName] = true
			} else {
				t.yy.Errorf(E1021, "$deprecated: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		case *ReferenceDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.Referenced = true
			} else {
				t.yy.Errorf(E1022, "$reference: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		case *IdempotentDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.Idempotent = t.State
			} else {
				t.yy.Errorf(E1023, "$idempotent: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		}
		return true
	})
	s.reparentIfNeeded()
}

// ExpandForSimple rewrites the eLSL one-clause `for (cond)` into the `while
// (cond)` it means.  Only that form: the three-clause `for` keeps its init and
// post expressions and stays a *For.
//
// The .Label / .ContinueLabel copy is not reachable today and is here anyway.
// Those two fields hold the synthesized $break / $continue targets, and the only
// passes that fill them are FixBreaks and FixContinues, forty-five lines LATER
// in Translate than this pass' one call site (optimize.go).  So a *For arriving
// here has both empty -- measured, not merely argued: a build that panicked on a
// non-empty field saw none over the whole ./script suite and over both the
// optimized and --noopt compiles of all 341 corpus files.
//
// Dropping them would not be a cosmetic loss.  The label is the TARGET of the
// jumps FixBreaks has already put in the body; a *While that arrives without it
// gets a fresh one from the next pass that wants one, or none at all, and the
// jumps are left naming a label no longer in the tree -- which SL refuses to
// load.  Copying costs two assignments and makes the pass correct wherever it is
// called from, instead of correct because of where it is called from.  See
// TestExpandForSimpleKeepsLoopLabels.
func (s *Script) ExpandForSimple() {
	defer s.TraceIn()()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*For)
		if !ok || t.Expr1 != nil || t.Expr3 != nil {
			return true
		}
		w := &While{
			yy:            t.yy,
			Expr:          t.Expr2,
			Body:          t.Body,
			Label:         t.Label,
			ContinueLabel: t.ContinueLabel,
		}
		Replace(t, w)
		s.changed = true
		return true
	})
	s.reparentIfNeeded()
}

func (s *Script) ExpandLen() {
	defer s.TraceIn()()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *LineConstant:
			// __LINE__ lowers to the line the parser captured in the node, here
			// and nowhere else, for the same reason $char lowers here: this pass
			// runs from Translate (so it fires in every mode, --noopt and --std
			// included) and ahead of BasicChecks and of the whole optimizer, so
			// the faithful node exists only between the parse and this line and
			// no other pass and no printer but --pp's ever meets one.
			//
			// The value is t.Val, NOT t.yy.line: ExpandStencils, ExpandAlias and
			// ExpandConst have all run and all clone, so the position on the node
			// is no longer a promise about where the author wrote it (P1/U5).
			Replace(t, &IntConstant{parent: t.parent, yy: t.yy, Val: t.Val})
			s.changed = true
			return true
		case *Call:
			if t.Name == "$char" {
				if len(t.Parameters) != 1 {
					t.yy.Errorf(E4034, "$char requires 1 parameter")
					return false
				}
				ic, ok := t.Parameters[0].(*IntConstant)
				if !ok {
					t.yy.Errorf(E4035, "$char requires an integer constant")
					return false
				}
				// $char(N) IS llChar(N).  $char predates llChar existing in
				// LSL at all; it must fold to exactly what llChar folds to, so
				// use the same code-point encoding here (string(rune(n)) --
				// which yields U+FFFD for surrogates and out-of-range values,
				// matching SL, and for the noncharacters 0xFFFE and 0xFFFF --
				// and the empty string for 0).
				//
				// It used to pack N's BYTES big-endian instead, so it agreed
				// with llChar only for N < 128: $char(233) emitted the lone
				// byte 0xE9, which is not valid UTF-8 and read back as U+FFFD,
				// and $char(0x20AC) emitted 0x20 0xAC -- a space followed by
				// garbage -- where llChar(0x20AC) is the euro sign.
				var sc string
				if ic.Val != 0 {
					sc = llCharString(int(ic.Val))
				}
				// StringConstant.Val holds the ESCAPED SOURCE FORM -- that is
				// why the lexer stores \" and \\ rather than raw bytes.  This
				// fold stored the packed bytes RAW, so $char(92) emitted a lone
				// backslash that swallowed the closing quote (the character
				// vanished, or the output failed to re-parse as an
				// unterminated string) and $char(34) did the same with a quote.
				if !stringLiteralSafe(sc) || strings.ContainsRune(sc, 0) {
					// Tab and NUL have no literal spelling at all (an LSL \t
					// is four spaces), and a CR has only the raw invisible byte,
					// which elslc will not write on the author's behalf -- the
					// same trap llChar folding already guards against.  Hand
					// those to a runtime llChar, which lowers correctly.
					t.Name = "llChar"
					return true
				}
				esc := strings.ReplaceAll(sc, `\`, `\\`)
				esc = strings.ReplaceAll(esc, `"`, `\"`)
				esc = strings.ReplaceAll(esc, "\n", `\n`)
				Replace(t, &StringConstant{yy: t.yy, Val: esc})
				s.changed = true
				return true
			}
			if t.Name != "$len" {
				return true
			}
			if len(t.Parameters) != 1 {
				// This is an internal error as the parser
				// already verifies there is one argument to
				// len.
				t.yy.Errorf(E4036, "$len requires 1 parameter")
				return false
			}
			p := t.Parameters[0]
			// A global declared later in the file is still unbound here --
			// BasicChecks binds forward references, and it runs after this
			// pass -- so its type read as void and $len refused it with E4037
			// (CodeReview G5.9).  Bind it from the completed global scope.
			if lv, ok := p.(*LValue); ok {
				backfillLValue(lv)
			}
			switch p.GetType() {
			case STRING:
				switch c := p.(type) {
				case *StringConstant:
					// Count code points of the DECODED literal, matching
					// the llStringLength lowering below: $len("héllo") is
					// 5, not the 6 encoded UTF-8 bytes, and an escape like
					// \n counts as 1 character, not 2.
					s.changed = true
					Replace(t, &IntConstant{
						parent: c.parent,
						yy:     c.yy,
						Val:    int32(utf8.RuneCountInString(decodeLSLString(c.Val))),
					})
				default:
					t.Name = "llStringLength"
				}
			case LIST:
				switch c := p.(type) {
				case *List:
					// $len([...]) folds to the literal count, but only
					// if every element is trivial.  ExpandLen runs before
					// CheckSideEfects so hasSideEffect is unreliable; use
					// the conservative whitelist (constants and LValues
					// only) used by struct array indexing.
					anySE := false
					for _, e := range c.Exprs {
						if structIndexNotTrivial(e) {
							anySE = true
							break
						}
					}
					if anySE {
						t.Name = "llGetListLength"
						return true
					}
					s.changed = true
					Replace(t, &IntConstant{
						parent: c.parent,
						yy:     c.yy,
						Val:    int32(len(c.Exprs)),
					})
				default:
					t.Name = "llGetListLength"
					if nFields := s.structArrayFieldCount(p); nFields > 1 {
						s.changed = true
						// The division replaces $len(arr) IN PLACE, so it
						// has to survive as a single operand of whatever
						// operator it sat under: `n / $len(arr)` became
						// `n / llGetListLength(arr) / 2`, which re-associates
						// to (n/len)/2.  Parenthesise only where that can
						// actually happen, so the common cases stay clean.
						parent := t.Parent()
						div := Expression(&Binop{
							yy:    t.yy,
							Op:    '/',
							Left:  t,
							Right: &IntConstant{yy: t.yy, Val: int32(nFields)},
						})
						if b, ok := parent.(*Binop); ok && b.Left != nil && b.Right != nil {
							div = parenOperand(div, b.Op, Node(b.Right) == Node(t))
						}
						Replace(t, div)
					}
				}
			default:
				// If this ever fires with a Binop argument, see git 2be5880
				// for removed code that attempted to handle that case.
				// Was "$len %T does not support type %d", which printed a Go
				// type and then an LSL type as a raw KeyWord integer -- both
				// halves unreadable, and the %d the worse of the two (U17).
				// The operand's own type is the whole of what went wrong, and
				// KeyWord.String already spells it the way LSL does.
				t.yy.Errorf(E4037, "$len does not support %v; $len takes a string or a list", p.GetType())
				return false
			}
			return true
		}
		return true
	})
	s.reparentIfNeeded()
}

func (s *Script) ExpandSwitchAndSlice() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Switch:
			if _, ok := t.Parent().(*Block); !ok {
				t.yy.Errorf(E7016, "switch parent is of type %T", t.Parent())
				break
			}
			Replace(t, t.Expand())
			s.changed = true
		case *Slice:
			ex := t.Expand()
			if ex != nil {
				s.changed = true
				if !Replace(t, ex) {
					t.yy.Errorf(E7017, "failed to replace slice")
				}
			}
		}
		return true
	})
}

// indexIsSimpleMath reports whether an expression is syntactically pure -- a
// literal, a variable read, a vector/rotation/list of pure elements, a struct
// field read, a vector or rotation component, or any combination of them under
// arithmetic / bitwise / comparison / logical operators, unary +/-/~/!, or a
// typecast.  Such an index has no side effect, so the single-index
// L[i]=v lowering (which aliases the index into two slots of the lowered call)
// may evaluate it twice harmlessly.  Anything else -- a call, ++/--, an
// assignment, or a shape not enumerated -- may carry a side effect and must be
// hoisted into a temp first (see HoistSliceAssignIndices).
//
// Deliberately syntactic: this runs in Translate, before CheckSideEfects,
// where hasSideEffect's call classification is not yet reliable.
func indexIsSimpleMath(e Expression) bool {
	switch t := e.(type) {
	case *IntConstant, *FloatConstant, *StringConstant:
		return true
	case *LValue:
		return true
	case *Vector:
		return indexIsSimpleMath(t.X) && indexIsSimpleMath(t.Y) && indexIsSimpleMath(t.Z)
	case *Quaternion:
		return indexIsSimpleMath(t.X) && indexIsSimpleMath(t.Y) &&
			indexIsSimpleMath(t.Z) && indexIsSimpleMath(t.S)
	case *List:
		for _, q := range t.Exprs {
			if !indexIsSimpleMath(q) {
				return false
			}
		}
		return true
	case *StructFieldRef:
		// A field read is an llList2X of a list variable: pure, apart from
		// whatever an array index brings with it.
		return t.Index == nil || indexIsSimpleMath(t.Index)
	case *CompoundExpression:
		return indexIsSimpleMath(t.Expr)
	case *Typecast:
		return indexIsSimpleMath(t.Value)
	case *Prefix:
		if t.Op == INC_OP || t.Op == DEC_OP {
			return false
		}
		return indexIsSimpleMath(t.Right)
	case *Binop:
		if assignment[t.Op] {
			return false
		}
		return indexIsSimpleMath(t.Left) && indexIsSimpleMath(t.Right)
	}
	return false
}

// HoistSliceAssignIndices makes a slice ASSIGNMENT evaluate its target index
// (or indices) BEFORE its value, the rule [[C121]] settled: `L[i] = v`,
// `L[i:j] = v`, `s[i] = v` and `s[i:j] = v` run i, then j, then v, whatever v
// is -- a call, another element read `L[b()]`, a slice.
//
// It does so by capturing the index into a synthesized temp local, declared in
// front of the enclosing statement, whenever the order would otherwise show.
// Two things force a temp:
//
//   - The index is DUPLICATED by the lowering and may have a side effect
//     (`L[next()] = v` -> llListReplaceList(L,[v],i,i); a string replace
//     `s[next():e] = "x"` names its start twice).  Evaluating it twice would
//     be wrong; this is the original reason for the pass.
//   - The index and the value INTERACT (sliceEffectsInteract): both do
//     something observable, or one writes a variable the other reads, or one
//     calls a user function while the other touches a global.  An index and a
//     value that cannot affect each other keep the compact lowering, so the
//     common pure cases emit no temp.  A list assignment lowers to
//     llListReplaceList(L, value, start, stop), which LSL evaluates left to
//     right -- the VALUE first -- so there the index has to be lifted out; a
//     string replace lowers to llInsertString(llDeleteSubString(s, start, stop),
//     start, value), whose arguments already run the indices first, so it needs
//     a temp only when the value brings hoisted temps of its own (a read
//     `s[b()]`) that would otherwise run ahead of the statement.
//
// A pure "simple math" index (i + 1, n - 1, 2 * k) that does not interact is
// left alone; duplicating its evaluation is harmless.
//
// The hoists of a slice READ inside the value (`L[a()] = L[b()]`) are captured
// by the same pass, and must come AFTER the target's: the walk meets the value's
// slices first, so the jobs are reordered so that a target's temps are declared
// in front of those of its value (and after those of the index expressions
// themselves, which the target's temps read).
//
// Runs in Translate, before ExpandSwitchAndSlice, so the temp declaration is
// in place by the time the slice is lowered.  Jobs are collected in a
// read-only walk and applied afterward to avoid mutating a block's statement
// list while it is being walked.
func (s *Script) HoistSliceAssignIndices() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	type job struct {
		block   *Block
		stmt    Statement
		slice   *Slice
		idxs    []Expression // in evaluation order
		repeats bool
	}
	var jobs []job
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		sl, ok := n.(*Slice)
		if !ok {
			return true
		}
		// The jobs already collected for slices inside this one's value: they
		// end the list, the value being walked last.
		first := len(jobs)
		if sl.Value != nil {
			for first > 0 && nodeWithin(jobs[first-1].slice, sl.Value) {
				first--
			}
		}
		repeats := structCompRepeatsEval(sl)
		idxs, refused := sl.indicesToHoist(first < len(jobs), repeats)
		if refused || len(idxs) == 0 {
			return true
		}
		// Only hoist a well-typed integer index.  A non-integer index is
		// invalid; leave it for Expand to reject ("indicies must be
		// integers") instead of forcing it into an `integer` temp.
		for _, idx := range idxs {
			if idx.GetType() != INTEGER {
				return true
			}
		}
		for _, idx := range idxs {
			if refuseCaseTestHoist(sl, idx) {
				// Reported; do not hoist.  The pass bails at its own
				// bailOnFailure, so ExpandSwitchAndSlice never runs and
				// Slice.Expand's E2017/E2020 fallback does not say it again in
				// vaguer words.
				return true
			}
		}
		block, stmt := sliceEnclosingStmt(sl)
		if block == nil {
			// Cannot find a block to insert into -- leave it; Slice.Expand
			// keeps the side-effecting index as a loud error fallback.
			return true
		}
		jobs = append(jobs, job{})
		copy(jobs[first+1:], jobs[first:])
		jobs[first] = job{block, stmt, sl, idxs, repeats}
		return true
	})
	for _, j := range jobs {
		for _, idx := range j.idxs {
			if j.repeats {
				hoistSliceIndexInline(j.block, j.stmt, j.slice, idx)
			} else {
				hoistSliceIndexTemp(j.block, j.stmt, j.slice, idx)
			}
		}
	}
	if len(jobs) > 0 {
		s.changed = true
		s.needsReparent = true
		s.reparentIfNeeded()
	}
}

// nodeWithin reports whether n is anc or lies under it.
func nodeWithin(n Node, anc Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if cur == anc {
			return true
		}
	}
	return false
}

// indicesToHoist answers which index expressions of the slice must be captured
// in temps, in evaluation order (start before stop), or nil for none.
// valueTemps says that the slice's value contains slices that are being hoisted
// themselves.  repeats says the slice sits in a loop's repeated header, where a
// temp can only be an inline `(tmp = idx)` in the start slot.  refused is true
// when it reported an error instead of answering.
func (s *Slice) indicesToHoist(valueTemps, repeats bool) (idxs []Expression, refused bool) {
	dup := s.duplicatedAssignIndex()
	if dup != nil && indexIsSimpleMath(dup) {
		dup = nil
	}
	if s.Value != nil {
		// A string replace names start and stop before the value already.  A
		// list assignment names the value first.
		inOrder := s.GetType() == STRING
		if (!inOrder || valueTemps) && sliceIndexValueInteract(s) {
			if !inOrder && repeats {
				// llListReplaceList(L, value, start, stop) runs the value
				// first, and the index temp of a repeated header is an
				// expression inside that call, so it cannot be moved ahead
				// of it.  Declaring a local would pin it to the entry value.
				s.Start.YYp().Errorf(E3041,
					"a list slice assignment in a loop header needs its index %v evaluated before its value, which cannot be arranged there; assign the index to a local variable inside the loop and use that local",
					s.Start)
				return nil, true
			}
			if !repeats {
				cands := []Expression{s.Start}
				if s.Stop != s.Start {
					cands = append(cands, s.Stop)
				}
				for _, e := range cands {
					if _, isConst := constEval(e).(*IntConstant); isConst {
						continue
					}
					idxs = append(idxs, e)
				}
				return idxs, false
			}
		}
	}
	if dup != nil {
		return []Expression{dup}, false
	}
	return nil, false
}

// sliceIndexValueInteract reports whether a slice assignment's index
// expressions and its value could observe each other's evaluation: whether
// running the value before an index, rather than after, can change what either
// does.
func sliceIndexValueInteract(s *Slice) bool {
	idx := sliceEffectsOf(s.Start)
	if s.Stop != s.Start {
		idx.merge(sliceEffectsOf(s.Stop))
	}
	return sliceEffectsInteract(idx, sliceEffectsOf(s.Value))
}

// sliceEffects summarizes what evaluating an expression reads, writes and does,
// at the precision the order of an assignment's index and value needs.
type sliceEffects struct {
	reads, writes map[*Source]bool
	readsGlobal   bool // reads a global variable
	writesGlobal  bool // writes a global variable
	callsUser     bool // calls a user function, which reads globals
	callsImpure   bool // calls a user function that may write globals
	observable    bool // calls something that has an effect, or writes a global
	unknown       bool // a shape this did not understand
}

func (a *sliceEffects) merge(b sliceEffects) {
	for k := range b.reads {
		a.reads[k] = true
	}
	for k := range b.writes {
		a.writes[k] = true
	}
	a.readsGlobal = a.readsGlobal || b.readsGlobal
	a.writesGlobal = a.writesGlobal || b.writesGlobal
	a.callsUser = a.callsUser || b.callsUser
	a.callsImpure = a.callsImpure || b.callsImpure
	a.observable = a.observable || b.observable
	a.unknown = a.unknown || b.unknown
}

// sliceEffectsOf walks e.  It runs in Translate, where a user function's side
// effect class is not yet computed, so a call to anything but a function
// marked side-effect free (a builtin the definitions mark so, or a user
// function under $noSideEffect) is taken to be observable, and a user function
// to be able to write any global.  Any user function may read globals.
func sliceEffectsOf(e Expression) sliceEffects {
	fx := sliceEffects{reads: map[*Source]bool{}, writes: map[*Source]bool{}}
	if e == nil {
		return fx
	}
	write := func(target Expression) {
		if b, ok := target.(*Binop); ok && b.Op == '.' {
			target = b.Left
		}
		lv, ok := target.(*LValue)
		if !ok || lv.Source == nil {
			fx.unknown = true
			return
		}
		fx.writes[lv.Source] = true
		if isGlobalVar(lv) {
			fx.writesGlobal = true
			fx.observable = true
		}
	}
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			src := t.Source
			if src == nil {
				src = t.yy.Lookup(t.Name)
			}
			if src == nil {
				fx.unknown = true
				return true
			}
			f, _ := src.Node.(*Function)
			user := f == nil || f.Body != nil
			fx.callsUser = fx.callsUser || user
			if src.SideEffect != NoSideEffect {
				fx.observable = true
				fx.callsImpure = fx.callsImpure || user
			}
		case *LValue:
			if isFieldSelector(t) {
				return true
			}
			if t.Source == nil {
				fx.unknown = true
				return true
			}
			fx.reads[t.Source] = true
			if isGlobalVar(t) {
				fx.readsGlobal = true
			}
		case *Binop:
			if assignment[t.Op] {
				write(t.Left)
			}
		case *Postfix:
			write(t.Left)
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				write(t.Right)
			}
		case *Slice:
			if t.Value != nil {
				write(t.LHS)
			}
		}
		return true
	})
	return fx
}

// sliceEffectsInteract reports whether the order of two expressions can be
// seen: both are observable (the effects run in a different order), one writes
// a variable the other reads or writes, or one calls a user function -- which
// can touch any global -- while the other uses a global.  A pure index that
// reads only locals never interacts with a call, since a callee cannot reach
// its caller's locals.
func sliceEffectsInteract(a, b sliceEffects) bool {
	if a.unknown || b.unknown {
		return true
	}
	if a.observable && b.observable {
		return true
	}
	if (a.callsImpure && (b.readsGlobal || b.writesGlobal || b.callsUser)) ||
		(b.callsImpure && (a.readsGlobal || a.writesGlobal || a.callsUser)) ||
		(a.writesGlobal && b.callsUser) || (b.writesGlobal && a.callsUser) {
		return true
	}
	for w := range a.writes {
		if b.reads[w] || b.writes[w] {
			return true
		}
	}
	for w := range b.writes {
		if a.reads[w] {
			return true
		}
	}
	return false
}

// sliceEnclosingStmt walks up from n to the *Block that directly contains the
// statement n belongs to, returning that block and the statement (a direct
// child of the block).  Returns nil if no enclosing block is found.
//
// The block it answers with must be one that runs exactly when the statement
// runs -- callers declare a temp in it and the temp's initializer is whatever
// side-effecting expression they lifted out.  A block that runs MORE often
// (a bare loop body's enclosing block) or LESS conditionally (the block a
// $switch sits in) is not merely a worse answer, it is a miscompile.  Every
// statement container the walk can meet that is not a *Block is therefore
// handled below rather than walked past:
//
//	If/For/While/Do Body, If Else   bare (unbraced) statement -> wrapped here
//	Case.Statements                 $switch/$ifSwitch/$returnSwitch case or
//	                                $default body -> wrapped here
//	Function.Inits                  the $init blocks CollectInits attached to
//	                                a named function.  Its children are always
//	                                *Block (CollectInits appends Init.Block),
//	                                so the walk meets the block first and never
//	                                reaches the StatementList itself.
//
// Anything else falls off the top and answers nil, which callers treat as
// "decline" (or, in lowerStructFindBind, as E4033).
func sliceEnclosingStmt(n Node) (*Block, Statement) {
	for cur := n; cur != nil; cur = cur.Parent() {
		p := cur.Parent()
		if b, ok := p.(*Block); ok {
			st, ok := cur.(Statement)
			if !ok {
				return nil, nil
			}
			return b, st
		}
		// A $switch case body is a StatementList under a Case, and neither is
		// a Block, so the walk used to go PAST the switch and answer with the
		// block the SWITCH sits in.  The temp -- and the call initializing it
		// -- was then declared before the whole dispatch and ran whether or
		// not the case matched (C35): `$case 1:` with k == 2 still called
		// bump(), and a $find hoisted out of a case read the array before the
		// case appended to it, so the bind answered [] instead of the entry.
		//
		// Same answer as the bare-body arm below, for the same reason: give
		// the conditional body a Block of its own.  The WHOLE list is wrapped,
		// not just cur -- wrapping cur alone would put a declaration into a
		// scope of its own and hide it from the rest of the case.  Wrapping
		// the list is scope-neutral: switch_case brackets each case in its own
		// parser scope already, and Case.AsBlock turns the body into a Block
		// when Switch.Expand runs, so the extra Block adds no scope that was
		// not there (and getBlock unwraps the doubled braces when printing).
		if sl, ok := p.(*StatementList); ok {
			if _, inCase := sl.Parent().(*Case); !inCase {
				return nil, nil
			}
			st, ok := cur.(Statement)
			if !ok {
				return nil, nil
			}
			blk := &Block{yy: st.YY(), parent: sl}
			blk.Statements = sl.Statements
			for _, bs := range blk.Statements {
				bs.SetParent(blk)
			}
			sl.Statements = []Statement{blk}
			return blk, st
		}
		// The index temp has to be evaluated every time the statement runs.
		// When cur is the BARE (unbraced) body of a loop or an if, the nearest
		// real Block is OUTSIDE that construct, so declaring the temp there
		// evaluates the index ONCE, before the loop:
		//
		//	for (i = 0; i < 2; i++)
		//	    gs[llAbs(i):2] = "Z";
		//
		// hoisted `integer __v = llAbs(i);` above the for, pinning the index at
		// i's initial value -- "Zf" where the braced form gives "ZZf".  Adding
		// braces changed the result, which is the tell.  Give the bare body a
		// Block of its own and declare the temp inside it.  (Invisible to the
		// RESULT tests: this runs in Translate, so opt and no-opt are wrong
		// identically.)
		if st, ok := cur.(Statement); ok && sliceBareBody(p, cur) {
			blk := &Block{yy: st.YY(), parent: p}
			if !Replace(cur, blk) {
				return nil, nil
			}
			blk.Statements = []Statement{st}
			st.SetParent(blk)
			return blk, st
		}
	}
	return nil, nil
}

// sliceBareBody reports whether child is the unbraced body (or else-branch) of
// parent -- a loop or if whose body slot holds a single statement rather than a
// Block.
func sliceBareBody(parent, child Node) bool {
	switch t := parent.(type) {
	case *For:
		return t.Body == child
	case *While:
		return t.Body == child
	case *Do:
		return t.Body == child
	case *If:
		return t.Body == child || t.Else == child
	}
	return false
}

// refuseCaseTestHoist reports E3033 and answers true when val -- an expression
// a hoisting pass is about to lift into a temp declared in front of the
// enclosing STATEMENT -- sits in the test expression of a `$case` that is not
// the first one.  Callers ask BEFORE calling sliceEnclosingStmt, which both
// answers with a block that is wrong here and wraps things on the way.
//
// This is [[C35]]'s defect one slot over, and it is the half that cannot be
// fixed by wrapping.  A case BODY is a statement container, so C35 gave it a
// Block of its own and the temp landed inside it.  A case TEST is not a
// container at all: the walk correctly reaches the block the `$switch` sits in,
// and every hoisting pass runs in Translate, BEFORE ExpandSwitchAndSlice builds
// the else-if chain -- so at hoist time there is no "reached only if every
// earlier case failed" block to name.  The temp is therefore declared in front
// of the whole dispatch and its initializer runs whether or not the case is
// ever tested:
//
//	$case llStringLength(gs[bump():2] = "Z") - 5:
//
// hoisted `integer __v_00001 = bump();` above the switch, so bump() ran with
// `$case 0:` matching -- where the same tests written as an if / else-if chain
// by hand do not call it (C39).  All three modes are exposed, measured: the
// default `$switch` chains the tests with `else`, `$returnSwitch` emits
// independent `if`s whose bodies return, and `$ifSwitch` emits independent
// `if`s that a `$break` jumps past -- in each of them an earlier case that
// matches means a later case's test is never evaluated.
//
// Refusing is the maintainer's decision, not the only answer: making it WORK
// means hoisting at or after Switch.Expand, or having Switch.Expand carry a
// pending declaration per case, and that is a feature request.  So the message
// says "yet", and names the local the author can write by hand today.
//
// The FIRST case is exempt: its test is the chain's unconditional first `if`,
// so a temp in front of the switch is evaluated exactly as often as the test
// is.  How OFTEN, not WHEN: the temp is still declared ahead of the switch's
// own subject (Switch.Expand puts `__sw__` at the top of the block it replaces
// the switch with), so a subject whose side effect the test reads is a separate
// and narrower defect -- measured, and filed on its own rather than folded in
// here, because covering it means refusing `$switch (mode) { $case cfg.P.x: }`
// and shapes like it, which are sound.  This refusal does not address that one
// and must not be read as covering it.
func refuseCaseTestHoist(n Node, val Expression) bool {
	if laterCaseTest(n) == nil {
		return false
	}
	val.YYp().Errorf(E3033,
		"a $case test that needs `%v` evaluated into a local is not supported yet: the local would be declared in front of the whole $switch, so it would run even when an earlier case matched; assign `%v` to a local variable before the $switch and use that local in the case test",
		val, val)
	return true
}

// laterCaseTest returns the *Case whose TEST expression n belongs to, when that
// case is not its switch's first, and nil otherwise.  Nil covers every position
// where a hoist is sound: outside a switch entirely, in a case BODY (which C35
// wraps in a Block of its own), and in the first case's test.
//
// The ONE thing it looks for is a *Case reached through its Exprs.  Reached
// through its Statements it is a case BODY, which is C35's fix and not this
// one, and the walk answers nil.  It deliberately has no stop arms of its own
// mirroring sliceEnclosingStmt's (*Block, a case body's *StatementList, a bare
// loop or if body): a statement container between n and a Case can only be
// under Statements, which already answers nil, so a stop would be unreachable
// -- verified by mutation, deleting one changed no test.  It would also point
// the wrong way.  Walking on is the CONSERVATIVE direction here: a container
// nobody has invented yet, holding statements inside a case test, would be
// refused rather than silently hoisted out of the dispatch.
func laterCaseTest(n Node) *Case {
	for cur := n; cur != nil; cur = cur.Parent() {
		c, ok := cur.Parent().(*Case)
		if !ok {
			continue
		}
		for _, e := range c.Exprs {
			if Node(e) != cur {
				continue
			}
			// A Case whose parent is not a Switch is not a shape the parser
			// builds; refuse it rather than guess.
			if sw, ok := c.Parent().(*Switch); ok && len(sw.Cases) > 0 && sw.Cases[0] == c {
				return nil
			}
			return c
		}
		return nil
	}
	return nil
}

// declareIndexTemp inserts `integer <tmp> = idx;` immediately before anchor in
// block and returns the new temp's Source.  Callers rewire the duplicated
// index slot(s) to fresh LValue reads of it (see mkIndexLV) so the original
// side-effecting expression runs exactly once.
func declareIndexTemp(block *Block, anchor Statement, yy yySymType, idx Expression) *Source {
	return declareTempBefore(block, anchor, yy, INTEGER, idx)
}

// declareTempBefore inserts `<t> <tmp> = val;` immediately before anchor in
// block and returns the new temp's Source.  Called more than once for the same
// anchor it keeps call order: each insertion goes directly in front of the
// anchor, so the first caller's declaration ends up first.
func declareTempBefore(block *Block, anchor Statement, yy yySymType, t KeyWord, val Expression) *Source {
	name := yy.lex.nextVar()
	vd := &VariableDecl{yy: yy, Type: t, Name: name}
	src := block.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)
	vd.Source = src
	vd.Value = val
	declStmt := &AStatement{yy: yy, Node: vd}

	for i, st := range block.Statements {
		if st == anchor {
			tail := append([]Statement{declStmt}, block.Statements[i:]...)
			block.Statements = append(block.Statements[:i:i], tail...)
			break
		}
	}
	return src
}

// insertStmtAfter splices st into block directly after anchor.  The companion
// of declareTempBefore, for a lowering that has to run something once the
// anchor statement has finished -- a write-back, in the one caller.
func insertStmtAfter(block *Block, anchor Statement, st Statement) {
	for i, cur := range block.Statements {
		if cur == anchor {
			tail := append([]Statement{st}, block.Statements[i+1:]...)
			block.Statements = append(block.Statements[:i+1:i+1], tail...)
			return
		}
	}
}

// mkIndexLV builds a fresh integer LValue read of the temp declared by
// declareIndexTemp.
func mkIndexLV(yy yySymType, src *Source) *LValue {
	return &LValue{yy: yy, Type: INTEGER, Name: src.Name, Source: src}
}

// hoistSliceIndexTemp declares `integer <tmp> = idx;` immediately before anchor
// in block, then points the slice's duplicated index slot(s) at a read of the
// temp.  For a single-index list assignment Start and Stop are the same node
// (both rewired); for a string replace only Start is duplicated and Stop keeps
// its own value.
func hoistSliceIndexTemp(block *Block, anchor Statement, sl *Slice, idx Expression) {
	src := declareIndexTemp(block, anchor, sl.yy, idx)
	if sl.Start == idx && sl.Stop == idx {
		sl.HoistedIndex = true
	}
	if sl.Start == idx {
		sl.Start = mkIndexLV(sl.yy, src)
	}
	if sl.Stop == idx {
		sl.Stop = mkIndexLV(sl.yy, src)
	}
}

// hoistSliceIndexInline is hoistSliceIndexTemp for a slice inside a repeating
// loop header (while/do condition, for condition or post clause).  Declaring
// `integer <tmp> = idx;` before the loop would pin <tmp> to the entry value;
// instead declare `integer <tmp>;` before the loop and assign `(<tmp> = idx)`
// in the first (Start) slot, reading `<tmp>` in every later slot.  LSL
// evaluates call arguments left-to-right, so the Start slot always runs before
// Stop and before llInsertString's position argument.
func hoistSliceIndexInline(block *Block, anchor Statement, sl *Slice, idx Expression) {
	src := declareTempBefore(block, anchor, sl.yy, INTEGER, nil)
	if sl.Start == idx && sl.Stop == idx {
		sl.HoistedIndex = true
	}
	assign := &CompoundExpression{
		yy: sl.yy,
		Expr: &Binop{
			yy:    sl.yy,
			Op:    '=',
			Left:  mkIndexLV(sl.yy, src),
			Right: idx,
		},
	}
	if sl.Start == idx {
		sl.Start = assign
		sl.InlineStart = true
	}
	if sl.Stop == idx {
		sl.Stop = mkIndexLV(sl.yy, src)
	}
}

// inlineIndexAssignVar extracts a fresh LValue read of `<tmp>` from the
// `(<tmp> = idx)` expression constructed by hoistSliceIndexInline.
func inlineIndexAssignVar(e Expression) *LValue {
	ce, ok := e.(*CompoundExpression)
	if !ok {
		return nil
	}
	b, ok := ce.Expr.(*Binop)
	if !ok || b.Op != '=' {
		return nil
	}
	lv, ok := b.Left.(*LValue)
	if !ok || lv.Type != INTEGER || lv.Source == nil {
		return nil
	}
	return mkIndexLV(lv.yy, lv.Source)
}

func (s *Script) ExpandRange() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Range:
			ex := t.Expand()
			if ex != nil {
				s.changed = true
				if !Replace(t, ex) {
					t.yy.Errorf(E7018, "failed to replace slice")
				}
			}
		}
		return true
	})
}

func (s *Script) ExpandLeftToRight() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*If)
		if !ok || !t.LeftToRight {
			return true
		}
		ex := t.Expand()
		if ex != nil {
			s.changed = true
			if !Replace(t, ex) {
				t.yy.Errorf(E7019, "failed to replace if l2r")
			}
		}
		return true
	})
	s.reparentIfNeeded()
}

// ExpandPureAndIf rewrites "if (a && b && c) { body }" into nested ifs when
// the condition is AND-only (no ||) and has no side effects. This is safe
// because with no side effects, short-circuiting the right side of && produces
// the same result but uses less bytecode. Regular (non-L2R) ifs only.
func (s *Script) ExpandPureAndIf() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*If)
		if !ok || t.LeftToRight || t.Else != nil {
			return true
		}
		// Condition must have && at the outermost level (after stripping parens).
		unwrapped := unwrapExpr(t.Expr)
		b, ok := unwrapped.(*Binop)
		if !ok || b.Op != BOOLEAN_AND {
			return true
		}
		// Condition must be AND-only: no || anywhere in the tree.
		if !isAndOnly(t.Expr) {
			return true
		}
		// Only safe when the condition has no side effects.
		if hasSideEffect(t.Expr) {
			return true
		}
		ex := expandL2RAnd(t.Expr, t.Body.(Statement), t.yy)
		s.changed = true
		if !Replace(t, ex) {
			t.yy.Errorf(E7020, "failed to replace pure-and if")
		}
		return true
	})
	s.reparentIfNeeded()
}

// LowerBitwiseCompoundAssigns rewrites eLSL's bitwise and shift compound
// assignments (&=, |=, ^=, <<=, >>=) into `lhs = lhs op rhs` after
// ExpandStructs has handled struct-array field accesses (which hoist any
// side-effecting index once before expanding).  Keeping them as Binops until
// here preserves them for --pp and gives struct compound assignments
// single-evaluation semantics.
func (s *Script) LowerBitwiseCompoundAssigns() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		b, ok := n.(*Binop)
		if !ok {
			return true
		}
		var baseOp KeyWord
		switch b.Op {
		case AND_ASSIGN:
			baseOp = '&'
		case OR_ASSIGN:
			baseOp = '|'
		case XOR_ASSIGN:
			baseOp = '^'
		case LSHIFT_ASSIGN:
			baseOp = SHIFT_LEFT
		case RSHIFT_ASSIGN:
			baseOp = SHIFT_RIGHT
		default:
			return true
		}
		b.Op = '='
		b.Right = &Binop{
			yy:    b.Right.YY(),
			Op:    baseOp,
			Left:  cloneOperand(b.Left),
			Right: b.Right,
		}
		s.changed = true
		s.needsReparent = true
		return true
	})
}

// structArrayFieldCount returns the number of fields in the struct type backing
// a struct-array LValue, or 0 if p is not a struct array variable.
func (s *Script) structArrayFieldCount(p Expression) int {
	lv, ok := p.(*LValue)
	if !ok || lv.Source == nil {
		return 0
	}
	structName, isArray := structNodeInfo(lv.Source.Node)
	if !isArray || structName == "" {
		return 0
	}
	if s.Globals == nil {
		return 0
	}
	for _, g := range s.Globals.Globals {
		if st, ok := g.(*Struct); ok && st.Name == structName {
			return len(st.Fields)
		}
	}
	return 0
}
