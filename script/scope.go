package script

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/quark-idlemind/elsl/script/definitions"
)

type SideEffect int

const (
	SideEffectUnknown SideEffect = iota
	HasSideEffect
	NoSideEffect
)

type Source struct {
	Uid         UniqueID // Unique ID identifying this item
	Type        KeyWord  // What type of thing this is
	Name        string   // Name of the variable, const, function
	Scope       *Scope
	IsParameter bool // true if this is a parameter; mirrors Uid.Param.
	// Read as "and it is not a parameter" by isGlobalVar, by both of
	// MergeVars' decl collectors and by ElideDeadInits.  Three of those four
	// cannot see a parameter today -- they take the Source off a
	// *VariableDecl, and a parameter's Source hangs off a *Variable -- so
	// setting it keeps those guards honest rather than changing a decision.
	Node       Expression
	Read       int
	Write      int
	Refs       []Ref
	SideEffect SideEffect // $noSideEffect / $hasSideEffect pragma
	Referenced bool       // $reference: keep this function even if unreached
	Idempotent int        // $idempotent state
	// Declared is the $noSideEffect / $hasSideEffect the SCRIPT wrote for
	// this name, or SideEffectUnknown.  SideEffect cannot tell that apart: it
	// is also set from the built-in side-effect lists and by CheckSideEfects'
	// inference.  CSEPureCalls honours a written $hasSideEffect and needs to
	// know it was written.
	Declared SideEffect
}

type Ref struct {
	File   string
	Line   int
	Column int
	LValue bool
}

func (s *Source) IsElided() bool {
	if s == nil {
		return false
	}
	if el, ok := s.Node.(Elider); ok {
		return el.IsElided()
	}
	return false
}

// Elide sets (or clears) the elided mark on the declaration a reference points
// at.  It currently has no caller: its last one was a `Revive` pass in
// optimize-inline.go, deleted 2026-08-05 as dead code, which walked the whole
// tree and did `t.Source.Elide(false)` for every *LValue whose Source was
// elided -- the exact inverse of the elision bookkeeping.  That is the shape to
// reach for if elision is ever suspected of being over-eager: un-elide
// everything still referenced, and see which pass marked it.  Recovering the
// pass itself from git is cheap; knowing that this is how you would investigate
// is what is worth keeping here.
//
// Kept on purpose despite having no caller (decided 2026-12-16, H14): it is the
// setter half of the IsElided accessor pair, and the debugging recipe above
// needs it.  Do not delete it as dead code.
func (s *Source) Elide(v bool) {
	if s == nil {
		return
	}
	if el, ok := s.Node.(Elider); ok {
		el.Elide(v)
	}
}

func (s *Source) Lookup(name string) *Source {
	return s.Scope.Lookup(name)
}
func (s *Source) Add(yy *yySymType, kind KeyWord, name string, node Expression, isParam bool) *Source {

	return s.Scope.add(yy, kind, name, node, isParam)
}

type Scope struct {
	id          string // string unique to this scope
	parent      *Scope
	lex         *yyLex
	Identifiers map[string]*Source
	stencil     bool // scope of a $stencil declaration (see newFunction)

	// instance is the $stencil instantiation this scope was stamped for, on
	// the per-instance copies of the stencil body's scopes that stampStencil
	// makes; nil everywhere else, including on the stencil's own parse-time
	// scope.  It is what lets a diagnostic reported at a stamped node say
	// which stamp it came from -- see stencilInstanceNote (C33).
	instance *StencilInstantiation
}

var (
	// These are my builtin constants.
	// A constant here must be spellable as an LSL string literal.  There is
	// no NULL: it was defined as "\000", but a NUL cannot live in LSL source
	// (the emitted literal was unterminated, and every use of NULL failed
	// with "internal error: generated code failed to re-parse"), and it
	// cannot live in an LSL string at runtime either -- llChar(0) returns the
	// empty string, not a one-character NUL.  So the constant could not be
	// made to work as documented and was removed.
	builtinConstants = map[string]interface{}{
		"SEPARATOR":  "\001",
		"SEPARATOR1": "\001",
		"SEPARATOR2": "\002",
		"SEPARATOR3": "\003",
		"SEPARATOR4": "\004",
	}
)

func argsToParams(yy yySymType, args []map[string]definitions.Type) []*Variable {
	var params []*Variable
	for _, arg := range args {
		for name, p := range arg {
			v := &Variable{
				yy:   yy,
				Type: str2type[p.Type],
				Name: name,
			}
			v.Source = &Source{
				Type: v.Type,
				Name: name,
				Node: v,
			}
			params = append(params, v)
		}
	}
	return params
}

// sortedKeys gives a map's keys in a fixed order, so what is built by ranging
// over it does not depend on the run.  Go randomizes map iteration per range
// statement, so anything ordered by a bare range -- an emitted list, a hoisting
// order, the base order of a later STABLE sort -- differs between two compiles
// of one source.
//
// It is one stdlib call; the name is what earns it a function, since a bare
// slices.Sorted at a call site says what it does and not why it is there.  A
// map range that is NOT ordered through here needs its own reason: either it
// feeds a total comparator, or the result is order-independent.
func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	return slices.Sorted(maps.Keys(m))
}

