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
			lex.Error("lex missing scope")
		}
		if yy[i].lex == nil {
			// This reduces the pain of displaying these,
			// sonewhat.
			yy[i].lex = lex
			yy[i].data = nil
			yy[i].scope = nil
			// panic(fmt.Sprintf("%s:%d: %d Missing lexor\n%s", yy[i].file, yy[i].line, i, mkpretty(yy[i])))
			yy[i].Errorf("Missing lexer!")
		}
	}
	return lex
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
	missingPrims = _gpnN;{{end}}
	integer _gpnP;
	while (++_gpnP <= _gpnN) {
		string __gpnName = llGetLinkName(_gpnP);
{{- range $x, $n := .Names}}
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
%}

%union {
	// These values are used outside of the parser.
	lex           *yyLex
	line          int
	column        int
	file          string
	data          []byte // source where error came from
	index         int    // index into source at end of token
	reached       bool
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
	exprmap       *Map
	floatconstant *FloatConstant
	function      *Function
	intconstant   *IntConstant
	list          *List
	dict          *Map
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
}

%token			INTEGER
%token			FLOAT
%token			STRING
%token			LLKEY
%token			VECTOR
%token			QUATERNION
%token			LIST
%token			MAP

%token			CAP
%token			DATA
%token			DELETE
%token			FIND
%token			KEYS

%token			STATE
%token			EVENT
%token			JUMP
%token			RETURN

%token			FUNCTION
%token			VARIABLE

%token			INLINE
%token			IRETURN
%token                  CONST
%token                  ERROR
%token                  ALIAS
%token                  INIT

%token <sval>		LEN
%token <sval>		IDENTIFIER
%token <sval>		PATH
%token <sval>		STATE_DEFAULT
%token <sval>		DATE
%token <sval>		CHAR

%token <ival>		INTEGER_CONSTANT
%token <ival>		INTEGER_TRUE
%token <ival>		INTEGER_FALSE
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
%token                  VOID
%token                  EVENT_DECL

