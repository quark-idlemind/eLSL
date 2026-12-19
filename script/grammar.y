%{
package script

import (
	"bytes"
	"fmt"
	"io"
	"text/template"
)

func mkpretty(v interface{}) string {
	return fmt.Sprintf("%+v", v)
}

func setScope(yyVAL *yySymType, yylex yyLexer, yy []yySymType) *yyLex {
	lex := yylex.(*yyLex)
	for i := range yy {
		if i == 0 {
			continue
		}
		if yy[i].scope == nil {
			yy[i].scope = lex.scope
		}

		if lex.scope == nil {
			lex.Errorf(E7001, "lex missing scope")
		}
		if yy[i].lex == nil {
			// This reduces the pain of displaying these,
			// sonewhat.
			yy[i].lex = lex
			yy[i].scope = nil
			// panic(fmt.Sprintf("%s:%d: %d Missing lexor\n%s", yy[i].file, yy[i].line, i, mkpretty(yy[i])))
			yy[i].Errorf(E7002, "Missing lexer!")
		}
	}
	return lex
}

// posAt moves a node's reported position onto the keyword that introduced it.
// Exactly two nodes need it, and for one reason: a *Case is built from the
// empty `startscope` production that opens its scope, and switch_cases builds
// the *Switch out of its FIRST CASE, so both take their position from that
// production -- the line of the switch body's '{', and an uninitialized column
// that printed as 0.  Every diagnostic reported at a Switch names the keyword
// instead ($returnSwitch, "unexpanded switch") (T13), and E3005 ("two default
// cases") named neither the line nor the column of the duplicate it is about
// until a Case did too (C44).
//
// Only the position moves.  Replacing the whole yySymType would also move the
// scope, and the scope has to stay the one startscope opened: Switch.Expand
// registers the `__sw__` temporary in s.yy.scope, Case.AsBlock builds the
// lowered Block out of c.yy with the scope included, and Errorf reads
// yy.scope.stencilInstance() for the stamp attribution.
//
func posAt(n Node, kw yySymType) {
	yy := n.YYp()
	yy.file = kw.file
	yy.line = kw.line
	yy.column = kw.column
}

type primName struct {
	Required bool
	Name     string
	Var      string
}

type primNames struct {
	Check bool
	Names []primName
}

const primTemplate = `
{{if .Check}}integer missingPrims;
{{end}}{{range .Names}}integer {{.Var}};
{{end}}{{$check := .Check}}
_getPrimNames() {
	integer _gpnN = llGetNumberOfPrims();{{if $check}}
	missingPrims = {{len .Names}};{{end}}
	integer _gpnP;
	while (++_gpnP <= _gpnN) {
		string __gpnName = llGetLinkName(_gpnP);
{{- range $x, $n := .Names}}{{/* { matches the close brace on the next line. */}}
		{{if $x}}} else {{end}}if (__gpnName == "{{$n.Name}}" && {{$n.Var}} == 0) {
			{{$n.Var}} = _gpnP;{{if $check}} missingPrims -= 1;{{end}}
{{- end}}
		}
	}
{{- if .Check}}{{- range .Names}}{{if .Required}}
	if ({{.Var}} == 0) llOwnerSay("Required prim '{{.Name}}' is missing");
{{- end}}{{end}}{{end}}
}

$init {
	_getPrimNames();
}
`

func (p *primNames) emit(w io.Writer) {
	template.Must(template.New("t").Parse(primTemplate)).Execute(w, p)
}

// structNodeInfo returns the StructName and IsArray for a VariableDecl or
// Variable node, supporting both local/global variables and function parameters.
func structNodeInfo(node Node) (structName string, isArray bool) {
	switch n := node.(type) {
	case *VariableDecl:
		return n.StructName, n.IsArray
	case *Variable:
		return n.StructName, n.IsArray
	}
	return "", false
}

// plainTarget returns the *LValue that a BINDING position requires.
//
// Several rules take an `lvalue` but can only bind a plain NAME: `$range`,
// `$egnar` and `$find` hand the target to generated code that assigns to it by
// name.  `lvalue` has five productions and only the bare-identifier one yields
// an *LValue -- a vector or rotation component and a struct field yield a
// *Binop or a *StructFieldRef, a constant name yields the constant itself, and
// an already-diagnosed `somelist.foo` yields nil -- so asserting rather than
// checking panicked the compiler on `for v.x = $range(L)` (C27).
//
// ok is false, and E3030 has been reported at yy, when anything but a plain
// name was written there.  A nil *LValue with ok true is the `$_` discard
// marker, which the two-target forms accept; it must pass through unchanged.
//
// The constant is now refused EXPLICITLY.  Before P1/U3 the lvalue action
// substituted a $const's value, so a constant name arrived here as the value
// and failed the type test by accident; a const reference is an *LValue like any
// other name today, so the rule the message already states ("not a component,
// field or constant") has to be asked as well as said.
func plainTarget(yy *yySymType, what string, e Expression) (*LValue, bool) {
	if lv, isName := e.(*LValue); isName && constSource(lv) == nil {
		return lv, true
	}
	yy.Errorf(E3030, "a %s target must be a plain variable name, not a component, "+
		"field or constant; bind a plain variable here and copy from it", what)
	return nil, false
}

// rangeWord names the loop keyword the author actually wrote, so a diagnostic
// about a `$egnar` loop does not talk about `$range`.  Both spellings reduce
// to the same Range node.
func rangeWord(r *Range) string {
	if r != nil && r.Reverse {
		return "$egnar"
	}
	return "$range"
}

// cloneOperand duplicates an expression the compound bit-assignments have to name
// twice (`a &= b` becomes `a = a & b`).
//
// It exists because an `lvalue` production can hand back a NIL Expression: the
// `list.field` branch reports E0017 and leaves $$ unset, and a nil interface
// has no Clone to call.  `L.foo &= 1` therefore crashed with a nil dereference
// -- the same "a grammar action assumed a shape the grammar does not
// guarantee" defect as C27, in the one place an assertion was not the vehicle.
// The five sites that clone are the only ones affected: every other operator
// merely stores the nil, which the tree already tolerates because E0017 has
// made the parse fatal and nothing downstream will run.
func cloneOperand(e Expression) Expression {
	if e == nil {
		return nil
	}
	return e.Clone().(Expression)
}

// stdGlobalInit reports whether e is legal as a global initializer in
// STANDARD LSL.  SL's grammar for a global initializer is not an expression:
// it is a literal, a name, or an aggregate of those.  Anything computed --
// arithmetic, a function call, a cast -- is a syntax error there, which is why
// `integer B = A * 2;` and `float sq2 = llSqrt(2);` are eLSL enhancements
// (elslc folds them to constants before emitting).  Verified against the
// real SL compiler; a computed global fails with "Syntax error".
//
// Deliberately more permissive than SL in one place.  Being laxer only risks
// passing something SL rejects at upload; being stricter would reject valid
// scripts, which is the worse failure.
//
//   - SL accepts `-1` and `-PI` but rejects `-TRUE` and `-someGlobal`, a lexer
//     quirk about which constants are folded before its parser sees them.  Any
//     unary minus is allowed here.
//
// There used to be a second exemption, and P1/U7 CLOSED it rather than anyone
// deciding to: an initializer built only from literals (`integer X = 3 + 4;`,
// `list X = [1 + 1];`) had already been folded to a single constant by the time
// this ran, so it was indistinguishable from a hand-written literal and slipped
// through.  doBinop does not fold any more, in any mode, so these now report
// E5002 -- which is the right answer, because SL refuses them (measured live,
// and `lslcomp` agrees: `integer a = 1 + 2;` at file scope is a Syntax error).
// The default mode still folds them in a pass and emits the literal, so only
// --std / #pragma standard changed.  No fold provenance is tracked, and none is
// needed: nothing has folded when this runs.
func stdGlobalInit(e Expression) bool {
	switch t := e.(type) {
	case *IntConstant, *FloatConstant, *StringConstant, *LValue:
		return true
	case *Prefix:
		return t.Op == '-' && stdGlobalInit(t.Right)
	case *Vector:
		return stdGlobalInit(t.X) && stdGlobalInit(t.Y) && stdGlobalInit(t.Z)
	case *Quaternion:
		return stdGlobalInit(t.X) && stdGlobalInit(t.Y) &&
			stdGlobalInit(t.Z) && stdGlobalInit(t.S)
	case *List:
		for _, v := range t.Exprs {
			if !stdGlobalInit(v) {
				return false
			}
		}
		return true
	}
	return false
}
%}

%union {
	// These values are used outside of the parser.
	lex           *yyLex
	line          int
	column        int
	file          string
	// text is the exact source excerpt of the token the LEXER built this symbol
	// for -- `0x8392015f`, `` `text` ``, `"a\tb"` quotes and all.  See
	// token.text.
	//
	// It is meaningful ONLY for that symbol.  goyacc defaults `$$ = $1`, so a
	// non-terminal inherits the text of its first symbol, and roughly fourteen
	// actions in this file build a constant out of an UNRELATED symbol's
	// yySymType purely for its position -- a synthesized `Stop: -1` from the
	// `[` would inherit the text "[".  NEVER read it from a borrowed yy: a
	// node's Text is set explicitly, and only where $N is the literal token
	// itself.  The `string_constant` rule below clears it on the two
	// alternatives (PATH, DATE) whose value is not what the author wrote.
	text          string
	reached       int  // epoch counter; matches yy.lex.reachEpoch when marked
	oldScope      int
	scope         *Scope

	node          Node
	ival          int32   // Integer constant
	fval          float64 // Floating point constant
	sval          string  // String constant
	block         *Block
	event         *Event
	events        *Events
	exprlist      *ExprList
	floatconstant *FloatConstant
	function      *Function
	intconstant   *IntConstant
	list          *List
	quaternion    *Quaternion
	script        *Script
	state         *State
	statement     Statement
	statementlist *StatementList
	states        *States
	typecast      *Typecast
	variable      *Variable
	variabledecl  *VariableDecl
	variabledecls []*VariableDecl
	vector        *Vector
	globallist    *GlobalList
	expression    Expression
	keyword       KeyWord
	switchcase    *Case
	switcher      *Switch
	strings       []string
	enum          *Enum
	consti        *Const
	anything      interface{}
	slice         *Slice
	rrange         *Range
	eventdecl     *EventDecl
	stencilformal  *StencilFormal
	stencilformals []*StencilFormal
}

%token			INTEGER
%token			FLOAT
%token			STRING
%token			LLKEY
%token			VECTOR
%token			QUATERNION
%token			LIST

%token			CAP
%token			DATA
%token			DELETE
%token			DELETEFOUND
%token			DISCARD
%token			FIND
%token			KEYS

%token			STATE
%token			EVENT
%token			JUMP
%token			RETURN

%token			FUNCTION
%token			VARIABLE

%token			INLINE
%token			NOINLINE
%token			NOFOLD
%token			IRETURN
%token                  CONST
%token                  ERROR
%token                  WARN
%token                  ALIAS
%token                  INIT

%token			L2R // Left to Right expression
%token			SEALED_OPEN  // ${ -- opens a block the optimizer leaves alone
%token			SEALED_CLOSE // }$ -- closes it

