package script

import (
	"fmt"

	"github.com/quark-idlemind/elsl/script/functions"
)

type Source struct {
	Uid          UniqueID // Unique ID identifying this item
	Type         KeyWord  // What type of thing this is
	Name         string   // Name of the variable, const, function
	Scope        *Scope
	IsParameter  bool // true if this is a parameter
	Node         Expression
	Read         int
	Write        int
	Refs         []Ref
	NoSideEffect bool // $noSideEffect: calls to this function have no side effects
	Referenced   bool // $reference: keep this function even if unreached
}

type Ref struct {
	File   string
	Line   int
	Column int
	LValue bool
}

func (s *Source) IsElided() bool {
	if s == nil {
		return false
	}
	if el, ok := s.Node.(Elider); ok {
		return el.IsElided()
	}
	return false
}

func (s *Source) Elide(v bool) {
	if s == nil {
		return
	}
	if el, ok := s.Node.(Elider); ok {
		el.Elide(v)
	}
}

func (s *Source) Lookup(name string) *Source {
	return s.Scope.Lookup(name)
}
func (s *Source) Add(yy *yySymType, kind KeyWord, name string, node Expression, isParam bool) *Source {

	return s.Scope.add(yy, kind, name, node, isParam)
}

type Scope struct {
	id          string // string unique to this scope
	parent      *Scope
	lex         *yyLex
	Identifiers map[string]*Source
}

var (
	llFunctions  []*functions.Function
	llConstants  []byte
	eventSources = map[string]*Source{}

	// These are my builtin constants.
	builtinConstants = map[string]interface{}{
		"NULL":       "\000",
		"SEPARATOR":  "\001",
		"SEPARATOR1": "\001",
		"SEPARATOR2": "\002",
		"SEPARATOR3": "\003",
		"SEPARATOR4": "\004",
	}
)

func (x *yyLex) initScope() {
	if llFunctions == nil && x.readXML {
		llFunctions, llConstants = functions.Get()
	}
	eventSources = map[string]*Source{}
	x.newScope()
	yy := yySymType{
		file:  "~",
		line:  -1,
		scope: x.scope,
		lex:   x,
	}

	// Functions with return types (void means none) are LSL functions.
	// Functions with no return type are event declerations.
	for _, fun := range llFunctions {
		var f *Function
		if fun.Return != "" {
			f = yy.newFunction(yy.makeFunction(str2type[fun.Return], fun.Name))
		}

		var params []*Variable
		for _, p := range fun.Params {
			v := &Variable{
				yy:   yy,
				Type: str2type[p.Type],
				Name: p.Name,
			}
			v.Source = &Source{
				Type: v.Type,
				Name: v.Name,
				Node: v,
			}
			params = append(params, v)
		}
		if fun.Return == "" {
			x.newEvent(fun.Name, params)
			continue
		}
		f.Source = &Source{
			Type: f.Return,
			Name: f.Name,
			Node: f,
		}
		f.Parameters = params
	}
	{
		f := yy.newFunction(yy.makeFunction(0, "$error"))
		f.Parameters = []*Variable{
			&Variable{
				yy:   yy,
				Type: STRING,
				Name: "error-message",
			},
		}
	}
	{
		f := yy.newFunction(yy.makeFunction(0, "$len"))
		f.Parameters = []*Variable{
			&Variable{
				yy:   yy,
				Type: VOID,
				Name: "value",
			},
		}
	}
	{
		// Make this table driven
		f := yy.newFunction(yy.makeFunction(INTEGER, "_ListIndex"))
		v0 := &Variable{
			yy:   yy,
			Type: LIST,
			Name: "array",
		}
		v0.Source = &Source{
			Type: v0.Type,
			Name: v0.Name,
			Node: v0,
		}
		v1 := &Variable{
			yy:   yy,
			Name: "pattern",
		}
		v1.Source = &Source{
			Type: v1.Type,
			Name: v1.Name,
			Node: v1,
		}
		f.Source = &Source{
			Type: f.Return,
			Name: f.Name,
			Node: f,
		}
		f.Parameters = []*Variable{v0, v1}
	}
	// Constants are returned in text form and need to be parsed.  This
	// elminates the need to parse vectors and quaterinions.
	x.pushImport("$builtin$", functions.Builtins)
	x.pushImport("$internal constants$", llConstants)
	x.pushImport("$map functions$", []byte(`
		string __mapString(list a);
		list __mapAdd(list a, list b);
		list __mapDelete(list a, string b);
		string __mapFind_string(list a, string b);
		integer __mapFind_integer(list a, string b);
		float __mapFind_float(list a, string b);
		key __mapFind_key(list a, string b);
		rotation __mapFind_rotation(list a, string b);
		vector __mapFind_vector(list a, string b);
		integer __mapExists(list a, string b);
	`))

	// These are functions that are probably not in the XML file.
	x.pushImport("$missing functions$", []byte(`
		string llChar( integer val );
		integer llGetDayLength( );
		integer llGetDayOffset( );
		list llGetEnvironment( vector pos, list params );
		string llGetInventoryAcquireTime( string item );
		vector llGetMoonDirection( );
		rotation llGetMoonRotation( );
		list llGetObjectAnimationNames( );
		integer llGetRegionDayLength( );
		integer llGetRegionDayOffset( );
		vector llGetRegionMoonDirection( );
		rotation llGetRegionMoonRotation( );
		vector llGetRegionSunDirection( );
		rotation llGetRegionSunRotation( );
		rotation llGetSunRotation( );
		integer llHash( string val );
		vector llLinear2sRGB( vector color );
		key llName2Key( string name );
		integer llOpenFloater( string floater_name, string url, list params );
		integer llOrd( string val, integer index );
		integer llReplaceAgentEnvironment( key agent_id, float transition, string environment );
		key llRequestUserKey( string username );
		$void llSetAgentEnvironment( key agent_id, float transition, list params );
		integer llSitOnLink( key agent_id, integer link );
		vector llsRGB2Linear( vector srgb );
		$void llStartObjectAnimation( string anim );
		$void llStopObjectAnimation( string anim );
		$void llTargetedEmail( integer target, string subject, string message );
	`))

	for name, val := range builtinConstants {
		switch value := val.(type) {
		case string:
			yy.newConst(name, &StringConstant{yy: yy, Val: value}).internal = true
		case int:
			yy.newConst(name, &IntConstant{yy: yy, Val: int32(value)}).internal = true
		case float64:
			yy.newConst(name, &FloatConstant{yy: yy, Val: value}).internal = true
		}
	}
}

