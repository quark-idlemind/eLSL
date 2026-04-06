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
const CAP = 57354
const DATA = 57355
const DELETE = 57356
const FIND = 57357
const KEYS = 57358
const STATE = 57359
const EVENT = 57360
const JUMP = 57361
const RETURN = 57362
const FUNCTION = 57363
const VARIABLE = 57364
const INLINE = 57365
const IRETURN = 57366
const CONST = 57367
const ERROR = 57368
const ALIAS = 57369
const INIT = 57370
const LEN = 57371
const IDENTIFIER = 57372
const PATH = 57373
const STATE_DEFAULT = 57374
const DATE = 57375
const CHAR = 57376
const INTEGER_CONSTANT = 57377
const INTEGER_TRUE = 57378
const INTEGER_FALSE = 57379
const LINE = 57380
const FP_CONSTANT = 57381
const STRING_CONSTANT = 57382
const MAGIC = 57383
const INC_OP = 57384
const DEC_OP = 57385
const ADD_ASSIGN = 57386
const SUB_ASSIGN = 57387
const MUL_ASSIGN = 57388
const DIV_ASSIGN = 57389
const MOD_ASSIGN = 57390
const VAR_ASSIGN = 57391
const OR_ASSIGN = 57392
const AND_ASSIGN = 57393
const XOR_ASSIGN = 57394
const LSHIFT_ASSIGN = 57395
const RSHIFT_ASSIGN = 57396
const EQ = 57397
const NEQ = 57398
const GEQ = 57399
const LEQ = 57400
const BOOLEAN_AND = 57401
const BOOLEAN_OR = 57402
const SHIFT_LEFT = 57403
const SHIFT_RIGHT = 57404
const IF = 57405
const ELSE = 57406
const FOR = 57407
const DO = 57408
const WHILE = 57409
const SWITCH = 57410
const RSWITCH = 57411
const ISWITCH = 57412
const CASE = 57413
const DEFAULT = 57414
const BREAK = 57415
const CONTINUE = 57416
const ENUM = 57417
const VOID = 57418
const EVENT_DECL = 57419
const PRINT = 57420
const GETPRIMS = 57421
const NOSIDEEFFECT = 57422
const REFERENCE = 57423
const PERIOD = 57424
const TOUCH_INVALID_VECTOR = 57425
const TOUCH_INVALID_TEXCOORD = 57426
const LOWER_THAN_IF_ELSE = 57427
const LOWER_THAN_IF = 57428
const LOWER_THAN_ELSE = 57429
const INITIALIZER = 57430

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
	"CAP",
	"DATA",
	"DELETE",
	"FIND",
	"KEYS",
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
	"CHAR",
	"INTEGER_CONSTANT",
	"INTEGER_TRUE",
	"INTEGER_FALSE",
	"LINE",
	"FP_CONSTANT",
	"STRING_CONSTANT",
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
	"CONTINUE",
	"ENUM",
	"VOID",
	"EVENT_DECL",
	"PRINT",
	"GETPRIMS",
	"NOSIDEEFFECT",
	"REFERENCE",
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
	-1, 250,
	104, 134,
	-2, 136,
	-1, 394,
	109, 115,
	-2, 79,
	-1, 398,
	68, 79,
	69, 79,
	70, 79,
	108, 79,
	-2, 205,
	-1, 499,
	68, 79,
	69, 79,
	70, 79,
	108, 79,
	-2, 118,
	-1, 513,
	68, 79,
	69, 79,
	70, 79,
	108, 79,
	-2, 117,
}

const yyNprod = 235
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 3034

