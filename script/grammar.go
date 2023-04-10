//line grammar.y:2
package script

//lint:file-ignore SA4006 Ignore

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
const FORMATTED_STRING = 57383
const MAGIC = 57384
const INC_OP = 57385
const DEC_OP = 57386
const ADD_ASSIGN = 57387
const SUB_ASSIGN = 57388
const MUL_ASSIGN = 57389
const DIV_ASSIGN = 57390
const MOD_ASSIGN = 57391
const VAR_ASSIGN = 57392
const OR_ASSIGN = 57393
const AND_ASSIGN = 57394
const XOR_ASSIGN = 57395
const LSHIFT_ASSIGN = 57396
const RSHIFT_ASSIGN = 57397
const EQ = 57398
const NEQ = 57399
const GEQ = 57400
const LEQ = 57401
const BOOLEAN_AND = 57402
const BOOLEAN_OR = 57403
const SHIFT_LEFT = 57404
const SHIFT_RIGHT = 57405
const IF = 57406
const ELSE = 57407
const FOR = 57408
const DO = 57409
const WHILE = 57410
const SWITCH = 57411
const RSWITCH = 57412
const ISWITCH = 57413
const CASE = 57414
const DEFAULT = 57415
const BREAK = 57416
const ENUM = 57417
const VOID = 57418
const EVENT_DECL = 57419
const PRINT = 57420
const GETPRIMS = 57421
const PERIOD = 57422
const TOUCH_INVALID_VECTOR = 57423
const TOUCH_INVALID_TEXCOORD = 57424
const LOWER_THAN_IF_ELSE = 57425
const LOWER_THAN_IF = 57426
const LOWER_THAN_ELSE = 57427
const INITIALIZER = 57428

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
	102, 129,
	-2, 131,
	-1, 372,
	107, 110,
	-2, 77,
	-1, 376,
	69, 77,
	70, 77,
	71, 77,
	106, 77,
	-2, 200,
	-1, 481,
	69, 77,
	70, 77,
	71, 77,
	106, 77,
	-2, 113,
	-1, 495,
	69, 77,
	70, 77,
	71, 77,
	106, 77,
	-2, 112,
}

const yyNprod = 231
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 2959

