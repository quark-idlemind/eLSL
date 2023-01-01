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
const EQ = 57390
const NEQ = 57391
const GEQ = 57392
const LEQ = 57393
const BOOLEAN_AND = 57394
const BOOLEAN_OR = 57395
const SHIFT_LEFT = 57396
const SHIFT_RIGHT = 57397
const IF = 57398
const ELSE = 57399
const FOR = 57400
const DO = 57401
const WHILE = 57402
const SWITCH = 57403
const RSWITCH = 57404
const ISWITCH = 57405
const CASE = 57406
const DEFAULT = 57407
const BREAK = 57408
const ENUM = 57409
const VOID = 57410
const EVENT_DECL = 57411
const PRINT = 57412
const GETPRIMS = 57413
const PERIOD = 57414
const TOUCH_INVALID_VECTOR = 57415
const TOUCH_INVALID_TEXCOORD = 57416
const LOWER_THAN_IF_ELSE = 57417
const LOWER_THAN_IF = 57418
const LOWER_THAN_ELSE = 57419
const INITIALIZER = 57420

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
	-1, 228,
	94, 128,
	-2, 130,
	-1, 348,
	99, 109,
	-2, 76,
	-1, 352,
	61, 76,
	62, 76,
	63, 76,
	98, 76,
	-2, 181,
	-1, 432,
	61, 76,
	62, 76,
	63, 76,
	98, 76,
	-2, 112,
	-1, 442,
	61, 76,
	62, 76,
	63, 76,
	98, 76,
	-2, 111,
}

const yyNprod = 212
const yyPrivate = 57344

var yyTokenNames []string
var yyStates []string

const yyLast = 2500