var yyAct = [...]int{

	111, 178, 98, 368, 114, 195, 248, 393, 272, 54,
	62, 274, 86, 131, 145, 197, 170, 474, 427, 415,
	366, 45, 198, 363, 267, 498, 267, 179, 383, 380,
	294, 382, 167, 197, 480, 241, 242, 243, 196, 247,
	514, 447, 343, 299, 58, 342, 198, 150, 412, 38,
	155, 73, 156, 157, 151, 383, 196, 152, 153, 154,
	481, 84, 194, 161, 198, 72, 71, 59, 38, 46,
	97, 46, 95, 53, 56, 46, 57, 422, 423, 419,
	99, 418, 417, 376, 165, 52, 164, 251, 355, 38,
	57, 287, 284, 180, 177, 173, 182, 144, 522, 515,
	437, 185, 435, 432, 430, 188, 112, 199, 416, 414,
	391, 146, 184, 387, 413, 385, 244, 384, 378, 296,
	283, 143, 174, 160, 410, 254, 255, 256, 257, 159,
	464, 112, 147, 261, 402, 251, 239, 30, 31, 32,
	33, 34, 35, 36, 37, 281, 46, 271, 275, 277,
	112, 270, 268, 266, 265, 264, 276, 263, 249, 246,
	204, 258, 260, 189, 251, 30, 31, 32, 33, 34,
	35, 36, 37, 96, 94, 91, 89, 56, 67, 168,
	27, 60, 293, 51, 50, 503, 27, 446, 441, 292,
	434, 399, 27, 377, 290, 304, 303, 275, 302, 308,
	301, 286, 298, 280, 279, 306, 278, 312, 313, 314,
	315, 316, 317, 318, 319, 320, 321, 322, 323, 324,
	325, 326, 327, 328, 329, 330, 331, 332, 333, 334,
	335, 336, 337, 338, 339, 340, 341, 300, 238, 372,
	203, 202, 201, 90, 82, 92, 345, 348, 87, 197,
	350, 506, 353, 122, 469, 346, 214, 215, 216, 93,
	351, 38, 404, 305, 172, 275, 344, 297, 361, 77,
	181, 364, 83, 358, 369, 172, 74, 79, 122, 206,
	207, 209, 208, 220, 221, 222, 223, 349, 176, 482,
	222, 223, 397, 379, 452, 20, 381, 122, 373, 371,
	375, 374, 236, 237, 38, 466, 386, 288, 88, 465,
	390, 175, 262, 218, 219, 217, 210, 211, 212, 213,
	214, 215, 216, 212, 213, 214, 215, 216, 38, 80,
	191, 370, 43, 449, 451, 389, 362, 360, 388, 212,
	213, 214, 215, 216, 396, 359, 356, 395, 162, 30,
	31, 32, 33, 34, 35, 36, 37, 172, 163, 155,
	406, 156, 157, 41, 424, 172, 426, 186, 154, 409,
	408, 275, 30, 31, 32, 33, 34, 35, 36, 37,
	112, 63, 429, 438, 21, 119, 14, 400, 407, 433,
	443, 436, 14, 442, 431, 352, 9, 49, 38, 395,
	457, 450, 448, 459, 406, 461, 69, 55, 65, 48,
	5, 462, 4, 13, 439, 39, 1, 463, 467, 40,
	468, 139, 470, 113, 471, 262, 171, 130, 394, 475,
	112, 112, 15, 240, 112, 42, 112, 454, 455, 7,
	2, 458, 3, 460, 29, 140, 6, 23, 142, 141,
	275, 289, 148, 8, 476, 22, 149, 483, 479, 367,
	120, 172, 121, 78, 172, 275, 16, 291, 0, 0,
	491, 0, 0, 358, 495, 30, 31, 32, 33, 34,
	35, 36, 37, 499, 0, 275, 395, 99, 504, 500,
	505, 166, 28, 502, 0, 507, 0, 511, 28, 512,
	510, 513, 44, 47, 28, 99, 188, 519, 497, 317,
	521, 0, 0, 112, 0, 112, 61, 64, 524, 66,
	188, 68, 501, 0, 0, 0, 317, 122, 0, 0,
	0, 112, 112, 0, 0, 70, 0, 0, 0, 0,
	0, 0, 75, 76, 81, 0, 112, 0, 112, 85,
	0, 0, 0, 0, 0, 523, 0, 30, 31, 32,
	33, 34, 35, 36, 37, 105, 158, 0, 0, 0,
	81, 0, 81, 0, 0, 0, 0, 122, 122, 0,
	0, 122, 0, 122, 0, 0, 0, 0, 0, 81,
	105, 0, 0, 0, 190, 192, 193, 0, 0, 0,
	0, 206, 207, 209, 208, 0, 0, 222, 223, 105,
	0, 0, 0, 0, 250, 64, 0, 0, 0, 0,
	259, 259, 0, 30, 31, 32, 33, 34, 35, 36,
	37, 0, 0, 0, 0, 269, 219, 217, 210, 211,
	212, 213, 214, 215, 216, 0, 30, 31, 32, 33,
	34, 35, 36, 37, 133, 137, 138, 136, 135, 183,
	122, 0, 122, 0, 285, 0, 0, 0, 0, 0,
	64, 134, 38, 155, 295, 156, 157, 151, 122, 122,
	152, 153, 154, 0, 128, 129, 0, 0, 0, 307,
	0, 0, 0, 122, 0, 122, 311, 30, 31, 32,
	33, 34, 35, 36, 37, 133, 137, 138, 136, 135,
	102, 0, 103, 106, 0, 0, 0, 107, 123, 101,
	144, 0, 134, 38, 155, 169, 156, 157, 151, 0,
	0, 152, 153, 154, 146, 128, 129, 124, 0, 0,
	0, 127, 125, 126, 143, 0, 0, 132, 0, 0,
	0, 0, 0, 309, 0, 273, 115, 0, 116, 117,
	118, 0, 0, 0, 0, 0, 108, 109, 0, 0,
	0, 144, 0, 0, 110, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 146, 0, 0, 124, 0,
	0, 0, 127, 125, 126, 143, 0, 100, 132, 0,
	0, 0, 187, 104, 0, 0, 147, 30, 31, 32,
	33, 34, 35, 36, 37, 133, 137, 138, 136, 135,
	0, 206, 207, 209, 208, 220, 221, 222, 223, 0,
	0, 0, 134, 38, 155, 0, 156, 157, 151, 105,
	0, 152, 153, 154, 0, 128, 129, 411, 0, 0,
	0, 0, 0, 0, 0, 218, 219, 217, 210, 211,
	212, 213, 214, 215, 216, 0, 0, 0, 0, 0,
	0, 0, 64, 421, 0, 440, 0, 0, 0, 0,
	420, 144, 0, 0, 0, 0, 0, 0, 0, 105,
	105, 0, 0, 105, 0, 105, 0, 0, 0, 0,
	0, 0, 127, 125, 126, 143, 0, 0, 132, 0,
	0, 0, 0, 0, 0, 0, 147, 0, 30, 31,
	32, 33, 34, 35, 36, 37, 133, 137, 138, 136,
	135, 102, 0, 103, 106, 0, 0, 0, 107, 123,
	101, 0, 0, 134, 38, 155, 0, 156, 157, 151,
	0, 0, 152, 153, 154, 0, 128, 129, 0, 0,
	206, 207, 209, 208, 0, 0, 222, 223, 0, 440,
	0, 0, 105, 0, 105, 0, 0, 115, 0, 116,
	117, 118, 0, 0, 0, 0, 0, 108, 109, 0,
	105, 105, 144, 0, 0, 110, 217, 210, 211, 212,
	213, 214, 215, 216, 0, 105, 146, 105, 0, 124,
	0, 0, 0, 127, 125, 126, 143, 0, 100, 132,
	0, 0, 0, 0, 104, 0, 0, 147, 30, 31,
	32, 33, 34, 35, 36, 37, 133, 137, 138, 136,
	135, 102, 0, 103, 106, 0, 0, 0, 107, 123,
	101, 0, 0, 134, 38, 155, 0, 156, 157, 151,
	0, 0, 152, 153, 154, 0, 128, 129, 0, 0,
	0, 0, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 115, 0, 116,
	117, 118, 0, 0, 0, 0, 0, 108, 109, 0,
	0, 0, 144, 0, 0, 110, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 146, 0, 0, 124,
	0, 0, 0, 127, 125, 126, 143, 0, 100, 132,
	0, 492, 0, 0, 104, 0, 0, 456, 30, 31,
	32, 33, 34, 35, 36, 37, 133, 137, 138, 136,
	135, 0, 0, 0, 0, 206, 207, 209, 208, 0,
	0, 222, 223, 134, 38, 155, 0, 156, 157, 151,
	0, 0, 152, 153, 154, 0, 128, 129, 0, 30,
	31, 32, 33, 34, 35, 36, 37, 133, 137, 138,
	136, 135, 210, 211, 212, 213, 214, 215, 216, 0,
	0, 0, 0, 0, 134, 38, 155, 0, 156, 157,
	151, 0, 144, 152, 153, 154, 0, 128, 129, 0,
	0, 206, 207, 209, 208, 0, 146, 222, 223, 124,
	0, 0, 0, 127, 125, 126, 143, 0, 0, 132,
	0, 0, 0, 0, 0, 0, 0, 147, 444, 0,
	0, 0, 0, 144, 0, 218, 219, 217, 210, 211,
	212, 213, 214, 215, 216, 0, 0, 146, 209, 208,
	124, 0, 222, 223, 127, 125, 126, 143, 0, 0,
	132, 347, 0, 0, 0, 0, 0, 0, 147, 30,
	31, 32, 33, 34, 35, 36, 37, 133, 137, 138,
	136, 135, 0, 210, 211, 212, 213, 214, 215, 216,
	0, 0, 0, 0, 134, 38, 155, 0, 156, 157,
	151, 0, 0, 152, 153, 154, 0, 128, 129, 0,
	30, 31, 32, 33, 34, 35, 36, 37, 133, 137,
	138, 136, 135, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 134, 38, 155, 0, 156,
	157, 151, 0, 144, 152, 153, 154, 0, 128, 129,
	0, 0, 0, 0, 0, 0, 0, 146, 0, 0,
	124, 0, 0, 0, 127, 125, 126, 143, 0, 0,
	132, 0, 0, 0, 0, 0, 309, 0, 147, 0,
	0, 0, 0, 0, 144, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 146, 0,
	0, 124, 0, 0, 0, 127, 125, 126, 143, 0,
	200, 132, 0, 0, 0, 0, 0, 0, 0, 147,
	30, 31, 32, 33, 34, 35, 36, 37, 133, 137,
	138, 136, 135, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 134, 38, 155, 0, 156,
	157, 151, 0, 0, 152, 153, 154, 0, 128, 129,
	0, 30, 31, 32, 33, 34, 35, 36, 37, 133,
	137, 138, 136, 135, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 134, 38, 155, 0,
	156, 157, 151, 0, 144, 152, 153, 154, 0, 128,
	129, 0, 0, 0, 0, 0, 0, 0, 146, 0,
	0, 124, 0, 0, 0, 127, 125, 126, 143, 0,
	0, 132, 236, 237, 226, 227, 228, 229, 230, 147,
	232, 231, 233, 234, 235, 144, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 146,
	0, 0, 124, 0, 0, 0, 127, 125, 126, 143,
	0, 0, 132, 0, 0, 0, 0, 0, 225, 0,
	273, 30, 31, 32, 33, 34, 35, 36, 37, 133,
	357, 138, 136, 135, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 134, 38, 155, 0,
	156, 157, 151, 0, 0, 152, 153, 154, 0, 128,
	129, 0, 30, 31, 32, 33, 34, 35, 36, 37,
	133, 137, 138, 136, 135, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 134, 38, 155,
	0, 156, 157, 253, 0, 144, 152, 252, 154, 0,
	128, 129, 0, 0, 0, 0, 0, 0, 0, 146,
	0, 0, 124, 0, 0, 0, 127, 125, 126, 143,
	0, 0, 132, 0, 0, 0, 0, 0, 0, 0,
	147, 0, 0, 0, 0, 0, 144, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	146, 0, 0, 124, 0, 0, 0, 127, 125, 126,
	143, 0, 0, 132, 0, 0, 0, 0, 0, 0,
	0, 147, 30, 31, 32, 33, 34, 35, 36, 37,
	133, 137, 138, 136, 135, 206, 207, 209, 208, 220,
	221, 222, 223, 0, 0, 0, 0, 134, 38, 155,
	0, 156, 157, 151, 0, 0, 152, 153, 154, 0,
	128, 129, 0, 0, 0, 0, 0, 0, 0, 218,
	219, 217, 210, 211, 212, 213, 214, 215, 216, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 389, 0, 0, 388, 0, 144, 0, 206, 207,
	209, 208, 220, 221, 222, 223, 0, 0, 0, 0,
	146, 0, 0, 124, 0, 0, 0, 127, 125, 126,
	143, 0, 0, 245, 0, 0, 0, 0, 0, 0,
	0, 147, 218, 219, 217, 210, 211, 212, 213, 214,
	215, 216, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 478, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 206, 207,
	209, 208, 220, 221, 222, 223, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 236, 237, 226, 227,
	228, 229, 230, 224, 232, 231, 233, 234, 235, 0,
	0, 472, 218, 219, 217, 210, 211, 212, 213, 214,
	215, 216, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 445, 0, 0,
	0, 0, 225, 0, 0, 0, 206, 207, 209, 208,
	220, 221, 222, 223, 0, 0, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 0, 0, 0, 206,
	207, 209, 208, 220, 221, 222, 223, 0, 0, 477,
	218, 219, 217, 210, 211, 212, 213, 214, 215, 216,
	0, 0, 0, 0, 0, 0, 0, 0, 370, 0,
	0, 0, 428, 218, 219, 217, 210, 211, 212, 213,
	214, 215, 216, 206, 207, 209, 208, 220, 221, 222,
	223, 0, 0, 0, 0, 428, 0, 0, 0, 0,
	0, 0, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 218, 219, 217,
	210, 211, 212, 213, 214, 215, 216, 0, 0, 0,
	0, 0, 0, 0, 518, 517, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 0, 0, 0, 0,
	0, 0, 0, 493, 494, 206, 207, 209, 208, 220,
	221, 222, 223, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 206, 207, 209, 208, 220, 221,
	222, 223, 0, 0, 0, 0, 0, 0, 0, 218,
	219, 217, 210, 211, 212, 213, 214, 215, 216, 0,
	0, 0, 0, 0, 0, 0, 490, 489, 218, 219,
	217, 210, 211, 212, 213, 214, 215, 216, 0, 0,
	0, 0, 0, 0, 0, 488, 487, 206, 207, 209,
	208, 220, 221, 222, 223, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 206, 207, 209, 208,
	220, 221, 222, 223, 0, 0, 0, 0, 0, 0,
	0, 218, 219, 217, 210, 211, 212, 213, 214, 215,
	216, 0, 0, 0, 0, 0, 0, 0, 401, 370,
	218, 219, 217, 210, 211, 212, 213, 214, 215, 216,
	206, 207, 209, 208, 220, 221, 222, 223, 0, 46,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 206,
	207, 209, 208, 220, 221, 222, 223, 0, 0, 0,
	0, 0, 0, 0, 218, 219, 217, 210, 508, 212,
	213, 214, 215, 216, 206, 207, 209, 208, 220, 221,
	222, 223, 509, 218, 219, 217, 210, 211, 212, 213,
	214, 215, 216, 206, 207, 209, 208, 220, 221, 222,
	223, 496, 0, 0, 0, 0, 0, 0, 218, 219,
	217, 210, 211, 212, 213, 214, 215, 216, 206, 207,
	209, 208, 220, 221, 222, 223, 473, 218, 219, 217,
	210, 211, 212, 213, 214, 215, 216, 206, 207, 209,
	208, 220, 221, 222, 223, 370, 0, 0, 0, 0,
	0, 0, 218, 219, 217, 210, 211, 212, 213, 214,
	215, 216, 206, 207, 209, 208, 220, 221, 222, 223,
	365, 218, 219, 217, 210, 211, 212, 213, 214, 215,
	216, 0, 0, 0, 0, 0, 0, 0, 526, 0,
	0, 0, 0, 0, 0, 0, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 0, 0, 0, 0,
	0, 0, 0, 520, 206, 207, 209, 208, 220, 221,
	222, 223, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 0, 218, 219,
	217, 210, 211, 212, 213, 214, 215, 216, 0, 0,
	0, 0, 0, 0, 0, 516, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 0, 0, 0, 0,
	0, 0, 0, 486, 206, 207, 209, 208, 220, 221,
	222, 223, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 0, 218, 219,
	217, 210, 211, 212, 213, 214, 215, 216, 0, 0,
	0, 0, 0, 0, 0, 485, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 0, 0, 0, 0,
	0, 0, 0, 453, 206, 207, 209, 208, 220, 221,
	222, 223, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 0, 218, 219,
	217, 210, 211, 212, 213, 214, 215, 216, 0, 0,
	0, 0, 0, 0, 0, 425, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 0, 0, 0, 0,
	0, 0, 0, 405, 206, 207, 209, 208, 220, 221,
	222, 223, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 0, 218, 219,
	217, 210, 211, 212, 213, 214, 215, 216, 0, 0,
	0, 0, 0, 0, 0, 403, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 0, 0, 0, 0,
	0, 0, 0, 398, 206, 207, 209, 208, 220, 221,
	222, 223, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 0, 218, 219,
	217, 210, 211, 212, 213, 214, 215, 216, 0, 0,
	0, 0, 0, 0, 0, 354, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 0, 0, 0, 0,
	0, 484, 206, 207, 209, 208, 220, 221, 222, 223,
	0, 0, 0, 0, 0, 0, 0, 0, 206, 207,
	209, 208, 220, 221, 222, 223, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 218, 219, 217, 210,
	211, 212, 213, 214, 215, 216, 0, 0, 0, 0,
	0, 392, 218, 219, 217, 210, 211, 212, 213, 214,
	215, 216, 0, 0, 0, 0, 0, 310, 206, 207,
	209, 208, 220, 221, 222, 223, 0, 0, 0, 0,
	0, 0, 0, 0, 206, 207, 209, 208, 220, 221,
	222, 223, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 218, 219, 217, 210, 211, 212, 213, 214,
	215, 216, 0, 0, 0, 0, 0, 282, 218, 219,
	217, 210, 211, 212, 213, 214, 215, 216, 0, 0,
	0, 0, 0, 205, 206, 207, 209, 208, 220, 221,
	222, 223, 0, 0, 206, 207, 209, 208, 220, 221,
	222, 223, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 218, 219,
	217, 210, 525, 212, 213, 214, 215, 216, 218, 219,
	217, 210, 211, 212, 213, 214, 215, 216, 30, 31,
	32, 33, 34, 35, 36, 37, 30, 31, 32, 33,
	34, 35, 36, 37, 0, 0, 0, 12, 0, 25,
	0, 11, 10, 0, 38, 12, 20, 25, 0, 11,
	10, 0, 38, 0, 0, 19, 0, 0, 0, 0,
	0, 0, 0, 19, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 26,
	29, 24, 0, 23, 17, 18, 0, 26, 29, 24,
	0, 23, 17, 18,
}
var yyPact = [...]int{

	2944, -1000, -1000, -1000, 263, -1000, 2952, 315, -1000, -1000,
	38, 274, 368, -1000, -1000, -1000, -1000, 79, 78, -1000,
	-23, -31, -37, 76, 274, 274, -1000, 274, 73, 274,
	-1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	-1000, -1000, 315, 274, -39, -1000, -44, 188, -1000, 72,
	274, 274, 231, -1000, 140, 184, -1000, 274, -1000, -1000,
	208, 71, 139, 70, 157, 69, -1000, -1000, 68, -1000,
	-38, -1000, -1000, 914, 274, 23, 17, -46, 231, -1000,
	274, -1000, -1000, 1436, 619, -17, 16, 281, 248, -1000,
	-1000, -85, 1436, 182, -85, 553, -1000, 231, 693, -1000,
	-1000, 58, 298, 274, 274, -49, 1326, 138, 137, 136,
	55, 2789, 1864, 134, -33, 1738, 54, 914, 53, -1000,
	-1000, -1000, 59, 274, 1628, 1436, 1436, 1436, 274, 274,
	-1000, -1000, 1436, 52, 50, 49, 48, -89, 47, -1000,
	-1000, -1000, -1000, 274, 46, -1000, 1436, 1477, -1000, -1000,
	-91, -1000, -1000, -1000, -1000, -1000, -1000, 44, 102, 100,
	99, -1000, -1000, -1000, 40, 2773, -67, 1500, 30, -1000,
	14, -15, 274, -1000, 97, -16, 277, 345, 274, -1000,
	2849, 1436, 274, -1000, 13, 161, -66, -1000, -1000, 328,
	96, 94, 92, 91, -1000, 175, 1436, 274, 1285, 2723,
	-1000, -1000, -1000, -1000, 274, -1000, 1436, 1436, 1436, 1436,
	1436, 1436, 1436, 1436, 1436, 1436, 1436, 1436, 1436, 1436,
	1436, 1436, 1436, 1436, 1436, 1436, 1436, 1436, 1436, 1436,
	1436, 1436, 1436, 1436, 1436, 1436, -1000, -1000, -1000, -1000,
	-63, -1000, -1000, -1000, 2131, 1436, 1175, 220, -1000, 1436,
	-17, 1436, -1000, -1000, 160, -1000, -1000, -1000, -1000, 167,
	-1000, 2639, -18, 333, 1587, 332, 324, 1436, 323, -90,
	1436, 2263, -94, 1477, -1000, 2238, -1000, 264, -1000, -1000,
	-1000, 133, -1000, -1000, 471, -1000, -1000, 208, -24, 89,
	12, -83, -1000, 2849, -85, -57, -1000, -1000, 11, -1000,
	9, -1000, -1000, -1000, -1000, 1436, 7, -1000, 1700, 1436,
	-1000, 4, 1211, 1211, 229, 229, 229, 229, 160, 160,
	-1000, -1000, -1000, 1100, 546, 905, 1166, 1166, 245, 245,
	2707, 2849, 2849, 2849, 2849, 2849, 2849, 2849, 2849, 2849,
	2849, 2849, -1000, 1436, 228, 2587, 87, 914, 2112, 29,
	2569, -1000, 174, 2517, -91, 19, 3, -87, 2, -25,
	-28, 766, -29, 1436, 2499, 1436, -1000, -96, -1000, 1901,
	1436, -2, -39, -3, -1000, -1000, 208, -1000, 86, -4,
	274, -6, 1436, 274, -1000, 84, 2849, -91, -1000, 1134,
	1833, 83, -1000, -68, -1000, 262, 2447, 914, 1024, 1436,
	-1000, 914, 1436, 914, 1436, -1000, -1000, 260, -1000, -1000,
	1436, -67, 25, 270, -1000, -1000, -1000, 1436, -1000, 1436,
	166, 1436, -1000, 1436, 1807, -1000, 2219, -97, 1436, -1000,
	-1000, -1000, -39, -1000, -1000, -1000, -1000, -1000, 1877, -1000,
	-84, -1000, -1000, 1763, -1000, -1000, -1000, -1000, -1000, 1436,
	-77, -1000, -1000, -48, -1000, 225, 642, 2657, -1000, 2429,
	-1000, 2849, 2377, -1000, 1436, -1000, -1000, 2059, 2040, 1436,
	1017, 1987, -1000, 1436, -1000, 2194, -1000, 274, -1000, -86,
	914, -1000, 914, 224, 1436, 81, -1000, 1436, -1000, 1436,
	-1000, 2849, 163, -1000, 1436, 2175, 1436, -85, 914, 914,
	-69, -1000, -7, -1000, 2359, 1968, 1436, 2307, 803, 1436,
	-1000, 1924, -8, 914, -1000, 914, -1000, 1436, -1000, 2849,
	-1000, 2839, -1000, -1000, 2282, 803, -1000,
}
var yyPgo = [...]int{

	0, 6, 467, 10, 21, 466, 463, 277, 269, 462,
	14, 0, 32, 460, 13, 8, 11, 459, 3, 456,
	16, 396, 455, 453, 412, 452, 179, 449, 448, 446,
	445, 4, 442, 440, 439, 435, 433, 385, 432, 39,
	2, 363, 410, 47, 9, 30, 12, 491, 428, 7,
	427, 426, 384, 423, 421, 5, 416, 413, 407, 401,
	381, 1, 395,
}
var yyR1 = [...]int{

	0, 56, 33, 33, 32, 32, 24, 24, 29, 29,
	29, 29, 29, 29, 29, 29, 29, 29, 29, 29,
	29, 52, 23, 23, 58, 23, 43, 43, 43, 43,
	10, 10, 10, 10, 19, 19, 25, 25, 25, 26,
	26, 26, 26, 26, 26, 26, 26, 57, 57, 21,
	21, 21, 46, 46, 46, 46, 22, 22, 22, 22,
	22, 22, 20, 20, 51, 42, 42, 41, 41, 34,
	35, 8, 8, 6, 6, 7, 7, 4, 4, 31,
	40, 40, 39, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 36, 36, 36, 49, 49, 48, 48, 59,
	59, 37, 38, 3, 3, 2, 2, 5, 5, 61,
	61, 60, 45, 45, 53, 53, 62, 53, 17, 17,
	18, 18, 15, 15, 16, 16, 55, 55, 55, 55,
	9, 9, 9, 9, 9, 9, 9, 9, 9, 9,
	9, 9, 9, 9, 9, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 13, 13, 13,
	13, 13, 13, 13, 13, 13, 13, 50, 50, 50,
	50, 50, 14, 14, 14, 14, 14, 14, 14, 14,
	14, 14, 14, 14, 14, 14, 54, 30, 27, 28,
	12, 12, 47, 44, 44,
}
var yyR2 = [...]int{

	0, 1, 1, 1, 2, 1, 1, 2, 1, 1,
	3, 2, 5, 2, 1, 1, 1, 1, 5, 5,
	1, 2, 2, 3, 0, 5, 1, 1, 1, 4,
	1, 1, 2, 1, 1, 2, 1, 2, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 6, 7, 2,
	2, 5, 2, 3, 4, 5, 4, 5, 4, 5,
	6, 5, 1, 3, 2, 1, 2, 1, 2, 4,
	5, 1, 2, 1, 2, 5, 6, 2, 4, 0,
	1, 2, 1, 1, 5, 3, 3, 3, 3, 2,
	3, 2, 2, 2, 2, 5, 2, 4, 2, 2,
	3, 5, 5, 7, 9, 4, 5, 7, 5, 1,
	5, 8, 1, 1, 1, 1, 2, 5, 4, 1,
	1, 3, 7, 3, 4, 1, 3, 7, 11, 0,
	1, 0, 0, 3, 2, 3, 0, 5, 0, 1,
	3, 5, 0, 1, 1, 3, 3, 5, 4, 4,
	4, 4, 8, 6, 4, 10, 8, 6, 4, 6,
	6, 8, 4, 6, 8, 1, 1, 4, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 2, 2, 2,
	2, 2, 2, 1, 1, 3, 4, 4, 4, 4,
	6, 4, 1, 1, 1, 1, 1, 2, 2, 4,
	5, 4, 5, 2, 4, 1, 7, 9, 3, 5,
	1, 3, 1, 2, 3,
}
var yyChk = [...]int{

	-1000, -56, -33, -32, -24, -42, -29, -34, -23, -21,
	28, 27, 23, -57, -37, -38, -5, 80, 81, 41,
	32, -52, -22, 79, 77, 25, 75, -26, -47, 76,
	4, 5, 6, 7, 8, 9, 10, 11, 30, -42,
	-24, -41, -35, 17, -47, -4, 108, -47, -21, -52,
	105, 105, 108, 104, -44, -58, 105, 107, -4, 104,
	105, -47, -3, -60, -47, -60, -47, 105, -47, -41,
	-47, -4, 109, -31, 88, -47, -47, -8, -6, -7,
	98, -47, 104, 88, -31, -47, -46, 40, 100, 105,
	104, 105, 88, 102, 105, -31, 105, 108, -40, -1,
	104, 26, 17, 19, 110, -47, 20, 24, 73, 74,
	81, -11, -12, -53, -31, 63, 65, 66, 67, -37,
	-13, -9, -26, 25, 95, 100, 101, 99, 42, 43,
	-50, -14, 105, 12, 29, 16, 15, 13, 14, -54,
	-30, -27, -28, 102, 78, -10, 92, 113, -25, -19,
	-43, 35, 38, 39, 40, 31, 33, 34, -47, 106,
	106, 109, -8, -7, -31, -11, -47, -12, -26, 106,
	-20, -51, -26, -44, 106, 30, 40, -31, -61, 112,
	-11, 88, -61, 106, -20, -31, -8, 109, -1, 105,
	-47, 32, -47, -47, 111, -55, 105, 82, 113, -11,
	104, 104, 104, 104, 105, 104, 55, 56, 58, 57,
	92, 93, 94, 95, 96, 97, 98, 91, 89, 90,
	59, 60, 61, 62, 49, 88, 44, 45, 46, 47,
	48, 51, 50, 52, 53, 54, 42, 43, 104, -4,
	-36, 68, 69, 70, -11, 105, 105, -39, -1, 105,
	-47, 105, 39, 35, -11, -11, -11, -11, -12, -47,
	-12, -11, -26, 105, 105, 105, 105, 113, 105, -47,
	105, -11, -15, 113, -16, -11, -55, 105, 104, 104,
	104, 105, 104, 106, 107, -47, 104, 107, 30, 106,
	-20, -2, -3, -11, -45, -47, 106, 106, -20, 109,
	-43, 104, 104, 104, 104, 88, -15, -47, -11, 111,
	104, -47, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, 108, 105, -4, -11, -15, 106, -11, 67,
	-11, -44, -62, -11, 106, 106, 13, 13, -15, 13,
	13, -11, 13, 113, -11, 107, 114, -17, -18, -11,
	107, 35, 106, -20, -20, -46, 107, 104, 106, -61,
	112, -61, 88, 112, 106, 106, -11, 106, 114, 111,
	-11, 106, 104, -49, -48, -31, -11, 64, 106, 104,
	-39, 106, 105, 106, 88, 106, -55, -12, -10, -14,
	105, -47, 29, 95, 106, 106, 106, 107, 106, 107,
	114, 107, 106, 107, -11, 106, -11, 114, 111, -16,
	106, -4, 106, -46, 104, 106, -3, 106, -11, -45,
	-47, 104, -55, -11, 114, 114, 104, 109, -49, 71,
	-59, 72, 32, 106, -39, -39, 113, -11, -39, -11,
	-39, -11, -11, -55, 105, 39, 35, -11, -11, 88,
	-11, -11, 114, 107, 114, -11, -4, 112, 114, -15,
	111, 108, 64, -11, 104, 106, 106, 107, 106, 107,
	106, -11, 114, 106, 107, -11, 107, -45, 111, -40,
	-49, -39, -15, 104, -11, -11, 88, -11, 93, 107,
	-18, -11, -61, -40, 109, 106, 106, 107, 106, -11,
	106, -11, 106, -39, -11, 93, 106,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 65, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 0, 0, 20,
	0, 24, 0, 0, 0, 131, 131, 0, 0, 0,
	39, 40, 41, 42, 43, 44, 45, 46, 232, 4,
	7, 66, 67, 0, 0, 11, 79, 0, 13, 0,
	0, 0, 0, 22, 0, 0, 79, 0, 49, 50,
	0, 0, 0, 0, 0, 0, 21, 79, 0, 68,
	0, 10, 77, 79, 0, 0, 0, 0, 71, 73,
	0, 79, 23, 0, 0, 233, 0, 0, 0, 79,
	121, 129, 0, 0, 129, 0, 79, 0, 79, 80,
	83, 0, 0, 0, 0, 230, 0, 0, 0, 0,
	0, 0, 216, 0, 0, 0, 0, 79, 0, 109,
	165, 166, 0, 0, 0, 0, 0, 0, 0, 0,
	203, 204, 0, 0, 0, 0, 0, 0, 0, 212,
	213, 214, 215, 0, 0, 225, 0, 142, 30, 31,
	33, 36, 38, 34, 26, 27, 28, 0, 0, 0,
	0, 69, 72, 74, 0, 0, 230, 216, 0, 58,
	0, 62, 0, 234, 0, 52, 0, 0, 0, 130,
	123, 0, 132, 56, 0, 0, 0, 78, 81, 0,
	0, 0, 0, 0, 89, 223, 142, 0, 0, 0,
	91, 92, 93, 94, 0, 96, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 217, 218, 98, 99,
	0, 112, 113, 114, 0, 0, 142, 0, 82, 0,
	-2, 0, 34, 36, 197, 198, 199, 200, 201, 230,
	202, 0, 0, 0, 142, 0, 0, 0, 0, 0,
	0, 0, 0, 138, 143, 144, 32, 0, 12, 18,
	19, 0, 25, 61, 0, 64, 51, 0, 53, 0,
	0, 129, 125, 124, 129, 0, 59, 57, 0, 70,
	0, 85, 86, 87, 88, 0, 0, 231, 0, 0,
	90, 0, 179, 180, 181, 182, 183, 184, 185, 186,
	187, 188, 189, 190, 191, 192, 193, 194, 195, 196,
	0, 168, 169, 170, 171, 172, 173, 174, 175, 176,
	177, 178, 79, 0, 100, 0, 0, 79, 144, 0,
	0, 135, 0, 0, 205, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 228, 0, 139, 144,
	0, 0, 0, 0, 63, 54, 0, 47, 0, 0,
	130, 0, 0, 132, 60, 0, 167, 221, 146, 0,
	0, 0, 97, 0, -2, 0, 0, 79, -2, 0,
	105, 79, 0, 79, 0, 211, 206, 207, 208, 209,
	0, 230, 0, 0, 150, 151, 219, 0, 154, 0,
	158, 0, 162, 0, 0, 224, 0, 0, 0, 145,
	29, 75, 0, 55, 48, 122, 126, 127, 0, 133,
	0, 84, 222, 0, 148, 149, 95, 110, 116, 142,
	0, 119, 120, 0, 101, 102, 142, 0, 106, 0,
	108, 137, 0, 223, 142, 35, 37, 0, 0, 0,
	0, 0, 220, 0, 229, 140, 76, 132, 147, 0,
	79, 79, 79, 0, 142, 0, 210, 0, 153, 0,
	157, 160, 159, 163, 0, 0, 0, 129, 79, -2,
	0, 103, 0, 107, 0, 0, 0, 0, 226, 0,
	141, 0, 0, -2, 111, 79, 152, 0, 156, 161,
	164, 0, 128, 104, 0, 227, 155,
}
var yyTok1 = [...]int{

	1, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	112, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 100, 3, 99, 3, 98, 91, 3,
	105, 106, 96, 94, 107, 95, 3, 97, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 111, 104,
	92, 88, 93, 102, 110, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 113, 3, 114, 90, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 108, 89, 109, 101,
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
	82, 83, 84, 85, 86, 87, 103,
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
//line grammar.y:310
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.Trace("start")
			lex.script = yyDollar[1].script
		}
	case 2:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:319
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = yyDollar[1].script
		}
	case 3:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:324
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
//line grammar.y:336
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
//line grammar.y:346
		{
			// This code will almost never be used as by default we
			// load up a whole bunch of globals prior to this.
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = &Script{
				yy:     yyDollar[1],
				States: yyDollar[1].states,
				lexer:  yylex.(*yyLex),
			}
		}
	case 6:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:360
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
//line grammar.y:374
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
//line grammar.y:393
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:398
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:406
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
//line grammar.y:415
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:423
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			if _, ok := lex.aliases[yyDollar[2].sval]; ok {
				yyDollar[2].Errorf("%s already aliased", yyDollar[2].sval)
			}
			lex.aliases[yyDollar[2].sval] = yyDollar[4].sval
			yyVAL.node = &EmptyStatement{yy: yyDollar[1]}
		}
	case 13:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:432
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].function.Inlined = true
			yyVAL.node = yyDollar[2].function
		}
	case 14:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:438
		{
			yyVAL.node = nil
		}
	case 15:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:442
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].statement
		}
	case 16:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:447
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 17:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:452
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &AStatement{yy: yyDollar[1], Node: yyDollar[1].enum}
		}
	case 18:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:457
		{
			setScope(&yyVAL, yylex, yyDollar)
			if src := yyDollar[3].Lookup(yyDollar[3].sval); src != nil {
				src.NoSideEffect = true
			} else {
				yyDollar[3].Errorf("$noSideEffect: unknown identifier %s", yyDollar[3].sval)
			}
			yyVAL.node = nil
		}
	case 19:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:467
		{
			setScope(&yyVAL, yylex, yyDollar)
			if src := yyDollar[3].Lookup(yyDollar[3].sval); src != nil {
				src.Referenced = true
			} else {
				yyDollar[3].Errorf("$reference: unknown identifier %s", yyDollar[3].sval)
			}
			yyVAL.node = nil
		}
	case 20:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:477
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 21:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:488
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = &Variable{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}
		}
	case 22:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:500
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
	case 23:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:514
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
	case 24:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:538
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].variable.Type,
				Name: yyDollar[1].variable.Name,
			}
			yyDollar[1].addIdentifier(yyDollar[1].variable.Type, yyDollar[1].variable.Name, yyVAL.variabledecl)
		}
	case 25:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:548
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
	case 26:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:567
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 27:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:571
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:575
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 29:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:579
		{
			setScope(&yyVAL, yylex, yyDollar)
			if yyDollar[3].ival == 0 {
				yyVAL.sval = string([]byte{0})
			} else {
				var buf [64]byte
				i := len(buf)
				n := yyDollar[3].ival
				for n != 0 {
					i--
					buf[i] = byte(n & 0xff)
					n >>= 8
				}
				yyVAL.sval = string(buf[i:])
			}
		}
	case 30:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:599
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 31:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:604
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 32:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:609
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
	case 33:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:652
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 34:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:660
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 35:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:665
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 36:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:673
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 37:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:678
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 38:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:683
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:691
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:696
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:702
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:708
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:713
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 44:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:718
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 45:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:723
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 46:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:728
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = MAP
		}
	case 47:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:736
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 48:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:742
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 49:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:752
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 50:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:759
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 51:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:766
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
	case 52:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:790
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 53:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:794
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 54:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:798
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 55:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:802
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 56:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:810
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 57:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:815
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 58:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:820
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 59:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:825
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 60:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:831
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 61:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:837
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 62:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:846
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 63:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:854
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 64:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:865
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 65:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:873
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 66:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:881
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 67:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:892
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 68:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:900
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 69:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:911
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.state = &State{
				yy:     yyDollar[1],
				Name:   "default",
				Events: yyDollar[3].events,
			}
			yyVAL.state.add()
		}
	case 70:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:924
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.state = &State{
				yy:     yyDollar[1],
				Name:   yyDollar[2].sval,
				Events: yyDollar[4].events,
			}
			yyVAL.state.add()
		}
	case 71:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:937
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 72:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:945
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 73:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:954
		{
			yyVAL.event = yyDollar[1].event
		}
	case 74:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:958
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 75:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:966
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.event = &Event{
				yy:   yyDollar[1],
				Name: yyDollar[1].sval,
				Body: yyDollar[5].block,
			}
		}
	case 76:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:975
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.event = &Event{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[4].function.Parameters,
				Body:       yyDollar[6].block,
			}
		}
	case 77:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:989
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 78:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:994
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			if yyDollar[3].statementlist == nil {
				// I don't think this is possible
				panic(fmt.Sprintf("%s:%d: I am nil", yyVAL.file, yyVAL.line))
			}
			yyVAL.block = yyDollar[1].newBlock(yyDollar[3].statementlist.Statements)
		}
	case 79:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1006
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 80:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1016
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
				// I don't think this is possible
				yyDollar[1].Errorf("expecting a statement")
			}
		}
	case 81:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1032
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statementlist = yyDollar[1].statementlist
			switch t := yyDollar[2].anything.(type) {
			case *StatementList:
				// I don't think this is possible
				yyDollar[1].statementlist.Statements = append(yyDollar[1].statementlist.Statements, t.Statements...)
			case Statement:
				yyDollar[1].statementlist.Statements = append(yyDollar[1].statementlist.Statements, t)
			default:
				// I don't think this is possible
				yyDollar[1].Errorf("expecting a statement")
			}
		}
	case 82:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1050
		{
			setScope(&yyVAL, yylex, yyDollar)
			if s, ok := yyDollar[1].anything.(Statement); ok {
				yyVAL.statement = s
				break
			}
			// I do not believe this is possible.
			yyVAL.statement = &EmptyStatement{yy: yyDollar[1]}
			yyDollar[1].Errorf("must be a single statement")
		}
	case 83:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1063
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 84:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1068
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
	case 85:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1080
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 86:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1088
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 87:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1096
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 88:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1104
		{
			setScope(&yyVAL, yylex, yyDollar)
			n := &Label{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
			yyVAL.anything = n
			yyDollar[1].addIdentifier(0, yyDollar[2].sval, n)
		}
	case 89:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1114
		{
			setScope(&yyVAL, yylex, yyDollar)
			n := &Label{
				yy:   yyDollar[1],
				Name: yyDollar[1].sval,
			}
			yyVAL.anything = n
			yyDollar[1].addIdentifier(0, yyDollar[1].sval, n)
		}
	case 90:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1124
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 91:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1132
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 92:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1139
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 93:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1146
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 94:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1153
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Continue{
				yy: yyDollar[1],
			}
		}
	case 95:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1160
		{
			setScope(&yyVAL, yylex, yyDollar)
			if src := yyDollar[3].Lookup(yyDollar[3].sval); src != nil {
				src.Referenced = true
			} else {
				yyDollar[3].Errorf("$reference: unknown identifier %s", yyDollar[3].sval)
			}
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 96:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1170
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 97:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1175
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
	case 98:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1189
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
	case 99:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1202
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 100:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1207
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
				Body: yyDollar[3].block,
			}
		}
	case 101:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1216
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
				Body: yyDollar[3].block,
				Else: yyDollar[5].statement,
			}
		}
	case 102:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1226
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 103:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1235
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
				Else: yyDollar[7].statement,
			}
		}
	case 104:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:1245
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
	case 105:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1260
		{
			setScope(&yyVAL, yylex, yyDollar)
			// This is the Go synonym for while (TRUE)
			yyVAL.anything = &While{
				yy:   yyDollar[1],
				Expr: True,
				Body: yyDollar[4].statement,
			}
		}
	case 106:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1270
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
	case 107:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1283
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Do{
				yy:   yyDollar[1],
				Expr: yyDollar[5].expression,
				Body: yyDollar[2].statement,
			}
		}
	case 108:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1292
		{
			setScope(&yyVAL, yylex, yyDollar)
			// This probably should be in the optimizer.
			if isFalse(yyDollar[3].expression) {
				yyDollar[5].statement = &EmptyStatement{yy: yyDollar[3]}
			}
			yyVAL.anything = &While{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 109:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1305
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 110:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1310
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 111:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1316
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 112:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1326
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 113:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1331
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 114:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1336
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 115:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1344
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 116:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1352
		{
			setScope(&yyVAL, yylex, yyDollar)
			cases := append([]*Case{yyDollar[1].switchcase}, yyDollar[2].switcher.Cases...)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: cases,
			}
		}
	case 117:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1364
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Exprs:      yyDollar[3].exprlist.Exprs,
				Statements: yyDollar[5].statementlist,
			}
		}
	case 118:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1373
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 121:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1389
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 122:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1397
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 123:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1406
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := constEval(yyDollar[3].expression)
			if v == nil {
				yyDollar[3].Errorf("consts must be constants: %T", yyDollar[3].expression)
				v = yyDollar[3].expression
			}
			yyVAL.statement = yyDollar[1].newConst(yyDollar[1].sval, v)
		}
	case 124:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1416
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
	case 125:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1433
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 126:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1441
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 127:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1450
		{
			setScope(&yyVAL, yylex, yyDollar)
			var s []*Const
			for i, n := range yyDollar[5].strings {
				s = append(s, yyDollar[5].newConst(n, &IntConstant{yy: yyDollar[5], Val: int32(i)}))
			}
			yyVAL.enum = &Enum{yy: yyDollar[1], Enums: s}
		}
	case 128:
		yyDollar = yyS[yypt-11 : yypt+1]