var str2type = map[string]KeyWord{
	"integer":    INTEGER,
	"float":      FLOAT,
	"string":     STRING,
	"key":        LLKEY,
	"vector":     VECTOR,
	"quaternion": QUATERNION,
	"rotation":   QUATERNION,
	"list":       LIST,
	"map":        MAP,
	"void":       0,
}

func (s *Scope) Add(yy *yySymType, kind KeyWord, name string, node Expression) *Source {
	return s.add(yy, kind, name, node, false)
}

func (s *Scope) add(yy *yySymType, kind KeyWord, name string, node Expression, isParam bool) *Source {
	uid := UniqueID{
		Scope: s.id,
		Name:  name,
		Param: isParam,
	}
	// Normally each identifier should only be declared once except in the
	// case of functions:
	//	foo();
	//	foo() {... }
	// The first one has no body so this is just a forward decleration.  If
	// the Node is a Fuction without any body then it was the forward
	// decleration and can be ignored.  If not there is some internal error.
	/*
		if src := s.lex.uid2source[uid]; src != nil {
			f, ok := src.Node.(*Function)
			if !ok || f.Body != nil {
				node.YYp().Errorf("%s:%d:%d: %v added twice\n%#v\n%#v", yy.file, yy.line, yy.column, uid, src.Node, node)
			}
		}
	*/

	src := &Source{
		Type:  kind,
		Name:  name,
		Node:  node,
		Scope: s,
		Uid:   uid,
	}
	s.lex.uid2source[uid] = src

	yy.lex.addRef(src.Uid, Location{
		File:   yy.file,
		Line:   yy.line,
		Column: yy.column,
	})
	s.Identifiers[name] = src

	switch t := node.(type) {
	case *Variable:
		t.yy = *yy
		t.Source = src
	case *VariableDecl:
		t.yy = *yy
		t.Source = src
	case *Function:
		t.yy = *yy
		t.Source = src
	case *EventDecl:
		// It is not allowed to use event names for variables so
		// we always look here first
		eventSources[name] = src
		t.Source = src
	case *Label:
		t.Source = src
	case *Const, *State:
	default:
		fmt.Printf("// ignore %s %T %v\n", name, node, node)
	}
	return src
}

