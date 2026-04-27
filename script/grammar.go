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
	104, 138,
	-2, 140,
	-1, 388,
	109, 119,
	-2, 78,
	-1, 392,
	67, 78,
	68, 78,
	69, 78,
	108, 78,
	-2, 205,
	-1, 493,
	67, 78,
	68, 78,
	69, 78,
	108, 78,
	-2, 122,
	-1, 507,
	67, 78,
	68, 78,
	69, 78,
	108, 78,
	-2, 121,
}

const yyNprod = 232
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 2834

var yyAct = [...]int{

	110, 247, 396, 246, 44, 290, 175, 97, 270, 113,
	61, 85, 387, 130, 142, 167, 147, 53, 194, 194,
	363, 195, 376, 192, 409, 37, 153, 57, 154, 148,
	149, 412, 265, 150, 151, 152, 176, 492, 265, 377,
	374, 193, 193, 473, 508, 416, 377, 191, 70, 195,
	195, 441, 238, 239, 240, 72, 339, 295, 158, 338,
	269, 71, 37, 45, 474, 83, 30, 31, 32, 33,
	34, 35, 36, 141, 98, 58, 94, 52, 55, 45,
	56, 419, 420, 162, 415, 414, 518, 96, 143, 345,
	161, 410, 177, 45, 51, 370, 250, 353, 174, 185,
	179, 407, 170, 460, 56, 182, 196, 283, 346, 144,
	181, 280, 509, 431, 429, 241, 426, 424, 236, 413,
	411, 385, 381, 379, 253, 254, 255, 256, 378, 372,
	292, 279, 259, 30, 31, 32, 33, 34, 35, 36,
	171, 45, 157, 156, 268, 271, 30, 31, 32, 33,
	34, 35, 36, 30, 31, 32, 33, 34, 35, 36,
	453, 37, 37, 164, 399, 250, 277, 499, 366, 273,
	267, 272, 30, 31, 32, 33, 34, 35, 36, 289,
	266, 264, 263, 262, 261, 248, 288, 201, 186, 95,
	286, 93, 90, 88, 271, 55, 304, 66, 294, 59,
	50, 49, 440, 296, 308, 309, 310, 311, 312, 313,
	314, 315, 316, 317, 318, 319, 320, 321, 322, 323,
	324, 325, 326, 327, 328, 329, 330, 331, 332, 333,
	334, 335, 336, 337, 435, 293, 111, 250, 243, 428,
	393, 371, 300, 341, 344, 299, 340, 298, 285, 348,
	297, 351, 282, 86, 302, 180, 276, 275, 163, 28,
	274, 111, 235, 271, 200, 28, 359, 349, 361, 43,
	46, 28, 37, 199, 166, 198, 89, 81, 502, 244,
	111, 76, 465, 60, 63, 91, 65, 454, 67, 401,
	301, 257, 258, 367, 373, 369, 368, 375, 178, 92,
	82, 69, 380, 194, 342, 73, 384, 397, 74, 75,
	80, 211, 212, 213, 87, 84, 209, 210, 211, 212,
	213, 347, 475, 356, 391, 462, 78, 233, 234, 461,
	446, 104, 155, 153, 173, 154, 80, 40, 80, 365,
	390, 79, 152, 20, 37, 165, 27, 394, 389, 37,
	284, 188, 27, 172, 42, 80, 104, 360, 27, 159,
	187, 189, 190, 422, 62, 271, 358, 406, 405, 443,
	445, 425, 357, 423, 245, 104, 403, 432, 183, 68,
	249, 63, 427, 433, 437, 430, 245, 245, 219, 220,
	21, 64, 354, 350, 451, 448, 449, 9, 389, 452,
	455, 442, 457, 48, 456, 436, 160, 5, 458, 444,
	47, 54, 38, 118, 14, 463, 403, 464, 121, 466,
	14, 467, 209, 210, 211, 212, 213, 13, 281, 169,
	4, 469, 459, 1, 63, 138, 112, 39, 291, 168,
	169, 129, 388, 121, 271, 15, 237, 41, 7, 2,
	3, 476, 139, 303, 478, 6, 140, 479, 145, 8,
	307, 271, 121, 22, 146, 119, 486, 120, 77, 490,
	16, 287, 0, 0, 0, 98, 491, 260, 271, 495,
	0, 493, 0, 500, 389, 501, 0, 494, 0, 0,
	503, 0, 0, 0, 98, 185, 0, 0, 506, 511,
	507, 0, 510, 515, 472, 313, 517, 111, 0, 185,
	398, 206, 205, 519, 522, 219, 220, 404, 0, 0,
	169, 356, 525, 0, 313, 524, 0, 0, 169, 0,
	0, 0, 528, 0, 0, 0, 0, 0, 496, 203,
	204, 206, 205, 217, 218, 219, 220, 207, 208, 209,
	210, 211, 212, 213, 0, 111, 111, 0, 0, 111,
	0, 0, 0, 0, 111, 30, 31, 32, 33, 34,
	35, 36, 0, 0, 215, 216, 214, 207, 208, 209,
	210, 211, 212, 213, 0, 0, 0, 0, 260, 0,
	0, 0, 364, 0, 0, 0, 383, 0, 0, 382,
	0, 0, 104, 0, 0, 245, 0, 0, 0, 0,
	0, 0, 408, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 169, 0, 0, 169, 0, 0, 0,
	0, 0, 0, 63, 0, 0, 434, 111, 0, 111,
	203, 204, 206, 205, 217, 218, 219, 220, 0, 0,
	104, 104, 0, 0, 104, 0, 111, 111, 0, 104,
	0, 0, 0, 203, 204, 206, 205, 0, 0, 219,
	220, 111, 0, 111, 0, 215, 216, 214, 207, 208,
	209, 210, 211, 212, 213, 0, 0, 0, 0, 121,
	0, 0, 0, 418, 0, 0, 0, 0, 0, 0,
	417, 207, 208, 209, 210, 211, 212, 213, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 203, 204,
	206, 205, 217, 218, 219, 220, 0, 0, 0, 434,
	0, 0, 104, 0, 104, 0, 0, 121, 121, 0,
	0, 121, 0, 0, 0, 0, 121, 0, 0, 0,
	0, 104, 104, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 104, 0, 104, 0,
	520, 521, 30, 31, 32, 33, 34, 35, 36, 132,
	136, 137, 135, 134, 101, 0, 102, 105, 0, 0,
	0, 106, 122, 100, 0, 0, 133, 37, 153, 0,
	154, 148, 149, 0, 0, 150, 151, 152, 0, 127,
	128, 0, 0, 0, 0, 0, 0, 0, 0, 121,
	0, 121, 0, 0, 0, 0, 0, 0, 0, 0,
	114, 0, 115, 116, 117, 0, 0, 0, 121, 121,
	107, 108, 0, 0, 0, 141, 0, 0, 109, 0,
	0, 0, 0, 121, 0, 121, 0, 0, 0, 0,
	143, 0, 0, 123, 0, 0, 0, 126, 124, 125,
	0, 0, 99, 131, 0, 0, 0, 184, 103, 0,
	0, 144, 30, 31, 32, 33, 34, 35, 36, 132,
	136, 137, 135, 134, 101, 0, 102, 105, 0, 0,
	0, 106, 122, 100, 0, 0, 133, 37, 153, 0,
	154, 148, 149, 0, 0, 150, 151, 152, 0, 127,
	128, 0, 0, 0, 203, 204, 206, 205, 217, 218,
	219, 220, 0, 0, 0, 0, 0, 0, 0, 0,
	114, 0, 115, 116, 117, 0, 0, 0, 0, 0,
	107, 108, 0, 0, 0, 141, 0, 0, 109, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	143, 0, 0, 123, 0, 0, 0, 126, 124, 125,
	0, 383, 99, 131, 382, 0, 0, 0, 103, 0,
	0, 144, 30, 31, 32, 33, 34, 35, 36, 132,
	136, 137, 135, 134, 101, 0, 102, 105, 0, 0,
	0, 106, 122, 100, 0, 0, 133, 37, 153, 0,
	154, 148, 149, 0, 0, 150, 151, 152, 0, 127,
	128, 0, 0, 0, 203, 204, 206, 205, 217, 218,
	219, 220, 0, 0, 0, 0, 0, 0, 0, 0,
	114, 0, 115, 116, 117, 0, 0, 0, 0, 0,
	107, 108, 0, 0, 0, 141, 0, 0, 109, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	143, 0, 0, 123, 0, 0, 0, 126, 124, 125,
	0, 0, 99, 131, 487, 0, 0, 0, 103, 0,
	0, 450, 30, 31, 32, 33, 34, 35, 36, 132,
	136, 137, 135, 134, 0, 0, 0, 0, 203, 204,
	206, 205, 0, 0, 219, 220, 133, 37, 153, 0,
	154, 148, 149, 0, 0, 150, 151, 152, 0, 127,
	128, 0, 0, 30, 31, 32, 33, 34, 35, 36,
	132, 136, 137, 135, 134, 214, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 0, 133, 37, 153,
	0, 154, 148, 149, 0, 141, 150, 151, 152, 0,
	127, 128, 203, 204, 206, 205, 217, 218, 219, 220,
	143, 0, 0, 123, 0, 0, 0, 126, 124, 125,
	0, 0, 0, 131, 0, 0, 0, 0, 0, 0,
	0, 144, 438, 0, 0, 0, 141, 215, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 0, 0, 0,
	0, 143, 0, 0, 123, 0, 0, 0, 126, 124,
	125, 0, 471, 0, 131, 0, 0, 0, 0, 0,
	305, 0, 144, 30, 31, 32, 33, 34, 35, 36,
	132, 136, 137, 135, 134, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 133, 37, 153,
	0, 154, 148, 149, 0, 0, 150, 151, 152, 0,
	127, 128, 0, 0, 30, 31, 32, 33, 34, 35,
	36, 132, 136, 137, 135, 134, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 133, 37,
	153, 0, 154, 148, 149, 0, 141, 150, 151, 152,
	0, 127, 128, 203, 204, 206, 205, 217, 218, 219,
	220, 143, 0, 0, 123, 0, 0, 0, 126, 124,
	125, 0, 0, 0, 131, 343, 0, 0, 0, 0,
	0, 0, 144, 0, 0, 0, 0, 141, 215, 216,
	214, 207, 208, 209, 210, 211, 212, 213, 0, 0,
	0, 0, 143, 0, 0, 123, 0, 0, 0, 126,
	124, 125, 0, 439, 197, 131, 0, 0, 0, 0,
	0, 0, 0, 144, 30, 31, 32, 33, 34, 35,
	36, 132, 136, 137, 135, 134, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 133, 37,
	153, 0, 154, 148, 149, 0, 0, 150, 151, 152,
	0, 127, 128, 0, 0, 30, 31, 32, 33, 34,
	35, 36, 132, 355, 137, 135, 134, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 133,
	37, 153, 0, 154, 148, 149, 0, 141, 150, 151,
	152, 0, 127, 128, 203, 204, 206, 205, 217, 218,
	219, 220, 143, 0, 0, 123, 0, 0, 0, 126,
	124, 125, 0, 0, 0, 131, 0, 0, 0, 0,
	0, 0, 0, 144, 0, 0, 0, 0, 141, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	0, 0, 0, 143, 0, 0, 123, 0, 45, 0,
	126, 124, 125, 0, 0, 0, 131, 0, 0, 0,
	0, 0, 0, 0, 144, 30, 31, 32, 33, 34,
	35, 36, 132, 136, 137, 135, 134, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 133,
	37, 153, 0, 154, 148, 252, 0, 0, 150, 251,
	152, 0, 127, 128, 0, 0, 30, 31, 32, 33,
	34, 35, 36, 132, 136, 137, 135, 134, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	133, 37, 153, 0, 154, 148, 149, 0, 141, 150,
	151, 152, 0, 127, 128, 203, 204, 206, 205, 217,
	218, 219, 220, 143, 0, 0, 123, 0, 0, 0,
	126, 124, 125, 0, 0, 0, 131, 0, 0, 0,
	0, 0, 0, 0, 144, 0, 0, 0, 0, 141,
	215, 216, 214, 207, 504, 209, 210, 211, 212, 213,
	0, 0, 0, 0, 143, 0, 0, 123, 505, 0,
	0, 126, 124, 125, 0, 0, 0, 242, 0, 0,
	0, 0, 0, 0, 0, 144, 30, 31, 32, 33,
	34, 35, 36, 132, 136, 137, 135, 134, 203, 204,
	206, 205, 217, 218, 219, 220, 0, 0, 0, 0,
	133, 37, 153, 0, 154, 148, 149, 0, 0, 150,
	151, 152, 0, 127, 128, 203, 204, 206, 205, 217,
	218, 219, 220, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 233, 234, 223, 224, 225, 226, 227,
	221, 229, 228, 230, 231, 232, 470, 0, 0, 141,
	215, 216, 214, 207, 208, 209, 210, 211, 212, 213,
	0, 0, 0, 0, 0, 0, 0, 514, 513, 0,
	0, 126, 124, 125, 0, 0, 0, 131, 0, 0,
	222, 0, 0, 0, 0, 144, 203, 204, 206, 205,
	217, 218, 219, 220, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 203, 204, 206, 205, 217,
	218, 219, 220, 0, 0, 0, 0, 0, 0, 0,
	0, 215, 216, 214, 207, 208, 209, 210, 211, 212,
	213, 0, 0, 0, 0, 0, 0, 0, 497, 498,
	215, 216, 214, 207, 208, 209, 210, 211, 212, 213,
	0, 0, 0, 0, 0, 0, 0, 488, 489, 203,
	204, 206, 205, 217, 218, 219, 220, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 203, 204,
	206, 205, 217, 218, 219, 220, 0, 0, 0, 0,
	0, 0, 0, 0, 215, 216, 214, 207, 208, 209,
	210, 211, 212, 213, 0, 0, 0, 0, 0, 0,
	0, 485, 484, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 0, 0, 0, 0,
	483, 482, 203, 204, 206, 205, 217, 218, 219, 220,
	30, 31, 32, 33, 34, 35, 36, 0, 0, 0,
	0, 203, 204, 206, 205, 217, 218, 219, 220, 0,
	0, 0, 0, 0, 0, 37, 0, 215, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 0, 0, 0,
	0, 0, 0, 0, 395, 364, 215, 216, 214, 207,
	208, 209, 210, 211, 212, 213, 203, 204, 206, 205,
	217, 218, 219, 220, 468, 0, 0, 0, 0, 0,
	0, 29, 0, 0, 23, 203, 204, 206, 205, 217,
	218, 219, 220, 0, 0, 0, 0, 0, 0, 0,
	0, 215, 216, 214, 207, 208, 209, 210, 211, 212,
	213, 203, 204, 206, 205, 217, 218, 219, 220, 364,
	215, 216, 214, 207, 208, 209, 210, 211, 212, 213,
	203, 204, 206, 205, 217, 218, 219, 220, 362, 30,
	31, 32, 33, 34, 35, 36, 215, 216, 214, 207,
	208, 209, 210, 211, 212, 213, 0, 12, 0, 25,
	0, 11, 10, 527, 37, 215, 216, 214, 207, 208,
	209, 210, 211, 212, 213, 19, 0, 0, 0, 0,
	0, 0, 526, 203, 204, 206, 205, 217, 218, 219,
	220, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 203, 204, 206, 205, 217, 218, 219, 220, 26,
	29, 24, 0, 23, 17, 18, 0, 0, 215, 216,
	214, 207, 208, 209, 210, 211, 212, 213, 0, 0,
	0, 0, 0, 0, 0, 516, 215, 216, 214, 207,
	208, 209, 210, 211, 212, 213, 0, 0, 0, 0,
	0, 0, 0, 512, 203, 204, 206, 205, 217, 218,
	219, 220, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 203, 204, 206, 205, 217, 218, 219, 220,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	0, 0, 0, 0, 0, 0, 481, 215, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 0, 0, 0,
	0, 0, 0, 0, 480, 203, 204, 206, 205, 217,
	218, 219, 220, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 203, 204, 206, 205, 217, 218, 219,
	220, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	215, 216, 214, 207, 208, 209, 210, 211, 212, 213,
	0, 0, 0, 0, 0, 0, 0, 447, 215, 216,
	214, 207, 208, 209, 210, 211, 212, 213, 0, 0,
	0, 0, 0, 0, 0, 421, 203, 204, 206, 205,
	217, 218, 219, 220, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 203, 204, 206, 205, 217, 218,
	219, 220, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 215, 216, 214, 207, 208, 209, 210, 211, 212,
	213, 0, 0, 0, 0, 0, 0, 0, 402, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	0, 0, 0, 0, 0, 0, 400, 203, 204, 206,
	205, 217, 218, 219, 220, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 203, 204, 206, 205, 217,
	218, 219, 220, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 215, 216, 214, 207, 208, 209, 210, 211,
	212, 213, 0, 0, 0, 0, 0, 0, 0, 392,
	215, 216, 214, 207, 208, 209, 210, 211, 212, 213,
	0, 0, 0, 0, 0, 0, 0, 352, 203, 204,
	206, 205, 217, 218, 219, 220, 0, 0, 0, 0,
	0, 0, 0, 0, 203, 204, 206, 205, 217, 218,
	219, 220, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 0, 0, 0, 0, 0, 477, 215,
	216, 214, 207, 208, 209, 210, 211, 212, 213, 0,
	0, 0, 0, 0, 386, 203, 204, 206, 205, 217,
	218, 219, 220, 0, 0, 0, 0, 0, 0, 0,
	0, 203, 204, 206, 205, 217, 218, 219, 220, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	215, 216, 214, 207, 208, 209, 210, 211, 212, 213,
	0, 0, 0, 0, 0, 306, 215, 216, 214, 207,
	208, 209, 210, 211, 212, 213, 0, 0, 0, 0,
	0, 278, 203, 204, 206, 205, 217, 218, 219, 220,
	0, 0, 0, 0, 0, 0, 0, 0, 203, 204,
	206, 205, 217, 218, 219, 220, 0, 0, 203, 204,
	206, 205, 217, 218, 219, 220, 0, 215, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 0, 0, 0,
	0, 0, 202, 215, 216, 214, 207, 523, 209, 210,
	211, 212, 213, 215, 216, 214, 207, 208, 209, 210,
	211, 212, 213, 203, 204, 206, 205, 0, 0, 219,
	220, 0, 203, 204, 206, 205, 0, 0, 219, 220,
	233, 234, 223, 224, 225, 226, 227, 0, 229, 228,
	230, 231, 232, 0, 0, 0, 0, 0, 215, 216,
	214, 207, 208, 209, 210, 211, 212, 213, 216, 214,
	207, 208, 209, 210, 211, 212, 213, 30, 31, 32,
	33, 34, 35, 36, 0, 0, 0, 222, 0, 0,
	0, 0, 0, 0, 0, 12, 0, 25, 0, 11,
	10, 0, 37, 0, 20, 0, 0, 0, 0, 0,
	0, 0, 0, 19, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 26, 29, 24,
	0, 23, 17, 18,
}
var yyPact = [...]int{

	2753, -1000, -1000, -1000, 312, -1000, 2095, 338, -1000, -1000,
	33, 315, 1966, -1000, -1000, -1000, -1000, 96, 95, -1000,
	-14, -27, -29, 94, 315, 315, -1000, 315, 92, 315,
	-1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	-1000, 338, 315, -45, -1000, -48, 217, -1000, 90, 315,
	315, 243, -1000, 173, 212, -1000, 315, -1000, -1000, 214,
	88, 172, 87, 197, 86, -1000, -1000, 84, -1000, -21,
	-1000, -1000, 878, 315, 37, 36, -51, 243, -1000, 315,
	-1000, -1000, 1400, 168, -3, 34, 324, 295, -1000, -1000,
	-76, 1400, 210, -76, 149, -1000, 243, 768, -1000, -1000,
	83, 320, 315, 315, -64, 1290, 171, 169, 160, 82,
	2578, 1722, 158, -15, 1592, 133, 878, 80, -1000, -1000,
	-1000, 132, 315, 1551, 1400, 1400, 1400, 315, 315, -1000,
	-1000, 1400, 79, 78, 77, 76, -81, 75, -1000, -1000,
	-1000, 65, -1000, 1400, 1400, -1000, -1000, -92, 64, -1000,
	-1000, -1000, -1000, -1000, -1000, 156, 153, 152, -1000, -1000,
	-1000, 61, 2527, -63, 2679, 60, -1000, 25, 4, 315,
	-1000, 148, 0, 321, 142, 315, -1000, 2604, 1400, 315,
	-1000, 24, 129, -52, -1000, -1000, 303, 146, 143, 141,
	138, -1000, 202, 1400, 315, 1139, 2511, -1000, -1000, -1000,
	-1000, 315, -1000, 1400, 1400, 1400, 1400, 1400, 1400, 1400,
	1400, 1400, 1400, 1400, 1400, 1400, 1400, 1400, 1400, 1400,
	1400, 1400, 1400, 1400, 1400, 1400, 1400, 1400, 1400, 1400,
	1400, 1400, 1400, -1000, -1000, -1000, -1000, -49, -1000, -1000,
	-1000, 1430, 1400, 1249, 1, 221, 255, -1000, 1400, -3,
	1400, -1000, -1000, 215, -1000, -1000, -1000, -1000, -1000, 2391,
	-9, 380, 1441, 360, 354, 1400, 345, 1400, 1991, -94,
	-1000, 1972, -1000, 305, -1000, -1000, -1000, 62, -1000, -1000,
	561, -1000, -1000, 214, -12, 137, 23, -72, -1000, 2604,
	-76, -66, -1000, -1000, 22, -1000, 17, -1000, -1000, -1000,
	-1000, 1400, 16, -1000, 870, 1400, -1000, 15, 455, 455,
	328, 328, 328, 328, 215, 215, -1000, -1000, -1000, 609,
	2658, 1064, 2649, 2649, 222, 222, 2460, 2604, 2604, 2604,
	2604, 2604, 2604, 2604, 2604, 2604, 2604, 2604, -1000, 1400,
	261, 2373, 136, 878, 1908, 226, 315, 59, 2320, -1000,
	201, 2302, -92, -4, 14, -75, 13, -22, -62, 586,
	-25, 2249, 1400, -1000, 1400, 11, -45, 10, -1000, -1000,
	214, -1000, 135, 8, 315, 7, 1400, 315, -1000, 130,
	2604, -92, -1000, 1098, 1279, 98, -1000, -58, -1000, 299,
	2231, 878, 988, 1400, -1000, 878, -1000, 55, 199, 1400,
	878, 1400, -1000, -1000, 286, -1000, -1000, 1400, -63, -2,
	291, -1000, -1000, -1000, 1400, -1000, 1400, 194, 1400, -1000,
	1400, -1000, 1927, -1000, -1000, -1000, -45, -1000, -1000, -1000,
	-1000, -1000, 1664, -1000, -73, -1000, -1000, 1128, -1000, -1000,
	-1000, -1000, -1000, 1400, -68, -1000, -1000, -44, -1000, 259,
	1139, 2444, -1000, 1400, 226, 2178, -1000, 2604, 2160, -1000,
	1400, -1000, -1000, 1854, 1835, 1400, 980, 1781, 1400, -1000,
	315, -1000, -74, 878, -1000, 878, 485, 1400, 1762, -1000,
	63, -1000, 1400, -1000, 1400, -1000, 2604, 190, -1000, 1400,
	1581, -76, 878, 878, -65, -1000, 6, -45, 1400, -1000,
	2107, 1691, 1400, 2089, 1702, 1400, -20, 878, -1000, 878,
	-1000, 664, -1000, 1400, -1000, 2604, -1000, 2594, -1000, -1000,
	-45, 1400, 2036, 1702, -1000, 2017, -1000, -45, -1000,
}
var yyPgo = [...]int{

	0, 1, 471, 10, 4, 470, 468, 326, 281, 467,
	14, 0, 163, 465, 13, 60, 8, 464, 15, 397,
	463, 459, 430, 458, 345, 456, 455, 452, 9, 450,
	449, 448, 447, 446, 413, 445, 3, 7, 337, 407,
	16, 17, 5, 11, 258, 442, 12, 441, 439, 390,
	436, 435, 23, 2, 433, 427, 411, 409, 364, 6,
	393,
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
	1, 1, 1, 53, 53, 53, 33, 33, 33, 46,
	46, 45, 45, 57, 57, 34, 35, 3, 3, 2,
	2, 5, 5, 59, 59, 58, 42, 42, 50, 50,
	60, 50, 15, 15, 16, 16, 52, 52, 52, 52,
	9, 9, 9, 9, 9, 9, 9, 9, 9, 9,
	9, 9, 9, 9, 9, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 13, 13, 13,
	13, 13, 13, 13, 13, 13, 13, 47, 47, 47,
	47, 47, 14, 14, 14, 14, 14, 14, 14, 14,
	14, 14, 14, 14, 51, 27, 25, 12, 12, 44,
	41, 41,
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
	8, 4, 6, 5, 7, 9, 1, 1, 1, 1,
	2, 5, 4, 1, 1, 3, 7, 3, 4, 1,
	3, 7, 11, 0, 1, 0, 0, 3, 2, 3,
	0, 5, 0, 1, 1, 3, 3, 5, 4, 4,
	4, 4, 8, 6, 4, 10, 8, 6, 4, 6,
	6, 8, 4, 6, 8, 1, 1, 4, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 2, 2, 2,
	2, 2, 2, 1, 1, 3, 4, 4, 4, 4,
	6, 4, 1, 1, 1, 1, 2, 2, 4, 4,
	5, 2, 4, 1, 7, 9, 3, 1, 3, 1,
	2, 3,
}
var yyChk = [...]int{

	-1000, -54, -30, -29, -22, -39, -26, -31, -21, -19,
	27, 26, 22, -55, -34, -35, -5, 79, 80, 40,
	31, -49, -20, 78, 76, 24, 74, -24, -44, 75,
	4, 5, 6, 7, 8, 9, 10, 29, -39, -22,
	-38, -32, 16, -44, -4, 108, -44, -19, -49, 105,
	105, 108, 104, -41, -56, 105, 107, -4, 104, 105,
	-44, -3, -58, -44, -58, -44, 105, -44, -38, -44,
	-4, 109, -28, 88, -44, -44, -8, -6, -7, 98,
	-44, 104, 88, -28, -44, -43, 39, 100, 105, 104,
	105, 88, 102, 105, -28, 105, 108, -37, -1, 104,
	25, 16, 18, 110, -44, 19, 23, 72, 73, 80,
	-11, -12, -50, -28, 62, 64, 65, 66, -34, -13,
	-9, -24, 24, 95, 100, 101, 99, 41, 42, -47,
	-14, 105, 11, 28, 15, 14, 12, 13, -51, -27,
	-25, 77, -10, 92, 113, -23, -17, -40, 33, 34,
	37, 38, 39, 30, 32, -44, 106, 106, 109, -8,
	-7, -28, -11, -44, -12, -24, 106, -18, -48, -24,
	-41, 106, 29, 39, -28, -59, 112, -11, 88, -59,
	106, -18, -28, -8, 109, -1, 105, -44, 31, -44,
	-44, 111, -52, 105, 82, 113, -11, 104, 104, 104,
	104, 105, 104, 54, 55, 57, 56, 92, 93, 94,
	95, 96, 97, 98, 91, 89, 90, 58, 59, 60,
	61, 48, 88, 43, 44, 45, 46, 47, 50, 49,
	51, 52, 53, 41, 42, 104, -4, -33, 67, 68,
	69, -11, 105, 105, -12, -44, -36, -1, 105, -44,
	105, 38, 34, -11, -11, -11, -11, -12, -12, -11,
	-24, 105, 105, 105, 105, 113, 105, 105, -11, -15,
	-16, -11, -52, 105, 104, 104, 104, 105, 104, 106,
	107, -44, 104, 107, 29, 106, -18, -2, -3, -11,
	-42, -44, 106, 106, -18, 109, -40, 104, 104, 104,
	104, 88, -15, -44, -11, 111, 104, -44, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, 108, 105,
	-4, -11, -15, 106, -11, 88, 107, 66, -11, -41,
	-60, -11, 106, 106, 12, 12, -15, 12, 12, -11,
	12, -11, 107, 114, 107, 34, 106, -18, -18, -43,
	107, 104, 106, -59, 112, -59, 88, 112, 106, 106,
	-11, 106, 114, 111, -11, 106, 104, -46, -45, -28,
	-11, 63, 106, 104, -36, 106, -53, 81, -12, 105,
	106, 88, 106, -52, -12, -10, -14, 105, -44, 28,
	95, 106, 106, 106, 107, 106, 107, 114, 107, 106,
	107, 106, -11, -16, 106, -4, 106, -43, 104, 106,
	-3, 106, -11, -42, -44, 104, -52, -11, 114, 114,
	104, 109, -46, 70, -57, 71, 31, 106, -36, -36,
	113, -11, -36, 105, 88, -11, -36, -11, -11, -52,
	105, 38, 34, -11, -11, 88, -11, -11, 107, -4,
	112, 114, -15, 111, 108, 63, -11, 104, -11, -53,
	106, 106, 107, 106, 107, 106, -11, 114, 106, 107,
	-11, -42, 111, -37, -46, -36, -15, 106, 107, 104,
	-11, -11, 88, -11, 93, 107, -59, -37, 109, 106,
	-4, -11, 106, 107, 106, -11, 106, -11, 106, -36,
	106, 107, -11, 93, -4, -11, 106, 106, -4,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 64, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 0, 0, 20,
	0, 24, 0, 0, 0, 135, 135, 0, 0, 0,
	39, 40, 41, 42, 43, 44, 45, 229, 4, 7,
	65, 66, 0, 0, 11, 78, 0, 13, 0, 0,
	0, 0, 22, 0, 0, 78, 0, 48, 49, 0,
	0, 0, 0, 0, 0, 21, 78, 0, 67, 0,
	10, 76, 78, 0, 0, 0, 0, 70, 72, 0,
	78, 23, 0, 0, 230, 0, 0, 0, 78, 125,
	133, 0, 0, 133, 0, 78, 0, 78, 79, 82,
	0, 0, 0, 0, 227, 0, 0, 0, 0, 0,
	0, 215, 0, 0, 0, 0, 78, 0, 108, 165,
	166, 0, 0, 0, 0, 0, 0, 0, 0, 203,
	204, 0, 0, 0, 0, 0, 0, 0, 212, 213,
	214, 0, 223, 0, 142, 29, 30, 32, 0, 36,
	38, 34, 26, 27, 28, 0, 0, 0, 68, 71,
	73, 0, 0, 227, 215, 0, 57, 0, 61, 0,
	231, 0, 51, 0, 0, 0, 134, 127, 0, 136,
	55, 0, 0, 0, 77, 80, 0, 0, 0, 0,
	0, 88, 221, 142, 0, 0, 0, 90, 91, 92,
	93, 0, 95, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 216, 217, 97, 98, 0, 116, 117,
	118, 0, 0, 142, 0, 227, 0, 81, 0, -2,
	0, 34, 36, 197, 198, 199, 200, 201, 202, 0,
	0, 0, 142, 0, 0, 0, 0, 0, 0, 0,
	143, 144, 31, 0, 12, 18, 19, 0, 25, 60,
	0, 63, 50, 0, 52, 0, 0, 133, 129, 128,
	133, 0, 58, 56, 0, 69, 0, 84, 85, 86,
	87, 0, 0, 228, 0, 0, 89, 0, 179, 180,
	181, 182, 183, 184, 185, 186, 187, 188, 189, 190,
	191, 192, 193, 194, 195, 196, 0, 168, 169, 170,
	171, 172, 173, 174, 175, 176, 177, 178, 78, 0,
	99, 0, 0, 78, 144, 0, 0, 0, 0, 139,
	0, 0, 205, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 226, 0, 0, 0, 0, 62, 53,
	0, 46, 0, 0, 134, 0, 0, 136, 59, 0,
	167, 219, 146, 0, 0, 0, 96, 0, -2, 0,
	0, 78, -2, 0, 104, 78, 111, 0, 0, 0,
	78, 0, 211, 206, 207, 208, 209, 0, 227, 0,
	0, 150, 151, 218, 0, 154, 0, 158, 0, 162,
	0, 222, 0, 145, 33, 74, 0, 54, 47, 126,
	130, 131, 0, 137, 0, 83, 220, 0, 148, 149,
	94, 109, 120, 142, 0, 123, 124, 0, 100, 101,
	142, 0, 105, 0, 0, 0, 107, 141, 0, 221,
	142, 35, 37, 0, 0, 0, 0, 0, 0, 75,
	136, 147, 0, 78, 78, 78, 0, 142, 0, 112,
	0, 210, 0, 153, 0, 157, 160, 159, 163, 0,
	0, 133, 78, -2, 0, 102, 0, 0, 0, 106,
	0, 0, 0, 0, 224, 0, 0, -2, 110, 78,
	113, 0, 152, 0, 156, 161, 164, 0, 132, 103,
	0, 0, 0, 225, 114, 0, 155, 0, 115,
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
//line grammar.y:307
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.Trace("start")
			lex.script = yyDollar[1].script
		}
	case 2:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:316
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = yyDollar[1].script
		}
	case 3:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:321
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
//line grammar.y:333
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
//line grammar.y:343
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
//line grammar.y:357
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
//line grammar.y:371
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
//line grammar.y:390
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:395
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:403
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
//line grammar.y:412
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:420
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Alias{yy: yyDollar[1], From: yyDollar[2].sval, To: yyDollar[4].sval}
		}
	case 13:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:425
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].function.Inlined = true
			yyVAL.node = yyDollar[2].function
		}
	case 14:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:431
		{
			yyVAL.node = nil
		}
	case 15:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:435
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].statement
		}
	case 16:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:440
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 17:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:445
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &AStatement{yy: yyDollar[1], Node: yyDollar[1].enum}
		}
	case 18:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:450
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &NoSideEffectDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 19:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:455
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &ReferenceDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 20:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:460
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 21:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:471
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
//line grammar.y:483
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
//line grammar.y:497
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
//line grammar.y:521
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
//line grammar.y:531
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
//line grammar.y:550
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 27:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:554
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:558
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 29:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:565
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 30:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:570
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 31:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:575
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
//line grammar.y:586
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 33:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:591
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
//line grammar.y:604
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 35:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:609
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 36:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:617
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 37:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:622
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 38:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:627
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:635
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:640
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:646
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:652
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:657
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 44:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:662
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 45:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:667
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 46:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:675
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 47:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:681
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 48:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:691
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 49:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:698
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 50:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:705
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
//line grammar.y:729
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 52:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:733
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 53:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:737
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 54:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:741
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 55:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:749
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 56:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:754
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 57:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:759
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 58:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:764
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 59:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:770
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 60:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:776
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 61:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:785
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 62:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:793
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 63:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:804
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 64:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:812
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 65:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:820
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 66:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:831
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 67:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:839
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 68:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:850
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
//line grammar.y:863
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
//line grammar.y:876
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 71:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:884
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 72:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:893
		{
			yyVAL.event = yyDollar[1].event
		}
	case 73:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:897
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 74:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:905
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
//line grammar.y:914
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
//line grammar.y:928
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 77:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:933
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
//line grammar.y:945
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 79:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:955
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
//line grammar.y:971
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
//line grammar.y:989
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
//line grammar.y:1002
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 83:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1007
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
//line grammar.y:1019
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 85:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1027
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 86:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1035
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 87:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1043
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
//line grammar.y:1053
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
//line grammar.y:1063
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 90:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1071
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 91:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1078
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 92:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1085
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 93:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1092
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Continue{
				yy: yyDollar[1],
			}
		}
	case 94:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1099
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
//line grammar.y:1109
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 96:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1114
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
//line grammar.y:1128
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
//line grammar.y:1141
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 99:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1146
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
//line grammar.y:1155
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
//line grammar.y:1165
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
//line grammar.y:1174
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
//line grammar.y:1184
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
//line grammar.y:1199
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
//line grammar.y:1208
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
//line grammar.y:1217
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
//line grammar.y:1226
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
//line grammar.y:1235
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 109:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1240
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 110:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1246
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 111:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1253
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].rrange.Target = yyDollar[2].expression.(*LValue)
			yyVAL.anything = yyDollar[4].rrange
		}
	case 112:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1259
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[6].rrange.I = yyDollar[2].expression.(*LValue)
			yyDollar[6].rrange.Target = yyDollar[4].expression.(*LValue)
			yyVAL.anything = yyDollar[6].rrange
		}
	case 113:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1269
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
//line grammar.y:1278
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
//line grammar.y:1288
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
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1302
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 117:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1307
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 118:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1312
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 119:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1320
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 120:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1328
		{
			setScope(&yyVAL, yylex, yyDollar)
			cases := append([]*Case{yyDollar[1].switchcase}, yyDollar[2].switcher.Cases...)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: cases,
			}
		}
	case 121:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1340
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Exprs:      yyDollar[3].exprlist.Exprs,
				Statements: yyDollar[5].statementlist,
			}
		}
	case 122:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1349
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 125:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1365
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 126:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1373
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 127:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1382
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := constEval(yyDollar[3].expression)
			if v == nil {
				yyDollar[3].Errorf("consts must be constants: %T", yyDollar[3].expression)
				v = yyDollar[3].expression
			}
			yyVAL.statement = yyDollar[1].newConst(yyDollar[1].sval, v)
		}
	case 128:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1392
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
	case 129:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1409
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 130:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1417
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 131:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1426
		{
			setScope(&yyVAL, yylex, yyDollar)
			var s []*Const
			for i, n := range yyDollar[5].strings {
				s = append(s, yyDollar[5].newConst(n, &IntConstant{yy: yyDollar[5], Val: int32(i)}))
			}
			yyVAL.enum = &Enum{yy: yyDollar[1], Enums: s}
		}
	case 132:
		yyDollar = yyS[yypt-11 : yypt+1]