%token <sval>		LEN
%token <sval>		USED
%token <sval>		IDENTIFIER
%token <sval>		MARKED_IDENTIFIER
%token <sval>		PATH
%token <sval>		STATE_DEFAULT
%token <sval>		DATE
%token <sval>		CHAR

%token <ival>		INTEGER_CONSTANT
%token <ival>		LINE

%token <fval>		FP_CONSTANT

%token <sval>		STRING_CONSTANT
%token <sval>		MAGIC

%token			INC_OP
%token			DEC_OP
%token			ADD_ASSIGN
%token			SUB_ASSIGN
%token			MUL_ASSIGN
%token			DIV_ASSIGN
%token			MOD_ASSIGN
%token			VAR_ASSIGN

%token                  OR_ASSIGN
%token                  AND_ASSIGN
%token                  XOR_ASSIGN
%token			LSHIFT_ASSIGN
%token			RSHIFT_ASSIGN

%token			EQ
%token			NEQ
%token			GEQ
%token			LEQ

%token			BOOLEAN_AND
%token			BOOLEAN_OR

%token			SHIFT_LEFT
%token			SHIFT_RIGHT

%token			IF
%token			ELSE
%token			FOR
%token			DO
%token			WHILE
%token                  SWITCH
%token                  RSWITCH
%token                  ISWITCH
%token                  CASE
%token                  DEFAULT
%token                  BREAK
%token                  CONTINUE
%token                  ENUM
%token                  STRUCT
%token                  STENCIL
%token                  VOID
%token                  EVENT_DECL

%token			PRINT
%token			GETPRIMS
%token			DEPRECATED
%token			NOSIDEEFFECT
%token			HASSIDEEFFECT
%token			REFERENCE
%token			RANGE
%token			REVRANGE
%token			IDEMPOTENT

%token			PERIOD

%token                  TOUCH_INVALID_VECTOR
%token                  TOUCH_INVALID_TEXCOORD

%nonassoc LOWER_THAN_IF_ELSE
%nonassoc LOWER_THAN_IF
%nonassoc LOWER_THAN_ELSE
%nonassoc ELSE

%type <anything>      statement
%type <globallist>    assignments
%type <statement>     assignment
%type <block>         block
%type <enum>          enum
%type <event>         event
%type <event>         event1
%type <events>        state_body
%type <expression>    linkset_data
%type <expression>    linkset_data_read
%type <expression>    constant
%type <expression>    expression
%type <expression>    lvalue
%type <expression>    range_target
%type <expression>    struct_find
%type <expression>    find_target
%type <expression>    unaryexpression
%type <expression>    unarypostfixexpression
%type <exprlist>      expressionlist
%type <exprlist>      nextexpressionlist
%type <floatconstant> fp_constant
%type <function>      function_parameters
%type <function>      global_function
%type <function>      global_function_decl
%type <globallist>    global_variables
%type <globallist>    globals
%type <intconstant>   integer_constant
%type <keyword>       typename
%type <list>          list_initializer
%type <node>          global
%type <quaternion>    quaternion_initializer
%type <scope>         startscope
%type <scope>         stencilscope
%type <script>        lscript_program
%type <script>        program
%type <state>         default
%type <state>         state
%type <ival>          switch
%type <statement>     const
%type <globallist>    consts
%type <statement>     one_statement
%type <statement>     one_block_statement
%type <statement>     one_else_statement
%type <statementlist> statements
%type <states>        other_states
%type <states>        states
%type <sval>          string_constant
%type <strings>       identifier_list
%type <strings>       identifiers
%type <strings>       prim_list
%type <sval>          identifier
%type <switchcase>    switch_case
%type <switcher>      switch_cases
%type <typecast>      typecast
%type <variable>      function_parameter
%type <variable>      name_type
%type <variabledecls> declaration
%type <vector>        vector_initializer
%type <slice>         slice
%type <rrange>        range
%type <node>          struct_decl
%type <node>          stencil_decl
%type <node>          stencil_inst
%type <stencilformals> stencil_formals
%type <stencilformals> stencil_formal_list
%type <stencilformal> stencil_formal
%type <expression>    struct_literal
%type <expression>    struct_named_literal
%type <expression>    field_inits
%type <anything>      struct_fields
%type <variabledecls> struct_var_decl
%type <list>          struct_array_init
%type <list>          struct_literal_list

%right '=' MUL_ASSIGN DIV_ASSIGN MOD_ASSIGN ADD_ASSIGN SUB_ASSIGN OR_ASSIGN XOR_ASSIGN AND_ASSIGN VAR_ASSIGN LSHIFT_ASSIGN RSHIFT_ASSIGN
%left 	BOOLEAN_AND BOOLEAN_OR
%left	'|'
%left	'^'
%left	'&'
%left	EQ NEQ
%left	'<' LEQ '>' GEQ
%left	SHIFT_LEFT SHIFT_RIGHT
%left 	'+' '-'
%left	'*' '/' '%'
%right	'#' '!' '~' INC_OP DEC_OP '?'
%nonassoc INITIALIZER

%%

start
	: program
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		lex.Trace("start")
		lex.script = $1
	}
	;

program
	: lscript_program
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| globals
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Script{
			yy:      yyDollar[1],
			Globals: $1,
			lexer:   yylex.(*yyLex),
		}
	}
	;

lscript_program
	: globals states
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Script{
			yy:      yyDollar[1],
			Globals: $1,
			States:  $2,
			lexer:   yylex.(*yyLex),
		}
	}
	| states
	{
		// This code will almost never be used as by default we
		// load up a whole bunch of globals prior to this.
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Script{
			yy:     yyDollar[1],
			States: $1,
			lexer:  yylex.(*yyLex),
		}
	}
	;

globals
	: global
	{
		setScope(&yyVAL, yylex, yyDollar)
		if gl, ok := $1.(*GlobalList); ok {
			$$ = gl
			break
		}
		$$ = &GlobalList{
			yy: yyDollar[1],
		}
		if $1 != nil {
			$$.Globals = []Node{$1}
		}
	}
	| global globals
	{
		setScope(&yyVAL, yylex, yyDollar)
		if gl, ok := $1.(*GlobalList); ok {
			gl.Globals = append(gl.Globals, $2.Globals...)
			$$ = gl
			break
		}
		$$ = &GlobalList{
			yy:      yyDollar[1],
			Globals: $2.Globals,
		}
		if $1 != nil {
			$$.Globals = append([]Node{$1}, $$.Globals...)
		}
	}
	;

global
	: global_variables
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| global_function
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
		if $1 == nil {
			$$ = nil
		}
	}
	| INIT identifier block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Init{
			yy:    yyDollar[1],
			Name:  $2,
			Block: $3,
		}
	}
	| INIT block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Init{
			yy:    yyDollar[1],
			Block: $2,
		}
	}
	| ALIAS identifier '=' identifier ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Alias{yy: yyDollar[1], From: $2, To: $4}
	}
	| INLINE global_function
	{
		setScope(&yyVAL, yylex, yyDollar)
		// $$ is an interface and $2 a *Function, so the nil arm has to
		// assign an untyped nil -- exactly as `global: global_function`
		// does -- or a bodyless form hands on a non-nil interface holding
		// a nil pointer and the crash simply moves downstream.
		if $2 == nil {
			$$ = nil
			yyDollar[1].attrNeedsBody("$inline")
			break
		}
		if $2.Body.IsSealed() {
			// A `${ }$` body is never inlined -- that is half of what the
			// markers say -- and $inline says the opposite.
			yyDollar[1].Errorf(E0021, "$inline cannot apply to %s(), whose body is written "+
				"`${ ... }$`: such a function is never inlined.  Drop one or the other", $2.Name)
		}
		$2.Inlined = true
		$$ = $2
	}
	| NOINLINE global_function
	{
		setScope(&yyVAL, yylex, yyDollar)
		if $2 == nil {
			$$ = nil
			yyDollar[1].attrNeedsBody("$no_inline")
			break
		}
		$2.NoInline = true
		$$ = $2
	}
	| event_decl
	{
		$$ = nil
	}
	| const
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| consts
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| enum
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &AStatement{yy: yyDollar[1], Node: $1}
	}
	| struct_decl
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| stencil_decl
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| stencil_inst
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| NOSIDEEFFECT '(' identifier ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &NoSideEffectDecl{yy: yyDollar[1], FuncName: $3}
	}
	| DEPRECATED '(' identifier ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &DeprecatedDecl{yy: yyDollar[1], FuncName: $3}
	}
	| HASSIDEEFFECT '(' identifier ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &HasSideEffectDecl{yy: yyDollar[1], FuncName: $3}
	}
	| REFERENCE '(' identifier ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &ReferenceDecl{yy: yyDollar[1], FuncName: $3}
	}
	| IDEMPOTENT '(' identifier ','  identifier ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		id := &IdempotentDecl{yy: yyDollar[1], FuncName: $3}
		$$ = id
		switch $5 {
		case "never":
			id.State = IdempotentNever
		case "always":
			id.State = IdempotentAlways
		case "rezzed":
			id.State = IdempotentRezzed
		default:
			yyDollar[1].Errorf(E0001, "invalid idempotent type: %q", $5)
		}
	}
	| MAGIC
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Comment{
			yy:  yyDollar[1],
			Val: $1,
		}
	}
	;

name_type
	: typename identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Variable{
			yy:   yyDollar[1],
			Type: $1,
			Name: $2,
		}
	}
	;

global_variables
	: name_type ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:   yyDollar[1],
			Type: $1.Type,
			Name: $1.Name,
		}
		$$ = &GlobalList{
			yy:      yyDollar[1],
			Globals: []Node{v},
		}
		yyDollar[1].addIdentifier($1.Type, $1.Name, v)
	}
	| name_type identifier_list ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5001, "multiple variable declarations not allowed in standard mode")
		}
		v := &VariableDecl{
			yy:   yyDollar[1],
			Type: $1.Type,
			Name: $1.Name,
		}
		$$ = &GlobalList{
			yy:      yyDollar[1],
			Globals: []Node{v},
		}
		yyDollar[1].addIdentifier($1.Type, $1.Name, v)

		for _, name := range $2 {
			v = &VariableDecl{
				yy:   yyDollar[1],
				Type: $1.Type,
				Name: name,
			}
			$$.Globals = append($$.Globals, v)
			yyDollar[1].addIdentifier($1.Type, name, v)
		}
	}
	| name_type
	{
		setScope(&yyVAL, yylex, yyDollar)
		$<variabledecl>$ = &VariableDecl{
			yy:   yyDollar[1],
			Type: $1.Type,
			Name: $1.Name,
		}
	}
	'=' expression ';'
	{
		setScope(&yyVAL,yylex, yyDollar)
		// The name enters scope only AFTER its initializer, as a local's does
		// (C106): SL refuses `integer x = x;` at global scope with "Name not
		// defined within scope" (measured, C119).  Unbound here, the x is
		// refused by BasicChecks' late bind (inOwnDecl).
		yyDollar[1].addIdentifier($1.Type, $1.Name, $<variabledecl>2)
		// A computed global initializer is an eLSL enhancement: SL's grammar
		// for a global initializer admits only a literal, a name, or an
		// aggregate of those, so `integer B = A * 2;` is a syntax error
		// there.  Refuse it in standard mode (see stdGlobalInit above).
		if yylex.(*yyLex).standard() && !stdGlobalInit($4) {
			yyDollar[3].Errorf(E5002, "computed global initializer not allowed in standard mode")
		}
		// Store the initializer expression as-is.  CheckGlobalConstants
		// (run after the optimizer folds calls / typecasts / arithmetic)
		// verifies that every reachable global ends up with a constant
		// Value, so initializers like `float sq2 = llSqrt(2);` work.
		$<variabledecl>2.Value = $4
		$$ = &GlobalList{
			yy:      yyDollar[1],
			Globals: []Node{$<variabledecl>2},
		}
	}
	| struct_var_decl
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &GlobalList{
			yy: yyDollar[1],
		}
		for _, v := range $1 {
			$$.Globals = append($$.Globals, v)
		}
	}
	;