func (x *yyLex) initScope() {
	x.eventSources = map[string]*Source{}
	x.newScope()
	yy := yySymType{
		file:  "~",
		line:  -1,
		scope: x.scope,
		lex:   x,
	}

	var llConstants bytes.Buffer

	if x.definitions == nil {
		panic("nil definitions")
	}

	// Sorted, not map order.  Each constant's LINE in this synthesized buffer
	// is the position everything declared there reports at, and --attribute
	// prints it, so map order made that output differ on every run of the same
	// compile and left --attribute the one mode that cannot be regression-
	// tested by comparing bytes (C45).  The events and functions below are
	// sorted for the same reason and by the same argument that makes it safe:
	// any order is already reachable, so nothing can depend on one.
	for _, name := range sortedKeys(x.definitions.Constants) {
		c := x.definitions.Constants[name]
		if c.Type == "string" {
			fmt.Fprintf(&llConstants, "$const %s = \"%s\";\n", name, c.Value)
		} else {
			fmt.Fprintf(&llConstants, "$const %s = %s;\n", name, c.Value)
		}
	}
	for _, name := range sortedKeys(x.definitions.Events) {
		e := x.definitions.Events[name]
		x.newEvent(name, argsToParams(yy, e.Arguments))
	}
	for _, name := range sortedKeys(x.definitions.Functions) {
		f := x.definitions.Functions[name]
		if isDeprecated(f.Deprecated) {
			if x.deprecated == nil {
				x.deprecated = map[string]bool{}
			}
			x.deprecated[name] = true
			if use := deprecatedUse(f.Deprecated); use != "" {
				if x.deprecatedUse == nil {
					x.deprecatedUse = map[string]string{}
				}
				x.deprecatedUse[name] = use
			}
		}
		// newFunction registers the function and points nf.Source at the
		// registered Source -- the one every call resolves to.  It used to be
		// overwritten here with a detached copy (zero Uid, nil Scope), so
		// fn.Source and call.Source disagreed for every builtin (G4.3).
		nf := yy.newFunction(yy.makeFunction(str2type[f.Return], name))
		nf.Parameters = argsToParams(yy, f.Arguments)
	}
	// A replacement elslc cannot resolve is worse than none: it sends the
	// author to a name that will not compile.  The check has to run after the
	// loop above because map iteration reaches the replacement in no
	// particular order.
	for name, use := range x.deprecatedUse {
		if _, ok := x.definitions.Functions[use]; !ok {
			delete(x.deprecatedUse, name)
		}
	}
	x.pushImport(sideEffectSource, sideEffectSrc)
	{
		f := yy.newFunction(yy.makeFunction(0, "$error"))
		f.Parameters = []*Variable{
			&Variable{
				yy:   yy,
				Type: STRING,
				Name: "error-message",
			},
		}
	}
	{
		f := yy.newFunction(yy.makeFunction(0, "$warn"))
		f.Parameters = []*Variable{
			&Variable{
				yy:   yy,
				Type: STRING,
				Name: "warning-message",
			},
		}
	}
	{
		f := yy.newFunction(yy.makeFunction(0, "$len"))
		f.Parameters = []*Variable{
			&Variable{
				yy:   yy,
				Type: VOID,
				Name: "value",
			},
		}
	}
	{
		// Make this table driven
		f := yy.newFunction(yy.makeFunction(INTEGER, "_ListIndex"))
		v0 := &Variable{
			yy:   yy,
			Type: LIST,
			Name: "array",
		}
		v0.Source = &Source{
			Type: v0.Type,
			Name: v0.Name,
			Node: v0,
		}
		v1 := &Variable{
			yy:   yy,
			Name: "pattern",
		}
		v1.Source = &Source{
			Type: v1.Type,
			Name: v1.Name,
			Node: v1,
		}
		f.Parameters = []*Variable{v0, v1}
	}
	// Constants are returned in text form and need to be parsed.  This
	// eliminates the need to parse vectors and quaternions.
	x.pushImport("$internal constants$", llConstants.Bytes())
	x.pushImport(missingFunctions, []byte(`
		rotation llNormalizeRot(rotation Rotation);
	`))
	x.pushImport("$missing constants$", []byte(`
		$const VISUAL_ARM_LENGTH = 693;
		$const VISUAL_HAND_SIZE = 675;
		$const VISUAL_HEAD_SIZE = 682;
		$const VISUAL_HEEL_HEIGHT = 198;
		$const VISUAL_HEIGHT = 33;
		$const VISUAL_HIP_LENGTH = 842;
		$const VISUAL_HOVER = 11001;
		$const VISUAL_LEG_LENGTH = 692;
		$const VISUAL_MALE = 80;
		$const VISUAL_NECK_LENGTH = 756;
		$const VISUAL_PLATFORM_HEIGHT = 503;
		$const VISUAL_SHOE_HEIGHT = 616;
		$const VISUAL_TORSO_LENGTH = 38;
		$const VISUAL_WAIST_HEIGHT = 814;
	`))
	x.pushImport("$test functions$", []byte(`
		integer _new_integer(integer v);
		float _new_float(float v);
		string _new_string(string v);
		key _new_key(key v);
		vector _new_vector(vector v);
		quaternion _new_quaternion(quaternion v);
		list _new_list(list v);
	`))

	for name, val := range builtinConstants {
		switch value := val.(type) {
		case string:
			yy.newConst(name, &StringConstant{yy: yy, Val: value}).internal = true
		case int:
			yy.newConst(name, &IntConstant{yy: yy, Val: int32(value)}).internal = true
		case float64:
			yy.newConst(name, &FloatConstant{yy: yy, Val: value}).internal = true
		}
	}
}

