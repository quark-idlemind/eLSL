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
	reached  int // epoch counter; matches yy.lex.reachEpoch when marked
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
const HASSIDEEFFECT = 57422
const REFERENCE = 57423
const RANGE = 57424
const REVRANGE = 57425
const PERIOD = 57426
const TOUCH_INVALID_VECTOR = 57427
const TOUCH_INVALID_TEXCOORD = 57428
const LOWER_THAN_IF_ELSE = 57429
const LOWER_THAN_IF = 57430
const LOWER_THAN_ELSE = 57431
const INITIALIZER = 57432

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
	-1, 253,
	106, 141,
	-2, 143,
	-1, 393,
	111, 122,
	-2, 79,
	-1, 397,
	67, 79,
	68, 79,
	69, 79,
	110, 79,
	-2, 208,
	-1, 501,
	67, 79,
	68, 79,
	69, 79,
	110, 79,
	-2, 125,
	-1, 517,
	67, 79,
	68, 79,
	69, 79,
	110, 79,
	-2, 124,
}

const yyNprod = 235
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 2695

var yyAct = [...]int{

	113, 251, 295, 100, 250, 401, 45, 88, 133, 273,
	179, 63, 55, 116, 274, 392, 145, 198, 171, 418,
	368, 198, 199, 269, 180, 381, 269, 382, 379, 500,
	59, 480, 415, 38, 156, 518, 157, 151, 152, 447,
	197, 153, 154, 155, 197, 300, 195, 150, 199, 382,
	162, 72, 199, 31, 32, 33, 34, 35, 36, 37,
	74, 31, 32, 33, 34, 35, 36, 37, 73, 46,
	481, 86, 242, 243, 244, 344, 101, 38, 343, 60,
	350, 144, 97, 46, 54, 57, 166, 58, 425, 426,
	422, 196, 421, 420, 375, 181, 99, 165, 146, 351,
	174, 416, 189, 53, 58, 178, 288, 183, 285, 200,
	530, 413, 186, 254, 358, 46, 185, 519, 245, 147,
	437, 435, 432, 240, 430, 419, 417, 257, 258, 259,
	260, 390, 386, 384, 383, 263, 207, 208, 210, 209,
	221, 222, 223, 224, 377, 297, 284, 272, 275, 175,
	31, 32, 33, 34, 35, 36, 37, 371, 46, 161,
	160, 38, 159, 467, 509, 298, 460, 459, 168, 405,
	254, 38, 282, 219, 220, 218, 211, 212, 213, 214,
	215, 216, 217, 294, 277, 271, 270, 268, 267, 198,
	266, 293, 265, 252, 205, 190, 477, 291, 275, 98,
	309, 96, 93, 91, 57, 299, 68, 307, 313, 314,
	315, 316, 317, 318, 319, 320, 321, 322, 323, 324,
	325, 326, 327, 328, 329, 330, 331, 332, 333, 334,
	335, 336, 337, 338, 339, 340, 341, 342, 301, 254,
	210, 209, 276, 114, 223, 224, 61, 346, 349, 247,
	52, 51, 345, 353, 290, 356, 50, 347, 446, 441,
	434, 169, 28, 398, 376, 305, 354, 275, 28, 114,
	364, 304, 366, 303, 28, 302, 361, 287, 211, 212,
	213, 214, 215, 216, 217, 281, 280, 248, 114, 279,
	38, 278, 239, 204, 203, 202, 374, 92, 84, 261,
	262, 372, 94, 378, 373, 512, 380, 385, 472, 89,
	461, 389, 167, 29, 407, 306, 95, 182, 85, 29,
	215, 216, 217, 44, 47, 29, 31, 32, 33, 34,
	35, 36, 37, 75, 402, 403, 124, 81, 62, 65,
	452, 67, 352, 69, 482, 395, 396, 79, 173, 237,
	238, 41, 177, 399, 469, 370, 71, 394, 468, 173,
	21, 82, 124, 76, 77, 78, 83, 412, 428, 38,
	275, 87, 90, 289, 38, 411, 192, 176, 431, 449,
	451, 124, 438, 433, 429, 439, 43, 107, 158, 443,
	22, 436, 365, 83, 70, 83, 264, 9, 363, 457,
	362, 454, 455, 49, 359, 458, 462, 394, 464, 448,
	48, 463, 83, 107, 465, 223, 224, 191, 193, 194,
	164, 470, 4, 471, 156, 473, 157, 474, 163, 40,
	184, 249, 107, 155, 355, 121, 14, 253, 65, 476,
	173, 64, 14, 249, 249, 450, 56, 187, 173, 409,
	275, 213, 214, 215, 216, 217, 13, 483, 1, 479,
	485, 486, 213, 214, 215, 216, 217, 487, 275, 66,
	5, 141, 115, 494, 172, 39, 498, 361, 442, 132,
	499, 393, 101, 15, 501, 275, 286, 503, 241, 409,
	42, 510, 65, 511, 504, 394, 296, 502, 513, 7,
	2, 3, 101, 189, 517, 142, 466, 521, 264, 523,
	516, 308, 520, 527, 522, 318, 529, 114, 312, 189,
	404, 6, 143, 148, 531, 8, 535, 410, 23, 149,
	122, 123, 80, 16, 538, 292, 0, 318, 0, 537,
	0, 539, 0, 0, 173, 0, 0, 173, 542, 31,
	32, 33, 34, 35, 36, 37, 207, 208, 210, 209,
	221, 222, 223, 224, 0, 114, 114, 0, 0, 114,
	0, 0, 0, 0, 0, 114, 0, 0, 0, 31,
	32, 33, 34, 35, 36, 37, 135, 139, 140, 138,
	137, 0, 0, 219, 220, 218, 211, 212, 213, 214,
	215, 216, 217, 136, 38, 156, 0, 157, 151, 152,
	124, 369, 153, 154, 155, 388, 130, 131, 387, 0,
	0, 0, 0, 237, 238, 227, 228, 229, 230, 231,
	225, 233, 232, 234, 235, 236, 237, 238, 227, 228,
	229, 230, 231, 0, 233, 232, 234, 235, 236, 114,
	0, 114, 144, 170, 0, 0, 0, 0, 124, 124,
	0, 107, 124, 0, 249, 0, 0, 0, 124, 114,
	114, 414, 226, 0, 0, 0, 129, 127, 128, 0,
	0, 0, 134, 0, 0, 226, 114, 0, 114, 0,
	147, 0, 65, 0, 0, 440, 31, 32, 33, 34,
	35, 36, 37, 0, 0, 0, 0, 0, 0, 107,
	107, 0, 0, 107, 207, 208, 210, 209, 0, 107,
	223, 224, 0, 0, 0, 0, 0, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 0, 0, 0, 0,
	0, 0, 124, 0, 124, 0, 0, 0, 0, 0,
	0, 219, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 0, 124, 124, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 124,
	0, 124, 424, 0, 0, 0, 0, 0, 0, 423,
	440, 0, 0, 107, 0, 107, 0, 0, 31, 32,
	33, 34, 35, 36, 37, 0, 0, 0, 0, 0,
	0, 0, 0, 107, 107, 0, 0, 0, 0, 0,
	0, 0, 0, 38, 0, 0, 0, 0, 0, 0,
	107, 0, 107, 31, 32, 33, 34, 35, 36, 37,
	135, 139, 140, 138, 137, 104, 0, 105, 108, 0,
	0, 0, 109, 125, 103, 0, 0, 136, 38, 156,
	0, 157, 151, 152, 0, 0, 153, 154, 155, 30,
	130, 131, 24, 0, 0, 207, 208, 210, 209, 221,
	222, 223, 224, 0, 0, 0, 0, 0, 0, 0,
	0, 117, 0, 118, 119, 120, 0, 0, 0, 0,
	0, 110, 111, 0, 0, 0, 144, 0, 0, 0,
	112, 0, 219, 220, 218, 211, 212, 213, 214, 215,
	216, 217, 0, 146, 0, 0, 126, 0, 0, 0,
	129, 127, 128, 0, 388, 102, 134, 387, 0, 0,
	188, 106, 0, 0, 147, 31, 32, 33, 34, 35,
	36, 37, 135, 139, 140, 138, 137, 104, 0, 105,
	108, 0, 0, 0, 109, 125, 103, 0, 0, 136,
	38, 156, 0, 157, 151, 152, 0, 0, 153, 154,
	155, 0, 130, 131, 0, 0, 0, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 0, 0, 0, 0,
	0, 0, 0, 117, 0, 118, 119, 120, 0, 0,
	0, 0, 0, 110, 111, 0, 0, 0, 144, 0,
	0, 0, 112, 0, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 146, 0, 0, 126, 0,
	0, 0, 129, 127, 128, 0, 0, 102, 134, 495,
	0, 0, 0, 106, 0, 0, 147, 31, 32, 33,
	34, 35, 36, 37, 135, 139, 140, 138, 137, 104,
	0, 105, 108, 0, 0, 0, 109, 125, 103, 0,
	0, 136, 38, 156, 0, 157, 151, 152, 0, 0,
	153, 154, 155, 0, 130, 131, 0, 0, 0, 0,
	0, 0, 0, 31, 32, 33, 34, 35, 36, 37,
	135, 139, 140, 138, 137, 117, 0, 118, 119, 120,
	0, 0, 0, 0, 0, 110, 111, 136, 38, 156,
	144, 157, 151, 152, 112, 0, 153, 154, 155, 0,
	130, 131, 207, 208, 210, 209, 0, 146, 223, 224,
	126, 0, 0, 0, 129, 127, 128, 0, 0, 102,
	134, 0, 0, 0, 0, 106, 0, 0, 456, 0,
	0, 0, 0, 0, 0, 0, 144, 0, 0, 0,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 0,
	0, 0, 0, 146, 0, 0, 126, 0, 0, 0,
	129, 127, 128, 0, 0, 0, 134, 0, 0, 0,
	0, 0, 0, 0, 147, 444, 31, 32, 33, 34,
	35, 36, 37, 135, 139, 140, 138, 137, 0, 0,
	0, 0, 207, 208, 210, 209, 221, 222, 223, 224,
	136, 38, 156, 0, 157, 151, 152, 0, 0, 153,
	154, 155, 0, 130, 131, 0, 0, 31, 32, 33,
	34, 35, 36, 37, 135, 139, 140, 138, 137, 219,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 0,
	0, 136, 38, 156, 0, 157, 151, 152, 46, 144,
	153, 154, 155, 0, 130, 131, 207, 208, 210, 209,
	221, 222, 223, 224, 0, 0, 146, 0, 0, 126,
	0, 0, 0, 129, 127, 128, 0, 0, 0, 134,
	0, 0, 0, 0, 0, 310, 0, 147, 0, 0,
	144, 0, 0, 219, 220, 218, 211, 212, 213, 214,
	215, 216, 217, 0, 0, 0, 0, 146, 0, 0,
	126, 0, 0, 0, 129, 127, 128, 0, 478, 0,
	134, 348, 0, 0, 0, 0, 0, 0, 147, 31,
	32, 33, 34, 35, 36, 37, 135, 139, 140, 138,
	137, 0, 0, 0, 0, 207, 208, 210, 209, 221,
	222, 223, 224, 136, 38, 156, 0, 157, 151, 152,
	0, 0, 153, 154, 155, 0, 130, 131, 0, 0,
	31, 32, 33, 34, 35, 36, 37, 135, 139, 140,
	138, 137, 219, 220, 218, 211, 212, 213, 214, 215,
	216, 217, 0, 0, 136, 38, 156, 484, 157, 151,
	152, 0, 144, 153, 154, 155, 0, 130, 131, 207,
	208, 210, 209, 221, 222, 223, 224, 0, 0, 146,
	0, 0, 126, 0, 0, 0, 129, 127, 128, 0,
	0, 201, 134, 0, 0, 0, 0, 0, 0, 0,
	147, 0, 0, 144, 0, 0, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	146, 0, 0, 126, 0, 0, 0, 129, 127, 128,
	0, 445, 0, 134, 0, 0, 0, 0, 0, 0,
	0, 147, 31, 32, 33, 34, 35, 36, 37, 135,
	360, 140, 138, 137, 0, 0, 0, 0, 207, 208,
	210, 209, 221, 222, 223, 224, 136, 38, 156, 0,
	157, 151, 152, 0, 0, 153, 154, 155, 0, 130,
	131, 0, 0, 31, 32, 33, 34, 35, 36, 37,
	135, 139, 140, 138, 137, 219, 220, 218, 211, 212,
	213, 214, 215, 216, 217, 0, 0, 136, 38, 156,
	391, 157, 151, 256, 0, 144, 153, 255, 155, 0,
	130, 131, 0, 207, 208, 210, 209, 221, 222, 223,
	224, 0, 146, 0, 0, 126, 0, 0, 0, 129,
	127, 128, 0, 0, 0, 134, 0, 0, 0, 0,
	0, 0, 0, 147, 0, 0, 144, 0, 0, 0,
	219, 220, 218, 211, 212, 213, 214, 215, 216, 217,
	0, 0, 0, 146, 0, 0, 126, 532, 533, 0,
	129, 127, 128, 0, 0, 0, 134, 0, 0, 0,
	0, 0, 0, 0, 147, 31, 32, 33, 34, 35,
	36, 37, 135, 139, 140, 138, 137, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 0, 0, 0, 136,
	38, 156, 0, 157, 151, 152, 0, 0, 153, 154,
	155, 0, 130, 131, 0, 207, 208, 210, 209, 221,
	222, 223, 224, 0, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 0,
	0, 526, 525, 0, 0, 0, 0, 0, 144, 0,
	0, 0, 219, 220, 218, 211, 212, 213, 214, 215,
	216, 217, 0, 0, 0, 146, 0, 0, 126, 507,
	508, 0, 129, 127, 128, 0, 0, 0, 246, 0,
	0, 0, 0, 0, 0, 0, 147, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 207, 208, 210, 209,
	221, 222, 223, 224, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 0,
	0, 505, 506, 219, 220, 218, 211, 212, 213, 214,
	215, 216, 217, 0, 0, 0, 0, 0, 0, 0,
	496, 497, 207, 208, 210, 209, 221, 222, 223, 224,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 207, 208, 210, 209, 221, 222, 223, 224, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 219,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 0,
	0, 0, 0, 0, 0, 0, 493, 492, 219, 220,
	218, 211, 212, 213, 214, 215, 216, 217, 0, 0,
	0, 0, 0, 0, 0, 491, 490, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 207, 208, 210, 209,
	221, 222, 223, 224, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 0,
	0, 400, 369, 219, 220, 218, 211, 514, 213, 214,
	215, 216, 217, 207, 208, 210, 209, 221, 222, 223,
	224, 515, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 207, 208, 210, 209, 221, 222, 223, 224,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	219, 220, 218, 211, 212, 213, 214, 215, 216, 217,
	207, 208, 210, 209, 221, 222, 223, 224, 475, 219,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 207,
	208, 210, 209, 221, 222, 223, 224, 369, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 219, 220, 218,
	211, 212, 213, 214, 215, 216, 217, 207, 208, 210,
	209, 221, 222, 223, 224, 367, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	0, 0, 0, 541, 207, 208, 210, 209, 221, 222,
	223, 224, 0, 0, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 0,
	0, 540, 207, 208, 210, 209, 221, 222, 223, 224,
	0, 219, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 0, 0, 0, 0, 0, 0, 0, 534, 207,
	208, 210, 209, 221, 222, 223, 224, 0, 0, 219,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 0,
	0, 0, 0, 0, 0, 0, 528, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	0, 0, 0, 524, 207, 208, 210, 209, 221, 222,
	223, 224, 0, 0, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 0,
	0, 489, 207, 208, 210, 209, 221, 222, 223, 224,
	0, 219, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 0, 0, 0, 0, 0, 0, 0, 488, 207,
	208, 210, 209, 221, 222, 223, 224, 0, 0, 219,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 0,
	0, 0, 0, 0, 0, 0, 453, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	0, 0, 0, 427, 207, 208, 210, 209, 221, 222,
	223, 224, 0, 0, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 0,
	0, 408, 207, 208, 210, 209, 221, 222, 223, 224,
	0, 219, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 0, 0, 0, 0, 0, 0, 0, 406, 207,
	208, 210, 209, 221, 222, 223, 224, 0, 0, 219,
	220, 218, 211, 212, 213, 214, 215, 216, 217, 0,
	0, 0, 0, 0, 0, 0, 397, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 219, 220, 218, 211,
	212, 213, 214, 215, 216, 217, 0, 0, 0, 0,
	0, 0, 0, 357, 207, 208, 210, 209, 221, 222,
	223, 224, 0, 0, 219, 220, 218, 211, 212, 213,
	214, 215, 216, 217, 0, 0, 0, 0, 0, 311,
	207, 208, 210, 209, 221, 222, 223, 224, 0, 0,
	0, 219, 220, 218, 211, 212, 213, 214, 215, 216,
	217, 0, 0, 0, 0, 0, 283, 207, 208, 210,
	209, 221, 222, 223, 224, 0, 0, 219, 220, 218,
	211, 212, 213, 214, 215, 216, 217, 0, 0, 0,
	0, 0, 206, 207, 208, 210, 209, 221, 222, 223,
	224, 0, 0, 0, 219, 220, 218, 211, 536, 213,
	214, 215, 216, 217, 207, 208, 210, 209, 0, 0,
	223, 224, 207, 208, 210, 209, 0, 0, 223, 224,
	219, 220, 218, 211, 212, 213, 214, 215, 216, 217,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 218, 211, 212, 213, 214, 215, 216,
	217, 0, 211, 212, 213, 214, 215, 216, 217, 31,
	32, 33, 34, 35, 36, 37, 0, 31, 32, 33,
	34, 35, 36, 37, 0, 0, 0, 12, 0, 26,
	0, 11, 10, 0, 38, 12, 21, 26, 0, 11,
	10, 0, 38, 0, 0, 20, 0, 0, 0, 0,
	0, 0, 0, 20, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 27,
	30, 25, 0, 24, 17, 18, 19, 27, 30, 25,
	0, 24, 17, 18, 19,
}
var yyPact = [...]int{

	2605, -1000, -1000, -1000, 329, -1000, 2613, 370, -1000, -1000,
	48, 340, 794, -1000, -1000, -1000, -1000, 149, 144, 143,
	-1000, -7, -22, -27, 139, 340, 340, -1000, 340, 99,
	340, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	-1000, -1000, 370, 340, -41, -1000, -43, 243, -1000, 97,
	340, 340, 340, 261, -1000, 192, 228, -1000, 340, -1000,
	-1000, 270, 96, 191, 95, 212, 94, -1000, -1000, 92,
	-1000, -14, -1000, -1000, 941, 340, 54, 52, 51, -61,
	261, -1000, 340, -1000, -1000, 1406, 545, -5, 41, 348,
	313, -1000, -1000, -90, 1406, 227, -90, 322, -1000, 261,
	829, -1000, -1000, 88, 345, 340, 340, -67, 1365, 189,
	188, 187, 87, 2426, 582, 186, 5, 1671, 142, 941,
	86, -1000, -1000, -1000, 132, 340, 1559, 1406, 1406, 1406,
	340, 340, -1000, -1000, 1406, 85, 83, 81, 80, -92,
	79, -1000, -1000, -1000, 78, -1000, 1406, 1406, -1000, -1000,
	-93, 77, -1000, -1000, -1000, -1000, -1000, -1000, 185, 183,
	180, 179, -1000, -1000, -1000, 65, 2400, -63, 595, 63,
	-1000, 38, -1, 340, -1000, 171, -3, 344, 146, 340,
	-1000, 2479, 1406, 340, -1000, 37, 57, -66, -1000, -1000,
	394, 169, 167, 165, 159, -1000, 225, 1406, 340, 1212,
	2373, -1000, -1000, -1000, -1000, 340, -1000, 1406, 1406, 1406,
	1406, 1406, 1406, 1406, 1406, 1406, 1406, 1406, 1406, 1406,
	1406, 1406, 1406, 1406, 1406, 1406, 1406, 1406, 1406, 1406,
	1406, 1406, 1406, 1406, 1406, 1406, 1406, -1000, -1000, -1000,
	-1000, -32, -1000, -1000, -1000, 1178, 1406, 1253, -10, 105,
	276, -1000, 1406, -5, 1406, -1000, -1000, 222, -1000, -1000,
	-1000, -1000, -1000, 2345, 6, 392, 1518, 388, 386, 1406,
	380, 1406, 1996, -96, -1000, 1968, -1000, 321, -1000, -1000,
	-1000, -1000, 49, -1000, -1000, 692, -1000, -1000, 270, -15,
	158, 36, -86, -1000, 2479, -90, -65, -1000, -1000, 26,
	-1000, 25, -1000, -1000, -1000, -1000, 1406, 24, -1000, 821,
	1406, -1000, 23, 184, 184, 355, 355, 355, 355, 222,
	222, -1000, -1000, -1000, 2508, 1088, 2500, 660, 660, 366,
	366, 1484, 2479, 2479, 2479, 2479, 2479, 2479, 2479, 2479,
	2479, 2479, 2479, -1000, 1406, 283, 2318, 157, 941, 1883,
	252, 340, 62, 2290, -1000, 224, 2263, -93, 4, 18,
	-89, 17, -16, -19, 673, -20, 2235, 1406, -1000, 1406,
	16, -41, 14, -1000, -1000, 270, -1000, 154, 13, 340,
	12, 1406, 340, -1000, 153, 2479, -93, -1000, 1099, 1395,
	152, -1000, -72, -1000, 309, 2208, 941, 1053, 1406, -1000,
	941, -1000, 60, 59, 220, 1406, 941, 1406, -1000, -1000,
	308, -1000, -1000, 1406, -63, 56, 320, -1000, -1000, -1000,
	1406, -1000, 1406, 218, 1406, -1000, 1406, -1000, 1949, -1000,
	-1000, -1000, -41, -1000, -1000, -1000, -1000, -1000, 82, -1000,
	-87, -1000, -1000, 1242, -1000, -1000, -1000, -1000, -1000, 1406,
	-82, -1000, -1000, -40, -1000, 281, 1212, 1331, -1000, 1406,
	1406, 252, 2180, -1000, 2479, 2153, -1000, 1406, -1000, -1000,
	1827, 1808, 1406, 933, 1752, 1406, -1000, 340, -1000, -84,
	941, -1000, 941, 502, 1406, 1733, 1661, -1000, 58, -1000,
	1406, -1000, 1406, -1000, 2479, 215, -1000, 1406, 1902, -90,
	941, 941, -76, -1000, 9, -41, 1406, -41, 1406, -1000,
	2125, 1633, 1406, 2098, 575, 1406, 2, 941, -1000, 941,
	-1000, 1549, -1000, 2070, -1000, 1406, -1000, 2479, -1000, 2453,
	-1000, -1000, -41, 1406, -41, 2043, 575, -1000, 2015, -1000,
	-1000, -41, -1000,
}
var yyPgo = [...]int{

	0, 1, 535, 11, 6, 533, 532, 337, 347, 531,
	16, 0, 168, 530, 8, 9, 14, 529, 18, 397,
	528, 525, 422, 523, 261, 522, 521, 505, 13, 501,
	500, 499, 490, 488, 435, 483, 4, 3, 351, 470,
	47, 12, 2, 7, 312, 481, 15, 479, 474, 390,
	472, 471, 91, 5, 458, 456, 446, 445, 441, 10,
	434,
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
	1, 1, 1, 1, 53, 53, 53, 53, 53, 33,
	33, 33, 46, 46, 45, 45, 57, 57, 34, 35,
	3, 3, 2, 2, 5, 5, 59, 59, 58, 42,
	42, 50, 50, 60, 50, 15, 15, 16, 16, 52,
	52, 52, 52, 9, 9, 9, 9, 9, 9, 9,
	9, 9, 9, 9, 9, 9, 9, 9, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	11, 11, 11, 11, 11, 11, 11, 11, 11, 11,
	13, 13, 13, 13, 13, 13, 13, 13, 13, 13,
	47, 47, 47, 47, 47, 14, 14, 14, 14, 14,
	14, 14, 14, 14, 14, 14, 14, 51, 27, 25,
	12, 12, 44, 41, 41,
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
	3, 5, 5, 7, 9, 4, 5, 7, 5, 1,
	5, 8, 4, 6, 5, 7, 9, 5, 7, 1,
	1, 1, 1, 2, 5, 4, 1, 1, 3, 7,
	3, 4, 1, 3, 7, 11, 0, 1, 0, 0,
	3, 2, 3, 0, 5, 0, 1, 1, 3, 3,
	5, 4, 4, 4, 4, 8, 6, 4, 10, 8,
	6, 4, 6, 6, 8, 4, 6, 8, 1, 1,
	4, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	2, 2, 2, 2, 2, 2, 1, 1, 3, 4,
	4, 4, 4, 6, 4, 1, 1, 1, 1, 2,
	2, 4, 4, 5, 2, 4, 1, 7, 9, 3,
	1, 3, 1, 2, 3,
}
var yyChk = [...]int{

	-1000, -54, -30, -29, -22, -39, -26, -31, -21, -19,
	27, 26, 22, -55, -34, -35, -5, 79, 80, 81,
	40, 31, -49, -20, 78, 76, 24, 74, -24, -44,
	75, 4, 5, 6, 7, 8, 9, 10, 29, -39,
	-22, -38, -32, 16, -44, -4, 110, -44, -19, -49,
	107, 107, 107, 110, 106, -41, -56, 107, 109, -4,
	106, 107, -44, -3, -58, -44, -58, -44, 107, -44,
	-38, -44, -4, 111, -28, 90, -44, -44, -44, -8,
	-6, -7, 100, -44, 106, 90, -28, -44, -43, 39,
	102, 107, 106, 107, 90, 104, 107, -28, 107, 110,
	-37, -1, 106, 25, 16, 18, 112, -44, 19, 23,
	72, 73, 81, -11, -12, -50, -28, 62, 64, 65,
	66, -34, -13, -9, -24, 24, 97, 102, 103, 101,
	41, 42, -47, -14, 107, 11, 28, 15, 14, 12,
	13, -51, -27, -25, 77, -10, 94, 115, -23, -17,
	-40, 33, 34, 37, 38, 39, 30, 32, -44, 108,
	108, 108, 111, -8, -7, -28, -11, -44, -12, -24,
	108, -18, -48, -24, -41, 108, 29, 39, -28, -59,
	114, -11, 90, -59, 108, -18, -28, -8, 111, -1,
	107, -44, 31, -44, -44, 113, -52, 107, 84, 115,
	-11, 106, 106, 106, 106, 107, 106, 54, 55, 57,
	56, 94, 95, 96, 97, 98, 99, 100, 93, 91,
	92, 58, 59, 60, 61, 48, 90, 43, 44, 45,
	46, 47, 50, 49, 51, 52, 53, 41, 42, 106,
	-4, -33, 67, 68, 69, -11, 107, 107, -12, -44,
	-36, -1, 107, -44, 107, 38, 34, -11, -11, -11,
	-11, -12, -12, -11, -24, 107, 107, 107, 107, 115,
	107, 107, -11, -15, -16, -11, -52, 107, 106, 106,
	106, 106, 107, 106, 108, 109, -44, 106, 109, 29,
	108, -18, -2, -3, -11, -42, -44, 108, 108, -18,
	111, -40, 106, 106, 106, 106, 90, -15, -44, -11,
	113, 106, -44, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, -11, -11, -11, -11, -11, -11, -11,
	-11, -11, -11, 110, 107, -4, -11, -15, 108, -11,
	90, 109, 66, -11, -41, -60, -11, 108, 108, 12,
	12, -15, 12, 12, -11, 12, -11, 109, 116, 109,
	34, 108, -18, -18, -43, 109, 106, 108, -59, 114,
	-59, 90, 114, 108, 108, -11, 108, 116, 113, -11,
	108, 106, -46, -45, -28, -11, 63, 108, 106, -36,
	108, -53, 82, 83, -12, 107, 108, 90, 108, -52,
	-12, -10, -14, 107, -44, 28, 97, 108, 108, 108,
	109, 108, 109, 116, 109, 108, 109, 108, -11, -16,
	108, -4, 108, -43, 106, 108, -3, 108, -11, -42,
	-44, 106, -52, -11, 116, 116, 106, 111, -46, 70,
	-57, 71, 31, 108, -36, -36, 115, -11, -36, 107,
	107, 90, -11, -36, -11, -11, -52, 107, 38, 34,
	-11, -11, 90, -11, -11, 109, -4, 114, 116, -15,
	113, 110, 63, -11, 106, -11, -11, -53, 108, 108,
	109, 108, 109, 108, -11, 116, 108, 109, -11, -42,
	113, -37, -46, -36, -15, 108, 109, 108, 109, 106,
	-11, -11, 90, -11, 95, 109, -59, -37, 111, 108,
	-4, -11, -4, -11, 108, 109, 108, -11, 108, -11,
	108, -36, 108, 109, 108, -11, 95, -4, -11, -4,
	108, 108, -4,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 65, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 0, 0, 0,
	21, 0, 25, 0, 0, 0, 138, 138, 0, 0,
	0, 40, 41, 42, 43, 44, 45, 46, 232, 4,
	7, 66, 67, 0, 0, 11, 79, 0, 13, 0,
	0, 0, 0, 0, 23, 0, 0, 79, 0, 49,
	50, 0, 0, 0, 0, 0, 0, 22, 79, 0,
	68, 0, 10, 77, 79, 0, 0, 0, 0, 0,
	71, 73, 0, 79, 24, 0, 0, 233, 0, 0,
	0, 79, 128, 136, 0, 0, 136, 0, 79, 0,
	79, 80, 83, 0, 0, 0, 0, 230, 0, 0,
	0, 0, 0, 0, 218, 0, 0, 0, 0, 79,
	0, 109, 168, 169, 0, 0, 0, 0, 0, 0,
	0, 0, 206, 207, 0, 0, 0, 0, 0, 0,
	0, 215, 216, 217, 0, 226, 0, 145, 30, 31,
	33, 0, 37, 39, 35, 27, 28, 29, 0, 0,
	0, 0, 69, 72, 74, 0, 0, 230, 218, 0,
	58, 0, 62, 0, 234, 0, 52, 0, 0, 0,
	137, 130, 0, 139, 56, 0, 0, 0, 78, 81,
	0, 0, 0, 0, 0, 89, 224, 145, 0, 0,
	0, 91, 92, 93, 94, 0, 96, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 219, 220, 98,
	99, 0, 119, 120, 121, 0, 0, 145, 0, 230,
	0, 82, 0, -2, 0, 35, 37, 200, 201, 202,
	203, 204, 205, 0, 0, 0, 145, 0, 0, 0,
	0, 0, 0, 0, 146, 147, 32, 0, 12, 18,
	19, 20, 0, 26, 61, 0, 64, 51, 0, 53,
	0, 0, 136, 132, 131, 136, 0, 59, 57, 0,
	70, 0, 85, 86, 87, 88, 0, 0, 231, 0,
	0, 90, 0, 182, 183, 184, 185, 186, 187, 188,
	189, 190, 191, 192, 193, 194, 195, 196, 197, 198,
	199, 0, 171, 172, 173, 174, 175, 176, 177, 178,
	179, 180, 181, 79, 0, 100, 0, 0, 79, 147,
	0, 0, 0, 0, 142, 0, 0, 208, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 229, 0,
	0, 0, 0, 63, 54, 0, 47, 0, 0, 137,
	0, 0, 139, 60, 0, 170, 222, 149, 0, 0,
	0, 97, 0, -2, 0, 0, 79, -2, 0, 105,
	79, 112, 0, 0, 0, 0, 79, 0, 214, 209,
	210, 211, 212, 0, 230, 0, 0, 153, 154, 221,
	0, 157, 0, 161, 0, 165, 0, 225, 0, 148,
	34, 75, 0, 55, 48, 129, 133, 134, 0, 140,
	0, 84, 223, 0, 151, 152, 95, 110, 123, 145,
	0, 126, 127, 0, 101, 102, 145, 0, 106, 0,
	0, 0, 0, 108, 144, 0, 224, 145, 36, 38,
	0, 0, 0, 0, 0, 0, 76, 139, 150, 0,
	79, 79, 79, 0, 145, 0, 0, 113, 0, 213,
	0, 156, 0, 160, 163, 162, 166, 0, 0, 136,
	79, -2, 0, 103, 0, 0, 0, 0, 0, 107,
	0, 0, 0, 0, 227, 0, 0, -2, 111, 79,
	114, 0, 117, 0, 155, 0, 159, 164, 167, 0,
	135, 104, 0, 0, 0, 0, 228, 115, 0, 118,
	158, 0, 116,
}
var yyTok1 = [...]int{

	1, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	114, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 102, 3, 101, 3, 100, 93, 3,
	107, 108, 98, 96, 109, 97, 3, 99, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 113, 106,
	94, 90, 95, 104, 112, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 115, 3, 116, 92, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 110, 91, 111, 103,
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
	82, 83, 84, 85, 86, 87, 88, 89, 105,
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
//line grammar.y:309
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.Trace("start")
			lex.script = yyDollar[1].script
		}
	case 2:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:318
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = yyDollar[1].script
		}
	case 3:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:323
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
//line grammar.y:335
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
//line grammar.y:345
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
//line grammar.y:359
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
//line grammar.y:373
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
//line grammar.y:392
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:397
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:405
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
//line grammar.y:414
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:422
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Alias{yy: yyDollar[1], From: yyDollar[2].sval, To: yyDollar[4].sval}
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
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:452
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &NoSideEffectDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 19:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:457
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &HasSideEffectDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 20:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:462
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &ReferenceDecl{yy: yyDollar[1], FuncName: yyDollar[3].sval}
		}
	case 21:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:467
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 22:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:478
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
//line grammar.y:490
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
//line grammar.y:504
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
//line grammar.y:528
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
//line grammar.y:538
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
//line grammar.y:557
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:561
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 29:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:565
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 30:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:572
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 31:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:577
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 32:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:582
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
//line grammar.y:593
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 34:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:598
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
//line grammar.y:611
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 36:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:616
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 37:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:624
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 38:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:629
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:634
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:642
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:647
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:653
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:659
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 44:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:664
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 45:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:669
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 46:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:674
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 47:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:682
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 48:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:688
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 49:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:698
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 50:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:705
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 51:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:712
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
//line grammar.y:736
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 53:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:740
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 54:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:744
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 55:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:748
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 56:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:756
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 57:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:761
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 58:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:766
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 59:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:771
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 60:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:777
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 61:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:783
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 62:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:792
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 63:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:800
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 64:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:811
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 65:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:819
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 66:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:827
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 67:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:838
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 68:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:846
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 69:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:857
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
//line grammar.y:870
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
//line grammar.y:883
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 72:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:891
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 73:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:900
		{
			yyVAL.event = yyDollar[1].event
		}
	case 74:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:904
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 75:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:912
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
//line grammar.y:921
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
//line grammar.y:935
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 78:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:940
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
//line grammar.y:952
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 80:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:962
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
//line grammar.y:978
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
//line grammar.y:996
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
//line grammar.y:1009
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 84:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1014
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
//line grammar.y:1026
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 86:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1034
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 87:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1042
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 88:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1050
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
//line grammar.y:1060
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
//line grammar.y:1070
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 91:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1078
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 92:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1085
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 93:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1092
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 94:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1099
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Continue{
				yy: yyDollar[1],
			}
		}
	case 95:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1106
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
//line grammar.y:1116
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 97:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1121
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
//line grammar.y:1135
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
//line grammar.y:1148
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 100:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1153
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
//line grammar.y:1162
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
//line grammar.y:1172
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
//line grammar.y:1181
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
//line grammar.y:1191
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
//line grammar.y:1206
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &For{
				yy:    yyDollar[1],
				Expr2: True,
				Body:  yyDollar[4].statement,
			}
		}
	case 106:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1215
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &For{
				yy:    yyDollar[1],
				Expr2: yyDollar[3].expression,
				Body:  yyDollar[5].statement,
			}
		}
	case 107:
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
	case 108:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1233
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &While{
				yy:   yyDollar[1],
				Expr: yyDollar[3].expression,
				Body: yyDollar[5].statement,
			}
		}
	case 109:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1242
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 110:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1247
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 111:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1253
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 112:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1260
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].rrange.Target = yyDollar[2].expression.(*LValue)
			yyVAL.anything = yyDollar[4].rrange
		}
	case 113:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1266
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[6].rrange.I = yyDollar[2].expression.(*LValue)
			yyDollar[6].rrange.Target = yyDollar[4].expression.(*LValue)
			yyVAL.anything = yyDollar[6].rrange
		}
	case 114:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1276
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:   yyDollar[1],
				List: yyDollar[3].expression,
				Body: yyDollar[5].block,
			}
		}
	case 115:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1285
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:     yyDollar[1],
				List:   yyDollar[3].expression,
				Stride: yyDollar[5].expression,
				Body:   yyDollar[7].block,
			}
		}
	case 116:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:1295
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
	case 117:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1306
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.rrange = &Range{
				yy:      yyDollar[1],
				List:    yyDollar[3].expression,
				Body:    yyDollar[5].block,
				Reverse: true,
			}
		}
	case 118:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1316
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
	case 119:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1330
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 120:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1335
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 121:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1340
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 122:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1348
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 123:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1356
		{
			setScope(&yyVAL, yylex, yyDollar)
			cases := append([]*Case{yyDollar[1].switchcase}, yyDollar[2].switcher.Cases...)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: cases,
			}
		}
	case 124:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1368
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Exprs:      yyDollar[3].exprlist.Exprs,
				Statements: yyDollar[5].statementlist,
			}
		}
	case 125:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1377
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 128:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1393
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 129:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1401
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 130:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1410
		{
			setScope(&yyVAL, yylex, yyDollar)
			v := constEval(yyDollar[3].expression)
			if v == nil {
				yyDollar[3].Errorf("consts must be constants: %T", yyDollar[3].expression)
				v = yyDollar[3].expression
			}
			yyVAL.statement = yyDollar[1].newConst(yyDollar[1].sval, v)
		}
	case 131:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1420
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
	case 132:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1437
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 133:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1445
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 134:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1454
		{
			setScope(&yyVAL, yylex, yyDollar)
			var s []*Const
			for i, n := range yyDollar[5].strings {
				s = append(s, yyDollar[5].newConst(n, &IntConstant{yy: yyDollar[5], Val: int32(i)}))
			}
			yyVAL.enum = &Enum{yy: yyDollar[1], Enums: s}
		}
	case 135:
		yyDollar = yyS[yypt-11 : yypt+1]