string_constant
	: STRING_CONSTANT	
	{
		$$ = $1
	}
	| PATH
	{
		// goyacc defaults `$$ = $1`, so yyVAL arrives holding the __PATH__
		// token's own spelling -- which is not a spelling of the VALUE this
		// rule produces.  Leaving it would make the two StringConstant
		// productions below print `__PATH__` for a string whose Val is the
		// file name, and __DATE__ below would print a spelling whose value
		// changes tomorrow.  Both macros expand; that is what they are for.
		yyVAL.text = ""
		$$ = yyDollar[1].file
	}
	| DATE
	{
		yyVAL.text = ""
		$$ = yylex.(*yyLex).date
	}
	;

constant
	: integer_constant
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| fp_constant
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| string_constant slice
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5003, "slice operations not allowed in standard mode")
		}
		$$ = &Slice{
			yy:    yyDollar[1],
			LHS:   &StringConstant{yy: yyDollar[1], Val: $1, Text: yyDollar[1].text},
			Start: $2.Start,
			Stop:  $2.Stop,
			Type:  STRING,
		}
	}
	| string_constant
	{
		setScope(&yyVAL, yylex, yyDollar)
		// $1 IS the literal token here (the PATH and DATE alternatives of
		// string_constant clear .text for exactly this reason), so the
		// spelling is this node's own.  See yySymType.text.
		$$ = &StringConstant{yy: yyDollar[1], Val: $1, Text: yyDollar[1].text}
	}
	| CHAR '(' INTEGER_CONSTANT ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Return:     STRING,
			Name:       "$char",
			Parameters: []Expression{&IntConstant{yy: yyDollar[3], Val: $3, Text: yyDollar[3].text}},
		}
	}
	| LINE
	{
		setScope(&yyVAL, yylex, yyDollar)
		// __LINE__ keeps its spelling: the number is carried in the node and
		// ExpandLen lowers it, exactly as $char above carries its code point and
		// is lowered there (P1/U5).  Folding it here was the last thing the
		// parser did that no pass could undo -- a value whose whole meaning is
		// the position it was written at, with the position thrown away.
		$$ = &LineConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
	}
	;

fp_constant
	: FP_CONSTANT
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &FloatConstant{yy: yyDollar[1], Val: $1, Text: yyDollar[1].text}
	}
	;

// integer_constant is an integer LITERAL, and only that: __LINE__ used to be a
// second production here, which is why it had to be typed <intconstant> and why
// the line number was folded into an *IntConstant as it parsed.  It is now a
// production of `constant` above, where it can build a node of its own.
integer_constant
	: INTEGER_CONSTANT
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &IntConstant{yy: yyDollar[1], Val: $1, Text: yyDollar[1].text}
	}
	;

typename
	: INTEGER
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = INTEGER
	}
	| FLOAT
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = FLOAT
	}
 
	| STRING
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = STRING
	}

	| LLKEY
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = LLKEY
	}
	| VECTOR
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = VECTOR
	}
	| QUATERNION
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = QUATERNION
	}
	| LIST
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = LIST
	}
	;

event_decl
	: EVENT_DECL identifier '(' startscope ')' ';'
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		// The lexer's stencil-region state is production-time and the
		// parser reads one token ahead, so test the live scope instead.
		if scopeInStencil(lex.scope) {
			yyDollar[1].Errorf(E0002, "$event is not allowed in a stencil body")
		}
		lex.popScope()
		lex.newEventAt(&yyDollar[1], $2, nil)
	}
	| EVENT_DECL identifier '(' startscope function_parameters ')' ';'
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		if scopeInStencil(lex.scope) {
			yyDollar[1].Errorf(E0003, "$event is not allowed in a stencil body")
		}
		lex.popScope()
		lex.newEventAt(&yyDollar[1], $2, $5.Parameters)
	}
	;


global_function
	: global_function_decl block
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		$1.Body = $2
		$$ = $1.yy.newFunction($1)
		lex.popScope()
	}
	| global_function_decl ';'
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		// A bodyless declaration is an eLSL extension (README "Function
		// Forward Declarations"); the internal built-in declarations are
		// exempt through standard() (CodeReview G3.19).
		if lex.standard() {
			yyDollar[1].Errorf(E5025, "function declaration without a body not allowed in standard mode")
		}
		yyDollar[1].newFunction($1)
		lex.popScope()
		$$ = nil
	}
	| GETPRIMS '(' prim_list ')' ';'
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		$$ = nil
		if scopeInStencil(lex.scope) {
			yyDollar[1].Errorf(E0004, "$getPrimNames is not allowed in a stencil body")
			break
		}

		var p primNames
		for i := 0; i < len($3); i += 2 {
			n := primName{
				Required: $3[i][0] == '!',
				Name:     $3[i][1:],
				Var:      $3[i+1],
			}
			if n.Required {
				p.Check = true
			}
			p.Names = append(p.Names, n)
		}
		var buf bytes.Buffer
		p.emit(&buf)
		lex.pushImport("getPrims", buf.Bytes())
	}
	;

prim_list
	: STRING_CONSTANT IDENTIFIER
	{
		$$ = []string{" " + $1, $2}
	}
	| '!' STRING_CONSTANT IDENTIFIER
	{
		$$ = []string{"!" + $2, $3}
	}
	| STRING_CONSTANT IDENTIFIER ',' prim_list
	{
		$$ = append([]string{" " + $1, $2}, $4...)
	}
	| '!' STRING_CONSTANT IDENTIFIER ',' prim_list
	{
		$$ = append([]string{"!" + $2, $3}, $5...)
	}
	;
	

global_function_decl
	: identifier '(' startscope ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[1].makeFunction(0, $1)
	}
	| VOID identifier '(' startscope ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[2].makeFunction(0, $2)
	}
	| name_type '(' startscope ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[1].makeFunction($1.Type, $1.Name)
	}
	| identifier '(' startscope function_parameters ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[1].makeFunction(0, $1)
		$$.Parameters = $4.Parameters
	}
	| VOID identifier '(' startscope function_parameters ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[2].makeFunction(0, $2)
		$$.Parameters = $5.Parameters
	}
	| name_type '(' startscope function_parameters ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[1].makeFunction($1.Type, $1.Name)
		$$.Parameters = $4.Parameters
	}
	;

function_parameters
	: function_parameter
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Function{
			yy:         yyDollar[1],
			Parameters: []*Variable{$1},
		}
	}
	| function_parameter ',' function_parameters
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Function{
			yy:         yyDollar[1],
			Parameters: append([]*Variable{$1}, $3.Parameters...),
		}
	}
	;

function_parameter
	: typename identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[1].newParam($1, $2)
	}
	| STRUCT identifier identifier
	{
		// $struct T name -- singleton struct parameter
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[1].newStructParam($2, false, $3)
	}
	| STRUCT identifier '[' ']' identifier
	{
		// $struct T []name -- array struct parameter
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[1].newStructParam($2, true, $5)
	}
	;

states
	: default
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &States{
			yy:     yyDollar[1],
			States: []*State{$1},
		}
	}
	| default other_states
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &States{
			yy:     yyDollar[1],
			States: append([]*State{$1}, $2.States...),
		}
	}
	;

other_states
	: state
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &States{
			yy:     yyDollar[1],
			States: []*State{$1},
		}
	}
	| state other_states 
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &States{
			yy:     yyDollar[1],
			States: append([]*State{$1}, $2.States...),
		}
	}
	;

default
	: STATE_DEFAULT '{' state_body '}'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &State{
			yy:     yyDollar[1],
			Name:   "default",
			Events: $3,
		}
		$$.add()
	}
	;

state
	: STATE identifier '{' state_body '}'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &State{
			yy:     yyDollar[1],
			Name:   $2,
			Events: $4,
		}
		$$.add()
	}
	// A SECOND `default` state.  The `default` rule above matches the first one
	// only -- it is the head of `states` -- so without this the parser had
	// nothing to shift and said "syntax error: unexpected STATE_DEFAULT",
	// which names the token and not the mistake (U6).  Admitting it here as an
	// ordinary state hands it to State.add(), which already has the message
	// for a state declared twice and points at the first one; a duplicate
	// `default` and a duplicate `state foo` are now reported the same way.
	//
	// No conflict: the two productions have distinct cores (`default` is
	// reachable only at the head of `states`, `state` only after it), so the
	// item sets never merge.
	| STATE_DEFAULT '{' state_body '}'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &State{
			yy:     yyDollar[1],
			Name:   "default",
			Events: $3,
		}
		$$.add()
	}
	;

state_body
	: event
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Events{
			yy:     yyDollar[1],
			Events: []*Event{$1},
		}
	}
	| event state_body
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $2
		$2.Events = append([]*Event{$1}, $2.Events...)
	}
	;

event
	: event1
	{
		$$ = $1
	}
	| '%' event1
	{
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5004, "%% event prefix not allowed in standard mode")
		}
		$2.ElideEmpty = true
		$$ = $2
	}
	;

event1
	: identifier startscope '(' ')' block
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		$$ = &Event{
			yy:   yyDollar[1],
			Name: $1,
			Body: $5,
		}
	}
        | identifier startscope '(' function_parameters ')' block
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		$$ = &Event{
			yy:         yyDollar[1],
			Name:       $1,
			Parameters: $4.Parameters,
			Body:       $6,
		}
	}
	;


block
	: '{' '}'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[1].newBlock(nil)
	}
	| '{' startscope statements '}'
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		if $3 == nil {
			// I don't think this is possible
			panic(fmt.Sprintf("%s:%d: I am nil", yyVAL.file, yyVAL.line))
		}
		$$ = yyDollar[1].newBlock($3.Statements)
	}
	| SEALED_OPEN SEALED_CLOSE
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = yyDollar[1].newBlock(nil)
		$$.sealed = true
	}
	| SEALED_OPEN startscope statements SEALED_CLOSE
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		$$ = yyDollar[1].newBlock($3.Statements)
		$$.sealed = true
	}
	;