// Lookup only looks at the current scope level.  It does not examine
// higher level scopes.
func (s *Scope) Lookup(name string) *Source {
	if s := eventSources[name]; s != nil {
		return s
	}
	return s.Identifiers[name]
}

func (yy *yySymType) Lookup(name string) *Source {
	for s := yy.scope; s != nil; s = s.parent {

		if src := s.Lookup(name); src != nil {
			yy.lex.addRef(src.Uid, Location{
				File:   yy.file,
				Line:   yy.line,
				Column: yy.column,
			})
			return src
		}
	}
	return nil
}

func (yy *yySymType) lookupConst(name string) Expression {
	src := yy.Lookup(name)
	if src != nil && src.Type == CONST {
		return src.Node.(*Const).Value
	}
	return nil
}

func (yy *yySymType) addIdentifier(kind KeyWord, name string, node Expression) *Source {
	return yy._addIdentifier(kind, name, node, false)
}

func (yy *yySymType) _addIdentifier(kind KeyWord, name string, node Expression, isParam bool) *Source {
	if src := yy.scope.Lookup(name); src != nil {
		if src.Type == kind && kind == CONST {
			left := src.Node.(*Const).Value
			right := node.(*Const).Value
			v := constEval(&Binop{
				Op:    EQ,
				Left:  left,
				Right: right,
			})
			switch c := v.(type) {
			case *IntConstant:
				if c.Val == 0 {
					yy.Errorf("const %s changed value from %v to %v", name, left, right)
				}
			default:
				yy.Errorf("const %s changed value from %v to %v %T", name, left, right, v)
			}
		} else if _, ok := src.Node.(*EventDecl); ok {
			yy.Errorf("%s: reserved word", name)
		} else if src.Type == kind {
			yy.Errorf("redecleration of %v %s", kind, name)
		} else {
			yy.Errorf("redecleration of %v %s as %v %s", src.Type, src.Name, kind, name)
		}
		debugf("Found %v already\n", name)
		return src
	}
	return yy.scope.add(yy, kind, name, node, isParam)
}

func isInternalName(s string) bool {
	return s != "" && s[0] == '$' && s[len(s)-1] == '$'
}

func (yy *yySymType) newConst(name string, value Expression) *Const {
	c := &Const{
		yy:       *yy,
		Name:     name,
		Value:    value,
		internal: isInternalName(yy.file),
	}
	if !isConstant(value) {
		yy.Errorf("consts must be constants")
	}
	yy.addIdentifier(CONST, name, c)
	return c
}

func (yy *yySymType) addGlobalVariable(kind KeyWord, name string, v *VariableDecl) {
	if src := yy.scope.Lookup(name); src != nil {
		yy.Errorf("redecleration of %v %s as %v %s", src.Type, src.Name, kind, name)
		return
	}
	// Always add global variables at the global level.
	s := yy.scope
	for s.parent != nil {
		s = s.parent
	}
	s.Add(yy, kind, name, v)
}

func (s *State) add() {
	scope := s.yy.scope
	for scope.parent != nil {
		scope = scope.parent
	}
	if src := scope.Lookup(s.Name); src != nil {
		switch src.Node.(type) {
		case *EventDecl:
			s.yy.Errorf("%s: reserved word", s.Name)
		case *State:
			s.yy.Errorf("redecleration of state %s", s.Name)
		default:
			s.yy.Errorf("redecleration of %s", s.Name)
		}
		return
	}
	scope.Add(&s.yy, 0, s.Name, s)
}

func (yy *yySymType) newFunction(f *Function) *Function {
	src := yy.Lookup(f.Name)
	if src != nil {
		switch f2 := src.Node.(type) {
		case *Function:
			if !f.Same(f2) {
				yy.Errorf("redecleration of %v %s as %v %s", src.Type, src.Name, f.Return, f.Name)
			}
			if f.Body == nil {
				return f
			}
		default:
			yy.Errorf("redecleration of %v %s as %v %s()", src.Type, src.Name, f.Return, f.Name)
		}
	}

	// Always add functions at the global level.
	s := yy.scope
	for s.parent != nil {
		s = s.parent
	}
	s.Add(yy, f.Return, f.Name, f)
	return f
}