%token			PRINT
%token			GETPRIMS
%token			NOSIDEEFFECT
%token			REFERENCE
%token			RANGE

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
%type <expression>    constant
%type <expression>    expression
%type <expression>    lvalue
%type <expression>    unaryexpression
%type <expression>    unarypostfixexpression
%type <exprlist>      expressionlist
%type <exprlist>      nextexpressionlist
%type <exprmap>       expressionmap
%type <exprmap>       nextexpressionmap
%type <floatconstant> fp_constant
%type <function>      function_parameters
%type <function>      global_function
%type <function>      global_function_decl
%type <globallist>    global_variables
%type <globallist>    globals
%type <intconstant>   integer_constant
%type <keyword>       typename
%type <list>          list_initializer
%type <dict>          map_initializer
%type <node>          global
%type <quaternion>    quaternion_initializer
%type <scope>         startscope
%type <script>        lscript_program
%type <script>        program
%type <state>         default
%type <state>         state
%type <ival>          switch
%type <statement>     const
%type <globallist>    consts
%type <statement>     one_statement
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
		lex := setScope(&yyVAL, yylex, yyDollar)
		if _, ok := lex.aliases[$2]; ok {
			yyDollar[2].Errorf("%s already aliased", $2)
		}
		lex.aliases[$2] = $4
		$$ = &EmptyStatement{yy: yyDollar[1]}
	}
	| INLINE global_function
	{
		setScope(&yyVAL, yylex, yyDollar)
		$2.Inlined = true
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
	| NOSIDEEFFECT '(' identifier ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if src := yyDollar[3].Lookup($3); src != nil {
			src.NoSideEffect = true
		} else {
			yyDollar[3].Errorf("$noSideEffect: unknown identifier %s", $3)
		}
		$$ = nil
	}
	| REFERENCE '(' identifier ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if src := yyDollar[3].Lookup($3); src != nil {
			src.Referenced = true
		} else {
			yyDollar[3].Errorf("$reference: unknown identifier %s", $3)
		}
		$$ = nil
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
		yyDollar[1].addIdentifier($1.Type, $1.Name, $<variabledecl>$)
	}
	'=' expression ';'
	{
		setScope(&yyVAL,yylex, yyDollar)
		v := globalEval($4)
		if v == nil {
			yyDollar[4].Errorf("not a global constant")
		}
		if !isConstant(v) {
			yyDollar[4].Errorf("%s not assigned constant value", $1.Name)
		}
		$<variabledecl>2.Value = v
		$$ = &GlobalList{
			yy:      yyDollar[1],
			Globals: []Node{$<variabledecl>2},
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
		$$ = yyDollar[1].file
	}
	| DATE
	{
		$$ = yylex.(*yyLex).date
	}
	| CHAR '(' INTEGER_CONSTANT ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		if $3 == 0 {
			$$ = string([]byte{0})
		} else {
			var buf [64]byte
			i := len(buf)
			n := $3
			for n != 0 {
				i--
				buf[i] = byte(n & 0xff)
				n >>= 8
			}
			$$ = string(buf[i:])
		}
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
		$$ = &StringConstant{yy: yyDollar[1], Val: $1}
		if isConstant($2.Start) && isConstant($2.Stop) {
			var s, e int32
			if t, ok := $2.Start.(*IntConstant); ok {
				s = t.Val
			} else {
				yyDollar[2].Errorf("10: indicies must be integers: %v", $2.Start)
			}
			if t, ok := $2.Stop.(*IntConstant); ok {
				e = t.Val
			} else {
				yyDollar[2].Errorf("11: indicies must be integers: %v", $2.Stop)
			}
			if s < 0 {
				s += int32(len($1))
			}
			if e < 0 {
				e += int32(len($1))
			}
			switch {
			case s < 0, s >= int32(len($1)), e < 0, e >= int32(len($1)):
				yyDollar[2].Errorf("index out of range")
			case s > e:
				yyDollar[2].Errorf("index out of order")
			default:
				$$ = &StringConstant{yy: yyDollar[1], Val: $1[s : e+1]}
			}
		} else {
			$$ = &Call{
				yy:     yyDollar[1],
				Return: STRING,
				Name:   "llGetSubString",
				Parameters: []Expression{
					$$,
					$2.Start,
					$2.Stop,
				},
			}
		}
	}
	| string_constant
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &StringConstant{yy: yyDollar[1], Val: $1}
	}
	;

fp_constant
	: FP_CONSTANT
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &FloatConstant{yy: yyDollar[1], Val: $1}
	}
	| '-' FP_CONSTANT
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &FloatConstant{yy: yyDollar[1], Val: -$2}
	}
	;

integer_constant
	: INTEGER_CONSTANT
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &IntConstant{yy: yyDollar[1], Val: $1}
	}
	| '-' INTEGER_CONSTANT
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &IntConstant{yy: yyDollar[1], Val: -$2}
	}
	| LINE
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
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
	| MAP
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = MAP
	}
	;