startscope
	:
	{
		// An empty production has no position of its own, and goyacc hands its
		// action a yyVAL recycled from an unrelated stack slot, so every field
		// not assigned here is stale.  file and line are copied from the symbol
		// this scope opens after; column is not.
		//
		// Deliberate, not an oversight.  The two nodes built over a startscope
		// -- *Switch and *Case -- both move their position onto the keyword
		// that introduced them (posAt), so no diagnostic reads the stale
		// column.  Assigning yyDollar[0].column here instead would only make it
		// deterministically the switch body's '{', which is no closer to the
		// case the message is about.
		yyVAL.file = yyDollar[0].file
		yyVAL.line = yyDollar[0].line
		$$ = yylex.(*yyLex).newScope()
		yyVAL.lex = yylex.(*yyLex)
	}
	;

statements
	: statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		switch t := $1.(type) {
		case *StatementList:
			$$ = t
		case Statement:
			$$ = &StatementList{
				yy:         yyDollar[1],
				Statements: []Statement{t},
			}
		default:
			// I don't think this is possible
			yyDollar[1].Errorf(E0005, "expecting a statement")
		}
	}
	| statements statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
		switch t := $2.(type) {
		case *StatementList:
			// I don't think this is possible
			$1.Statements = append($1.Statements, t.Statements...)
		case Statement:
			$1.Statements = append($1.Statements, t)
		default:
			// I don't think this is possible
			yyDollar[1].Errorf(E0006, "expecting a statement")
		}
	}
	;

one_block_statement
	: one_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = blockBody(&yyDollar[1], $1)
	}
	;

one_else_statement
	: one_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		if _, ok := $1.(*If); ok {
			// "else if" chains stay flat: this if has already consumed the
			// else keyword, so the nested if cannot capture it.
			$$ = $1
		} else {
			$$ = blockBody(&yyDollar[1], $1)
		}
	}
	;

one_statement
	: statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		if s, ok := $1.(Statement); ok {
			$$ = s
			break
		}
		// I do not believe this is possible.
		$$ = &EmptyStatement{yy: yyDollar[1]}
		yyDollar[1].Errorf(E0007, "must be a single statement")
	}
	;
statement
	: ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &EmptyStatement{yy: yyDollar[1]}
	}
	| ERROR '(' string_constant ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &AStatement{
			yy: yyDollar[1],
			Node: &Call{
				yy:         yyDollar[1],
				Name:       "$error",
				Parameters: []Expression{&StringConstant{yy: yyDollar[1], Val: $3}},
			},
		}
	}
	| WARN '(' string_constant ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &AStatement{
			yy: yyDollar[1],
			Node: &Call{
				yy:         yyDollar[1],
				Name:       "$warn",
				Parameters: []Expression{&StringConstant{yy: yyDollar[1], Val: $3}},
			},
		}
	}
	| STATE identifier ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &SwitchState{
			yy:   yyDollar[1],
			Name: $2,
		}
	}
	| STATE STATE_DEFAULT ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &SwitchState{
			yy:   yyDollar[1],
			Name: "default",
		}
	}
	| JUMP identifier ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Jump{
			yy:   yyDollar[1],
			Name: $2,
		}
	}
	| '@' identifier ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		n := &Label{
			yy:   yyDollar[1],
			Name: $2,
		}
		$$ = n
		yyDollar[1].addIdentifier(0, $2, n)
	}
	| identifier ':'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5005, "name: label not allowed in standard mode")
		}
		n := &Label{
			yy:   yyDollar[1],
			Name: $1,
		}
		$$ = n
		yyDollar[1].addIdentifier(0, $1, n)
	}
	| RETURN expression ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Return{
			yy:   yyDollar[1],
			Expr: $2,
		}
	}
	| RETURN ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Return{
			yy: yyDollar[1],
		}
	}
	| IRETURN ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &IReturn{
			yy: yyDollar[1],
		}
	}
	| BREAK ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Break{
			yy: yyDollar[1],
		}
	}
	| CONTINUE ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Continue{
			yy: yyDollar[1],
		}
	}
	| REFERENCE '(' identifier ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if src := yyDollar[3].Lookup($3); src != nil {
			src.Referenced = true
		} else {
			yyDollar[3].Errorf(E1001, "$reference: unknown identifier %s", $3)
		}
		$$ = &EmptyStatement{yy: yyDollar[1]}
	}
	| expression ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &AStatement{yy: yyDollar[1], Node: $1}
	}
	| find_target ',' find_target '=' struct_find ';'
	{
		// idx, e = $find(arr, Field: value);  -- binds the matched element's
		// index and/or entry slice; either target may be `$_`/`_` to discard.
		setScope(&yyVAL, yylex, yyDollar)
		b := &StructFindBind{
			yy:   yyDollar[1],
			Find: $5.(*StructFind),
		}
		if lv, ok := plainTarget(&yyDollar[1], "$find", $1); ok && lv != nil {
			b.IndexTarget = lv
		}
		if lv, ok := plainTarget(&yyDollar[3], "$find", $3); ok && lv != nil {
			b.EntryTarget = lv
		}
		$$ = b
	}
	| lvalue VAR_ASSIGN expression ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		// `:=` DECLARES, so the only thing its left side can be is a name
		// that is not taken yet.  `lvalue` is much wider than that -- see
		// plainTarget -- and this used to assert *LValue and panic on every
		// other spelling (C27).  Not a lowering: `v.x := 1.0` has no meaning
		// to lower to, since there is no variable `v.x` to bring into being.
		//
		// A $const name is refused EXPLICITLY, as it is in plainTarget and for
		// the same reason: before P1/U3 the lvalue action substituted the
		// value, so `PI := 1.0` arrived here as a *FloatConstant and failed the
		// type test by accident.  It is a name, and it is taken, which is
		// exactly what the "undeclared" half of the message is about.
		lv, isName := $1.(*LValue)
		if isName && constSource(lv) != nil {
			isName = false
		}
		if !isName {
			yyDollar[1].Errorf(E3029, "`:=` declares a variable, so its left side "+
				"must be a plain undeclared name; use `=` to assign to an "+
				"existing variable, field or component")
			$$ = &EmptyStatement{yy: yyDollar[2]}
			break
		}
		decl := &VariableDecl{
			yy:    yyDollar[2],
			Name:  lv.Name,
			Value: $3,
		}
		$$ = &AStatement{
			yy:   yyDollar[2],
			Node: decl,
		}
		yyDollar[1].addIdentifier(0, decl.Name, decl)
	}
	| declaration ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if len($1) == 1 {
			$$ = &AStatement{yy: yyDollar[1], Node: $1[0]}
			break
		}
		sl := &StatementList{yy: yyDollar[1]}
		for _, v := range $1 {
			sl.Statements = append(sl.Statements, &AStatement{yy: yyDollar[1], Node: v})
		}
		$$ = sl
	}
	| struct_var_decl
	{
		setScope(&yyVAL, yylex, yyDollar)
		if len($1) == 1 {
			$$ = &AStatement{yy: yyDollar[1], Node: $1[0]}
			break
		}
		sl := &StatementList{yy: yyDollar[1]}
		for _, v := range $1 {
			sl.Statements = append(sl.Statements, &AStatement{yy: yyDollar[1], Node: v})
		}
		$$ = sl
	}
	| startscope block
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		$$ = &AStatement{yy: yyDollar[2], Node: $2}
	}
	| IF expression block %prec LOWER_THAN_IF_ELSE
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5006, "if without parentheses not allowed in standard mode")
		}
		$$ = &If{
			yy:   yyDollar[1],
			Expr: $2,
			Body: $3,
		}
	}
	| IF expression block ELSE one_else_statement %prec LOWER_THAN_IF
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5007, "if without parentheses not allowed in standard mode")
		}
		$$ = &If{
			yy:   yyDollar[1],
			Expr: $2,
			Body: $3,
			Else: $5,
		}
	}
	| IF '(' expression ')' one_block_statement	%prec LOWER_THAN_ELSE
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &If{
			yy:   yyDollar[1],
			Expr: $3,
			Body: $5,
		}
	}
	| IF '(' expression ')' one_block_statement ELSE one_else_statement %prec ELSE
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &If{
			yy:   yyDollar[1],
			Expr: $3,
			Body: $5,
			Else: $7,
		}
	}
	| IF L2R expression ')' one_block_statement	%prec LOWER_THAN_ELSE
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &If{
			yy:          yyDollar[1],
			Expr:        $3,
			Body:        $5,
			LeftToRight: true,
		}
	}
	| IF L2R expression ')' one_block_statement ELSE one_else_statement %prec ELSE
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &If{
			yy:          yyDollar[1],
			Expr:        $3,
			Body:        $5,
			LeftToRight: true,
			Else:        $7,
		}
	}
	| FOR '(' expressionlist ';' expression ';' expressionlist ')' one_block_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &For{
			yy:    yyDollar[1],
			Expr1: $3,
			Expr2: $5,
			Expr3: $7,
			Body:  $9,
		}
	}
	| FOR '(' ')' one_block_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5008, "for() not allowed in standard mode")
		}
		$$ = &For{
			yy:    yyDollar[1],
			Expr2: yyDollar[1].lex.True(),
			Body:  $4,
		}
	}
	| FOR '(' expression ')' one_block_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5009, "for(expr) not allowed in standard mode")
		}
		$$ = &For{
			yy:    yyDollar[1],
			Expr2: $3,
			Body:  $5,
		}
	}
	| DO one_block_statement WHILE '(' expression ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Do{
			yy:   yyDollar[1],
			Expr: $5,
			Body: $2,
		}
	}
	| WHILE '(' expression ')' one_block_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &While{
			yy:   yyDollar[1],
			Expr: $3,
			Body: $5,
		}
	}
	| const
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| startscope switch '{' switch_cases '}'
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		$4.Mode = $2
		posAt($4, yyDollar[2])
		$$ = yyDollar[2].newBlock([]Statement{$4})
	}
	| startscope switch '(' expression ')' '{' switch_cases '}'
	{
		// popScope must mirror the no-expression form above: without it the
		// switch's scope leaked, so names declared after the switch landed in
		// the switch scope (labels there became unreachable to earlier jumps,
		// and same-block redeclarations were silently accepted as shadows).
		setScope(&yyVAL, yylex, yyDollar).popScope()
		$7.Expr = $4
		$7.Mode = $2
		posAt($7, yyDollar[2])
		$$ = yyDollar[2].newBlock([]Statement{$7})
	}
	| FOR lvalue '=' range
	{
		setScope(&yyVAL, yylex, yyDollar)
		// `for v.x = $range(L)` reaches here with a *Binop, not an *LValue;
		// asserting panicked the compiler (C27).  Target is left nil on the
		// error path, exactly as the `$_` discard leaves it in the two-target
		// form below, so nothing downstream sees a shape it does not already
		// have to handle.
		if lv, ok := plainTarget(&yyDollar[2], rangeWord($4), $2); ok {
			$4.Target = lv
		}
		$$ = $4
	}
	| FOR range_target ',' range_target '=' range
	{
		setScope(&yyVAL, yylex, yyDollar)
		if lv, ok := plainTarget(&yyDollar[2], rangeWord($6), $2); ok && lv != nil {
			$6.I = lv
		}
		if lv, ok := plainTarget(&yyDollar[4], rangeWord($6), $4); ok && lv != nil {
			$6.Target = lv
		}
		$$ = $6
	}
	;

