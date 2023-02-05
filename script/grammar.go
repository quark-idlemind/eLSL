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
const DATA = 57354
const DELETE = 57355
const FREE = 57356
const MATCH = 57357
const STATE = 57358
const EVENT = 57359
const JUMP = 57360
const RETURN = 57361
const FUNCTION = 57362
const VARIABLE = 57363
const INLINE = 57364
const IRETURN = 57365
const CONST = 57366
const ERROR = 57367
const ALIAS = 57368
const INIT = 57369
const LEN = 57370
const IDENTIFIER = 57371
const PATH = 57372
const STATE_DEFAULT = 57373
const DATE = 57374
const INTEGER_CONSTANT = 57375
const INTEGER_TRUE = 57376
const INTEGER_FALSE = 57377
const LINE = 57378
const FP_CONSTANT = 57379
const STRING_CONSTANT = 57380
const FORMATTED_STRING = 57381
const MAGIC = 57382
const INC_OP = 57383
const DEC_OP = 57384
const ADD_ASSIGN = 57385
const SUB_ASSIGN = 57386
const MUL_ASSIGN = 57387
const DIV_ASSIGN = 57388
const MOD_ASSIGN = 57389
const VAR_ASSIGN = 57390
const OR_ASSIGN = 57391
const AND_ASSIGN = 57392
const XOR_ASSIGN = 57393
const LSHIFT_ASSIGN = 57394
const RSHIFT_ASSIGN = 57395
const EQ = 57396
const NEQ = 57397
const GEQ = 57398
const LEQ = 57399
const BOOLEAN_AND = 57400
const BOOLEAN_OR = 57401
const SHIFT_LEFT = 57402
const SHIFT_RIGHT = 57403
const IF = 57404
const ELSE = 57405
const FOR = 57406
const DO = 57407
const WHILE = 57408
const SWITCH = 57409
const RSWITCH = 57410
const ISWITCH = 57411
const CASE = 57412
const DEFAULT = 57413
const BREAK = 57414
const ENUM = 57415
const VOID = 57416
const EVENT_DECL = 57417
const PRINT = 57418
const GETPRIMS = 57419
const PERIOD = 57420
const TOUCH_INVALID_VECTOR = 57421
const TOUCH_INVALID_TEXCOORD = 57422
const LOWER_THAN_IF_ELSE = 57423
const LOWER_THAN_IF = 57424
const LOWER_THAN_ELSE = 57425
const INITIALIZER = 57426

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
	"DATA",
	"DELETE",
	"FREE",
	"MATCH",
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
	-1, 237,
	100, 128,
	-2, 130,
	-1, 364,
	105, 109,
	-2, 76,
	-1, 368,
	67, 76,
	68, 76,
	69, 76,
	104, 76,
	-2, 196,
	-1, 468,
	67, 76,
	68, 76,
	69, 76,
	104, 76,
	-2, 112,
	-1, 482,
	67, 76,
	68, 76,
	69, 76,
	104, 76,
	-2, 111,
}

const yyNprod = 228
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 2909

