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
	reached  int    // epoch counter; matches yy.lex.reachEpoch when marked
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
const L2R = 57370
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
const HASSIDEEFFECT = 57423
const REFERENCE = 57424
const RANGE = 57425
const REVRANGE = 57426
const PERIOD = 57427
const TOUCH_INVALID_VECTOR = 57428
const TOUCH_INVALID_TEXCOORD = 57429
const LOWER_THAN_IF_ELSE = 57430
const LOWER_THAN_IF = 57431
const LOWER_THAN_ELSE = 57432
const INITIALIZER = 57433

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
	"L2R",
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
	"HASSIDEEFFECT",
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
	-1, 254,
	107, 143,
	-2, 145,
	-1, 395,
	112, 124,
	-2, 79,
	-1, 399,
	68, 79,
	69, 79,
	70, 79,
	111, 79,
	-2, 210,
	-1, 506,
	68, 79,
	69, 79,
	70, 79,
	111, 79,
	-2, 127,
	-1, 523,
	68, 79,
	69, 79,
	70, 79,
	111, 79,
	-2, 126,
}

const yyNprod = 237
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 2849

var yyAct = [...]int{

	113, 252, 394, 404, 100, 296, 179, 63, 116, 88,
	133, 275, 145, 150, 45, 251, 370, 55, 199, 383,
	270, 180, 31, 32, 33, 34, 35, 36, 37, 135,
	139, 140, 138, 137, 421, 384, 381, 505, 59, 198,
	198, 270, 168, 384, 484, 196, 274, 136, 38, 156,
	524, 157, 151, 152, 450, 74, 153, 154, 155, 72,
	130, 131, 197, 197, 345, 301, 86, 344, 195, 162,
	199, 199, 242, 243, 244, 73, 101, 97, 171, 31,
	32, 33, 34, 35, 36, 37, 166, 60, 46, 485,
	38, 46, 165, 428, 429, 181, 144, 99, 54, 57,
	178, 58, 189, 183, 352, 174, 53, 186, 425, 200,
	424, 423, 377, 146, 536, 46, 126, 114, 245, 58,
	129, 127, 128, 353, 255, 360, 134, 258, 259, 260,
	261, 240, 311, 289, 147, 264, 31, 32, 33, 34,
	35, 36, 37, 114, 286, 525, 440, 273, 276, 438,
	31, 32, 33, 34, 35, 36, 37, 435, 433, 422,
	420, 249, 114, 392, 31, 32, 33, 34, 35, 36,
	37, 46, 388, 262, 263, 386, 185, 385, 379, 298,
	285, 38, 175, 295, 373, 38, 161, 294, 31, 32,
	33, 34, 35, 36, 37, 160, 277, 159, 276, 471,
	310, 464, 463, 408, 302, 255, 283, 278, 314, 315,
	316, 317, 318, 319, 320, 321, 322, 323, 324, 325,
	326, 327, 328, 329, 330, 331, 332, 333, 334, 335,
	336, 337, 338, 339, 340, 341, 342, 343, 272, 271,
	515, 299, 269, 268, 308, 267, 266, 347, 348, 351,
	253, 205, 190, 98, 355, 291, 358, 292, 96, 255,
	346, 93, 91, 248, 57, 300, 68, 61, 276, 184,
	52, 366, 356, 368, 51, 167, 29, 50, 449, 444,
	437, 401, 29, 378, 223, 224, 44, 47, 29, 306,
	305, 89, 304, 170, 303, 349, 288, 282, 281, 376,
	380, 62, 65, 382, 67, 280, 69, 279, 387, 239,
	204, 203, 391, 202, 363, 92, 84, 94, 518, 71,
	213, 214, 215, 216, 217, 476, 76, 77, 78, 83,
	465, 95, 79, 410, 87, 213, 214, 215, 216, 217,
	215, 216, 217, 307, 182, 85, 397, 38, 75, 198,
	107, 158, 354, 396, 90, 81, 83, 488, 83, 405,
	406, 486, 374, 398, 177, 375, 402, 237, 238, 41,
	431, 415, 276, 414, 473, 83, 107, 156, 472, 157,
	191, 193, 194, 432, 441, 372, 155, 436, 434, 439,
	442, 446, 21, 114, 250, 107, 407, 455, 451, 38,
	254, 65, 461, 413, 396, 412, 250, 250, 38, 466,
	192, 468, 70, 163, 457, 458, 460, 469, 82, 462,
	290, 176, 169, 28, 474, 467, 475, 43, 477, 28,
	478, 22, 187, 64, 445, 28, 452, 454, 164, 367,
	365, 114, 114, 114, 49, 412, 114, 364, 361, 287,
	480, 4, 114, 276, 9, 65, 357, 5, 40, 297,
	487, 66, 39, 470, 490, 491, 453, 48, 56, 492,
	13, 1, 276, 141, 309, 121, 14, 499, 115, 172,
	503, 313, 14, 132, 395, 15, 101, 504, 507, 506,
	276, 241, 42, 7, 396, 2, 516, 124, 517, 483,
	3, 142, 508, 519, 509, 6, 143, 101, 189, 173,
	523, 522, 148, 527, 8, 529, 23, 149, 363, 533,
	173, 319, 535, 124, 122, 189, 526, 114, 528, 114,
	123, 114, 541, 80, 16, 293, 510, 0, 0, 0,
	544, 537, 124, 319, 0, 0, 0, 0, 114, 114,
	0, 0, 0, 543, 0, 545, 0, 265, 0, 0,
	0, 0, 548, 0, 0, 0, 114, 0, 114, 0,
	0, 0, 418, 38, 156, 0, 157, 151, 152, 0,
	0, 153, 154, 155, 0, 0, 0, 0, 0, 31,
	32, 33, 34, 35, 36, 37, 135, 139, 140, 138,
	137, 173, 0, 0, 207, 208, 210, 209, 0, 173,
	223, 224, 0, 0, 136, 38, 156, 0, 157, 151,
	152, 144, 0, 153, 154, 155, 107, 130, 131, 250,
	0, 0, 0, 0, 0, 0, 417, 0, 146, 0,
	0, 419, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 416, 0, 0, 0, 0, 0, 65, 0, 147,
	443, 0, 0, 144, 0, 0, 0, 0, 0, 265,
	0, 0, 0, 0, 107, 107, 107, 0, 0, 107,
	146, 0, 0, 126, 0, 107, 0, 129, 127, 128,
	0, 0, 0, 134, 31, 32, 33, 34, 35, 36,
	37, 147, 447, 0, 0, 0, 173, 0, 0, 173,
	0, 0, 0, 0, 0, 0, 31, 32, 33, 34,
	35, 36, 37, 135, 139, 140, 138, 137, 104, 0,
	105, 108, 0, 0, 0, 109, 125, 103, 0, 0,
	0, 136, 38, 156, 0, 157, 151, 152, 0, 0,
	153, 154, 155, 0, 130, 131, 0, 443, 0, 0,
	107, 0, 107, 0, 107, 0, 0, 0, 0, 0,
	0, 0, 0, 124, 0, 117, 0, 118, 119, 120,
	0, 107, 107, 0, 0, 110, 111, 0, 0, 0,
	144, 0, 0, 0, 112, 0, 0, 0, 0, 107,
	0, 107, 207, 208, 210, 209, 0, 146, 223, 224,
	126, 0, 0, 0, 129, 127, 128, 0, 0, 102,
	134, 124, 124, 124, 188, 106, 124, 0, 147, 0,
	0, 0, 124, 0, 0, 0, 0, 0, 0, 219,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 0,
	0, 0, 0, 31, 32, 33, 34, 35, 36, 37,
	135, 139, 140, 138, 137, 104, 0, 105, 108, 0,
	0, 0, 109, 125, 103, 0, 0, 0, 136, 38,
	156, 0, 157, 151, 152, 0, 0, 153, 154, 155,
	0, 130, 131, 0, 0, 0, 207, 208, 210, 209,
	221, 222, 223, 224, 0, 0, 0, 124, 0, 124,
	0, 124, 117, 0, 118, 119, 120, 0, 0, 0,
	0, 0, 110, 111, 0, 0, 0, 144, 124, 124,
	0, 112, 0, 219, 220, 218, 211, 212, 213, 214,
	215, 216, 217, 0, 146, 0, 124, 126, 124, 0,
	0, 129, 127, 128, 0, 390, 102, 134, 389, 0,
	0, 0, 106, 0, 0, 147, 31, 32, 33, 34,
	35, 36, 37, 135, 139, 140, 138, 137, 104, 0,
	105, 108, 0, 0, 0, 109, 125, 103, 0, 0,
	0, 136, 38, 156, 0, 157, 151, 152, 0, 0,
	153, 154, 155, 0, 130, 131, 0, 0, 0, 0,
	0, 0, 31, 32, 33, 34, 35, 36, 37, 135,
	139, 140, 138, 137, 0, 117, 0, 118, 119, 120,
	0, 0, 0, 0, 0, 110, 111, 136, 38, 156,
	144, 157, 151, 152, 112, 0, 153, 154, 155, 0,
	130, 131, 207, 208, 210, 209, 0, 146, 223, 224,
	126, 0, 0, 0, 129, 127, 128, 0, 0, 102,
	134, 0, 0, 0, 0, 106, 0, 0, 459, 0,
	0, 0, 0, 0, 0, 0, 144, 0, 0, 0,
	0, 218, 211, 212, 213, 214, 215, 216, 217, 0,
	0, 0, 0, 146, 0, 0, 126, 0, 0, 0,
	129, 127, 128, 0, 0, 0, 134, 350, 0, 0,
	0, 0, 0, 0, 147, 31, 32, 33, 34, 35,
	36, 37, 135, 139, 140, 138, 137, 0, 0, 0,
	0, 207, 208, 210, 209, 221, 222, 223, 224, 247,
	136, 38, 156, 0, 157, 151, 152, 0, 0, 153,
	154, 155, 0, 130, 131, 0, 31, 32, 33, 34,
	35, 36, 37, 135, 139, 140, 138, 137, 219, 220,
	218, 211, 212, 213, 214, 215, 216, 217, 0, 0,
	0, 136, 38, 156, 0, 157, 151, 152, 0, 144,
	153, 154, 155, 500, 130, 131, 207, 208, 210, 209,
	221, 222, 223, 224, 0, 0, 146, 0, 0, 126,
	0, 0, 0, 129, 127, 128, 0, 0, 0, 246,
	0, 0, 0, 0, 0, 0, 0, 147, 0, 0,
	144, 0, 0, 219, 220, 218, 211, 212, 213, 214,
	215, 216, 217, 0, 0, 0, 0, 146, 0, 0,
	126, 427, 0, 0, 129, 127, 128, 0, 426, 201,
	134, 0, 0, 0, 0, 0, 0, 0, 147, 31,
	32, 33, 34, 35, 36, 37, 135, 139, 140, 138,
	137, 0, 0, 0, 0, 207, 208, 210, 209, 221,
	222, 223, 224, 0, 136, 38, 156, 0, 157, 151,
	152, 0, 0, 153, 154, 155, 0, 130, 131, 0,
	31, 32, 33, 34, 35, 36, 37, 135, 362, 140,
	138, 137, 219, 220, 218, 211, 212, 213, 214, 215,
	216, 217, 0, 0, 0, 136, 38, 156, 0, 157,
	151, 152, 0, 144, 153, 154, 155, 482, 130, 131,
	207, 208, 210, 209, 221, 222, 223, 224, 0, 0,
	146, 0, 0, 126, 0, 0, 0, 129, 127, 128,
	0, 0, 0, 134, 0, 0, 0, 0, 0, 0,
	0, 147, 0, 0, 144, 0, 0, 219, 220, 218,
	211, 212, 213, 214, 215, 216, 217, 0, 0, 0,
	0, 146, 0, 0, 126, 0, 0, 0, 129, 127,
	128, 0, 448, 0, 134, 0, 0, 0, 0, 0,
	0, 0, 147, 31, 32, 33, 34, 35, 36, 37,
	135, 139, 140, 138, 137, 0, 0, 0, 0, 0,
	207, 208, 210, 209, 221, 222, 223, 224, 136, 38,
	156, 0, 157, 151, 257, 0, 0, 153, 256, 155,
	0, 130, 131, 0, 31, 32, 33, 34, 35, 36,
	37, 135, 139, 140, 138, 137, 0, 219, 220, 218,
	211, 212, 213, 214, 215, 216, 217, 0, 0, 136,
	38, 156, 0, 157, 151, 152, 46, 144, 153, 154,
	155, 0, 130, 131, 0, 0, 0, 0, 0, 207,
	208, 210, 209, 0, 146, 223, 224, 126, 0, 0,
	0, 129, 127, 128, 0, 0, 0, 134, 0, 0,
	0, 0, 0, 0, 0, 147, 0, 0, 144, 0,
	207, 208, 210, 209, 221, 222, 223, 224, 0, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	0, 0, 129, 127, 128, 210, 209, 0, 134, 223,
	224, 0, 0, 0, 0, 0, 147, 219, 220, 218,
	211, 212, 213, 214, 215, 216, 217, 207, 208, 210,
	209, 221, 222, 223, 224, 371, 0, 0, 0, 390,
	0, 0, 389, 211, 212, 213, 214, 215, 216, 217,
	0, 207, 208, 210, 209, 221, 222, 223, 224, 0,
	0, 0, 0, 0, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 207, 208, 210, 209, 221, 222,
	223, 224, 0, 0, 0, 0, 0, 481, 219, 220,
	218, 211, 212, 213, 214, 215, 216, 217, 0, 0,
	0, 0, 0, 0, 0, 538, 539, 0, 0, 0,
	0, 219, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 0, 0, 0, 0, 0, 0, 0, 532, 531,
	207, 208, 210, 209, 221, 222, 223, 224, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 207,
	208, 210, 209, 221, 222, 223, 224, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 219, 220, 218,
	211, 212, 213, 214, 215, 216, 217, 0, 0, 0,
	0, 0, 0, 0, 513, 514, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	0, 0, 0, 511, 512, 207, 208, 210, 209, 221,
	222, 223, 224, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 207, 208, 210, 209, 221, 222,
	223, 224, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 219, 220, 218, 211, 212, 213, 214, 215,
	216, 217, 0, 0, 0, 0, 0, 0, 0, 501,
	502, 219, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 0, 0, 0, 0, 0, 0, 0, 498, 497,
	207, 208, 210, 209, 221, 222, 223, 224, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 207,
	208, 210, 209, 221, 222, 223, 224, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 219, 220, 218,
	211, 212, 213, 214, 215, 216, 217, 0, 0, 0,
	0, 0, 0, 0, 496, 495, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	0, 0, 0, 403, 371, 207, 208, 210, 209, 221,
	222, 223, 224, 31, 32, 33, 34, 35, 36, 37,
	0, 0, 0, 0, 207, 208, 210, 209, 221, 222,
	223, 224, 0, 0, 0, 0, 0, 0, 0, 38,
	0, 0, 219, 220, 218, 211, 520, 213, 214, 215,
	216, 217, 207, 208, 210, 209, 221, 222, 223, 224,
	521, 219, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 207, 208, 210, 209, 221, 222, 223, 224, 479,
	0, 0, 0, 0, 0, 30, 0, 0, 24, 219,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 207,
	208, 210, 209, 221, 222, 223, 224, 371, 219, 220,
	218, 211, 212, 213, 214, 215, 216, 217, 207, 208,
	210, 209, 221, 222, 223, 224, 369, 0, 31, 32,
	33, 34, 35, 36, 37, 0, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 12, 0, 26, 0,
	11, 10, 0, 547, 38, 219, 220, 218, 211, 212,
	213, 214, 215, 216, 217, 20, 0, 0, 0, 0,
	0, 0, 546, 207, 208, 210, 209, 221, 222, 223,
	224, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 207, 208, 210, 209, 221, 222, 223, 224, 27,
	30, 25, 0, 24, 17, 18, 19, 0, 0, 0,
	219, 220, 218, 211, 212, 213, 214, 215, 216, 217,
	0, 0, 0, 0, 0, 0, 0, 540, 219, 220,
	218, 211, 212, 213, 214, 215, 216, 217, 0, 0,
	0, 0, 0, 0, 0, 534, 207, 208, 210, 209,
	221, 222, 223, 224, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 207, 208, 210, 209, 221, 222,
	223, 224, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 219, 220, 218, 211, 212, 213, 214,
	215, 216, 217, 0, 0, 0, 0, 0, 0, 0,
	530, 219, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 0, 0, 0, 0, 0, 0, 0, 494, 207,
	208, 210, 209, 221, 222, 223, 224, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	0, 0, 0, 493, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 0,
	0, 456, 207, 208, 210, 209, 221, 222, 223, 224,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	207, 208, 210, 209, 221, 222, 223, 224, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 219,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 0,
	0, 0, 0, 0, 0, 0, 430, 219, 220, 218,
	211, 212, 213, 214, 215, 216, 217, 0, 0, 0,
	0, 0, 0, 0, 411, 207, 208, 210, 209, 221,
	222, 223, 224, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 207, 208, 210, 209, 221, 222, 223,
	224, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 219, 220, 218, 211, 212, 213, 214, 215,
	216, 217, 0, 0, 0, 0, 0, 0, 0, 409,
	219, 220, 218, 211, 212, 213, 214, 215, 216, 217,
	0, 0, 0, 0, 0, 0, 0, 400, 207, 208,
	210, 209, 221, 222, 223, 224, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 207, 208, 210, 209,
	221, 222, 223, 224, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 219, 220, 218, 211, 212,
	213, 214, 215, 216, 217, 0, 0, 0, 0, 0,
	0, 0, 399, 219, 220, 218, 211, 212, 213, 214,
	215, 216, 217, 0, 0, 0, 0, 0, 0, 0,
	359, 207, 208, 210, 209, 221, 222, 223, 224, 0,
	0, 0, 0, 0, 0, 0, 0, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 219, 220,
	218, 211, 212, 213, 214, 215, 216, 217, 0, 0,
	0, 0, 0, 489, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 393,
	207, 208, 210, 209, 221, 222, 223, 224, 0, 0,
	0, 0, 0, 0, 0, 0, 207, 208, 210, 209,
	221, 222, 223, 224, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 219, 220, 218,
	211, 212, 213, 214, 215, 216, 217, 0, 0, 0,
	0, 0, 312, 219, 220, 218, 211, 212, 213, 214,
	215, 216, 217, 0, 0, 0, 0, 0, 284, 207,
	208, 210, 209, 221, 222, 223, 224, 0, 0, 0,
	0, 0, 0, 0, 0, 207, 208, 210, 209, 221,
	222, 223, 224, 0, 0, 207, 208, 210, 209, 221,
	222, 223, 224, 0, 0, 0, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	0, 206, 219, 220, 218, 211, 542, 213, 214, 215,
	216, 217, 219, 220, 218, 211, 212, 213, 214, 215,
	216, 217, 237, 238, 227, 228, 229, 230, 231, 225,
	233, 232, 234, 235, 236, 237, 238, 227, 228, 229,
	230, 231, 0, 233, 232, 234, 235, 236, 0, 0,
	31, 32, 33, 34, 35, 36, 37, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 12, 0,
	26, 226, 11, 10, 0, 0, 38, 0, 21, 0,
	0, 0, 0, 0, 226, 0, 0, 20, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 27, 30, 25, 0, 24, 17, 18, 19,
}
var yyPact = [...]int{

	2766, -1000, -1000, -1000, 360, -1000, 2044, 411, -1000, -1000,
	60, 369, 1929, -1000, -1000, -1000, -1000, 169, 166, 162,
	-1000, -5, -9, -20, 159, 369, 369, -1000, 369, 158,
	369, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	-1000, -1000, 411, 369, -23, -1000, -37, 257, -1000, 156,
	369, 369, 369, 317, -1000, 209, 254, -1000, 369, -1000,
	-1000, 251, 154, 208, 153, 226, 150, -1000, -1000, 145,
	-1000, -14, -1000, -1000, 849, 369, 88, 86, 77, -43,
	317, -1000, 369, -1000, -1000, 1275, 184, 9, 73, 391,
	324, -1000, -1000, -94, 1275, 253, -94, 160, -1000, 317,
	712, -1000, -1000, 144, 378, 369, 369, -46, 1162, 206,
	204, 203, 143, 2614, 2700, 202, 4, 1121, 155, 849,
	142, -1000, -1000, -1000, 151, 369, 1429, 1275, 1275, 1275,
	369, 369, -1000, -1000, 1275, 138, 137, 135, 134, -96,
	131, -1000, -1000, -1000, 130, -1000, 1275, 1275, -1000, -1000,
	-98, 99, -1000, -1000, -1000, -1000, -1000, -1000, 200, 198,
	191, 190, -1000, -1000, -1000, 98, 2561, -45, 2713, 97,
	-1000, 71, 34, 369, -1000, 189, 23, 390, 146, 369,
	-1000, 2640, 1275, 369, -1000, 70, 132, -47, -1000, -1000,
	346, 187, 185, 183, 182, -1000, 252, 1275, 369, 18,
	2545, -1000, -1000, -1000, -1000, 369, -1000, 1275, 1275, 1275,
	1275, 1275, 1275, 1275, 1275, 1275, 1275, 1275, 1275, 1275,
	1275, 1275, 1275, 1275, 1275, 1275, 1275, 1275, 1275, 1275,
	1275, 1275, 1275, 1275, 1275, 1275, 1275, -1000, -1000, -1000,
	-1000, -44, -1000, -1000, -1000, 1395, 1275, 1275, 1008, 13,
	264, 285, -1000, 1275, 9, 1275, -1000, -1000, 241, -1000,
	-1000, -1000, -1000, -1000, 2421, 16, 436, 1316, 435, 428,
	1275, 427, 1275, 1936, -101, -1000, 1917, -1000, 350, -1000,
	-1000, -1000, -1000, 75, -1000, -1000, 690, -1000, -1000, 251,
	2, 176, 69, -79, -1000, 2640, -94, -72, -1000, -1000,
	68, -1000, 66, -1000, -1000, -1000, -1000, 1275, 63, -1000,
	841, 1275, -1000, 54, 1518, 1518, 223, 223, 223, 223,
	241, 241, -1000, -1000, -1000, 1464, 549, 997, 747, 747,
	238, 238, 2492, 2640, 2640, 2640, 2640, 2640, 2640, 2640,
	2640, 2640, 2640, 2640, -1000, 1275, 299, 2403, 2348, 174,
	849, 1814, 276, 369, 95, 2330, -1000, 242, 2275, -98,
	543, 51, -75, 50, 1, -2, 1151, -16, 2257, 1275,
	-1000, 1275, 49, -23, 48, -1000, -1000, 251, -1000, 173,
	40, 369, 37, 1275, 369, -1000, 172, 2640, -98, -1000,
	585, 1305, 171, -1000, -58, -1000, 365, 2202, 849, 962,
	849, 1275, -1000, 849, -1000, 94, 93, 239, 1275, 849,
	1275, -1000, -1000, 325, -1000, -1000, 1275, -45, 91, 339,
	-1000, -1000, -1000, 1275, -1000, 1275, 234, 1275, -1000, 1275,
	-1000, 1889, -1000, -1000, -1000, -23, -1000, -1000, -1000, -1000,
	-1000, 1542, -1000, -80, -1000, -1000, 1240, -1000, -1000, -1000,
	-1000, -1000, 1275, -70, -1000, -1000, -22, -1000, 297, 18,
	293, 2476, -1000, 1275, 1275, 276, 2184, -1000, 2640, 2129,
	-1000, 1275, -1000, -1000, 1795, 1739, 1275, 1086, 1720, 1275,
	-1000, 369, -1000, -77, 849, -1000, 849, 1495, 849, 1275,
	1664, 1645, -1000, 133, -1000, 1275, -1000, 1275, -1000, 2640,
	227, -1000, 1275, 1870, -94, 849, 849, -62, -1000, -1000,
	36, -23, 1275, -23, 1275, -1000, 2111, 1589, 1275, 2056,
	1470, 1275, 5, 849, -1000, 849, -1000, 1566, -1000, 2038,
	-1000, 1275, -1000, 2640, -1000, 2630, -1000, -1000, -23, 1275,
	-23, 1983, 1470, -1000, 1964, -1000, -1000, -23, -1000,
}
var yyPgo = [...]int{

	0, 1, 535, 7, 14, 534, 533, 355, 332, 530,
	12, 0, 42, 524, 10, 46, 11, 517, 78, 454,
	516, 514, 451, 512, 422, 506, 505, 501, 8, 500,
	495, 493, 492, 491, 475, 485, 15, 4, 369, 457,
	13, 17, 5, 9, 275, 484, 2, 483, 479, 431,
	478, 473, 45, 3, 471, 470, 468, 466, 433, 6,
	456,
}
var yyR1 = [...]int{

	0, 54, 30, 30, 29, 29, 22, 22, 26, 26,
	26, 26, 26, 26, 26, 26, 26, 26, 26, 26,
	26, 26, 49, 21, 21, 56, 21, 40, 40, 40,
	10, 10, 10, 10, 10, 17, 17, 23, 23, 23,
	24, 24, 24, 24, 24, 24, 24, 55, 55, 19,
	19, 19, 43, 43, 43, 43, 20, 20, 20, 20,
	20, 20, 18, 18, 48, 39, 39, 38, 38, 31,
	32, 8, 8, 6, 6, 7, 7, 4, 4, 28,
	37, 37, 36, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 53, 53, 53, 53,
	53, 33, 33, 33, 46, 46, 45, 45, 57, 57,
	34, 35, 3, 3, 2, 2, 5, 5, 59, 59,
	58, 42, 42, 50, 50, 60, 50, 15, 15, 16,
	16, 52, 52, 52, 52, 9, 9, 9, 9, 9,
	9, 9, 9, 9, 9, 9, 9, 9, 9, 9,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 13, 13, 13, 13, 13, 13, 13, 13,
	13, 13, 47, 47, 47, 47, 47, 14, 14, 14,
	14, 14, 14, 14, 14, 14, 14, 14, 14, 51,
	27, 25, 12, 12, 44, 41, 41,
}
var yyR2 = [...]int{

	0, 1, 1, 1, 2, 1, 1, 2, 1, 1,
	3, 2, 5, 2, 1, 1, 1, 1, 5, 5,
	5, 1, 2, 2, 3, 0, 5, 1, 1, 1,
	1, 1, 2, 1, 4, 1, 2, 1, 2, 1,
	1, 1, 1, 1, 1, 1, 1, 6, 7, 2,
	2, 5, 2, 3, 4, 5, 4, 5, 4, 5,
	6, 5, 1, 3, 2, 1, 2, 1, 2, 4,
	5, 1, 2, 1, 2, 5, 6, 2, 4, 0,
	1, 2, 1, 1, 5, 3, 3, 3, 3, 2,
	3, 2, 2, 2, 2, 5, 2, 4, 2, 2,
	3, 5, 5, 7, 5, 7, 9, 4, 5, 7,
	5, 1, 5, 8, 4, 6, 5, 7, 9, 5,
	7, 1, 1, 1, 1, 2, 5, 4, 1, 1,
	3, 7, 3, 4, 1, 3, 7, 11, 0, 1,
	0, 0, 3, 2, 3, 0, 5, 0, 1, 1,
	3, 3, 5, 4, 4, 4, 4, 8, 6, 4,
	10, 8, 6, 4, 6, 6, 8, 4, 6, 8,
	1, 1, 4, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 2, 2, 2, 2, 2, 2, 1, 1,
	3, 4, 4, 4, 4, 6, 4, 1, 1, 1,
	1, 2, 2, 4, 4, 5, 2, 4, 1, 7,
	9, 3, 1, 3, 1, 2, 3,
}
var yyChk = [...]int{

	-1000, -54, -30, -29, -22, -39, -26, -31, -21, -19,
	27, 26, 22, -55, -34, -35, -5, 80, 81, 82,
	41, 32, -49, -20, 79, 77, 24, 75, -24, -44,
	76, 4, 5, 6, 7, 8, 9, 10, 30, -39,
	-22, -38, -32, 16, -44, -4, 111, -44, -19, -49,
	108, 108, 108, 111, 107, -41, -56, 108, 110, -4,
	107, 108, -44, -3, -58, -44, -58, -44, 108, -44,
	-38, -44, -4, 112, -28, 91, -44, -44, -44, -8,
	-6, -7, 101, -44, 107, 91, -28, -44, -43, 40,
	103, 108, 107, 108, 91, 105, 108, -28, 108, 111,
	-37, -1, 107, 25, 16, 18, 113, -44, 19, 23,
	73, 74, 82, -11, -12, -50, -28, 63, 65, 66,
	67, -34, -13, -9, -24, 24, 98, 103, 104, 102,
	42, 43, -47, -14, 108, 11, 29, 15, 14, 12,
	13, -51, -27, -25, 78, -10, 95, 116, -23, -17,
	-40, 34, 35, 38, 39, 40, 31, 33, -44, 109,
	109, 109, 112, -8, -7, -28, -11, -44, -12, -24,
	109, -18, -48, -24, -41, 109, 30, 40, -28, -59,
	115, -11, 91, -59, 109, -18, -28, -8, 112, -1,
	108, -44, 32, -44, -44, 114, -52, 108, 85, 116,
	-11, 107, 107, 107, 107, 108, 107, 55, 56, 58,
	57, 95, 96, 97, 98, 99, 100, 101, 94, 92,
	93, 59, 60, 61, 62, 49, 91, 44, 45, 46,
	47, 48, 51, 50, 52, 53, 54, 42, 43, 107,
	-4, -33, 68, 69, 70, -11, 108, 28, 108, -12,
	-44, -36, -1, 108, -44, 108, 39, 35, -11, -11,
	-11, -11, -12, -12, -11, -24, 108, 108, 108, 108,
	116, 108, 108, -11, -15, -16, -11, -52, 108, 107,
	107, 107, 107, 108, 107, 109, 110, -44, 107, 110,
	30, 109, -18, -2, -3, -11, -42, -44, 109, 109,
	-18, 112, -40, 107, 107, 107, 107, 91, -15, -44,
	-11, 114, 107, -44, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, 111, 108, -4, -11, -11, -15,
	109, -11, 91, 110, 67, -11, -41, -60, -11, 109,
	109, 12, 12, -15, 12, 12, -11, 12, -11, 110,
	117, 110, 35, 109, -18, -18, -43, 110, 107, 109,
	-59, 115, -59, 91, 115, 109, 109, -11, 109, 117,
	114, -11, 109, 107, -46, -45, -28, -11, 64, 109,
	109, 107, -36, 109, -53, 83, 84, -12, 108, 109,
	91, 109, -52, -12, -10, -14, 108, -44, 29, 98,
	109, 109, 109, 110, 109, 110, 117, 110, 109, 110,
	109, -11, -16, 109, -4, 109, -43, 107, 109, -3,
	109, -11, -42, -44, 107, -52, -11, 117, 117, 107,
	112, -46, 71, -57, 72, 32, 109, -36, -36, 116,
	-36, -11, -36, 108, 108, 91, -11, -36, -11, -11,
	-52, 108, 39, 35, -11, -11, 91, -11, -11, 110,
	-4, 115, 117, -15, 114, 111, 64, -11, 64, 107,
	-11, -11, -53, 109, 109, 110, 109, 110, 109, -11,
	117, 109, 110, -11, -42, 114, -37, -46, -36, -36,
	-15, 109, 110, 109, 110, 107, -11, -11, 91, -11,
	96, 110, -59, -37, 112, 109, -4, -11, -4, -11,
	109, 110, 109, -11, 109, -11, 109, -36, 109, 110,
	109, -11, 96, -4, -11, -4, 109, 109, -4,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 65, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 0, 0, 0,
	21, 0, 25, 0, 0, 0, 140, 140, 0, 0,
	0, 40, 41, 42, 43, 44, 45, 46, 234, 4,
	7, 66, 67, 0, 0, 11, 79, 0, 13, 0,
	0, 0, 0, 0, 23, 0, 0, 79, 0, 49,
	50, 0, 0, 0, 0, 0, 0, 22, 79, 0,
	68, 0, 10, 77, 79, 0, 0, 0, 0, 0,
	71, 73, 0, 79, 24, 0, 0, 235, 0, 0,
	0, 79, 130, 138, 0, 0, 138, 0, 79, 0,
	79, 80, 83, 0, 0, 0, 0, 232, 0, 0,
	0, 0, 0, 0, 220, 0, 0, 0, 0, 79,
	0, 111, 170, 171, 0, 0, 0, 0, 0, 0,
	0, 0, 208, 209, 0, 0, 0, 0, 0, 0,
	0, 217, 218, 219, 0, 228, 0, 147, 30, 31,
	33, 0, 37, 39, 35, 27, 28, 29, 0, 0,
	0, 0, 69, 72, 74, 0, 0, 232, 220, 0,
	58, 0, 62, 0, 236, 0, 52, 0, 0, 0,
	139, 132, 0, 141, 56, 0, 0, 0, 78, 81,
	0, 0, 0, 0, 0, 89, 226, 147, 0, 0,
	0, 91, 92, 93, 94, 0, 96, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 221, 222, 98,
	99, 0, 121, 122, 123, 0, 0, 0, 147, 0,
	232, 0, 82, 0, -2, 0, 35, 37, 202, 203,
	204, 205, 206, 207, 0, 0, 0, 147, 0, 0,
	0, 0, 0, 0, 0, 148, 149, 32, 0, 12,
	18, 19, 20, 0, 26, 61, 0, 64, 51, 0,
	53, 0, 0, 138, 134, 133, 138, 0, 59, 57,
	0, 70, 0, 85, 86, 87, 88, 0, 0, 233,
	0, 0, 90, 0, 184, 185, 186, 187, 188, 189,
	190, 191, 192, 193, 194, 195, 196, 197, 198, 199,
	200, 201, 0, 173, 174, 175, 176, 177, 178, 179,
	180, 181, 182, 183, 79, 0, 100, 0, 0, 0,
	79, 149, 0, 0, 0, 0, 144, 0, 0, 210,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	231, 0, 0, 0, 0, 63, 54, 0, 47, 0,
	0, 139, 0, 0, 141, 60, 0, 172, 224, 151,
	0, 0, 0, 97, 0, -2, 0, 0, 79, -2,
	79, 0, 107, 79, 114, 0, 0, 0, 0, 79,
	0, 216, 211, 212, 213, 214, 0, 232, 0, 0,
	155, 156, 223, 0, 159, 0, 163, 0, 167, 0,
	227, 0, 150, 34, 75, 0, 55, 48, 131, 135,
	136, 0, 142, 0, 84, 225, 0, 153, 154, 95,
	112, 125, 147, 0, 128, 129, 0, 101, 102, 147,
	104, 0, 108, 0, 0, 0, 0, 110, 146, 0,
	226, 147, 36, 38, 0, 0, 0, 0, 0, 0,
	76, 141, 152, 0, 79, 79, 79, 0, 79, 147,
	0, 0, 115, 0, 215, 0, 158, 0, 162, 165,
	164, 168, 0, 0, 138, 79, -2, 0, 103, 105,
	0, 0, 0, 0, 0, 109, 0, 0, 0, 0,
	229, 0, 0, -2, 113, 79, 116, 0, 119, 0,
	157, 0, 161, 166, 169, 0, 137, 106, 0, 0,
	0, 0, 230, 117, 0, 120, 160, 0, 118,
}
var yyTok1 = [...]int{

	1, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	115, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 103, 3, 102, 3, 101, 94, 3,
	108, 109, 99, 97, 110, 98, 3, 100, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 114, 107,
	95, 91, 96, 105, 113, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 116, 3, 117, 93, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 111, 92, 112, 104,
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
	82, 83, 84, 85, 86, 87, 88, 89, 90, 106,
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
//line grammar.y:311
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.Trace("start")
			lex.script = yyDollar[1].script
		}
	case 2:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:320
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = yyDollar[1].script
		}
	case 3:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:325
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
//line grammar.y:337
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
//line grammar.y:347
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
//line grammar.y:361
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
//line grammar.y:375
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
//line grammar.y:394
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:399
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:407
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
//line grammar.y:416
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:424
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Alias{yy: yyDollar[1], From: yyDollar[2].sval, To: yyDollar[4].sval}
		}
	case 13:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:429
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].function.Inlined = true
			yyVAL.node = yyDollar[2].function
		}
	case 14:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:435
		{
			yyVAL.node = nil
		}
	case 15:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:439
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].statement
		}
	case 16:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:444
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 17:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:449
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &AStatement{yy: yyDollar[1], Node: yyDollar[1].enum}
		}
	case 18:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:454
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &NoSideEffectDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 19:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:459
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &HasSideEffectDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 20:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:464
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &ReferenceDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 21:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:469
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 22:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:480
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = &Variable{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}
		}
	case 23:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:492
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
	case 24:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:506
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
	case 25:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:530
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].variable.Type,
				Name: yyDollar[1].variable.Name,
			}
			yyDollar[1].addIdentifier(yyDollar[1].variable.Type, yyDollar[1].variable.Name, yyVAL.variabledecl)
		}
	case 26:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:540
		{
			setScope(&yyVAL, yylex, yyDollar)
			// Store the initializer expression as-is.  CheckGlobalConstants
			// (run after the optimizer folds calls / typecasts / arithmetic)
			// verifies that every reachable global ends up with a constant
			// Value, so initializers like `float sq2 = llSqrt(2);` work.
			yyDollar[2].variabledecl.Value = yyDollar[4].expression
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[2].variabledecl},
			}
		}
	case 27:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:556
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:560
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 29:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:564
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 30:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:571
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 31:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:576
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 32:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:581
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
	case 33:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:592
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 34:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:597
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Return:     STRING,
				Name:       "$char",
				Parameters: []Expression{&IntConstant{yy: yyDollar[3], Val: yyDollar[3].ival}},
			}
		}
	case 35:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:610
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 36:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:615
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 37:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:623
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 38:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:628
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:633
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:641
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:646
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:652
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:658
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 44:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:663
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 45:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:668
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 46:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:673
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 47:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:681
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 48:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:687
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 49:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:697
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 50:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:704
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 51:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:711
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
//line grammar.y:735
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 53:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:739
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 54:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:743
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 55:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:747
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 56:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:755
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 57:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:760
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 58:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:765
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 59:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:770
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 60:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:776
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 61:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:782
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 62:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:791
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 63:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:799
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 64:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:810
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 65:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:818
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 66:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:826
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 67:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:837
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 68:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:845
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 69:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:856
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
//line grammar.y:869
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
//line grammar.y:882
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 72:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:890
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 73:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:899
		{
			yyVAL.event = yyDollar[1].event
		}
	case 74:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:903
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 75:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:911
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
//line grammar.y:920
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
//line grammar.y:934
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 78:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:939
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
//line grammar.y:951
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 80:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:961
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
//line grammar.y:977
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
//line grammar.y:995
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
//line grammar.y:1008
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 84:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1013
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
//line grammar.y:1025
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 86:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1033
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 87:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1041
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 88:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1049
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
//line grammar.y:1059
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
//line grammar.y:1069
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 91:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1077
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 92:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1084
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 93:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1091
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 94:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1098
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Continue{
				yy: yyDollar[1],
			}
		}
	case 95:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1105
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
//line grammar.y:1115
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 97:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1120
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
//line grammar.y:1134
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
//line grammar.y:1147
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 100:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1152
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
//line grammar.y:1161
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
//line grammar.y:1171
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
//line grammar.y:1180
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
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1190
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:          yyDollar[1],
				Expr:        yyDollar[3].expression,
				Body:        yyDollar[5].statement,
				LeftToRight: true,
			}
		}
	case 105:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1200
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &If{
				yy:          yyDollar[1],
				Expr:        yyDollar[3].expression,
				Body:        yyDollar[5].statement,
				LeftToRight: true,
				Else:        yyDollar[7].statement,
			}
		}
	case 106:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:1211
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
	case 107:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1226
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &For{
				yy:    yyDollar[1],
				Expr2: True,
				Body:  yyDollar[4].statement,
			}
		}
	case 108:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1235
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &For{
				yy:    yyDollar[1],
				Expr2: yyDollar[3].expression,
				Body:  yyDollar[5].statement,
			}
		}
	case 109:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1244
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Do{
				yy:   yyDollar[1],
				Expr: yyDollar[5].expression,
				Body: yyDollar[2].statement,
			}
		}
	case 110:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1253
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &While{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 111:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1262
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 112:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1267
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 113:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1273
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 114:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1280
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].rrange.Target = yyDollar[2].expression.(*LValue)
			yyVAL.anything = yyDollar[4].rrange
		}
	case 115:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1286
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[6].rrange.I = yyDollar[2].expression.(*LValue)
			yyDollar[6].rrange.Target = yyDollar[4].expression.(*LValue)
			yyVAL.anything = yyDollar[6].rrange
		}
	case 116:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1296
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:   yyDollar[1],
				List: yyDollar[3].expression,
				Body: yyDollar[5].block,
			}
		}
	case 117:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1305
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:     yyDollar[1],
				List:   yyDollar[3].expression,
				Stride: yyDollar[5].expression,
				Body:   yyDollar[7].block,
			}
		}
	case 118:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:1315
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
	case 119:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1326
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:      yyDollar[1],
				List:    yyDollar[3].expression,
				Body:    yyDollar[5].block,
				Reverse: true,
			}
		}
	case 120:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1336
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
	case 121:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1350
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 122:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1355
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 123:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1360
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 124:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1368
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 125:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1376
		{
			setScope(&yyVAL, yylex, yyDollar)
			cases := append([]*Case{yyDollar[1].switchcase}, yyDollar[2].switcher.Cases...)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: cases,
			}
		}
	case 126:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1388
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Exprs:      yyDollar[3].exprlist.Exprs,
				Statements: yyDollar[5].statementlist,
			}
		}
	case 127:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1397
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 130:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1413
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 131:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1421
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 132:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1430
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := constEval(yyDollar[3].expression)
			if v == nil {
				yyDollar[3].Errorf("consts must be constants: %T", yyDollar[3].expression)
				v = yyDollar[3].expression
			}
			yyVAL.statement = yyDollar[1].newConst(yyDollar[1].sval, v)
		}
	case 133:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1440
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
	case 134:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1457
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 135:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1465
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 136:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1474
		{
			setScope(&yyVAL, yylex, yyDollar)
			var s []*Const
			for i, n := range yyDollar[5].strings {
				s = append(s, yyDollar[5].newConst(n, &IntConstant{yy: yyDollar[5], Val: int32(i)}))
			}
			yyVAL.enum = &Enum{yy: yyDollar[1], Enums: s}
		}
	case 137:
		yyDollar = yyS[yypt-11 : yypt+1]
