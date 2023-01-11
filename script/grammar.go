//line grammar.y:2
package script

import __yyfmt__ "fmt"

//line grammar.y:2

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

//line grammar.y:83
type yySymType struct {
	yys int
	// These values are used outside of the parser.
	lex      *yyLex
	line     int
	column   int
	file     string
	data     []byte // source where error came from
	index    int    // index into source at end of token
	reached  bool
	oldScope int
	scope    *Scope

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
	eventdecl     *EventDecl
}

const INTEGER = 57346
const FLOAT = 57347
const STRING = 57348
const LLKEY = 57349
const VECTOR = 57350
const QUATERNION = 57351
const LIST = 57352
const MAP = 57353
const STATE = 57354
const EVENT = 57355
const JUMP = 57356
const RETURN = 57357
const FUNCTION = 57358
const VARIABLE = 57359
const INLINE = 57360
const IRETURN = 57361
const CONST = 57362
const ERROR = 57363
const ALIAS = 57364
const INIT = 57365
const LEN = 57366
const IDENTIFIER = 57367
const PATH = 57368
const STATE_DEFAULT = 57369
const DATE = 57370
const INTEGER_CONSTANT = 57371
const INTEGER_TRUE = 57372
const INTEGER_FALSE = 57373
const LINE = 57374
const FP_CONSTANT = 57375
const STRING_CONSTANT = 57376
const FORMATTED_STRING = 57377
const MAGIC = 57378
const INC_OP = 57379
const DEC_OP = 57380
const ADD_ASSIGN = 57381
const SUB_ASSIGN = 57382
const MUL_ASSIGN = 57383
const DIV_ASSIGN = 57384
const MOD_ASSIGN = 57385
const VAR_ASSIGN = 57386
const OR_ASSIGN = 57387
const AND_ASSIGN = 57388
const XOR_ASSIGN = 57389
const LSHIFT_ASSIGN = 57390
const RSHIFT_ASSIGN = 57391
const EQ = 57392
const NEQ = 57393
const GEQ = 57394
const LEQ = 57395
const BOOLEAN_AND = 57396
const BOOLEAN_OR = 57397
const SHIFT_LEFT = 57398
const SHIFT_RIGHT = 57399
const IF = 57400
const ELSE = 57401
const FOR = 57402
const DO = 57403
const WHILE = 57404
const SWITCH = 57405
const RSWITCH = 57406
const ISWITCH = 57407
const CASE = 57408
const DEFAULT = 57409
const BREAK = 57410
const ENUM = 57411
const VOID = 57412
const EVENT_DECL = 57413
const PRINT = 57414
const GETPRIMS = 57415
const PERIOD = 57416
const TOUCH_INVALID_VECTOR = 57417
const TOUCH_INVALID_TEXCOORD = 57418
const LOWER_THAN_IF_ELSE = 57419
const LOWER_THAN_IF = 57420
const LOWER_THAN_ELSE = 57421
const INITIALIZER = 57422

var yyToknames = [...]string{
	"$end",
	"error",
	"$unk",
	"INTEGER",
	"FLOAT",
	"STRING",
	"LLKEY",
	"VECTOR",
	"QUATERNION",
	"LIST",
	"MAP",
	"STATE",
	"EVENT",
	"JUMP",
	"RETURN",
	"FUNCTION",
	"VARIABLE",
	"INLINE",
	"IRETURN",
	"CONST",
	"ERROR",
	"ALIAS",
	"INIT",
	"LEN",
	"IDENTIFIER",
	"PATH",
	"STATE_DEFAULT",
	"DATE",
	"INTEGER_CONSTANT",
	"INTEGER_TRUE",
	"INTEGER_FALSE",
	"LINE",
	"FP_CONSTANT",
	"STRING_CONSTANT",
	"FORMATTED_STRING",
	"MAGIC",
	"INC_OP",
	"DEC_OP",
	"ADD_ASSIGN",
	"SUB_ASSIGN",
	"MUL_ASSIGN",
	"DIV_ASSIGN",
	"MOD_ASSIGN",
	"VAR_ASSIGN",
	"OR_ASSIGN",
	"AND_ASSIGN",
	"XOR_ASSIGN",
	"LSHIFT_ASSIGN",
	"RSHIFT_ASSIGN",
	"EQ",
	"NEQ",
	"GEQ",
	"LEQ",
	"BOOLEAN_AND",
	"BOOLEAN_OR",
	"SHIFT_LEFT",
	"SHIFT_RIGHT",
	"IF",
	"ELSE",
	"FOR",
	"DO",
	"WHILE",
	"SWITCH",
	"RSWITCH",
	"ISWITCH",
	"CASE",
	"DEFAULT",
	"BREAK",
	"ENUM",
	"VOID",
	"EVENT_DECL",
	"PRINT",
	"GETPRIMS",
	"PERIOD",
	"TOUCH_INVALID_VECTOR",
	"TOUCH_INVALID_TEXCOORD",
	"LOWER_THAN_IF_ELSE",
	"LOWER_THAN_IF",
	"LOWER_THAN_ELSE",
	"'='",
	"'|'",
	"'^'",
	"'&'",
	"'<'",
	"'>'",
	"'+'",
	"'-'",
	"'*'",
	"'/'",
	"'%'",
	"'#'",
	"'!'",
	"'~'",
	"'?'",
	"INITIALIZER",
	"';'",
	"'('",
	"')'",
	"','",
	"'{'",
	"'}'",
	"'@'",
	"':'",
	"'\\n'",
	"'['",
	"']'",
}
var yyStatenames = [...]string{}

const yyEofCode = 1
const yyErrCode = 2
const yyInitialStackSize = 16

//line yacctab:1
var yyExca = [...]int{
	-1, 1,
	1, -1,
	-2, 0,
	-1, 230,
	96, 128,
	-2, 130,
	-1, 352,
	101, 109,
	-2, 76,
	-1, 356,
	63, 76,
	64, 76,
	65, 76,
	100, 76,
	-2, 183,
	-1, 436,
	63, 76,
	64, 76,
	65, 76,
	100, 76,
	-2, 112,
	-1, 446,
	63, 76,
	64, 76,
	65, 76,
	100, 76,
	-2, 111,
}

const yyNprod = 214
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 2509