// isDeprecated reads the definitions' `deprecated` field, which is typed `any`
// because the upstream file uses a bare `true` in some places and an object in
// others.  Anything present and not false counts.
func isDeprecated(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	}
	return true
}

// deprecatedUse reads the replacement out of the definitions' object form of
// `deprecated`, which upstream writes as
//
//	deprecated:
//	    use: ll.SetLinkPrimitiveParamsFast
//
// It returns "" for the bare `deprecated: true` form, which names no
// replacement -- 20 of the 35 deprecated builtins are in that state, so a
// message that assumes one exists would be inventing it.
//
// The name is in SLua's spelling.  LSL's spelling of the same builtin is the
// same name without the dot, and nothing else in the field needs translating.
func deprecatedUse(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	s, _ := m["use"].(string)
	if strings.HasPrefix(s, "ll.") {
		s = "ll" + s[len("ll."):]
	}
	return s
}

var str2type = map[string]KeyWord{
	"integer":    INTEGER,
	"float":      FLOAT,
	"string":     STRING,
	"key":        LLKEY,
	"vector":     VECTOR,
	"quaternion": QUATERNION,
	"rotation":   QUATERNION,
	"list":       LIST,
	"void":       0,
}

func (s *Scope) Add(yy *yySymType, kind KeyWord, name string, node Expression) *Source {
	return s.add(yy, kind, name, node, false)
}

func (s *Scope) add(yy *yySymType, kind KeyWord, name string, node Expression, isParam bool) *Source {
	uid := UniqueID{
		Scope: s.id,
		Name:  name,
		Param: isParam,
	}
	// Normally each identifier should only be declared once except in the
	// case of functions:
	//	foo();
	//	foo() {... }
	// The first one has no body so this is just a forward declaration.  If
	// the Node is a Fuction without any body then it was the forward
	// declaration and can be ignored.  If not there is some internal error.
	/*
		if src := s.lex.uid2source[uid]; src != nil {
			f, ok := src.Node.(*Function)
			if !ok || f.Body != nil {
				node.YYp().Errorf(E7028, "%s:%d:%d: %v added twice\n%#v\n%#v", yy.file, yy.line, yy.column, uid, src.Node, node)
			}
		}
	*/

	src := &Source{
		Type:        kind,
		Name:        name,
		Node:        node,
		Scope:       s,
		Uid:         uid,
		IsParameter: isParam,
	}
	s.lex.uid2source[uid] = src

	yy.lex.addRef(src.Uid, Location{
		File:   yy.file,
		Line:   yy.line,
		Column: yy.column,
	})
	s.Identifiers[name] = src

	switch t := node.(type) {
	case *Variable:
		t.yy = *yy
		t.Source = src
	case *VariableDecl:
		t.yy = *yy
		t.Source = src
	case *Function:
		t.yy = *yy
		t.Source = src
	case *EventDecl:
		// It is not allowed to use event names for variables so
		// we always look here first
		s.lex.eventSources[name] = src
		t.Source = src
	case *Label:
		t.Source = src
		// Keep nextLabel from minting a name this script already uses.
		s.lex.addLabelName(name)
	case *Const, *State, *Struct, *Stencil, *StencilInstantiation:
	default:
		fmt.Fprintf(s.lex.output, "// ignore %s %T %v\n", name, node, node)
	}
	return src
}

// Lookup only looks at the current scope level.  It does not examine
// higher level scopes.
func (s *Scope) Lookup(name string) *Source {
	if src := s.lex.eventSources[name]; src != nil {
		return src
	}
	return s.Identifiers[name]
}

func (yy *yySymType) Lookup(name string) *Source {
	for s := yy.scope; s != nil; s = s.parent {

		if src := s.Lookup(name); src != nil {
			yy.lex.addRef(src.Uid, Location{
				File:   yy.file,
				Line:   yy.line,
				Column: yy.column,
			})
			return src
		}
	}
	return nil
}

// lookupForward resolves, after the whole file is parsed, a name the parser
// left unbound because nothing of that name was in scope where it was used.
// Only a name declared at GLOBAL scope -- a global variable, a function, a
// global $const -- may be used before its declaration: SL lets a function
// read a global declared below it.  A local is in scope from the end of its
// declaration (C106), so a local the plain Lookup would find now was declared
// AFTER the use, and SL says "Name not defined within scope" (C119).  Such a
// local is skipped, not returned: the search goes on outward, so a global of
// the same name declared later in the file is still found, as SL finds it.
//
// Every post-parse resolution of an unbound reference goes through here:
// BasicChecks' late bind, and the passes that run before it and need the type
// early (ResolveFieldRefs, ResolveStructArrayRefs, backfillLValue,
// Range.Expand).
func (yy *yySymType) lookupForward(name string) *Source {
	for s := yy.scope; s != nil; s = s.parent {
		src := s.Lookup(name)
		if src == nil {
			continue
		}
		if src.Scope != nil && src.Scope.parent != nil {
			continue // a local declared after the use: not yet in scope
		}
		yy.lex.addRef(src.Uid, Location{
			File:   yy.file,
			Line:   yy.line,
			Column: yy.column,
		})
		return src
	}
	return nil
}