func (yy *yySymType) makeFunction(kind KeyWord, name string) (f *Function) {
	return &Function{
		yy:     *yy,
		Return: kind,
		Name:   name,
	}
}

func (x *yyLex) newEvent(name string, params []*Variable) {
	yy := &yySymType{
		lex:   x,
		file:  "$internal events$",
		line:  1,
		scope: x.scope,
	}
	if src := x.scope.Lookup(name); src != nil {
		existing := src.Node.(*EventDecl)
		mismatch := len(existing.Parameters) != len(params)
		if !mismatch {
			for i, p := range params {
				if p.Type != existing.Parameters[i].Type {
					mismatch = true
					break
				}
			}
		}
		if mismatch {
			yy.Errorf("redecleration of event %s with different signature", name)
		}
		return
	}
	e := &EventDecl{
		yy:         *yy,
		Name:       name,
		Parameters: params,
	}
	x.scope.Add(yy, 0, name, e)
}

func (yy *yySymType) newVar(kind KeyWord, name string) *Variable {
	v := &Variable{
		yy:   *yy,
		Type: kind,
		Name: name,
	}
	yy.addIdentifier(kind, name, v)
	return v
}

func (yy *yySymType) newParam(kind KeyWord, name string) *Variable {
	v := &Variable{
		yy:   *yy,
		Type: kind,
		Name: name,
	}
	yy._addIdentifier(kind, name, v, true)
	return v
}

func (yy *yySymType) newInt(name string) *Variable    { return yy.newVar(KeyWord(INTEGER), name) }
func (yy *yySymType) newFloat(name string) *Variable  { return yy.newVar(KeyWord(FLOAT), name) }
func (yy *yySymType) newKey(name string) *Variable    { return yy.newVar(KeyWord(LLKEY), name) }
func (yy *yySymType) newString(name string) *Variable { return yy.newVar(KeyWord(STRING), name) }
func (yy *yySymType) newList(name string) *Variable   { return yy.newVar(KeyWord(LIST), name) }
func (yy *yySymType) newQuaternion(name string) *Variable {
	return yy.newVar(KeyWord(QUATERNION), name)
}
func (yy *yySymType) newVector(name string) *Variable { return yy.newVar(KeyWord(VECTOR), name) }

func (yy *yySymType) newBlock(s []Statement) *Block {
	if yy.scope == nil {
		panic("new block no scope")
	}
	return &Block{
		yy:         *yy,
		Statements: s,
	}
}

func (yy *yySymType) newLValue(name string) (l *LValue) {
	if yy.lex == nil {
		fmt.Printf("// newLValue called for %s with no lexor\n", name)
	}
	debugf("\nnewLValue(%s)\n\n", name)
	defer func() {
		debugf("newLValue(%s) -> %s %v\n", name, l.Name, l.Type)
	}()
	src := yy.Lookup(name)
	if src == nil {
		// yy.Errorf("%s: undefined", name)
		debugf("Not defined\n")
		return &LValue{yy: *yy, Name: name}
	}
	var kind KeyWord
	switch t := src.Node.(type) {
	case *Variable:
		debugf("Variable: %v\n", t)
		kind = t.Type
	case *VariableDecl:
		debugf("VariableDecl: %v\n", t)
		kind = t.Type
	case *Const:
		switch c := t.Value.(type) {
		case *List:
		case *StringConstant:
		default:
			yy.Errorf("%s: not a variable %v", name, c.GetType())
			return &LValue{yy: *yy, Name: name}
		}
	default:
		debugf("Not a variable\n")
		yy.Errorf("%s: not a variable, is %T %v", name, t, t)
		return &LValue{yy: *yy, Name: name}
	}
	debugf("Declare %v as %v\n", name, kind)
	return &LValue{
		yy:     *yy,
		Type:   kind,
		Name:   name,
		Source: src,
	}
}

func (yy *yySymType) newGlobalList(node Node) *GlobalList {
	return &GlobalList{
		yy:      *yy,
		Globals: []Node{node},
	}
}