event_decl
	: EVENT_DECL identifier '(' startscope ')' ';'
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		lex.newEvent($2, nil)
		lex.popScope()
	}
	| EVENT_DECL identifier '(' startscope function_parameters ')' ';'
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		lex.newEvent($2, $5.Parameters)
		lex.popScope()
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
		yyDollar[1].newFunction($1)
		lex.popScope()
		$$ = nil
	}
	| GETPRIMS '(' prim_list ')' ';'
	{
		lex := setScope(&yyVAL, yylex, yyDollar)
		$$ = nil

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
	;

startscope
	:
	{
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
			yyDollar[1].Errorf("expecting a statement")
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
			yyDollar[1].Errorf("expecting a statement")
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
		yyDollar[1].Errorf("must be a single statement")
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
			yyDollar[3].Errorf("$reference: unknown identifier %s", $3)
		}
		$$ = &EmptyStatement{yy: yyDollar[1]}
	}
	| expression ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &AStatement{yy: yyDollar[1], Node: $1}
	}
	| lvalue VAR_ASSIGN expression ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		decl := &VariableDecl{
			yy:    yyDollar[2],
			Name:  $1.(*LValue).Name,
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
	| startscope block
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		$$ = &AStatement{yy: yyDollar[2], Node: $2}
	}
	| IF expression block %prec LOWER_THAN_IF_ELSE
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &If{
			yy:   yyDollar[1],
			Expr: $2,
			Body: $3,
		}
	}
	| IF expression block ELSE one_statement %prec LOWER_THAN_IF
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &If{
			yy:   yyDollar[1],
			Expr: $2,
			Body: $3,
			Else: $5,
		}
	}
	| IF '(' expression ')' one_statement	%prec LOWER_THAN_ELSE
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &If{
			yy:   yyDollar[1],
			Expr: $3,
			Body: $5,
		}
	}
	| IF '(' expression ')' one_statement ELSE one_statement %prec ELSE
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &If{
			yy:   yyDollar[1],
			Expr: $3,
			Body: $5,
			Else: $7,
		}
	}
	| FOR '(' expressionlist ';' expression ';' expressionlist ')' one_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		if isFalse($5) {
			$7.Exprs = nil
			$9 = &EmptyStatement{yy: yyDollar[9]}
		}
		$$ = &For{
			yy:    yyDollar[1],
			Expr1: $3,
			Expr2: $5,
			Expr3: $7,
			Body:  $9,
		}
	}
	| FOR '(' ')' one_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		// This is the Go synonym for while (TRUE)
		$$ = &While{
			yy:   yyDollar[1],
			Expr: True,
			Body: $4,
		}
	}
	| FOR '(' expression ')' one_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		// This is the Go synonym for while (expression)
		if isFalse($3) {
			$5 = &EmptyStatement{yy: yyDollar[3]}
		}
		$$ = &While{
			yy:   yyDollar[1],
			Expr: $3,
			Body: $5,
		}
	}
	| DO one_statement WHILE '(' expression ')' ';'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Do{
			yy:   yyDollar[1],
			Expr: $5,
			Body: $2,
		}
	}
	| WHILE '(' expression ')' one_statement
	{
		setScope(&yyVAL, yylex, yyDollar)
		// This probably should be in the optimizer.
		if isFalse($3) {
			$5 = &EmptyStatement{yy: yyDollar[3]}
		}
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
		$$ = yyDollar[2].newBlock([]Statement{$4})
	}
	| startscope switch '(' expression ')' '{' switch_cases '}'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$7.Expr = $4
		$7.Mode = $2
		$$ = yyDollar[2].newBlock([]Statement{$7})
	}
	| FOR lvalue '=' range
	{
		setScope(&yyVAL, yylex, yyDollar)
		$4.Target = $2.(*LValue)
		$$ = $4
	}
	| FOR lvalue ',' lvalue '=' range
	{
		setScope(&yyVAL, yylex, yyDollar)
		$6.I = $2.(*LValue)
		$6.Target = $4.(*LValue)
		$$ = $6
	}
	;

range
	: RANGE '(' expression ')' block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Range {
			yy: yyDollar[1],
			List: $3,
			Body: $5,
		}
	}
	| RANGE '(' expression ',' expression ')' block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Range {
			yy: yyDollar[1],
			List: $3,
			Stride: $5,
			Body: $7,
		}
	}
	| RANGE '(' expression ',' expression ',' expression ')' block
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Range {
			yy: yyDollar[1],
			List: $3,
			Stride: $5,
			Index: $7,
			Body: $9,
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
		$$ = &Case{
			yy:         yyDollar[1],
			Exprs:      $3.Exprs,
			Statements: $5,
		}
	}
	| startscope switch_default ':' statements
	{
		setScope(&yyVAL, yylex, yyDollar).popScope()
		$$ = &Case{
			yy:         yyDollar[1],
			Statements: $4,
		}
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
		v := constEval($3)
		if v == nil {
			yyDollar[3].Errorf("consts must be constants: %T", $3)
			v = $3
		}
		$$ = yyDollar[1].newConst($1, v)
	}
	| identifier '?' '=' expression 
	{
		setScope(&yyVAL, yylex, yyDollar)
		if yyDollar[1].Lookup($1) != nil {
			$$ = &NoStatement{yy: yyDollar[1]}
			break
		}
		v := constEval($4)
		if v == nil {
			yyDollar[4].Errorf("consts must be constants: %T", $4)
			v = $4
		}
		$$ = yyDollar[1].newConst($1, v)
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
		if !isConstant($7) || $7.GetType() != INTEGER {
			yyDollar[7].Errorf("enums must be constant integers")
		} else {
			start = $7.(*IntConstant).Val
		}
		var s []*Const
		s = append(s, yyDollar[5].newConst($5, &IntConstant{yy: yyDollar[5], Val: int32(start)}))
		start++
		for i, n := range $9 {
			s = append(s, yyDollar[9].newConst(n, &IntConstant{yy: yyDollar[3], Val: int32(start + int32(i))}))
		}
		$$ = &Enum{yy: yyDollar[1], Enums: s}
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

		debugf("New %s %v\n", $2, $1)
		yyDollar[1].addIdentifier($1, $2, v)
		$$ = append($$, v)
	}
	| typename identifier identifier_list
	{
		setScope(&yyVAL, yylex, yyDollar)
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

		yyDollar[1].addIdentifier($1, $2, $<variabledecl>$)
	}
	'=' expression
	{
		yyDollar[3].lex = yyDollar[1].lex
		setScope(&yyVAL,yylex, yyDollar)
		$<variabledecl>3.Value = $5
		$$ = append($$, $<variabledecl>3)
	}
	;