// constRef returns the *LValue that names a $const, or nil when name is not
// one (so the caller falls back to the ordinary variable path).
//
// This replaces lookupConst, which returned cloneExpr(src.Node.(*Const).Value)
// -- the parser SUBSTITUTED the value as it parsed, so the name the author
// wrote never entered the AST and no printer could recover it (P1/U3).  The
// substitution itself has not gone anywhere: ExpandConst (optimize-const.go)
// walks every *LValue whose Source.Node is a *Const and replaces it with
// cloneExpr of the value, from Translate, in every mode -- including --noopt,
// because a $const is an eLSL construct and substitution IS its lowering.  A
// const NAME cannot survive into emitted standard LSL; what U3 buys is that it
// survives into the TREE, where --pp (which returns before Translate) and a
// future eLSL printer can see it.
//
// The clone lookupConst did has MOVED rather than gone: cloneExpr in
// ExpandConst is the same guard at the other end of the same wire.  Both exist
// because handing out the *Const's own Value node puts one node in several
// places -- it then has two parents, a Node carries one .parent, and reparent()
// leaves stale pointers that make Replace() fail (bbcef29: FloatConstant ->
// IntConstant inside a <0.0, 0.0, 0.0> vector).  This function hands out no
// piece of the *Const at all, only a reference to it, so there is nothing here
// to share.
//
// newLValue is deliberately NOT used, and its *Const arm is left as it is: it
// refuses a scalar const with E1052 "not a variable", which is the right answer
// for the callers that resolve an lvalue in a position a $const cannot occupy
// (`A.x`, a field base, keeps saying exactly that).  This is the READ position,
// which is the one position where a const name is not a mistake.
func (yy *yySymType) constRef(name string) *LValue {
	src := yy.Lookup(name)
	if src == nil || src.Type != CONST {
		return nil
	}
	c, ok := src.Node.(*Const)
	if !ok || c.Value == nil {
		// A CONST scope entry always carries a *Const with a value; if one
		// ever does not, leave it to newLValue rather than build an untyped
		// reference to nothing.
		return nil
	}
	// The reference is typed by the VALUE, so every parse-time type rule that
	// used to see the substituted literal -- doBinop's result type, checkList,
	// a typecast -- still sees the same type.
	return &LValue{
		yy:     *yy,
		Type:   c.Value.GetType(),
		Name:   name,
		Source: src,
	}
}

// lookupConstComponent folds `NAME.FIELD` where NAME is a $const vector or
// rotation, returning nil when it is anything else (so the caller falls back
// to the ordinary variable path).
//
// A $const is not a variable, and the field-access rule resolves its base
// through newLValue -- which reports "V: not a variable vector" and stops.  So
// a component of a constant vector could not be read AT ALL, in a $const
// initializer or anywhere else, even though it is as constant as the vector
// (U5).  It cannot be handled by building the ordinary `.` Binop over the
// const's value either: the base of a component access has to be an lvalue in
// LSL, so an unfolded `<1,2,3>.x` reaching the output is a syntax error at
// upload.  It is folded HERE, at the only point where both the name and its
// value are in hand, or not admitted at all.
//
// A component is a float32 slot, so the value is the NARROWED one -- the same
// store rule toFloat and floatSlotConst apply to a component written as an
// integer, and the same one foldComponent applies to a folded one.  That is
// why this evaluates through evalFloatWide/f32Store rather than constEval:
// `$const B = <210.0/255.0, 1.0, 1.0>;` holds an unfolded component (there is
// no float32 literal for the double), and B.x is nonetheless a perfectly good
// float32 constant.
func (yy *yySymType) lookupConstComponent(name, field string) Expression {
	src := yy.Lookup(name)
	if src == nil || src.Type != CONST {
		return nil
	}
	var comp Expression
	// constShape, not .Value: since P1/U4 a $const stores the expression, so
	// `$const V = W;` naming another const vector holds an *LValue and only the
	// evaluated value has components at all.  The fallback keeps the D46 case
	// below working -- constEval declines a vector with a component that has no
	// float32 literal, and evalFloatWide is what handles that.
	switch v := constShape(src.Node.(*Const)).(type) {
	case *Vector:
		switch field {
		case "x":
			comp = v.X
		case "y":
			comp = v.Y
		case "z":
			comp = v.Z
		default:
			yy.Errorf(E3035, "vector element must be x, y, or z, not %s", field)
			return &FloatConstant{yy: *yy}
		}
	case *Quaternion:
		switch field {
		case "x":
			comp = v.X
		case "y":
			comp = v.Y
		case "z":
			comp = v.Z
		case "s":
			comp = v.S
		default:
			yy.Errorf(E3036, "rotation element must be x, y, z, or s, not %s", field)
			return &FloatConstant{yy: *yy}
		}
	default:
		return nil
	}
	// A component that does not evaluate can only come from a const whose own
	// initializer was already refused, so leave that case to the path below
	// and let it report in the ordinary way.
	f, ok := evalFloatWide(comp)
	if !ok {
		return nil
	}
	return &FloatConstant{yy: *yy, Val: f32Store(f)}
}

// declaredAt returns a "; previously declared at file:line" suffix for a
// redeclaration message, or "" when the earlier declaration carries no usable
// position (a synthesized node, or an internal pseudo-file like
// "$internal events$").
func declaredAt(node Node) string {
	if node == nil {
		return ""
	}
	yy := node.YY()
	if yy.line == 0 || isInternalName(yy.file) {
		return ""
	}
	if yy.file == "" {
		return fmt.Sprintf("; previously declared at line %d", yy.line)
	}
	return fmt.Sprintf("; previously declared at %s:%d", yy.file, yy.line)
}