var yyAct = [...]int{

	102, 168, 92, 158, 25, 58, 231, 80, 259, 279,
	25, 352, 123, 389, 261, 50, 25, 371, 43, 137,
	235, 456, 230, 410, 398, 350, 236, 347, 366, 254,
	480, 254, 169, 157, 367, 364, 461, 496, 425, 54,
	143, 284, 152, 234, 224, 225, 226, 322, 68, 55,
	321, 236, 367, 44, 49, 52, 462, 53, 160, 44,
	91, 67, 36, 405, 406, 401, 400, 504, 48, 105,
	402, 360, 53, 114, 238, 339, 93, 272, 156, 269,
	497, 44, 162, 420, 418, 415, 413, 170, 399, 397,
	172, 383, 369, 162, 368, 163, 114, 362, 281, 178,
	184, 268, 36, 103, 164, 446, 380, 227, 238, 266,
	264, 257, 114, 255, 69, 253, 252, 241, 242, 243,
	244, 251, 78, 250, 222, 248, 103, 233, 249, 189,
	190, 192, 191, 89, 232, 205, 206, 229, 44, 179,
	258, 262, 103, 90, 88, 155, 85, 83, 174, 52,
	63, 56, 485, 167, 245, 247, 424, 263, 417, 377,
	175, 202, 200, 193, 194, 195, 196, 197, 198, 199,
	361, 162, 278, 289, 277, 238, 288, 287, 286, 162,
	271, 265, 28, 29, 30, 31, 32, 33, 34, 35,
	291, 292, 293, 294, 295, 296, 297, 298, 299, 300,
	301, 302, 303, 304, 305, 306, 307, 308, 309, 310,
	311, 312, 313, 314, 315, 316, 317, 318, 319, 320,
	285, 221, 187, 186, 84, 76, 275, 86, 488, 324,
	327, 451, 249, 329, 283, 262, 387, 333, 325, 337,
	330, 87, 171, 331, 71, 77, 323, 195, 196, 197,
	198, 199, 262, 335, 81, 345, 36, 70, 348, 235,
	342, 353, 189, 190, 192, 191, 203, 204, 205, 206,
	162, 192, 191, 162, 166, 205, 206, 328, 363, 355,
	359, 365, 356, 73, 28, 29, 30, 31, 32, 33,
	34, 35, 463, 201, 202, 200, 193, 194, 195, 196,
	197, 198, 199, 193, 194, 195, 196, 197, 198, 199,
	375, 354, 82, 430, 18, 385, 39, 153, 384, 197,
	198, 199, 74, 374, 36, 357, 219, 220, 358, 273,
	114, 382, 205, 206, 165, 386, 176, 28, 29, 30,
	31, 32, 33, 34, 35, 41, 59, 448, 407, 378,
	409, 447, 392, 427, 429, 262, 346, 65, 154, 391,
	103, 344, 195, 196, 197, 198, 199, 421, 416, 412,
	419, 61, 36, 390, 181, 414, 343, 422, 435, 114,
	114, 437, 340, 114, 282, 114, 440, 19, 443, 4,
	426, 373, 336, 9, 444, 428, 38, 439, 432, 433,
	47, 449, 436, 450, 438, 452, 46, 453, 445, 103,
	103, 51, 457, 103, 13, 103, 28, 29, 30, 31,
	32, 33, 34, 35, 148, 5, 149, 150, 262, 1,
	37, 110, 14, 147, 458, 464, 460, 274, 14, 131,
	104, 161, 373, 122, 372, 15, 223, 262, 40, 7,
	2, 3, 473, 132, 6, 342, 477, 134, 133, 141,
	8, 20, 142, 351, 481, 114, 262, 114, 93, 479,
	486, 111, 487, 112, 484, 72, 16, 489, 276, 493,
	482, 494, 0, 495, 114, 114, 483, 93, 178, 501,
	492, 296, 503, 0, 0, 103, 0, 103, 0, 114,
	506, 114, 178, 0, 0, 0, 0, 0, 296, 0,
	113, 26, 0, 0, 103, 103, 173, 26, 0, 0,
	505, 42, 45, 26, 0, 0, 0, 0, 0, 103,
	0, 103, 373, 57, 60, 0, 62, 0, 64, 189,
	190, 192, 191, 203, 204, 205, 206, 0, 0, 0,
	0, 0, 66, 0, 0, 0, 395, 36, 148, 75,
	149, 150, 144, 0, 79, 145, 146, 147, 138, 0,
	201, 202, 200, 193, 194, 195, 196, 197, 198, 199,
	0, 151, 0, 75, 0, 75, 0, 0, 404, 0,
	0, 0, 0, 0, 0, 403, 0, 0, 0, 0,
	0, 0, 75, 0, 0, 136, 0, 180, 182, 183,
	0, 0, 0, 0, 0, 0, 0, 139, 0, 0,
	396, 0, 0, 0, 0, 237, 60, 135, 0, 0,
	393, 246, 246, 0, 0, 0, 0, 0, 140, 0,
	0, 0, 0, 0, 0, 0, 256, 0, 0, 0,
	0, 0, 0, 0, 0, 28, 29, 30, 31, 32,
	33, 34, 35, 125, 129, 130, 128, 127, 96, 0,
	97, 99, 0, 270, 0, 100, 115, 95, 0, 60,
	126, 36, 148, 280, 149, 150, 144, 0, 0, 145,
	146, 147, 138, 0, 120, 121, 0, 0, 0, 189,
	190, 192, 191, 203, 204, 205, 206, 28, 29, 30,
	31, 32, 33, 34, 35, 106, 0, 107, 108, 109,
	0, 0, 0, 0, 0, 101, 0, 0, 0, 136,
	201, 202, 200, 193, 194, 195, 196, 197, 198, 199,
	0, 139, 0, 0, 116, 0, 332, 0, 119, 117,
	118, 135, 385, 94, 124, 384, 0, 0, 177, 98,
	0, 0, 140, 28, 29, 30, 31, 32, 33, 34,
	35, 125, 129, 130, 128, 127, 96, 0, 97, 99,
	0, 0, 0, 100, 115, 95, 0, 0, 126, 36,
	148, 0, 149, 150, 144, 0, 0, 145, 146, 147,
	138, 0, 120, 121, 0, 0, 0, 189, 190, 192,
	191, 203, 204, 205, 206, 0, 0, 0, 0, 0,
	0, 0, 0, 106, 0, 107, 108, 109, 0, 0,
	0, 0, 0, 101, 0, 0, 0, 136, 201, 202,
	200, 193, 194, 195, 196, 197, 198, 199, 0, 139,
	394, 0, 116, 0, 0, 0, 119, 117, 118, 135,
	0, 94, 124, 474, 0, 0, 0, 98, 0, 0,
	140, 0, 0, 0, 0, 60, 0, 0, 423, 28,
	29, 30, 31, 32, 33, 34, 35, 125, 129, 130,
	128, 127, 96, 0, 97, 99, 0, 0, 0, 100,
	115, 95, 0, 0, 126, 36, 148, 0, 149, 150,
	144, 0, 0, 145, 146, 147, 138, 0, 120, 121,
	0, 28, 29, 30, 31, 32, 33, 34, 35, 125,
	129, 130, 128, 127, 0, 0, 0, 0, 0, 106,
	0, 107, 108, 109, 0, 0, 126, 36, 148, 101,
	149, 150, 144, 136, 0, 145, 146, 147, 138, 0,
	120, 121, 0, 0, 0, 139, 0, 0, 116, 0,
	423, 0, 119, 117, 118, 135, 0, 94, 124, 0,
	0, 0, 0, 98, 0, 0, 434, 28, 29, 30,
	31, 32, 33, 34, 35, 136, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 139, 0, 0,
	116, 0, 0, 0, 119, 117, 118, 135, 0, 0,
	124, 0, 0, 0, 0, 0, 0, 0, 140, 441,
	28, 29, 30, 31, 32, 33, 34, 35, 125, 129,
	130, 128, 127, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 126, 36, 148, 0, 149,
	150, 144, 0, 0, 145, 146, 147, 138, 0, 120,
	121, 28, 29, 30, 31, 32, 33, 34, 35, 125,
	129, 130, 128, 127, 0, 0, 0, 159, 0, 0,
	0, 0, 0, 0, 0, 0, 126, 36, 148, 0,
	149, 150, 144, 0, 136, 145, 146, 147, 138, 0,
	120, 121, 0, 0, 0, 0, 139, 0, 0, 116,
	0, 0, 0, 119, 117, 118, 135, 0, 0, 124,
	0, 0, 0, 0, 0, 334, 0, 260, 0, 0,
	0, 0, 0, 0, 0, 136, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 139, 0, 0,
	116, 0, 0, 0, 119, 117, 118, 135, 0, 0,
	124, 0, 0, 0, 0, 0, 334, 0, 140, 28,
	29, 30, 31, 32, 33, 34, 35, 125, 129, 130,
	128, 127, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 126, 36, 148, 0, 149, 150,
	144, 0, 0, 145, 146, 147, 138, 0, 120, 121,
	28, 29, 30, 31, 32, 33, 34, 35, 125, 129,
	130, 128, 127, 0, 0, 28, 29, 30, 31, 32,
	33, 34, 35, 0, 0, 126, 36, 148, 0, 149,
	150, 144, 0, 136, 145, 146, 147, 138, 0, 120,
	121, 36, 0, 0, 0, 139, 0, 0, 116, 0,
	0, 0, 119, 117, 118, 135, 0, 0, 124, 326,
	0, 0, 0, 0, 0, 0, 140, 0, 0, 0,
	0, 0, 0, 0, 136, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 139, 27, 0, 116,
	21, 0, 0, 119, 117, 118, 135, 0, 185, 124,
	0, 0, 0, 0, 0, 0, 0, 140, 28, 29,
	30, 31, 32, 33, 34, 35, 125, 129, 130, 128,
	127, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 126, 36, 148, 0, 149, 150, 144,
	0, 0, 145, 146, 147, 138, 0, 120, 121, 28,
	29, 30, 31, 32, 33, 34, 35, 125, 129, 130,
	128, 127, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 126, 36, 148, 0, 149, 150,
	144, 0, 136, 145, 146, 147, 138, 0, 120, 121,
	0, 0, 0, 0, 139, 0, 0, 116, 0, 0,
	0, 119, 117, 118, 135, 0, 0, 124, 219, 220,
	209, 210, 211, 212, 213, 140, 215, 214, 216, 217,
	218, 0, 0, 136, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 139, 0, 0, 116, 0,
	0, 0, 119, 117, 118, 135, 0, 0, 124, 0,
	0, 208, 0, 0, 0, 0, 260, 28, 29, 30,
	31, 32, 33, 34, 35, 125, 341, 130, 128, 127,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 126, 36, 148, 0, 149, 150, 144, 0,
	0, 145, 146, 147, 138, 0, 120, 121, 28, 29,
	30, 31, 32, 33, 34, 35, 125, 129, 130, 128,
	127, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 126, 36, 148, 0, 149, 150, 240,
	0, 136, 145, 239, 147, 138, 0, 120, 121, 0,
	0, 0, 0, 139, 0, 0, 116, 0, 0, 0,
	119, 117, 118, 135, 0, 0, 124, 0, 0, 0,
	0, 0, 0, 0, 140, 0, 0, 0, 0, 0,
	0, 0, 136, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 139, 0, 0, 116, 0, 0,
	0, 119, 117, 118, 135, 0, 0, 124, 0, 0,
	0, 0, 0, 0, 0, 140, 28, 29, 30, 31,
	32, 33, 34, 35, 125, 129, 130, 128, 127, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 126, 36, 148, 0, 149, 150, 144, 0, 0,
	145, 146, 147, 138, 0, 120, 121, 28, 29, 30,
	31, 32, 33, 34, 35, 125, 129, 130, 128, 127,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 126, 36, 148, 0, 149, 150, 144, 0,
	136, 145, 146, 147, 138, 0, 120, 121, 0, 0,
	0, 0, 139, 0, 0, 116, 0, 0, 0, 119,
	117, 118, 135, 0, 0, 228, 0, 0, 0, 0,
	0, 0, 0, 140, 0, 0, 0, 0, 0, 0,
	0, 136, 0, 0, 189, 190, 192, 191, 203, 204,
	205, 206, 0, 0, 0, 0, 0, 0, 0, 0,
	119, 117, 118, 135, 0, 0, 124, 0, 0, 0,
	0, 0, 0, 0, 140, 201, 202, 200, 193, 194,
	195, 196, 197, 198, 199, 189, 190, 192, 191, 203,
	204, 205, 206, 0, 0, 0, 0, 0, 0, 0,
	467, 0, 0, 0, 0, 0, 0, 0, 189, 190,
	192, 191, 0, 0, 205, 206, 201, 202, 200, 193,
	194, 195, 196, 197, 198, 199, 189, 190, 192, 191,
	203, 204, 205, 206, 0, 0, 0, 0, 0, 0,
	0, 454, 193, 194, 195, 196, 197, 198, 199, 0,
	0, 0, 0, 0, 0, 0, 0, 201, 202, 200,
	193, 194, 195, 196, 197, 198, 199, 189, 190, 192,
	191, 203, 204, 205, 206, 0, 0, 0, 0, 0,
	0, 0, 442, 0, 0, 0, 0, 0, 0, 189,
	190, 192, 191, 0, 0, 205, 206, 0, 201, 202,
	200, 193, 194, 195, 196, 197, 198, 199, 189, 190,
	192, 191, 203, 204, 205, 206, 0, 0, 0, 0,
	0, 459, 200, 193, 194, 195, 196, 197, 198, 199,
	0, 189, 190, 192, 191, 203, 204, 205, 206, 201,
	202, 200, 193, 194, 195, 196, 197, 198, 199, 0,
	0, 0, 0, 0, 0, 0, 0, 354, 0, 0,
	0, 411, 201, 202, 200, 193, 194, 195, 196, 197,
	198, 199, 189, 190, 192, 191, 203, 204, 205, 206,
	0, 0, 0, 0, 411, 0, 0, 0, 0, 0,
	0, 189, 190, 192, 191, 203, 204, 205, 206, 0,
	0, 0, 0, 201, 202, 200, 193, 194, 195, 196,
	197, 198, 199, 0, 0, 0, 0, 0, 0, 0,
	500, 499, 201, 202, 200, 193, 194, 195, 196, 197,
	198, 199, 0, 0, 0, 0, 0, 0, 0, 475,
	476, 189, 190, 192, 191, 203, 204, 205, 206, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	189, 190, 192, 191, 203, 204, 205, 206, 0, 0,
	0, 0, 201, 202, 200, 193, 194, 195, 196, 197,
	198, 199, 0, 0, 0, 0, 0, 0, 0, 472,
	471, 201, 202, 200, 193, 194, 195, 196, 197, 198,
	199, 0, 0, 0, 0, 0, 0, 0, 470, 469,
	189, 190, 192, 191, 203, 204, 205, 206, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 189,
	190, 192, 191, 203, 204, 205, 206, 0, 0, 0,
	0, 201, 202, 200, 193, 194, 195, 196, 197, 198,
	199, 0, 0, 0, 0, 0, 0, 0, 379, 354,
	201, 202, 200, 193, 194, 195, 196, 197, 198, 199,
	189, 190, 192, 191, 203, 204, 205, 206, 0, 44,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 189,
	190, 192, 191, 203, 204, 205, 206, 0, 0, 0,
	0, 201, 202, 200, 193, 490, 195, 196, 197, 198,
	199, 189, 190, 192, 191, 203, 204, 205, 206, 491,
	201, 202, 200, 193, 194, 195, 196, 197, 198, 199,
	189, 190, 192, 191, 203, 204, 205, 206, 478, 0,
	0, 0, 201, 202, 200, 193, 194, 195, 196, 197,
	198, 199, 189, 190, 192, 191, 203, 204, 205, 206,
	455, 201, 202, 200, 193, 194, 195, 196, 197, 198,
	199, 189, 190, 192, 191, 203, 204, 205, 206, 354,
	0, 0, 0, 201, 202, 200, 193, 194, 195, 196,
	197, 198, 199, 189, 190, 192, 191, 203, 204, 205,
	206, 349, 201, 202, 200, 193, 194, 195, 196, 197,
	198, 199, 0, 0, 0, 0, 0, 0, 0, 508,
	0, 0, 0, 0, 201, 202, 200, 193, 194, 195,
	196, 197, 198, 199, 0, 0, 0, 0, 0, 0,
	0, 502, 189, 190, 192, 191, 203, 204, 205, 206,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	189, 190, 192, 191, 203, 204, 205, 206, 0, 0,
	0, 0, 0, 201, 202, 200, 193, 194, 195, 196,
	197, 198, 199, 0, 0, 0, 0, 0, 0, 0,
	498, 201, 202, 200, 193, 194, 195, 196, 197, 198,
	199, 0, 0, 0, 0, 0, 0, 0, 468, 189,
	190, 192, 191, 203, 204, 205, 206, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 189, 190, 192,
	191, 203, 204, 205, 206, 0, 0, 0, 0, 0,
	201, 202, 200, 193, 194, 195, 196, 197, 198, 199,
	0, 0, 0, 0, 0, 0, 0, 466, 201, 202,
	200, 193, 194, 195, 196, 197, 198, 199, 0, 0,
	0, 0, 0, 0, 0, 431, 189, 190, 192, 191,
	203, 204, 205, 206, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 189, 190, 192, 191, 203, 204,
	205, 206, 0, 0, 0, 0, 0, 201, 202, 200,
	193, 194, 195, 196, 197, 198, 199, 0, 0, 0,
	0, 0, 0, 0, 408, 201, 202, 200, 193, 194,
	195, 196, 197, 198, 199, 0, 0, 0, 0, 0,
	0, 0, 388, 189, 190, 192, 191, 203, 204, 205,
	206, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 189, 190, 192, 191, 203, 204, 205, 206, 0,
	0, 0, 0, 0, 201, 202, 200, 193, 194, 195,
	196, 197, 198, 199, 0, 0, 0, 0, 0, 0,
	0, 381, 201, 202, 200, 193, 194, 195, 196, 197,
	198, 199, 0, 0, 0, 0, 0, 0, 0, 376,
	189, 190, 192, 191, 203, 204, 205, 206, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 189, 190,
	192, 191, 203, 204, 205, 206, 0, 0, 0, 0,
	0, 201, 202, 200, 193, 194, 195, 196, 197, 198,
	199, 0, 0, 0, 0, 0, 0, 0, 338, 201,
	202, 200, 193, 194, 195, 196, 197, 198, 199, 0,
	0, 0, 0, 0, 465, 189, 190, 192, 191, 203,
	204, 205, 206, 0, 0, 0, 0, 0, 0, 0,
	0, 189, 190, 192, 191, 203, 204, 205, 206, 0,
	0, 0, 0, 0, 0, 0, 201, 202, 200, 193,
	194, 195, 196, 197, 198, 199, 0, 0, 0, 0,
	0, 370, 201, 202, 200, 193, 194, 195, 196, 197,
	198, 199, 0, 0, 0, 0, 0, 290, 189, 190,
	192, 191, 203, 204, 205, 206, 0, 0, 0, 0,
	0, 0, 0, 0, 189, 190, 192, 191, 203, 204,
	205, 206, 0, 0, 0, 0, 0, 0, 0, 201,
	202, 200, 193, 194, 195, 196, 197, 198, 199, 0,
	0, 0, 0, 0, 267, 201, 202, 200, 193, 194,
	195, 196, 197, 198, 199, 0, 0, 0, 0, 0,
	188, 189, 190, 192, 191, 203, 204, 205, 206, 0,
	0, 189, 190, 192, 191, 203, 204, 205, 206, 0,
	0, 189, 190, 192, 191, 0, 0, 205, 206, 0,
	0, 0, 201, 202, 200, 193, 507, 195, 196, 197,
	198, 199, 201, 202, 200, 193, 194, 195, 196, 197,
	198, 199, 201, 202, 200, 193, 194, 195, 196, 197,
	198, 199, 219, 220, 209, 210, 211, 212, 213, 207,
	215, 214, 216, 217, 218, 28, 29, 30, 31, 32,
	33, 34, 35, 28, 29, 30, 31, 32, 33, 34,
	35, 0, 0, 0, 12, 0, 23, 0, 11, 10,
	0, 36, 12, 18, 23, 208, 11, 10, 0, 36,
	0, 0, 0, 17, 0, 0, 0, 0, 0, 0,
	0, 17, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 24, 27, 22, 0,
	21, 0, 0, 0, 24, 27, 22, 0, 21,
}
var yyPact = [...]int{

	2871, -1000, -1000, -1000, 282, -1000, 2879, 328, -1000, -1000,
	32, 294, 1231, -1000, -1000, -1000, -1000, -1000, -38, -48,
	-53, 48, 294, 294, -1000, 294, 47, 294, -1000, -1000,
	-1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	328, 294, -47, -1000, -59, 171, -1000, 46, 226, -1000,
	123, 159, -1000, 294, -1000, -1000, 214, 44, 122, 43,
	141, 41, -1000, -1000, 40, -1000, -46, -1000, -1000, 759,
	294, -65, 226, -1000, 294, -1000, -1000, 1324, 983, -33,
	0, 304, 234, -1000, -1000, -78, 1324, 156, -78, 412,
	-1000, 226, 651, -1000, -1000, 36, 342, 294, 294, 1216,
	121, 120, 2698, 2819, 119, -25, 1622, 34, 759, 31,
	-1000, -1000, -1000, -60, 72, 294, 1514, 1324, 1324, 1324,
	294, 294, -1000, -1000, 1324, 20, 18, 13, 12, -82,
	10, -1000, -1000, -1000, -1000, 294, 8, -1000, -1000, 1324,
	1365, -1000, -1000, -85, -1000, -1000, -1000, -1000, -1000, -1000,
	7, 79, -1000, -1000, -1000, 6, 2682, 1385, 5, -1000,
	-3, -26, 294, -1000, 78, -28, 299, 333, 294, -1000,
	2755, 1324, 294, -1000, -6, 280, -66, -1000, -1000, 393,
	76, 75, 74, 71, 2635, -1000, -1000, -1000, -1000, 1324,
	1324, 1324, 1324, 1324, 1324, 1324, 1324, 1324, 1324, 1324,
	1324, 1324, 1324, 1324, 1324, 1324, 1324, 1324, 1324, 1324,
	1324, 1324, 1324, 1324, 1324, 1324, 1324, 1324, 1324, -1000,
	-1000, -1000, -1000, -56, -1000, -1000, -1000, 2073, 1324, 1175,
	209, -1000, 1324, 154, 1324, 294, 1067, -33, 1324, -1000,
	-1000, 225, -1000, -1000, -1000, -1000, 179, -1000, 2554, -29,
	369, 1473, 363, 348, 1324, 343, -84, 1324, 2196, -87,
	1365, -1000, 2174, -1000, 244, -1000, 178, -1000, -1000, 703,
	-1000, -1000, 214, -34, 68, -7, -75, -1000, 2755, -78,
	-58, -1000, -1000, -10, -1000, -12, -1000, -1000, -1000, -1000,
	-1000, 213, 213, 270, 270, 270, 270, 225, 225, -1000,
	-1000, -1000, 1752, 73, 1833, 2765, 2765, 155, 155, 2619,
	2755, 2755, 2755, 2755, 2755, 2755, 2755, 2755, 2755, 2755,
	2755, -1000, 1324, 245, 2505, 57, 759, 2054, 3, 2487,
	1324, -13, -1000, 643, 1324, -1000, 150, 2438, -85, 527,
	-15, -80, -16, -39, -35, 483, -41, 1324, 2420, 1324,
	-1000, -89, -1000, 1852, 1324, -18, -47, -19, -1000, -1000,
	214, -1000, 56, -20, 294, -21, 1324, 294, -1000, 54,
	-1000, -69, -1000, 281, 2371, 759, 875, 1324, -1000, 759,
	1324, 759, 2755, -85, -1000, 917, 1770, 1324, -1000, -1000,
	283, -1000, -1000, 1324, -60, 2, 312, -1000, -1000, -1000,
	1324, -1000, 1324, 145, 1324, -1000, 1324, 1729, -1000, 2155,
	-91, 1324, -1000, -1000, -1000, -47, -1000, -1000, -1000, -1000,
	-1000, 1811, -1000, -76, -1000, -1000, -1000, 1324, -73, -1000,
	-1000, -50, -1000, 227, 1026, 2572, -1000, 2353, -1000, -1000,
	1688, -1000, -1000, 2755, 2304, -1000, 1324, -1000, -1000, 2004,
	1985, 1324, 751, 1935, -1000, 1324, -1000, 2133, -1000, 294,
	-79, 759, -1000, 759, 206, 1324, 50, -1000, -1000, 1324,
	-1000, 1324, -1000, 2755, 142, -1000, 1324, 2114, 1324, -78,
	759, 759, -70, -1000, -24, -1000, 2286, 1916, 1324, 2237,
	1663, 1324, -1000, 1875, -37, 759, -1000, 759, -1000, 1324,
	-1000, 2755, -1000, 2745, -1000, -1000, 2215, 1663, -1000,
}
var yyPgo = [...]int{

	0, 6, 478, 5, 18, 476, 475, 283, 244, 473,
	19, 0, 33, 471, 12, 8, 14, 463, 11, 462,
	58, 393, 461, 460, 389, 459, 3, 458, 457, 454,
	453, 69, 451, 450, 449, 448, 446, 431, 445, 22,
	2, 316, 425, 40, 15, 9, 7, 510, 444, 17,
	443, 441, 387, 440, 439, 13, 429, 414, 411, 395,
	346, 1, 392,
}
var yyR1 = [...]int{

	0, 56, 33, 33, 32, 32, 24, 24, 29, 29,
	29, 29, 29, 29, 29, 29, 29, 29, 29, 52,
	23, 23, 58, 23, 43, 43, 43, 43, 10, 10,
	10, 10, 19, 19, 25, 25, 25, 26, 26, 26,
	26, 26, 26, 26, 26, 57, 57, 21, 21, 21,
	46, 46, 46, 46, 22, 22, 22, 22, 22, 22,
	20, 20, 51, 42, 42, 41, 41, 34, 35, 8,
	8, 6, 6, 7, 7, 4, 4, 31, 40, 40,
	39, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 36, 36, 36,
	49, 49, 48, 48, 59, 59, 37, 38, 3, 3,
	2, 2, 5, 5, 61, 61, 60, 45, 45, 53,
	53, 62, 53, 17, 17, 18, 18, 15, 15, 16,
	16, 55, 55, 55, 55, 9, 9, 9, 9, 9,
	9, 9, 9, 9, 9, 9, 9, 9, 9, 9,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 13, 13, 13, 13, 13, 13, 13, 13,
	13, 13, 50, 50, 50, 50, 50, 14, 14, 14,
	14, 14, 14, 14, 14, 14, 14, 14, 14, 14,
	14, 14, 54, 30, 27, 28, 12, 12, 47, 44,
	44,
}
var yyR2 = [...]int{

	0, 1, 1, 1, 2, 1, 1, 2, 1, 1,
	3, 2, 5, 2, 1, 1, 1, 1, 1, 2,
	2, 3, 0, 5, 1, 1, 1, 4, 1, 1,
	2, 1, 1, 2, 1, 2, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 6, 7, 2, 2, 5,
	2, 3, 4, 5, 4, 5, 4, 5, 6, 5,
	1, 3, 2, 1, 2, 1, 2, 4, 5, 1,
	2, 1, 2, 5, 6, 2, 4, 0, 1, 2,
	1, 1, 5, 3, 3, 3, 3, 3, 2, 2,
	2, 2, 4, 2, 2, 3, 5, 5, 7, 9,
	4, 5, 7, 5, 1, 5, 8, 1, 1, 1,
	1, 2, 5, 4, 1, 1, 3, 7, 3, 4,
	1, 3, 7, 11, 0, 1, 0, 0, 3, 2,
	3, 0, 5, 0, 1, 3, 5, 0, 1, 1,
	3, 3, 5, 4, 4, 4, 4, 8, 6, 4,
	10, 8, 6, 4, 6, 6, 8, 4, 6, 8,
	1, 1, 4, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 2, 2, 2, 2, 2, 2, 1, 1,
	3, 4, 4, 4, 4, 6, 4, 1, 1, 1,
	1, 1, 2, 2, 4, 5, 4, 5, 2, 4,
	1, 1, 7, 9, 3, 5, 1, 3, 1, 2,
	3,
}
var yyChk = [...]int{

	-1000, -56, -33, -32, -24, -42, -29, -34, -23, -21,
	28, 27, 23, -57, -37, -38, -5, 42, 32, -52,
	-22, 79, 77, 25, 75, -26, -47, 76, 4, 5,
	6, 7, 8, 9, 10, 11, 30, -42, -24, -41,
	-35, 17, -47, -4, 106, -47, -21, -52, 106, 102,
	-44, -58, 103, 105, -4, 102, 103, -47, -3, -60,
	-47, -60, -47, 103, -47, -41, -47, -4, 107, -31,
	86, -8, -6, -7, 96, -47, 102, 86, -31, -47,
	-46, 40, 98, 103, 102, 103, 86, 100, 103, -31,
	103, 106, -40, -1, 102, 26, 17, 19, 108, 20,
	24, 74, -11, -12, -53, -31, 64, 66, 67, 68,
	-37, -13, -9, -47, -26, 25, 93, 98, 99, 97,
	43, 44, -50, -14, 103, 12, 29, 16, 15, 13,
	14, -54, -30, -27, -28, 100, 78, -10, 41, 90,
	111, -25, -19, -43, 35, 38, 39, 40, 31, 33,
	34, -47, 107, -8, -7, -31, -11, -12, -26, 104,
	-20, -51, -26, -44, 104, 30, 40, -31, -61, 110,
	-11, 86, -61, 104, -20, -31, -8, 107, -1, 103,
	-47, 32, -47, -47, -11, 102, 102, 102, 102, 56,
	57, 59, 58, 90, 91, 92, 93, 94, 95, 96,
	89, 87, 88, 60, 61, 62, 63, 50, 86, 45,
	46, 47, 48, 49, 52, 51, 53, 54, 55, 43,
	44, 102, -4, -36, 69, 70, 71, -11, 103, 103,
	-39, -1, 103, -55, 103, 80, 111, -47, 103, 39,
	35, -11, -11, -11, -11, -12, -47, -12, -11, -26,
	103, 103, 103, 103, 111, 103, -47, 103, -11, -15,
	111, -16, -11, -55, 103, 102, 103, 102, 104, 105,
	-47, 102, 105, 30, 104, -20, -2, -3, -11, -45,
	-47, 104, 104, -20, 107, -43, 102, 102, 102, 102,
	102, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, 106, 103, -4, -11, -15, 104, -11, 68, -11,
	86, -15, -47, -11, 109, -44, -62, -11, 104, 104,
	13, 13, -15, 13, 13, -11, 13, 111, -11, 105,
	112, -17, -18, -11, 105, 35, 104, -20, -20, -46,
	105, 102, 104, -61, 110, -61, 86, 110, 104, 104,
	102, -49, -48, -31, -11, 65, 104, 102, -39, 104,
	103, 104, -11, 104, 112, 109, -11, 86, 104, -55,
	-12, -10, -14, 103, -47, 29, 93, 104, 104, 104,
	105, 104, 105, 112, 105, 104, 105, -11, 104, -11,
	112, 109, -16, 104, -4, 104, -46, 102, 104, -3,
	104, -11, -45, -47, 102, 107, -49, 72, -59, 73,
	32, 104, -39, -39, 111, -11, -39, -11, -39, -55,
	-11, 112, 112, -11, -11, -55, 103, 39, 35, -11,
	-11, 86, -11, -11, 112, 105, 112, -11, -4, 110,
	-15, 109, 106, 65, -11, 102, 104, 112, 104, 105,
	104, 105, 104, -11, 112, 104, 105, -11, 105, -45,
	109, -40, -49, -39, -15, 102, -11, -11, 86, -11,
	91, 105, -18, -11, -61, -40, 107, 104, 104, 105,
	104, -11, 104, -11, 104, -39, -11, 91, 104,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 63, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 18, 0, 22,
	0, 0, 0, 126, 126, 0, 0, 0, 37, 38,
	39, 40, 41, 42, 43, 44, 228, 4, 7, 64,
	65, 0, 0, 11, 77, 0, 13, 0, 0, 20,
	0, 0, 77, 0, 47, 48, 0, 0, 0, 0,
	0, 0, 19, 77, 0, 66, 0, 10, 75, 77,
	0, 0, 69, 71, 0, 77, 21, 0, 0, 229,
	0, 0, 0, 77, 116, 124, 0, 0, 124, 0,
	77, 0, 77, 78, 81, 0, 0, 0, 0, 0,
	0, 0, 0, 211, 0, 0, 0, 0, 77, 0,
	104, 160, 161, 226, 0, 0, 0, 0, 0, 0,
	0, 0, 198, 199, 0, 0, 0, 0, 0, 0,
	0, 207, 208, 209, 210, 0, 0, 220, 221, 0,
	137, 28, 29, 31, 34, 36, 32, 24, 25, 26,
	0, 0, 67, 70, 72, 0, 0, 211, 0, 56,
	0, 60, 0, 230, 0, 50, 0, 0, 0, 125,
	118, 0, 127, 54, 0, 0, 0, 76, 79, 0,
	0, 0, 0, 0, 0, 88, 89, 90, 91, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 212,
	213, 93, 94, 0, 107, 108, 109, 0, 0, 137,
	0, 80, 0, 218, 137, 0, 0, -2, 0, 32,
	34, 192, 193, 194, 195, 196, 226, 197, 0, 0,
	0, 137, 0, 0, 0, 0, 0, 0, 0, 0,
	133, 138, 139, 30, 0, 12, 0, 23, 59, 0,
	62, 49, 0, 51, 0, 0, 124, 120, 119, 124,
	0, 57, 55, 0, 68, 0, 83, 84, 85, 86,
	87, 174, 175, 176, 177, 178, 179, 180, 181, 182,
	183, 184, 185, 186, 187, 188, 189, 190, 191, 0,
	163, 164, 165, 166, 167, 168, 169, 170, 171, 172,
	173, 77, 0, 95, 0, 0, 77, 139, 0, 0,
	0, 0, 227, 0, 0, 130, 0, 0, 200, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	224, 0, 134, 139, 0, 0, 0, 0, 61, 52,
	0, 45, 0, 0, 125, 0, 0, 127, 58, 0,
	92, 0, -2, 0, 0, 77, -2, 0, 100, 77,
	0, 77, 162, 216, 141, 0, 0, 0, 206, 201,
	202, 203, 204, 0, 226, 0, 0, 145, 146, 214,
	0, 149, 0, 153, 0, 157, 0, 0, 219, 0,
	0, 0, 140, 27, 73, 0, 53, 46, 117, 121,
	122, 0, 128, 0, 82, 105, 111, 137, 0, 114,
	115, 0, 96, 97, 137, 0, 101, 0, 103, 217,
	0, 143, 144, 132, 0, 218, 137, 33, 35, 0,
	0, 0, 0, 0, 215, 0, 225, 135, 74, 127,
	0, 77, 77, 77, 0, 137, 0, 142, 205, 0,
	148, 0, 152, 155, 154, 158, 0, 0, 0, 124,
	77, -2, 0, 98, 0, 102, 0, 0, 0, 0,
	222, 0, 136, 0, 0, -2, 106, 77, 147, 0,
	151, 156, 159, 0, 123, 99, 0, 223, 150,
}
var yyTok1 = [...]int{

	1, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	110, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 98, 3, 97, 3, 96, 89, 3,
	103, 104, 94, 92, 105, 93, 3, 95, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 109, 102,
	90, 86, 91, 100, 108, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 111, 3, 112, 88, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 106, 87, 107, 99,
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
	82, 83, 84, 85, 101,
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
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = &Script{
				yy:     yyDollar[1],
				States: yyDollar[1].states,
				lexer:  yylex.(*yyLex),
			}
		}
	case 6:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:355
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
//line grammar.y:369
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
//line grammar.y:388
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:393
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:401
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
//line grammar.y:410
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:418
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
//line grammar.y:427
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].function.Inlined = true
			yyVAL.node = yyDollar[2].function
		}
	case 14:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:433
		{
			yyVAL.node = nil
		}
	case 15:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:437
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].statement
		}
	case 16:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:442
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 17:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:447
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &AStatement{yy: yyDollar[1], Node: yyDollar[1].enum}
		}
	case 18:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:452
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 19:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:463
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
//line grammar.y:475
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
//line grammar.y:489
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
//line grammar.y:513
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
//line grammar.y:523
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
//line grammar.y:542
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 25:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:546
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 26:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:550
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 27:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:554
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
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:574
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 29:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:579
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 30:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:584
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
	case 31:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:627
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 32:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:635
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 33:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:640
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 34:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:648
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 35:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:653
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 36:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:658
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 37:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:666
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 38:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:671
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:676
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:681
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:686
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:691
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:696
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 44:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:701
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = MAP
		}
	case 45:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:709
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 46:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:715
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 47:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:725
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 48:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:732
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 49:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:739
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
	case 50:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:763
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 51:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:767
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 52:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:771
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 53:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:775
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 54:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:783
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 55:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:788
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 56:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:793
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 57:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:798
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 58:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:804
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 59:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:810
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 60:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:819
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 61:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:827
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 62:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:838
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 63:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:846
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 64:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:854
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 65:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:865
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 66:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:873
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 67:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:884
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.state = &State{
				yy:     yyDollar[1],
				Name:   "default",
				Events: yyDollar[3].events,
			}
			yyVAL.state.add()
		}
	case 68:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:897
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.state = &State{
				yy:     yyDollar[1],
				Name:   yyDollar[2].sval,
				Events: yyDollar[4].events,
			}
			yyVAL.state.add()
		}
	case 69:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:910
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 70:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:918
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 71:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:927
		{
			yyVAL.event = yyDollar[1].event
		}
	case 72:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:931
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 73:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:939
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.event = &Event{
				yy:   yyDollar[1],
				Name: yyDollar[1].sval,
				Body: yyDollar[5].block,
			}
		}
	case 74:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:948
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.event = &Event{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[4].function.Parameters,
				Body:       yyDollar[6].block,
			}
		}
	case 75:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:962
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 76:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:967
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			if yyDollar[3].statementlist == nil {
				panic(fmt.Sprintf("%s:%d: I am nil", yyVAL.file, yyVAL.line))
			}
			yyVAL.block = yyDollar[1].newBlock(yyDollar[3].statementlist.Statements)
		}
	case 77:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:978
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 78:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:988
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
	case 79:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1003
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
	case 80:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1019
		{
			setScope(&yyVAL, yylex, yyDollar)
			if s, ok := yyDollar[1].anything.(Statement); ok {
				yyVAL.statement = s
				break
			}
			yyVAL.statement = &EmptyStatement{yy: yyDollar[1]}
			yyDollar[1].Errorf("must be a single statement")
		}
	case 81:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1031
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 82:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1036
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
	case 83:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1048
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 84:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1056
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 85:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1064
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 86:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1072
		{
			setScope(&yyVAL, yylex, yyDollar)
			n := &Label{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
			yyVAL.anything = n
			yyDollar[1].addIdentifier(0, yyDollar[2].sval, n)
		}
	case 87:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1082
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 88:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1090
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 89:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1097
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 90:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1104
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 91:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1111
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 92:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1116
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
	case 93:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1130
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
	case 94:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1143
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 95:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1148
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
				Body: yyDollar[3].block,
			}
		}
	case 96:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1157
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
				Body: yyDollar[3].block,
				Else: yyDollar[5].statement,
			}
		}
	case 97:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1167
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 98:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1176
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
				Else: yyDollar[7].statement,
			}
		}
	case 99:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:1186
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
	case 100:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1201
		{
			setScope(&yyVAL, yylex, yyDollar)
			// This is the Go synonym for while (TRUE)
			yyVAL.anything = &While{
				yy:   yyDollar[1],
				Expr: True,
				Body: yyDollar[4].statement,
			}
		}
	case 101:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1211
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
	case 102:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1224
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Do{
				yy:   yyDollar[1],
				Expr: yyDollar[5].expression,
				Body: yyDollar[2].statement,
			}
		}
	case 103:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1233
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
	case 104:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1245
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 105:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1250
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 106:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1256
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 107:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1266
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 108:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1271
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 109:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1276
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 110:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1284
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 111:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1292
		{
			setScope(&yyVAL, yylex, yyDollar)
			cases := append([]*Case{yyDollar[1].switchcase}, yyDollar[2].switcher.Cases...)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: cases,
			}
		}
	case 112:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1304
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Exprs:      yyDollar[3].exprlist.Exprs,
				Statements: yyDollar[5].statementlist,
			}
		}
	case 113:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1313
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 116:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1329
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 117:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1337
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 118:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1346
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := constEval(yyDollar[3].expression)
			if v == nil {
				yyDollar[3].Errorf("consts must be constants: %T", yyDollar[3].expression)
				v = yyDollar[3].expression
			}
			yyVAL.statement = yyDollar[1].newConst(yyDollar[1].sval, v)
		}
	case 119:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1356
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
	case 120:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1373
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 121:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1381
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 122:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1390
		{
			setScope(&yyVAL, yylex, yyDollar)
			var s []*Const
			for i, n := range yyDollar[5].strings {
				s = append(s, yyDollar[5].newConst(n, &IntConstant{yy: yyDollar[5], Val: int32(i)}))
			}
			yyVAL.enum = &Enum{yy: yyDollar[1], Enums: s}
		}
	case 123:
		yyDollar = yyS[yypt-11 : yypt+1]
