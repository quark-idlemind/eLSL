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
	rrange        *Range
	eventdecl     *EventDecl
}

const INTEGER = 57346
const FLOAT = 57347
const STRING = 57348
const LLKEY = 57349
const VECTOR = 57350
const QUATERNION = 57351
const LIST = 57352
const CAP = 57353
const DATA = 57354
const DELETE = 57355
const FIND = 57356
const KEYS = 57357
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
const CHAR = 57375
const INTEGER_CONSTANT = 57376
const INTEGER_TRUE = 57377
const INTEGER_FALSE = 57378
const LINE = 57379
const FP_CONSTANT = 57380
const STRING_CONSTANT = 57381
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
const CONTINUE = 57415
const ENUM = 57416
const VOID = 57417
const EVENT_DECL = 57418
const PRINT = 57419
const GETPRIMS = 57420
const NOSIDEEFFECT = 57421
const REFERENCE = 57422
const RANGE = 57423
const REVRANGE = 57424
const PERIOD = 57425
const TOUCH_INVALID_VECTOR = 57426
const TOUCH_INVALID_TEXCOORD = 57427
const LOWER_THAN_IF_ELSE = 57428
const LOWER_THAN_IF = 57429
const LOWER_THAN_ELSE = 57430
const INITIALIZER = 57431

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
	"RANGE",
	"REVRANGE",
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
	-1, 249,
	105, 140,
	-2, 142,
	-1, 388,
	110, 121,
	-2, 78,
	-1, 392,
	67, 78,
	68, 78,
	69, 78,
	109, 78,
	-2, 207,
	-1, 496,
	67, 78,
	68, 78,
	69, 78,
	109, 78,
	-2, 124,
	-1, 512,
	67, 78,
	68, 78,
	69, 78,
	109, 78,
	-2, 123,
}

const yyNprod = 234
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 2668