// sameConstExpr reports whether two $const initializers that constEval could
// not compare are the same value anyway.
//
// constEval compares VALUES, and a constant expression does not always have
// one to compare: `512.0 / 303.0` stays in source form because no float32
// literal denotes the double it evaluates to (D46).  Two declarations of that
// same const -- what a header included twice gives you -- would otherwise be
// reported as a change from a value to itself.
//
// Float arithmetic is evaluated at double precision, which is what SL does
// with it, so two spellings of one value agree.  Anything else has to agree on
// its printed form AND its type: this is a tie-breaker for a comparison that
// already failed, and it must not start calling two different types equal --
// naming those is what E1041 is for.
func sameConstExpr(a, b Expression) bool {
	if a == nil || b == nil {
		return false
	}
	if a.GetType() == FLOAT && b.GetType() == FLOAT {
		if av, ok := evalFloatWide(a); ok {
			if bv, ok := evalFloatWide(b); ok {
				return av == bv
			}
		}
	}
	return a.GetType() == b.GetType() && a.String() == b.String()
}

func (yy *yySymType) addIdentifier(kind KeyWord, name string, node Expression) *Source {
	return yy._addIdentifier(kind, name, node, false)
}

func (yy *yySymType) _addIdentifier(kind KeyWord, name string, node Expression, isParam bool) *Source {
	src := yy.scope.Lookup(name)
	if src == nil {
		src = yy.builtinConstNamed(node, name)
	}
	if src != nil {
		if src.Type == kind && kind == CONST {
			left := src.Node.(*Const).Value
			right := node.(*Const).Value
			v := constEval(&Binop{
				Op:    EQ,
				Left:  left,
				Right: right,
			})
			switch c := v.(type) {
			case *IntConstant:
				if c.Val == 0 {
					yy.Errorf(E1040, "const %s changed value from %v to %v%s", name, left, right, declaredAt(src.Node))
				}
			default:
				// The two values are not even comparable, which is why
				// constEval declined: they have different types, so the value
				// certainly changed.  The old message ended in a bare "%T" of
				// the failed comparison -- "<nil>" for every input found that
				// reaches here, and about the compiler rather than about the
				// program either way (U17).  Name the two TYPES
				// instead; that is the fact the author is missing, and it is
				// what makes this message different from E1040's.
				//
				// Unless they are the same constant expression, which constEval
				// also declines to compare -- an initializer that has no
				// literal spelling has no comparable value either -- and which
				// a header included twice produces.  Reporting THAT as a value
				// change from a thing to itself is the message this arm exists
				// to avoid.
				if sameConstExpr(left, right) {
					break
				}
				yy.Errorf(E1041, "const %s changed value from %v %v to %v %v%s",
					name, left.GetType(), left, right.GetType(), right, declaredAt(src.Node))
			}
		} else if _, ok := src.Node.(*EventDecl); ok {
			yy.Errorf(E1042, "%s: reserved word", name)
		} else if src.Type == kind {
			yy.Errorf(E1043, "redeclaration of %v %s%s", kind, name, declaredAt(src.Node))
		} else {
			yy.Errorf(E1044, "redeclaration of %v %s as %v %s%s", src.Type, src.Name, kind, name, declaredAt(src.Node))
		}
		// The declaration was REFUSED: it is not added, so the name goes on
		// meaning what it already meant.  When that is not something a
		// variable reference can bind to -- a built-in function, an event, a
		// $struct -- every later use of the name reports again, describing a
		// consequence of the error just reported (U17).  Remember the name so
		// newLValue can keep quiet about it.
		//
		// A surviving *Variable / *VariableDecl / *Const is deliberately NOT
		// recorded: uses of those bind (or, for a write to a $const, earn a
		// genuine E1052 that has nothing to do with the redeclaration), so
		// suppressing there would hide a second, real mistake.
		switch src.Node.(type) {
		case *Variable, *VariableDecl, *Const:
		default:
			if yy.lex.refused == nil {
				yy.lex.refused = map[string]bool{}
			}
			yy.lex.refused[name] = true
		}
		yy.lex.debugf("Found %v already\n", name)
		return src
	}
	return yy.scope.add(yy, kind, name, node, isParam)
}

// builtinConstNamed returns the builtin constant (PI, TRUE, EOF ...) that a
// local variable or parameter called name would shadow, or nil.
//
// Scope.Lookup sees one scope only, and the builtin constants live in the root,
// so a global of that name is already refused as a redeclaration while a local
// or a parameter got past it.  Second Life refuses all three with `Syntax
// error`, optimized or not, because a constant is a keyword to its parser
// (U23).  Routing the local through the same E1044 as the global says the same
// thing about the same mistake.
func (yy *yySymType) builtinConstNamed(node Expression, name string) *Source {
	switch node.(type) {
	case *Variable, *VariableDecl:
	default:
		return nil
	}
	root := yy.scope
	for root != nil && root.parent != nil {
		root = root.parent
	}
	if root == nil || root == yy.scope {
		return nil
	}
	if src := root.Identifiers[name]; src != nil {
		if c, ok := src.Node.(*Const); ok && c.internal {
			return src
		}
	}
	return nil
}