var yyAct = [...]int{

	102, 161, 92, 151, 25, 58, 247, 333, 266, 249,
	25, 351, 369, 80, 43, 228, 25, 122, 419, 105,
	380, 150, 131, 331, 50, 229, 346, 328, 223, 224,
	162, 347, 344, 435, 424, 54, 447, 394, 227, 271,
	137, 145, 217, 218, 219, 309, 229, 425, 308, 55,
	347, 68, 44, 44, 36, 153, 91, 67, 49, 52,
	48, 53, 340, 53, 69, 231, 326, 36, 259, 256,
	450, 448, 78, 113, 389, 387, 384, 360, 149, 44,
	376, 363, 155, 89, 349, 348, 342, 163, 268, 255,
	165, 103, 157, 155, 231, 148, 113, 253, 245, 93,
	177, 243, 225, 160, 156, 222, 172, 220, 90, 88,
	168, 85, 113, 83, 103, 52, 234, 235, 236, 237,
	215, 63, 171, 56, 241, 226, 440, 242, 393, 44,
	103, 386, 357, 341, 246, 250, 276, 275, 367, 231,
	274, 238, 240, 273, 258, 167, 252, 214, 180, 179,
	251, 28, 29, 30, 31, 32, 33, 34, 35, 84,
	76, 190, 191, 192, 155, 265, 317, 264, 86, 81,
	164, 77, 155, 28, 29, 30, 31, 32, 33, 34,
	35, 70, 87, 278, 279, 280, 281, 282, 283, 284,
	285, 286, 287, 288, 289, 290, 291, 292, 293, 294,
	295, 296, 297, 298, 299, 300, 301, 302, 303, 304,
	305, 306, 307, 272, 228, 315, 262, 188, 189, 190,
	191, 192, 311, 314, 270, 242, 316, 82, 250, 312,
	320, 71, 324, 36, 318, 310, 28, 29, 30, 31,
	32, 33, 34, 35, 250, 336, 329, 426, 355, 334,
	327, 73, 212, 213, 142, 322, 143, 155, 39, 159,
	155, 399, 141, 198, 199, 343, 416, 269, 345, 36,
	415, 174, 18, 339, 36, 28, 29, 30, 31, 32,
	33, 34, 35, 260, 158, 28, 29, 30, 31, 32,
	33, 34, 35, 188, 189, 190, 191, 192, 74, 65,
	396, 398, 59, 19, 146, 41, 9, 110, 14, 337,
	354, 323, 338, 4, 14, 397, 47, 113, 362, 46,
	38, 51, 366, 169, 13, 1, 147, 61, 353, 377,
	261, 379, 5, 124, 104, 103, 250, 37, 154, 121,
	352, 15, 358, 216, 372, 382, 40, 390, 370, 371,
	388, 383, 7, 2, 385, 3, 391, 125, 404, 113,
	113, 406, 6, 113, 395, 113, 409, 127, 412, 166,
	126, 135, 353, 8, 413, 20, 408, 103, 103, 152,
	136, 103, 420, 103, 401, 402, 332, 414, 405, 111,
	407, 72, 16, 263, 0, 0, 0, 250, 0, 421,
	0, 0, 0, 423, 427, 0, 212, 213, 202, 203,
	204, 205, 206, 200, 208, 207, 209, 210, 211, 432,
	0, 0, 0, 0, 0, 0, 0, 436, 113, 250,
	113, 434, 0, 0, 444, 439, 445, 437, 446, 113,
	113, 443, 283, 449, 0, 353, 103, 0, 103, 201,
	113, 0, 113, 283, 93, 438, 0, 103, 103, 0,
	112, 26, 0, 0, 0, 93, 171, 26, 103, 0,
	103, 42, 45, 26, 0, 0, 171, 451, 0, 0,
	0, 0, 0, 57, 60, 0, 62, 0, 64, 182,
	183, 185, 184, 196, 197, 198, 199, 0, 0, 0,
	0, 0, 66, 0, 0, 0, 0, 0, 0, 75,
	0, 0, 0, 0, 79, 0, 0, 0, 0, 0,
	194, 195, 193, 186, 187, 188, 189, 190, 191, 192,
	0, 144, 0, 75, 0, 75, 0, 0, 335, 0,
	0, 0, 365, 0, 0, 364, 0, 0, 182, 183,
	185, 184, 75, 0, 198, 199, 0, 173, 175, 176,
	0, 182, 183, 185, 184, 196, 197, 198, 199, 0,
	0, 0, 0, 0, 230, 60, 0, 0, 0, 0,
	239, 239, 186, 187, 188, 189, 190, 191, 192, 0,
	244, 0, 194, 195, 193, 186, 187, 188, 189, 190,
	191, 192, 0, 28, 29, 30, 31, 32, 33, 34,
	35, 96, 0, 97, 99, 0, 257, 430, 100, 114,
	95, 0, 60, 128, 36, 142, 267, 143, 138, 0,
	0, 139, 140, 141, 132, 0, 119, 120, 0, 0,
	0, 182, 183, 185, 184, 196, 197, 198, 199, 28,
	29, 30, 31, 32, 33, 34, 35, 106, 0, 107,
	108, 109, 0, 0, 0, 0, 0, 101, 0, 0,
	0, 130, 194, 195, 193, 186, 187, 188, 189, 190,
	191, 192, 0, 133, 0, 0, 115, 0, 0, 319,
	118, 116, 117, 129, 365, 94, 123, 364, 0, 0,
	170, 98, 0, 0, 134, 28, 29, 30, 31, 32,
	33, 34, 35, 96, 0, 97, 99, 0, 0, 0,
	100, 114, 95, 0, 0, 128, 36, 142, 0, 143,
	138, 0, 0, 139, 140, 141, 132, 0, 119, 120,
	0, 0, 0, 182, 183, 185, 184, 196, 197, 198,
	199, 0, 0, 0, 0, 0, 0, 0, 0, 106,
	0, 107, 108, 109, 0, 0, 0, 0, 0, 101,
	0, 0, 0, 130, 194, 195, 193, 186, 187, 188,
	189, 190, 191, 192, 0, 133, 0, 374, 115, 0,
	0, 0, 118, 116, 117, 129, 0, 94, 123, 417,
	0, 0, 0, 98, 0, 60, 134, 0, 392, 28,
	29, 30, 31, 32, 33, 34, 35, 96, 0, 97,
	99, 0, 0, 0, 100, 114, 95, 0, 0, 128,
	36, 142, 0, 143, 138, 0, 0, 139, 140, 141,
	132, 0, 119, 120, 212, 213, 202, 203, 204, 205,
	206, 0, 208, 207, 209, 210, 211, 0, 0, 0,
	0, 0, 0, 106, 0, 107, 108, 109, 0, 0,
	0, 0, 0, 101, 0, 0, 0, 130, 0, 0,
	0, 0, 0, 392, 0, 0, 0, 201, 0, 133,
	0, 0, 115, 0, 0, 0, 118, 116, 117, 129,
	0, 94, 123, 0, 0, 0, 0, 98, 0, 0,
	403, 28, 29, 30, 31, 32, 33, 34, 35, 0,
	0, 0, 0, 182, 183, 185, 184, 0, 0, 198,
	199, 128, 36, 142, 0, 143, 138, 0, 0, 139,
	140, 141, 132, 0, 119, 120, 0, 28, 29, 30,
	31, 32, 33, 34, 35, 195, 193, 186, 187, 188,
	189, 190, 191, 192, 0, 0, 0, 128, 36, 142,
	0, 143, 138, 0, 0, 139, 140, 141, 132, 130,
	119, 120, 0, 0, 0, 0, 182, 183, 185, 184,
	0, 133, 198, 199, 115, 0, 0, 0, 118, 116,
	117, 129, 0, 0, 123, 0, 0, 0, 0, 0,
	0, 0, 134, 410, 0, 130, 0, 194, 195, 193,
	186, 187, 188, 189, 190, 191, 192, 133, 0, 0,
	115, 0, 0, 0, 118, 116, 117, 129, 0, 0,
	123, 0, 0, 0, 0, 0, 321, 0, 248, 28,
	29, 30, 31, 32, 33, 34, 35, 0, 0, 0,
	182, 183, 185, 184, 0, 0, 198, 199, 0, 128,
	36, 142, 0, 143, 138, 0, 0, 139, 140, 141,
	132, 0, 119, 120, 0, 28, 29, 30, 31, 32,
	33, 34, 35, 193, 186, 187, 188, 189, 190, 191,
	192, 0, 0, 0, 0, 128, 36, 142, 0, 143,
	138, 0, 0, 139, 140, 141, 132, 130, 119, 120,
	0, 0, 185, 184, 0, 0, 198, 199, 0, 133,
	0, 0, 115, 0, 0, 0, 118, 116, 117, 129,
	0, 0, 123, 0, 0, 0, 0, 0, 321, 0,
	134, 0, 0, 130, 186, 187, 188, 189, 190, 191,
	192, 0, 0, 0, 0, 133, 0, 0, 115, 0,
	0, 0, 118, 116, 117, 129, 0, 0, 123, 313,
	0, 0, 0, 0, 0, 0, 134, 28, 29, 30,
	31, 32, 33, 34, 35, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 128, 36, 142,
	0, 143, 138, 0, 0, 139, 140, 141, 132, 0,
	119, 120, 0, 28, 29, 30, 31, 32, 33, 34,
	35, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 128, 36, 142, 0, 143, 138, 0,
	0, 139, 140, 141, 132, 130, 119, 120, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 133, 0, 0,
	115, 0, 0, 0, 118, 116, 117, 129, 0, 178,
	123, 0, 0, 0, 0, 0, 0, 0, 134, 0,
	0, 130, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 133, 0, 0, 115, 0, 0, 0,
	118, 116, 117, 129, 0, 0, 123, 0, 0, 0,
	0, 0, 0, 0, 134, 28, 29, 30, 31, 32,
	33, 34, 35, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 128, 36, 142, 0, 143,
	138, 0, 0, 139, 140, 141, 132, 0, 119, 120,
	0, 28, 29, 30, 31, 32, 33, 34, 35, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 128, 36, 142, 0, 143, 233, 0, 0, 139,
	232, 141, 132, 130, 119, 120, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 133, 0, 0, 115, 0,
	0, 0, 118, 116, 117, 129, 0, 0, 123, 0,
	0, 0, 0, 0, 0, 0, 248, 0, 0, 130,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 133, 0, 0, 115, 0, 0, 0, 118, 116,
	117, 129, 0, 0, 123, 0, 0, 0, 0, 0,
	0, 0, 134, 28, 29, 30, 31, 32, 33, 34,
	35, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 128, 36, 142, 0, 143, 138, 0,
	0, 139, 140, 141, 132, 0, 119, 120, 0, 28,
	29, 30, 31, 32, 33, 34, 35, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 128,
	36, 142, 0, 143, 138, 0, 0, 139, 140, 141,
	132, 130, 119, 120, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 133, 0, 0, 115, 0, 0, 0,
	118, 116, 117, 129, 0, 0, 221, 0, 0, 0,
	0, 0, 0, 0, 134, 0, 0, 130, 0, 0,
	182, 183, 185, 184, 196, 197, 198, 199, 0, 0,
	0, 0, 0, 0, 0, 0, 118, 116, 117, 129,
	0, 0, 123, 0, 0, 0, 0, 0, 0, 0,
	134, 194, 195, 193, 186, 187, 188, 189, 190, 191,
	192, 182, 183, 185, 184, 196, 197, 198, 199, 0,
	0, 0, 0, 0, 0, 0, 411, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 194, 195, 193, 186, 187, 188, 189, 190,
	191, 192, 182, 183, 185, 184, 196, 197, 198, 199,
	0, 0, 0, 0, 0, 422, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 182, 183, 185, 184, 196,
	197, 198, 199, 194, 195, 193, 186, 187, 188, 189,
	190, 191, 192, 0, 0, 0, 0, 0, 0, 0,
	0, 335, 0, 0, 0, 381, 194, 195, 193, 186,
	187, 188, 189, 190, 191, 192, 128, 36, 142, 0,
	143, 138, 0, 0, 139, 140, 141, 132, 381, 0,
	0, 0, 0, 0, 182, 183, 185, 184, 196, 197,
	198, 199, 28, 29, 30, 31, 32, 33, 34, 35,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 36, 130, 194, 195, 193, 186, 187,
	188, 189, 190, 191, 192, 0, 133, 0, 0, 375,
	0, 0, 359, 335, 0, 0, 129, 0, 0, 373,
	0, 0, 0, 0, 0, 0, 0, 134, 182, 183,
	185, 184, 196, 197, 198, 199, 0, 0, 27, 0,
	0, 21, 0, 0, 0, 0, 0, 0, 182, 183,
	185, 184, 196, 197, 198, 199, 0, 0, 0, 194,
	195, 193, 186, 187, 188, 189, 190, 191, 192, 182,
	183, 185, 184, 196, 197, 198, 199, 0, 44, 194,
	195, 193, 186, 441, 188, 189, 190, 191, 192, 182,
	183, 185, 184, 196, 197, 198, 199, 442, 0, 0,
	194, 195, 193, 186, 187, 188, 189, 190, 191, 192,
	182, 183, 185, 184, 196, 197, 198, 199, 433, 0,
	194, 195, 193, 186, 187, 188, 189, 190, 191, 192,
	182, 183, 185, 184, 196, 197, 198, 199, 418, 0,
	0, 194, 195, 193, 186, 187, 188, 189, 190, 191,
	192, 182, 183, 185, 184, 196, 197, 198, 199, 335,
	0, 194, 195, 193, 186, 187, 188, 189, 190, 191,
	192, 182, 183, 185, 184, 196, 197, 198, 199, 330,
	0, 0, 194, 195, 193, 186, 187, 188, 189, 190,
	191, 192, 0, 0, 0, 0, 0, 0, 0, 431,
	0, 0, 194, 195, 193, 186, 187, 188, 189, 190,
	191, 192, 0, 0, 0, 0, 0, 0, 0, 429,
	182, 183, 185, 184, 196, 197, 198, 199, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 182, 183,
	185, 184, 196, 197, 198, 199, 0, 0, 0, 0,
	0, 194, 195, 193, 186, 187, 188, 189, 190, 191,
	192, 0, 0, 0, 0, 0, 0, 0, 400, 194,
	195, 193, 186, 187, 188, 189, 190, 191, 192, 0,
	0, 0, 0, 0, 0, 0, 378, 182, 183, 185,
	184, 196, 197, 198, 199, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 182, 183, 185, 184, 196,
	197, 198, 199, 0, 0, 0, 0, 0, 194, 195,
	193, 186, 187, 188, 189, 190, 191, 192, 0, 0,
	0, 0, 0, 0, 0, 368, 194, 195, 193, 186,
	187, 188, 189, 190, 191, 192, 0, 0, 0, 0,
	0, 0, 0, 361, 182, 183, 185, 184, 196, 197,
	198, 199, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 182, 183, 185, 184, 196, 197, 198, 199,
	0, 0, 0, 0, 0, 194, 195, 193, 186, 187,
	188, 189, 190, 191, 192, 0, 0, 0, 0, 0,
	0, 0, 356, 194, 195, 193, 186, 187, 188, 189,
	190, 191, 192, 0, 0, 0, 0, 0, 0, 0,
	325, 182, 183, 185, 184, 196, 197, 198, 199, 0,
	0, 0, 0, 0, 0, 0, 0, 182, 183, 185,
	184, 196, 197, 198, 199, 0, 0, 0, 0, 0,
	0, 0, 194, 195, 193, 186, 187, 188, 189, 190,
	191, 192, 0, 0, 0, 0, 0, 428, 194, 195,
	193, 186, 187, 188, 189, 190, 191, 192, 0, 0,
	0, 0, 0, 350, 182, 183, 185, 184, 196, 197,
	198, 199, 0, 0, 0, 0, 0, 0, 0, 0,
	182, 183, 185, 184, 196, 197, 198, 199, 0, 0,
	0, 0, 0, 0, 0, 194, 195, 193, 186, 187,
	188, 189, 190, 191, 192, 0, 0, 0, 0, 0,
	277, 194, 195, 193, 186, 187, 188, 189, 190, 191,
	192, 0, 0, 0, 0, 0, 254, 182, 183, 185,
	184, 196, 197, 198, 199, 0, 0, 0, 0, 0,
	0, 0, 0, 182, 183, 185, 184, 196, 197, 198,
	199, 0, 0, 0, 0, 0, 0, 0, 194, 195,
	193, 186, 187, 188, 189, 190, 191, 192, 0, 0,
	0, 0, 0, 181, 194, 195, 193, 186, 452, 188,
	189, 190, 191, 192, 182, 183, 185, 184, 196, 197,
	198, 199, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 194, 195, 193, 186, 187,
	188, 189, 190, 191, 192, 28, 29, 30, 31, 32,
	33, 34, 35, 0, 0, 0, 0, 0, 0, 12,
	0, 23, 0, 11, 10, 0, 36, 0, 18, 28,
	29, 30, 31, 32, 33, 34, 35, 17, 0, 0,
	0, 0, 0, 12, 0, 23, 0, 11, 10, 0,
	36, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 17, 0, 0, 0, 0, 0, 0, 0, 0,
	24, 27, 22, 0, 21, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 24, 27, 22, 0, 21,
}
var yyPact = [...]int{

	2411, -1000, -1000, -1000, 245, -1000, 2435, 293, -1000, -1000,
	29, 249, 1738, -1000, -1000, -1000, -1000, -1000, -40, -38,
	-47, 26, 249, 249, -1000, 249, 24, 249, -1000, -1000,
	-1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	293, 249, -48, -1000, -50, 101, -1000, 18, 208, -1000,
	64, 91, -1000, 249, -1000, -1000, 135, 16, 63, 14,
	88, 12, -1000, -1000, 11, -1000, -44, -1000, -1000, 701,
	249, -60, 208, -1000, 249, -1000, -1000, 1219, 281, -36,
	-6, 259, 225, -1000, -1000, -74, 1219, 90, -74, 271,
	-1000, 208, 599, -1000, -1000, 9, 244, 249, 249, 1183,
	53, 52, 2267, 369, 51, -21, 1459, 8, 701, 5,
	-1000, -1000, -59, 42, 249, 1357, 1219, 1219, 1219, 249,
	249, -1000, -1000, 1219, -1000, -1000, -1000, -1000, 4, 249,
	1, -1000, -1000, 1219, 1321, -1000, -1000, -80, -1000, -1000,
	-1000, -1000, -1000, -1000, 50, -1000, -1000, -1000, 0, 2220,
	807, -3, -1000, -9, -30, 249, -1000, 48, -31, 258,
	232, 249, -1000, 2324, 1219, 249, -1000, -10, 169, -62,
	-1000, -1000, 228, 47, 44, 41, 40, 2204, -1000, -1000,
	-1000, -1000, 1219, 1219, 1219, 1219, 1219, 1219, 1219, 1219,
	1219, 1219, 1219, 1219, 1219, 1219, 1219, 1219, 1219, 1219,
	1219, 1219, 1219, 1219, 1219, 1219, 1219, 1219, 1219, 1219,
	1219, 1219, -1000, -1000, -1000, -1000, -52, -1000, -1000, -1000,
	1748, 1219, 1081, 153, -1000, 1219, 86, 1219, 249, 1045,
	-36, 1219, -1000, -1000, 73, -1000, -1000, -1000, -1000, 140,
	-1000, 2092, -32, 1219, -78, 1219, 1850, -83, 1321, -1000,
	1830, -1000, -1000, 147, -1000, -1000, 645, -1000, -1000, 135,
	-37, 37, -12, -72, -1000, 2324, -74, -54, -1000, -1000,
	-13, -1000, -14, -1000, -1000, -1000, -1000, -1000, 1070, 1070,
	207, 207, 207, 207, 73, 73, -1000, -1000, -1000, 498,
	873, 1010, 936, 936, 131, 131, 2157, 2324, 2324, 2324,
	2324, 2324, 2324, 2324, 2324, 2324, 2324, 2324, -1000, 1219,
	189, 2074, 36, 701, 1684, -20, 2025, 1219, -17, -1000,
	591, 1219, -1000, 58, 2007, -80, 1692, -18, 1219, 1958,
	1219, -1000, -86, -1000, 1602, 1219, -48, -22, -1000, -1000,
	135, -1000, 35, -23, 249, -24, 1219, 249, -1000, 32,
	-1000, -64, -1000, 234, 1940, 701, 805, 1219, -1000, 701,
	1219, 701, 2324, -80, -1000, 907, 1520, 1219, -1000, -1000,
	215, -1000, -1000, 1219, -59, 237, -1000, 693, -1000, 1809,
	-88, 1219, -1000, -1000, -48, -1000, -1000, -1000, -1000, -1000,
	1561, -1000, -73, -1000, -1000, -1000, 1219, -69, -1000, -1000,
	-53, -1000, 188, 943, 2141, -1000, 1891, -1000, -1000, 511,
	-1000, -1000, 2324, 1871, -1000, -1000, -1000, -1000, 1219, -1000,
	1789, -1000, 249, -70, 701, -1000, 701, 439, 1219, 30,
	-1000, -1000, 1768, 1219, -74, 701, 701, -65, -1000, -27,
	-1000, 1495, 1219, -1000, 1625, -28, 701, -1000, 701, 2283,
	-1000, -1000, 1495,
}
var yyPgo = [...]int{

	0, 29, 393, 5, 14, 392, 391, 251, 231, 22,
	0, 21, 389, 17, 6, 9, 386, 7, 380, 55,
	306, 375, 373, 313, 371, 3, 370, 367, 362, 357,
	19, 355, 353, 352, 346, 343, 307, 341, 28, 2,
	258, 332, 40, 24, 8, 13, 460, 340, 11, 339,
	338, 303, 334, 333, 12, 325, 324, 321, 315, 302,
	1, 311,
}
var yyR1 = [...]int{

	0, 55, 32, 32, 31, 31, 23, 23, 28, 28,
	28, 28, 28, 28, 28, 28, 28, 28, 28, 51,
	22, 22, 57, 22, 42, 42, 42, 9, 9, 9,
	9, 18, 18, 24, 24, 24, 25, 25, 25, 25,
	25, 25, 25, 25, 56, 56, 20, 20, 20, 45,
	45, 45, 45, 21, 21, 21, 21, 21, 21, 19,
	19, 50, 41, 41, 40, 40, 33, 34, 8, 8,
	6, 6, 7, 7, 4, 4, 30, 39, 39, 38,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 35, 35, 35, 48,
	48, 47, 47, 58, 58, 36, 37, 3, 3, 2,
	2, 5, 5, 60, 60, 59, 44, 44, 52, 52,
	61, 52, 16, 16, 17, 17, 14, 14, 15, 15,
	54, 54, 54, 54, 10, 10, 10, 10, 10, 10,
	10, 10, 10, 10, 10, 10, 10, 10, 10, 10,
	10, 10, 10, 10, 10, 10, 10, 10, 10, 10,
	10, 10, 10, 10, 10, 12, 12, 12, 12, 12,
	12, 12, 12, 12, 12, 49, 49, 49, 49, 49,
	13, 13, 13, 13, 13, 13, 13, 13, 13, 13,
	13, 13, 13, 13, 13, 53, 29, 26, 27, 11,
	11, 46, 43, 43,
}
var yyR2 = [...]int{

	0, 1, 1, 1, 2, 1, 1, 2, 1, 1,
	3, 2, 5, 2, 1, 1, 1, 1, 1, 2,
	2, 3, 0, 5, 1, 1, 1, 1, 1, 2,
	1, 1, 2, 1, 2, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 6, 7, 2, 2, 5, 2,
	3, 4, 5, 4, 5, 4, 5, 6, 5, 1,
	3, 2, 1, 2, 1, 2, 4, 5, 1, 2,
	1, 2, 5, 6, 2, 4, 0, 1, 2, 1,
	1, 5, 3, 3, 3, 3, 3, 2, 2, 2,
	2, 4, 2, 2, 3, 5, 5, 7, 9, 4,
	5, 7, 5, 1, 5, 8, 1, 1, 1, 1,
	2, 5, 4, 1, 1, 3, 7, 3, 4, 1,
	3, 7, 11, 0, 1, 0, 0, 3, 2, 3,
	0, 5, 0, 1, 3, 5, 0, 1, 1, 3,
	3, 5, 4, 4, 1, 4, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 2, 2, 2, 2, 2,
	2, 1, 1, 3, 4, 4, 4, 4, 6, 4,
	1, 1, 1, 1, 1, 2, 2, 4, 5, 4,
	5, 2, 4, 1, 1, 7, 9, 3, 5, 1,
	3, 1, 2, 3,
}
var yyChk = [...]int{

	-1000, -55, -32, -31, -23, -41, -28, -33, -22, -20,
	23, 22, 18, -56, -36, -37, -5, 36, 27, -51,
	-21, 73, 71, 20, 69, -25, -46, 70, 4, 5,
	6, 7, 8, 9, 10, 11, 25, -41, -23, -40,
	-34, 12, -46, -4, 100, -46, -20, -51, 100, 96,
	-43, -57, 97, 99, -4, 96, 97, -46, -3, -59,
	-46, -59, -46, 97, -46, -40, -46, -4, 101, -30,
	80, -8, -6, -7, 90, -46, 96, 80, -30, -46,
	-45, 34, 92, 97, 96, 97, 80, 94, 97, -30,
	97, 100, -39, -1, 96, 21, 12, 14, 102, 15,
	19, 68, -10, -11, -52, -30, 58, 60, 61, 62,
	-36, -12, -46, -25, 20, 87, 92, 93, 91, 37,
	38, -49, -13, 97, -53, -29, -26, -27, 24, 94,
	72, -9, 35, 84, 105, -24, -18, -42, 29, 32,
	33, 34, 26, 28, -46, 101, -8, -7, -30, -10,
	-11, -25, 98, -19, -50, -25, -43, 98, 25, 34,
	-30, -60, 104, -10, 80, -60, 98, -19, -30, -8,
	101, -1, 97, -46, 27, -46, -46, -10, 96, 96,
	96, 96, 50, 51, 53, 52, 84, 85, 86, 87,
	88, 89, 90, 83, 81, 82, 54, 55, 56, 57,
	44, 80, 39, 40, 41, 42, 43, 46, 45, 47,
	48, 49, 37, 38, 96, -4, -35, 63, 64, 65,
	-10, 97, 97, -38, -1, 97, -54, 97, 74, 105,
	-46, 97, 33, 29, -10, -10, -10, -10, -11, -46,
	-11, -10, -25, 97, -46, 97, -10, -14, 105, -15,
	-10, -54, 96, 97, 96, 98, 99, -46, 96, 99,
	25, 98, -19, -2, -3, -10, -44, -46, 98, 98,
	-19, 101, -42, 96, 96, 96, 96, 96, -10, -10,
	-10, -10, -10, -10, -10, -10, -10, -10, -10, -10,
	-10, -10, -10, -10, -10, -10, -10, -10, -10, -10,
	-10, -10, -10, -10, -10, -10, -10, -10, 100, 97,
	-4, -10, -14, 98, -10, 62, -10, 80, -14, -46,
	-10, 103, -43, -61, -10, 98, 98, -14, 105, -10,
	99, 106, -16, -17, -10, 99, 98, -19, -19, -45,
	99, 96, 98, -60, 104, -60, 80, 104, 98, 98,
	96, -48, -47, -30, -10, 59, 98, 96, -38, 98,
	97, 98, -10, 98, 106, 103, -10, 80, 98, -54,
	-11, -9, -13, 97, -46, 87, 98, -10, 98, -10,
	106, 103, -15, -4, 98, -45, 96, 98, -3, 98,
	-10, -44, -46, 96, 101, -48, 66, -58, 67, 27,
	98, -38, -38, 105, -10, -38, -10, -38, -54, -10,
	106, 106, -10, -10, -54, 33, 29, 106, 99, 106,
	-10, -4, 104, -14, 103, 100, 59, -10, 96, 98,
	106, 98, -10, 99, -44, 103, -39, -48, -38, -14,
	96, 85, 99, -17, -10, -60, -39, 101, 98, -10,
	98, -38, 85,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 62, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 18, 0, 22,
	0, 0, 0, 125, 125, 0, 0, 0, 36, 37,
	38, 39, 40, 41, 42, 43, 211, 4, 7, 63,
	64, 0, 0, 11, 76, 0, 13, 0, 0, 20,
	0, 0, 76, 0, 46, 47, 0, 0, 0, 0,
	0, 0, 19, 76, 0, 65, 0, 10, 74, 76,
	0, 0, 68, 70, 0, 76, 21, 0, 0, 212,
	0, 0, 0, 76, 115, 123, 0, 0, 123, 0,
	76, 0, 76, 77, 80, 0, 0, 0, 0, 0,
	0, 0, 0, 194, 0, 0, 0, 0, 76, 0,
	103, 144, 209, 0, 0, 0, 0, 0, 0, 0,
	0, 181, 182, 0, 190, 191, 192, 193, 0, 0,
	0, 203, 204, 0, 136, 27, 28, 30, 33, 35,
	31, 24, 25, 26, 0, 66, 69, 71, 0, 0,
	194, 0, 55, 0, 59, 0, 213, 0, 49, 0,
	0, 0, 124, 117, 0, 126, 53, 0, 0, 0,
	75, 78, 0, 0, 0, 0, 0, 0, 87, 88,
	89, 90, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 195, 196, 92, 93, 0, 106, 107, 108,
	0, 0, 136, 0, 79, 0, 201, 136, 0, 0,
	-2, 0, 31, 33, 175, 176, 177, 178, 179, 209,
	180, 0, 0, 136, 0, 0, 0, 0, 132, 137,
	138, 29, 12, 0, 23, 58, 0, 61, 48, 0,
	50, 0, 0, 123, 119, 118, 123, 0, 56, 54,
	0, 67, 0, 82, 83, 84, 85, 86, 157, 158,
	159, 160, 161, 162, 163, 164, 165, 166, 167, 168,
	169, 170, 171, 172, 173, 174, 0, 146, 147, 148,
	149, 150, 151, 152, 153, 154, 155, 156, 76, 0,
	94, 0, 0, 76, 138, 0, 0, 0, 0, 210,
	0, 0, 129, 0, 0, 183, 0, 0, 0, 0,
	0, 207, 0, 133, 138, 0, 0, 0, 60, 51,
	0, 44, 0, 0, 124, 0, 0, 126, 57, 0,
	91, 0, -2, 0, 0, 76, -2, 0, 99, 76,
	0, 76, 145, 199, 140, 0, 0, 0, 189, 184,
	185, 186, 187, 0, 209, 0, 197, 0, 202, 0,
	0, 0, 139, 72, 0, 52, 45, 116, 120, 121,
	0, 127, 0, 81, 104, 110, 136, 0, 113, 114,
	0, 95, 96, 136, 0, 100, 0, 102, 200, 0,
	142, 143, 131, 0, 201, 32, 34, 198, 0, 208,
	134, 73, 126, 0, 76, 76, 76, 0, 136, 0,
	141, 188, 0, 0, 123, 76, -2, 0, 97, 0,
	101, 205, 0, 135, 0, 0, -2, 105, 76, 0,
	122, 98, 206,
}
var yyTok1 = [...]int{

	1, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	104, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 92, 3, 91, 3, 90, 83, 3,
	97, 98, 88, 86, 99, 87, 3, 89, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 103, 96,
	84, 80, 85, 94, 102, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 105, 3, 106, 82, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 100, 81, 101, 93,
}
var yyTok2 = [...]int{

	2, 3, 4, 5, 6, 7, 8, 9, 10, 11,
	12, 13, 14, 15, 16, 17, 18, 19, 20, 21,
	22, 23, 24, 25, 26, 27, 28, 29, 30, 31,
	32, 33, 34, 35, 36, 37, 38, 39, 40, 41,
	42, 43, 44, 45, 46, 47, 48, 49, 50, 51,
	52, 53, 54, 55, 56, 57, 58, 59, 60, 61,
	62, 63, 64, 65, 66, 67, 68, 69, 70, 71,
	72, 73, 74, 75, 76, 77, 78, 79, 95,
}
var yyTok3 = [...]int{
	0,
}