var yyAct = [...]int{

	110, 247, 396, 270, 175, 97, 113, 85, 387, 269,
	130, 290, 142, 147, 413, 44, 167, 61, 363, 195,
	192, 265, 265, 53, 376, 176, 377, 203, 204, 206,
	205, 217, 218, 219, 220, 374, 495, 475, 57, 246,
	513, 442, 295, 158, 164, 410, 37, 153, 377, 154,
	148, 149, 72, 194, 150, 151, 152, 339, 71, 70,
	338, 37, 83, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 94, 98, 45, 193, 476, 194, 420,
	421, 364, 191, 162, 195, 383, 58, 161, 382, 96,
	45, 51, 177, 345, 141, 174, 416, 415, 179, 185,
	417, 193, 182, 525, 52, 55, 196, 56, 170, 195,
	143, 181, 346, 411, 370, 241, 56, 111, 250, 353,
	238, 239, 240, 408, 253, 254, 255, 256, 283, 236,
	280, 144, 259, 30, 31, 32, 33, 34, 35, 36,
	514, 45, 111, 432, 268, 271, 430, 30, 31, 32,
	33, 34, 35, 36, 427, 425, 414, 412, 385, 381,
	244, 111, 45, 379, 378, 372, 292, 279, 272, 37,
	37, 171, 257, 258, 157, 156, 462, 455, 454, 289,
	400, 250, 30, 31, 32, 33, 34, 35, 36, 277,
	273, 286, 267, 288, 271, 266, 304, 264, 263, 294,
	296, 262, 261, 302, 308, 309, 310, 311, 312, 313,
	314, 315, 316, 317, 318, 319, 320, 321, 322, 323,
	324, 325, 326, 327, 328, 329, 330, 331, 332, 333,
	334, 335, 336, 337, 248, 504, 366, 201, 186, 95,
	93, 90, 88, 341, 344, 55, 250, 243, 66, 348,
	293, 351, 59, 342, 50, 49, 441, 340, 163, 28,
	436, 429, 393, 271, 371, 28, 359, 300, 361, 43,
	46, 28, 356, 349, 299, 298, 30, 31, 32, 33,
	34, 35, 36, 60, 63, 285, 65, 297, 67, 282,
	276, 369, 373, 275, 367, 375, 274, 368, 235, 200,
	199, 69, 380, 198, 89, 81, 384, 91, 74, 75,
	80, 507, 165, 27, 86, 84, 211, 212, 213, 27,
	37, 92, 76, 467, 456, 27, 209, 210, 211, 212,
	213, 104, 155, 402, 301, 178, 80, 82, 80, 73,
	390, 397, 398, 78, 194, 389, 30, 31, 32, 33,
	34, 35, 36, 347, 173, 80, 104, 477, 391, 365,
	187, 189, 190, 423, 407, 271, 406, 464, 424, 233,
	234, 463, 447, 404, 245, 104, 87, 433, 428, 180,
	249, 63, 426, 394, 438, 121, 245, 245, 111, 434,
	79, 399, 431, 20, 452, 389, 169, 443, 405, 37,
	159, 457, 437, 459, 284, 40, 153, 169, 154, 460,
	121, 444, 446, 404, 172, 152, 465, 42, 466, 183,
	468, 62, 469, 160, 37, 360, 188, 358, 281, 121,
	461, 449, 450, 357, 63, 453, 111, 111, 291, 354,
	111, 458, 350, 471, 260, 271, 111, 68, 64, 166,
	445, 21, 478, 303, 474, 480, 481, 9, 4, 482,
	307, 54, 13, 271, 48, 39, 118, 14, 489, 5,
	47, 493, 356, 14, 38, 1, 138, 98, 112, 168,
	271, 496, 129, 389, 494, 497, 505, 169, 506, 499,
	388, 15, 237, 508, 41, 169, 7, 98, 185, 511,
	2, 512, 516, 3, 518, 139, 6, 140, 522, 145,
	313, 524, 219, 220, 185, 8, 515, 498, 517, 22,
	111, 530, 111, 146, 203, 204, 206, 205, 119, 533,
	219, 220, 313, 206, 205, 120, 77, 219, 220, 16,
	111, 111, 287, 532, 0, 534, 0, 209, 210, 211,
	212, 213, 537, 0, 526, 260, 0, 111, 0, 111,
	215, 216, 214, 207, 208, 209, 210, 211, 212, 213,
	207, 208, 209, 210, 211, 212, 213, 203, 204, 206,
	205, 217, 218, 219, 220, 203, 204, 206, 205, 0,
	169, 219, 220, 169, 30, 31, 32, 33, 34, 35,
	36, 0, 104, 0, 0, 245, 0, 0, 0, 0,
	0, 0, 409, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 214, 207, 208, 209, 210, 211, 212,
	213, 419, 0, 63, 0, 0, 435, 0, 418, 0,
	0, 0, 203, 204, 206, 205, 217, 218, 219, 220,
	104, 104, 0, 0, 104, 0, 121, 0, 0, 0,
	104, 0, 0, 0, 30, 31, 32, 33, 34, 35,
	36, 132, 136, 137, 135, 134, 0, 0, 215, 216,
	214, 207, 208, 209, 210, 211, 212, 213, 133, 37,
	153, 0, 154, 148, 149, 0, 0, 150, 151, 152,
	383, 127, 128, 382, 121, 121, 0, 0, 121, 0,
	0, 0, 0, 0, 121, 233, 234, 223, 224, 225,
	226, 227, 221, 229, 228, 230, 231, 232, 0, 0,
	0, 435, 0, 0, 104, 0, 104, 141, 0, 0,
	203, 204, 206, 205, 217, 218, 219, 220, 0, 0,
	0, 0, 0, 143, 104, 104, 123, 0, 0, 0,
	126, 124, 125, 222, 0, 0, 131, 0, 0, 0,
	0, 104, 0, 104, 144, 439, 215, 216, 214, 207,
	208, 209, 210, 211, 212, 213, 0, 0, 121, 0,
	121, 0, 0, 30, 31, 32, 33, 34, 35, 36,
	0, 490, 0, 0, 0, 0, 0, 0, 121, 121,
	0, 233, 234, 223, 224, 225, 226, 227, 37, 229,
	228, 230, 231, 232, 0, 121, 0, 121, 30, 31,
	32, 33, 34, 35, 36, 132, 136, 137, 135, 134,
	101, 0, 102, 105, 0, 0, 0, 106, 122, 100,
	0, 0, 133, 37, 153, 0, 154, 148, 149, 222,
	0, 150, 151, 152, 29, 127, 128, 23, 0, 0,
	203, 204, 206, 205, 217, 218, 219, 220, 0, 0,
	0, 0, 0, 0, 0, 0, 114, 0, 115, 116,
	117, 0, 0, 0, 0, 0, 107, 108, 0, 0,
	0, 141, 0, 0, 109, 0, 215, 216, 214, 207,
	208, 209, 210, 211, 212, 213, 0, 143, 0, 0,
	123, 0, 0, 0, 126, 124, 125, 0, 0, 99,
	131, 473, 0, 0, 184, 103, 0, 0, 144, 30,
	31, 32, 33, 34, 35, 36, 132, 136, 137, 135,
	134, 101, 0, 102, 105, 0, 0, 0, 106, 122,
	100, 0, 0, 133, 37, 153, 0, 154, 148, 149,
	0, 0, 150, 151, 152, 0, 127, 128, 0, 0,
	0, 203, 204, 206, 205, 217, 218, 219, 220, 0,
	0, 0, 0, 0, 0, 0, 0, 114, 0, 115,
	116, 117, 0, 0, 0, 0, 0, 107, 108, 0,
	0, 0, 141, 0, 0, 109, 0, 215, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 0, 143, 0,
	0, 123, 0, 0, 0, 126, 124, 125, 0, 0,
	99, 131, 440, 0, 0, 0, 103, 0, 0, 144,
	30, 31, 32, 33, 34, 35, 36, 132, 136, 137,
	135, 134, 101, 0, 102, 105, 0, 0, 0, 106,
	122, 100, 0, 0, 133, 37, 153, 0, 154, 148,
	149, 0, 0, 150, 151, 152, 0, 127, 128, 0,
	0, 203, 204, 206, 205, 217, 218, 219, 220, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 114, 0,
	115, 116, 117, 0, 0, 0, 0, 0, 107, 108,
	0, 0, 0, 141, 0, 0, 109, 215, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 0, 0, 143,
	0, 0, 123, 0, 0, 0, 126, 124, 125, 0,
	472, 99, 131, 0, 0, 0, 0, 103, 0, 0,
	451, 30, 31, 32, 33, 34, 35, 36, 132, 136,
	137, 135, 134, 0, 0, 0, 0, 203, 204, 206,
	205, 0, 0, 219, 220, 133, 37, 153, 0, 154,
	148, 149, 0, 0, 150, 151, 152, 0, 127, 128,
	0, 0, 30, 31, 32, 33, 34, 35, 36, 132,
	136, 137, 135, 134, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 133, 37, 153, 0,
	154, 148, 149, 0, 141, 150, 151, 152, 0, 127,
	128, 0, 203, 204, 206, 205, 217, 218, 219, 220,
	143, 0, 0, 123, 0, 0, 0, 126, 124, 125,
	0, 0, 0, 131, 0, 0, 0, 0, 0, 305,
	0, 144, 0, 0, 0, 141, 0, 0, 215, 216,
	214, 207, 208, 209, 210, 211, 212, 213, 0, 0,
	0, 143, 0, 0, 123, 527, 528, 0, 126, 124,
	125, 0, 0, 0, 131, 343, 0, 0, 0, 0,
	0, 0, 144, 30, 31, 32, 33, 34, 35, 36,
	132, 136, 137, 135, 134, 0, 0, 203, 204, 206,
	205, 0, 0, 219, 220, 0, 0, 133, 37, 153,
	0, 154, 148, 149, 0, 0, 150, 151, 152, 0,
	127, 128, 0, 0, 30, 31, 32, 33, 34, 35,
	36, 132, 136, 137, 135, 134, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 0, 0, 133, 37,
	153, 0, 154, 148, 149, 0, 141, 150, 151, 152,
	0, 127, 128, 0, 203, 204, 206, 205, 217, 218,
	219, 220, 143, 0, 0, 123, 0, 0, 0, 126,
	124, 125, 0, 0, 197, 131, 0, 0, 0, 0,
	0, 0, 0, 144, 0, 0, 0, 141, 0, 0,
	215, 216, 214, 207, 208, 209, 210, 211, 212, 213,
	0, 0, 0, 143, 0, 0, 123, 521, 520, 0,
	126, 124, 125, 0, 0, 0, 131, 0, 0, 0,
	0, 0, 0, 0, 144, 30, 31, 32, 33, 34,
	35, 36, 132, 355, 137, 135, 134, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 133,
	37, 153, 0, 154, 148, 149, 0, 0, 150, 151,
	152, 0, 127, 128, 0, 0, 30, 31, 32, 33,
	34, 35, 36, 132, 136, 137, 135, 134, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	133, 37, 153, 0, 154, 148, 252, 0, 141, 150,
	251, 152, 0, 127, 128, 0, 203, 204, 206, 205,
	217, 218, 219, 220, 143, 0, 0, 123, 0, 0,
	0, 126, 124, 125, 0, 0, 0, 131, 0, 0,
	0, 0, 0, 0, 0, 144, 0, 0, 0, 141,
	0, 0, 215, 216, 214, 207, 208, 209, 210, 211,
	212, 213, 0, 0, 0, 143, 0, 0, 123, 502,
	503, 0, 126, 124, 125, 0, 0, 0, 131, 0,
	0, 0, 0, 0, 0, 0, 144, 30, 31, 32,
	33, 34, 35, 36, 132, 136, 137, 135, 134, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 133, 37, 153, 0, 154, 148, 149, 0, 0,
	150, 151, 152, 0, 127, 128, 0, 0, 30, 31,
	32, 33, 34, 35, 36, 132, 136, 137, 135, 134,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 133, 37, 153, 0, 154, 148, 149, 0,
	141, 150, 151, 152, 0, 127, 128, 203, 204, 206,
	205, 217, 218, 219, 220, 0, 143, 0, 0, 123,
	0, 0, 0, 126, 124, 125, 0, 0, 0, 242,
	0, 0, 0, 0, 0, 0, 0, 144, 0, 0,
	0, 141, 0, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 0, 0, 0, 0,
	500, 501, 0, 0, 126, 124, 125, 0, 0, 0,
	131, 0, 0, 0, 0, 0, 0, 0, 144, 203,
	204, 206, 205, 217, 218, 219, 220, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 203, 204,
	206, 205, 217, 218, 219, 220, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 215, 216, 214, 207, 208,
	209, 210, 211, 212, 213, 0, 0, 0, 0, 0,
	0, 0, 491, 492, 215, 216, 214, 207, 208, 209,
	210, 211, 212, 213, 0, 0, 0, 0, 0, 0,
	0, 488, 487, 203, 204, 206, 205, 217, 218, 219,
	220, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 203, 204, 206, 205, 217, 218, 219, 220,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	0, 0, 0, 0, 0, 0, 486, 485, 215, 216,
	214, 207, 208, 209, 210, 211, 212, 213, 0, 0,
	0, 0, 0, 0, 0, 395, 364, 203, 204, 206,
	205, 217, 218, 219, 220, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 203, 204, 206,
	205, 217, 218, 219, 220, 0, 0, 0, 0, 0,
	0, 0, 0, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 203, 204, 206, 205, 217, 218, 219,
	220, 0, 45, 215, 216, 214, 207, 509, 209, 210,
	211, 212, 213, 203, 204, 206, 205, 217, 218, 219,
	220, 510, 0, 0, 0, 0, 0, 0, 0, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 203,
	204, 206, 205, 217, 218, 219, 220, 470, 0, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 203,
	204, 206, 205, 217, 218, 219, 220, 364, 0, 0,
	0, 0, 0, 0, 0, 215, 216, 214, 207, 208,
	209, 210, 211, 212, 213, 203, 204, 206, 205, 217,
	218, 219, 220, 362, 0, 215, 216, 214, 207, 208,
	209, 210, 211, 212, 213, 0, 0, 0, 0, 0,
	0, 0, 536, 203, 204, 206, 205, 217, 218, 219,
	220, 215, 216, 214, 207, 208, 209, 210, 211, 212,
	213, 0, 0, 0, 0, 0, 0, 0, 535, 203,
	204, 206, 205, 217, 218, 219, 220, 0, 0, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	0, 0, 0, 0, 0, 0, 529, 203, 204, 206,
	205, 217, 218, 219, 220, 215, 216, 214, 207, 208,
	209, 210, 211, 212, 213, 0, 0, 0, 0, 0,
	0, 0, 523, 203, 204, 206, 205, 217, 218, 219,
	220, 0, 0, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 0, 0, 0, 0,
	519, 203, 204, 206, 205, 217, 218, 219, 220, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	0, 0, 0, 0, 0, 0, 484, 203, 204, 206,
	205, 217, 218, 219, 220, 0, 0, 215, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 0, 0, 0,
	0, 0, 0, 0, 483, 203, 204, 206, 205, 217,
	218, 219, 220, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 0, 0, 0, 0,
	448, 203, 204, 206, 205, 217, 218, 219, 220, 0,
	0, 215, 216, 214, 207, 208, 209, 210, 211, 212,
	213, 0, 0, 0, 0, 0, 0, 0, 422, 203,
	204, 206, 205, 217, 218, 219, 220, 215, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 0, 0, 0,
	0, 0, 0, 0, 403, 203, 204, 206, 205, 217,
	218, 219, 220, 0, 0, 215, 216, 214, 207, 208,
	209, 210, 211, 212, 213, 0, 0, 0, 0, 0,
	0, 0, 401, 203, 204, 206, 205, 217, 218, 219,
	220, 215, 216, 214, 207, 208, 209, 210, 211, 212,
	213, 0, 0, 0, 0, 0, 0, 0, 392, 203,
	204, 206, 205, 217, 218, 219, 220, 0, 0, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	0, 0, 0, 0, 0, 0, 352, 203, 204, 206,
	205, 217, 218, 219, 220, 215, 216, 214, 207, 208,
	209, 210, 211, 212, 213, 0, 0, 0, 0, 0,
	479, 203, 204, 206, 205, 217, 218, 219, 220, 0,
	0, 0, 0, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 0, 0, 386, 203,
	204, 206, 205, 217, 218, 219, 220, 215, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 0, 0, 0,
	0, 0, 306, 203, 204, 206, 205, 217, 218, 219,
	220, 0, 0, 0, 0, 215, 216, 214, 207, 208,
	209, 210, 211, 212, 213, 0, 0, 0, 0, 0,
	278, 203, 204, 206, 205, 217, 218, 219, 220, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	0, 0, 0, 0, 202, 203, 204, 206, 205, 217,
	218, 219, 220, 0, 0, 0, 0, 215, 216, 214,
	207, 531, 209, 210, 211, 212, 213, 0, 0, 0,
	0, 0, 0, 30, 31, 32, 33, 34, 35, 36,
	0, 215, 216, 214, 207, 208, 209, 210, 211, 212,
	213, 12, 0, 25, 0, 11, 10, 0, 37, 0,
	20, 30, 31, 32, 33, 34, 35, 36, 0, 19,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 12,
	0, 25, 0, 11, 10, 0, 37, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 19, 0, 0,
	0, 0, 0, 26, 29, 24, 0, 23, 17, 18,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 26, 29, 24, 0, 23, 17, 18,
}
var yyPact = [...]int{

	2559, -1000, -1000, -1000, 362, -1000, 2587, 401, -1000, -1000,
	32, 370, 789, -1000, -1000, -1000, -1000, 149, 148, -1000,
	-18, -1, -19, 146, 370, 370, -1000, 370, 142, 370,
	-1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	-1000, 401, 370, -34, -1000, -52, 250, -1000, 139, 370,
	370, 291, -1000, 200, 248, -1000, 370, -1000, -1000, 275,
	136, 199, 135, 218, 134, -1000, -1000, 133, -1000, -20,
	-1000, -1000, 935, 370, 68, 67, -67, 291, -1000, 370,
	-1000, -1000, 1350, 342, 8, 64, 385, 315, -1000, -1000,
	-88, 1350, 246, -88, 272, -1000, 291, 824, -1000, -1000,
	132, 395, 370, 370, -30, 1309, 198, 195, 194, 131,
	2429, 674, 193, 53, 1613, 141, 935, 128, -1000, -1000,
	-1000, 140, 370, 1502, 1350, 1350, 1350, 370, 370, -1000,
	-1000, 1350, 96, 95, 92, 91, -92, 89, -1000, -1000,
	-1000, 86, -1000, 1350, 1350, -1000, -1000, -95, 84, -1000,
	-1000, -1000, -1000, -1000, -1000, 191, 188, 185, -1000, -1000,
	-1000, 83, 2405, -5, 770, 75, -1000, 60, 22, 370,
	-1000, 184, 20, 375, 178, 370, -1000, 2481, 1350, 370,
	-1000, 59, 143, -68, -1000, -1000, 376, 182, 170, 169,
	162, -1000, 245, 1350, 370, 1157, 2377, -1000, -1000, -1000,
	-1000, 370, -1000, 1350, 1350, 1350, 1350, 1350, 1350, 1350,
	1350, 1350, 1350, 1350, 1350, 1350, 1350, 1350, 1350, 1350,
	1350, 1350, 1350, 1350, 1350, 1350, 1350, 1350, 1350, 1350,
	1350, 1350, 1350, -1000, -1000, -1000, -1000, -49, -1000, -1000,
	-1000, 1863, 1350, 1198, 4, 261, 287, -1000, 1350, 8,
	1350, -1000, -1000, 219, -1000, -1000, -1000, -1000, -1000, 2299,
	12, 427, 1461, 421, 415, 1350, 413, 1350, 1955, -97,
	-1000, 1929, -1000, 325, -1000, -1000, -1000, 129, -1000, -1000,
	590, -1000, -1000, 275, 6, 159, 58, -78, -1000, 2481,
	-88, -65, -1000, -1000, 57, -1000, 56, -1000, -1000, -1000,
	-1000, 1350, 52, -1000, 588, 1350, -1000, 51, 477, 477,
	452, 452, 452, 452, 219, 219, -1000, -1000, -1000, 1273,
	1123, 531, 470, 470, 231, 231, 2353, 2481, 2481, 2481,
	2481, 2481, 2481, 2481, 2481, 2481, 2481, 2481, -1000, 1350,
	295, 2271, 157, 935, 1808, 260, 370, 74, 2245, -1000,
	244, 2217, -95, 17, 50, -93, 49, -11, -8, 523,
	-28, 2191, 1350, -1000, 1350, 48, -34, 47, -1000, -1000,
	275, -1000, 156, 39, 370, 36, 1350, 370, -1000, 155,
	2481, -95, -1000, 660, 927, 151, -1000, -69, -1000, 341,
	2163, 935, 1046, 1350, -1000, 935, -1000, 72, 71, 235,
	1350, 935, 1350, -1000, -1000, 328, -1000, -1000, 1350, -5,
	70, 333, -1000, -1000, -1000, 1350, -1000, 1350, 234, 1350,
	-1000, 1350, -1000, 1909, -1000, -1000, -1000, -34, -1000, -1000,
	-1000, -1000, -1000, 1037, -1000, -87, -1000, -1000, 816, -1000,
	-1000, -1000, -1000, -1000, 1350, -75, -1000, -1000, -32, -1000,
	294, 1157, 2325, -1000, 1350, 1350, 260, 2137, -1000, 2481,
	2109, -1000, 1350, -1000, -1000, 1789, 1734, 1350, 686, 1715,
	1350, -1000, 370, -1000, -76, 935, -1000, 935, -27, 1350,
	1643, 1492, -1000, 130, -1000, 1350, -1000, 1350, -1000, 2481,
	222, -1000, 1350, 1883, -88, 935, 935, -70, -1000, 33,
	-34, 1350, -34, 1350, -1000, 2083, 1340, 1350, 2055, 1654,
	1350, -4, 935, -1000, 935, -1000, 1188, -1000, 2029, -1000,
	1350, -1000, 2481, -1000, 2457, -1000, -1000, -34, 1350, -34,
	2001, 1654, -1000, 1975, -1000, -1000, -34, -1000,
}
var yyPgo = [...]int{

	0, 1, 542, 17, 15, 539, 536, 343, 322, 535,
	12, 0, 44, 528, 10, 9, 3, 523, 16, 457,
	519, 515, 458, 509, 312, 507, 506, 505, 6, 503,
	500, 496, 494, 492, 466, 491, 39, 5, 405, 469,
	13, 23, 11, 7, 258, 490, 8, 482, 479, 451,
	478, 476, 20, 2, 475, 462, 461, 450, 421, 4,
	442,
}
var yyR1 = [...]int{

	0, 54, 30, 30, 29, 29, 22, 22, 26, 26,
	26, 26, 26, 26, 26, 26, 26, 26, 26, 26,
	26, 49, 21, 21, 56, 21, 40, 40, 40, 10,
	10, 10, 10, 10, 17, 17, 23, 23, 23, 24,
	24, 24, 24, 24, 24, 24, 55, 55, 19, 19,
	19, 43, 43, 43, 43, 20, 20, 20, 20, 20,
	20, 18, 18, 48, 39, 39, 38, 38, 31, 32,
	8, 8, 6, 6, 7, 7, 4, 4, 28, 37,
	37, 36, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 53, 53, 53, 53, 53, 33, 33,
	33, 46, 46, 45, 45, 57, 57, 34, 35, 3,
	3, 2, 2, 5, 5, 59, 59, 58, 42, 42,
	50, 50, 60, 50, 15, 15, 16, 16, 52, 52,
	52, 52, 9, 9, 9, 9, 9, 9, 9, 9,
	9, 9, 9, 9, 9, 9, 9, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 13,
	13, 13, 13, 13, 13, 13, 13, 13, 13, 47,
	47, 47, 47, 47, 14, 14, 14, 14, 14, 14,
	14, 14, 14, 14, 14, 14, 51, 27, 25, 12,
	12, 44, 41, 41,
}
var yyR2 = [...]int{

	0, 1, 1, 1, 2, 1, 1, 2, 1, 1,
	3, 2, 5, 2, 1, 1, 1, 1, 5, 5,
	1, 2, 2, 3, 0, 5, 1, 1, 1, 1,
	1, 2, 1, 4, 1, 2, 1, 2, 1, 1,
	1, 1, 1, 1, 1, 1, 6, 7, 2, 2,
	5, 2, 3, 4, 5, 4, 5, 4, 5, 6,
	5, 1, 3, 2, 1, 2, 1, 2, 4, 5,
	1, 2, 1, 2, 5, 6, 2, 4, 0, 1,
	2, 1, 1, 5, 3, 3, 3, 3, 2, 3,
	2, 2, 2, 2, 5, 2, 4, 2, 2, 3,
	5, 5, 7, 9, 4, 5, 7, 5, 1, 5,
	8, 4, 6, 5, 7, 9, 5, 7, 1, 1,
	1, 1, 2, 5, 4, 1, 1, 3, 7, 3,
	4, 1, 3, 7, 11, 0, 1, 0, 0, 3,
	2, 3, 0, 5, 0, 1, 1, 3, 3, 5,
	4, 4, 4, 4, 8, 6, 4, 10, 8, 6,
	4, 6, 6, 8, 4, 6, 8, 1, 1, 4,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 2,
	2, 2, 2, 2, 2, 1, 1, 3, 4, 4,
	4, 4, 6, 4, 1, 1, 1, 1, 2, 2,
	4, 4, 5, 2, 4, 1, 7, 9, 3, 1,
	3, 1, 2, 3,
}
var yyChk = [...]int{

	-1000, -54, -30, -29, -22, -39, -26, -31, -21, -19,
	27, 26, 22, -55, -34, -35, -5, 79, 80, 40,
	31, -49, -20, 78, 76, 24, 74, -24, -44, 75,
	4, 5, 6, 7, 8, 9, 10, 29, -39, -22,
	-38, -32, 16, -44, -4, 109, -44, -19, -49, 106,
	106, 109, 105, -41, -56, 106, 108, -4, 105, 106,
	-44, -3, -58, -44, -58, -44, 106, -44, -38, -44,
	-4, 110, -28, 89, -44, -44, -8, -6, -7, 99,
	-44, 105, 89, -28, -44, -43, 39, 101, 106, 105,
	106, 89, 103, 106, -28, 106, 109, -37, -1, 105,
	25, 16, 18, 111, -44, 19, 23, 72, 73, 80,
	-11, -12, -50, -28, 62, 64, 65, 66, -34, -13,
	-9, -24, 24, 96, 101, 102, 100, 41, 42, -47,
	-14, 106, 11, 28, 15, 14, 12, 13, -51, -27,
	-25, 77, -10, 93, 114, -23, -17, -40, 33, 34,
	37, 38, 39, 30, 32, -44, 107, 107, 110, -8,
	-7, -28, -11, -44, -12, -24, 107, -18, -48, -24,
	-41, 107, 29, 39, -28, -59, 113, -11, 89, -59,
	107, -18, -28, -8, 110, -1, 106, -44, 31, -44,
	-44, 112, -52, 106, 83, 114, -11, 105, 105, 105,
	105, 106, 105, 54, 55, 57, 56, 93, 94, 95,
	96, 97, 98, 99, 92, 90, 91, 58, 59, 60,
	61, 48, 89, 43, 44, 45, 46, 47, 50, 49,
	51, 52, 53, 41, 42, 105, -4, -33, 67, 68,
	69, -11, 106, 106, -12, -44, -36, -1, 106, -44,
	106, 38, 34, -11, -11, -11, -11, -12, -12, -11,
	-24, 106, 106, 106, 106, 114, 106, 106, -11, -15,
	-16, -11, -52, 106, 105, 105, 105, 106, 105, 107,
	108, -44, 105, 108, 29, 107, -18, -2, -3, -11,
	-42, -44, 107, 107, -18, 110, -40, 105, 105, 105,
	105, 89, -15, -44, -11, 112, 105, -44, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, 109, 106,
	-4, -11, -15, 107, -11, 89, 108, 66, -11, -41,
	-60, -11, 107, 107, 12, 12, -15, 12, 12, -11,
	12, -11, 108, 115, 108, 34, 107, -18, -18, -43,
	108, 105, 107, -59, 113, -59, 89, 113, 107, 107,
	-11, 107, 115, 112, -11, 107, 105, -46, -45, -28,
	-11, 63, 107, 105, -36, 107, -53, 81, 82, -12,
	106, 107, 89, 107, -52, -12, -10, -14, 106, -44,
	28, 96, 107, 107, 107, 108, 107, 108, 115, 108,
	107, 108, 107, -11, -16, 107, -4, 107, -43, 105,
	107, -3, 107, -11, -42, -44, 105, -52, -11, 115,
	115, 105, 110, -46, 70, -57, 71, 31, 107, -36,
	-36, 114, -11, -36, 106, 106, 89, -11, -36, -11,
	-11, -52, 106, 38, 34, -11, -11, 89, -11, -11,
	108, -4, 113, 115, -15, 112, 109, 63, -11, 105,
	-11, -11, -53, 107, 107, 108, 107, 108, 107, -11,
	115, 107, 108, -11, -42, 112, -37, -46, -36, -15,
	107, 108, 107, 108, 105, -11, -11, 89, -11, 94,
	108, -59, -37, 110, 107, -4, -11, -4, -11, 107,
	108, 107, -11, 107, -11, 107, -36, 107, 108, 107,
	-11, 94, -4, -11, -4, 107, 107, -4,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 64, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 0, 0, 20,
	0, 24, 0, 0, 0, 137, 137, 0, 0, 0,
	39, 40, 41, 42, 43, 44, 45, 231, 4, 7,
	65, 66, 0, 0, 11, 78, 0, 13, 0, 0,
	0, 0, 22, 0, 0, 78, 0, 48, 49, 0,
	0, 0, 0, 0, 0, 21, 78, 0, 67, 0,
	10, 76, 78, 0, 0, 0, 0, 70, 72, 0,
	78, 23, 0, 0, 232, 0, 0, 0, 78, 127,
	135, 0, 0, 135, 0, 78, 0, 78, 79, 82,
	0, 0, 0, 0, 229, 0, 0, 0, 0, 0,
	0, 217, 0, 0, 0, 0, 78, 0, 108, 167,
	168, 0, 0, 0, 0, 0, 0, 0, 0, 205,
	206, 0, 0, 0, 0, 0, 0, 0, 214, 215,
	216, 0, 225, 0, 144, 29, 30, 32, 0, 36,
	38, 34, 26, 27, 28, 0, 0, 0, 68, 71,
	73, 0, 0, 229, 217, 0, 57, 0, 61, 0,
	233, 0, 51, 0, 0, 0, 136, 129, 0, 138,
	55, 0, 0, 0, 77, 80, 0, 0, 0, 0,
	0, 88, 223, 144, 0, 0, 0, 90, 91, 92,
	93, 0, 95, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 218, 219, 97, 98, 0, 118, 119,
	120, 0, 0, 144, 0, 229, 0, 81, 0, -2,
	0, 34, 36, 199, 200, 201, 202, 203, 204, 0,
	0, 0, 144, 0, 0, 0, 0, 0, 0, 0,
	145, 146, 31, 0, 12, 18, 19, 0, 25, 60,
	0, 63, 50, 0, 52, 0, 0, 135, 131, 130,
	135, 0, 58, 56, 0, 69, 0, 84, 85, 86,
	87, 0, 0, 230, 0, 0, 89, 0, 181, 182,
	183, 184, 185, 186, 187, 188, 189, 190, 191, 192,
	193, 194, 195, 196, 197, 198, 0, 170, 171, 172,
	173, 174, 175, 176, 177, 178, 179, 180, 78, 0,
	99, 0, 0, 78, 146, 0, 0, 0, 0, 141,
	0, 0, 207, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 228, 0, 0, 0, 0, 62, 53,
	0, 46, 0, 0, 136, 0, 0, 138, 59, 0,
	169, 221, 148, 0, 0, 0, 96, 0, -2, 0,
	0, 78, -2, 0, 104, 78, 111, 0, 0, 0,
	0, 78, 0, 213, 208, 209, 210, 211, 0, 229,
	0, 0, 152, 153, 220, 0, 156, 0, 160, 0,
	164, 0, 224, 0, 147, 33, 74, 0, 54, 47,
	128, 132, 133, 0, 139, 0, 83, 222, 0, 150,
	151, 94, 109, 122, 144, 0, 125, 126, 0, 100,
	101, 144, 0, 105, 0, 0, 0, 0, 107, 143,
	0, 223, 144, 35, 37, 0, 0, 0, 0, 0,
	0, 75, 138, 149, 0, 78, 78, 78, 0, 144,
	0, 0, 112, 0, 212, 0, 155, 0, 159, 162,
	161, 165, 0, 0, 135, 78, -2, 0, 102, 0,
	0, 0, 0, 0, 106, 0, 0, 0, 0, 226,
	0, 0, -2, 110, 78, 113, 0, 116, 0, 154,
	0, 158, 163, 166, 0, 134, 103, 0, 0, 0,
	0, 227, 114, 0, 117, 157, 0, 115,
}
var yyTok1 = [...]int{

	1, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	113, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 101, 3, 100, 3, 99, 92, 3,
	106, 107, 97, 95, 108, 96, 3, 98, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 112, 105,
	93, 89, 94, 103, 111, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 114, 3, 115, 91, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 109, 90, 110, 102,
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
	82, 83, 84, 85, 86, 87, 88, 104,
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
//line grammar.y:308
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.Trace("start")
			lex.script = yyDollar[1].script
		}
	case 2:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:317
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = yyDollar[1].script
		}
	case 3:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:322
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
//line grammar.y:334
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
//line grammar.y:344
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
//line grammar.y:358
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
//line grammar.y:372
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
//line grammar.y:391
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:396
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:404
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
//line grammar.y:413
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:421
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Alias{yy: yyDollar[1], From: yyDollar[2].sval, To: yyDollar[4].sval}
		}
	case 13:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:426
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].function.Inlined = true
			yyVAL.node = yyDollar[2].function
		}
	case 14:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:432
		{
			yyVAL.node = nil
		}
	case 15:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:436
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].statement
		}
	case 16:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:441
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 17:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:446
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &AStatement{yy: yyDollar[1], Node: yyDollar[1].enum}
		}
	case 18:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:451
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &NoSideEffectDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 19:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:456
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &ReferenceDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 20:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:461
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 21:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:472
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
//line grammar.y:484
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
//line grammar.y:498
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
//line grammar.y:522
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
//line grammar.y:532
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
//line grammar.y:551
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 27:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:555
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:559
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 29:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:566
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 30:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:571
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 31:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:576
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Slice{
				yy:    yyDollar[1],
				LHS:   &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval},
				Start: yyDollar[2].slice.Start,
				Stop:  yyDollar[2].slice.Stop,
				Type:  STRING,
			}
		}
	case 32:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:587
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 33:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:592
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Return:     STRING,
				Name:       "$char",
				Parameters: []Expression{&IntConstant{yy: yyDollar[3], Val: yyDollar[3].ival}},
			}
		}
	case 34:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:605
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 35:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:610
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 36:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:618
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 37:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:623
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 38:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:628
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:636
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:641
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:647
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:653
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:658
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 44:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:663
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 45:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:668
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 46:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:676
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 47:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:682
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 48:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:692
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 49:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:699
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 50:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:706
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
	case 51:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:730
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 52:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:734
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 53:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:738
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 54:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:742
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 55:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:750
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 56:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:755
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 57:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:760
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 58:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:765
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 59:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:771
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 60:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:777
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 61:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:786
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 62:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:794
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 63:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:805
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 64:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:813
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 65:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:821
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 66:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:832
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 67:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:840
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 68:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:851
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.state = &State{
				yy:     yyDollar[1],
				Name:   "default",
				Events: yyDollar[3].events,
			}
			yyVAL.state.add()
		}
	case 69:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:864
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.state = &State{
				yy:     yyDollar[1],
				Name:   yyDollar[2].sval,
				Events: yyDollar[4].events,
			}
			yyVAL.state.add()
		}
	case 70:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:877
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 71:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:885
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 72:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:894
		{
			yyVAL.event = yyDollar[1].event
		}
	case 73:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:898
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 74:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:906
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.event = &Event{
				yy:   yyDollar[1],
				Name: yyDollar[1].sval,
				Body: yyDollar[5].block,
			}
		}
	case 75:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:915
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.event = &Event{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[4].function.Parameters,
				Body:       yyDollar[6].block,
			}
		}
	case 76:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:929
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 77:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:934
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			if yyDollar[3].statementlist == nil {
				// I don't think this is possible
				panic(fmt.Sprintf("%s:%d: I am nil", yyVAL.file, yyVAL.line))
			}
			yyVAL.block = yyDollar[1].newBlock(yyDollar[3].statementlist.Statements)
		}
	case 78:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:946
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 79:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:956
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
	case 80:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:972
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
	case 81:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:990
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
	case 82:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1003
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 83:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1008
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
	case 84:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1020
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 85:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1028
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 86:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1036
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 87:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1044
		{
			setScope(&yyVAL, yylex, yyDollar)
			n := &Label{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
			yyVAL.anything = n
			yyDollar[1].addIdentifier(0, yyDollar[2].sval, n)
		}
	case 88:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1054
		{
			setScope(&yyVAL, yylex, yyDollar)
			n := &Label{
				yy:   yyDollar[1],
				Name: yyDollar[1].sval,
			}
			yyVAL.anything = n
			yyDollar[1].addIdentifier(0, yyDollar[1].sval, n)
		}
	case 89:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1064
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 90:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1072
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 91:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1079
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 92:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1086
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 93:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1093
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Continue{
				yy: yyDollar[1],
			}
		}
	case 94:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1100
		{
			setScope(&yyVAL, yylex, yyDollar)
			if src := yyDollar[3].Lookup(yyDollar[3].sval); src != nil {
				src.Referenced = true
			} else {
				yyDollar[3].Errorf("$reference: unknown identifier %s", yyDollar[3].sval)
			}
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 95:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1110
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 96:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1115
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
	case 97:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1129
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
	case 98:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1142
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 99:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1147
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
				Body: yyDollar[3].block,
			}
		}
	case 100:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1156
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
				Body: yyDollar[3].block,
				Else: yyDollar[5].statement,
			}
		}
	case 101:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1166
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 102:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1175
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
				Else: yyDollar[7].statement,
			}
		}
	case 103:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:1185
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
	case 104:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1200
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &For{
				yy:    yyDollar[1],
				Expr2: True,
				Body:  yyDollar[4].statement,
			}
		}
	case 105:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1209
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &For{
				yy:    yyDollar[1],
				Expr2: yyDollar[3].expression,
				Body:  yyDollar[5].statement,
			}
		}
	case 106:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1218
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Do{
				yy:   yyDollar[1],
				Expr: yyDollar[5].expression,
				Body: yyDollar[2].statement,
			}
		}
	case 107:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1227
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &While{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 108:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1236
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 109:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1241
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 110:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1247
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 111:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1254
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].rrange.Target = yyDollar[2].expression.(*LValue)
			yyVAL.anything = yyDollar[4].rrange
		}
	case 112:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1260
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[6].rrange.I = yyDollar[2].expression.(*LValue)
			yyDollar[6].rrange.Target = yyDollar[4].expression.(*LValue)
			yyVAL.anything = yyDollar[6].rrange
		}
	case 113:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1270
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:   yyDollar[1],
				List: yyDollar[3].expression,
				Body: yyDollar[5].block,
			}
		}
	case 114:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1279
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:     yyDollar[1],
				List:   yyDollar[3].expression,
				Stride: yyDollar[5].expression,
				Body:   yyDollar[7].block,
			}
		}
	case 115:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:1289
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:     yyDollar[1],
				List:   yyDollar[3].expression,
				Stride: yyDollar[5].expression,
				Index:  yyDollar[7].expression,
				Body:   yyDollar[9].block,
			}
		}
	case 116:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1300
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:      yyDollar[1],
				List:    yyDollar[3].expression,
				Body:    yyDollar[5].block,
				Reverse: true,
			}
		}
	case 117:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1310
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:      yyDollar[1],
				List:    yyDollar[3].expression,
				Stride:  yyDollar[5].expression,
				Body:    yyDollar[7].block,
				Reverse: true,
			}
		}
	case 118:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1324
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 119:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1329
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 120:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1334
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 121:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1342
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 122:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1350
		{
			setScope(&yyVAL, yylex, yyDollar)
			cases := append([]*Case{yyDollar[1].switchcase}, yyDollar[2].switcher.Cases...)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: cases,
			}
		}
	case 123:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1362
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Exprs:      yyDollar[3].exprlist.Exprs,
				Statements: yyDollar[5].statementlist,
			}
		}
	case 124:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1371
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 127:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1387
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 128:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1395
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 129:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1404
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := constEval(yyDollar[3].expression)
			if v == nil {
				yyDollar[3].Errorf("consts must be constants: %T", yyDollar[3].expression)
				v = yyDollar[3].expression
			}
			yyVAL.statement = yyDollar[1].newConst(yyDollar[1].sval, v)
		}
	case 130:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1414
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
	case 131:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1431
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 132:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1439
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 133:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1448
		{
			setScope(&yyVAL, yylex, yyDollar)
			var s []*Const
			for i, n := range yyDollar[5].strings {
				s = append(s, yyDollar[5].newConst(n, &IntConstant{yy: yyDollar[5], Val: int32(i)}))
			}
			yyVAL.enum = &Enum{yy: yyDollar[1], Enums: s}
		}
	case 134:
		yyDollar = yyS[yypt-11 : yypt+1]