expressionmap
	: /* empty */
	{
		yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
		yyVAL.scope = yyVAL.lex.scope
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Map{yy: yyVAL}
	}
	| nextexpressionmap
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = $1
	}

nextexpressionmap
	: expression ':' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		me := &MapEntry{
			yy:    yyDollar[1],
			Key:   $1,
			Value: $3,
		}
		$$ = &Map{yy: yyDollar[1], Map: []Expression{me}}
	}
	| expression ':' expression ',' nextexpressionmap
	{
		setScope(&yyVAL, yylex, yyDollar)
		me := &MapEntry{
			yy:    yyDollar[1],
			Key:   $1,
			Value: $3,
		}
		$$ = $5
		$5.Map = append([]Expression{me}, $5.Map...)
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
			Stop:  $2,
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

linkset_data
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
			Parameters: []Expression{$5, End64K},
		}
	}
	| KEYS '(' DATA ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataListKeys",
			Parameters: []Expression{ZeroInt, End64K},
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
			Parameters: []Expression{$5, $7, End64K},
		}
	}
	| FIND '(' DATA ',' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "llLinksetDataFindKeys",
			Parameters: []Expression{$5, ZeroInt, End64K},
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
	| DATA '[' expression ']' '=' expression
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
			yy:         yyDollar[1],
			Name:       "llLinksetDataReset",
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
	;