//line grammar.y:1459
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
	case 129:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1480
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 130:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1487
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 131:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1494
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = true
		}
	case 132:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1506
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 133:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1514
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 134:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1522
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
	case 135:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1535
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
	case 136:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1557
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}

			yyDollar[1].addIdentifier(yyDollar[1].keyword, yyDollar[2].sval, yyVAL.variabledecl)
		}
	case 137:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1568
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 138:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1578
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = &Map{yy: yyVAL}
		}
	case 139:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1585
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = yyDollar[1].exprmap
		}
	case 140:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1592
		{
			setScope(&yyVAL, yylex, yyDollar)
			me := &MapEntry{
				yy:    yyDollar[1],
				Key:   yyDollar[1].expression,
				Value: yyDollar[3].expression,
			}
			yyVAL.exprmap = &Map{yy: yyDollar[1], Map: []Expression{me}}
		}
	case 141:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1602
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
	case 142:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1616
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 143:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1623
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 144:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1631
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 145:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1636
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 146:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1645
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 147:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1653
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[4].expression,
			}
		}
	case 148:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1662
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  &IntConstant{yy: yyDollar[1], Val: -1},
			}
		}
	case 149:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1671
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: &IntConstant{yy: yyDollar[1], Val: 0},
				Stop:  yyDollar[3].expression,
			}
		}
	case 150:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1683
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataAvailable",
			}
		}
	case 151:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1691
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataCountKeys",
			}
		}
	case 152:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1699
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 153:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1708
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, End64K},
			}
		}
	case 154:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1717
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{ZeroInt, End64K},
			}
		}
	case 155:
		yyDollar = yyS[yypt-10 : yypt+1]