range
	: RANGE '(' expression ')' block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Range{
			yy:   yyDollar[1],
			List: $3,
			Body: $5,
		}
	}
	| RANGE '(' expression ',' expression ')' block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Range{
			yy:     yyDollar[1],
			List:   $3,
			Stride: $5,
			Body:   $7,
		}
	}
	| RANGE '(' expression ',' expression ',' expression ')' block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Range{
			yy:     yyDollar[1],
			List:   $3,
			Stride: $5,
			Index:  $7,
			Body:   $9,
		}
	}
	| REVRANGE '(' expression ')' block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Range{
			yy:      yyDollar[1],
			List:    $3,
			Body:    $5,
			Reverse: true,
		}
	}
	| REVRANGE '(' expression ',' expression ')' block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Range{
			yy:      yyDollar[1],
			List:    $3,
			Stride:  $5,
			Body:    $7,
			Reverse: true,
		}
	}
	;

switch
	: SWITCH
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = SWITCH
	}
	| RSWITCH
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = RSWITCH
	}
	| ISWITCH
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = ISWITCH
	}
	;

switch_cases
	: switch_case
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Switch{
			yy:    yyDollar[1],
			Cases: []*Case{$1},
		}
	}
	| switch_case switch_cases
	{
		setScope(&yyVAL, yylex, yyDollar)
		cases := append([]*Case{$1}, $2.Cases...)
		$$ = &Switch{
			yy:    yyDollar[1],
			Cases: cases,
		}
	}
	;

switch_case
	: startscope CASE expressionlist ':' statements
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		c := &Case{
			yy:         yyDollar[1],
			Exprs:      $3.Exprs,
			Statements: $5,
		}
		posAt(c, yyDollar[2])
		$$ = c
	}
	| startscope switch_default ':' statements
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		c := &Case{
			yy:         yyDollar[1],
			Statements: $4,
			// See Case.isDefault: an empty Exprs does not say this.
			isDefault: true,
		}
		posAt(c, yyDollar[2])
		$$ = c
	}
	;

switch_default
	: DEFAULT
	| STATE_DEFAULT
	;

const
	: CONST assignment ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $2
	}
	;

consts
	: CONST send_newlines '(' maybenl assignments maybenl ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		yylex.(*yyLex).newlines = false
		$$ = $5
	}
	;

assignment
	: identifier '=' expression 
	{
		setScope(&yyVAL, yylex, yyDollar)
		// Before constEval, which folds the call away: a $const initializer is
		// the one place a llChar(0) is evaluated by the PARSER, so no later
		// pass can see it (C14).
		checkCharZero($3)
		// A $const is a name for an EXPRESSION, not a slot, so the expression
		// the author wrote is what is stored -- see constShape for how the
		// consumers that want a value get one on demand (P1/U4).  886f4d3 built
		// this half already, as the fallback for a constant with no writable
		// literal (`512.0 / 303.0`, D46; `(key)"..."`, which would lose its type
		// as one); U4 makes it the rule and leaves constEval as the SECOND half
		// of the constancy test rather than as the source of the value.
		//
		// The two questions are asked in this order so that E0008 fires on
		// exactly the inputs it fired on before: isConstExpr first, and constEval
		// only for what it does not recognise but can still evaluate, so nothing
		// that used to be stored as a value is newly refused and nothing that
		// used to be refused is newly admitted.
		v := $3
		if !isConstExpr(v) {
			if e := constEval(v); e != nil {
				v = e
			} else {
				yyDollar[3].Errorf(E0008, "consts must be constants: %v is %s%s", yyDollar[3].nanExpr($3), userKind($3), yyDollar[3].nanConstHint($1, $3))
				// newConst asks isConstExpr about this same node, and
				// says less about it; this is what keeps it quiet (C53).
				yyDollar[3].reportedNonConst(v)
			}
		}
		$$ = yyDollar[1].newConst($1, v)
	}
	| identifier '?' '=' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yyDollar[1].Lookup($1) != nil {
			// The name is taken, so `?=` declares nothing: this is the
			// defaulting form doing its job, and a *NoStatement is the
			// right answer for a compile that is going to EMIT code.
			//
			// It is the wrong answer for one that is going to emit the
			// SOURCE.  --pp prints what it parsed, and a *NoStatement
			// prints as nothing, so the declaration would vanish from the
			// output at exit 0 -- exactly the silent drop E4065 exists to
			// prevent, arriving through the one door E4065 cannot watch
			// (NoStatement is a legitimate print-as-nothing node, so
			// unprintable deliberately does not name it).
			//
			// So under --pp build a *Const that PRINTS but does not
			// REGISTER: it is not passed through newConst, so it adds no
			// identifier and shadows nothing, and the name still resolves
			// to whatever already owned it.  Its value is the expression
			// as written, unchecked -- this arm has never checked one, and
			// asking now would invent diagnostics --pp does not have.
			if yylex.(*yyLex).pragmas["pretty-print"] {
				$$ = &Const{yy: yyDollar[1], Name: $1, Value: $4, defaulted: true}
				break
			}
			$$ = &NoStatement{yy: yyDollar[1]}
			break
		}
		checkCharZero($4)
		// See the `=` form above.
		v := $4
		if !isConstExpr(v) {
			if e := constEval(v); e != nil {
				v = e
			} else {
				yyDollar[4].Errorf(E0009, "consts must be constants: %v is %s%s", yyDollar[4].nanExpr($4), userKind($4), yyDollar[4].nanConstHint($1, $4))
				// See the `=` form above.
				yyDollar[4].reportedNonConst(v)
			}
		}
		c := yyDollar[1].newConst($1, v)
		// The one bit of the spelling that changes the MEANING; see Const.
		c.defaulted = true
		$$ = c
	}
	;

assignments
	: assignment
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &GlobalList{
			yy:      yyDollar[1],
			Globals: []Node{$1},
		}
	}
	| assignments '\n' assignment
	{
		setScope(&yyVAL, yylex, yyDollar)
		$1.Globals = append($1.Globals, $3)
		$$ = $1
	}
	;

enum
	: ENUM send_newlines '(' maybenl identifiers maybenl ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		// send_newlines put the lexer into newline mode so the name list can
		// be written one per line; turning it off again is this production's
		// job, exactly as it is the start-value form's below.  Without it the
		// mode outlives the declaration and the NEXT token the lexer hands up
		// is a '\n' nothing expects, so `$enum (A, B, C)` followed by any
		// declaration at all is a syntax error ON THAT DECLARATION (C82).
		yylex.(*yyLex).newlines = false
		var s []*Const
		for i, n := range $5 {
			s = append(s, yyDollar[5].newConst(n, &IntConstant{yy: yyDollar[5], Val: int32(i)}))
		}
		$$ = &Enum{yy: yyDollar[1], Enums: s}
	}
	| ENUM send_newlines '(' maybenl identifier '=' expression '\n' identifiers maybenl ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		yylex.(*yyLex).newlines = false
		var start int32
		// constEval, not isConstant: the start value is WANTED, not merely
		// permitted, so it has to be EVALUATED rather than recognised.  Under
		// #pragma no-optimize the parser leaves `3 + 4` as a *Binop (doBinop),
		// which isConstant rejects -- and the $const rule two productions up
		// has always used constEval for exactly this reason.  The type test is
		// folded into the assertion: only an integer result is accepted, so a
		// float or string start still reports E0010.
		//
		// The first name's value is the expression the author WROTE, for the
		// same reason a $const's is (P1/U4).  The rest have no expression to
		// keep -- the author wrote a bare name and the value is DERIVED -- so
		// they stay synthesized literals, which is as faithful as this node
		// gets without a field that says "one more than the last".
		//
		// The start value must still be a compile-time integer, and it is
		// evaluated here to derive the others, so a start that does not
		// evaluate to one reports E0010 and the synthesized literal stands:
		// storing a float or a variable reference as the first value would
		// mistype the const and draw a second complaint (E3022) about an
		// initializer already refused.
		first := Expression(&IntConstant{yy: yyDollar[5], Val: 0})
		if v, ok := constEval($7).(*IntConstant); ok {
			start = v.Val
			first = $7
		} else {
			yyDollar[7].Errorf(E0010, "enums must be constant integers")
		}
		var s []*Const
		s = append(s, yyDollar[5].newConst($5, first))
		start++
		for i, n := range $9 {
			s = append(s, yyDollar[9].newConst(n, &IntConstant{yy: yyDollar[3], Val: int32(start + int32(i))}))
		}
		$$ = &Enum{yy: yyDollar[1], Enums: s}
	}
	;

struct_decl
	: STRUCT identifier '{' send_newlines maybenl struct_fields maybenl '}'
	{
		setScope(&yyVAL, yylex, yyDollar)
		yylex.(*yyLex).newlines = false
		fields := $6.([]*StructFieldDecl)
		s := &Struct{
			yy:     yyDollar[1],
			Name:   $2,
			Fields: fields,
		}
		yyDollar[2].addIdentifier(STRUCT, $2, s)
		$$ = s
	}
	;

// stencilscope is startscope plus the stencil marker: member functions
// register at this scope instead of the global scope (see newFunction), so
// same-named members of different stencils cannot collide at parse time.
stencilscope
	:
	{
		yyVAL.file = yyDollar[0].file
		yyVAL.line = yyDollar[0].line
		$$ = yylex.(*yyLex).newScope()
		$$.stencil = true
		yyVAL.lex = yylex.(*yyLex)
	}
	;

stencil_decl
	: STENCIL identifier '(' stencilscope stencil_formals ')' '{' globals '}'
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		s := &Stencil{
			yy:      yyDollar[1],
			Name:    $2,
			Formals: $5,
			Body:    $8,
		}
		lex.popScope()
		yyDollar[2].addIdentifier(STENCIL, $2, s)
		$$ = s
	}
	| STENCIL identifier '(' stencilscope stencil_formals ')' '{' '}'
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		s := &Stencil{
			yy:      yyDollar[1],
			Name:    $2,
			Formals: $5,
			Body:    &GlobalList{yy: yyDollar[7]},
		}
		lex.popScope()
		yyDollar[2].addIdentifier(STENCIL, $2, s)
		$$ = s
	}
	;

stencil_formals
	: /* empty */
	{
		yyVAL.file = yyDollar[0].file
		yyVAL.line = yyDollar[0].line
		yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
		yyVAL.scope = yyVAL.lex.scope
		$$ = nil
	}
	| stencil_formal_list
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	;

stencil_formal_list
	: stencil_formal
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = []*StencilFormal{$1}
	}
	| stencil_formal_list ',' stencil_formal
	{
		setScope(&yyVAL, yylex, yyDollar)
		for _, f := range $1 {
			if f.Name == $3.Name {
				yyDollar[3].Errorf(E1002, "duplicate stencil formal %s", $3.Name)
				break
			}
		}
		$$ = append($1, $3)
	}
	;

stencil_formal
	: typename identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		if $2[0] != '.' {
			yyDollar[2].Errorf(E0011, "stencil formals must be marked members (.%s)", $2)
		}
		$$ = &StencilFormal{yy: yyDollar[2], Name: $2, Type: $1}
	}
	| typename identifier '=' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		if $2[0] != '.' {
			yyDollar[2].Errorf(E0012, "stencil formals must be marked members (.%s)", $2)
		}
		$$ = &StencilFormal{yy: yyDollar[2], Name: $2, Type: $1, Default: $4}
	}
	;