expression
	: unaryexpression
	| linkset_data
	| identifier slice '=' expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$2.yy = yyDollar[1]
		$2.Type = yyDollar[1].checkList($1)
		$2.LHS = yyDollar[1].newLValue($1)
		$2.Value = $4
		$$ = $2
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
		$$ = &Binop{
			yy:   yyDollar[2],
			Op:   KeyWord('='),
			Left: $1,
			Right: &Binop{
				yy:    yyDollar[3],
				Op:    KeyWord('&'),
				Left:  $1,
				Right: $3,
			},
		}
	}
	| lvalue OR_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:   yyDollar[2],
			Op:   KeyWord('='),
			Left: $1,
			Right: &Binop{
				Op:    KeyWord('|'),
				yy:    yyDollar[3],
				Left:  $1,
				Right: $3,
			},
		}
	}
	| lvalue XOR_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:   yyDollar[2],
			Op:   KeyWord('='),
			Left: $1,
			Right: &Binop{
				yy:    yyDollar[3],
				Op:    KeyWord('^'),
				Left:  $1,
				Right: $3,
			},
		}
	}
	| lvalue LSHIFT_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:   yyDollar[2],
			Op:   KeyWord('='),
			Left: $1,
			Right: &Binop{
				yy:    yyDollar[3],
				Op:    SHIFT_LEFT,
				Left:  $1,
				Right: $3,
			},
		}
	}
	| lvalue RSHIFT_ASSIGN expression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Binop{
			yy:   yyDollar[2],
			Op:   KeyWord('='),
			Left: $1,
			Right: &Binop{
				yy:    yyDollar[3],
				Op:    SHIFT_RIGHT,
				Left:  $1,
				Right: $3,
			},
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
		switch t := $2.(type) {
		case *IntConstant:
			$$ = &IntConstant{yy: t.yy, Val: -t.Val}
		case *FloatConstant:
			$$ = &FloatConstant{yy: t.yy, Val: -t.Val}
		default:
			$$ = &Prefix{
				yy:    yyDollar[1],
				Op:    '-',
				Right: $2,
			}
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
		$$ = doBinop(yyDollar[2], SHIFT_LEFT, One, $2)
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
		if isNumeric($2) != 0 {
			$$ = $2
		} else {
			$$ = &CompoundExpression{
				yy:   yyDollar[1],
				Expr: $2,
			}
		}
	}
	| '(' expression ')' slice
	{
		setScope(&yyVAL, yylex, yyDollar)
		$4.yy = yyDollar[1]
		$4.LHS = $2
		$$ = $4
	}
	;

typecast
	: '(' typename ')' lvalue
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Typecast{
			yy:    yyDollar[1],
			Type:  $2,
			Value: $4,
		}
	}
	| '(' typename ')' constant
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Typecast{
			yy:    yyDollar[1],
			Type:  $2,
			Value: $4,
		}
	}
	| '(' typename ')' unarypostfixexpression
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Typecast{
			yy:    yyDollar[1],
			Type:  $2,
			Value: $4,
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
	| map_initializer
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
			yyDollar[3].Errorf("$len takes exactly 1 argument")
		}
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "$len",
			Parameters: $3.Exprs,
		}
	}
	| '?' identifier '[' expression ']'
	{
		setScope(&yyVAL, yylex, yyDollar)
		$$ = &Call{
			yy:         yyDollar[1],
			Name:       "__mapExists",
			Parameters: []Expression{yyDollar[2].newLValue($2), $4},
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
	| identifier '(' expressionlist ')' slice
	{
		setScope(&yyVAL, yylex, yyDollar)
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
		$2.yy = yyDollar[1]
		$2.Type = yyDollar[1].checkSlice($1)
		$2.LHS = yyDollar[1].newLValue($1)
		$$ = $2
	}
	| PRINT '(' expression ')'
	{
		setScope(&yyVAL, yylex, yyDollar)
		yyDollar[1].Errorf("print is an internal LL function")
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
	: '<' expression ',' expression ',' expression '>'	%prec INITIALIZER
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
			if e.GetType() == LIST {
				yyDollar[2].Errorf("lists must not contain lists")
				break
			}
		}
		$$ = &List{
			yy:    yyDollar[1],
			Exprs: $2.Exprs,
		}
	}
	;

map_initializer
	: '[' '[' expressionmap ']' ']' %prec INITIALIZER
	{
		setScope(&yyVAL, yylex, yyDollar)
		for _, e := range $3.Map {
			e := e.(*MapEntry)
			if e.Key.GetType() == LIST || e.Value.GetType() == LIST {
				yyDollar[3].Errorf("maps must not contain lists")
				break
			}
		}
		$$ = &Map{
			yy:  yyDollar[1],
			Map: $3.Map,
		}
	}
	;
	

lvalue
	: identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		if c := yyDollar[1].lookupConst($1); c != nil {
			$$ = c
		} else {
			$$ = yyDollar[1].newLValue($1)
		}
	}
	| identifier PERIOD identifier
	{
		setScope(&yyVAL, yylex, yyDollar)
		lval := yyDollar[1].newLValue($1)
		debugf("Get LValue: %s %v\n", $1, lval.Type)
		switch lval.Type {
		case VECTOR:
			switch $3 {
			case "x", "y", "z":
			default:
				yyDollar[3].Errorf("vector element must be x, y, or z, not %s", $3)
			}
		case QUATERNION:
			switch $3 {
			case "x", "y", "z", "s":
			default:
				yyDollar[3].Errorf("rotation element must be x, y, z, or s, not %s", $3)
			}

		default:
			yyDollar[1].Errorf("invalid type %v in %s.%s\n", lval.Type, $1, $3)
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
	}
	;

identifier
	: IDENTIFIER
	{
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