//line grammar.y:1399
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
	case 124:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1420
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 125:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1427
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 126:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1434
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = true
		}
	case 127:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1446
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 128:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1454
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 129:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1462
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
	case 130:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1475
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
	case 131:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1497
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}

			yyDollar[1].addIdentifier(yyDollar[1].keyword, yyDollar[2].sval, yyVAL.variabledecl)
		}
	case 132:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1508
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 133:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1518
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = &Map{yy: yyVAL}
		}
	case 134:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1525
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = yyDollar[1].exprmap
		}
	case 135:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1532
		{
			setScope(&yyVAL, yylex, yyDollar)
			me := &MapEntry{
				yy:    yyDollar[1],
				Key:   yyDollar[1].expression,
				Value: yyDollar[3].expression,
			}
			yyVAL.exprmap = &Map{yy: yyDollar[1], Map: []Expression{me}}
		}
	case 136:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1542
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
	case 137:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1556
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 138:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1563
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 139:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1571
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 140:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1576
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 141:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1585
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 142:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1593
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[4].expression,
			}
		}
	case 143:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1602
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  &IntConstant{yy: yyDollar[1], Val: -1},
			}
		}
	case 144:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1611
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
//line grammar.y:1623
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataAvailable",
			}
		}
	case 146:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1631
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataCountKeys",
			}
		}
	case 147:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1639
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 148:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1648
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, End64K},
			}
		}
	case 149:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1657
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{ZeroInt, End64K},
			}
		}
	case 150:
		yyDollar = yyS[yypt-10 : yypt+1]