stencil_inst
	: identifier '(' identifier ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &StencilInstantiation{yy: yyDollar[1], Stencil: $1, Name: $3}
	}
	| identifier '(' identifier ',' nextexpressionlist ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &StencilInstantiation{yy: yyDollar[1], Stencil: $1, Name: $3, Args: $5}
	}
	;

struct_fields
	: identifier typename
	{
		setScope(&yyVAL, yylex, yyDollar)
		if $2 == LIST {
			yyDollar[2].Errorf(E0013, "struct fields cannot be of type list")
		}
		$$ = []*StructFieldDecl{{yy: yyDollar[1], Name: $1, Type: $2}}
	}
	| struct_fields '\n' identifier typename
	{
		setScope(&yyVAL, yylex, yyDollar)
		if $4 == LIST {
			yyDollar[4].Errorf(E0014, "struct fields cannot be of type list")
		}
		fields := $1.([]*StructFieldDecl)
		for _, f := range fields {
			if f.Name == $3 {
				yyDollar[3].Errorf(E1003, "duplicate field name %s in struct", $3)
				break
			}
		}
		$$ = append(fields, &StructFieldDecl{yy: yyDollar[3], Name: $3, Type: $4})
	}
	;

struct_var_decl
	: STRUCT identifier identifier ';'
	{
		// struct NAME var; -> singleton, no init
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:         yyDollar[1],
			Type:       LIST,
			Name:       $3,
			StructName: $2,
			IsArray:    false,
		}
		yyDollar[1].addIdentifier(LIST, $3, v)
		$$ = []*VariableDecl{v}
	}
	| STRUCT identifier '*' identifier ';'
	{
		// struct NAME *var; -> singleton pointer, init = []
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:         yyDollar[1],
			Type:       LIST,
			Name:       $4,
			StructName: $2,
			IsArray:    false,
			IsPointer:  true,
		}
		yyDollar[1].addIdentifier(LIST, $4, v)
		$$ = []*VariableDecl{v}
	}
	| STRUCT identifier '*' identifier '=' expression ';'
	{
		// struct NAME *var = expr; -> singleton pointer, explicit init
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:         yyDollar[1],
			Type:       LIST,
			Name:       $4,
			Value:      $6,
			StructName: $2,
			IsArray:    false,
			IsPointer:  true,
		}
		yyDollar[1].addIdentifier(LIST, $4, v)
		$$ = []*VariableDecl{v}
	}
	| STRUCT identifier '[' ']' identifier ';'
	{
		// struct NAME []var; -> array, no init
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:         yyDollar[1],
			Type:       LIST,
			Name:       $5,
			StructName: $2,
			IsArray:    true,
		}
		yyDollar[1].addIdentifier(LIST, $5, v)
		$$ = []*VariableDecl{v}
	}
	| STRUCT identifier identifier '=' '{' field_inits '}' ';'
	{
		// struct NAME var = {field:val, ...};
		// Short form only: named-form `= $struct NAME{...}` is handled by the
		// `= expression ;` rule below (expression includes struct_named_literal).
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:         yyDollar[1],
			Type:       LIST,
			Name:       $3,
			Value:      $6,
			StructName: $2,
			IsArray:    false,
		}
		yyDollar[1].addIdentifier(LIST, $3, v)
		$$ = []*VariableDecl{v}
	}
	| STRUCT identifier '[' ']' identifier '=' struct_array_init ';'
	{
		// struct NAME []var = { {F:V,...}, ... };
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:         yyDollar[1],
			Type:       LIST,
			Name:       $5,
			Value:      $7,
			StructName: $2,
			IsArray:    true,
			// The braced form; see VariableDecl.StructArrayInit.
			StructArrayInit: true,
		}
		yyDollar[1].addIdentifier(LIST, $5, v)
		$$ = []*VariableDecl{v}
	}
	| STRUCT identifier identifier '=' expression ';'
	{
		// struct NAME var = expr; (variable copy, element extraction, etc.)
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:         yyDollar[1],
			Type:       LIST,
			Name:       $3,
			Value:      $5,
			StructName: $2,
			IsArray:    false,
		}
		yyDollar[1].addIdentifier(LIST, $3, v)
		$$ = []*VariableDecl{v}
	}
	| STRUCT identifier '[' ']' identifier '=' expression ';'
	{
		// struct NAME []var = expr; (slice, variable copy, etc.)
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:         yyDollar[1],
			Type:       LIST,
			Name:       $5,
			Value:      $7,
			StructName: $2,
			IsArray:    true,
		}
		yyDollar[1].addIdentifier(LIST, $5, v)
		$$ = []*VariableDecl{v}
	}
	;

// struct_named_literal is used in expression context (e.g., list += $struct N{...}).
struct_named_literal
	: STRUCT identifier '{' field_inits '}'
	{
		setScope(&yyVAL, yylex, yyDollar)
		sl := $4.(*StructLiteral)
		sl.StructName = $2
		$$ = sl
	}
	;

// struct_literal includes the short form {field_inits} for use in var-decl context.
struct_literal
	: struct_named_literal
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| '{' field_inits '}'
	{
		// Short form: struct type is known from the enclosing var decl.
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $2
	}
	;

field_inits
	: /* empty */
	{
		yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
		yyVAL.scope = yyVAL.lex.scope
		$$ = &StructLiteral{yy: yyVAL}
	}
	| identifier ':' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &StructLiteral{
			yy:     yyDollar[1],
			Names:  []*StringConstant{{yy: yyDollar[1], Val: $1}},
			Values: []Expression{$3},
		}
	}
	| identifier ':' expression ',' field_inits
	{
		setScope(&yyVAL, yylex, yyDollar)
		sl := $5.(*StructLiteral)
		sl.Names = append([]*StringConstant{{yy: yyDollar[1], Val: $1}}, sl.Names...)
		sl.Values = append([]Expression{$3}, sl.Values...)
		$$ = sl
	}
	;

struct_array_init
	: '{' struct_literal_list '}'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $2
	}
	;

struct_literal_list
	: struct_literal
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &List{yy: yyDollar[1], Exprs: []Expression{$1}}
	}
	| struct_literal ',' struct_literal_list
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $3
		$3.Exprs = append([]Expression{$1}, $3.Exprs...)
	}
	;

maybenl
	: /*empty*/
	{
		yyVAL.file = yyDollar[0].file
		yyVAL.line = yyDollar[0].line
		yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
		yyVAL.scope = yyVAL.lex.scope
	}
	| '\n'
	{
		yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
		yyVAL.scope = yyVAL.lex.scope
	}
	;

send_newlines: /* empty */
	{
		yyVAL.file = yyDollar[0].file
		yyVAL.line = yyDollar[0].line
		yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
		yyVAL.scope = yyVAL.lex.scope
		setScope(&yyVAL, yylex, yyDollar)
		yylex.(*yyLex).newlines = true
	}
	;

identifiers
	: /* empty */
	{
		yyVAL.file = yyDollar[0].file
		yyVAL.line = yyDollar[0].line
		yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
		yyVAL.scope = yyVAL.lex.scope
		$$ = []string{}
	}
	| identifier '\n' identifiers
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = append([]string{$1}, $3...)
	}
	;

declaration
	: typename identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		v := &VariableDecl{
			yy:   yyDollar[1],
			Type: $1,
			Name: $2,
		}

		yyDollar[1].lex.debugf("New %s %v\n", $2, $1)
		yyDollar[1].addIdentifier($1, $2, v)
		$$ = append($$, v)
	}
	| typename identifier identifier_list
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5010, "multiple variable declarations not allowed in standard mode")
		}
		v := &VariableDecl{
			yy:   yyDollar[1],
			Type: $1,
			Name: $2,
		}

		yyDollar[1].addIdentifier($1, $2, v)
		$$ = append($$, v)
		for _, name := range $3 {
			v := &VariableDecl{
				yy:   yyDollar[1],
				Type: $1,
				Name: name,
			}

			yyDollar[1].addIdentifier($1, name, v)
			$$ = append($$, v)
		}
	}
	| typename identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		$<variabledecl>$ = &VariableDecl{
			yy:   yyDollar[1],
			Type: $1,
			Name: $2,
		}
	}
	'=' expression
	{
		yyDollar[3].lex = yyDollar[1].lex
		setScope(&yyVAL,yylex, yyDollar)
		$<variabledecl>3.Value = $5
		// The name enters scope only AFTER its initializer is parsed: in SL
		// `integer x = x + 1;` reads the OUTER x (a global, a parameter or an
		// enclosing block's local), and a name with no outer binding is
		// "Name not defined within scope".  Adding it in the mid-rule action
		// above bound the initializer's x to the local being declared (C106).
		yyDollar[1].addIdentifier($1, $2, $<variabledecl>3)
		$$ = append($$, $<variabledecl>3)
	}
	;

expressionlist
	: /* empty */
	{
		yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
		yyVAL.scope = yyVAL.lex.scope
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &ExprList{yy: yyVAL}
	}
	| nextexpressionlist
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	;

nextexpressionlist
	: expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &ExprList{yy: yyDollar[1], Exprs: []Expression{$1}}
	}
	| expression ',' nextexpressionlist
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $3
		$3.Exprs = append([]Expression{$1}, $3.Exprs...)
	}
	;

slice
	: '[' expression ']'
	{
		$$ = &Slice{
			yy:    yyDollar[1],
			Start: $2,
			// The SAME node in both slots, deliberately: `Start == Stop` is how
			// the tree says "one index, not a range", and types.go (slice type
			// rules, llListReplaceList lowering), optimize-expand.go and
			// optimize-expand-struct.go all test that pointer identity.  Cloning
			// here makes `a[1]` read as `a[1:1]`, which is rejected.  Untangling
			// it needs an explicit Slice.Single flag, not a clone.
			Stop: $2,
		}
	}
	| '[' expression ':' expression ']'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Slice{
			yy:    yyDollar[1],
			Start: $2,
			Stop:  $4,
		}
	}
	| '[' expression ':' ']'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Slice{
			yy:    yyDollar[1],
			Start: $2,
			Stop:  &IntConstant{yy: yyDollar[1], Val: -1},
		}
	}
	| '[' ':' expression ']'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Slice{
			yy:    yyDollar[1],
			Start: &IntConstant{yy: yyDollar[1], Val: 0},
			Stop:  $3,
		}
	}
	;

// linkset_data_read holds the $data forms that only read.  They are primaries
// (see unarypostfixexpression), so `(integer)$data["k"]` and `(integer)$len($data)`
// parse; each is also an expression on its own, as before.
linkset_data_read
	: CAP '(' DATA ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:   yyDollar[1],
			Name: "llLinksetDataAvailable",
		}
	}
	| LEN '(' DATA ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:   yyDollar[1],
			Name: "llLinksetDataCountKeys",
		}
	}
	| KEYS '(' DATA ',' expression ',' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataListKeys",
			Parameters: []Expression{$5, $7},
		}
	}
	| KEYS '(' DATA ',' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataListKeys",
			Parameters: []Expression{$5, yyDollar[1].lex.End64K()},
		}
	}
	| KEYS '(' DATA ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataListKeys",
			Parameters: []Expression{yyDollar[1].lex.ZeroInt(), yyDollar[1].lex.End64K()},
		}
	}
	| FIND '(' DATA ',' expression ',' expression ',' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataFindKeys",
			Parameters: []Expression{$5, $7, $9},
		}
	}
	| FIND '(' DATA ',' expression ',' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataFindKeys",
			Parameters: []Expression{$5, $7, yyDollar[1].lex.End64K()},
		}
	}
	| FIND '(' DATA ',' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataFindKeys",
			Parameters: []Expression{$5, yyDollar[1].lex.ZeroInt(), yyDollar[1].lex.End64K()},
		}
	}
	| DATA '[' expression ']'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataRead",
			Parameters: []Expression{$3},
		}
	}
	| DATA '[' expression ',' expression ']'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataReadProtected",
			Parameters: []Expression{$3, $5},
		}
	}
	;