//line grammar.y:1726
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, yyDollar[9].expression},
			}
		}
	case 156:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1735
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, End64K},
			}
		}
	case 157:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1744
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, ZeroInt, End64K},
			}
		}
	case 158:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1753
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataRead",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 159:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1762
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataReadProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[5].expression},
			}
		}
	case 160:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1771
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWrite",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[6].expression},
			}
		}
	case 161:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1780
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWriteProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[8].expression, yyDollar[5].expression},
			}
		}
	case 162:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1789
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataReset",
			}
		}
	case 163:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1797
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDelete",
				Parameters: []Expression{yyDollar[5].expression},
			}
		}
	case 164:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1806
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDeleteProtected",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 167:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1820
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkList(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyDollar[2].slice.Value = yyDollar[4].expression
			yyVAL.expression = yyDollar[2].slice
		}
	case 168:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1829
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    '=',
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 169:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1839
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(ADD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 170:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1849
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(SUB_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 171:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1859
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MUL_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 172:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1869
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(DIV_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 173:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1879
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MOD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 174:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1889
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
	case 175:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1904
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
	case 176:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1919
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
	case 177:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1934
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
	case 178:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1949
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
	case 179:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1964
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 180:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1969
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 181:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1974
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 182:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1979
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 183:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1984
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 184:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1989
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 185:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1994
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 186:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1999
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 187:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2004
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 188:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2009
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 189:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2014
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 190:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2019
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 191:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2024
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 192:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2029
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 193:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2034
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 194:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2039
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 195:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2044
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 196:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2049
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 197:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2057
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
	case 198:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2073
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '!',
				Right: yyDollar[2].expression,
			}
		}
	case 199:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2082
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '~',
				Right: yyDollar[2].expression,
			}
		}
	case 200:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2091
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 201:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2096
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(INC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 202:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2105
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(DEC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 203:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2114
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 204:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2119
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 205:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2124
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
	case 206:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2136
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 207:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2146
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 208:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2155
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 209:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2164
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 210:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:2173
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[5].expression,
			}
		}
	case 211:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2182
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[1].keyword,
				Value: yyDollar[3].expression,
			}
		}
	case 212:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2194
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 213:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2199
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 214:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2204
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 215:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2209
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].dict
		}
	case 216:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2214
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 217:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2219
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 218:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2228
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 219:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2237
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
	case 220:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2249
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "__mapExists",
				Parameters: []Expression{yyDollar[2].newLValue(yyDollar[2].sval), yyDollar[4].expression},
			}
		}
	case 221:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2258
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 222:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2267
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
	case 223:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2278
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 224:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2286
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].Errorf("print is an internal LL function")
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "print",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 225:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2296
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 226:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2304
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.vector = &Vector{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
			}
		}
	case 227:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:2317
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
	case 228:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2331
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
	case 229:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2348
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
	case 230:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2367
		{
			setScope(&yyVAL, yylex, yyDollar)
			if c := yyDollar[1].lookupConst(yyDollar[1].sval); c != nil {
				yyVAL.expression = c
			} else {
				yyVAL.expression = yyDollar[1].newLValue(yyDollar[1].sval)
			}
		}
	case 231:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2376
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
	case 232:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2412
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 233:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2421
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 234:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2427
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