//line grammar.y:1435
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
	case 133:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1456
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 134:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1463
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 135:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1470
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = true
		}
	case 136:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1482
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 137:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1490
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 138:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1498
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
	case 139:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1511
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
	case 140:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1533
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}

			yyDollar[1].addIdentifier(yyDollar[1].keyword, yyDollar[2].sval, yyVAL.variabledecl)
		}
	case 141:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1544
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 142:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1554
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 143:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1561
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 144:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1569
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 145:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1574
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 146:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1583
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 147:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1591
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
//line grammar.y:1600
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
//line grammar.y:1609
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
//line grammar.y:1621
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataAvailable",
			}
		}
	case 151:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1629
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataCountKeys",
			}
		}
	case 152:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1637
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
//line grammar.y:1646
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
//line grammar.y:1655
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
//line grammar.y:1664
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
//line grammar.y:1673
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
//line grammar.y:1682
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
//line grammar.y:1691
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
//line grammar.y:1700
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
//line grammar.y:1709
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
//line grammar.y:1718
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
//line grammar.y:1727
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataReset",
			}
		}
	case 163:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1735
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
//line grammar.y:1744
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
//line grammar.y:1758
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
//line grammar.y:1767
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
//line grammar.y:1777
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
//line grammar.y:1787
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
//line grammar.y:1797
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
//line grammar.y:1807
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
//line grammar.y:1817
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
//line grammar.y:1827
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
//line grammar.y:1842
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
//line grammar.y:1857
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
//line grammar.y:1872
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
//line grammar.y:1887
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
//line grammar.y:1902
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 180:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1907
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 181:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1912
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 182:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1917
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 183:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1922
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 184:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1927
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 185:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1932
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 186:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1937
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 187:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1942
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 188:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1947
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 189:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1952
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 190:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1957
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 191:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1962
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 192:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1967
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 193:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1972
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 194:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1977
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 195:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1982
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 196:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1987
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 197:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1995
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
//line grammar.y:2011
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
//line grammar.y:2020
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
//line grammar.y:2029
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 201:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2034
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
//line grammar.y:2043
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
//line grammar.y:2052
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 204:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2057
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 205:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2062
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
//line grammar.y:2074
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 207:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2084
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
//line grammar.y:2093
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
//line grammar.y:2102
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
//line grammar.y:2111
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
//line grammar.y:2120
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
//line grammar.y:2132
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 213:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2137
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 214:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2142
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 215:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2147
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 216:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2152
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 217:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2161
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 218:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2170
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
	case 219:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2182
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 220:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2191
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
	case 221:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2202
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 222:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2210
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].Errorf("print is an internal LL function")
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "print",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 223:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2220
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 224:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2228
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.vector = &Vector{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
			}
		}
	case 225:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:2241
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
	case 226:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2255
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
	case 227:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2272
		{
			setScope(&yyVAL, yylex, yyDollar)
			if c := yyDollar[1].lookupConst(yyDollar[1].sval); c != nil {
				yyVAL.expression = c
			} else {
				yyVAL.expression = yyDollar[1].newLValue(yyDollar[1].sval)
			}
		}
	case 228:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2281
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
	case 229:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2317
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 230:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2326
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 231:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2332
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
