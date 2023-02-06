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
const INTEGER_CONSTANT = 57376
const INTEGER_TRUE = 57377
const INTEGER_FALSE = 57378
const LINE = 57379
const FP_CONSTANT = 57380
const STRING_CONSTANT = 57381
const FORMATTED_STRING = 57382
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
const ENUM = 57416
const VOID = 57417
const EVENT_DECL = 57418
const PRINT = 57419
const GETPRIMS = 57420
const PERIOD = 57421
const TOUCH_INVALID_VECTOR = 57422
const TOUCH_INVALID_TEXCOORD = 57423
const LOWER_THAN_IF_ELSE = 57424
const LOWER_THAN_IF = 57425
const LOWER_THAN_ELSE = 57426
const INITIALIZER = 57427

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
	-1, 236,
	101, 128,
	-2, 130,
	-1, 369,
	106, 109,
	-2, 76,
	-1, 373,
	68, 76,
	69, 76,
	70, 76,
	105, 76,
	-2, 199,
	-1, 477,
	68, 76,
	69, 76,
	70, 76,
	105, 76,
	-2, 112,
	-1, 491,
	68, 76,
	69, 76,
	70, 76,
	105, 76,
	-2, 111,
}

const yyNprod = 230
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 3016

var yyAct = [...]int{

	102, 167, 92, 157, 25, 58, 230, 80, 258, 277,
	25, 350, 123, 386, 137, 260, 25, 368, 43, 234,
	452, 50, 229, 407, 395, 348, 235, 363, 345, 253,
	476, 253, 168, 156, 364, 361, 457, 492, 421, 54,
	143, 282, 233, 223, 224, 225, 320, 151, 36, 319,
	235, 364, 68, 55, 458, 44, 91, 44, 159, 49,
	52, 67, 53, 402, 403, 398, 397, 500, 48, 105,
	399, 357, 53, 114, 237, 337, 93, 270, 155, 493,
	44, 267, 161, 416, 414, 411, 396, 169, 394, 380,
	171, 366, 365, 161, 359, 279, 114, 266, 163, 177,
	183, 162, 36, 103, 442, 377, 237, 226, 264, 256,
	254, 252, 114, 251, 69, 250, 249, 240, 241, 242,
	243, 231, 78, 44, 221, 247, 103, 232, 248, 228,
	178, 90, 88, 89, 85, 83, 52, 63, 56, 481,
	257, 261, 103, 420, 413, 154, 374, 358, 173, 287,
	286, 285, 284, 166, 244, 246, 269, 262, 263, 220,
	174, 186, 28, 29, 30, 31, 32, 33, 34, 35,
	161, 276, 185, 275, 237, 84, 76, 484, 161, 36,
	71, 28, 29, 30, 31, 32, 33, 34, 35, 289,
	290, 291, 292, 293, 294, 295, 296, 297, 298, 299,
	300, 301, 302, 303, 304, 305, 306, 307, 308, 309,
	310, 311, 312, 313, 314, 315, 316, 317, 318, 283,
	447, 86, 384, 81, 328, 273, 170, 77, 322, 325,
	70, 248, 327, 281, 261, 87, 331, 323, 335, 196,
	197, 198, 329, 234, 74, 321, 194, 195, 196, 197,
	198, 261, 73, 152, 343, 326, 459, 346, 333, 340,
	351, 353, 372, 218, 219, 148, 165, 149, 161, 204,
	205, 161, 175, 147, 426, 39, 360, 18, 356, 362,
	280, 82, 28, 29, 30, 31, 32, 33, 34, 35,
	36, 28, 29, 30, 31, 32, 33, 34, 35, 194,
	195, 196, 197, 198, 271, 188, 189, 191, 190, 202,
	203, 204, 205, 423, 425, 444, 65, 41, 36, 443,
	180, 371, 164, 354, 59, 344, 355, 153, 114, 379,
	342, 341, 338, 383, 334, 424, 200, 201, 199, 192,
	193, 194, 195, 196, 197, 198, 404, 375, 406, 61,
	389, 51, 388, 261, 401, 4, 19, 9, 103, 110,
	14, 400, 38, 13, 417, 412, 14, 415, 409, 47,
	46, 387, 410, 1, 418, 431, 114, 114, 433, 5,
	114, 272, 114, 436, 37, 439, 131, 422, 104, 370,
	172, 440, 160, 122, 435, 428, 429, 369, 445, 432,
	446, 434, 448, 15, 449, 441, 103, 103, 222, 453,
	103, 40, 103, 28, 29, 30, 31, 32, 33, 34,
	35, 191, 190, 7, 261, 204, 205, 2, 3, 132,
	454, 460, 456, 6, 134, 133, 141, 8, 20, 370,
	142, 349, 111, 261, 112, 72, 16, 274, 469, 0,
	0, 340, 473, 192, 193, 194, 195, 196, 197, 198,
	477, 114, 261, 114, 93, 475, 482, 0, 483, 0,
	480, 0, 0, 485, 0, 489, 478, 490, 0, 491,
	114, 114, 479, 93, 177, 497, 488, 294, 499, 0,
	0, 103, 0, 103, 0, 114, 502, 114, 177, 0,
	0, 0, 0, 0, 294, 0, 113, 26, 0, 0,
	103, 103, 158, 26, 0, 0, 501, 42, 45, 26,
	0, 0, 0, 0, 0, 103, 0, 103, 370, 57,
	60, 0, 62, 0, 64, 188, 189, 191, 190, 202,
	203, 204, 205, 0, 0, 0, 0, 0, 66, 0,
	0, 0, 0, 0, 0, 75, 0, 0, 0, 0,
	79, 0, 0, 0, 0, 0, 200, 201, 199, 192,
	193, 194, 195, 196, 197, 198, 0, 150, 0, 75,
	0, 75, 0, 0, 352, 0, 0, 0, 382, 0,
	0, 381, 0, 0, 0, 0, 0, 0, 75, 0,
	0, 0, 0, 179, 181, 182, 0, 0, 0, 188,
	189, 191, 190, 0, 0, 204, 205, 0, 0, 0,
	0, 236, 60, 0, 0, 0, 0, 245, 245, 28,
	29, 30, 31, 32, 33, 34, 35, 0, 0, 0,
	0, 0, 255, 192, 193, 194, 195, 196, 197, 198,
	28, 29, 30, 31, 32, 33, 34, 35, 125, 129,
	130, 128, 127, 96, 0, 97, 99, 0, 268, 0,
	100, 115, 95, 0, 60, 126, 36, 148, 278, 149,
	144, 0, 0, 145, 146, 147, 138, 0, 120, 121,
	0, 0, 0, 188, 189, 191, 190, 202, 203, 204,
	205, 0, 0, 0, 0, 0, 0, 0, 0, 106,
	0, 107, 108, 109, 0, 0, 0, 0, 0, 101,
	0, 0, 0, 136, 200, 201, 199, 192, 193, 194,
	195, 196, 197, 198, 0, 139, 0, 0, 116, 0,
	0, 330, 119, 117, 118, 135, 382, 94, 124, 381,
	0, 0, 176, 98, 0, 0, 140, 28, 29, 30,
	31, 32, 33, 34, 35, 125, 129, 130, 128, 127,
	96, 0, 97, 99, 0, 0, 0, 100, 115, 95,
	0, 0, 126, 36, 148, 0, 149, 144, 0, 0,
	145, 146, 147, 138, 0, 120, 121, 0, 0, 0,
	188, 189, 191, 190, 202, 203, 204, 205, 0, 0,
	0, 0, 0, 0, 0, 0, 106, 0, 107, 108,
	109, 0, 0, 0, 0, 0, 101, 0, 0, 0,
	136, 200, 201, 199, 192, 193, 194, 195, 196, 197,
	198, 0, 139, 0, 391, 116, 0, 0, 0, 119,
	117, 118, 135, 0, 94, 124, 470, 0, 0, 0,
	98, 0, 0, 140, 0, 0, 0, 0, 60, 0,
	0, 419, 28, 29, 30, 31, 32, 33, 34, 35,
	125, 129, 130, 128, 127, 96, 0, 97, 99, 0,
	0, 0, 100, 115, 95, 0, 0, 126, 36, 148,
	0, 149, 144, 0, 0, 145, 146, 147, 138, 0,
	120, 121, 0, 28, 29, 30, 31, 32, 33, 34,
	35, 125, 129, 130, 128, 127, 0, 0, 0, 0,
	0, 106, 0, 107, 108, 109, 0, 0, 126, 36,
	148, 101, 149, 144, 0, 136, 145, 146, 147, 138,
	0, 120, 121, 0, 0, 0, 0, 139, 0, 0,
	116, 0, 419, 0, 119, 117, 118, 135, 0, 94,
	124, 0, 0, 0, 0, 98, 0, 0, 430, 0,
	0, 0, 0, 0, 0, 0, 136, 28, 29, 30,
	31, 32, 33, 34, 35, 0, 0, 0, 139, 0,
	0, 116, 0, 0, 0, 119, 117, 118, 135, 0,
	0, 124, 0, 36, 0, 0, 0, 0, 0, 140,
	437, 28, 29, 30, 31, 32, 33, 34, 35, 125,
	129, 130, 128, 127, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 126, 36, 148, 0,
	149, 144, 0, 0, 145, 146, 147, 138, 27, 120,
	121, 21, 28, 29, 30, 31, 32, 33, 34, 35,
	125, 129, 130, 128, 127, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 126, 36, 148,
	0, 149, 144, 0, 136, 145, 146, 147, 138, 0,
	120, 121, 0, 0, 0, 0, 139, 0, 0, 116,
	0, 0, 0, 119, 117, 118, 135, 0, 0, 124,
	0, 0, 0, 0, 0, 332, 0, 259, 0, 0,
	0, 0, 0, 0, 0, 136, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 139, 0, 0,
	116, 0, 0, 0, 119, 117, 118, 135, 0, 0,
	124, 0, 0, 0, 0, 0, 332, 0, 140, 28,
	29, 30, 31, 32, 33, 34, 35, 125, 129, 130,
	128, 127, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 126, 36, 148, 0, 149, 144,
	0, 0, 145, 146, 147, 138, 0, 120, 121, 0,
	28, 29, 30, 31, 32, 33, 34, 35, 125, 129,
	130, 128, 127, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 126, 36, 148, 0, 149,
	144, 0, 136, 145, 146, 147, 138, 0, 120, 121,
	0, 0, 0, 0, 139, 0, 0, 116, 0, 0,
	0, 119, 117, 118, 135, 0, 0, 124, 324, 0,
	0, 0, 0, 0, 0, 140, 0, 0, 0, 0,
	0, 0, 0, 136, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 139, 0, 0, 116, 0,
	0, 0, 119, 117, 118, 135, 0, 184, 124, 0,
	0, 0, 0, 0, 0, 0, 140, 28, 29, 30,
	31, 32, 33, 34, 35, 125, 129, 130, 128, 127,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 126, 36, 148, 0, 149, 144, 0, 0,
	145, 146, 147, 138, 0, 120, 121, 0, 28, 29,
	30, 31, 32, 33, 34, 35, 125, 129, 130, 128,
	127, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 126, 36, 148, 0, 149, 144, 0,
	136, 145, 146, 147, 138, 0, 120, 121, 0, 0,
	0, 0, 139, 0, 0, 116, 0, 0, 0, 119,
	117, 118, 135, 0, 0, 124, 218, 219, 208, 209,
	210, 211, 212, 140, 214, 213, 215, 216, 217, 0,
	0, 136, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 139, 0, 0, 116, 0, 0, 0,
	119, 117, 118, 135, 0, 0, 124, 0, 0, 207,
	0, 0, 0, 0, 259, 28, 29, 30, 31, 32,
	33, 34, 35, 125, 339, 130, 128, 127, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	126, 36, 148, 0, 149, 144, 0, 0, 145, 146,
	147, 138, 0, 120, 121, 0, 28, 29, 30, 31,
	32, 33, 34, 35, 125, 129, 130, 128, 127, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 126, 36, 148, 0, 149, 239, 0, 136, 145,
	238, 147, 138, 0, 120, 121, 0, 0, 0, 0,
	139, 0, 0, 116, 0, 0, 0, 119, 117, 118,
	135, 0, 0, 124, 0, 0, 0, 0, 0, 0,
	0, 140, 0, 0, 0, 0, 0, 0, 0, 136,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 139, 0, 0, 116, 0, 0, 0, 119, 117,
	118, 135, 0, 0, 124, 0, 0, 0, 0, 0,
	0, 0, 140, 28, 29, 30, 31, 32, 33, 34,
	35, 125, 129, 130, 128, 127, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 126, 36,
	148, 0, 149, 144, 0, 0, 145, 146, 147, 138,
	0, 120, 121, 0, 28, 29, 30, 31, 32, 33,
	34, 35, 125, 129, 130, 128, 127, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 126,
	36, 148, 0, 149, 144, 0, 136, 145, 146, 147,
	138, 0, 120, 121, 0, 0, 0, 0, 139, 0,
	0, 116, 0, 0, 0, 119, 117, 118, 135, 0,
	0, 227, 0, 0, 0, 0, 0, 0, 0, 140,
	0, 0, 0, 0, 0, 0, 0, 136, 0, 0,
	188, 189, 191, 190, 202, 203, 204, 205, 0, 0,
	0, 0, 0, 0, 0, 0, 119, 117, 118, 135,
	0, 0, 124, 0, 0, 0, 0, 0, 0, 0,
	140, 200, 201, 199, 192, 193, 194, 195, 196, 197,
	198, 188, 189, 191, 190, 202, 203, 204, 205, 0,
	0, 0, 0, 0, 0, 0, 463, 218, 219, 208,
	209, 210, 211, 212, 206, 214, 213, 215, 216, 217,
	0, 0, 200, 201, 199, 192, 193, 194, 195, 196,
	197, 198, 188, 189, 191, 190, 202, 203, 204, 205,
	0, 0, 0, 0, 0, 0, 0, 450, 0, 0,
	207, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 200, 201, 199, 192, 193, 194, 195,
	196, 197, 198, 188, 189, 191, 190, 202, 203, 204,
	205, 0, 0, 0, 0, 0, 0, 0, 438, 0,
	0, 0, 0, 0, 0, 0, 188, 189, 191, 190,
	0, 0, 204, 205, 200, 201, 199, 192, 193, 194,
	195, 196, 197, 198, 188, 189, 191, 190, 202, 203,
	204, 205, 0, 0, 0, 0, 0, 455, 201, 199,
	192, 193, 194, 195, 196, 197, 198, 188, 189, 191,
	190, 202, 203, 204, 205, 200, 201, 199, 192, 193,
	194, 195, 196, 197, 198, 0, 0, 0, 0, 0,
	0, 0, 0, 352, 0, 0, 0, 408, 200, 201,
	199, 192, 193, 194, 195, 196, 197, 198, 392, 36,
	148, 0, 149, 144, 0, 0, 145, 146, 147, 138,
	408, 0, 0, 0, 0, 0, 188, 189, 191, 190,
	202, 203, 204, 205, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 136, 200, 201, 199,
	192, 193, 194, 195, 196, 197, 198, 0, 139, 0,
	0, 393, 0, 0, 496, 495, 0, 0, 135, 0,
	0, 390, 0, 0, 0, 0, 0, 0, 0, 140,
	188, 189, 191, 190, 202, 203, 204, 205, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 188,
	189, 191, 190, 202, 203, 204, 205, 0, 0, 0,
	0, 200, 201, 199, 192, 193, 194, 195, 196, 197,
	198, 0, 0, 0, 0, 0, 0, 0, 471, 472,
	200, 201, 199, 192, 193, 194, 195, 196, 197, 198,
	0, 0, 0, 0, 0, 0, 0, 468, 467, 188,
	189, 191, 190, 202, 203, 204, 205, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 188, 189,
	191, 190, 202, 203, 204, 205, 0, 0, 0, 0,
	200, 201, 199, 192, 193, 194, 195, 196, 197, 198,
	0, 0, 0, 0, 0, 0, 0, 466, 465, 200,
	201, 199, 192, 193, 194, 195, 196, 197, 198, 0,
	0, 0, 0, 0, 0, 0, 376, 352, 188, 189,
	191, 190, 202, 203, 204, 205, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 188, 189,
	191, 190, 202, 203, 204, 205, 0, 0, 0, 200,
	201, 199, 192, 193, 194, 195, 196, 197, 198, 188,
	189, 191, 190, 202, 203, 204, 205, 0, 44, 200,
	201, 199, 192, 486, 194, 195, 196, 197, 198, 188,
	189, 191, 190, 202, 203, 204, 205, 487, 0, 0,
	200, 201, 199, 192, 193, 194, 195, 196, 197, 198,
	188, 189, 191, 190, 202, 203, 204, 205, 474, 0,
	200, 201, 199, 192, 193, 194, 195, 196, 197, 198,
	188, 189, 191, 190, 202, 203, 204, 205, 451, 0,
	0, 200, 201, 199, 192, 193, 194, 195, 196, 197,
	198, 188, 189, 191, 190, 202, 203, 204, 205, 352,
	0, 200, 201, 199, 192, 193, 194, 195, 196, 197,
	198, 188, 189, 191, 190, 202, 203, 204, 205, 347,
	0, 0, 200, 201, 199, 192, 193, 194, 195, 196,
	197, 198, 0, 0, 0, 0, 0, 0, 0, 504,
	0, 0, 200, 201, 199, 192, 193, 194, 195, 196,
	197, 198, 0, 0, 0, 0, 0, 0, 0, 498,
	188, 189, 191, 190, 202, 203, 204, 205, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 188, 189,
	191, 190, 202, 203, 204, 205, 0, 0, 0, 0,
	0, 200, 201, 199, 192, 193, 194, 195, 196, 197,
	198, 0, 0, 0, 0, 0, 0, 0, 494, 200,
	201, 199, 192, 193, 194, 195, 196, 197, 198, 0,
	0, 0, 0, 0, 0, 0, 464, 188, 189, 191,
	190, 202, 203, 204, 205, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 188, 189, 191, 190, 202,
	203, 204, 205, 0, 0, 0, 0, 0, 200, 201,
	199, 192, 193, 194, 195, 196, 197, 198, 0, 0,
	0, 0, 0, 0, 0, 462, 200, 201, 199, 192,
	193, 194, 195, 196, 197, 198, 0, 0, 0, 0,
	0, 0, 0, 427, 188, 189, 191, 190, 202, 203,
	204, 205, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 188, 189, 191, 190, 202, 203, 204, 205,
	0, 0, 0, 0, 0, 200, 201, 199, 192, 193,
	194, 195, 196, 197, 198, 0, 0, 0, 0, 0,
	0, 0, 405, 200, 201, 199, 192, 193, 194, 195,
	196, 197, 198, 0, 0, 0, 0, 0, 0, 0,
	385, 188, 189, 191, 190, 202, 203, 204, 205, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 188,
	189, 191, 190, 202, 203, 204, 205, 0, 0, 0,
	0, 0, 200, 201, 199, 192, 193, 194, 195, 196,
	197, 198, 0, 0, 0, 0, 0, 0, 0, 378,
	200, 201, 199, 192, 193, 194, 195, 196, 197, 198,
	0, 0, 0, 0, 0, 0, 0, 373, 188, 189,
	191, 190, 202, 203, 204, 205, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 188, 189, 191, 190,
	202, 203, 204, 205, 0, 0, 0, 0, 0, 200,
	201, 199, 192, 193, 194, 195, 196, 197, 198, 0,
	0, 0, 0, 0, 0, 0, 336, 200, 201, 199,
	192, 193, 194, 195, 196, 197, 198, 0, 0, 0,
	0, 0, 461, 188, 189, 191, 190, 202, 203, 204,
	205, 0, 0, 0, 0, 0, 0, 0, 0, 188,
	189, 191, 190, 202, 203, 204, 205, 0, 0, 0,
	0, 0, 0, 0, 200, 201, 199, 192, 193, 194,
	195, 196, 197, 198, 0, 0, 0, 0, 0, 367,
	200, 201, 199, 192, 193, 194, 195, 196, 197, 198,
	0, 0, 0, 0, 0, 288, 188, 189, 191, 190,
	202, 203, 204, 205, 0, 0, 0, 0, 0, 0,
	0, 0, 188, 189, 191, 190, 202, 203, 204, 205,
	0, 0, 0, 0, 0, 0, 0, 200, 201, 199,
	192, 193, 194, 195, 196, 197, 198, 0, 0, 0,
	0, 0, 265, 200, 201, 199, 192, 193, 194, 195,
	196, 197, 198, 0, 0, 0, 0, 0, 187, 188,
	189, 191, 190, 202, 203, 204, 205, 0, 0, 188,
	189, 191, 190, 202, 203, 204, 205, 0, 0, 188,
	189, 191, 190, 0, 0, 204, 205, 0, 0, 0,
	200, 201, 199, 192, 503, 194, 195, 196, 197, 198,
	200, 201, 199, 192, 193, 194, 195, 196, 197, 198,
	200, 201, 199, 192, 193, 194, 195, 196, 197, 198,
	188, 189, 191, 190, 0, 0, 204, 205, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 28, 29, 30, 31, 32, 33, 34, 35,
	0, 0, 0, 199, 192, 193, 194, 195, 196, 197,
	198, 12, 0, 23, 0, 11, 10, 0, 36, 0,
	18, 28, 29, 30, 31, 32, 33, 34, 35, 17,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	12, 0, 23, 0, 11, 10, 0, 36, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 17, 0,
	0, 0, 24, 27, 22, 0, 21, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 24, 27, 22, 0, 21,
}
var yyPact = [...]int{

	2908, -1000, -1000, -1000, 245, -1000, 2937, 300, -1000, -1000,
	18, 260, 983, -1000, -1000, -1000, -1000, -1000, -37, -42,
	-48, 36, 260, 260, -1000, 260, 35, 260, -1000, -1000,
	-1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	300, 260, -50, -1000, -54, 145, -1000, 34, 149, -1000,
	75, 142, -1000, 260, -1000, -1000, 184, 33, 74, 32,
	136, 30, -1000, -1000, 29, -1000, -49, -1000, -1000, 753,
	260, -59, 149, -1000, 260, -1000, -1000, 1313, 409, -32,
	-5, 292, 227, -1000, -1000, -77, 1313, 141, -77, 287,
	-1000, 149, 646, -1000, -1000, 28, 288, 260, 260, 1206,
	71, 60, 2727, 1745, 58, -25, 1609, 27, 753, 19,
	-1000, -1000, -1000, -60, 72, 260, 1502, 1313, 1313, 1313,
	260, 260, -1000, -1000, 1313, 14, 13, 11, 9, -81,
	8, -1000, -1000, -1000, -1000, 260, 7, -1000, -1000, 1313,
	1354, -1000, -1000, -84, -1000, -1000, -1000, -1000, -1000, -1000,
	57, -1000, -1000, -1000, 6, 2711, 1374, 4, -1000, -6,
	-23, 260, -1000, 55, -27, 274, 278, 260, -1000, 2784,
	1313, 260, -1000, -8, 177, -65, -1000, -1000, 234, 51,
	50, 49, 48, 2664, -1000, -1000, -1000, -1000, 1313, 1313,
	1313, 1313, 1313, 1313, 1313, 1313, 1313, 1313, 1313, 1313,
	1313, 1313, 1313, 1313, 1313, 1313, 1313, 1313, 1313, 1313,
	1313, 1313, 1313, 1313, 1313, 1313, 1313, 1313, -1000, -1000,
	-1000, -1000, -56, -1000, -1000, -1000, 2123, 1313, 1165, 188,
	-1000, 1313, 139, 1313, 260, 1058, -32, 1313, -1000, -1000,
	146, -1000, -1000, -1000, -1000, 164, -1000, 2583, -28, 319,
	1461, 318, 317, 1313, 312, -82, 1313, 2225, -86, 1354,
	-1000, 2205, -1000, -1000, 158, -1000, -1000, 625, -1000, -1000,
	184, -33, 46, -9, -74, -1000, 2784, -77, -58, -1000,
	-1000, -11, -1000, -12, -1000, -1000, -1000, -1000, -1000, 364,
	364, 208, 208, 208, 208, 146, 146, -1000, -1000, -1000,
	554, 1821, 2835, 2794, 2794, 155, 155, 2648, 2784, 2784,
	2784, 2784, 2784, 2784, 2784, 2784, 2784, 2784, 2784, -1000,
	1313, 198, 2534, 45, 753, 2073, 3, 2516, 1313, -14,
	-1000, 638, 1313, -1000, 137, 2467, -84, 1929, -15, -79,
	-17, -38, -34, 250, -40, 1313, 2449, 1313, -1000, -88,
	-1000, 1839, 1313, -50, -18, -1000, -1000, 184, -1000, 43,
	-19, 260, -20, 1313, 260, -1000, 42, -1000, -68, -1000,
	242, 2400, 753, 868, 1313, -1000, 753, 1313, 753, 2784,
	-84, -1000, 909, 1757, 1313, -1000, -1000, 221, -1000, -1000,
	1313, -60, 2, 281, -1000, -1000, -1000, 1313, -1000, 1313,
	135, 1313, -1000, 1313, 1716, -1000, 2184, -91, 1313, -1000,
	-1000, -50, -1000, -1000, -1000, -1000, -1000, 1798, -1000, -75,
	-1000, -1000, -1000, 1313, -72, -1000, -1000, -51, -1000, 192,
	1017, 2601, -1000, 2382, -1000, -1000, 1675, -1000, -1000, 2784,
	2333, -1000, 1313, -1000, -1000, 2054, 2004, 1313, 745, 1985,
	-1000, 1313, -1000, 2164, -1000, 260, -78, 753, -1000, 753,
	480, 1313, 38, -1000, -1000, 1313, -1000, 1313, -1000, 2784,
	92, -1000, 1313, 2143, 1313, -77, 753, 753, -69, -1000,
	-24, -1000, 2315, 1921, 1313, 2266, 1650, 1313, -1000, 1862,
	-36, 753, -1000, 753, -1000, 1313, -1000, 2784, -1000, 2774,
	-1000, -1000, 2246, 1650, -1000,
}
var yyPgo = [...]int{

	0, 6, 447, 5, 18, 446, 445, 252, 180, 444,
	14, 0, 33, 442, 12, 8, 15, 441, 11, 440,
	58, 357, 438, 437, 355, 436, 3, 435, 434, 433,
	429, 69, 428, 427, 423, 411, 408, 359, 403, 22,
	2, 275, 379, 40, 21, 9, 7, 506, 397, 17,
	393, 392, 356, 388, 386, 13, 373, 363, 351, 335,
	324, 1, 334,
}
var yyR1 = [...]int{

	0, 56, 33, 33, 32, 32, 24, 24, 29, 29,
	29, 29, 29, 29, 29, 29, 29, 29, 29, 52,
	23, 23, 58, 23, 43, 43, 43, 10, 10, 10,
	10, 19, 19, 25, 25, 25, 26, 26, 26, 26,
	26, 26, 26, 26, 57, 57, 21, 21, 21, 46,
	46, 46, 46, 22, 22, 22, 22, 22, 22, 20,
	20, 51, 42, 42, 41, 41, 34, 35, 8, 8,
	6, 6, 7, 7, 4, 4, 31, 40, 40, 39,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 36, 36, 36, 49,
	49, 48, 48, 59, 59, 37, 38, 3, 3, 2,
	2, 5, 5, 61, 61, 60, 45, 45, 53, 53,
	62, 53, 17, 17, 18, 18, 15, 15, 16, 16,
	55, 55, 55, 55, 9, 9, 9, 9, 9, 9,
	9, 9, 9, 9, 9, 9, 9, 9, 9, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 13, 13, 13, 13, 13, 13, 13, 13, 13,
	13, 50, 50, 50, 50, 50, 14, 14, 14, 14,
	14, 14, 14, 14, 14, 14, 14, 14, 14, 14,
	14, 54, 30, 27, 28, 12, 12, 47, 44, 44,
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
	3, 5, 4, 4, 4, 4, 8, 6, 4, 10,
	8, 6, 4, 6, 6, 8, 4, 6, 8, 1,
	1, 4, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 2, 2, 2, 2, 2, 2, 1, 1, 3,
	4, 4, 4, 4, 6, 4, 1, 1, 1, 1,
	1, 2, 2, 4, 5, 4, 5, 2, 4, 1,
	1, 7, 9, 3, 5, 1, 3, 1, 2, 3,
}
var yyChk = [...]int{

	-1000, -56, -33, -32, -24, -42, -29, -34, -23, -21,
	28, 27, 23, -57, -37, -38, -5, 41, 32, -52,
	-22, 78, 76, 25, 74, -26, -47, 75, 4, 5,
	6, 7, 8, 9, 10, 11, 30, -42, -24, -41,
	-35, 17, -47, -4, 105, -47, -21, -52, 105, 101,
	-44, -58, 102, 104, -4, 101, 102, -47, -3, -60,
	-47, -60, -47, 102, -47, -41, -47, -4, 106, -31,
	85, -8, -6, -7, 95, -47, 101, 85, -31, -47,
	-46, 39, 97, 102, 101, 102, 85, 99, 102, -31,
	102, 105, -40, -1, 101, 26, 17, 19, 107, 20,
	24, 73, -11, -12, -53, -31, 63, 65, 66, 67,
	-37, -13, -9, -47, -26, 25, 92, 97, 98, 96,
	42, 43, -50, -14, 102, 12, 29, 16, 15, 13,
	14, -54, -30, -27, -28, 99, 77, -10, 40, 89,
	110, -25, -19, -43, 34, 37, 38, 39, 31, 33,
	-47, 106, -8, -7, -31, -11, -12, -26, 103, -20,
	-51, -26, -44, 103, 30, 39, -31, -61, 109, -11,
	85, -61, 103, -20, -31, -8, 106, -1, 102, -47,
	32, -47, -47, -11, 101, 101, 101, 101, 55, 56,
	58, 57, 89, 90, 91, 92, 93, 94, 95, 88,
	86, 87, 59, 60, 61, 62, 49, 85, 44, 45,
	46, 47, 48, 51, 50, 52, 53, 54, 42, 43,
	101, -4, -36, 68, 69, 70, -11, 102, 102, -39,
	-1, 102, -55, 102, 79, 110, -47, 102, 38, 34,
	-11, -11, -11, -11, -12, -47, -12, -11, -26, 102,
	102, 102, 102, 110, 102, -47, 102, -11, -15, 110,
	-16, -11, -55, 101, 102, 101, 103, 104, -47, 101,
	104, 30, 103, -20, -2, -3, -11, -45, -47, 103,
	103, -20, 106, -43, 101, 101, 101, 101, 101, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, 105,
	102, -4, -11, -15, 103, -11, 67, -11, 85, -15,
	-47, -11, 108, -44, -62, -11, 103, 103, 13, 13,
	-15, 13, 13, -11, 13, 110, -11, 104, 111, -17,
	-18, -11, 104, 103, -20, -20, -46, 104, 101, 103,
	-61, 109, -61, 85, 109, 103, 103, 101, -49, -48,
	-31, -11, 64, 103, 101, -39, 103, 102, 103, -11,
	103, 111, 108, -11, 85, 103, -55, -12, -10, -14,
	102, -47, 29, 92, 103, 103, 103, 104, 103, 104,
	111, 104, 103, 104, -11, 103, -11, 111, 108, -16,
	-4, 103, -46, 101, 103, -3, 103, -11, -45, -47,
	101, 106, -49, 71, -59, 72, 32, 103, -39, -39,
	110, -11, -39, -11, -39, -55, -11, 111, 111, -11,
	-11, -55, 102, 38, 34, -11, -11, 85, -11, -11,
	111, 104, 111, -11, -4, 109, -15, 108, 105, 64,
	-11, 101, 103, 111, 103, 104, 103, 104, 103, -11,
	111, 103, 104, -11, 104, -45, 108, -40, -49, -39,
	-15, 101, -11, -11, 85, -11, 90, 104, -18, -11,
	-61, -40, 106, 103, 103, 104, 103, -11, 103, -11,
	103, -39, -11, 90, 103,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 62, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 18, 0, 22,
	0, 0, 0, 125, 125, 0, 0, 0, 36, 37,
	38, 39, 40, 41, 42, 43, 227, 4, 7, 63,
	64, 0, 0, 11, 76, 0, 13, 0, 0, 20,
	0, 0, 76, 0, 46, 47, 0, 0, 0, 0,
	0, 0, 19, 76, 0, 65, 0, 10, 74, 76,
	0, 0, 68, 70, 0, 76, 21, 0, 0, 228,
	0, 0, 0, 76, 115, 123, 0, 0, 123, 0,
	76, 0, 76, 77, 80, 0, 0, 0, 0, 0,
	0, 0, 0, 210, 0, 0, 0, 0, 76, 0,
	103, 159, 160, 225, 0, 0, 0, 0, 0, 0,
	0, 0, 197, 198, 0, 0, 0, 0, 0, 0,
	0, 206, 207, 208, 209, 0, 0, 219, 220, 0,
	136, 27, 28, 30, 33, 35, 31, 24, 25, 26,
	0, 66, 69, 71, 0, 0, 210, 0, 55, 0,
	59, 0, 229, 0, 49, 0, 0, 0, 124, 117,
	0, 126, 53, 0, 0, 0, 75, 78, 0, 0,
	0, 0, 0, 0, 87, 88, 89, 90, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 211, 212,
	92, 93, 0, 106, 107, 108, 0, 0, 136, 0,
	79, 0, 217, 136, 0, 0, -2, 0, 31, 33,
	191, 192, 193, 194, 195, 225, 196, 0, 0, 0,
	136, 0, 0, 0, 0, 0, 0, 0, 0, 132,
	137, 138, 29, 12, 0, 23, 58, 0, 61, 48,
	0, 50, 0, 0, 123, 119, 118, 123, 0, 56,
	54, 0, 67, 0, 82, 83, 84, 85, 86, 173,
	174, 175, 176, 177, 178, 179, 180, 181, 182, 183,
	184, 185, 186, 187, 188, 189, 190, 0, 162, 163,
	164, 165, 166, 167, 168, 169, 170, 171, 172, 76,
	0, 94, 0, 0, 76, 138, 0, 0, 0, 0,
	226, 0, 0, 129, 0, 0, 199, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 223, 0,
	133, 138, 0, 0, 0, 60, 51, 0, 44, 0,
	0, 124, 0, 0, 126, 57, 0, 91, 0, -2,
	0, 0, 76, -2, 0, 99, 76, 0, 76, 161,
	215, 140, 0, 0, 0, 205, 200, 201, 202, 203,
	0, 225, 0, 0, 144, 145, 213, 0, 148, 0,
	152, 0, 156, 0, 0, 218, 0, 0, 0, 139,
	72, 0, 52, 45, 116, 120, 121, 0, 127, 0,
	81, 104, 110, 136, 0, 113, 114, 0, 95, 96,
	136, 0, 100, 0, 102, 216, 0, 142, 143, 131,
	0, 217, 136, 32, 34, 0, 0, 0, 0, 0,
	214, 0, 224, 134, 73, 126, 0, 76, 76, 76,
	0, 136, 0, 141, 204, 0, 147, 0, 151, 154,
	153, 157, 0, 0, 0, 123, 76, -2, 0, 97,
	0, 101, 0, 0, 0, 0, 221, 0, 135, 0,
	0, -2, 105, 76, 146, 0, 150, 155, 158, 0,
	122, 98, 0, 222, 149,
}
var yyTok1 = [...]int{

	1, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	109, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 97, 3, 96, 3, 95, 88, 3,
	102, 103, 93, 91, 104, 92, 3, 94, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 108, 101,
	89, 85, 90, 99, 107, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 110, 3, 111, 87, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 105, 86, 106, 98,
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
	82, 83, 84, 100,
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
			lex.script = yyDollar[1].script
		}
	case 2:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:315
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = yyDollar[1].script
		}
	case 3:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:320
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
//line grammar.y:332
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
//line grammar.y:342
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
//line grammar.y:354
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
//line grammar.y:368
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
//line grammar.y:387
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:392
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:400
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
//line grammar.y:409
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:417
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
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:451
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 19:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:462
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
//line grammar.y:474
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
//line grammar.y:488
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
//line grammar.y:512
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
//line grammar.y:522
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
//line grammar.y:541
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 25:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:545
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 26:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:549
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 27:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:556
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:561
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 29:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:566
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
//line grammar.y:609
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 31:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:617
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 32:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:622
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 33:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:630
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 34:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:635
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 35:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:640
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 36:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:648
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 37:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:653
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 38:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:658
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:663
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:668
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:673
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:678
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:683
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = MAP
		}
	case 44:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:691
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 45:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:697
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 46:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:707
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 47:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:714
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 48:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:721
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
//line grammar.y:745
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 50:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:749
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 51:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:753
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 52:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:757
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 53:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:765
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 54:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:770
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 55:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:775
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 56:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:780
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 57:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:786
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 58:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:792
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 59:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:801
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 60:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:809
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 61:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:820
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 62:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:828
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 63:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:836
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 64:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:847
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 65:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:855
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 66:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:866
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
//line grammar.y:879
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
//line grammar.y:892
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 69:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:900
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 70:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:909
		{
			yyVAL.event = yyDollar[1].event
		}
	case 71:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:913
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 72:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:921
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
//line grammar.y:930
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
//line grammar.y:944
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 75:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:949
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			if yyDollar[3].statementlist == nil {
				panic(fmt.Sprintf("%s:%d: I am nil", yyVAL.file, yyVAL.line))
			}
			yyVAL.block = yyDollar[1].newBlock(yyDollar[3].statementlist.Statements)
		}
	case 76:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:960
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 77:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:970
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
//line grammar.y:985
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
//line grammar.y:1001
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
//line grammar.y:1013
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 81:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1018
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
//line grammar.y:1030
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 83:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1038
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 84:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1046
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 85:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1054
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
//line grammar.y:1064
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 87:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1072
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 88:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1079
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 89:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1086
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 90:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1093
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 91:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1098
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
//line grammar.y:1112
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
//line grammar.y:1125
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 94:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1130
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
//line grammar.y:1139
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
//line grammar.y:1149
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
//line grammar.y:1158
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
//line grammar.y:1168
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
//line grammar.y:1183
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
//line grammar.y:1193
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
//line grammar.y:1206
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
//line grammar.y:1215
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
//line grammar.y:1227
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 104:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1232
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 105:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1238
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 106:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1248
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 107:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1253
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 108:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1258
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 109:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1266
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 110:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1274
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
//line grammar.y:1286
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
//line grammar.y:1295
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 115:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1311
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 116:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1319
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 117:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1328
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
//line grammar.y:1338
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
//line grammar.y:1355
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 120:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1363
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 121:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1372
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
//line grammar.y:1381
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
//line grammar.y:1402
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 124:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1409
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 125:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1416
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
//line grammar.y:1428
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 127:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1436
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 128:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1444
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
//line grammar.y:1457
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
//line grammar.y:1479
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
//line grammar.y:1490
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 132:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1500
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = &Map{yy: yyVAL}
		}
	case 133:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1507
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = yyDollar[1].exprmap
		}
	case 134:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1514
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
//line grammar.y:1524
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
//line grammar.y:1538
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 137:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1545
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 138:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1553
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 139:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1558
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 140:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1567
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 141:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1575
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
//line grammar.y:1584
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
//line grammar.y:1593
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: &IntConstant{yy: yyDollar[1], Val: 0},
				Stop:  yyDollar[3].expression,
			}
		}
	case 144:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1605
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataAvailable",
			}
		}
	case 145:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1613
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataCountKeys",
			}
		}
	case 146:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1621
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 147:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1630
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, End64K},
			}
		}
	case 148:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1639
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{ZeroInt, End64K},
			}
		}
	case 149:
		yyDollar = yyS[yypt-10 : yypt+1]