var yyAct = [...]int{

	102, 226, 273, 153, 25, 80, 163, 43, 92, 254,
	25, 363, 58, 388, 225, 256, 25, 124, 446, 345,
	235, 50, 133, 400, 343, 236, 340, 164, 54, 152,
	184, 185, 187, 186, 198, 199, 200, 201, 359, 356,
	229, 139, 229, 234, 228, 230, 228, 230, 358, 483,
	67, 236, 155, 467, 451, 219, 220, 221, 414, 278,
	147, 196, 197, 195, 188, 189, 190, 191, 192, 193,
	194, 93, 359, 115, 316, 68, 452, 315, 151, 105,
	55, 36, 157, 384, 44, 44, 383, 165, 91, 48,
	352, 488, 44, 157, 173, 167, 115, 238, 337, 103,
	179, 158, 49, 52, 53, 53, 266, 222, 263, 484,
	409, 407, 115, 217, 404, 396, 382, 361, 241, 242,
	243, 244, 103, 360, 69, 354, 248, 275, 233, 249,
	262, 159, 78, 472, 395, 372, 253, 257, 103, 231,
	325, 231, 169, 89, 324, 36, 238, 260, 252, 250,
	232, 245, 247, 258, 227, 150, 44, 224, 174, 90,
	88, 85, 83, 162, 52, 63, 157, 272, 56, 413,
	170, 406, 369, 353, 157, 283, 271, 28, 29, 30,
	31, 32, 33, 34, 35, 285, 286, 287, 288, 289,
	290, 291, 292, 293, 294, 295, 296, 297, 298, 299,
	300, 301, 302, 303, 304, 305, 306, 307, 308, 309,
	310, 311, 312, 313, 314, 269, 279, 238, 282, 281,
	280, 265, 259, 277, 318, 321, 216, 249, 323, 182,
	317, 181, 326, 327, 319, 257, 84, 331, 76, 335,
	86, 192, 193, 194, 329, 190, 191, 192, 193, 194,
	71, 257, 476, 341, 87, 36, 346, 81, 432, 333,
	339, 386, 328, 166, 157, 77, 70, 157, 235, 322,
	73, 453, 351, 367, 161, 348, 18, 355, 200, 201,
	357, 36, 419, 176, 130, 36, 144, 39, 145, 140,
	214, 215, 141, 142, 143, 134, 28, 29, 30, 31,
	32, 33, 34, 35, 36, 267, 160, 41, 190, 191,
	192, 193, 194, 349, 443, 82, 350, 366, 442, 334,
	74, 416, 418, 148, 115, 374, 376, 59, 65, 381,
	110, 14, 132, 385, 5, 370, 19, 14, 144, 37,
	145, 397, 171, 399, 135, 149, 143, 394, 257, 47,
	103, 9, 61, 417, 131, 391, 403, 392, 405, 410,
	390, 4, 411, 402, 46, 136, 51, 389, 38, 408,
	424, 115, 115, 426, 13, 115, 415, 115, 1, 433,
	126, 434, 421, 422, 104, 436, 425, 439, 427, 156,
	123, 364, 15, 440, 276, 365, 435, 103, 103, 218,
	40, 103, 447, 103, 7, 2, 3, 441, 127, 6,
	129, 128, 448, 137, 8, 20, 138, 257, 344, 111,
	72, 16, 270, 0, 454, 0, 450, 0, 0, 457,
	0, 458, 0, 459, 0, 28, 29, 30, 31, 32,
	33, 34, 35, 0, 365, 0, 464, 0, 0, 0,
	0, 0, 466, 93, 0, 115, 257, 115, 0, 0,
	468, 0, 0, 0, 469, 471, 480, 0, 470, 93,
	173, 115, 115, 481, 0, 485, 482, 486, 290, 487,
	0, 103, 0, 103, 173, 479, 115, 0, 115, 0,
	0, 0, 290, 114, 26, 0, 0, 103, 103, 489,
	26, 0, 0, 0, 42, 45, 26, 0, 0, 0,
	0, 0, 103, 0, 103, 0, 57, 60, 0, 62,
	0, 64, 184, 185, 187, 186, 198, 199, 200, 201,
	0, 0, 365, 268, 0, 66, 0, 0, 0, 0,
	0, 0, 75, 0, 0, 0, 0, 79, 0, 0,
	0, 0, 0, 196, 197, 195, 188, 189, 190, 191,
	192, 193, 194, 0, 146, 0, 75, 0, 75, 0,
	0, 347, 0, 0, 0, 384, 0, 0, 383, 0,
	0, 0, 0, 0, 0, 75, 0, 0, 0, 0,
	175, 177, 178, 28, 29, 30, 31, 32, 33, 34,
	35, 28, 29, 30, 31, 32, 33, 34, 35, 237,
	60, 0, 0, 0, 0, 246, 246, 28, 29, 30,
	31, 32, 33, 34, 35, 251, 0, 0, 0, 0,
	0, 0, 0, 0, 28, 29, 30, 31, 32, 33,
	34, 35, 112, 113, 0, 0, 96, 0, 97, 99,
	0, 264, 0, 100, 116, 95, 0, 60, 130, 36,
	144, 274, 145, 140, 0, 0, 141, 142, 143, 134,
	0, 121, 122, 0, 0, 0, 184, 185, 187, 186,
	198, 199, 200, 201, 0, 0, 0, 0, 0, 0,
	0, 168, 106, 0, 107, 108, 109, 0, 0, 154,
	0, 0, 101, 0, 0, 0, 132, 196, 197, 195,
	188, 189, 190, 191, 192, 193, 194, 0, 135, 0,
	0, 117, 0, 0, 0, 120, 118, 119, 131, 330,
	94, 125, 462, 0, 0, 172, 98, 0, 0, 136,
	0, 28, 29, 30, 31, 32, 33, 34, 35, 112,
	113, 0, 0, 96, 0, 97, 99, 0, 0, 0,
	100, 116, 95, 0, 0, 130, 36, 144, 0, 145,
	140, 0, 0, 141, 142, 143, 134, 0, 121, 122,
	0, 0, 0, 184, 185, 187, 186, 198, 199, 200,
	201, 0, 0, 0, 0, 0, 0, 0, 0, 106,
	0, 107, 108, 109, 0, 0, 0, 0, 0, 101,
	0, 0, 0, 132, 196, 197, 195, 188, 189, 190,
	191, 192, 193, 194, 0, 135, 0, 0, 117, 0,
	0, 393, 120, 118, 119, 131, 0, 94, 125, 460,
	0, 0, 0, 98, 0, 0, 136, 0, 0, 0,
	60, 0, 0, 412, 28, 29, 30, 31, 32, 33,
	34, 35, 112, 113, 0, 0, 96, 0, 97, 99,
	0, 0, 0, 100, 116, 95, 0, 0, 130, 36,
	144, 0, 145, 140, 0, 0, 141, 142, 143, 134,
	0, 121, 122, 0, 0, 28, 29, 30, 31, 32,
	33, 34, 35, 112, 113, 0, 0, 0, 0, 0,
	0, 0, 106, 0, 107, 108, 109, 0, 0, 130,
	36, 144, 101, 145, 140, 0, 132, 141, 142, 143,
	134, 0, 121, 122, 0, 0, 0, 0, 135, 0,
	0, 117, 0, 412, 0, 120, 118, 119, 131, 0,
	94, 125, 0, 0, 0, 0, 98, 0, 0, 423,
	0, 187, 186, 0, 0, 200, 201, 132, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 135,
	0, 0, 117, 0, 0, 0, 120, 118, 119, 131,
	0, 0, 125, 188, 189, 190, 191, 192, 193, 194,
	136, 437, 28, 29, 30, 31, 32, 33, 34, 35,
	112, 113, 214, 215, 204, 205, 206, 207, 208, 202,
	210, 209, 211, 212, 213, 0, 130, 36, 144, 0,
	145, 140, 0, 0, 141, 142, 143, 134, 0, 121,
	122, 0, 0, 28, 29, 30, 31, 32, 33, 34,
	35, 112, 113, 0, 0, 203, 0, 0, 28, 29,
	30, 31, 32, 33, 34, 35, 0, 130, 36, 144,
	0, 145, 140, 0, 132, 141, 142, 143, 134, 0,
	121, 122, 0, 36, 0, 0, 135, 0, 0, 117,
	0, 0, 0, 120, 118, 119, 131, 0, 0, 125,
	0, 0, 0, 0, 0, 332, 0, 255, 0, 0,
	0, 0, 0, 0, 0, 132, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 135, 27, 0,
	117, 21, 0, 0, 120, 118, 119, 131, 0, 0,
	125, 375, 0, 0, 0, 0, 0, 0, 136, 28,
	29, 30, 31, 32, 33, 34, 35, 112, 113, 214,
	215, 204, 205, 206, 207, 208, 0, 210, 209, 211,
	212, 213, 0, 130, 36, 144, 0, 145, 140, 0,
	0, 141, 142, 143, 134, 0, 121, 122, 0, 0,
	28, 29, 30, 31, 32, 33, 34, 35, 112, 113,
	0, 0, 203, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 130, 36, 144, 0, 145, 140,
	0, 132, 141, 142, 143, 134, 0, 121, 122, 0,
	0, 0, 0, 135, 0, 0, 117, 0, 0, 0,
	120, 118, 119, 131, 0, 0, 125, 0, 0, 0,
	0, 0, 332, 0, 136, 0, 0, 0, 0, 0,
	0, 0, 132, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 135, 0, 0, 117, 0, 0,
	0, 120, 118, 119, 131, 0, 0, 125, 320, 0,
	0, 0, 0, 0, 0, 136, 28, 29, 30, 31,
	32, 33, 34, 35, 112, 113, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	130, 36, 144, 0, 145, 140, 0, 0, 141, 142,
	143, 134, 0, 121, 122, 0, 0, 28, 29, 30,
	31, 32, 33, 34, 35, 112, 113, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 130, 36, 144, 0, 145, 140, 0, 132, 141,
	142, 143, 134, 0, 121, 122, 0, 0, 0, 0,
	135, 0, 0, 117, 0, 0, 0, 120, 118, 119,
	131, 0, 180, 125, 0, 0, 0, 0, 0, 0,
	0, 136, 0, 0, 0, 0, 0, 0, 0, 132,
	0, 28, 29, 30, 31, 32, 33, 34, 35, 112,
	113, 135, 0, 0, 117, 0, 0, 0, 120, 118,
	119, 131, 0, 0, 125, 130, 36, 144, 0, 145,
	140, 0, 136, 141, 142, 143, 134, 0, 121, 122,
	0, 0, 28, 29, 30, 31, 32, 33, 34, 35,
	338, 113, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 130, 36, 144, 0,
	145, 140, 0, 132, 141, 142, 143, 134, 0, 121,
	122, 0, 0, 0, 0, 135, 0, 0, 117, 0,
	0, 0, 120, 118, 119, 131, 0, 0, 125, 0,
	0, 0, 0, 0, 0, 0, 255, 0, 0, 0,
	0, 0, 0, 0, 132, 0, 28, 29, 30, 31,
	32, 33, 34, 35, 112, 113, 135, 0, 0, 117,
	0, 0, 0, 120, 118, 119, 131, 0, 0, 125,
	130, 36, 144, 0, 145, 240, 0, 136, 141, 239,
	143, 134, 0, 121, 122, 0, 0, 28, 29, 30,
	31, 32, 33, 34, 35, 112, 113, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 130, 36, 144, 0, 145, 140, 0, 132, 141,
	142, 143, 134, 0, 121, 122, 0, 0, 0, 0,
	135, 0, 0, 117, 0, 0, 0, 120, 118, 119,
	131, 0, 0, 125, 0, 0, 0, 0, 0, 0,
	0, 136, 0, 0, 0, 0, 0, 0, 0, 132,
	0, 28, 29, 30, 31, 32, 33, 34, 35, 112,
	113, 135, 0, 0, 117, 0, 0, 0, 120, 118,
	119, 131, 0, 0, 223, 130, 36, 144, 0, 145,
	140, 0, 136, 141, 142, 143, 134, 0, 121, 122,
	0, 0, 0, 0, 0, 0, 0, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 132, 0, 0, 0, 0, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 0, 0,
	0, 0, 120, 118, 119, 131, 378, 0, 125, 0,
	0, 0, 0, 377, 0, 0, 136, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 0, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 0, 0,
	0, 0, 0, 444, 184, 185, 187, 186, 198, 199,
	200, 201, 0, 438, 184, 185, 187, 186, 198, 199,
	200, 201, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 196, 197, 195, 188, 189,
	190, 191, 192, 193, 194, 196, 197, 195, 188, 189,
	190, 191, 192, 193, 194, 0, 0, 0, 449, 0,
	0, 0, 0, 347, 0, 0, 0, 401, 184, 185,
	187, 186, 198, 199, 200, 201, 0, 0, 184, 185,
	187, 186, 198, 199, 200, 201, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 196,
	197, 195, 188, 189, 190, 191, 192, 193, 194, 196,
	197, 195, 188, 189, 190, 191, 192, 193, 194, 0,
	0, 401, 0, 0, 0, 0, 475, 474, 184, 185,
	187, 186, 198, 199, 200, 201, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 0, 0, 0, 196,
	197, 195, 188, 189, 190, 191, 192, 193, 194, 0,
	0, 0, 0, 0, 0, 0, 431, 430, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 0, 0,
	0, 0, 0, 0, 0, 429, 428, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 184, 185, 187, 186,
	198, 199, 200, 201, 0, 0, 0, 0, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 0, 0,
	0, 0, 0, 0, 0, 379, 380, 196, 197, 195,
	188, 189, 190, 191, 192, 193, 194, 0, 0, 0,
	0, 0, 0, 0, 371, 347, 184, 185, 187, 186,
	198, 199, 200, 201, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 184, 185, 187, 186,
	198, 199, 200, 201, 0, 0, 0, 196, 197, 195,
	188, 189, 190, 191, 192, 193, 194, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 44, 196, 197, 195,
	188, 477, 190, 191, 192, 193, 194, 184, 185, 187,
	186, 198, 199, 200, 201, 478, 0, 0, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 184, 185,
	187, 186, 198, 199, 200, 201, 465, 0, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 184, 185,
	187, 186, 198, 199, 200, 201, 445, 0, 0, 196,
	197, 195, 188, 189, 190, 191, 192, 193, 194, 184,
	185, 187, 186, 198, 199, 200, 201, 347, 0, 196,
	197, 195, 188, 189, 190, 191, 192, 193, 194, 184,
	185, 187, 186, 198, 199, 200, 201, 342, 0, 0,
	196, 197, 195, 188, 189, 190, 191, 192, 193, 194,
	0, 0, 184, 185, 187, 186, 0, 490, 200, 201,
	196, 197, 195, 188, 189, 190, 191, 192, 193, 194,
	0, 0, 0, 0, 0, 0, 0, 473, 184, 185,
	187, 186, 198, 199, 200, 201, 188, 189, 190, 191,
	192, 193, 194, 0, 0, 0, 184, 185, 187, 186,
	198, 199, 200, 201, 0, 0, 0, 0, 0, 196,
	197, 195, 188, 189, 190, 191, 192, 193, 194, 0,
	0, 0, 0, 0, 0, 0, 463, 196, 197, 195,
	188, 189, 190, 191, 192, 193, 194, 0, 0, 0,
	0, 0, 0, 0, 461, 184, 185, 187, 186, 198,
	199, 200, 201, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 184, 185, 187, 186, 198, 199, 200,
	201, 0, 0, 0, 0, 0, 196, 197, 195, 188,
	189, 190, 191, 192, 193, 194, 0, 0, 0, 0,
	0, 0, 0, 456, 196, 197, 195, 188, 189, 190,
	191, 192, 193, 194, 0, 0, 0, 0, 0, 0,
	0, 420, 184, 185, 187, 186, 198, 199, 200, 201,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	184, 185, 187, 186, 198, 199, 200, 201, 0, 0,
	0, 0, 0, 196, 197, 195, 188, 189, 190, 191,
	192, 193, 194, 0, 0, 0, 0, 0, 0, 0,
	398, 196, 197, 195, 188, 189, 190, 191, 192, 193,
	194, 0, 0, 0, 0, 0, 0, 0, 387, 184,
	185, 187, 186, 198, 199, 200, 201, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 0, 0, 0, 0,
	196, 197, 195, 188, 189, 190, 191, 192, 193, 194,
	0, 0, 0, 0, 0, 0, 0, 373, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 0, 0,
	0, 0, 0, 0, 0, 368, 184, 185, 187, 186,
	198, 199, 200, 201, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 184, 185, 187, 186, 198, 199,
	200, 201, 0, 0, 0, 0, 0, 196, 197, 195,
	188, 189, 190, 191, 192, 193, 194, 0, 0, 0,
	0, 0, 0, 0, 336, 196, 197, 195, 188, 189,
	190, 191, 192, 193, 194, 0, 0, 0, 0, 0,
	455, 184, 185, 187, 186, 198, 199, 200, 201, 0,
	0, 0, 0, 0, 0, 0, 0, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 0, 0, 0, 0,
	0, 0, 196, 197, 195, 188, 189, 190, 191, 192,
	193, 194, 0, 0, 0, 0, 0, 362, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 0, 0,
	0, 0, 0, 284, 184, 185, 187, 186, 198, 199,
	200, 201, 0, 0, 0, 0, 0, 0, 0, 0,
	184, 185, 187, 186, 198, 199, 200, 201, 0, 0,
	0, 0, 0, 0, 0, 196, 197, 195, 188, 189,
	190, 191, 192, 193, 194, 0, 0, 0, 0, 0,
	261, 196, 197, 195, 188, 189, 190, 191, 192, 193,
	194, 0, 0, 0, 0, 0, 183, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 0, 184, 185, 187,
	186, 198, 199, 200, 201, 0, 0, 184, 185, 187,
	186, 0, 0, 200, 201, 0, 0, 0, 196, 197,
	195, 188, 491, 190, 191, 192, 193, 194, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 196, 197,
	195, 188, 189, 190, 191, 192, 193, 194, 184, 185,
	187, 186, 0, 0, 200, 201, 184, 185, 187, 186,
	0, 0, 200, 201, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	197, 195, 188, 189, 190, 191, 192, 193, 194, 195,
	188, 189, 190, 191, 192, 193, 194, 28, 29, 30,
	31, 32, 33, 34, 35, 28, 29, 30, 31, 32,
	33, 34, 35, 0, 0, 12, 0, 23, 0, 11,
	10, 0, 36, 12, 18, 23, 0, 11, 10, 0,
	36, 0, 0, 17, 0, 0, 0, 0, 0, 0,
	0, 17, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 24, 27, 22, 0,
	21, 0, 0, 0, 24, 27, 22, 0, 21,
}
var yyPact = [...]int{

	2823, -1000, -1000, -1000, 245, -1000, 2831, 291, -1000, -1000,
	52, 275, 1054, -1000, -1000, -1000, -1000, -1000, -15, 2,
	-20, 67, 275, 275, -1000, 275, 64, 275, -1000, -1000,
	-1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	291, 275, -19, -1000, -30, 182, -1000, 63, 226, -1000,
	138, 181, -1000, 275, -1000, -1000, 219, 61, 136, 60,
	156, 59, -1000, -1000, 58, -1000, -16, -1000, -1000, 737,
	275, -45, 226, -1000, 275, -1000, -1000, 1333, 597, 1,
	29, 277, 236, -1000, -1000, -81, 1333, 179, -81, 589,
	-1000, 226, 630, -1000, -1000, 57, 252, 275, 275, 1292,
	131, 129, 2616, 971, 126, -12, 1563, 56, 737, 53,
	-1000, -1000, 30, 49, -58, 116, 275, 1522, 1333, 1333,
	1333, 275, 275, -1000, -1000, 1333, -1000, -1000, -1000, -1000,
	48, 275, 47, -1000, -1000, 1333, 1407, -1000, -1000, -84,
	-1000, -1000, -1000, -1000, -1000, -1000, 122, -1000, -1000, -1000,
	46, 2600, 1118, 45, -1000, 28, 5, 275, -1000, 121,
	3, 276, 431, 275, -1000, 2673, 1333, 275, -1000, 25,
	292, -46, -1000, -1000, 308, 120, 119, 118, 75, 2553,
	-1000, -1000, -1000, -1000, 1333, 1333, 1333, 1333, 1333, 1333,
	1333, 1333, 1333, 1333, 1333, 1333, 1333, 1333, 1333, 1333,
	1333, 1333, 1333, 1333, 1333, 1333, 1333, 1333, 1333, 1333,
	1333, 1333, 1333, 1333, -1000, -1000, -1000, -1000, -27, -1000,
	-1000, -1000, 2012, 1333, 1186, 203, -1000, 1333, -1000, 43,
	39, 1333, 1333, 178, 1333, 275, 1145, 1, 1333, -1000,
	-1000, 149, -1000, -1000, -1000, -1000, 190, -1000, 2472, -4,
	1448, -83, 1333, 2114, -86, 1407, -1000, 2094, -1000, -1000,
	173, -1000, -1000, 613, -1000, -1000, 219, -13, 73, 23,
	-69, -1000, 2673, -81, -36, -1000, -1000, 21, -1000, 15,
	-1000, -1000, -1000, -1000, -1000, 905, 905, 218, 218, 218,
	218, 149, 149, -1000, -1000, -1000, 2178, 2724, 2732, 2683,
	2683, 155, 155, 2537, 2673, 2673, 2673, 2673, 2673, 2673,
	2673, 2673, 2673, 2673, 2673, -1000, 1333, 210, 2423, 72,
	737, 1962, 34, 2405, 1039, 1333, 1633, 1943, 1333, 14,
	-1000, -24, 1333, -1000, 177, 2356, -84, 256, 32, 13,
	1333, 2338, 1333, -1000, -87, -1000, 1760, 1333, -19, 12,
	-1000, -1000, 219, -1000, 71, 9, 275, 8, 1333, 275,
	-1000, 69, -1000, -47, -1000, 251, 2289, 737, 850, 1333,
	-1000, 737, 1333, 737, 1893, -1000, 1874, 174, 1333, -1000,
	1333, 2673, -84, -1000, 891, 1703, 1333, -1000, -1000, 249,
	-1000, -1000, 1333, -58, 281, -1000, -1000, 1693, -1000, 2073,
	-92, 1333, -1000, -1000, -19, -1000, -1000, -1000, -1000, -1000,
	1750, -1000, -70, -1000, -1000, -1000, 1333, -53, -1000, -1000,
	-28, -1000, 208, 998, 2490, -1000, 2271, -1000, 1333, -1000,
	1333, -1000, 1333, 729, 2222, -1000, 622, -1000, -1000, 2673,
	2204, -1000, -1000, -1000, -1000, 1333, -1000, 2053, -1000, 275,
	-54, 737, -1000, 737, 468, 1333, 33, 2155, 1824, 2673,
	168, -1000, -1000, -1000, 2032, 1333, -81, 737, 737, -56,
	-1000, 7, -1000, -1000, 1333, -1000, 1333, 1637, 1333, -1000,
	1814, -11, 737, -1000, 737, 2135, 2673, 2663, -1000, -1000,
	-1000, 1637,
}
var yyPgo = [...]int{

	0, 1, 422, 12, 7, 421, 420, 270, 250, 22,
	0, 29, 419, 17, 9, 15, 418, 19, 416, 52,
	351, 415, 414, 361, 413, 3, 411, 410, 409, 408,
	79, 406, 405, 404, 400, 399, 330, 392, 14, 8,
	287, 334, 41, 21, 2, 5, 493, 391, 11, 390,
	389, 336, 384, 380, 13, 378, 374, 366, 353, 327,
	6, 319,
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
	10, 10, 10, 10, 10, 10, 10, 10, 10, 10,
	10, 10, 10, 10, 10, 10, 10, 10, 12, 12,
	12, 12, 12, 12, 12, 12, 12, 12, 49, 49,
	49, 49, 49, 13, 13, 13, 13, 13, 13, 13,
	13, 13, 13, 13, 13, 13, 13, 13, 13, 53,
	29, 26, 27, 11, 11, 46, 43, 43,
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
	3, 5, 4, 4, 1, 2, 7, 5, 4, 9,
	7, 5, 4, 6, 6, 8, 4, 6, 4, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 2, 2,
	2, 2, 2, 2, 1, 1, 3, 4, 4, 4,
	4, 6, 4, 1, 1, 1, 1, 1, 2, 2,
	4, 4, 5, 4, 5, 2, 4, 1, 1, 7,
	9, 3, 5, 1, 3, 1, 2, 3,
}
var yyChk = [...]int{

	-1000, -55, -32, -31, -23, -41, -28, -33, -22, -20,
	27, 26, 22, -56, -36, -37, -5, 40, 31, -51,
	-21, 77, 75, 24, 73, -25, -46, 74, 4, 5,
	6, 7, 8, 9, 10, 11, 29, -41, -23, -40,
	-34, 16, -46, -4, 104, -46, -20, -51, 104, 100,
	-43, -57, 101, 103, -4, 100, 101, -46, -3, -59,
	-46, -59, -46, 101, -46, -40, -46, -4, 105, -30,
	84, -8, -6, -7, 94, -46, 100, 84, -30, -46,
	-45, 38, 96, 101, 100, 101, 84, 98, 101, -30,
	101, 104, -39, -1, 100, 25, 16, 18, 106, 19,
	23, 72, -10, -11, -52, -30, 62, 64, 65, 66,
	-36, -12, 12, 13, -46, -25, 24, 91, 96, 97,
	95, 41, 42, -49, -13, 101, -53, -29, -26, -27,
	28, 98, 76, -9, 39, 88, 109, -24, -18, -42,
	33, 36, 37, 38, 30, 32, -46, 105, -8, -7,
	-30, -10, -11, -25, 102, -19, -50, -25, -43, 102,
	29, 38, -30, -60, 108, -10, 84, -60, 102, -19,
	-30, -8, 105, -1, 101, -46, 31, -46, -46, -10,
	100, 100, 100, 100, 54, 55, 57, 56, 88, 89,
	90, 91, 92, 93, 94, 87, 85, 86, 58, 59,
	60, 61, 48, 84, 43, 44, 45, 46, 47, 50,
	49, 51, 52, 53, 41, 42, 100, -4, -35, 67,
	68, 69, -10, 101, 101, -38, -1, 101, 14, 10,
	15, 109, 101, -54, 101, 78, 109, -46, 101, 37,
	33, -10, -10, -10, -10, -11, -46, -11, -10, -25,
	101, -46, 101, -10, -14, 109, -15, -10, -54, 100,
	101, 100, 102, 103, -46, 100, 103, 29, 102, -19,
	-2, -3, -10, -44, -46, 102, 102, -19, 105, -42,
	100, 100, 100, 100, 100, -10, -10, -10, -10, -10,
	-10, -10, -10, -10, -10, -10, -10, -10, -10, -10,
	-10, -10, -10, -10, -10, -10, -10, -10, -10, -10,
	-10, -10, -10, -10, -10, 104, 101, -4, -10, -14,
	102, -10, 66, -10, 101, 101, -10, -10, 84, -14,
	-46, -10, 107, -43, -61, -10, 102, 102, 12, -14,
	109, -10, 103, 110, -16, -17, -10, 103, 102, -19,
	-19, -45, 103, 100, 102, -60, 108, -60, 84, 108,
	102, 102, 100, -48, -47, -30, -10, 63, 102, 100,
	-38, 102, 101, 102, -10, 102, -10, 110, 103, 102,
	103, -10, 102, 110, 107, -10, 84, 102, -54, -11,
	-9, -13, 101, -46, 91, 102, 102, -10, 102, -10,
	110, 107, -15, -4, 102, -45, 100, 102, -3, 102,
	-10, -44, -46, 100, 105, -48, 70, -58, 71, 31,
	102, -38, -38, 109, -10, -38, -10, -38, 103, 102,
	103, 102, 84, -10, -10, -54, -10, 110, 110, -10,
	-10, -54, 37, 33, 110, 103, 110, -10, -4, 108,
	-14, 107, 104, 63, -10, 100, 102, -10, -10, -10,
	110, 102, 110, 102, -10, 103, -44, 107, -39, -48,
	-38, -14, 100, 102, 103, 102, 84, 89, 103, -17,
	-10, -60, -39, 105, 102, -10, -10, -10, 102, -38,
	102, 89,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 62, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 18, 0, 22,
	0, 0, 0, 125, 125, 0, 0, 0, 36, 37,
	38, 39, 40, 41, 42, 43, 225, 4, 7, 63,
	64, 0, 0, 11, 76, 0, 13, 0, 0, 20,
	0, 0, 76, 0, 46, 47, 0, 0, 0, 0,
	0, 0, 19, 76, 0, 65, 0, 10, 74, 76,
	0, 0, 68, 70, 0, 76, 21, 0, 0, 226,
	0, 0, 0, 76, 115, 123, 0, 0, 123, 0,
	76, 0, 76, 77, 80, 0, 0, 0, 0, 0,
	0, 0, 0, 207, 0, 0, 0, 0, 76, 0,
	103, 144, 0, 0, 223, 0, 0, 0, 0, 0,
	0, 0, 0, 194, 195, 0, 203, 204, 205, 206,
	0, 0, 0, 217, 218, 0, 136, 27, 28, 30,
	33, 35, 31, 24, 25, 26, 0, 66, 69, 71,
	0, 0, 207, 0, 55, 0, 59, 0, 227, 0,
	49, 0, 0, 0, 124, 117, 0, 126, 53, 0,
	0, 0, 75, 78, 0, 0, 0, 0, 0, 0,
	87, 88, 89, 90, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 208, 209, 92, 93, 0, 106,
	107, 108, 0, 0, 136, 0, 79, 0, 145, 0,
	0, 0, 0, 215, 136, 0, 0, -2, 0, 31,
	33, 188, 189, 190, 191, 192, 223, 193, 0, 0,
	136, 0, 0, 0, 0, 132, 137, 138, 29, 12,
	0, 23, 58, 0, 61, 48, 0, 50, 0, 0,
	123, 119, 118, 123, 0, 56, 54, 0, 67, 0,
	82, 83, 84, 85, 86, 170, 171, 172, 173, 174,
	175, 176, 177, 178, 179, 180, 181, 182, 183, 184,
	185, 186, 187, 0, 159, 160, 161, 162, 163, 164,
	165, 166, 167, 168, 169, 76, 0, 94, 0, 0,
	76, 138, 0, 0, 0, 0, 0, 0, 0, 0,
	224, 0, 0, 129, 0, 0, 196, 0, 0, 0,
	0, 0, 0, 221, 0, 133, 138, 0, 0, 0,
	60, 51, 0, 44, 0, 0, 124, 0, 0, 126,
	57, 0, 91, 0, -2, 0, 0, 76, -2, 0,
	99, 76, 0, 76, 0, 148, 0, 152, 0, 156,
	0, 158, 213, 140, 0, 0, 0, 202, 197, 198,
	199, 200, 0, 223, 0, 210, 211, 0, 216, 0,
	0, 0, 139, 72, 0, 52, 45, 116, 120, 121,
	0, 127, 0, 81, 104, 110, 136, 0, 113, 114,
	0, 95, 96, 136, 0, 100, 0, 102, 0, 147,
	0, 151, 0, 0, 0, 214, 0, 142, 143, 131,
	0, 215, 32, 34, 212, 0, 222, 134, 73, 126,
	0, 76, 76, 76, 0, 136, 0, 0, 0, 154,
	153, 157, 141, 201, 0, 0, 123, 76, -2, 0,
	97, 0, 101, 146, 0, 150, 0, 219, 0, 135,
	0, 0, -2, 105, 76, 0, 155, 0, 122, 98,
	149, 220,
}
var yyTok1 = [...]int{

	1, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	108, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 96, 3, 95, 3, 94, 87, 3,
	101, 102, 92, 90, 103, 91, 3, 93, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 107, 100,
	88, 84, 89, 98, 106, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 109, 3, 110, 86, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 104, 85, 105, 97,
}
var yyTok2 = [...]int{

	2, 3, 4, 5, 6, 7, 8, 9, 10, 11,
	12, 13, 14, 15, 16, 17, 18, 19, 20, 21,
	22, 23, 24, 25, 26, 27, 28, 29, 30, 31,
	32, 33, 34, 35, 36, 37, 38, 39, 40, 41,
	42, 43, 44, 45, 46, 47, 48, 49, 50, 51,
	52, 53, 54, 55, 56, 57, 58, 59, 60, 61,
	62, 63, 64, 65, 66, 67, 68, 69, 70, 71,
	72, 73, 74, 75, 76, 77, 78, 79, 80, 81,
	82, 83, 99,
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
//line grammar.y:305
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.script = yyDollar[1].script
		}
	case 2:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:313
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = yyDollar[1].script
		}
	case 3:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:318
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
//line grammar.y:330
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
//line grammar.y:340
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
//line grammar.y:352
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
//line grammar.y:366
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
//line grammar.y:385
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:390
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:398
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
//line grammar.y:407
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:415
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
//line grammar.y:424
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].function.Inlined = true
			yyVAL.node = yyDollar[2].function
		}
	case 14:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:430
		{
			yyVAL.node = nil
		}
	case 15:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:434
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].statement
		}
	case 16:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:439
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 17:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:444
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &AStatement{yy: yyDollar[1], Node: yyDollar[1].enum}
		}
	case 18:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:449
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 19:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:460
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
//line grammar.y:472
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
//line grammar.y:486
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
//line grammar.y:510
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
//line grammar.y:520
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
//line grammar.y:539
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 25:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:543
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 26:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:547
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 27:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:554
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:559
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 29:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:564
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
//line grammar.y:607
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 31:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:615
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 32:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:620
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 33:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:628
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 34:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:633
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 35:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:638
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 36:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:646
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 37:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:651
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 38:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:656
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:661
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:666
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:671
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:676
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:681
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = MAP
		}
	case 44:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:689
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 45:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:695
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 46:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:705
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 47:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:712
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 48:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:719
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
//line grammar.y:743
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 50:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:747
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 51:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:751
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 52:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:755
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 53:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:763
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 54:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:768
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 55:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:773
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 56:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:778
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 57:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:784
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 58:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:790
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 59:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:799
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 60:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:807
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 61:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:818
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 62:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:826
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 63:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:834
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 64:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:845
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 65:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:853
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 66:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:864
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
//line grammar.y:877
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
//line grammar.y:890
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 69:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:898
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 70:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:907
		{
			yyVAL.event = yyDollar[1].event
		}
	case 71:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:911
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 72:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:919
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
//line grammar.y:928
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
//line grammar.y:942
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 75:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:947
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			if yyDollar[3].statementlist == nil {
				panic(fmt.Sprintf("%s:%d: I am nil", yyVAL.file, yyVAL.line))
			}
			yyVAL.block = yyDollar[1].newBlock(yyDollar[3].statementlist.Statements)
		}
	case 76:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:958
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 77:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:968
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
//line grammar.y:983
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
//line grammar.y:999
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
//line grammar.y:1011
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 81:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1016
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
//line grammar.y:1028
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 83:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1036
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 84:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1044
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 85:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1052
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
//line grammar.y:1062
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 87:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1070
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 88:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1077
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 89:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1084
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 90:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1091
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 91:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1096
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
//line grammar.y:1110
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
//line grammar.y:1123
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 94:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1128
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
//line grammar.y:1137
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
//line grammar.y:1147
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
//line grammar.y:1156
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
//line grammar.y:1166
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
//line grammar.y:1181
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
//line grammar.y:1191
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
//line grammar.y:1204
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
//line grammar.y:1213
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
//line grammar.y:1225
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 104:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1230
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 105:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1236
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 106:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1246
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 107:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1251
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 108:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1256
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 109:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1264
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 110:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1272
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
//line grammar.y:1284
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
//line grammar.y:1293
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 115:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1309
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 116:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1317
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 117:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1326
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
//line grammar.y:1336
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
//line grammar.y:1353
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 120:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1361
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 121:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1370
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
//line grammar.y:1379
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
//line grammar.y:1400
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 124:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1407
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 125:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1414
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
//line grammar.y:1426
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 127:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1434
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 128:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1442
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
//line grammar.y:1455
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
//line grammar.y:1477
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
//line grammar.y:1488
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 132:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1498
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = &Map{yy: yyVAL}
		}
	case 133:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1505
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = yyDollar[1].exprmap
		}
	case 134:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1512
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
//line grammar.y:1522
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
//line grammar.y:1536
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 137:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1543
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 138:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1551
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 139:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1556
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 140:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1565
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 141:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1573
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
//line grammar.y:1582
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
//line grammar.y:1591
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: &IntConstant{yy: yyDollar[1], Val: 0},
				Stop:  yyDollar[3].expression,
			}
		}
	case 145:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1604
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataAvailable",
			}
		}
	case 146:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1612
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[4].expression, yyDollar[6].expression},
			}
		}
	case 147:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1621
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[4].expression, End64K},
			}
		}
	case 148:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1630
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{ZeroInt, End64K},
			}
		}
	case 149:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:1639
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[4].expression, yyDollar[6].expression, yyDollar[8].expression},
			}
		}
	case 150:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1648
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[4].expression, yyDollar[6].expression, End64K},
			}
		}
	case 151:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1657
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[4].expression, ZeroInt, End64K},
			}
		}
	case 152:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1666
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataRead",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 153:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1675
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataReadProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[5].expression},
			}
		}
	case 154:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1684
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWrite",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[6].expression},
			}
		}
	case 155:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1693
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWriteProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[8].expression, yyDollar[5].expression},
			}
		}
	case 156:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1702
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDelete",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 157:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1711
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDeleteProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[5].expression},
			}
		}
	case 158:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1720
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkList(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyDollar[2].slice.Value = yyDollar[4].expression
			yyVAL.expression = yyDollar[2].slice
		}
	case 159:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1729
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    '=',
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 160:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1739
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(ADD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 161:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1749
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(SUB_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 162:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1759
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MUL_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 163:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1769
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(DIV_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 164:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1779
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MOD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 165:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1789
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
	case 166:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1804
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
	case 167:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1819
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
	case 168:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1834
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
	case 169:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1849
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
	case 170:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1864
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 171:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1869
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 172:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1874
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 173:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1879
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 174:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1884
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 175:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1889
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 176:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1894
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 177:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1899
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 178:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1904
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 179:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1909
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 180:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1914
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 181:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1919
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 182:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1924
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 183:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1929
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 184:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1934
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 185:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1939
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 186:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1944
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 187:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1949
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 188:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1957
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
	case 189:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1973
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '!',
				Right: yyDollar[2].expression,
			}
		}
	case 190:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1982
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '~',
				Right: yyDollar[2].expression,
			}
		}
	case 191:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1991
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 192:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1996
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(INC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 193:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2005
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(DEC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 194:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2014
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 195:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2019
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 196:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2024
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
	case 197:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2036
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 198:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2046
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 199:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2055
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 200:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2064
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 201:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:2073
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[5].expression,
			}
		}
	case 202:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2082
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[1].keyword,
				Value: yyDollar[3].expression,
			}
		}
	case 203:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2094
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 204:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2099
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 205:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2104
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 206:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2109
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].dict
		}
	case 207:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2114
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 208:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2119
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 209:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2128
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 210:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2137
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataCountKeys",
			}
		}
	case 211:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2145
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
	case 212:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2157
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "__mapExists",
				Parameters: []Expression{yyDollar[2].newLValue(yyDollar[2].sval), yyDollar[4].expression},
			}
		}
	case 213:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2166
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 214:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2175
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
	case 215:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2186
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 216:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2194
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].Errorf("print is an internal LL function")
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "print",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 217:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2204
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 218:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2209
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &FormattedString{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 219:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2217
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.vector = &Vector{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
			}
		}
	case 220:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:2230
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
	case 221:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2244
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
	case 222:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2261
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
	case 223:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2280
		{
			setScope(&yyVAL, yylex, yyDollar)
			if c := yyDollar[1].lookupConst(yyDollar[1].sval); c != nil {
				yyVAL.expression = c
			} else {
				yyVAL.expression = yyDollar[1].newLValue(yyDollar[1].sval)
			}
		}
	case 224:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2289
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
	case 225:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2332
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 226:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2341
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 227:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2347
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