func isInternalName(s string) bool {
	return s == "~" || (s != "" && s[0] == '$' && s[len(s)-1] == '$')
}

// reportedNonConst records value as a $const initializer already refused for
// not being constant, and reports whether it had ALREADY been recorded.
//
// One initializer is examined twice.  The grammar action for `$const A = e;`
// (and for the `?=` form) asks constEval to fold e, and when the fold yields
// nothing the const takes the expression itself as its value -- so the action
// asks isConstExpr whether that is allowed and reports E0008/E0009 if it is
// not.  It then hands the very same node to newConst, which asks isConstExpr
// again and reported E3022 about it: one mistake, two messages, at two
// positions (C53).
//
// The line drawn is the one U15 drew for `unknown struct type`: the site that
// can SAY WHAT IS WRONG keeps the message.  The action names the offending
// expression and what kind of thing it is -- "llGetTime() is a function call",
// with the $NaN remedy where that applies -- and stands at the initializer.
// E3022 is the bare sentence at the const's own name, and says strictly less
// about strictly the same node, so it defers.
//
// It defers to a REPORT, not to the shape of the input, which is why the
// record is keyed on the initializer NODE rather than simply switched off in
// newConst:
//
//   - two bad consts are two nodes and two messages, since the record is per
//     initializer and not "the file has said this once";
//   - a value that reaches newConst WITHOUT having been offered to isConstExpr
//     first -- one constEval folded to something still not constant, or a
//     future caller that does no checking of its own -- is unrecorded, and
//     E3022 is the only diagnostic it will ever get.
//
// Nothing in the test suite reaches that second case today: with the Errorf
// below replaced by a panic the whole package still passed, so E3022 is a
// backstop rather than a message a user sees.  It stays because deleting it
// would put newConst's callers on trust; it costs one map lookup, on a path
// that has already failed to compile.
//
// Suppression can never silence a compile: nothing is suppressed until
// something has been reported, so lex.fatal is already set.
func (yy *yySymType) reportedNonConst(value Expression) bool {
	if yy.lex == nil {
		return false
	}
	if yy.lex.nonConstInits == nil {
		yy.lex.nonConstInits = map[Expression]bool{}
	}
	seen := yy.lex.nonConstInits[value]
	yy.lex.nonConstInits[value] = true
	return seen
}

func (yy *yySymType) newConst(name string, value Expression) *Const {
	c := &Const{
		yy:       *yy,
		Name:     name,
		Value:    value,
		internal: isInternalName(yy.file),
	}
	// isConstExpr, not isConstant: a $const's value is never emitted where a
	// literal is required -- the name is replaced by the expression at each
	// use -- so a constant expression that has no literal spelling is a
	// perfectly good const.  The two grammar actions that build one ask the
	// same question, so this and E0008/E0009 agree on every initializer they
	// have already refused -- and defer to it, which is what reportedNonConst
	// records.
	if !isConstExpr(value) && !yy.reportedNonConst(value) {
		yy.Errorf(E3022, "consts must be constants")
	}
	yy.addIdentifier(CONST, name, c)
	return c
}

func (s *State) add() {
	scope := s.yy.scope
	for scope.parent != nil {
		scope = scope.parent
	}
	if src := scope.Lookup(s.Name); src != nil {
		switch src.Node.(type) {
		case *EventDecl:
			s.yy.Errorf(E1045, "%s: reserved word", s.Name)
		case *State:
			s.yy.Errorf(E1046, "redeclaration of state %s%s", s.Name, declaredAt(src.Node))
		default:
			s.yy.Errorf(E1047, "redeclaration of %s%s", s.Name, declaredAt(src.Node))
		}
		return
	}
	scope.Add(&s.yy, 0, s.Name, s)
}

// missingFunctions is the pseudo-file initScope declares the Second Life
// builtins through that the published definitions omit.  It is one of the two
// places isSLBuiltin looks; see there.
const missingFunctions = "$missing functions$"

// isSLBuiltin reports whether src stands for a function Second Life provides
// itself, as opposed to one this script declared or one elslc invented for its
// own use.
//
// SL's set is the loaded definitions plus whatever `$missing functions$`
// patches in, and NOTHING else.  In particular `_ListIndex` and the `_new_*`
// helpers are elslc's own prototypes, registered in the same root scope from
// the same initScope: a script that defines a function by one of those names
// emits plain LSL that SL compiles, so refusing it would stop a working script
// building.  Erring generous here costs a script that would have uploaded; the
// other direction only costs a diagnostic SL will raise anyway.
func (yy *yySymType) isSLBuiltin(src *Source) bool {
	if _, ok := src.Node.(*Function); !ok {
		return false
	}
	if yy.lex != nil && yy.lex.definitions != nil {
		if _, ok := yy.lex.definitions.Functions[src.Name]; ok {
			return true
		}
	}
	return src.Node.YY().file == missingFunctions
}