//line grammar.y:1666
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, yyDollar[9].expression},
			}
		}
	case 151:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1675
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, End64K},
			}
		}
	case 152:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1684
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, ZeroInt, End64K},
			}
		}
	case 153:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1693
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataRead",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 154:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1702
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataReadProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[5].expression},
			}
		}
	case 155:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1711
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWrite",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[6].expression},
			}
		}
	case 156:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1720
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWriteProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[8].expression, yyDollar[5].expression},
			}
		}
	case 157:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1729
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataReset",
			}
		}
	case 158:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1737
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDelete",
				Parameters: []Expression{yyDollar[5].expression},
			}
		}
	case 159:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1746
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDeleteProtected",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 162:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1760
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkList(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyDollar[2].slice.Value = yyDollar[4].expression
			yyVAL.expression = yyDollar[2].slice
		}
	case 163:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1769
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    '=',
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
				Op:    KeyWord(ADD_ASSIGN),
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
				yy:    yyDollar[2],
				Op:    KeyWord(SUB_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 166:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1799
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MUL_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 167:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1809
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(DIV_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 168:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1819
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MOD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 169:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1829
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
	case 170:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1844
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
	case 171:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1859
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
	case 172:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1874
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
	case 173:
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
					Op:    SHIFT_RIGHT,
					Left:  yyDollar[1].expression,
					Right: yyDollar[3].expression,
				},
			}
		}
	case 174:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1904
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 175:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1909
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 176:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1914
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 177:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1919
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 178:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1924
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 179:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1929
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 180:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1934
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 181:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1939
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 182:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1944
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 183:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1949
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 184:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1954
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 185:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1959
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 186:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1964
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 187:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1969
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 188:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1974
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 189:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1979
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 190:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1984
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 191:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1989
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 192:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1997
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
	case 193:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2013
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '!',
				Right: yyDollar[2].expression,
			}
		}
	case 194:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2022
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '~',
				Right: yyDollar[2].expression,
			}
		}
	case 195:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2031
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 196:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2036
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(INC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 197:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2045
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(DEC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 198:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2054
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 199:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2059
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 200:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2064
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
	case 201:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2076
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 202:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2086
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 203:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2095
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 204:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2104
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 205:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:2113
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[5].expression,
			}
		}
	case 206:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2122
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[1].keyword,
				Value: yyDollar[3].expression,
			}
		}
	case 207:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2134
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 208:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2139
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 209:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2144
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 210:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2149
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].dict
		}
	case 211:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2154
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 212:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2159
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 213:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2168
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 214:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2177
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
	case 215:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2189
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "__mapExists",
				Parameters: []Expression{yyDollar[2].newLValue(yyDollar[2].sval), yyDollar[4].expression},
			}
		}
	case 216:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2198
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 217:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2207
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
	case 218:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2218
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 219:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2226
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].Errorf("print is an internal LL function")
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "print",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 220:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2236
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 221:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2241
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &FormattedString{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 222:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2249
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.vector = &Vector{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
			}
		}
	case 223:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:2262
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
	case 224:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2276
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
	case 225:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2293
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
	case 226:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2312
		{
			setScope(&yyVAL, yylex, yyDollar)
			if c := yyDollar[1].lookupConst(yyDollar[1].sval); c != nil {
				yyVAL.expression = c
			} else {
				yyVAL.expression = yyDollar[1].newLValue(yyDollar[1].sval)
			}
		}
	case 227:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2321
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
	case 228:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2364
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 229:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2373
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 230:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2379
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