// linkset_data holds the $data forms that write or delete.  The reads are
// linkset_data_read, a primary, so a cast can take one: (integer)$data["k"].
linkset_data
	: DATA '[' expression ']' '=' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataWrite",
			Parameters: []Expression{$3, $6},
		}
	}
	| DATA '[' expression ',' expression ']' '=' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataWriteProtected",
			Parameters: []Expression{$3, $8, $5},
		}
	}
	| DELETE '(' DATA ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:   yyDollar[1],
			Name: "llLinksetDataReset",
		}
	}
	| DELETE '(' DATA ','  expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataDelete",
			Parameters: []Expression{$5},
		}
	}
	| DELETE '(' DATA ','  expression ',' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataDeleteProtected",
			Parameters: []Expression{$5, $7},
		}
	}
	| DELETEFOUND '(' DATA ',' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataDeleteFound",
			Parameters: []Expression{$5, yyDollar[1].lex.EmptyStr()},
		}
	}
	| DELETEFOUND '(' DATA ',' expression ',' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataDeleteFound",
			Parameters: []Expression{$5, $7},
		}
	}
	;

// struct_find is `$find(arr, Field: value)`: locates the first entry in the
// struct array arr whose Field equals value.  As an expression it yields the
// matched N-element entry slice (or [] if not found).  Also used as the RHS
// of the find_target two-target binding statement below.
struct_find
	: FIND '(' identifier ',' identifier ':' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		// StructName is left empty and resolved after parsing by
		// ResolveStructArrayRefs.  Resolving the array variable here would
		// reject a struct-array global declared later in the file, since
		// forward-declared globals are not yet in scope during parsing.
		$$ = &StructFind{
			yy:    yyDollar[1],
			Array: yyDollar[1].newLValue($3),
			Field: $5,
			Value: $7,
		}
	}
	;

expression
	: unaryexpression
	| struct_named_literal
	| linkset_data
	| struct_find
	| identifier slice '=' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5011, "slice operations not allowed in standard mode")
		}
		$2.yy = yyDollar[1]
		$2.Type = yyDollar[1].checkList($1)
		$2.LHS = yyDollar[1].newLValue($1)
		$2.Value = $4
		$$ = $2
	}
	| identifier PERIOD identifier slice '=' expression
	{
		// Slice-assignment into a stencil-instance member list/string
		// (Magic.Items[i] = v); see the read form above.
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5023, "slice operations not allowed in standard mode")
		}
		$4.yy = yyDollar[1]
		$4.Type = yyDollar[1].checkList($1 + "." + $3)
		$4.LHS = yyDollar[1].newLValue($1 + "." + $3)
		$4.Value = $6
		$$ = $4
	}
	| lvalue '=' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    '=',
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue ADD_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(ADD_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue SUB_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(SUB_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue MUL_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(MUL_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue DIV_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(DIV_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue MOD_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(MOD_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue AND_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[2].Errorf(E5012, "&= not allowed in standard mode")
		}
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(AND_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue OR_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[2].Errorf(E5013, "|= not allowed in standard mode")
		}
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(OR_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue XOR_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[2].Errorf(E5014, "^= not allowed in standard mode")
		}
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(XOR_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue LSHIFT_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[2].Errorf(E5015, "<<= not allowed in standard mode")
		}
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(LSHIFT_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| lvalue RSHIFT_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[2].Errorf(E5016, ">>= not allowed in standard mode")
		}
		$$ = &Binop{
			yy:    yyDollar[2],
			Op:    KeyWord(RSHIFT_ASSIGN),
			Left:  $1,
			Right: $3,
		}
	}
	| expression EQ expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], EQ, $1, $3)
	}
	| expression NEQ expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], NEQ, $1, $3)
	}
	| expression LEQ expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], LEQ, $1, $3)
	}
	| expression GEQ expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], GEQ, $1, $3)
	}
	| expression '<' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '<', $1, $3)
	}
	| expression '>' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '>', $1, $3)
	}
	| expression '+' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '+', $1, $3)
	}
	| expression '-' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '-', $1, $3)
	}
	| expression '*' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '*', $1, $3)
	}
	| expression '/' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '/', $1, $3)
	}
	| expression '%' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '%', $1, $3)
	}
	| expression '&' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '&', $1, $3)
	}
	| expression '|' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '|', $1, $3)
	}
	| expression '^' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], '^', $1, $3)
	}
	| expression BOOLEAN_AND expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], BOOLEAN_AND, $1, $3)
	}
	| expression BOOLEAN_OR expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], BOOLEAN_OR, $1, $3)
	}
	| expression SHIFT_LEFT expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], SHIFT_LEFT, $1, $3)
	}
	| expression SHIFT_RIGHT expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], SHIFT_RIGHT, $1, $3)
	}
	;

unaryexpression
	: '-' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		// The minus stays in the tree even over a literal, so `-3` parses as
		// the author wrote it and `--noopt` can show it back (P1/U1).  The
		// fold that used to happen here lives in Rewrite's *Prefix arm, beside
		// the container fold that has always been there, so the optimized
		// output is unchanged; constEval already folded this shape for every
		// value consumer ($const, $enum, a global initializer).
		$$ = &Prefix{
			yy:    yyDollar[1],
			Op:    '-',
			Right: $2,
		}
	}
	| '!' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Prefix{
			yy:    yyDollar[1],
			Op:    '!',
			Right: $2,
		}
	}
	| '~' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Prefix{
			yy:    yyDollar[1],
			Op:    '~',
			Right: $2,
		}
	}
	| '#'  expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[2].lex.One(), $2)
	}
	| INC_OP lvalue
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Prefix{
			yy:    yyDollar[1],
			Op:    KeyWord(INC_OP),
			Right: $2,
		}
	}
	| DEC_OP lvalue
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Prefix{
			yy:    yyDollar[1],
			Op:    KeyWord(DEC_OP),
			Right: $2,
		}
	}
	| typecast
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| unarypostfixexpression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| '(' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		// Parentheses the author wrote stay in the tree, even around a
		// numeric literal, so `(5)` parses as CompoundExpression{IntConstant}
		// and `--noopt` can show it back (P1/U2).  This used to strip them
		// when isNumeric($2) said the operand was an IntConstant or a
		// FloatConstant, which existed to hand the unary-minus and typecast
		// productions a bare literal to fold; the folds are passes now
		// (FoldNegatedLiterals, unwrapCompound) and neither needs the parser's
		// help.  Removing a redundant paren is an optimization, so it happens
		// where the optimizations are.
		$$ = &CompoundExpression{
			yy:   yyDollar[1],
			Expr: $2,
		}
	}
	| '(' expression ')' slice
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5017, "slice operations not allowed in standard mode")
		}
		$4.yy = yyDollar[1]
		$4.LHS = $2
		$$ = $4
	}
	;

typecast
	: '(' typename ')' unarypostfixexpression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Typecast{
			yy:    yyDollar[1],
			Type:  $2,
			Value: $4,
		}
	}
	// These two productions exist because `-5` is not a
	// unarypostfixexpression, so `(integer)-5` parses only from here.  The
	// minus is kept as a *Prefix rather than folded onto the literal, for the
	// reason given at unaryexpression above (P1/U1).
	| '(' typename ')' '-' FP_CONSTANT
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Typecast{
			yy:   yyDollar[1],
			Type: $2,
			Value: &Prefix{
				yy:    yyDollar[4],
				Op:    '-',
				// $5 is the literal token itself, so its spelling is this
				// node's own; the '-' is a separate token and prints itself.
				Right: &FloatConstant{yy: yyDollar[5], Val: $5, Text: yyDollar[5].text},
			},
		}
	}
	| '(' typename ')' '-' INTEGER_CONSTANT
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Typecast{
			yy:   yyDollar[1],
			Type: $2,
			Value: &Prefix{
				yy:    yyDollar[4],
				Op:    '-',
				Right: &IntConstant{yy: yyDollar[5], Val: $5, Text: yyDollar[5].text},
			},
		}
	}
	| '(' typename ')' '(' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Typecast{
			yy:    yyDollar[1],
			Type:  $2,
			Value: $5,
		}
	}
	| typename '(' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5018, "typename(expression) cast not allowed in standard mode")
		}
		$$ = &Typecast{
			yy:    yyDollar[1],
			Type:  $1,
			Value: $3,
		}
	}
	;

unarypostfixexpression
	: vector_initializer 
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| NOFOLD '(' expression ')'
	{
		// Sits at the postfix/primary level, not the unary level, for two
		// reasons.  Precedence: $no_fold(a + b) * 2 must group as
		// ($no_fold(a + b)) * 2.  And a typecast's operand IS a
		// unarypostfixexpression, so (string)$no_fold(x) only parses from here --
		// it was a syntax error while this lived one level down.
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5019, "$no_fold not allowed in standard mode")
		}
		$$ = &NoFold{
			yy:   yyDollar[1],
			Expr: $3,
		}
	}
	| linkset_data_read
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| quaternion_initializer
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| list_initializer
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| lvalue
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| lvalue INC_OP
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Postfix{
			yy:   yyDollar[1],
			Op:   KeyWord(INC_OP),
			Left: $1,
		}
	}
	| lvalue DEC_OP
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Postfix{
			yy:   yyDollar[1],
			Op:   KeyWord(DEC_OP),
			Left: $1,
		}
	}
	| LEN '(' expressionlist ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if len($3.Exprs) != 1 {
			// Report at the $len keyword, not at the argument list: an EMPTY
			// expressionlist is an empty production, so its yySymType is a
			// recycled stack slot still holding whatever reduce last used it
			// -- for `$len()` that was the injected constants import, and the
			// error named "$missing constants$", a file the author cannot open
			// (U14).  yyDollar[1] is always the user's own `$len`.
			yyDollar[1].Errorf(E0015, "$len takes exactly 1 argument")
		}
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "$len",
			Parameters: $3.Exprs,
		}
	}
	| USED '(' identifier ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5020, "$used not allowed in standard mode")
		}
		yylex.(*yyLex).hasUsed = true
		$$ = &Used{
			yy:   yyDollar[1],
			Name: $3,
		}
	}
	| identifier '(' expressionlist ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       $1,
			Parameters: $3.Exprs,
		}
	}
	| identifier PERIOD identifier '(' expressionlist ')'
	{
		// A stencil-instance member call: Magic.NewChan(...) calls the
		// single flat identifier "Magic.NewChan".  Resolved after
		// ExpandStencils registers the stamped members (the instance
		// does not exist yet at parse time).
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       $1 + "." + $3,
			Parameters: $5.Exprs,
		}
	}
	| identifier '(' expressionlist ')' slice
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5021, "slice operations not allowed in standard mode")
		}
		$5.LHS = &Call{
			yy:         yyDollar[1],
			Name:       $1,
			Parameters: $3.Exprs,
		}
		$5.yy = yyDollar[1]
		$$ = $5
	}
	| identifier slice
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5022, "slice operations not allowed in standard mode")
		}
		$2.yy = yyDollar[1]
		$2.Type = yyDollar[1].checkSlice($1)
		$2.LHS = yyDollar[1].newLValue($1)
		$$ = $2
	}
	| identifier PERIOD identifier slice
	{
		// Slicing a stencil-instance member: Magic.Items[i].  The flat
		// identifier does not exist yet at parse time; like any
		// forward-referenced global, the slice's type self-heals from the
		// resolved LHS after ExpandStencils registers the member.
		setScope(&yyVAL, yylex, yyDollar)
		if yylex.(*yyLex).standard() {
			yyDollar[1].Errorf(E5024, "slice operations not allowed in standard mode")
		}
		$4.yy = yyDollar[1]
		$4.Type = yyDollar[1].checkSlice($1 + "." + $3)
		$4.LHS = yyDollar[1].newLValue($1 + "." + $3)
		$$ = $4
	}
	| PRINT '(' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		yyDollar[1].Errorf(E7003, "print is an internal LL function")
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "print",
			Parameters: []Expression{$3},
		}
	}
	| constant
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	;