//line grammar.y:1463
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
	case 136:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1484
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 137:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1491
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 138:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1498
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = true
		}
	case 139:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1510
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 140:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1518
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 141:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1526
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
	case 142:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1539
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
	case 143:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1561
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variabledecl = &VariableDecl{
				yy:   yyDollar[1],
				Type: yyDollar[1].keyword,
				Name: yyDollar[2].sval,
			}

			yyDollar[1].addIdentifier(yyDollar[1].keyword, yyDollar[2].sval, yyVAL.variabledecl)
		}
	case 144:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1572
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 145:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1582
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 146:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1589
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 147:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1597
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 148:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1602
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 149:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1611
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 150:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1619
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[4].expression,
			}
		}
	case 151:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1628
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  &IntConstant{yy: yyDollar[1], Val: -1},
			}
		}
	case 152:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1637
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: &IntConstant{yy: yyDollar[1], Val: 0},
				Stop:  yyDollar[3].expression,
			}
		}
	case 153:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1649
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataAvailable",
			}
		}
	case 154:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1657
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataCountKeys",
			}
		}
	case 155:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1665
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 156:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1674
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{yyDollar[5].expression, End64K},
			}
		}
	case 157:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1683
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataListKeys",
				Parameters: []Expression{ZeroInt, End64K},
			}
		}
	case 158:
		yyDollar = yyS[yypt-10 : yypt+1]