//line grammar.y:1483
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
	case 138:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1504
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 139:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1511
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 140:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1518
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = true
		}
	case 141:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1530
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 142:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1538
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 143:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1546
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
	case 144:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1559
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
	case 145:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1581
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}

			yyDollar[1].addIdentifier(yyDollar[1].keyword, yyDollar[2].sval, yyVAL.variabledecl)
		}
	case 146:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1592
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 147:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1602
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 148:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1609
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 149:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1617
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 150:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1622
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 151:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1631
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 152:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1639
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[4].expression,
			}
		}
	case 153:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1648
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  &IntConstant{yy: yyDollar[1], Val: -1},
			}
		}
	case 154:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1657
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: &IntConstant{yy: yyDollar[1], Val: 0},
				Stop:  yyDollar[3].expression,
			}
		}
	case 155:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1669
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataAvailable",
			}
		}
	case 156:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1677
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataCountKeys",
			}
		}
	case 157:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1685
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 158:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1694
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, End64K},
			}
		}
	case 159:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1703
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{ZeroInt, End64K},
			}
		}
	case 160:
		yyDollar = yyS[yypt-10 : yypt+1]
//line grammar.y:1712
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, yyDollar[9].expression},
			}
		}
	case 161:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1721
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, End64K},
			}
		}
	case 162:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1730
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, ZeroInt, End64K},
			}
		}
	case 163:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1739
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataRead",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 164:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1748
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataReadProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[5].expression},
			}
		}
	case 165:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1757
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWrite",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[6].expression},
			}
		}
	case 166:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1766
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWriteProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[8].expression, yyDollar[5].expression},
			}
		}
	case 167:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1775
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataReset",
			}
		}
	case 168:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1783
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDelete",
				Parameters: []Expression{yyDollar[5].expression},
			}
		}
	case 169:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1792
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDeleteProtected",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 172:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1806
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkList(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyDollar[2].slice.Value = yyDollar[4].expression
			yyVAL.expression = yyDollar[2].slice
		}
	case 173:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1815
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    '=',
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 174:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1825
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(ADD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 175:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1835
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(SUB_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 176:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1845
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MUL_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 177:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1855
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(DIV_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 178:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1865
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(MOD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 179:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1875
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
	case 180:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1890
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
	case 181:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1905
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
	case 182:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1920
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
	case 183:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1935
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
	case 184:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1950
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 185:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1955
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 186:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1960
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 187:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1965
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 188:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1970
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 189:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1975
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 190:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1980
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 191:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1985
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 192:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1990
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 193:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1995
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 194:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2000
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 195:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2005
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 196:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2010
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 197:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2015
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 198:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2020
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 199:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2025
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 200:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2030
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 201:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2035
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 202:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2043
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
	case 203:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2059
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '!',
				Right: yyDollar[2].expression,
			}
		}
	case 204:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2068
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '~',
				Right: yyDollar[2].expression,
			}
		}
	case 205:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2077
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 206:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2082
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(INC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 207:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2091
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(DEC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 208:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2100
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 209:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2105
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 210:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2110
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
	case 211:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2122
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 212:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2132
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 213:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2141
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 214:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2150
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 215:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:2159
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[5].expression,
			}
		}
	case 216:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2168
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[1].keyword,
				Value: yyDollar[3].expression,
			}
		}
	case 217:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2180
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 218:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2185
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 219:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2190
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 220:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2195
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 221:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2200
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 222:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2209
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 223:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2218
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
	case 224:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2230
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 225:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2239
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
	case 226:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2250
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 227:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2258
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].Errorf("print is an internal LL function")
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "print",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 228:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2268
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 229:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2276
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.vector = &Vector{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
			}
		}
	case 230:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:2289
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
	case 231:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2303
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
	case 232:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2320
		{
			setScope(&yyVAL, yylex, yyDollar)
			if c := yyDollar[1].lookupConst(yyDollar[1].sval); c != nil {
				yyVAL.expression = c
			} else {
				yyVAL.expression = yyDollar[1].newLValue(yyDollar[1].sval)
			}
		}
	case 233:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2329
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
	case 234:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2365
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 235:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2374
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 236:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2380
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