var yyErrorMessages = [...]struct {
	state int
	token int
	msg   string
}{}

//:1

/*	parser for yacc output	*/

var (
	yyDebug        = 0
	yyErrorVerbose = false
)

type yyLexer interface {
	Lex(lval *yySymType) int
	Error(s string)
}

type yyParser interface {
	Parse(yyLexer) int
	Lookahead() int
}

type yyParserImpl struct {
	lval  yySymType
	stack [yyInitialStackSize]yySymType
	char  int
}

func (p *yyParserImpl) Lookahead() int {
	return p.char
}

func yyNewParser() yyParser {
	return &yyParserImpl{}
}

const yyFlag = -1000

func yyTokname(c int) string {
	if c >= 1 && c-1 < len(yyToknames) {
		if yyToknames[c-1] != "" {
			return yyToknames[c-1]
		}
	}
	return __yyfmt__.Sprintf("tok-%v", c)
}

func yyStatname(s int) string {
	if s >= 0 && s < len(yyStatenames) {
		if yyStatenames[s] != "" {
			return yyStatenames[s]
		}
	}
	return __yyfmt__.Sprintf("state-%v", s)
}

func yyErrorMessage(state, lookAhead int) string {
	const TOKSTART = 4

	if !yyErrorVerbose {
		return "syntax error"
	}

	for _, e := range yyErrorMessages {
		if e.state == state && e.token == lookAhead {
			return "syntax error: " + e.msg
		}
	}

	res := "syntax error: unexpected " + yyTokname(lookAhead)

	// To match Bison, suggest at most four expected tokens.
	expected := make([]int, 0, 4)

	// Look for shiftable tokens.
	base := yyPact[state]
	for tok := TOKSTART; tok-1 < len(yyToknames); tok++ {
		if n := base + tok; n >= 0 && n < yyLast && yyChk[yyAct[n]] == tok {
			if len(expected) == cap(expected) {
				return res
			}
			expected = append(expected, tok)
		}
	}

	if yyDef[state] == -2 {
		i := 0
		for yyExca[i] != -1 || yyExca[i+1] != state {
			i += 2
		}

		// Look for tokens that we accept or reduce.
		for i += 2; yyExca[i] >= 0; i += 2 {
			tok := yyExca[i]
			if tok < TOKSTART || yyExca[i+1] == 0 {
				continue
			}
			if len(expected) == cap(expected) {
				return res
			}
			expected = append(expected, tok)
		}

		// If the default action is to accept or reduce, give up.
		if yyExca[i+1] != 0 {
			return res
		}
	}

	for i, tok := range expected {
		if i == 0 {
			res += ", expecting "
		} else {
			res += " or "
		}
		res += yyTokname(tok)
	}
	return res
}