vector_initializer
	// A two-component literal is not valid LSL, and without this rule it was
	// not even reported as one: the parser shifted the '>' as a comparison
	// operator and failed at whatever came next, so `vector v = <1,2>;` said
	// "syntax error: unexpected ';'" at the semicolon, naming a token that is
	// exactly where it belongs and no part of the mistake (U6).
	//
	// It costs no conflict.  '<' can only START an expression here (a
	// comparison's '<' is in operator position, after one), so the choice
	// between reducing this and continuing the second expression with a
	// comparison is made by the token AFTER the '>' -- an operand continues
	// the comparison, anything else reduces.  Measured: the generated tables
	// have the same 4 shift/reduce and 1 reduce/reduce as before, and
	// `[a < b, c > d]` and `f(a < b, c > d)` still parse as two comparisons.
	: '<' expression ',' expression '>'	%prec INITIALIZER
	{
		setScope(&yyVAL, yylex, yyDollar)
		yyDollar[1].Errorf(E3037, "a vector literal has three components, a rotation four; this has two")
		// Recovery only -- the compile is already failed.  A third component
		// makes it a well-formed Vector for whatever runs before the error is
		// reported to the author.
		$$ = &Vector{
			yy: yyDollar[2],
			X:  toFloat($2),
			Y:  toFloat($4),
			Z:  &FloatConstant{yy: yyDollar[2]},
		}
	}
	| '<' expression ',' expression ',' expression '>'	%prec INITIALIZER
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Vector{
			yy: yyDollar[2],
			X:  toFloat($2),
			Y:  toFloat($4),
			Z:  toFloat($6),
		}
	}
	;

quaternion_initializer
	: '<' expression ',' expression ',' expression ',' expression '>' %prec INITIALIZER
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Quaternion{
			yy: yyDollar[2],
			X:  toFloat($2),
			Y:  toFloat($4),
			Z:  toFloat($6),
			S:  toFloat($8),
		}
	}
	;

list_initializer
	: '[' expressionlist ']' %prec INITIALIZER
	{
		setScope(&yyVAL, yylex, yyDollar)
		for _, e := range $2.Exprs {
			if e != nil && e.GetType() == LIST {
				yyDollar[2].Errorf(E0016, "lists must not contain lists")
				break
			}
		}
		$$ = &List{
			yy:    yyDollar[1],
			Exprs: $2.Exprs,
		}
	}
	;

// range_target is an lvalue or a `$_`/`_` discard marker (the latter
// requires `#pragma $_`), used to drop the index or entry value of a
// `for (i, v = $range(...))` / `$egnar` loop.
range_target
	: lvalue
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| DISCARD
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = (*LValue)(nil)
	}
	;

// find_target is an lvalue or a `$_`/`_` discard marker (the latter requires
// `#pragma $_`), used in the `idx, e = $find(...)` two-target binding
// statement to drop the index or entry result.
find_target
	: lvalue
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}
	| DISCARD
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = (*LValue)(nil)
	}
	;

lvalue
	: identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		// A $const reference keeps its NAME here (P1/U3).  This used to be
		// lookupConst, which substituted the const's value as it parsed, so
		// the name never entered the AST at all and no printer could recover
		// it.  ExpandConst does the substitution instead -- it already did,
		// for every compile, which is what made the parser's copy redundant.
		if c := yyDollar[1].constRef($1); c != nil {
			$$ = c
		} else {
			$$ = yyDollar[1].newLValue($1)
		}
	}
	| identifier PERIOD identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		// A component of a $const vector or rotation is itself a constant, and
		// is folded to one here -- the base of a `.` has to be an lvalue in
		// LSL, and a $const is not one (U5).  Nil for every other kind of
		// name, including a $const of another type, which falls through to the
		// ordinary path and its "not a variable" message.
		if c := yyDollar[1].lookupConstComponent($1, $3); c != nil {
			$$ = c
			break
		}
		lval := yyDollar[1].newLValue($1)
		yyDollar[1].lex.debugf("Get LValue: %s %v\n", $1, lval.Type)
		switch lval.Type {
		case LIST:
			// Could be a struct-backed list variable or parameter.
			src := yyDollar[1].Lookup($1)
			if src != nil {
				structName, isArray := structNodeInfo(src.Node)
				if structName != "" && !isArray {
					$$ = &StructFieldRef{
						yy:         yyDollar[2],
						Var:        lval,
						Field:      $3,
						StructName: structName,
					}
					break
				}
			}
			yyDollar[1].Errorf(E0017, "invalid type %v in %s.%s\n", lval.Type, yyDollar[1].nanName($1, lval.Source), $3)
			$$ = lval
		case VECTOR:
			switch $3 {
			case "x", "y", "z":
			default:
				yyDollar[3].Errorf(E0018, "vector element must be x, y, or z, not %s", yyDollar[3].nanName($3, yyDollar[3].Lookup($3)))
			}
			$$ = &Binop{
				yy:   yyDollar[2],
				Op:   '.',
				Left: lval,
				Right: &LValue{
					yy:   yyDollar[1],
					Type: FLOAT,
					Name: $3,
				},
			}
		case QUATERNION:
			switch $3 {
			case "x", "y", "z", "s":
			default:
				yyDollar[3].Errorf(E0019, "rotation element must be x, y, z, or s, not %s", yyDollar[3].nanName($3, yyDollar[3].Lookup($3)))
			}
			$$ = &Binop{
				yy:   yyDollar[2],
				Op:   '.',
				Left: lval,
				Right: &LValue{
					yy:   yyDollar[1],
					Type: FLOAT,
					Name: $3,
				},
			}
		case 0:
			// The variable's type is unknown here -- most often a forward
			// reference to a global declared later in the file (not yet in
			// scope during parsing).  Build a deferred field access, marked by
			// a type-0 Right LValue, and resolve it post-parse in
			// ResolveFieldRefs (vector/rotation component, or a struct
			// singleton field), once the type is known.
			$$ = &Binop{
				yy:   yyDollar[2],
				Op:   '.',
				Left: lval,
				Right: &LValue{
					yy:   yyDollar[3],
					Name: $3,
				},
			}
		default:
			yyDollar[1].Errorf(E0020, "invalid type %v in %s.%s\n", lval.Type, yyDollar[1].nanName($1, lval.Source), $3)
			$$ = lval
		}
	}
	| identifier '[' expression ']' PERIOD identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		// StructName is left empty and resolved after parsing by
		// ResolveStructArrayRefs, so the array variable may be declared later
		// in the file (forward-declared globals are not yet in scope here).
		$$ = &StructFieldRef{
			yy:    yyDollar[5],
			Var:   yyDollar[1].newLValue($1),
			Index: $3,
			Field: $6,
		}
	}
	| identifier '[' expression ']' PERIOD identifier PERIOD identifier
	{
		// arr[i].Field.component -- a vector or rotation COMPONENT of a
		// struct ARRAY field.  There is nothing ambiguous to resolve here,
		// unlike the singleton A.B.C: the brackets already say that A is an
		// array and that A[i].B is a field, so the shape is built directly
		// rather than parked for ResolveFieldRefs to retry.
		//
		// It is nonetheless the SAME shape resolveNestedFieldRef builds for
		// the singleton -- a Binop '.' over a StructFieldRef -- so
		// expandStructFieldComponents handles both; the only difference is
		// the non-nil Index, and the extra care that index needs there.
		//
		// The component is typed FLOAT, which every vector and rotation
		// component is, and which is also what stops ResolveFieldRefs
		// mistaking this for a deferred `var.field` access (it re-examines
		// only a type-0 Right).  Whether the FIELD has this component at
		// all cannot be checked until the struct declarations are collected,
		// so that check is expandStructFieldComponents'.  StructName is left
		// empty for ResolveStructArrayRefs, exactly as above.
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy: yyDollar[7],
			Op: '.',
			Left: &StructFieldRef{
				yy:    yyDollar[5],
				Var:   yyDollar[1].newLValue($1),
				Index: $3,
				Field: $6,
			},
			Right: &LValue{
				yy:   yyDollar[8],
				Type: FLOAT,
				Name: $8,
			},
		}
	}
	| identifier PERIOD identifier PERIOD identifier
	{
		// A.B.C resolves the leftmost pair first: A.B is a stencil-instance
		// member (one flat identifier), .C is then a vector/rotation
		// component of it.  The instance does not exist yet at parse time,
		// so build the same deferred type-0 shape the two-part form uses;
		// ResolveFieldRefs types it once the stamped member is registered.
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy: yyDollar[4],
			Op: '.',
			Left: &LValue{
				yy:   yyDollar[1],
				Name: $1 + "." + $3,
			},
			Right: &LValue{
				yy:   yyDollar[5],
				Name: $5,
			},
		}
	}
	;

identifier
	: IDENTIFIER
	{
		setScope(&yyVAL, yylex, yyDollar)
		yyVAL = yyDollar[1]
		$$ = $1
	}
	| MARKED_IDENTIFIER
	{
		// A stencil member (".Chan").  The lexer only produces this token
		// inside a $stencil declaration, so ordinary code never sees it;
		// which member positions are legal is checked semantically.
		setScope(&yyVAL, yylex, yyDollar)
		yyVAL = yyDollar[1]
		$$ = $1
	}
	;

identifier_list
	: ',' identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		yyVAL = yyDollar[2]
		$$ = []string{$2}
	}
	| ',' identifier identifier_list
	{
		setScope(&yyVAL, yylex, yyDollar)
		yyVAL = yyDollar[2]
		$$ = append([]string{$2}, $3...)
	}
	;