var yyAct = [...]int{

	102, 161, 92, 151, 25, 58, 245, 329, 264, 247,
	25, 347, 365, 80, 43, 226, 25, 122, 415, 105,
	376, 150, 131, 327, 50, 227, 324, 342, 221, 222,
	162, 343, 340, 431, 420, 54, 443, 390, 225, 137,
	215, 216, 217, 269, 145, 305, 227, 68, 304, 55,
	153, 343, 421, 44, 44, 49, 52, 67, 53, 36,
	91, 48, 336, 53, 69, 229, 322, 36, 257, 254,
	446, 444, 78, 113, 385, 436, 383, 44, 149, 380,
	372, 359, 155, 89, 345, 344, 338, 163, 266, 253,
	165, 103, 157, 155, 356, 148, 113, 229, 251, 93,
	177, 243, 241, 160, 156, 223, 220, 218, 172, 90,
	168, 88, 113, 85, 103, 83, 232, 233, 234, 235,
	213, 52, 171, 63, 239, 224, 56, 240, 226, 389,
	103, 382, 44, 353, 244, 248, 363, 229, 337, 274,
	167, 236, 238, 273, 272, 271, 256, 250, 212, 180,
	249, 28, 29, 30, 31, 32, 33, 34, 35, 179,
	84, 76, 81, 313, 155, 263, 36, 262, 86, 190,
	191, 192, 155, 28, 29, 30, 31, 32, 33, 34,
	35, 164, 87, 276, 277, 278, 279, 280, 281, 282,
	283, 284, 285, 286, 287, 288, 289, 290, 291, 292,
	293, 294, 295, 296, 297, 298, 299, 300, 301, 302,
	303, 260, 270, 188, 189, 190, 191, 192, 82, 268,
	307, 310, 77, 240, 312, 71, 248, 308, 316, 74,
	320, 70, 314, 306, 28, 29, 30, 31, 32, 33,
	34, 35, 248, 332, 325, 73, 311, 330, 323, 422,
	351, 210, 211, 318, 159, 155, 18, 59, 155, 395,
	39, 198, 199, 339, 412, 267, 341, 36, 411, 174,
	36, 335, 258, 28, 29, 30, 31, 32, 33, 34,
	35, 158, 61, 28, 29, 30, 31, 32, 33, 34,
	35, 188, 189, 190, 191, 192, 392, 394, 146, 19,
	41, 65, 333, 9, 4, 334, 350, 142, 319, 143,
	393, 38, 47, 113, 358, 141, 46, 169, 362, 51,
	147, 110, 14, 13, 349, 373, 259, 375, 14, 5,
	1, 103, 248, 124, 37, 104, 154, 121, 354, 348,
	368, 378, 15, 386, 366, 367, 384, 379, 214, 40,
	381, 7, 387, 2, 400, 113, 113, 402, 3, 113,
	391, 113, 405, 125, 408, 166, 6, 127, 349, 126,
	409, 135, 404, 103, 103, 152, 8, 103, 416, 103,
	397, 398, 20, 410, 401, 136, 403, 328, 111, 72,
	16, 261, 0, 248, 0, 417, 0, 0, 0, 419,
	423, 0, 210, 211, 202, 203, 204, 205, 206, 200,
	208, 207, 209, 0, 0, 428, 0, 0, 0, 0,
	0, 0, 0, 432, 113, 248, 113, 430, 0, 0,
	440, 435, 441, 433, 442, 113, 113, 439, 281, 445,
	0, 349, 103, 201, 103, 0, 113, 0, 113, 281,
	93, 434, 0, 103, 103, 0, 112, 26, 0, 0,
	0, 93, 171, 26, 103, 0, 103, 42, 45, 26,
	0, 0, 171, 447, 0, 0, 0, 0, 0, 57,
	60, 0, 62, 0, 64, 182, 183, 185, 184, 196,
	197, 198, 199, 0, 0, 0, 0, 0, 66, 0,
	0, 0, 0, 0, 0, 75, 0, 0, 0, 0,
	79, 0, 0, 0, 0, 0, 194, 195, 193, 186,
	187, 188, 189, 190, 191, 192, 0, 144, 0, 75,
	0, 75, 0, 0, 331, 0, 0, 0, 361, 0,
	0, 360, 0, 0, 0, 0, 0, 0, 75, 0,
	0, 0, 0, 173, 175, 176, 0, 0, 0, 28,
	29, 30, 31, 32, 33, 34, 35, 0, 0, 0,
	228, 60, 0, 0, 0, 0, 237, 237, 0, 128,
	36, 142, 0, 143, 138, 0, 242, 139, 140, 141,
	132, 0, 119, 120, 0, 0, 0, 0, 0, 28,
	29, 30, 31, 32, 33, 34, 35, 96, 0, 97,
	99, 0, 255, 0, 100, 114, 95, 0, 60, 128,
	36, 142, 265, 143, 138, 130, 0, 139, 140, 141,
	132, 0, 119, 120, 185, 184, 0, 133, 198, 199,
	115, 0, 0, 0, 118, 116, 117, 129, 0, 0,
	123, 106, 0, 107, 108, 109, 0, 0, 134, 406,
	0, 101, 0, 0, 0, 130, 186, 187, 188, 189,
	190, 191, 192, 0, 0, 0, 0, 133, 0, 0,
	115, 0, 0, 315, 118, 116, 117, 129, 0, 94,
	123, 0, 0, 0, 170, 98, 0, 0, 134, 28,
	29, 30, 31, 32, 33, 34, 35, 96, 0, 97,
	99, 0, 0, 0, 100, 114, 95, 0, 0, 128,
	36, 142, 0, 143, 138, 0, 0, 139, 140, 141,
	132, 0, 119, 120, 0, 182, 183, 185, 184, 196,
	197, 198, 199, 28, 29, 30, 31, 32, 33, 34,
	35, 106, 0, 107, 108, 109, 0, 0, 0, 0,
	0, 101, 0, 0, 0, 130, 194, 195, 193, 186,
	187, 188, 189, 190, 191, 192, 0, 133, 0, 370,
	115, 0, 0, 0, 118, 116, 117, 129, 361, 94,
	123, 360, 0, 0, 0, 98, 0, 60, 134, 0,
	388, 28, 29, 30, 31, 32, 33, 34, 35, 96,
	0, 97, 99, 0, 0, 0, 100, 114, 95, 0,
	0, 128, 36, 142, 0, 143, 138, 0, 0, 139,
	140, 141, 132, 0, 119, 120, 0, 0, 0, 0,
	28, 29, 30, 31, 32, 33, 34, 35, 0, 0,
	0, 0, 0, 106, 0, 107, 108, 109, 0, 0,
	128, 36, 142, 101, 143, 138, 0, 130, 139, 140,
	141, 132, 0, 119, 120, 388, 0, 0, 0, 133,
	0, 0, 115, 0, 0, 0, 118, 116, 117, 129,
	0, 94, 123, 0, 0, 0, 0, 98, 0, 0,
	399, 0, 0, 0, 0, 0, 130, 210, 211, 202,
	203, 204, 205, 206, 0, 208, 207, 209, 133, 0,
	0, 115, 0, 0, 0, 118, 116, 117, 129, 0,
	0, 123, 0, 0, 0, 0, 0, 317, 0, 246,
	28, 29, 30, 31, 32, 33, 34, 35, 201, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	128, 36, 142, 0, 143, 138, 0, 0, 139, 140,
	141, 132, 0, 119, 120, 0, 0, 0, 0, 28,
	29, 30, 31, 32, 33, 34, 35, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 128,
	36, 142, 0, 143, 138, 0, 130, 139, 140, 141,
	132, 0, 119, 120, 0, 0, 0, 0, 133, 0,
	0, 115, 0, 0, 0, 118, 116, 117, 129, 0,
	0, 123, 0, 0, 0, 0, 0, 317, 0, 134,
	0, 0, 0, 0, 0, 130, 0, 28, 29, 30,
	31, 32, 33, 34, 35, 0, 0, 133, 0, 0,
	115, 0, 0, 0, 118, 116, 117, 129, 36, 0,
	123, 309, 0, 0, 0, 0, 0, 0, 134, 28,
	29, 30, 31, 32, 33, 34, 35, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 128,
	36, 142, 0, 143, 138, 0, 0, 139, 140, 141,
	132, 27, 119, 120, 21, 0, 0, 0, 28, 29,
	30, 31, 32, 33, 34, 35, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 128, 36,
	142, 0, 143, 138, 0, 130, 139, 140, 141, 132,
	0, 119, 120, 0, 0, 0, 0, 133, 0, 0,
	115, 0, 0, 0, 118, 116, 117, 129, 0, 178,
	123, 0, 0, 0, 0, 0, 0, 0, 134, 0,
	0, 0, 0, 0, 130, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 133, 0, 0, 115,
	0, 0, 0, 118, 116, 117, 129, 0, 0, 123,
	0, 0, 0, 0, 0, 0, 0, 134, 28, 29,
	30, 31, 32, 33, 34, 35, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 128, 36,
	142, 0, 143, 138, 0, 0, 139, 140, 141, 132,
	0, 119, 120, 0, 0, 0, 0, 28, 29, 30,
	31, 32, 33, 34, 35, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 128, 36, 142,
	0, 143, 231, 0, 130, 139, 230, 141, 132, 0,
	119, 120, 0, 0, 0, 0, 133, 0, 0, 115,
	0, 0, 0, 118, 116, 117, 129, 0, 0, 123,
	0, 0, 0, 0, 0, 0, 0, 246, 0, 0,
	0, 0, 0, 130, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 133, 0, 0, 115, 0,
	0, 0, 118, 116, 117, 129, 0, 0, 123, 0,
	0, 0, 0, 0, 0, 0, 134, 28, 29, 30,
	31, 32, 33, 34, 35, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 128, 36, 142,
	0, 143, 138, 0, 0, 139, 140, 141, 132, 0,
	119, 120, 0, 0, 0, 0, 28, 29, 30, 31,
	32, 33, 34, 35, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 128, 36, 142, 0,
	143, 138, 0, 130, 139, 140, 141, 132, 0, 119,
	120, 0, 0, 0, 0, 133, 0, 0, 115, 0,
	0, 0, 118, 116, 117, 129, 0, 0, 219, 0,
	0, 0, 0, 0, 0, 0, 134, 0, 0, 0,
	0, 0, 130, 0, 0, 182, 183, 185, 184, 196,
	197, 198, 199, 0, 0, 0, 0, 0, 0, 0,
	0, 118, 116, 117, 129, 0, 0, 123, 0, 0,
	0, 0, 0, 0, 0, 134, 194, 195, 193, 186,
	187, 188, 189, 190, 191, 192, 182, 183, 185, 184,
	196, 197, 198, 199, 0, 0, 0, 0, 0, 0,
	0, 426, 0, 0, 0, 0, 0, 0, 0, 182,
	183, 185, 184, 0, 0, 198, 199, 194, 195, 193,
	186, 187, 188, 189, 190, 191, 192, 182, 183, 185,
	184, 196, 197, 198, 199, 0, 0, 0, 0, 0,
	0, 0, 413, 186, 187, 188, 189, 190, 191, 192,
	0, 0, 0, 0, 0, 0, 0, 0, 194, 195,
	193, 186, 187, 188, 189, 190, 191, 192, 182, 183,
	185, 184, 196, 197, 198, 199, 0, 0, 0, 0,
	0, 0, 0, 407, 0, 0, 0, 0, 0, 0,
	0, 182, 183, 185, 184, 0, 0, 198, 199, 194,
	195, 193, 186, 187, 188, 189, 190, 191, 192, 182,
	183, 185, 184, 196, 197, 198, 199, 0, 0, 0,
	0, 0, 418, 195, 193, 186, 187, 188, 189, 190,
	191, 192, 182, 183, 185, 184, 196, 197, 198, 199,
	194, 195, 193, 186, 187, 188, 189, 190, 191, 192,
	0, 0, 0, 0, 0, 0, 0, 0, 331, 0,
	0, 0, 377, 194, 195, 193, 186, 187, 188, 189,
	190, 191, 192, 128, 36, 142, 0, 143, 138, 0,
	0, 139, 140, 141, 132, 377, 0, 0, 0, 182,
	183, 185, 184, 196, 197, 198, 199, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 130,
	194, 195, 193, 186, 187, 188, 189, 190, 191, 192,
	0, 133, 0, 0, 371, 0, 0, 355, 331, 0,
	0, 129, 0, 0, 369, 0, 0, 0, 0, 0,
	0, 0, 134, 182, 183, 185, 184, 196, 197, 198,
	199, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 182, 183, 185, 184, 196, 197, 198,
	199, 0, 0, 0, 194, 195, 193, 186, 187, 188,
	189, 190, 191, 192, 182, 183, 185, 184, 196, 197,
	198, 199, 0, 44, 194, 195, 193, 186, 437, 188,
	189, 190, 191, 192, 182, 183, 185, 184, 196, 197,
	198, 199, 438, 0, 0, 194, 195, 193, 186, 187,
	188, 189, 190, 191, 192, 182, 183, 185, 184, 196,
	197, 198, 199, 429, 0, 194, 195, 193, 186, 187,
	188, 189, 190, 191, 192, 182, 183, 185, 184, 196,
	197, 198, 199, 414, 0, 0, 194, 195, 193, 186,
	187, 188, 189, 190, 191, 192, 182, 183, 185, 184,
	196, 197, 198, 199, 331, 0, 194, 195, 193, 186,
	187, 188, 189, 190, 191, 192, 182, 183, 185, 184,
	196, 197, 198, 199, 326, 0, 0, 194, 195, 193,
	186, 187, 188, 189, 190, 191, 192, 0, 0, 0,
	0, 0, 0, 0, 427, 0, 0, 194, 195, 193,
	186, 187, 188, 189, 190, 191, 192, 0, 0, 0,
	0, 0, 0, 0, 425, 182, 183, 185, 184, 196,
	197, 198, 199, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 182, 183, 185, 184, 196, 197, 198,
	199, 0, 0, 0, 0, 0, 194, 195, 193, 186,
	187, 188, 189, 190, 191, 192, 0, 0, 0, 0,
	0, 0, 0, 396, 194, 195, 193, 186, 187, 188,
	189, 190, 191, 192, 0, 0, 0, 0, 0, 0,
	0, 374, 182, 183, 185, 184, 196, 197, 198, 199,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	182, 183, 185, 184, 196, 197, 198, 199, 0, 0,
	0, 0, 0, 194, 195, 193, 186, 187, 188, 189,
	190, 191, 192, 0, 0, 0, 0, 0, 0, 0,
	364, 194, 195, 193, 186, 187, 188, 189, 190, 191,
	192, 0, 0, 0, 0, 0, 0, 0, 357, 182,
	183, 185, 184, 196, 197, 198, 199, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 182, 183, 185,
	184, 196, 197, 198, 199, 0, 0, 0, 0, 0,
	194, 195, 193, 186, 187, 188, 189, 190, 191, 192,
	0, 0, 0, 0, 0, 0, 0, 352, 194, 195,
	193, 186, 187, 188, 189, 190, 191, 192, 0, 0,
	0, 0, 0, 0, 0, 321, 182, 183, 185, 184,
	196, 197, 198, 199, 0, 0, 0, 0, 0, 0,
	0, 0, 182, 183, 185, 184, 196, 197, 198, 199,
	0, 0, 0, 0, 0, 0, 0, 194, 195, 193,
	186, 187, 188, 189, 190, 191, 192, 0, 0, 0,
	0, 0, 424, 194, 195, 193, 186, 187, 188, 189,
	190, 191, 192, 0, 0, 0, 0, 0, 346, 182,
	183, 185, 184, 196, 197, 198, 199, 0, 0, 0,
	0, 0, 0, 0, 0, 182, 183, 185, 184, 196,
	197, 198, 199, 0, 0, 0, 0, 0, 0, 0,
	194, 195, 193, 186, 187, 188, 189, 190, 191, 192,
	0, 0, 0, 0, 0, 275, 194, 195, 193, 186,
	187, 188, 189, 190, 191, 192, 0, 0, 0, 0,
	0, 252, 182, 183, 185, 184, 196, 197, 198, 199,
	0, 0, 0, 0, 0, 0, 0, 0, 182, 183,
	185, 184, 196, 197, 198, 199, 0, 0, 0, 0,
	0, 0, 0, 194, 195, 193, 186, 187, 188, 189,
	190, 191, 192, 0, 0, 0, 0, 0, 181, 194,
	195, 193, 186, 448, 188, 189, 190, 191, 192, 182,
	183, 185, 184, 196, 197, 198, 199, 0, 0, 182,
	183, 185, 184, 0, 0, 198, 199, 182, 183, 185,
	184, 0, 0, 198, 199, 0, 0, 0, 0, 0,
	194, 195, 193, 186, 187, 188, 189, 190, 191, 192,
	194, 195, 193, 186, 187, 188, 189, 190, 191, 192,
	193, 186, 187, 188, 189, 190, 191, 192, 28, 29,
	30, 31, 32, 33, 34, 35, 0, 0, 0, 0,
	0, 0, 12, 0, 23, 0, 11, 10, 0, 36,
	0, 18, 28, 29, 30, 31, 32, 33, 34, 35,
	17, 0, 0, 0, 0, 0, 12, 0, 23, 0,
	11, 10, 0, 36, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 17, 0, 0, 0, 0, 0,
	0, 24, 27, 22, 0, 21, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 24, 27, 22, 0, 21,
}
var yyPact = [...]int{

	2404, -1000, -1000, -1000, 229, -1000, 2428, 288, -1000, -1000,
	34, 245, 1043, -1000, -1000, -1000, -1000, -1000, -37, -39,
	-45, 31, 245, 245, -1000, 245, 28, 245, -1000, -1000,
	-1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000, -1000,
	288, 245, -44, -1000, -52, 153, -1000, 26, 141, -1000,
	67, 144, -1000, 245, -1000, -1000, 128, 20, 66, 18,
	90, 16, -1000, -1000, 14, -1000, -38, -1000, -1000, 695,
	245, -55, 141, -1000, 245, -1000, -1000, 1114, 279, -34,
	-4, 256, 220, -1000, -1000, -72, 1114, 103, -72, 269,
	-1000, 141, 595, -1000, -1000, 13, 242, 245, 245, 1075,
	65, 55, 2244, 365, 54, -21, 1353, 11, 695, 10,
	-1000, -1000, -57, 42, 245, 1253, 1114, 1114, 1114, 245,
	245, -1000, -1000, 1114, -1000, -1000, -1000, -1000, 7, 245,
	6, -1000, -1000, 1114, 1214, -1000, -1000, -78, -1000, -1000,
	-1000, -1000, -1000, -1000, 53, -1000, -1000, -1000, 3, 2197,
	870, 2, -1000, -7, -28, 245, -1000, 52, -29, 247,
	230, 245, -1000, 2301, 1114, 245, -1000, -8, 169, -56,
	-1000, -1000, 281, 51, 50, 49, 45, 2181, -1000, -1000,
	-1000, -1000, 1114, 1114, 1114, 1114, 1114, 1114, 1114, 1114,
	1114, 1114, 1114, 1114, 1114, 1114, 1114, 1114, 1114, 1114,
	1114, 1114, 1114, 1114, 1114, 1114, 1114, 1114, 1114, 1114,
	-1000, -1000, -1000, -1000, -50, -1000, -1000, -1000, 1725, 1114,
	975, 186, -1000, 1114, 85, 1114, 245, 936, -34, 1114,
	-1000, -1000, 83, -1000, -1000, -1000, -1000, 56, -1000, 2069,
	-30, 1114, -77, 1114, 1827, -81, 1214, -1000, 1807, -1000,
	-1000, 147, -1000, -1000, 739, -1000, -1000, 128, -35, 44,
	-10, -70, -1000, 2301, -72, -51, -1000, -1000, -11, -1000,
	-12, -1000, -1000, -1000, -1000, -1000, 584, 584, 207, 207,
	207, 207, 83, 83, -1000, -1000, -1000, 1481, 1563, 2319,
	2311, 2311, 129, 129, 2134, 2301, 2301, 2301, 2301, 2301,
	2301, 2301, 2301, 2301, -1000, 1114, 193, 2051, 39, 695,
	1661, -1, 2002, 1114, -15, -1000, 687, 1114, -1000, 58,
	1984, -78, 1669, -16, 1114, 1935, 1114, -1000, -84, -1000,
	1581, 1114, -44, -17, -1000, -1000, 128, -1000, 37, -20,
	245, -22, 1114, 245, -1000, 35, -1000, -62, -1000, 232,
	1917, 695, 797, 1114, -1000, 695, 1114, 695, 2301, -78,
	-1000, 555, 1499, 1114, -1000, -1000, 214, -1000, -1000, 1114,
	-57, 235, -1000, 1458, -1000, 1786, -86, 1114, -1000, -1000,
	-44, -1000, -1000, -1000, -1000, -1000, 1540, -1000, -71, -1000,
	-1000, -1000, 1114, -67, -1000, -1000, -46, -1000, 192, 836,
	2118, -1000, 1868, -1000, -1000, 1417, -1000, -1000, 2301, 1848,
	-1000, -1000, -1000, -1000, 1114, -1000, 1766, -1000, 245, -68,
	695, -1000, 695, 437, 1114, -19, -1000, -1000, 1745, 1114,
	-72, 695, 695, -63, -1000, -25, -1000, 1392, 1114, -1000,
	1604, -26, 695, -1000, 695, 2260, -1000, -1000, 1392,
}
var yyPgo = [...]int{

	0, 29, 391, 5, 14, 390, 389, 245, 225, 22,
	0, 21, 388, 17, 6, 9, 387, 7, 385, 50,
	303, 382, 376, 304, 371, 3, 369, 367, 366, 363,
	19, 358, 353, 351, 349, 348, 321, 342, 28, 2,
	260, 329, 39, 24, 8, 13, 456, 339, 11, 337,
	336, 299, 335, 333, 12, 330, 323, 319, 310, 257,
	1, 308,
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
	10, 10, 10, 12, 12, 12, 12, 12, 12, 12,
	12, 12, 12, 49, 49, 49, 49, 49, 13, 13,
	13, 13, 13, 13, 13, 13, 13, 13, 13, 13,
	13, 13, 13, 53, 29, 26, 27, 11, 11, 46,
	43, 43,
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
	3, 3, 3, 2, 2, 2, 2, 2, 2, 1,
	1, 3, 4, 4, 4, 4, 6, 4, 1, 1,
	1, 1, 1, 2, 2, 4, 5, 4, 5, 2,
	4, 1, 1, 7, 9, 3, 5, 1, 3, 1,
	2, 3,
}
var yyChk = [...]int{

	-1000, -55, -32, -31, -23, -41, -28, -33, -22, -20,
	23, 22, 18, -56, -36, -37, -5, 36, 27, -51,
	-21, 71, 69, 20, 67, -25, -46, 68, 4, 5,
	6, 7, 8, 9, 10, 11, 25, -41, -23, -40,
	-34, 12, -46, -4, 98, -46, -20, -51, 98, 94,
	-43, -57, 95, 97, -4, 94, 95, -46, -3, -59,
	-46, -59, -46, 95, -46, -40, -46, -4, 99, -30,
	78, -8, -6, -7, 88, -46, 94, 78, -30, -46,
	-45, 34, 90, 95, 94, 95, 78, 92, 95, -30,
	95, 98, -39, -1, 94, 21, 12, 14, 100, 15,
	19, 66, -10, -11, -52, -30, 56, 58, 59, 60,
	-36, -12, -46, -25, 20, 85, 90, 91, 89, 37,
	38, -49, -13, 95, -53, -29, -26, -27, 24, 92,
	70, -9, 35, 82, 103, -24, -18, -42, 29, 32,
	33, 34, 26, 28, -46, 99, -8, -7, -30, -10,
	-11, -25, 96, -19, -50, -25, -43, 96, 25, 34,
	-30, -60, 102, -10, 78, -60, 96, -19, -30, -8,
	99, -1, 95, -46, 27, -46, -46, -10, 94, 94,
	94, 94, 48, 49, 51, 50, 82, 83, 84, 85,
	86, 87, 88, 81, 79, 80, 52, 53, 54, 55,
	44, 78, 39, 40, 41, 42, 43, 46, 45, 47,
	37, 38, 94, -4, -35, 61, 62, 63, -10, 95,
	95, -38, -1, 95, -54, 95, 72, 103, -46, 95,
	33, 29, -10, -10, -10, -10, -11, -46, -11, -10,
	-25, 95, -46, 95, -10, -14, 103, -15, -10, -54,
	94, 95, 94, 96, 97, -46, 94, 97, 25, 96,
	-19, -2, -3, -10, -44, -46, 96, 96, -19, 99,
	-42, 94, 94, 94, 94, 94, -10, -10, -10, -10,
	-10, -10, -10, -10, -10, -10, -10, -10, -10, -10,
	-10, -10, -10, -10, -10, -10, -10, -10, -10, -10,
	-10, -10, -10, -10, 98, 95, -4, -10, -14, 96,
	-10, 60, -10, 78, -14, -46, -10, 101, -43, -61,
	-10, 96, 96, -14, 103, -10, 97, 104, -16, -17,
	-10, 97, 96, -19, -19, -45, 97, 94, 96, -60,
	102, -60, 78, 102, 96, 96, 94, -48, -47, -30,
	-10, 57, 96, 94, -38, 96, 95, 96, -10, 96,
	104, 101, -10, 78, 96, -54, -11, -9, -13, 95,
	-46, 85, 96, -10, 96, -10, 104, 101, -15, -4,
	96, -45, 94, 96, -3, 96, -10, -44, -46, 94,
	99, -48, 64, -58, 65, 27, 96, -38, -38, 103,
	-10, -38, -10, -38, -54, -10, 104, 104, -10, -10,
	-54, 33, 29, 104, 97, 104, -10, -4, 102, -14,
	101, 98, 57, -10, 94, 96, 104, 96, -10, 97,
	-44, 101, -39, -48, -38, -14, 94, 83, 97, -17,
	-10, -60, -39, 99, 96, -10, 96, -38, 83,
}
var yyDef = [...]int{

	0, -2, 1, 2, 3, 5, 6, 62, 8, 9,
	0, 0, 0, 14, 15, 16, 17, 18, 0, 22,
	0, 0, 0, 125, 125, 0, 0, 0, 36, 37,
	38, 39, 40, 41, 42, 43, 209, 4, 7, 63,
	64, 0, 0, 11, 76, 0, 13, 0, 0, 20,
	0, 0, 76, 0, 46, 47, 0, 0, 0, 0,
	0, 0, 19, 76, 0, 65, 0, 10, 74, 76,
	0, 0, 68, 70, 0, 76, 21, 0, 0, 210,
	0, 0, 0, 76, 115, 123, 0, 0, 123, 0,
	76, 0, 76, 77, 80, 0, 0, 0, 0, 0,
	0, 0, 0, 192, 0, 0, 0, 0, 76, 0,
	103, 144, 207, 0, 0, 0, 0, 0, 0, 0,
	0, 179, 180, 0, 188, 189, 190, 191, 0, 0,
	0, 201, 202, 0, 136, 27, 28, 30, 33, 35,
	31, 24, 25, 26, 0, 66, 69, 71, 0, 0,
	192, 0, 55, 0, 59, 0, 211, 0, 49, 0,
	0, 0, 124, 117, 0, 126, 53, 0, 0, 0,
	75, 78, 0, 0, 0, 0, 0, 0, 87, 88,
	89, 90, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	193, 194, 92, 93, 0, 106, 107, 108, 0, 0,
	136, 0, 79, 0, 199, 136, 0, 0, -2, 0,
	31, 33, 173, 174, 175, 176, 177, 207, 178, 0,
	0, 136, 0, 0, 0, 0, 132, 137, 138, 29,
	12, 0, 23, 58, 0, 61, 48, 0, 50, 0,
	0, 123, 119, 118, 123, 0, 56, 54, 0, 67,
	0, 82, 83, 84, 85, 86, 155, 156, 157, 158,
	159, 160, 161, 162, 163, 164, 165, 166, 167, 168,
	169, 170, 171, 172, 0, 146, 147, 148, 149, 150,
	151, 152, 153, 154, 76, 0, 94, 0, 0, 76,
	138, 0, 0, 0, 0, 208, 0, 0, 129, 0,
	0, 181, 0, 0, 0, 0, 0, 205, 0, 133,
	138, 0, 0, 0, 60, 51, 0, 44, 0, 0,
	124, 0, 0, 126, 57, 0, 91, 0, -2, 0,
	0, 76, -2, 0, 99, 76, 0, 76, 145, 197,
	140, 0, 0, 0, 187, 182, 183, 184, 185, 0,
	207, 0, 195, 0, 200, 0, 0, 0, 139, 72,
	0, 52, 45, 116, 120, 121, 0, 127, 0, 81,
	104, 110, 136, 0, 113, 114, 0, 95, 96, 136,
	0, 100, 0, 102, 198, 0, 142, 143, 131, 0,
	199, 32, 34, 196, 0, 206, 134, 73, 126, 0,
	76, 76, 76, 0, 136, 0, 141, 186, 0, 0,
	123, 76, -2, 0, 97, 0, 101, 203, 0, 135,
	0, 0, -2, 105, 76, 0, 122, 98, 204,
}
var yyTok1 = [...]int{

	1, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	102, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 90, 3, 89, 3, 88, 81, 3,
	95, 96, 86, 84, 97, 85, 3, 87, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 101, 94,
	82, 78, 83, 92, 100, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 103, 3, 104, 80, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 98, 79, 99, 91,
}
var yyTok2 = [...]int{

	2, 3, 4, 5, 6, 7, 8, 9, 10, 11,
	12, 13, 14, 15, 16, 17, 18, 19, 20, 21,
	22, 23, 24, 25, 26, 27, 28, 29, 30, 31,
	32, 33, 34, 35, 36, 37, 38, 39, 40, 41,
	42, 43, 44, 45, 46, 47, 48, 49, 50, 51,
	52, 53, 54, 55, 56, 57, 58, 59, 60, 61,
	62, 63, 64, 65, 66, 67, 68, 69, 70, 71,
	72, 73, 74, 75, 76, 77, 93,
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
//line grammar.y:298
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.script = yyDollar[1].script
		}
	case 2:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:306
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.script = yyDollar[1].script
		}
	case 3:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:311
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
//line grammar.y:323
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
//line grammar.y:333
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
//line grammar.y:345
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
//line grammar.y:359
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
//line grammar.y:378
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 9:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:383
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].function
			if yyDollar[1].function == nil {
				yyVAL.node = nil
			}
		}
	case 10:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:391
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
//line grammar.y:400
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Init{
				yy:    yyDollar[1],
				Block: yyDollar[2].block,
			}
		}
	case 12:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:408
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
//line grammar.y:417
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].function.Inlined = true
			yyVAL.node = yyDollar[2].function
		}
	case 14:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:423
		{
			yyVAL.node = nil
		}
	case 15:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:427
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].statement
		}
	case 16:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:432
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = yyDollar[1].globallist
		}
	case 17:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:437
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &AStatement{yy: yyDollar[1], Node: yyDollar[1].enum}
		}
	case 18:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:442
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.node = &Comment{
				yy:  yyDollar[1],
				Val: yyDollar[1].sval,
			}
		}
	case 19:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:453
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
//line grammar.y:465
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
//line grammar.y:479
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
//line grammar.y:503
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
//line grammar.y:513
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
//line grammar.y:532
		{
			yyVAL.sval = yyDollar[1].sval
		}
	case 25:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:536
		{
			yyVAL.sval = yyDollar[1].file
		}
	case 26:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:540
		{
			yyVAL.sval = yylex.(*yyLex).date
		}
	case 27:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:547
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].intconstant
		}
	case 28:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:552
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].floatconstant
		}
	case 29:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:557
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
//line grammar.y:600
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &StringConstant{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 31:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:608
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: yyDollar[1].fval}
		}
	case 32:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:613
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.floatconstant = &FloatConstant{yy: yyDollar[1], Val: -yyDollar[2].fval}
		}
	case 33:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:621
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: yyDollar[1].ival}
		}
	case 34:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:626
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: -yyDollar[2].ival}
		}
	case 35:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:631
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.intconstant = &IntConstant{yy: yyDollar[1], Val: int32(yyDollar[1].line)}
		}
	case 36:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:639
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = INTEGER
		}
	case 37:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:644
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = FLOAT
		}
	case 38:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:649
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = STRING
		}
	case 39:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:654
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LLKEY
		}
	case 40:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:659
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = VECTOR
		}
	case 41:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:664
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = QUATERNION
		}
	case 42:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:669
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = LIST
		}
	case 43:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:674
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.keyword = MAP
		}
	case 44:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:682
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, nil)
			lex.popScope()
		}
	case 45:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:688
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			lex.newEvent(yyDollar[2].sval, yyDollar[5].function.Parameters)
			lex.popScope()
		}
	case 46:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:698
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].function.Body = yyDollar[2].block
			yyVAL.function = yyDollar[1].function.yy.newFunction(yyDollar[1].function)
			lex.popScope()
		}
	case 47:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:705
		{
			lex := setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].newFunction(yyDollar[1].function)
			lex.popScope()
			yyVAL.function = nil
		}
	case 48:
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
	case 49:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:736
		{
			yyVAL.strings = []string{" " + yyDollar[1].sval, yyDollar[2].sval}
		}
	case 50:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:740
		{
			yyVAL.strings = []string{"!" + yyDollar[2].sval, yyDollar[3].sval}
		}
	case 51:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:744
		{
			yyVAL.strings = append([]string{" " + yyDollar[1].sval, yyDollar[2].sval}, yyDollar[4].strings...)
		}
	case 52:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:748
		{
			yyVAL.strings = append([]string{"!" + yyDollar[2].sval, yyDollar[3].sval}, yyDollar[5].strings...)
		}
	case 53:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:756
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
		}
	case 54:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:761
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
		}
	case 55:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:766
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
		}
	case 56:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:771
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(0, yyDollar[1].sval)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 57:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:777
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[2].makeFunction(0, yyDollar[2].sval)
			yyVAL.function.Parameters = yyDollar[5].function.Parameters
		}
	case 58:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:783
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = yyDollar[1].makeFunction(yyDollar[1].variable.Type, yyDollar[1].variable.Name)
			yyVAL.function.Parameters = yyDollar[4].function.Parameters
		}
	case 59:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:792
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: []*Variable{yyDollar[1].variable},
			}
		}
	case 60:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:800
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.function = &Function{
				yy:         yyDollar[1],
				Parameters: append([]*Variable{yyDollar[1].variable}, yyDollar[3].function.Parameters...),
			}
		}
	case 61:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:811
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.variable = yyDollar[1].newParam(yyDollar[1].keyword, yyDollar[2].sval)
		}
	case 62:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:819
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 63:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:827
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 64:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:838
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: []*State{yyDollar[1].state},
			}
		}
	case 65:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:846
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.states = &States{
				yy:     yyDollar[1],
				States: append([]*State{yyDollar[1].state}, yyDollar[2].states.States...),
			}
		}
	case 66:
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
	case 67:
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
	case 68:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:883
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = &Events{
				yy:     yyDollar[1],
				Events: []*Event{yyDollar[1].event},
			}
		}
	case 69:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:891
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.events = yyDollar[2].events
			yyDollar[2].events.Events = append([]*Event{yyDollar[1].event}, yyDollar[2].events.Events...)
		}
	case 70:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:900
		{
			yyVAL.event = yyDollar[1].event
		}
	case 71:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:904
		{
			yyDollar[2].event.ElideEmpty = true
			yyVAL.event = yyDollar[2].event
		}
	case 72:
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
	case 73:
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
	case 74:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:935
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.block = yyDollar[1].newBlock(nil)
		}
	case 75:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:940
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			if yyDollar[3].statementlist == nil {
				panic(fmt.Sprintf("%s:%d: I am nil", yyVAL.file, yyVAL.line))
			}
			yyVAL.block = yyDollar[1].newBlock(yyDollar[3].statementlist.Statements)
		}
	case 76:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:951
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.scope = yylex.(*yyLex).newScope()
			yyVAL.lex = yylex.(*yyLex)
		}
	case 77:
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
				yyDollar[1].Errorf("expecting a statement")
			}
		}
	case 78:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:976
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
//line grammar.y:992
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
//line grammar.y:1004
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &EmptyStatement{yy: yyDollar[1]}
		}
	case 81:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1009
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
//line grammar.y:1021
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 83:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1029
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &SwitchState{
				yy:   yyDollar[1],
				Name: "default",
			}
		}
	case 84:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1037
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Jump{
				yy:   yyDollar[1],
				Name: yyDollar[2].sval,
			}
		}
	case 85:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1045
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
//line grammar.y:1055
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy:   yyDollar[1],
				Expr: yyDollar[2].expression,
			}
		}
	case 87:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1063
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Return{
				yy: yyDollar[1],
			}
		}
	case 88:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1070
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &IReturn{
				yy: yyDollar[1],
			}
		}
	case 89:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1077
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &Break{
				yy: yyDollar[1],
			}
		}
	case 90:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1084
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = &AStatement{yy: yyDollar[1], Node: yyDollar[1].expression}
		}
	case 91:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1089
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
//line grammar.y:1103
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
//line grammar.y:1116
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.anything = &AStatement{yy: yyDollar[2], Node: yyDollar[2].block}
		}
	case 94:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1121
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
//line grammar.y:1130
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
//line grammar.y:1140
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
//line grammar.y:1149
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
//line grammar.y:1159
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
//line grammar.y:1174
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
//line grammar.y:1184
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
//line grammar.y:1197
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
//line grammar.y:1206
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
//line grammar.y:1218
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.anything = yyDollar[1].statement
		}
	case 104:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1223
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyDollar[4].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[4].switcher})
		}
	case 105:
		yyDollar = yyS[yypt-8 : yypt+1]