func yylex1(lex yyLexer, lval *yySymType) (char, token int) {
	token = 0
	char = lex.Lex(lval)
	if char <= 0 {
		token = yyTok1[0]
		goto out
	}
	if char < len(yyTok1) {
		token = yyTok1[char]
		goto out
	}
	if char >= yyPrivate {
		if char < yyPrivate+len(yyTok2) {
			token = yyTok2[char-yyPrivate]
			goto out
		}
	}
	for i := 0; i < len(yyTok3); i += 2 {
		token = yyTok3[i+0]
		if token == char {
			token = yyTok3[i+1]
			goto out
		}
	}

out:
	if token == 0 {
		token = yyTok2[1] /* unknown char */
	}
	if yyDebug >= 3 {
		__yyfmt__.Printf("lex %s(%d)\n", yyTokname(token), uint(char))
	}
	return char, token
}

func yyParse(yylex yyLexer) int {
	return yyNewParser().Parse(yylex)
}

func (yyrcvr *yyParserImpl) Parse(yylex yyLexer) int {
	var yyn int
	var yyVAL yySymType
	var yyDollar []yySymType
	_ = yyDollar // silence set and not used
	yyS := yyrcvr.stack[:]

	Nerrs := 0   /* number of errors */
	Errflag := 0 /* error recovery flag */
	yystate := 0
	yyrcvr.char = -1
	yytoken := -1 // yyrcvr.char translated into internal numbering
	defer func() {
		// Make sure we report no lookahead when not parsing.
		yystate = -1
		yyrcvr.char = -1
		yytoken = -1
	}()
	yyp := -1
	goto yystack

ret0:
	return 0

ret1:
	return 1

yystack:
	/* put a state and value onto the stack */
	if yyDebug >= 4 {
		__yyfmt__.Printf("char %v in %v\n", yyTokname(yytoken), yyStatname(yystate))
	}

	yyp++
	if yyp >= len(yyS) {
		nyys := make([]yySymType, len(yyS)*2)
		copy(nyys, yyS)
		yyS = nyys
	}
	yyS[yyp] = yyVAL
	yyS[yyp].yys = yystate

yynewstate:
	yyn = yyPact[yystate]
	if yyn <= yyFlag {
		goto yydefault /* simple state */
	}
	if yyrcvr.char < 0 {
		yyrcvr.char, yytoken = yylex1(yylex, &yyrcvr.lval)
	}
	yyn += yytoken
	if yyn < 0 || yyn >= yyLast {
		goto yydefault
	}
	yyn = yyAct[yyn]
	if yyChk[yyn] == yytoken { /* valid shift */
		yyrcvr.char = -1
		yytoken = -1
		yyVAL = yyrcvr.lval
		yystate = yyn
		if Errflag > 0 {
			Errflag--
		}
		goto yystack
	}

yydefault:
	/* default state action */
	yyn = yyDef[yystate]
	if yyn == -2 {
		if yyrcvr.char < 0 {
			yyrcvr.char, yytoken = yylex1(yylex, &yyrcvr.lval)
		}

		/* look through exception table */
		xi := 0
		for {
			if yyExca[xi+0] == -1 && yyExca[xi+1] == yystate {
				break
			}
			xi += 2
		}
		for xi += 2; ; xi += 2 {
			yyn = yyExca[xi+0]
			if yyn < 0 || yyn == yytoken {
				break
			}
		}
		yyn = yyExca[xi+1]
		if yyn < 0 {
			goto ret0
		}
	}
	if yyn == 0 {
		/* error ... attempt to resume parsing */
		switch Errflag {
		case 0: /* brand new error */
			yylex.Error(yyErrorMessage(yystate, yytoken))
			Nerrs++
			if yyDebug >= 1 {
				__yyfmt__.Printf("%s", yyStatname(yystate))
				__yyfmt__.Printf(" saw %s\n", yyTokname(yytoken))
			}
			fallthrough

		case 1, 2: /* incompletely recovered error ... try again */
			Errflag = 3

			/* find a state where "error" is a legal shift action */
			for yyp >= 0 {
				yyn = yyPact[yyS[yyp].yys] + yyErrCode
				if yyn >= 0 && yyn < yyLast {
					yystate = yyAct[yyn] /* simulate a shift of "error" */
					if yyChk[yystate] == yyErrCode {
						goto yystack
					}
				}

				/* the current p has no shift on "error", pop stack */
				if yyDebug >= 2 {
					__yyfmt__.Printf("error recovery pops state %d\n", yyS[yyp].yys)
				}
				yyp--
			}
			/* there is no state on the stack with an error shift ... abort */
			goto ret1

		case 3: /* no shift yet; clobber input char */
			if yyDebug >= 2 {
				__yyfmt__.Printf("error recovery discards %s\n", yyTokname(yytoken))
			}
			if yytoken == yyEofCode {
				goto ret1
			}
			yyrcvr.char = -1
			yytoken = -1
			goto yynewstate /* try again in the same state */
		}
	}

	/* reduction by production yyn */
	if yyDebug >= 2 {
		__yyfmt__.Printf("reduce %v in:\n\t%v\n", yyn, yyStatname(yystate))
	}

	yynt := yyn
	yypt := yyp
	_ = yypt // guard against "declared and not used"

	yyp -= yyR2[yyn]
	// yyp is now the index of $0. Perform the default action. Iff the
	// reduced production is ε, $1 is possibly out of range.
	if yyp+1 >= len(yyS) {
		nyys := make([]yySymType, len(yyS)*2)
		copy(nyys, yyS)
		yyS = nyys
	}
	yyVAL = yyS[yyp+1]

	/* consult goto table to find next state */
	yyn = yyR1[yyn]
	yyg := yyPgo[yyn]
	yyj := yyg + yyS[yyp].yys + 1

	if yyj >= yyLast {
		yystate = yyAct[yyg]
	} else {
		yystate = yyAct[yyj]
		if yyChk[yystate] != -yyn {
			yystate = yyAct[yyg]
		}
	}
	// dummy call; replaced with literal code
	switch yynt {

	case 1:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:300
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.script = yyDollar[1].script
		}
	case 2:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:308
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = yyDollar[1].script
		}
	case 3:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:313
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = &Script{
				yy:      yyDollar[1],
				Globals: yyDollar[1].globallist,
				lexer:   yylex.(*yyLex),
			}
		}
	case 4:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:325
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = &Script{
				yy:      yyDollar[1],
				Globals: yyDollar[1].globallist,
				States:  yyDollar[2].states,
				lexer:   yylex.(*yyLex),
			}
		}
	case 5:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:335
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = &Script{
				yy:     yyDollar[1],
				States: yyDollar[1].states,
				lexer:  yylex.(*yyLex),
			}
		}
	case 6:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:347
		{
			setScope(&yyVAL, yylex, yyDollar)
			if gl, ok := yyDollar[1].node.(*GlobalList); ok {
				yyVAL.globallist = gl
				break
			}
			yyVAL.globallist = &GlobalList{
				yy: yyDollar[1],
			}
			if yyDollar[1].node != nil {
				yyVAL.globallist.Globals = []Node{yyDollar[1].node}
			}
		}
	case 7:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:361
		{
			setScope(&yyVAL, yylex, yyDollar)
			if gl, ok := yyDollar[1].node.(*GlobalList); ok {
				gl.Globals = append(gl.Globals, yyDollar[2].globallist.Globals...)
				yyVAL.globallist = gl
				break
			}
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: yyDollar[2].globallist.Globals,
			}
			if yyDollar[1].node != nil {
				yyVAL.globallist.Globals = append([]Node{yyDollar[1].node}, yyVAL.globallist.Globals...)
			}
		}
	case 8:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:380
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:385
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:393
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Name:  yyDollar[2].sval,
				Block: yyDollar[3].block,
			}
		}
	case 11:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:402
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:410
		{
			if _, ok := aliases[yyDollar[2].sval]; ok {
				yyDollar[2].Errorf("%s already aliased", yyDollar[2].sval)
			}
			aliases[yyDollar[2].sval] = yyDollar[4].sval
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &EmptyStatement{yy: yyDollar[1]}
		}
	case 13:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:419
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].function.Inlined = true
			yyVAL.node = yyDollar[2].function
		}
	case 14:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:425
		{
			yyVAL.node = nil
		}
	case 15:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:429
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].statement
		}
	case 16:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:434
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 17:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:439
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &AStatement{yy: yyDollar[1], Node: yyDollar[1].enum}
		}
	case 18:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:444
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 19:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:455
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = &Variable{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}
		}
	case 20:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:467
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].variable.Type,
				Name: yyDollar[1].variable.Name,
			}
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{v},
			}
			yyDollar[1].addIdentifier(yyDollar[1].variable.Type, yyDollar[1].variable.Name, v)
		}
	case 21:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:481
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].variable.Type,
				Name: yyDollar[1].variable.Name,
			}
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{v},
			}
			yyDollar[1].addIdentifier(yyDollar[1].variable.Type, yyDollar[1].variable.Name, v)

			for _, name := range yyDollar[2].strings {
				v = &VariableDecl{
					yy:   yyDollar[1],
					Type: yyDollar[1].variable.Type,
					Name: name,
				}
				yyVAL.globallist.Globals = append(yyVAL.globallist.Globals, v)
				yyDollar[1].addIdentifier(yyDollar[1].variable.Type, name, v)
			}
		}
	case 22:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:505
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].variable.Type,
				Name: yyDollar[1].variable.Name,
			}
			yyDollar[1].addIdentifier(yyDollar[1].variable.Type, yyDollar[1].variable.Name, yyVAL.variabledecl)
		}
	case 23:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:515
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := globalEval(yyDollar[4].expression)
			if v == nil {
				yyDollar[4].Errorf("not a global constant")
			}
			if !isConstant(v) {
				yyDollar[4].Errorf("%s not assigned constant value", yyDollar[1].variable.Name)
			}
			yyDollar[2].variabledecl.Value = v
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[2].variabledecl},
			}
		}
	case 24:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:534
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 25:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:538
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 26:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:542
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 27:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:549
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:554
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 29:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:559
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
			if isConstant(yyDollar[2].slice.Start) && isConstant(yyDollar[2].slice.Stop) {
				var s, e int32
				if t, ok := yyDollar[2].slice.Start.(*IntConstant); ok {
					s = t.Val
				} else {
					yyDollar[2].Errorf("10: indicies must be integers: %v", yyDollar[2].slice.Start)
				}
				if t, ok := yyDollar[2].slice.Stop.(*IntConstant); ok {
					e = t.Val
				} else {
					yyDollar[2].Errorf("11: indicies must be integers: %v", yyDollar[2].slice.Stop)
				}
				if s < 0 {
					s += int32(len(yyDollar[1].sval))
				}
				if e < 0 {
					e += int32(len(yyDollar[1].sval))
				}
				switch {
				case s < 0, s >= int32(len(yyDollar[1].sval)), e < 0, e >= int32(len(yyDollar[1].sval)):
					yyDollar[2].Errorf("index out of range")
				case s > e:
					yyDollar[2].Errorf("index out of order")
				default:
					yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval[s : e+1]}
				}
			} else {
				yyVAL.expression = &Call{
					yy:     yyDollar[1],
					Return: STRING,
					Name:   "llGetSubString",
					Parameters: []Expression{
						yyVAL.expression,
						yyDollar[2].slice.Start,
						yyDollar[2].slice.Stop,
					},
				}
			}
		}
	case 30:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:602
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 31:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:610
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 32:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:615
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 33:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:623
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 34:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:628
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 35:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:633
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 36:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:641
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 37:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:646
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 38:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:651
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:656
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:661
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:666
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:671
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:676
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = MAP
		}
	case 44:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:684
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 45:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:690
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 46:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:700
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 47:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:707
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 48:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:714
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = nil

			var p primNames
			for i := 0; i < len(yyDollar[3].strings); i += 2 {
				n := primName{
					Required: yyDollar[3].strings[i][0] == '!',
					Name:     yyDollar[3].strings[i][1:],
					Var:      yyDollar[3].strings[i+1],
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
	case 49:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:738
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 50:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:742
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 51:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:746
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 52:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:750
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 53:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:758
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 54:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:763
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 55:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:768
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 56:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:773
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 57:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:779
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 58:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:785
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 59:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:794
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 60:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:802
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 61:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:813
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 62:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:821
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 63:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:829
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 64:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:840
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 65:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:848
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 66:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:859
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.state = &State{
				yy:     yyDollar[1],
				Name:   "default",
				Events: yyDollar[3].events,
			}
			yyVAL.state.add()
		}
	case 67:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:872
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.state = &State{
				yy:     yyDollar[1],
				Name:   yyDollar[2].sval,
				Events: yyDollar[4].events,
			}
			yyVAL.state.add()
		}
	case 68:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:885
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 69:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:893
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 70:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:902
		{
			yyVAL.event = yyDollar[1].event
		}
	case 71:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:906
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 72:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:914
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.event = &Event{
				yy:   yyDollar[1],
				Name: yyDollar[1].sval,
				Body: yyDollar[5].block,
			}
		}
	case 73:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:923
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.event = &Event{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[4].function.Parameters,
				Body:       yyDollar[6].block,
			}
		}
	case 74:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:937
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 75:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:942
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			if yyDollar[3].statementlist == nil {
				panic(fmt.Sprintf("%s:%d: I am nil", yyVAL.file, yyVAL.line))
			}
			yyVAL.block = yyDollar[1].newBlock(yyDollar[3].statementlist.Statements)
		}
	case 76:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:953
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 77:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:963
		{
			setScope(&yyVAL, yylex, yyDollar)
			switch t := yyDollar[1].anything.(type) {
			case *StatementList:
				yyVAL.statementlist = t
			case Statement:
				yyVAL.statementlist = &StatementList{
					yy:         yyDollar[1],
					Statements: []Statement{t},
				}
			default:
				yyDollar[1].Errorf("expecting a statement")
			}
		}
	case 78:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:978
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statementlist = yyDollar[1].statementlist
			switch t := yyDollar[2].anything.(type) {
			case *StatementList:
				yyDollar[1].statementlist.Statements = append(yyDollar[1].statementlist.Statements, t.Statements...)
			case Statement:
				yyDollar[1].statementlist.Statements = append(yyDollar[1].statementlist.Statements, t)
			default:
				yyDollar[1].Errorf("expecting a statement")
			}
		}
	case 79:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:994
		{
			setScope(&yyVAL, yylex, yyDollar)
			if s, ok := yyDollar[1].anything.(Statement); ok {
				yyVAL.statement = s
				break
			}
			yyVAL.statement = &EmptyStatement{yy: yyDollar[1]}
			yyDollar[1].Errorf("must be a single statement")
		}
	case 80:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1006
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 81:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1011
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{
				yy: yyDollar[1],
				Node: &Call{
					yy:         yyDollar[1],
					Name:       "$error",
					Parameters: []Expression{&StringConstant{yy: yyDollar[1], Val: yyDollar[3].sval}},
				},
			}
		}
	case 82:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1023
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 83:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1031
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 84:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1039
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 85:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1047
		{
			setScope(&yyVAL, yylex, yyDollar)
			n := &Label{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
			yyVAL.anything = n
			yyDollar[1].addIdentifier(0, yyDollar[2].sval, n)
		}
	case 86:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1057
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 87:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1065
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 88:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1072
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 89:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1079
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 90:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1086
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 91:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1091
		{
			setScope(&yyVAL, yylex, yyDollar)
			decl := &VariableDecl{
				yy:    yyDollar[2],
				Name:  yyDollar[1].expression.(*LValue).Name,
				Value: yyDollar[3].expression,
			}
			yyVAL.anything = &AStatement{
				yy:   yyDollar[2],
				Node: decl,
			}
			yyDollar[1].addIdentifier(0, decl.Name, decl)
		}
	case 92:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1105
		{
			setScope(&yyVAL, yylex, yyDollar)
			if len(yyDollar[1].variabledecls) == 1 {
				yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].variabledecls[0]}
				break
			}
			sl := &StatementList{yy: yyDollar[1]}
			for _, v := range yyDollar[1].variabledecls {
				sl.Statements = append(sl.Statements, &AStatement{yy: yyDollar[1], Node: v})
			}
			yyVAL.anything = sl
		}
	case 93:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1118
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 94:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1123
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
				Body: yyDollar[3].block,
			}
		}
	case 95:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1132
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
				Body: yyDollar[3].block,
				Else: yyDollar[5].statement,
			}
		}
	case 96:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1142
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 97:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1151
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
				Else: yyDollar[7].statement,
			}
		}
	case 98:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:1161
		{
			setScope(&yyVAL, yylex, yyDollar)
			if isFalse(yyDollar[5].expression) {
				yyDollar[7].exprlist.Exprs = nil
				yyDollar[9].statement = &EmptyStatement{yy: yyDollar[9]}
			}
			yyVAL.anything = &For{
				yy:    yyDollar[1],
				Expr1: yyDollar[3].exprlist,
				Expr2: yyDollar[5].expression,
				Expr3: yyDollar[7].exprlist,
				Body:  yyDollar[9].statement,
			}
		}
	case 99:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1176
		{
			setScope(&yyVAL, yylex, yyDollar)
			// This is the Go synonym for while (TRUE)
			yyVAL.anything = &While{
				yy:   yyDollar[1],
				Expr: True,
				Body: yyDollar[4].statement,
			}
		}
	case 100:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1186
		{
			setScope(&yyVAL, yylex, yyDollar)
			// This is the Go synonym for while (expression)
			if isFalse(yyDollar[3].expression) {
				yyDollar[5].statement = &EmptyStatement{yy: yyDollar[3]}
			}
			yyVAL.anything = &While{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 101:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1199
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Do{
				yy:   yyDollar[1],
				Expr: yyDollar[5].expression,
				Body: yyDollar[2].statement,
			}
		}
	case 102:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1208
		{
			setScope(&yyVAL, yylex, yyDollar)
			if isFalse(yyDollar[3].expression) {
				yyDollar[5].statement = &EmptyStatement{yy: yyDollar[3]}
			}
			yyVAL.anything = &While{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 103:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1220
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 104:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1225
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 105:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1231
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 106:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1241
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 107:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1246
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 108:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1251
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 109:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1259
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 110:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1267
		{
			setScope(&yyVAL, yylex, yyDollar)
			cases := append([]*Case{yyDollar[1].switchcase}, yyDollar[2].switcher.Cases...)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: cases,
			}
		}
	case 111:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1279
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Exprs:      yyDollar[3].exprlist.Exprs,
				Statements: yyDollar[5].statementlist,
			}
		}
	case 112:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1288
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 115:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1304
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 116:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1312
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 117:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1321
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := constEval(yyDollar[3].expression)
			if v == nil {
				yyDollar[3].Errorf("consts must be constants: %T", yyDollar[3].expression)
				v = yyDollar[3].expression
			}
			yyVAL.statement = yyDollar[1].newConst(yyDollar[1].sval, v)
		}
	case 118:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1331
		{
			setScope(&yyVAL, yylex, yyDollar)
			if yyDollar[1].Lookup(yyDollar[1].sval) != nil {
				yyVAL.statement = &NoStatement{yy: yyDollar[1]}
				break
			}
			v := constEval(yyDollar[4].expression)
			if v == nil {
				yyDollar[4].Errorf("consts must be constants: %T", yyDollar[4].expression)
				v = yyDollar[4].expression
			}
			yyVAL.statement = yyDollar[1].newConst(yyDollar[1].sval, v)
		}
	case 119:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1348
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 120:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1356
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 121:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1365
		{
			setScope(&yyVAL, yylex, yyDollar)
			var s []*Const
			for i, n := range yyDollar[5].strings {
				s = append(s, yyDollar[5].newConst(n, &IntConstant{yy: yyDollar[5], Val: int32(i)}))
			}
			yyVAL.enum = &Enum{yy: yyDollar[1], Enums: s}
		}
	case 122:
		yyDollar = yyS[yypt-11 : yypt+1]