func (yy *yySymType) newFunction(f *Function) *Function {
	src := yy.Lookup(f.Name)
	if src != nil {
		switch f2 := src.Node.(type) {
		case *Function:
			switch {
			case f.Body != nil && yy.isSLBuiltin(src):
				// A DEFINITION, which is emitted, and which Second Life
				// then refuses -- "Name previously declared within scope",
				// measured 2026-08-04 (C37) -- because the builtin holds
				// the name in an outer scope there too.
				//
				// _addIdentifier never saw this: it tests Scope.Lookup,
				// which is the one scope, and the builtins are in the root
				// while a user global is in a child.  newFunction is the
				// only caller that walks the chain, and having found the
				// builtin it asked only whether the SIGNATURES matched --
				// so the natural way to write the mistake, with the same
				// signature, went through, and the other way was blamed on
				// a redeclaration the author never wrote.
				//
				// A bodyless PROTOTYPE is deliberately not caught: that is
				// how a script announces a function elslc does not know
				// about (the elslsim-only simSetTime / simAutoAdvance --
				// README, "The elslsim Simulator"), and under elslsim,
				// where those names ARE registered, the prototype and the
				// builtin have to coexist.  It compiles to nothing, so
				// there is no emitted declaration to collide with anything.
				yy.Errorf(E1057, "%s: Second Life provides a function of this name; rename this one", f.Name)
			case !f.Same(f2):
				yy.Errorf(E1048, "redeclaration of %v %s as %v %s%s", src.Type, src.Name, f.Return, f.Name, declaredAt(src.Node))
			}
			if f.Body == nil {
				return f
			}
		default:
			yy.Errorf(E1049, "redeclaration of %v %s as %v %s()%s", src.Type, src.Name, f.Return, f.Name, declaredAt(src.Node))
		}
	}

	// Always add functions at the global level -- except inside a $stencil
	// declaration, where a member function registers at the stencil's own
	// scope so same-named members of different stencils cannot collide.
	// ExpandStencils re-registers each stamped clone globally under its
	// instance-qualified name.
	s := yy.scope
	for s.parent != nil && !s.stencil {
		s = s.parent
	}
	s.Add(yy, f.Return, f.Name, f)
	return f
}

// attrNeedsBody refuses $inline or $no_inline written in front of a
// global_function that yielded no function to mark -- a forward declaration
// (`f(integer n);`) or $getPrimNames.  Both attributes say how a BODY is
// compiled, and neither of those forms has one; before this the grammar
// dereferenced the nil and the compiler died with a Go stack trace.
//
// Refusing rather than carrying the attribute over to a later definition is
// deliberate.  eLSL needs no forward declaration to call a function defined
// further down -- declaration order does not matter (README, "Declaration
// Order") -- so the documented use of the bodyless form is announcing a
// built-in that elslc does not know about, and such a function never has a
// definition here to carry anything to and could not be inlined if it did.
// Accepting it would therefore mean accepting an attribute that silently does
// nothing, which is a worse answer than a message.
func (yy *yySymType) attrNeedsBody(attr string) {
	yy.Errorf(E4069, "%s applies to a function body and there is none here; write %s on the definition", attr, attr)
}

func (yy *yySymType) makeFunction(kind KeyWord, name string) (f *Function) {
	return &Function{
		yy:     *yy,
		Return: kind,
		Name:   name,
	}
}

func (x *yyLex) newEvent(name string, params []*Variable) {
	x.newEventAt(&yySymType{
		lex:   x,
		file:  "$internal events$",
		line:  1,
		scope: x.scope,
	}, name, params)
}

func (x *yyLex) newEventAt(loc *yySymType, name string, params []*Variable) {
	yy := *loc
	yy.lex = x
	yy.scope = x.scope
	if src := x.scope.Lookup(name); src != nil {
		existing, ok := src.Node.(*EventDecl)
		if !ok {
			yy.Errorf(E1059, "redeclaration of %s as event %s%s", src.Name, name, declaredAt(src.Node))
			return
		}
		mismatch := len(existing.Parameters) != len(params)
		if !mismatch {
			for i, p := range params {
				if p.Type != existing.Parameters[i].Type {
					mismatch = true
					break
				}
			}
		}
		if mismatch {
			yy.Errorf(E1050, "redeclaration of event %s with different signature", name)
		}
		return
	}
	e := &EventDecl{
		yy:         yy,
		Name:       name,
		Parameters: params,
	}
	x.scope.Add(&yy, 0, name, e)
}

// adoptEvents re-declares in x every event `from` knows and x does not.
//
// A `$event` declaration extends the event namespace for one compile and is NOT
// emitted -- it cannot be, it is not standard LSL.  So the generated text names
// a handler whose declaration went with the source, and a fresh lexer reading
// that text rejects it as an unknown event (SetTypes, E1039).  That is the
// emitted code being judged against a namespace narrower than the one it was
// compiled in, not a miscompile, and reparse would report a valid script as an
// internal error.  Copying the declarations across is what makes the two
// namespaces the same.
//
// Built-in events are already in x from the definitions and are skipped by
// name, so this adds only what `$event` added.  Nothing is shared between the
// two trees: the parameters are rebuilt against x's scope, because a Variable
// carries the yy of the lexer that made it.
func (x *yyLex) adoptEvents(from *yyLex) {
	if from == nil {
		return
	}
	for name, src := range from.eventSources {
		if x.eventSources[name] != nil {
			continue
		}
		// Redundant, and kept as a sanity guard rather than because it can
		// fire: eventSources is written at exactly one place (Scope.Add's
		// *EventDecl arm), so every Node in it is an *EventDecl.
		ed, ok := src.Node.(*EventDecl)
		if !ok {
			continue
		}
		yy := &yySymType{
			lex:   x,
			file:  "$internal events$",
			line:  1,
			scope: x.scope,
		}
		params := make([]*Variable, 0, len(ed.Parameters))
		for _, p := range ed.Parameters {
			v := &Variable{yy: *yy, Type: p.Type, Name: p.Name}
			v.Source = &Source{Type: v.Type, Name: v.Name, Node: v}
			params = append(params, v)
		}
		x.newEvent(name, params)
	}
}