//line grammar.y:1229
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[7].switcher.Expr = yyDollar[4].expression
			yyDollar[7].switcher.Mode = yyDollar[2].ival
			yyVAL.anything = yyDollar[2].newBlock([]Statement{yyDollar[7].switcher})
		}
	case 106:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1239
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = SWITCH
		}
	case 107:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1244
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = RSWITCH
		}
	case 108:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1249
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.ival = ISWITCH
		}
	case 109:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1257
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.switcher = &Switch{
				yy:    yyDollar[1],
				Cases: []*Case{yyDollar[1].switchcase},
			}
		}
	case 110:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1265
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
//line grammar.y:1277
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
//line grammar.y:1286
		{
			setScope(&yyVAL, yylex, yyDollar).popScope()
			yyVAL.switchcase = &Case{
				yy:         yyDollar[1],
				Statements: yyDollar[4].statementlist,
			}
		}
	case 115:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1302
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.statement = yyDollar[2].statement
		}
	case 116:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1310
		{
			setScope(&yyVAL, yylex, yyDollar)
			yylex.(*yyLex).newlines = false
			yyVAL.globallist = yyDollar[5].globallist
		}
	case 117:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1319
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
//line grammar.y:1329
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
//line grammar.y:1346
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.globallist = &GlobalList{
				yy:      yyDollar[1],
				Globals: []Node{yyDollar[1].statement},
			}
		}
	case 120:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1354
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].globallist.Globals = append(yyDollar[1].globallist.Globals, yyDollar[3].statement)
			yyVAL.globallist = yyDollar[1].globallist
		}
	case 121:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:1363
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
//line grammar.y:1372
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
//line grammar.y:1393
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 124:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1400
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
		}
	case 125:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1407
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
//line grammar.y:1419
		{
			yyVAL.file = yyDollar[0].file
			yyVAL.line = yyDollar[0].line
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			yyVAL.strings = []string{}
		}
	case 127:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1427
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.strings = append([]string{yyDollar[1].sval}, yyDollar[3].strings...)
		}
	case 128:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1435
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
//line grammar.y:1448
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
//line grammar.y:1470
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
//line grammar.y:1481
		{
			yyDollar[3].lex = yyDollar[1].lex
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[3].variabledecl.Value = yyDollar[5].expression
			yyVAL.variabledecls = append(yyVAL.variabledecls, yyDollar[3].variabledecl)
		}
	case 132:
		yyDollar = yyS[yypt-0 : yypt+1]