//line grammar.y:1374
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			var start int32
			if !isConstant(yyDollar[7].expression) || yyDollar[7].expression.GetType() != INTEGER {
				yyDollar[7].Errorf("enums must be constant integers")
			} else {
				start = yyDollar[7].expression.(*IntConstant).Val
			}
			var s []*Const
			s = append(s, yyDollar[5].newConst(yyDollar[5].sval, &IntConstant{yy: yyDollar[5], Val: int32(start)}))
			start++
			for i, n := range yyDollar[9].strings {
				s = append(s, yyDollar[9].newConst(n, &IntConstant{yy: yyDollar[3], Val: int32(start + int32(i))}))
			}
			yyVAL.enum = &Enum{yy: yyDollar[1], Enums: s}
		}
	case 123:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1395
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 124:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1402
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 125:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1409
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = true
		}
	case 126:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1421
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 127:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1429
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 128:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1437
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}

			debugf("New %s %v\n", yyDollar[2].sval, yyDollar[1].keyword)
			yyDollar[1].addIdentifier(yyDollar[1].keyword, yyDollar[2].sval, v)
			yyVAL.variabledecls = append(yyVAL.variabledecls, v)
		}
	case 129:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1450
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}

			yyDollar[1].addIdentifier(yyDollar[1].keyword, yyDollar[2].sval, v)
			yyVAL.variabledecls = append(yyVAL.variabledecls, v)
			for _, name := range yyDollar[3].strings {
				v := &VariableDecl{
					yy:   yyDollar[1],
					Type: yyDollar[1].keyword,
					Name: name,
				}

				yyDollar[1].addIdentifier(yyDollar[1].keyword, name, v)
				yyVAL.variabledecls = append(yyVAL.variabledecls, v)
			}
		}
	case 130:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1472
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}

			yyDollar[1].addIdentifier(yyDollar[1].keyword, yyDollar[2].sval, yyVAL.variabledecl)
		}
	case 131:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1483
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 132:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1493
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = &Map{yy: yyVAL}
		}
	case 133:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1500
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = yyDollar[1].exprmap
		}
	case 134:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1507
		{
			setScope(&yyVAL, yylex, yyDollar)
			me := &MapEntry{
				yy:    yyDollar[1],
				Key:   yyDollar[1].expression,
				Value: yyDollar[3].expression,
			}
			yyVAL.exprmap = &Map{yy: yyDollar[1], Map: []Expression{me}}
		}
	case 135:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1517
		{
			setScope(&yyVAL, yylex, yyDollar)
			me := &MapEntry{
				yy:    yyDollar[1],
				Key:   yyDollar[1].expression,
				Value: yyDollar[3].expression,
			}
			yyVAL.exprmap = yyDollar[5].exprmap
			yyDollar[5].exprmap.Map = append([]Expression{me}, yyDollar[5].exprmap.Map...)
		}
	case 136:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1531
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 137:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1538
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 138:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1546
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 139:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1551
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 140:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1560
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 141:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1568
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[4].expression,
			}
		}
	case 142:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1577
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  &IntConstant{yy: yyDollar[1], Val: -1},
			}
		}
	case 143:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1586
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: &IntConstant{yy: yyDollar[1], Val: 0},
				Stop:  yyDollar[3].expression,
			}
		}
	case 145:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1599
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkList(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyDollar[2].slice.Value = yyDollar[4].expression
			yyVAL.expression = yyDollar[2].slice
		}
	case 146:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1608
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    '=',
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 147:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1618
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(ADD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 148:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1628
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(SUB_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 149:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1638
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MUL_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 150:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1648
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(DIV_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 151:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1658
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MOD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 152:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1668
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:   yyDollar[2],
				Op:   KeyWord('='),
				Left: yyDollar[1].expression,
				Right: &Binop{
					yy:    yyDollar[3],
					Op:    KeyWord('&'),
					Left:  yyDollar[1].expression,
					Right: yyDollar[3].expression,
				},
			}
		}
	case 153:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1683
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:   yyDollar[2],
				Op:   KeyWord('='),
				Left: yyDollar[1].expression,
				Right: &Binop{
					Op:    KeyWord('|'),
					yy:    yyDollar[3],
					Left:  yyDollar[1].expression,
					Right: yyDollar[3].expression,
				},
			}
		}
	case 154:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1698
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:   yyDollar[2],
				Op:   KeyWord('='),
				Left: yyDollar[1].expression,
				Right: &Binop{
					yy:    yyDollar[3],
					Op:    KeyWord('^'),
					Left:  yyDollar[1].expression,
					Right: yyDollar[3].expression,
				},
			}
		}
	case 155:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1713
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:   yyDollar[2],
				Op:   KeyWord('='),
				Left: yyDollar[1].expression,
				Right: &Binop{
					yy:    yyDollar[3],
					Op:    SHIFT_LEFT,
					Left:  yyDollar[1].expression,
					Right: yyDollar[3].expression,
				},
			}
		}
	case 156:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1728
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:   yyDollar[2],
				Op:   KeyWord('='),
				Left: yyDollar[1].expression,
				Right: &Binop{
					yy:    yyDollar[3],
					Op:    SHIFT_RIGHT,
					Left:  yyDollar[1].expression,
					Right: yyDollar[3].expression,
				},
			}
		}
	case 157:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1743
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 158:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1748
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 159:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1753
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 160:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1758
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 161:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1763
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 162:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1768
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 163:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1773
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 164:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1778
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 165:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1783
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 166:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1788
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 167:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1793
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 168:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1798
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 169:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1803
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 170:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1808
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 171:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1813
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 172:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1818
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 173:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1823
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 174:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1828
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 175:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1836
		{
			setScope(&yyVAL, yylex, yyDollar)
			switch t := yyDollar[2].expression.(type) {
			case *IntConstant:
				yyVAL.expression = &IntConstant{yy: t.yy, Val: -t.Val}
			case *FloatConstant:
				yyVAL.expression = &FloatConstant{yy: t.yy, Val: -t.Val}
			default:
				yyVAL.expression = &Prefix{
					yy:    yyDollar[1],
					Op:    '-',
					Right: yyDollar[2].expression,
				}
			}
		}
	case 176:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1852
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '!',
				Right: yyDollar[2].expression,
			}
		}
	case 177:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1861
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '~',
				Right: yyDollar[2].expression,
			}
		}
	case 178:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1870
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 179:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1875
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(INC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 180:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1884
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(DEC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 181:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1893
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 182:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1898
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 183:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1903
		{
			setScope(&yyVAL, yylex, yyDollar)
			if isNumeric(yyDollar[2].expression) != 0 {
				yyVAL.expression = yyDollar[2].expression
			} else {
				yyVAL.expression = &CompoundExpression{
					yy:   yyDollar[1],
					Expr: yyDollar[2].expression,
				}
			}
		}
	case 184:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1915
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 185:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1925
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 186:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1934
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 187:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1943
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 188:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1952
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[5].expression,
			}
		}
	case 189:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1961
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[1].keyword,
				Value: yyDollar[3].expression,
			}
		}
	case 190:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1973
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 191:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1978
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 192:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1983
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 193:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1988
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].dict
		}
	case 194:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1993
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 195:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1998
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 196:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2007
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 197:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2016
		{
			setScope(&yyVAL, yylex, yyDollar)
			if len(yyDollar[3].exprlist.Exprs) != 1 {
				yyDollar[3].Errorf("$len takes exactly 1 argument")
			}
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "$len",
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 198:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2028
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "__mapExists",
				Parameters: []Expression{yyDollar[2].newLValue(yyDollar[2].sval), yyDollar[4].expression},
			}
		}
	case 199:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2037
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 200:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2046
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[5].slice.LHS = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
			yyDollar[5].slice.yy = yyDollar[1]
			yyVAL.expression = yyDollar[5].slice
		}
	case 201:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2057
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 202:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2065
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].Errorf("print is an internal LL function")
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "print",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 203:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2075
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 204:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2080
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &FormattedString{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 205:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2088
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.vector = &Vector{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
			}
		}
	case 206:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:2101
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.quaternion = &Quaternion{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
				S:  toFloat(yyDollar[8].expression),
			}
		}
	case 207:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2115
		{
			setScope(&yyVAL, yylex, yyDollar)
			for _, e := range yyDollar[2].exprlist.Exprs {
				if e.GetType() == LIST {
					yyDollar[2].Errorf("lists must not contain lists")
					break
				}
			}
			yyVAL.list = &List{
				yy:    yyDollar[1],
				Exprs: yyDollar[2].exprlist.Exprs,
			}
		}
	case 208:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2132
		{
			setScope(&yyVAL, yylex, yyDollar)
			for _, e := range yyDollar[3].exprmap.Map {
				e := e.(*MapEntry)
				if e.Key.GetType() == LIST || e.Value.GetType() == LIST {
					yyDollar[3].Errorf("maps must not contain lists")
					break
				}
			}
			yyVAL.dict = &Map{
				yy:  yyDollar[1],
				Map: yyDollar[3].exprmap.Map,
			}
		}
	case 209:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2151
		{
			setScope(&yyVAL, yylex, yyDollar)
			if c := yyDollar[1].lookupConst(yyDollar[1].sval); c != nil {
				yyVAL.expression = c
			} else {
				yyVAL.expression = yyDollar[1].newLValue(yyDollar[1].sval)
			}
		}
	case 210:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2160
		{
			setScope(&yyVAL, yylex, yyDollar)
			lval := yyDollar[1].newLValue(yyDollar[1].sval)
			debugf("Get LValue: %s %v\n", yyDollar[1].sval, lval.Type)
			switch lval.Type {
			case VECTOR:
				switch yyDollar[3].sval {
				case "x", "y", "z":
				default:
					yyDollar[3].Errorf("vector element must be x, y, or z, not %s", yyDollar[3].sval)
				}
			case QUATERNION:
				switch yyDollar[3].sval {
				case "x", "y", "z", "s":
				default:
					yyDollar[3].Errorf("rotation element must be x, y, z, or s, not %s", yyDollar[3].sval)
				}
			case 0:
				// We are probably parsing a formatted string in which
				// case we don't have a type yet.
				switch yyDollar[3].sval {
				case "x", "y", "z", "s":
				default:
					yyDollar[3].Errorf("vector/rotation element must be x, y, z, or s, not %s", yyDollar[3].sval)
				}
			default:
				yyDollar[1].Errorf("invalid type %v in %s.%s\n", lval.Type, yyDollar[1].sval, yyDollar[3].sval)
			}
			yyVAL.expression = &Binop{
				yy:   yyDollar[2],
				Op:   '.',
				Left: lval,
				Right: &LValue{
					yy:   yyDollar[1],
					Type: FLOAT,
					Name: yyDollar[3].sval,
				},
			}
		}
	case 211:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2203
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 212:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2212
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 213:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2218
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