//line grammar.y:1648
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, yyDollar[9].expression},
			}
		}
	case 150:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1657
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, End64K},
			}
		}
	case 151:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1666
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, ZeroInt, End64K},
			}
		}
	case 152:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1675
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
//line grammar.y:1684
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
//line grammar.y:1693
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
//line grammar.y:1702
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
//line grammar.y:1711
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataReset",
			}
		}
	case 157:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1719
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDelete",
				Parameters: []Expression{yyDollar[5].expression},
			}
		}
	case 158:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1728
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDeleteProtected",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 161:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1742
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkList(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyDollar[2].slice.Value = yyDollar[4].expression
			yyVAL.expression = yyDollar[2].slice
		}
	case 162:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1751
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    '=',
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 163:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1761
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(ADD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 164:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1771
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(SUB_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 165:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1781
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MUL_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 166:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1791
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(DIV_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 167:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1801
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MOD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 168:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1811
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
	case 169:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1826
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
	case 170:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1841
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
	case 171:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1856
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
	case 172:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1871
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
	case 173:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1886
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 174:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1891
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 175:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1896
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 176:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1901
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 177:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1906
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 178:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1911
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 179:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1916
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 180:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1921
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 181:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1926
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 182:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1931
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 183:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1936
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 184:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1941
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 185:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1946
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 186:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1951
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 187:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1956
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 188:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1961
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 189:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1966
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 190:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1971
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 191:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1979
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
	case 192:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1995
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '!',
				Right: yyDollar[2].expression,
			}
		}
	case 193:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2004
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '~',
				Right: yyDollar[2].expression,
			}
		}
	case 194:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2013
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 195:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2018
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(INC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 196:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2027
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(DEC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 197:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2036
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 198:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2041
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 199:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2046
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
	case 200:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2058
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 201:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2068
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 202:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2077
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
//line grammar.y:2086
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 204:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:2095
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[5].expression,
			}
		}
	case 205:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2104
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[1].keyword,
				Value: yyDollar[3].expression,
			}
		}
	case 206:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2116
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 207:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2121
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 208:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2126
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 209:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2131
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].dict
		}
	case 210:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2136
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 211:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2141
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 212:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2150
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 213:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2159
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
	case 214:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2171
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "__mapExists",
				Parameters: []Expression{yyDollar[2].newLValue(yyDollar[2].sval), yyDollar[4].expression},
			}
		}
	case 215:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2180
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 216:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2189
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
	case 217:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2200
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 218:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2208
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].Errorf("print is an internal LL function")
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "print",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 219:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2218
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 220:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2223
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &FormattedString{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 221:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2231
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.vector = &Vector{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
			}
		}
	case 222:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:2244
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
	case 223:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2258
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
	case 224:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2275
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
	case 225:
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
	case 226:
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
	case 227:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2346
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 228:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2355
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 229:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2361
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