//line grammar.y:1491
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = &Map{yy: yyVAL}
		}
	case 133:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1498
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprmap = yyDollar[1].exprmap
		}
	case 134:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1505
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
//line grammar.y:1515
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
//line grammar.y:1529
		{
			yyVAL.lex = setScope(&yyVAL, yylex, yyDollar)
			yyVAL.scope = yyVAL.lex.scope
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyVAL}
		}
	case 137:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1536
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[1].exprlist
		}
	case 138:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1544
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = &ExprList{yy: yyDollar[1], Exprs: []Expression{yyDollar[1].expression}}
		}
	case 139:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1549
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.exprlist = yyDollar[3].exprlist
			yyDollar[3].exprlist.Exprs = append([]Expression{yyDollar[1].expression}, yyDollar[3].exprlist.Exprs...)
		}
	case 140:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1558
		{
			yyVAL.slice = &Slice{
				yy:    yyDollar[1],
				Start: yyDollar[2].expression,
				Stop:  yyDollar[2].expression,
			}
		}
	case 141:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1566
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
//line grammar.y:1575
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
//line grammar.y:1584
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
//line grammar.y:1597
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
//line grammar.y:1606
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
//line grammar.y:1616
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
//line grammar.y:1626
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
//line grammar.y:1636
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
//line grammar.y:1646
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
//line grammar.y:1656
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
//line grammar.y:1666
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
//line grammar.y:1681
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
//line grammar.y:1696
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
//line grammar.y:1711
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], EQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 156:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1716
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], NEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 157:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1721
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], LEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 158:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1726
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], GEQ, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 159:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1731
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '<', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 160:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1736
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '>', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 161:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1741
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '+', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 162:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1746
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '-', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 163:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1751
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '*', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 164:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1756
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '/', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 165:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1761
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '%', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 166:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1766
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '&', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 167:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1771
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '|', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 168:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1776
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], '^', yyDollar[1].expression, yyDollar[3].expression)
		}
	case 169:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1781
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_AND, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 170:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1786
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], BOOLEAN_OR, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 171:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1791
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 172:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1796
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_RIGHT, yyDollar[1].expression, yyDollar[3].expression)
		}
	case 173:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1804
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
	case 174:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1820
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '!',
				Right: yyDollar[2].expression,
			}
		}
	case 175:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1829
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    '~',
				Right: yyDollar[2].expression,
			}
		}
	case 176:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1838
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = doBinop(yyDollar[2], SHIFT_LEFT, One, yyDollar[2].expression)
		}
	case 177:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1843
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(INC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 178:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1852
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Prefix{
				yy:    yyDollar[1],
				Op:    KeyWord(DEC_OP),
				Right: yyDollar[2].expression,
			}
		}
	case 179:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1861
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].typecast
		}
	case 180:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1866
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 181:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:1871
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
	case 182:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1883
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[4].slice.yy = yyDollar[1]
			yyDollar[4].slice.LHS = yyDollar[2].expression
			yyVAL.expression = yyDollar[4].slice
		}
	case 183:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1893
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 184:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1902
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 185:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1911
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[4].expression,
			}
		}
	case 186:
		yyDollar = yyS[yypt-6 : yypt+1]