//line grammar.y:1692
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, yyDollar[9].expression},
			}
		}
	case 159:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1701
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression, End64K},
			}
		}
	case 160:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1710
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataFindKeys",
				Parameters: []Expression{yyDollar[5].expression, ZeroInt, End64K},
			}
		}
	case 161:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1719
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataRead",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 162:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1728
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataReadProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[5].expression},
			}
		}
	case 163:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1737
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWrite",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[6].expression},
			}
		}
	case 164:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1746
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataWriteProtected",
				Parameters: []Expression{yyDollar[3].expression, yyDollar[8].expression, yyDollar[5].expression},
			}
		}
	case 165:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1755
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:   yyDollar[1],
				Name: "llLinksetDataReset",
			}
		}
	case 166:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1763
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDelete",
				Parameters: []Expression{yyDollar[5].expression},
			}
		}
	case 167:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1772
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "llLinksetDataDeleteProtected",
				Parameters: []Expression{yyDollar[5].expression, yyDollar[7].expression},
			}
		}
	case 170:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1786
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkList(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyDollar[2].slice.Value = yyDollar[4].expression
			yyVAL.expression = yyDollar[2].slice
		}
	case 171:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1795
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    '=',
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 172:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1805
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(ADD_ASSIGN),
				Left:  yyDollar[1].expression,
				Right: yyDollar[3].expression,
			}
		}
	case 173:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1815
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Binop{
				yy:    yyDollar[2],
				Op:    KeyWord(SUB_ASSIGN),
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
				Op:    KeyWord(MUL_ASSIGN),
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
				Op:    KeyWord(DIV_ASSIGN),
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
				Op:    KeyWord(MOD_ASSIGN),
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
	case 178:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1870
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
	case 179:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1885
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
	case 180:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1900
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
	case 181:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1915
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
	case 182:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1930
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 183:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1935
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 184:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1940
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 185:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1945
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 186:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1950
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 187:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1955
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 188:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1960
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 189:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1965
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 190:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1970
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 191:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1975
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 192:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1980
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 193:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1985
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 194:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1990
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 195:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1995
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 196:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2000
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 197:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2005
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 198:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2010
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 199:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2015
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 200:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2023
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
	case 201:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2039
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '!',
				Right: yyDollar[2].expression,
			}
		}
	case 202:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2048
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '~',
				Right: yyDollar[2].expression,
			}
		}
	case 203:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2057
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 204:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2062
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(INC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 205:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2071
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(DEC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 206:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2080
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 207:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2085
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 208:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2090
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
	case 209:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2102
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 210:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2112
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
//line grammar.y:2121
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 212:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2130
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 213:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:2139
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[5].expression,
			}
		}
	case 214:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2148
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[1].keyword,
				Value: yyDollar[3].expression,
			}
		}
	case 215:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2160
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 216:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2165
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 217:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2170
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 218:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2175
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 219:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2180
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 220:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2189
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 221:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2198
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
	case 222:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2210
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 223:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2219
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
	case 224:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2230
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 225:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2238
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].Errorf("print is an internal LL function")
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "print",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 226:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2248
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 227:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2256
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.vector = &Vector{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
			}
		}
	case 228:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:2269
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
	case 229:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2283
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
	case 230:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2300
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
//line grammar.y:2309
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
//line grammar.y:2345
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 233:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2354
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 234:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2360
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