//line grammar.y:1457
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
	case 135:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1478
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 136:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1485
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 137:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1492
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = true
		}
	case 138:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1504
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 139:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1512
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 140:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1520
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
	case 141:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1533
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
	case 142:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1555
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}

			yyDollar[1].addIdentifier(yyDollar[1].keyword, yyDollar[2].sval, yyVAL.variabledecl)
		}
	case 143:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1566
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 144:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1576
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 145:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1583
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 146:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1591
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 147:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1596
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 148:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1605
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 149:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1613
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[4].expression,
			}
		}
	case 150:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1622
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  &IntConstant{yy: yyDollar[1], Val: -1},
			}
		}
	case 151:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1631
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: &IntConstant{yy: yyDollar[1], Val: 0},
				Stop:  yyDollar[3].expression,
			}
		}
	case 152:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1643
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataAvailable",
			}
		}
	case 153:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1651
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataCountKeys",
			}
		}
	case 154:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1659
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 155:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1668
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, End64K},
			}
		}
	case 156:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1677
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{ZeroInt, End64K},
			}
		}
	case 157:
		yyDollar = yyS[yypt-10 : yypt+1]
//line grammar.y:1686
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, yyDollar[9].expression},
			}
		}
	case 158:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1695
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, End64K},
			}
		}
	case 159:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1704
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, ZeroInt, End64K},
			}
		}
	case 160:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1713
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataRead",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 161:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1722
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataReadProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[5].expression},
			}
		}
	case 162:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1731
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWrite",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[6].expression},
			}
		}
	case 163:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1740
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWriteProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[8].expression, yyDollar[5].expression},
			}
		}
	case 164:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1749
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataReset",
			}
		}
	case 165:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1757
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDelete",
				Parameters: []Expression{yyDollar[5].expression},
			}
		}
	case 166:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1766
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDeleteProtected",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 169:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1780
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkList(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyDollar[2].slice.Value = yyDollar[4].expression
			yyVAL.expression = yyDollar[2].slice
		}
	case 170:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1789
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    '=',
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 171:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1799
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(ADD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 172:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1809
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(SUB_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 173:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1819
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MUL_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 174:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1829
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(DIV_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 175:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1839
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MOD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 176:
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
					Op:    KeyWord('&'),
					Left:  yyDollar[1].expression,
					Right: yyDollar[3].expression,
				},
			}
		}
	case 177:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1864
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
	case 178:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1879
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
	case 179:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1894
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
	case 180:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1909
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
	case 181:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1924
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 182:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1929
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 183:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1934
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 184:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1939
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 185:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1944
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 186:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1949
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 187:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1954
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 188:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1959
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 189:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1964
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 190:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1969
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 191:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1974
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 192:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1979
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 193:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1984
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 194:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1989
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 195:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1994
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 196:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1999
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 197:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2004
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 198:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2009
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 199:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2017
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
	case 200:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2033
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '!',
				Right: yyDollar[2].expression,
			}
		}
	case 201:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2042
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '~',
				Right: yyDollar[2].expression,
			}
		}
	case 202:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2051
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 203:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2056
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(INC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 204:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2065
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(DEC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 205:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2074
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 206:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2079
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 207:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2084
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
	case 208:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2096
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 209:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2106
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 210:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2115
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 211:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2124
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 212:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:2133
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[5].expression,
			}
		}
	case 213:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2142
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[1].keyword,
				Value: yyDollar[3].expression,
			}
		}
	case 214:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2154
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 215:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2159
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 216:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2164
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 217:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2169
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 218:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2174
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 219:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2183
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 220:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2192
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
	case 221:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2204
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
//line grammar.y:2213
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
//line grammar.y:2224
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 224:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2232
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
//line grammar.y:2242
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 226:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2250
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
//line grammar.y:2263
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
//line grammar.y:2277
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
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2294
		{
			setScope(&yyVAL, yylex, yyDollar)
			if c := yyDollar[1].lookupConst(yyDollar[1].sval); c != nil {
				yyVAL.expression = c
			} else {
				yyVAL.expression = yyDollar[1].newLValue(yyDollar[1].sval)
			}
		}
	case 230:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2303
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
	case 231:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2339
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 232:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2348
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 233:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2354
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