//line grammar.y:1920
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[2].keyword,
				Value: yyDollar[5].expression,
			}
		}
	case 187:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1929
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.typecast = &Typecast{
				yy:    yyDollar[1],
				Type:  yyDollar[1].keyword,
				Value: yyDollar[3].expression,
			}
		}
	case 188:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1941
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].vector
		}
	case 189:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1946
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].quaternion
		}
	case 190:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1951
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].list
		}
	case 191:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1956
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].dict
		}
	case 192:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:1961
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 193:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1966
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(INC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 194:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:1975
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Postfix{
				yy:   yyDollar[1],
				Op:   KeyWord(DEC_OP),
				Left: yyDollar[1].expression,
			}
		}
	case 195:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:1984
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
	case 196:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:1996
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "__mapExists",
				Parameters: []Expression{yyDollar[2].newLValue(yyDollar[2].sval), yyDollar[4].expression},
			}
		}
	case 197:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2005
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       yyDollar[1].sval,
				Parameters: yyDollar[3].exprlist.Exprs,
			}
		}
	case 198:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2014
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
	case 199:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2025
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[2].slice.yy = yyDollar[1]
			yyDollar[2].slice.Type = yyDollar[1].checkSlice(yyDollar[1].sval)
			yyDollar[2].slice.LHS = yyDollar[1].newLValue(yyDollar[1].sval)
			yyVAL.expression = yyDollar[2].slice
		}
	case 200:
		yyDollar = yyS[yypt-4 : yypt+1]