func (yy *yySymType) newVar(kind KeyWord, name string) *Variable {
	v := &Variable{
		yy:   *yy,
		Type: kind,
		Name: name,
	}
	yy.addIdentifier(kind, name, v)
	return v
}

func (yy *yySymType) newParam(kind KeyWord, name string) *Variable {
	v := &Variable{
		yy:   *yy,
		Type: kind,
		Name: name,
	}
	yy._addIdentifier(kind, name, v, true)
	return v
}

func (yy *yySymType) newStructParam(structName string, isArray bool, name string) *Variable {
	v := &Variable{
		yy:         *yy,
		Type:       LIST,
		Name:       name,
		StructName: structName,
		IsArray:    isArray,
	}
	yy._addIdentifier(LIST, name, v, true)
	return v
}

func (yy *yySymType) newString(name string) *Variable { return yy.newVar(KeyWord(STRING), name) }

// blockBody normalizes a compound-statement body (an if arm, or a while, for
// or do body) to a *Block, so the tree says what the printed braces say and a
// later pass always has a statement list to insert into.
//
// A body written with braces does NOT arrive as a bare *Block: the
// `startscope block` production wraps it in an *AStatement.  Unwrap that
// rather than nesting a second Block around it -- the extra layer leaves the
// real block's parent pointing at the wrapper instead of the If, which costs
// Block.String its "} else" spacing and changes what the block-structure
// passes see.
//
// The wrap is RECORDED rather than dropped (P1 U8): the returned *Block carries
// braceless, so the tree no longer loses the fact that the author wrote no
// braces, while every pass keeps seeing the same shape e5db0da gave it.
//
// Neither pass-through arm sets it, for two DIFFERENT reasons.  The *AStatement
// arm is a body the author braced -- `startscope block` is the only production
// that makes one, so a braced body always arrives wrapped.  A bare *Block is not
// a braced body at all: measured over the suite and the corpus, the only shape
// that reaches that arm is a `$switch` used as a braceless body, whose *Block is
// the switch production's own synthesis (grammar.y:1677-1698).  That block is out
// of P1's scope by section 9.3 of the plan, so it stays false here rather than
// being claimed as the author's.
func blockBody(yy *yySymType, s Statement) Statement {
	switch t := s.(type) {
	case *Block:
		return t
	case *AStatement:
		if b, ok := t.Node.(*Block); ok {
			return b
		}
	}
	b := yy.newBlock([]Statement{s})
	b.braceless = true
	return b
}

func (yy *yySymType) newBlock(s []Statement) *Block {
	if yy.scope == nil {
		panic("new block no scope")
	}
	return &Block{
		yy:         *yy,
		Statements: s,
	}
}

func (yy *yySymType) newLValue(name string) (l *LValue) {
	if yy.lex == nil {
		fmt.Fprintf(os.Stdout, "// newLValue called for %s with no lexor\n", name)
	}
	yy.lex.debugf("\nnewLValue(%s)\n\n", name)
	defer func() {
		yy.lex.debugf("newLValue(%s) -> %s %v\n", name, l.Name, l.Type)
	}()
	src := yy.Lookup(name)
	if src == nil {
		// yy.Errorf(E1051, "%s: undefined", name)
		yy.lex.debugf("Not defined\n")
		return &LValue{yy: *yy, Name: name}
	}
	var kind KeyWord
	switch t := src.Node.(type) {
	case *Variable:
		yy.lex.debugf("Variable: %v\n", t)
		kind = t.Type
	case *VariableDecl:
		yy.lex.debugf("VariableDecl: %v\n", t)
		kind = t.Type
	case *Const:
		// constShape, not t.Value: since P1/U4 a $const stores the expression,
		// so `$const L1 = L0;` is an *LValue here and `$const T = "ab" + "cd";`
		// a *Binop, and both would be refused as "not a variable" for the shape
		// of the initializer rather than for its type.  E1052 still fires for
		// every type it fired for -- the two admitted kinds are exactly the two
		// the caller can use.
		switch c := constShape(t).(type) {
		case *List:
			kind = LIST
		case *StringConstant:
			kind = STRING
		default:
			var ct KeyWord
			if c != nil {
				ct = c.GetType()
			}
			yy.Errorf(E1052, "%s: not a variable %v", name, ct)
			return &LValue{yy: *yy, Name: name}
		}
	default:
		yy.lex.debugf("Not a variable\n")
		// A name whose own DECLARATION was already refused still resolves to
		// whatever it collided with, so every later USE says "not a variable"
		// about a thing the author never meant to name.  One refused
		// declaration then reads as one error plus N consequences, with the
		// real one first and buried under them (U17).  The refusal said
		// everything these would -- fix it and they all go -- so say nothing.
		if !yy.lex.refused[name] {
			yy.Errorf(E1053, "%s: not a variable, is %s%s", name, userKind(t), declaredWhere(t))
		}
		return &LValue{yy: *yy, Name: name}
	}
	yy.lex.debugf("Declare %v as %v\n", name, kind)
	return &LValue{
		yy:     *yy,
		Type:   kind,
		Name:   name,
		Source: src,
	}
}