//line grammar.y:2033
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyDollar[1].Errorf("print is an internal LL function")
			yyVAL.expression = &Call{
				yy:         yyDollar[1],
				Name:       "print",
				Parameters: []Expression{yyDollar[3].expression},
			}
		}
	case 201:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2043
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = yyDollar[1].expression
		}
	case 202:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2048
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.expression = &FormattedString{yy: yyDollar[1], Val: yyDollar[1].sval}
		}
	case 203:
		yyDollar = yyS[yypt-7 : yypt+1]
//line grammar.y:2056
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL.vector = &Vector{
				yy: yyDollar[2],
				X:  toFloat(yyDollar[2].expression),
				Y:  toFloat(yyDollar[4].expression),
				Z:  toFloat(yyDollar[6].expression),
			}
		}
	case 204:
		yyDollar = yyS[yypt-9 : yypt+1]
//line grammar.y:2069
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
	case 205:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2083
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
	case 206:
		yyDollar = yyS[yypt-5 : yypt+1]
//line grammar.y:2100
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
	case 207:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2119
		{
			setScope(&yyVAL, yylex, yyDollar)
			if c := yyDollar[1].lookupConst(yyDollar[1].sval); c != nil {
				yyVAL.expression = c
			} else {
				yyVAL.expression = yyDollar[1].newLValue(yyDollar[1].sval)
			}
		}
	case 208:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2128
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
	case 209:
		yyDollar = yyS[yypt-1 : yypt+1]
//line grammar.y:2171
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[1]
			yyVAL.sval = yyDollar[1].sval
		}
	case 210:
		yyDollar = yyS[yypt-2 : yypt+1]
//line grammar.y:2180
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = []string{yyDollar[2].sval}
		}
	case 211:
		yyDollar = yyS[yypt-3 : yypt+1]
//line grammar.y:2186
		{
			setScope(&yyVAL, yylex, yyDollar)
			yyVAL = yyDollar[2]
			yyVAL.strings = append([]string{yyDollar[2].sval}, yyDollar[3].strings...)
		}
	}
	goto yystack /* stack new state and value */
}
