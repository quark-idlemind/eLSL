package script

import (
	"fmt"
	"math/bits"
	"os"
	"sort"
	"strings"
)

func odebugf(format string, v ...interface{}) {
	fmt.Fprintf(os.Stderr, format, v...)
}

// Optmizations to be done:
//		(x+1) == (x+1) should also always be true
//
//	string strReplace(string str, string search, string replace) {
//	    return llDumpList2String(llParseStringKeepNulls(str, [search], []), replace);
//	}

var bail = struct{ failed bool }{true}

// bailOnFailure panics if there was a fatal error and expects Optimize to
// recover the panic.  Functions calling bailOnFailure must be called from
// Optimize.
func (s *Script) bailOnFailure() {
	if !s.yy.lex.fatal {
		s.CheckYY()
	}
	if s.yy.lex.fatal {
		panic(bail)
	}
}

var renameMap = map[string]string{}

func (s *Script) Obsfucate() {
	i := 0
	getName := func(name string) string {
		if strings.HasPrefix(name, "ll") {
			return name
		}
		v := renameMap[name]
		if v == "" {
			i++
			v = fmt.Sprintf("_%d", i)
			renameMap[name] = v
			renameMap[v] = v
		}
		return v
	}

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Function:
			t.Name = getName(t.Name)
			if t.Source != nil {
				t.Source.Name = t.Name
			}
		case *VariableDecl:
			t.Name = getName(t.Name)
			if t.Source != nil {
				t.Source.Name = t.Name
			}
		case *Call:
			t.Name = getName(t.Name)
			if t.Source != nil {
				t.Source.Name = t.Name
			}
		case *Variable:
			t.Name = getName(t.Name)
			if t.Source != nil {
				t.Source.Name = t.Name
			}
		case *LValue:
			t.Name = getName(t.Name)
			if t.Source != nil {
				t.Source.Name = t.Name
			}
		}
		return true
	})
}

func (s *Script) Optimize() {
	defer func() {
		switch r := recover(); r {
		case bail:
		case nil:
		default:
			panic(r)
		}
	}()

	if false {
		fmt.Printf("Input:\n%v\n", s)
		defer func() {
			fmt.Printf("Output:\n%v\n", s)
			fmt.Printf("Elides:\n")
			for _, em := range s.Elided {
				if em.Elided() {
					fmt.Printf("%s\n", em.Message)
				}
			}
		}()
	}

	// These all should only need to be done once.
	s.CollectInits()
	reparent(s)
	s.Printf()
	s.PlusPlus()
	s.ExpandConst()            // Expand all constants
	s.ExpandFormattedStrings() // Expand %"..."
	s.ExpandLen()
	s.BasicChecks()
	s.SetTypes() // Set up the types of all of our slices
	s.ResolveMaps()
	reparent(s)
	s.ExpandSwitchAndSlice() // Expand all switch and slicestatements
	s.CheckSources()         // Make sure relevant Source fields are filled
	s.CheckSwitchesAndSlices()
	s.FixBreaks() // Turn brakes into jumps
	s.Inline()    // inline any needed function
	s.FixNot()    // change if(!str) into if (str == "")
	s.FixBool()   // change if(!str) into if (str == "")

	// Now loop over optmization steps until we no longer are changing
	// anything.
	cnt := 0
	s.changed = true
	for s.changed {
		cnt++
		if cnt > 50 {
			panic("looping")
		}

		s.changed = false
		s.Optimize1()
		s.Optimize2()
		s.OptimizeConstSlice()
		s.OptimizeCalls()
		s.CheckUndefined()
		s.CheckErrors()
		s.CheckVars()
	}
	s.CheckInit()
	s.changed = true
	// We need a second round of optimizations after we have
	// handled all the init functions.
	for s.changed {
		cnt++
		if cnt > 50 {
			panic("looping")
		}

		s.changed = false
		s.Optimize1()
		s.Optimize2()
		s.OptimizeConstSlice()
		s.OptimizeCalls()
		s.CheckUndefined()
		s.CheckErrors()
		s.CheckVars()
		if s.lexer.pragmas["elide-assignments"] {
			s.ElideUnusedAssignments()
		}
	}
	s.Inline()
	s.FixNot()
	s.FixBool()
	s.Revive()
	s.CheckReturns()
	if !s.lexer.pragmas["no-map"] {
		s.AddBuiltins()
	}
	reparent(s)
}

func inList(s string, list []string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
func (s *Script) PrintCallTree() {
	if s == nil || s.States == nil {
		return
	}
	var caller string
	var chain []string
	calls := map[string][]string{}

	var wf func(n Node, _ []Node, m int) bool
	wf = func(n Node, _ []Node, m int) bool {
		switch t := n.(type) {
		case *Call:
			isLL := strings.HasPrefix(t.Name, "ll")

			if inList(t.Name, chain) {
				return false
			}
			chain = append(chain, t.Name)
			defer func() {
				chain = chain[:len(chain)-1]
			}()
			if inList(t.Name, calls[caller]) {
				return false
			}
			if calls[t.Name] == nil && !isLL {
				calls[t.Name] = []string{}
			}
			if !isLL {
				calls[caller] = append(calls[caller], t.Name)
			}
			for _, e := range t.Parameters {
				e.Walk(SelfFirst, nil, wf)
			}
			if t.Expr != nil {
				t.Expr.Walk(SelfFirst, nil, wf)
			}
			ourCaller := caller
			caller = t.Name
			if t.Source != nil && t.Source.Node != nil && !isLL {
				t.Source.Node.Walk(SelfFirst, nil, wf)
			}

			caller = ourCaller
			return false
		default:
			return true
		}
	}

	for _, state := range s.States.States {
		for _, e := range state.Events.Events {
			caller = state.Name + "-" + e.Name
			e.Walk(SelfFirst, nil, wf)
		}
	}
	var names []string
	for caller := range calls {
		names = append(names, caller)
	}
	// Sort the default state first
	// Then sort by event
	// Finally sort function name
	sort.Slice(names, func(i, j int) bool {
		n1, n2 := strings.ToLower(names[i]), strings.ToLower(names[j])
		n1d := strings.HasPrefix(n1, "default-")
		n2d := strings.HasPrefix(n2, "default-")
		if n1d {
			if !n2d {
				return true
			}
			return n1 < n2
		}
		if n2d {
			return false
		}
		n1e := strings.Index(n1, "-") >= 0
		n2e := strings.Index(n2, "-") >= 0
		if n1e == n2e {
			return n1 < n2
		}
		if n1e {
			return true
		}
		return false
	})

	fmt.Printf(`
// Call Tree
//
`)
	for _, caller := range names {
		funcs := calls[caller]
		sort.Strings(funcs)
		fmt.Printf("//   %s\n", caller)
		for _, f := range funcs {
			fmt.Printf("//     %s\n", f)
		}
	}
	fmt.Printf(`//

`)
}

func (s *Script) defaultReentry() (found bool) {
	type Found struct{}
	defer func() {
		_, found = recover().(Found)
	}()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *SwitchState:
			if t.Name == "default" {
				panic(Found{})
			}
		}
		return true
	})
	return false
}

func (s *Script) AddBuiltins() {
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			in := builtinMap[t.Name]
			if in == "" {
				break
			}
			builtinMap[t.Name] = ""
			g := Parse(t.Name+".lsl", []byte(in), nil, nil).Script.Globals

			if sg := s.Globals; g != nil {
				sg.Globals = append(sg.Globals, g.Globals...)
			} else {
				s.Globals = g
			}
			delete(builtinMap, t.Name)
		}
		return true
	})
}

var builtinMap = map[string]string{
	"__mapString": `
		string __mapString(list a) {
		    list l = a;
		    integer N = llGetListLength(l);
		    integer i;
		    list result;
		    string value;
		    integer ivalue;
		    float fvalue;
		    vector vvalue;
		    rotation qvalue;
		    for (i = 0; i < N; i += 2) {
			string Key = llList2String(l, i);
			value = llList2String(l, i + 1);
			if ((qvalue = (rotation)value) != <0.0, 0.0, 0.0, 1.0>)
			    value = (string)qvalue;
			else if ((vvalue = (vector)value) != <0.0, 0.0, 0.0>)
			    value = (string)vvalue;
			else if ((fvalue = (float)value) != 0) {
			    ivalue = (integer)value;
			    if ((float)ivalue == fvalue)
				value = (string)ivalue;
			    else
				value = (string)fvalue;
			} else if (value != "0" && value != "0.000000")
			    value = "\"" + value + "\"";
			result += ["\"" + Key + "\": " + value];
		    }
		    
		    return "[" + llDumpList2String(result, ", ") + "]";
		}`,
	"__mapKeys": `
		list __mapKeys(list a) {
			return llListSort(llList2ListStrided(a, 0, 4294967295, 2), 1, 1);
		}`,
	"__mapAdd": `
		list __mapAdd(list a, list b) {
		    integer i;
		    integer N = llGetListLength(b);
		    list keys = llList2ListStrided(a, 0, 4294967295, 2);
		    for (i = 0; i < N; i += 2) {
		        string k = llList2String(b, i);
		        integer x = llListFindList(keys, [k]) * 2 + 1;
		        if (x >= 0)
		            a = llListReplaceList(a, llList2List(b, i + 1, i + 1), x, x);
		        else
		            a += llList2List(b, i, i + 1);
		    }
		    
		    return a;
		}`,
	"__mapDelete": `
		list __mapDelete(list a, string b) {
		    integer i = llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) * 2;
		    if (i >= 0)
		        return llDeleteSubList(a, i, i + 1);
		    return a;
		}`,

	"__mapFind_string": `
		string __mapFind_string(list a, string b) {
		    integer i = llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) * 2 + 1;
		    if (i >= 0)
		        return llList2String(a, i);
		    return "";
		}`,
	"__mapFind_integer": `
		integer __mapFind_integer(list a, string b) {
		    integer i = llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) * 2 + 1;
		    if (i >= 0)
		        return llList2Integer(a, i);
		    return 0;
		}`,
	"__mapFind_float": `
		float __mapFind_float(list a, string b) {
		    integer i = llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) * 2 + 1;
		    if (i >= 0)
		        return llList2Float(a, i);
		    return 0.0;
		}`,
	"__mapFind_key": `
		key __mapFind_key(list a, string b) {
		    integer i = llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) * 2 + 1;
		    if (i >= 0)
		        return llList2Key(a, i);
		    return (key)"";
		}`,
	"__mapFind_rotation": `
		rotation __mapFind_rotation(list a, string b) {
		    integer i = llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) * 2 + 1;
		    if (i >= 0)
		        return llList2Rot(a, i);
		    return <0.0, 0.0, 0.0, 0.0>;
		}`,
	"__mapFind_vector": `
		vector __mapFind_vector(list a, string b) {
		    integer i = llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) * 2 + 1;
		    if (i >= 0)
		        return llList2Vector(a, i);
		    return <0.0, 0.0, 0.0>;
		}`,
	"__mapExists": `
		integer __mapExists(list a, string b) {
		    return llListFindList(llList2ListStrided(a, 0, 4294967295, 2), [b]) >= 0;
		}`,
}

func (s *Script) CheckInit() {
	if s.Globals == nil {
		return
	}
	defer func() {
		s.Inits = nil
	}()
	var blocks []Statement
	globals := s.Globals.Globals
	for _, init := range s.Inits[""] {
		blocks = append(blocks, init.Block)
	}
	for _, g := range globals {
		if el, ok := g.(Elider); ok && el.IsElided() {
			continue
		}
		if f, ok := g.(*Function); ok {
			if f.Inits != nil {
				blocks = append(blocks, f.Inits.Statements...)
			}
		}
	}
	if len(blocks) > 0 && s.defaultReentry() {
		v := &VariableDecl{
			yy:   s.yy,
			Type: INTEGER,
			Name: "__init_called",
		}
		s.yy.addIdentifier(v.Type, v.Name, v)
		globals = append(globals, v)
		i := &If{
			yy: s.yy,
			Expr: &Binop{
				yy:   s.yy,
				Op:   EQ,
				Left: s.yy.newLValue("__init_called"),
				Right: &IntConstant{
					yy:  s.yy,
					Val: 0,
				},
			},
			Body: &Block{
				yy: s.yy,
				Statements: append([]Statement{
					&AStatement{
						yy: s.yy,
						Node: &Binop{
							yy:   s.yy,
							Op:   '=',
							Left: s.yy.newLValue("__init_called"),
							Right: &IntConstant{
								yy:  s.yy,
								Val: 1,
							},
						},
					}}, blocks...),
			},
		}
		reparent(i)
		blocks = []Statement{i}
	}
	s.Globals.Globals = globals
	if len(blocks) == 0 || s.States == nil {
		return
	}
	s.changed = true
	var def *State
	for _, s := range s.States.States {
		if s.Name == "default" {
			def = s
			break
		}
	}
	if def == nil || def.Events == nil {
		return
	}
	var se *Event
	for _, e := range def.Events.Events {
		if e.Name == "state_entry" {
			se = e
			break
		}
	}
	if se == nil {
		se = &Event{
			yy:   s.States.yy,
			Name: "state_entry",
			Body: &Block{
				yy: s.States.yy,
			},
		}
		def.Events.Events = append(def.Events.Events, se)
	}
	se.Body.Statements = append(blocks, se.Body.Statements...)
	reparent(se)
}

func (s *Script) CheckYY() {
	// Must not call s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		if n.YYp().lex == nil {
			s.yy.Errorf("Missing lex in %T", n)
		}
		if n.YYp().scope == nil {
			s.yy.Errorf("Missing scope in %T", n)
		}
		return true
	})
}

// CollectInits moves Init blocks out of Globals and into s.Inits
func (s *Script) CollectInits() {
	s.Inits = map[string][]*Init{}
	if s.Globals == nil {
		return
	}
	var globals []Node
	for _, node := range s.Globals.Globals {
		switch t := node.(type) {
		case *Init:
			s.Inits[t.Name] = append(s.Inits[t.Name], t)
			if t.Name == "" {
				break
			}
			src := t.yy.Lookup(t.Name)
			if src == nil {
				t.yy.Errorf("$init for unknown function %s", t.Name)
				break
			}
			f, ok := src.Node.(*Function)
			if !ok {
				t.yy.Errorf("$init for non-function function %s", t.Name)
				break
			}
			if f.Inits == nil {
				f.Inits = &StatementList{
					yy:     t.yy,
					parent: t.parent,
				}
			}
			f.Inits.Statements = append(f.Inits.Statements, t.Block)
		default:
			globals = append(globals, node)
		}
	}
	s.Globals.Globals = globals
}

func expandFormat(lexer yyLexer, yy yySymType, format string) (_e Expression) {
	lex := lexer.(*yyLex)
	x := strings.Index(format, "%{")
	if x < 0 {
		return &StringConstant{yy: yy, Val: format}
	}
	var parts []Expression
	for len(format) > 0 {
		x := strings.Index(format, "%{")
		switch {
		case x < 0:
			parts = append(parts, &StringConstant{yy: yy, Val: format})
			format = ""
			continue
		case x > 0:
			parts = append(parts, &StringConstant{yy: yy, Val: format[:x]})
			format = format[x+2:]
		default:
			format = format[2:]
		}
		x = strings.Index(format, "}")
		if x < 0 {
			yy.Errorf("printf %%{ missing }")
			return nil
		}
		n, errs := parseExpr(lex, yy, format[:x])
		format = format[x+1:]
		lex.errors = append(lex.errors, errs...)
		if n == nil {
			return nil
		}
		if _, ok := n.(*StringConstant); ok {
			parts = append(parts, n)
		} else if n.GetType() == STRING {
			parts = append(parts, n)
		} else {
			parts = append(parts, &Typecast{
				yy:    yy,
				Type:  STRING,
				Value: n,
			})
		}
	}
	for end := len(parts) - 2; end >= 0; end-- {
		parts[end] = doBinop(parts[end].YY(), '+', parts[end], parts[end+1])
	}
	return parts[0]
}

func (s *Script) PlusPlus() {
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *AStatement:
			switch n := t.Node.(type) {
			case *Postfix:
				switch n.Op {
				case INC_OP, DEC_OP:
					Replace(n, &Prefix{
						parent: n.parent,
						yy:     n.yy,
						Op:     n.Op,
						Right:  n.Left,
					})
				}
			}
		}
		return true
	})
}

func (s *Script) ElideUnusedAssignments() {
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	type variable struct {
		Type  KeyWord
		Name  string
		Uid   UniqueID
		block *Block
		n     Node // The node the variable is in
	}

	var variables []variable

	// Look for multiple assignments to a variable prior to reference
	// and collapse down to the final assignment.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			for _, p := range t.Parameters {
				variables = append(variables, variable{
					Uid:   p.Source.Uid,
					Type:  p.Type,
					Name:  p.Name,
					n:     t,
					block: t.Body,
				})
			}
		case *Event:
			for _, p := range t.Parameters {
				variables = append(variables, variable{
					Uid:   p.Source.Uid,
					Type:  p.Type,
					Name:  p.Name,
					n:     t,
					block: t.Body,
				})
			}
		case *VariableDecl:
			if notGlobal(n) {
				b := t.Parent().Parent().(*Block)
				if t.Value != nil && b.VariableStatus(t.Source.Uid) != VReferenced {
					t.Value = nil
					changed = true
				}
				variables = append(variables, variable{
					Uid:   t.Source.Uid,
					Type:  t.Type,
					Name:  t.Name,
					n:     t,
					block: b,
				})
			}
		}
		return true
	})
	for _, v := range variables {
		s.elideAssignments(v.Uid, v.block, v.n)
	}
}

func (s *Script) elideAssignments(uid UniqueID, b *Block, d Node) {
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	b.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Binop:
			if lv, ok := t.Left.(*LValue); ok && t.Op == '=' && lv.Source.Uid == uid {
				p := Node(t)
				for p.Parent() != Node(b) {
					p = p.Parent()
					if p == nil {
						b.yy.Errorf("internal error: statement not in the block")
						return true
					}
					// Walk up to the block that is the scope of the variable.
					// As we walk up check to see if we are referenced and if
					// so we need to keep this assignment.
					if p.VariableStatus(uid) == VReferenced {
						return true
					}
				}
				// Once at the block find the statment our parent is in
				// and then check the following statements to see if they
				// will reassign our value.
				for i, s := range b.Statements {
					if Node(s) == p {
						fakeBlock := &Block{
							Statements: b.Statements[i+1:],
						}
						switch fakeBlock.VariableStatus(uid) {
						case VAssigned:
							Replace(t, t.Right)
							changed = true
						case VReferenced:
							return true
						}
						return true
					}
				}
			}
		}
		return true
	})
}

func (s *Script) Printf() {
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Call:
			if t.Name != "printf" {
				return true
			}
			if len(t.Parameters) == 0 {
				t.yy.Errorf("printf requires at least 1 parameter")
				return false
			}
			f, ok := t.Parameters[0].(*StringConstant)
			if !ok {
				t.yy.Errorf("printf format must be a string constant ")
				return false
			}

			format := f.Val
			t.Name = "llOwnerSay"
			x := strings.Index(format, "%")
			if x < 0 {
				if len(t.Parameters) != 1 {
					t.yy.Errorf("printf has no expressions but %d parameters", len(t.Parameters)-1)
					return false
				}
				return true
			}
			var parts []Expression
			params := t.Parameters[1:]
			for len(format) > 0 {
				var b rune
				for x, b = range format {
					if b == '%' {
						break
					}
				}
				// if x is the index of the final rune, even if
				// it is '%'.  We just consume the entire format
				// string.
				if x == len(format)-1 {
					parts = append(parts, &StringConstant{yy: f.yy, Val: format})
					format = ""
					continue
				}
				if x > 0 {
					parts = append(parts, &StringConstant{yy: f.yy, Val: format[:x]})
				}
				b = rune(format[x+1])
				format = format[x+2:]
				if b == '%' {
					continue
				}
				var p Expression
				switch b {
				case '%':
					continue
				case '{':
					x = strings.Index(format, "}")
					if x < 0 {
						t.yy.Errorf("printf %%{ missing }")
						return false
					}
					n, errs := parseExpr(s.lexer, t.yy, format[:x])
					format = format[x+1:]
					s.lexer.errors = append(s.lexer.errors, errs...)
					if n == nil {
						return false
					}
					p = n
				case 'd', 'f', 's', 'v':
				default:
					t.yy.Errorf("printf unknown format %%%c", b)
					return false
				}

				if p == nil && len(params) == 0 {
					t.yy.Errorf("printf missing parameter for %%%c", b)
					return false
				}

				if p == nil {
					p = params[0]
					params = params[1:]
				}
				if _, ok := p.(*StringConstant); ok {
					parts = append(parts, p)
				} else if p.GetType() == STRING {
					parts = append(parts, p)
				} else {
					parts = append(parts, &Typecast{
						yy:    t.yy,
						Type:  STRING,
						Value: p,
					})
				}
			}
			for end := len(parts) - 2; end >= 0; end-- {
				parts[end] = doBinop(parts[end].YY(), '+', parts[end], parts[end+1])
			}
			t.Parameters = parts[:1]
			// Our parameters have not been walked so
			// we can just return true and it will be.
			return true
		}
		return true
	})
	reparent(s)
	if false {
		s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
			if e, ok := n.(Expression); ok {
				if ce := constEval(e); ce != nil {
					if ce != e {
						Replace(n, ce)
					}
				}
			}
			return true
		})
	}
}

func (s *Script) ExpandLen() {
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Call:
			if t.Name != "$len" {
				return true
			}
			if len(t.Parameters) != 1 {
				t.yy.Errorf("$len requires 1 parameter")
				return false
			}
			p := t.Parameters[0]
			switch p.GetType() {
			case CONST:
				switch c := p.(type) {
				case *StringConstant:
					s.changed = true
					Replace(t, &IntConstant{
						parent: c.parent,
						yy:     c.yy,
						Val:    int32(len(c.Val)),
					})
					return true
				case *LValue:
					if t.Source == nil {
						t.Source = t.yy.Lookup(c.Name)
						if t.Source == nil {
							t.yy.Errorf("Constant %v is missing", c.Name)
							return false
						}
					}
					e := t.Source.Node
					cn, ok := e.(*Const)
					if !ok {
						t.yy.Errorf("Constant %v is a %T", c.Name, e)
						return false
					}
					switch v := cn.Value.(type) {
					case *StringConstant:
						s.changed = true
						Replace(t, &IntConstant{
							parent: c.parent,
							yy:     c.yy,
							Val:    int32(len(v.Val)),
						})
						return true
					case *List:
						s.changed = true
						Replace(t, &IntConstant{
							parent: c.parent,
							yy:     c.yy,
							Val:    int32(len(v.Exprs)),
						})
						return true
					}
				default:
					t.yy.Errorf("$len does not support %T", c)
				}
			case STRING:
				switch c := p.(type) {
				case *StringConstant:
					s.changed = true
					Replace(t, &IntConstant{
						parent: c.parent,
						yy:     c.yy,
						Val:    int32(len(c.Val)),
					})
				default:
					t.Name = "llStringLength"
				}
			case LIST:
				switch c := p.(type) {
				case *List:
					s.changed = true
					Replace(t, &IntConstant{
						parent: c.parent,
						yy:     c.yy,
						Val:    int32(len(c.Exprs)),
					})
				default:
					t.Name = "llGetListLength"
				}
			case MAP:
				t.Name = "llGetListLength"
				lex := p.YY()
				switch c := p.(type) {
				case *Map:
					s.changed = true
					Replace(t, &IntConstant{
						parent: t,
						yy:     lex,
						Val:    int32(len(c.Map)),
					})
				default:
					s.changed = true
					binop := &Binop{
						parent: t,
						yy:     lex,
						Op:     '/',
					}
					call := &Call{
						parent: binop,
						yy:     lex,
						Name:   "llGetListLength",
						Return: INTEGER,
						Parameters: []Expression{
							p,
						},
					}
					two := &IntConstant{
						parent: binop,
						yy:     lex,
						Val:    2,
					}
					binop.Left = call
					binop.Right = two
					Replace(t, binop)
					reparent(t)
				}
			default:
				if b, ok := p.(*Binop); ok {
					b.Left = getLvalue(b.Left)
					b.Right = getLvalue(b.Right)
					sc, ok := b.Left.(*StringConstant)
					if ok {
						if c := sc.Binop(b.Op, b.Right); c != nil {
							Replace(t, &IntConstant{
								parent: b.parent,
								yy:     b.yy,
								Val:    int32(len(c.(*StringConstant).Val)),
							})
							return true
						}
					}
					switch b.GetType() {
					case STRING:
						if isConstant(b.Left) && isConstant(b.Right) {
						}
						t.Name = "llStringLength"
						return true
					case LIST:
						t.Name = "llGetListLength"
						return true
					}
				}
				t.yy.Errorf("$len %T does not support type %d", p, p.GetType())
				return false
			}
			return true
		}
		return true
	})
	reparent(s)
}

func (s *Script) ExpandConst() {
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *LValue:
			if t.Source == nil {
				// BUG - we were hitting this on rotation r; r.x
				// t.yy.Errorf("LValue %s has no source", t.Name)
				return true
			}
			switch v := t.Source.Node.(type) {
			case *Const:
				Replace(t, v.Value)
			}
		}
		return true
	})
}

func getLvalue(e Expression) Expression {
	lv, ok := e.(*LValue)
	if !ok {
		return e
	}
	if lv.Source == nil {
		lv.Source = lv.yy.Lookup(lv.Name)
		if lv.Source == nil {
			return e
		}
	}
	if v := constEval(lv.Source.Node); v != nil {
		if c, ok := v.(*Const); ok {
			return c.Value
		}
	}
	return e
}

func (s *Script) ExpandFormattedStrings() {
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *FormattedString:
			Replace(n, expandFormat(s.lexer, t.yy, t.Val))
			s.changed = true
		}
		return true
	})
	s.ExpandConst()
	reparent(s)
}
func parseExpr(lexer yyLexer, yy yySymType, input string) (Expression, []Error) {
	lex := lexer.(*yyLex)
	expr, errs := lex.parseExpr(input)
	if expr == nil {
		return nil, errs
	}
	expr.Walk(SelfFirst, nil, func(n Node, chain []Node, m int) bool {
		*(n.YYp()) = yy
		switch t := n.(type) {
		case *LValue:
			t.Source = t.yy.Lookup(t.Name)
			if t.Source != nil {
				t.Type = t.Source.Type
			}
		}
		return true
	})
	return expr, nil
}

func (s *Script) BasicChecks() {
	defer s.bailOnFailure()
	var f *Function
	var e *Event
	s.Walk(WalkBoth, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Event:
			if m == SelfFirst {
				e = t
			} else {
				e = nil
			}
		case *Function:
			if m == SelfFirst {
				f = t
			} else {
				f = nil
			}
		case *VariableDecl:
			if t.Type == 0 && t.Value != nil {
				if _, ok := t.Parent().(*AStatement); !ok {
					n.YYp().Errorf("%s := %v may not be used as an expression", t.Name, t.Value)
				}
				t.Type = t.Value.GetType()
			}
		case *LValue:
			// Make sure we have a type for this LValue
			// as it may be referenced by *Return
			if m == SelfFirst || t.isField() {
				return true
			}
			if t.Source == nil {
				t.Source = t.yy.Lookup(t.Name)
			}
			if t.Source == nil {
				t.yy.Errorf("%s: undefined", n)
				return true
			}
			if t.Source.Node == nil {
				t.yy.Errorf("%s: nil node", n)
				return true
			}
			if t.Type == 0 {
				t.Type = t.Source.Node.GetType()
			}
		case *IReturn:
			switch {
			case f == nil:
				n.YYp().Errorf("$return in event handler %s", e.Name)
			case !f.Inlined:
				n.YYp().Errorf("$return in non-inlined function %s()", f.Name)
			case f.Return != 0:
				n.YYp().Errorf("$return in %v %s()", f.Return, f.Name)
			default:
			}
		case *Return:
			if m == SelfFirst {
				return true
			}
			var ret KeyWord
			if t.Expr != nil {
				ret = t.Expr.GetType()
				if ret == 0 {
					n.YYp().Errorf("void expression %T %v", t.Expr, t.Expr)
				}
			}
			switch {
			case e != nil && ret != 0:
				n.YYp().Errorf("event handler %s has a %v return", e.Name, ret)
			case e != nil:
			case !checkTypes(f.Return, ret):
				n.YYp().Errorf("%v %s() has %v return", f.Return, f.Name, ret)
			}
		case *Switch:
			var cases []*Case

		Cases:
			for _, c := range t.Cases {
				if len(c.Exprs) == 0 {
					if t.Default != nil {
						c.yy.Errorf("two default cases")
					}
					t.Default = c
					continue
				}
				cases = append(cases, c)
				if t.Expr == nil {
					for _, e := range c.Exprs {
						if isTrue(e) {
							t.Default = nil
							break Cases
						}
					}
				}
			}
			t.Cases = cases
		case *State:
		}
		return true
	})
}

func (s *Script) CheckSwitchesAndSlices() {
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch n.(type) {
		case *Switch:
			n.YYp().Errorf("unexpanded switch")
		case *Slice:
			n.YYp().Errorf("unexpanded slice")
		}
		return true
	})
}

func ToBool(n Expression) Expression {
	yy := n.YY()
	switch n.GetType() {
	case STRING:
		return &CompoundExpression{
			yy: yy,
			Expr: &Binop{
				yy:   yy,
				Op:   NEQ,
				Left: n,
				Right: &StringConstant{
					yy: yy,
				},
			},
		}
	case LIST:
		return &CompoundExpression{
			yy: yy,
			Expr: &Binop{
				yy:   yy,
				Op:   NEQ,
				Left: n,
				Right: &List{
					yy: yy,
				},
			},
		}
	case VECTOR:
		v := &CompoundExpression{
			yy: yy,
			Expr: &Binop{
				yy:   yy,
				Op:   NEQ,
				Left: n,
				Right: &Vector{
					yy: yy,
					X:  Zero,
					Y:  Zero,
					Z:  Zero,
				},
			},
		}
		return v
	case QUATERNION:
		return &CompoundExpression{
			yy: yy,
			Expr: &Binop{
				yy:   yy,
				Op:   NEQ,
				Left: n,
				Right: &Quaternion{
					yy: yy,
					X:  Zero,
					Y:  Zero,
					Z:  Zero,
					S:  OneFloat,
				},
			},
		}
	default:
		return nil
	}
}

func (s *Script) FixBool() {
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Binop:
			if t.Op != BOOLEAN_AND && t.Op != BOOLEAN_OR {
				return true
			}
			left := ToBool(t.Left)
			right := ToBool(t.Right)
			if left == nil && right == nil {
				return true
			}
			if left != nil {
				t.Left = left
			}
			if right != nil {
				t.Right = right
			}
			s.changed = true
			reparent(t)
		}
		return true
	})
}

func (s *Script) FixNot() {
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Prefix:
			if t.Op != '!' {
				return true
			}
			switch t.Right.GetType() {
			case STRING:
				if Replace(t, &CompoundExpression{
					yy: t.yy,
					Expr: &Binop{
						yy:   t.yy,
						Op:   EQ,
						Left: t.Right,
						Right: &StringConstant{
							yy: t.yy,
						},
					},
				}) {
					reparent(t.Parent())
					s.changed = true
				}
			case LIST:
				if Replace(t, &CompoundExpression{
					yy: t.yy,
					Expr: &Binop{
						yy:   t.yy,
						Op:   EQ,
						Left: t.Right,
						Right: &List{
							yy: t.yy,
						},
					},
				}) {
					reparent(t.Parent())
					s.changed = true
				}
			case VECTOR:
				if Replace(t, &CompoundExpression{
					yy: t.yy,
					Expr: &Binop{
						yy:   t.yy,
						Op:   EQ,
						Left: t.Right,
						Right: &Vector{
							yy: t.yy,
							X:  Zero,
							Y:  Zero,
							Z:  Zero,
						},
					},
				}) {
					reparent(t.Parent())
					s.changed = true
				}
			case QUATERNION:
				if Replace(t, &CompoundExpression{
					yy: t.yy,
					Expr: &Binop{
						yy:   t.yy,
						Op:   EQ,
						Left: t.Right,
						Right: &Quaternion{
							yy: t.yy,
							X:  Zero,
							Y:  Zero,
							Z:  Zero,
							S:  OneFloat,
						},
					},
				}) {
					reparent(t.Parent())
					s.changed = true
				}
			default:
				return true
			}
		}
		return true
	})
}

func (s *Script) CheckSources() {
	defer s.bailOnFailure()
	reparent(s)
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		var src *Source
		switch t := n.(type) {
		case *Call:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *EventDecl:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *Label:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *Variable:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *VariableDecl:
			if t.Source != nil {
				return true
			}
			src = t.yy.Lookup(t.Name)
			t.Source = src
		case *Function:
			if t.Source == nil {
				t.yy.Errorf("Function %s has no source", t.Name)
			}
			return true
		default:
			return true
		}
		if src == nil {
			n.YYp().Errorf("Failed to find source for %v", n)
		}
		return true
	})
}

func (s *Script) CheckReturns() {
	defer s.bailOnFailure()
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		f, ok := g.(*Function)
		if !ok || f.Return == 0 {
			continue
		}
		if !returns(f.Body) {
			f.yy.Errorf("%s: missing return statement", f.Name)
		}
	}
}

func (s *Script) SetTypes() {
	defer s.bailOnFailure()
	reparent(s)
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			src := t.yy.Lookup(t.Name)
			if src == nil {
				t.yy.Errorf("%s: undefined", t.Name)
				return true
			}
			f, ok := src.Node.(*Function)
			if !ok {
				t.yy.Errorf("call of non-function %s", t.Name)
				return true
			}
			if len(t.Parameters) != len(f.Parameters) {
				t.yy.Errorf("%s takes %d parameters, passed %d", t.Name, len(f.Parameters), len(t.Parameters))
				return true
			}
		case *Event:
			e := t.yy.Lookup(t.Name)
			if e == nil {
				t.yy.Errorf("unknown event %s", t.Name)
			}
			ed, ok := e.Node.(*EventDecl)
			if !ok {
				t.yy.Errorf("invalid event %s", t.Name)
				break
			}
			gotparams, wantparams := t.Parameters, ed.Parameters
			if len(gotparams) != len(wantparams) {
				t.yy.Errorf("event %s requires %d parameters, got %d", t.Name, len(wantparams), len(gotparams))
				break
			}
			for i, g := range gotparams {
				w := wantparams[i]
				if !checkTypes(w.Type, g.GetType()) {
					t.yy.Errorf("%s parameter `%v %s' passed %v", t.Name, w.Type, w.Name, g.GetType())
				}
			}
		}
		return true
	})
}

func (s *Script) ResolveMaps() {
	defer s.bailOnFailure()
	reparent(s)
	// Step 1: convert everything into function calls
	// Step 2: Relable the maps as lists (or maybe do that at the end).
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Typecast:
			if t.Type == STRING && t.Value.GetType() == MAP {
				call := &Call{
					parent: t.parent,
					yy:     t.yy,
					Return: STRING,
					Name:   "__mapString",
					Parameters: []Expression{
						t.Value,
					},
				}
				Replace(t, call)
				reparent(t)
			}
		case *Map:
			for _, me := range t.Map {
				me := me.(*MapEntry)
				if me.Key.GetType() != STRING {
					t.yy.Errorf("map keys must be strings, not %v", me.Key.GetType())
					return true
				}
			}
		case *Binop:
			lt := t.Left.GetType()
			rt := t.Right.GetType()
			if lt != MAP && rt != MAP {
				return true
			}
			ot := lt
			if ot == MAP {
				ot = rt
			}
			switch t.Op {
			case '-', SUB_ASSIGN:
				if lt != MAP {
					t.yy.Errorf("cannot subtract maps from maps")
					return true
				}
				if rt != STRING {
					t.yy.Errorf("map keys must be strings, not %v", t.Right.GetType())
					return true
				}
				call := &Call{
					parent: t.parent,
					yy:     t.yy,
					Return: LIST,
					Name:   "__mapDelete",
					Parameters: []Expression{
						t.Left, t.Right,
					},
				}
				if t.Op == '-' {
					Replace(t, call)
				} else {
					Replace(t, &Binop{
						parent: s.parent,
						yy:     s.yy,
						Left:   t.Left,
						Op:     '=',
						Right:  call,
					})
				}
				reparent(t)
			case '+', ADD_ASSIGN:
				if rt != MAP && rt != LIST {
					t.yy.Errorf("RHS is not a map %v", t)
					return true
				}
				/*
					// BUG: This should be caught in the
					// Walk below but it isn't.
					if m, ok := t.Right.(*Map); ok {
						t.Right = m.toList()
					}
				*/
				call := &Call{
					parent: t.parent,
					yy:     t.yy,
					Return: LIST,
					Name:   "__mapAdd",
					Parameters: []Expression{
						t.Left, t.Right,
					},
				}
				if t.Op == '+' {
					Replace(t, call)
				} else {
					Replace(t, &Binop{
						parent: s.parent,
						yy:     s.yy,
						Left:   t.Left,
						Op:     '=',
						Right:  call,
					})
				}
			}
		}
		return true
	})
	for _, scope := range s.yy.lex.allScopes {
		for _, id := range scope.Identifiers {
			if id.Type == MAP {
				id.Type = LIST
			}
		}
	}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *VariableDecl:
			if t.Type == MAP {
				t.Type = LIST
			}
		case *Variable:
			if t.Type == MAP {
				t.Type = LIST
			}
		case *LValue:
			if t.Type == MAP {
				t.Type = LIST
			}
		case *Map:
			Replace(t, t.toList())
		case *Typecast:
			if t.Type == MAP {
				t.Type = LIST
			}
		}
		return true
	})
}

func (s *Script) ExpandSwitchAndSlice() {
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Switch:
			b, ok := t.Parent().(*Block)
			if !ok {
				t.yy.Errorf("switch parent is of type %T", t.Parent())
				break
			}
			b.Replace(t, t.Expand())
			s.changed = true
			reparent(t.Parent())
		case *Slice:
			ex := t.Expand()
			if ex != nil {
				s.changed = true
				if !Replace(t, ex) {
					t.yy.Errorf("failed to replace slice")
				}
			}
			reparent(t.parent)
		}
		return true
	})
}

func (s *Script) OptimizeConstSlice() {
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	reparent(s)
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		call, ok := n.(*Call)
		if !ok || len(call.Parameters) == 0 {
			return true
		}

		value := getConstValue(call.Parameters[0])
		if value == nil {
			return true
		}

		yy := n.YYp()
		switch call.Name {
		case "llList2String",
			"llList2Key",
			"llList2Integer",
			"llList2Float",
			"llList2Vector",
			"llList2Quaternion":
			cList, ok := value.(*List)
			if !ok {
				yy.Errorf("%s called with constant %v", call.Name, value.GetType())
				return false
			}
			index, ok := getIndex(call.Name, call.Parameters[1], len(cList.Exprs))
			if !ok {
				return true
			}
			if Replace(call, cList.Exprs[index]) {
				changed = true
				reparent(call.Parent())
				return false
			}
		case "llList2List":
			cList, ok := value.(*List)
			if !ok {
				yy.Errorf("%s called with constant %v", call.Name, value.GetType())
				return false
			}
			start, stop, ok := getIndicies(call.Name, call.Parameters[1], call.Parameters[2], len(cList.Exprs))
			if !ok {
				return true
			}
			if Replace(call, &List{
				parent: call.parent,
				yy:     cList.yy,
				Exprs:  cList.Exprs[start : stop+1],
			}) {
				changed = true
				reparent(call.Parent())
				return false
			}
		case "llGetSubString":
			sc, ok := value.(*StringConstant)
			if !ok {
				yy.Errorf("%s called with constant %v", call.Name, value.GetType())
				return false
			}
			start, stop, ok := getIndicies(call.Name, call.Parameters[1], call.Parameters[2], len(sc.Val))
			if !ok {
				return true
			}
			if Replace(call, &StringConstant{
				parent: call.parent,
				yy:     sc.yy,
				Val:    sc.Val[start : stop+1],
			}) {
				changed = true
				reparent(call.Parent())
				return false
			}
		case "llSubStringIndex":
			source, ok := value.(*StringConstant)
			if !ok {
				return true
			}
			pattern, ok := getConstValue(call.Parameters[1]).(*StringConstant)
			if !ok {
				return true
			}
			if Replace(call, &IntConstant{
				parent: call.parent,
				yy:     source.yy,
				Val:    int32(strings.Index(source.Val, pattern.Val)),
			}) {
				changed = true
				reparent(call.Parent())
				return false
			}

			if _, ok := value.(*StringConstant); !ok {
				yy.Errorf("%s called with constant %v", call.Name, value.GetType())
				return false
			}
		default:
			return true
		}
		return true
	})
	s.Sweep()
}

func (s *Script) OptimizeCalls() {
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	reparent(s)
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		call, ok := n.(*Call)
		if !ok || len(call.Parameters) == 0 {
			return true
		}
		switch call.Name {
		case "llGetSubString", "llList2List":
			// Replace "llGetSubstring(s, 0, -1)" with "s"
			// Replace "llList2List(a, 0, -1)" with "a"
			if len(call.Parameters) != 3 {
				break
			}
			var stop int
			start, ok := getIntConstant(call.Parameters[1])
			if ok {
				stop, _ = getIntConstant(call.Parameters[2])
			}
			if start != 0 || stop != -1 {
				break
			}
			Replace(n, call.Parameters[0])
			changed = true
		case "llStringLength":
			// Replace llStringLength("abc") with 3.
			if len(call.Parameters) != 1 {
				break
			}
			switch p := call.Parameters[0].(type) {
			case *StringConstant:
				Replace(call, &IntConstant{
					parent: call.parent,
					yy:     call.yy,
					Val:    int32(len(p.Val)),
				})
			}

			// Below are other functions we could optimze
			// for constants.
			// Math Functions
			// llAbs
			// llAsin
			// llAtan2
			// llCeil
			// llCos
			// llFabs
			// llFloor
			// llLog
			// llLog10
			// llModPow
			// llPow
			// llRound
			// llSin
			// llSqrt
			// llTan

			// String functions
			// llToLower
			// llToUpper
			// llInsertString
			// llDeleteSubString
			// llMD5String
			// llSHA1String
			// llEscapeURL
			// llUnescapeURL

			// Base 64
			// llBase64ToInteger
			// llBase64ToString
			// llXorBase64

			// Lists
			// llCSV2List
			// llDeleteSubList
			// llJson2List
			// llList2*

			// Vectors
			// llVecDist
			// llVecMag
			// llVecNorm

			// Ord
			// llChar
			// llOrg
			// llHash
		}
		return true
	})
	s.Sweep()
}

func getConstValue(e Expression) Expression {
	switch p0 := e.(type) {
	case *LValue:
		switch v := p0.Source.Node.(type) {
		case *Const:
			return v.Value
		// Why is this here?
		case *VariableDecl:
			return nil
		}
	case *List:
		return p0
	case *StringConstant:
		return p0
	}
	return nil
}

func getIndicies(name string, e1, e2 Expression, limit int) (int, int, bool) {
	start, ok := getIndex(name, e1, limit)
	if !ok {
		return 0, 0, false
	}
	stop, ok := getIndex(name, e2, limit)
	if !ok {
		return 0, 0, false
	}
	if start > stop {
		e1.YYp().Errorf("%s start %d > stop %d", name, start, stop)
		return 0, 0, false
	}
	return start, stop, true
}
func getIndex(name string, e Expression, limit int) (int, bool) {
	index, ok := getConstInt(e)
	if !ok {
		return 0, false
	}
	if index < 0 {
		index = limit + index
	}
	if index < 0 || index >= limit {
		e.YYp().Errorf("%s index %d out of range", name, index)
		return 0, false
	}
	return index, true
}

func getConstInt(e Expression) (int, bool) {
	c, ok := e.(*IntConstant)
	if !ok {
		return 0, false
	}
	return int(c.Val), true
}

func (s *Script) Optimize1() {
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	reparent(s)
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	// Turn  ``(a = 1);'' into ``a = 1;''
	// Look for duplicate states
	saw := map[string]bool{}
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *LValue:
			if isConstant(t.Expr) {
				if Replace(t, constEval(t.Expr)) {
					changed = true
					reparent(t.Parent())
				}
			}
		case *AStatement:
			if e, ok := t.Node.(Expression); ok && !hasSideEffect(e) {
				if Replace(t, &EmptyStatement{yy: t.yy}) {
					reparent(t.Parent())
					changed = true
					return false
				}
			}
			switch e := t.Node.(type) {
			case *CompoundExpression:
				changed = true
				t.Node = e.Expr
				reparent(t.Parent())
			case *Block:
				if Replace(t, e) {
					changed = true
					reparent(t.Parent())
				}
			case *Call:
				// If we are calling a function that has no side
				// effects there is no reason to call the
				// function.
				src := e.yy.Lookup(e.Name)
				if src == nil {
					break
				}
				f, ok := src.Node.(*Function)
				if !ok || f.Body == nil {
					break
				}
				if hasSideEffect(f.Body) {
					break
				}

				// At this point the function has no side effects,
				// the expressions passed as parameters might.
				b := &Block{
					yy:     e.yy,
					parent: t,
				}
				// Unlike booleans, LSL goes left to write when
				// processing parameters.
				for _, p := range e.Parameters {
					if hasSideEffect(p) {
						b.Statements = append(b.Statements, &AStatement{
							yy:     e.yy,
							parent: b,
							Node:   p,
						})
					}
				}
				Replace(t, b)
				reparent(t.Parent())
				changed = true
				return false
			case *VariableDecl:
			case *Enum:
				Replace(t, &EmptyStatement{yy: t.yy})
				t.Node = nil
				reparent(t.Parent())
			case *Binop:
				var n Node
				n, replace := trimBinop(e)
				if replace {
					t.Node = n
					changed = true
					reparent(t)
				}

			case *StringConstant:
				Replace(t, &EmptyStatement{yy: t.yy})
				t.Node = nil
				reparent(t.Parent())
			case *LValue:
				Replace(t, &EmptyStatement{yy: t.yy})
				t.Node = nil
				reparent(t.Parent())
			default:
			}
		case *CompoundExpression:
			// ((expr)) -> (expr)
			if ce, ok := t.Expr.(*CompoundExpression); ok {
				changed = true
				t.Expr = ce.Expr
				reparent(t.Parent())
			}
			// (constant) -> constant
			if isConstant(t.Expr) {
				Replace(t, constEval(t.Expr))
				changed = true
				return true
			}
			// (a) -> a
			switch et := t.Expr.(type) {
			case *LValue:
				changed = true
				Replace(t, et)
				reparent(t.Parent())
			case *Call:
				changed = true
				Replace(t, et)
				reparent(t.Parent())
			}
		case *State:
			saw = map[string]bool{}
		case *Event:
			if saw[t.Name] {
				t.yy.Errorf("multiple declerations of state %s", t.Name)
			}
			saw[t.Name] = true
		case *Block:
			var ss []Statement
			for _, s := range t.Statements {
				switch b := s.(type) {
				case *EmptyStatement, *NoStatement:
					changed = true
				case *Block:
					if len(b.yy.scope.Identifiers) == 0 {
						changed = true
						ss = append(ss, b.Statements...)
					} else {
						ss = append(ss, s)
					}
				default:
					ss = append(ss, s)
				}
			}
			t.Statements = ss
			reparent(t.Parent())
			// We cannot eliminate a scope that has variables
			if len(t.yy.scope.Identifiers) >= 0 {
				break
			}
			switch len(t.Statements) {
			case 0:
			case 1:
				switch t.Statements[0].(type) {
				case *If:
					// If statements may be in a block
					// to make else work properly.
				default:
					switch t.Parent().(type) {
					case *Event:
					case *Function:
					// case *Block:
					default:
						if Replace(t, t.Statements[0]) {
							reparent(t.Parent())
							changed = true
						}
					}
				}
			}
		case *Call:
			for i, p := range t.Parameters {
				for {
					switch t := p.(type) {
					case *CompoundExpression:
						if t.Expr != nil {
							changed = true
							p = t.Expr
							reparent(t.Parent())
							continue
						}
					case *LValue:
						if t.Expr != nil {
							changed = true
							p = t.Expr
							reparent(t.Parent())
							continue
						}
					}
					break
				}
				t.Parameters[i] = p
			}
		}
		return true
	})
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *ExprList:
			if len(t.Exprs) == 1 {
				if Replace(t, t.Exprs[0]) {
					changed = true
					reparent(t.Parent())
				}

			}
		case *If:
			switch e := t.Expr.(type) {
			case *CompoundExpression:
				t.Expr = e.Expr
				changed = true
				reparent(t)
			case *LValue:
				if e.Expr != nil {
					if Replace(t.Expr, e.Expr) {
						changed = true
						reparent(t)
					}
				}
			}
			if t.Else == nil && isTrue(t.Expr) {
				if hasSideEffect(t.Expr) {
					if Replace(t, &Block{
						yy: t.yy,
						Statements: []Statement{
							&AStatement{yy: t.yy, Node: t.Expr},
							t.Body.(Statement),
						},
					}) {
						changed = true
						reparent(t.Parent())
					}
				} else {
					if Replace(t, t.Body) {
						changed = true
						reparent(t.Parent())
					}
				}
				break
			}
			if isFalse(t.Expr) {
				if t.Else != nil {
					if Replace(t, t.Else) {
						changed = true
						reparent(t.Parent())
					}
				} else if hasSideEffect(t.Expr) {
					Replace(t, &AStatement{yy: t.yy, Node: t.Expr})
					changed = true
					reparent(t.Parent())
				} else {
					Replace(t, &EmptyStatement{yy: t.yy})
					changed = true
					reparent(t.Parent())
				}
				break
			}
			// If no aspect of the if statement has a side effect
			// then we can just remove it.
			if !hasSideEffect(t.Else) && !hasSideEffect(t.Body) {
				Replace(t, &AStatement{yy: t.yy, Node: t.Expr})
			}
		case *Typecast:
			if e := constTypecast(t); e != nil {
				Replace(t, e)
				changed = true
				break
			}
			if t.Type == t.Value.GetType() {
				Replace(t, t.Value)
				changed = true
				break
			}
		case *Binop:
			if isConstant(t.Right) && isConstant(t.Left) {
				e := doBinop(t.yy, t.Op, t.Left, t.Right)
				if isConstant(e) {
					Replace(t, e)
					return true
				}
			}
			switch t.Op {
			case '=':
				lr, rok := t.Right.(*LValue)
				ll, lok := t.Left.(*LValue)
				if rok && lok && lr.Name == ll.Name {
					Replace(t, t.Left)
					s.changed = true
				}
				return true
			case EQ:
				lr, rok := t.Right.(*LValue)
				ll, lok := t.Left.(*LValue)
				if rok && lok && lr.Name == ll.Name {
					Replace(t, &IntConstant{parent: lr.parent, yy: lr.yy, Val: 1})
					s.changed = true
				}
				return true
			case NEQ:
				lr, rok := t.Right.(*LValue)
				ll, lok := t.Left.(*LValue)
				if rok && lok && lr.Name == ll.Name {
					Replace(t, &IntConstant{parent: lr.parent, yy: lr.yy, Val: 0})
					s.changed = true
				}
				return true
			case '*':
				if right, ok := t.Right.(NumericConstant); ok {
					switch v := right.(type) {
					case *IntConstant:
						switch v.Val {
						case 0:
							if !hasSideEffect(t.Left) {
								Replace(t, t.Right)
								s.changed = true
							}
						case 1:
							Replace(t, t.Left)
							s.changed = true
						}
					case *FloatConstant:
						if v.Val == 1 {
							Replace(t, t.Left)
							s.changed = true
						}
					}
				} else if left, ok := t.Left.(NumericConstant); ok {
					switch v := left.(type) {
					case *IntConstant:
						switch v.Val {
						case 0:
							if !hasSideEffect(t.Right) {
								Replace(t, t.Left)
								s.changed = true
							}
						case 1:
							Replace(t, t.Right)
							s.changed = true
						}
					case *FloatConstant:
						if v.Val == 1 {
							Replace(t, t.Left)
							s.changed = true
						}
					}
				}
			case '/':
				if right, ok := t.Right.(NumericConstant); ok {
					switch t.Left.GetType() {
					case FLOAT, VECTOR:
						// Invert division by a constant into
						// a multiplication.
						v := *right.Float()
						if v.Val == 0 {
							t.yy.Errorf("divide by 0")
							return true
						}
						if v.Val == 1 {
							Replace(t, t.Left)
							s.changed = true
							return true
						}
						v.Val = 1 / v.Val
						t.Op = '*'
						t.Right = &v
						s.changed = true
					case INTEGER:
						i, ok := right.(*IntConstant)
						if !ok {
							return true
						}
						if i.Val == 0 {
							t.yy.Errorf("divide by 0")
							return true
						}
						if i.Val == 1 {
							s.changed = true
							Replace(t, t.Left)
						}
						// convert interger power of 2 divides into
						// a right shift
						if (i.Val & (i.Val - 1)) != 0 {
							return true
						}
						pi := *i
						pi.Val = int32(bits.TrailingZeros32(uint32(i.Val)))
						t.Right = &pi
						t.Op = SHIFT_RIGHT
						s.changed = true
					}
				} else if left, ok := t.Left.(NumericConstant); ok {
					if hasSideEffect(t.Right) {
						return true
					}
					if left.Float().Val == 0 {
						Replace(t, t.Left)
					}
				}
			}
		}
		return true
	})
	s.Sweep()
}

func trimBinop(b *Binop) (Expression, bool) {
	if !hasSideEffect(b) {
		return &IntConstant{yy: b.yy, Val: 0}, true
	}
	switch b.Op {
	case BOOLEAN_AND:
	case BOOLEAN_OR:
	default:
		return b, false
	}
	var changed bool
	if bb, ok := b.Right.(*Binop); ok {
		b.Right, ok = trimBinop(bb)
		changed = changed || ok
	}
	if bb, ok := b.Left.(*Binop); ok {
		b.Left, ok = trimBinop(bb)
		changed = changed || ok
	}
	if !hasSideEffect(b.Right) {
		return b.Left, true
	}
	if !hasSideEffect(b.Left) {
		return b.Right, true
	}
	return b, changed
}

var labelIndex = 0

func nextLabel() string {
	labelIndex++
	return fmt.Sprintf("L_%05d", labelIndex)
}

var varIndex = 0

func nextVar() string {
	varIndex++
	return fmt.Sprintf("_v_%d", varIndex)
}

func (s *Script) FixBreaks() {
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	// Fix up break
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		b, ok := n.(*Break)
		if !ok {
			return true
		}
		for p := b.Parent(); p != nil; p = p.Parent() {
			switch t := p.(type) {
			case *For:
				if t.Label == "" {
					t.Label = nextLabel()
					changed = true
				}
				b.Label = t.Label
				return true
			case *Do:
				if t.Label == "" {
					t.Label = nextLabel()
					changed = true
				}
				b.Label = t.Label
				return true
			case *While:
				if t.Label == "" {
					t.Label = nextLabel()
					changed = true
				}
				b.Label = t.Label
				return true
			case *Switch:
				panic("There should be no switches")
			}
		}
		b.yy.Errorf("$break not in for, do, while, or $switch")
		return true
	})
}

func (s *Script) Optimize2() {
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		f, ok := n.(*Function)
		if !ok {
			return true
		}
		var got KeyWord = -1
		f.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
			r, ok := n.(*Return)
			if !ok {
				return true
			}
			var rt KeyWord
			if r.Expr != nil {
				rt = r.Expr.GetType()
			}
			switch {
			case got == -1:
				got = rt
				if rt != f.Return {
					r.yy.Errorf("%s: return type is %v, got %v", f.Name, f.Return, rt)
				}
			case got != rt:
				r.yy.Errorf("multiple return types: %v and %v", rt, got)
			}
			return false
		})
		return false
	})

	// Dead code removeal after a return in a block
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		return false
		b, ok := n.(*Block)
		if !ok {
			return true
		}
		for i, st := range b.Statements {
			switch st.(type) {
			case *Return, *Break, *SwitchState:
				if i != len(b.Statements)-1 {
					s.elide(b.Statements[i], "dead code")
					b.Statements = b.Statements[:i+1]
					changed = true
					return true
				}
			}
		}
		return true
	})

	if s.Globals == nil {
		return
	}
	if s.States != nil && !s.lexer.pragmas["no-elide"] {
		// This is a list of called functions
		called := map[string]bool{}
		s.States.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
			if c, ok := n.(*Call); ok {
				called[c.Name] = true
			}
			return true
		})
		globals := s.Globals.Globals
		found := true
		for found {
			found = false
			for _, inits := range s.Inits {
				for _, i := range inits {
					i.Block.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
						c, ok := n.(*Call)
						if !ok {
							return true
						}
						if !called[c.Name] {
							found = true
							called[c.Name] = true
						}
						return true
					})

				}
			}
			for _, g := range globals {
				switch t := g.(type) {
				case *Function:
					if !called[t.Name] {
						continue
					}
				case *Const, *VariableDecl:
					continue
				default:
					continue
				}
				g.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
					c, ok := n.(*Call)
					if !ok {
						return true
					}
					if !called[c.Name] {
						found = true
						called[c.Name] = true
					}
					return true
				})
			}
		}
		for _, g := range globals {
			if el, ok := g.(Elider); ok && el.IsElided() {
				continue
			}
			if f, ok := g.(*Function); ok && !called[f.Name] {
				f.Elided = true
				if !f.Inlined {
					s.elide(f, "function")
				}
			}
		}
	}
}

func (s *Script) elide(n Node, what string) {
	if _, ok := n.(*NoStatement); ok || n == nil {
		return
	}
	if what == "" {
		switch n.(type) {
		case *Function:
			what = "function"
		case *VariableDecl:
			what = "variable"
		default:
			what = fmt.Sprintf("%T", n)
		}
	}
	s.changed = true
	yy := n.YY()
	msg := fmt.Sprintf("%s:%d: elided (%T) %s", yy.file, yy.line, n, what)
	if nm, ok := n.(Namer); ok {
		msg += " " + nm.GetName()
	}
	s.Elided = append(s.Elided, ElidedNode{
		Node:    n,
		Message: msg,
	})
}

func (s *Script) CheckErrors() {
	defer s.bailOnFailure()
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if c, ok := n.(*Call); ok && c.Name == "$error" {
			c.yy.Errorf("%s", c.Parameters[0].(*StringConstant).Val)
		}
		return true
	})
}

func returns(n Node) bool {
	if n == nil {
		return false
	}
	switch t := n.(type) {
	case *Return:
		return true
	case *Block:
		if len(t.Statements) == 0 {
			return false
		}
		return returns(t.Statements[len(t.Statements)-1])
	case *If:
		return returns(t.Body) && returns(t.Else)
	case *While:
		return returns(t.Body)
	case *Do:
		return returns(t.Body)
	case *AStatement:
		return returns(t.Node)
	case *For:
		return returns(t.Body)
	}
	return false
}

func checkTypes(dst, src KeyWord) bool {
	if dst == src {
		return true
	}
	// check for things we can auto-typecast
	switch dst {
	case FLOAT:
		switch src {
		case INTEGER:
		case CONST:
		default:
			return false
		}
		return true
	case INTEGER:
		switch src {
		case FLOAT:
		case CONST:
		default:
			return false
		}
		return true
	case STRING:
		switch src {
		case LLKEY:
		case FORMATTED_STRING:
		default:
			return false
		}
		return true
	case LLKEY:
		return src == STRING
	}
	return false
}

// allowedOps maps operations to result values or 0
// if the operation is not allowed.
// Unary operations have 0 as the third int.
var allowedOps = map[[3]KeyWord]KeyWord{
	[3]KeyWord{'!', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{'#', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{'%', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'&', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'*', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'*', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'*', FLOAT, QUATERNION}:             QUATERNION,
	[3]KeyWord{'*', FLOAT, VECTOR}:                 VECTOR,
	[3]KeyWord{'*', INTEGER, FLOAT}:                FLOAT,
	[3]KeyWord{'*', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'*', INTEGER, QUATERNION}:           QUATERNION,
	[3]KeyWord{'*', INTEGER, VECTOR}:               VECTOR,
	[3]KeyWord{'*', QUATERNION, FLOAT}:             QUATERNION,
	[3]KeyWord{'*', QUATERNION, INTEGER}:           QUATERNION,
	[3]KeyWord{'*', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'*', VECTOR, FLOAT}:                 VECTOR,
	[3]KeyWord{'*', VECTOR, INTEGER}:               VECTOR,
	[3]KeyWord{'*', VECTOR, QUATERNION}:            VECTOR,
	[3]KeyWord{'*', VECTOR, VECTOR}:                VECTOR,
	[3]KeyWord{'+', FLOAT, 0}:                      FLOAT,
	[3]KeyWord{'+', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'+', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'+', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{'+', INTEGER, FLOAT}:                FLOAT,
	[3]KeyWord{'+', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'+', INTEGER, LIST}:                 LIST,
	[3]KeyWord{'+', LIST, FLOAT}:                   LIST,
	[3]KeyWord{'+', LIST, INTEGER}:                 LIST,
	[3]KeyWord{'+', LIST, LIST}:                    LIST,
	[3]KeyWord{'+', LIST, LLKEY}:                   LIST,
	[3]KeyWord{'+', LIST, QUATERNION}:              LIST,
	[3]KeyWord{'+', LIST, STRING}:                  LIST,
	[3]KeyWord{'+', LIST, VECTOR}:                  LIST,
	[3]KeyWord{'+', LLKEY, LIST}:                   LIST,
	[3]KeyWord{'+', LLKEY, STRING}:                 STRING,
	[3]KeyWord{'+', MAP, MAP}:                      MAP,
	[3]KeyWord{'+', QUATERNION, LIST}:              LIST,
	[3]KeyWord{'+', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'+', STRING, LIST}:                  LIST,
	[3]KeyWord{'+', STRING, LLKEY}:                 STRING,
	[3]KeyWord{'+', STRING, STRING}:                STRING,
	[3]KeyWord{'+', VECTOR, LIST}:                  LIST,
	[3]KeyWord{'+', VECTOR, VECTOR}:                VECTOR,
	[3]KeyWord{'-', FLOAT, 0}:                      FLOAT,
	[3]KeyWord{'-', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'-', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'-', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{'-', INTEGER, FLOAT}:                FLOAT,
	[3]KeyWord{'-', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'-', MAP, STRING}:                   MAP,
	[3]KeyWord{'-', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'-', VECTOR, VECTOR}:                VECTOR,
	[3]KeyWord{'.', QUATERNION, FLOAT}:             FLOAT,
	[3]KeyWord{'.', VECTOR, FLOAT}:                 FLOAT,
	[3]KeyWord{'/', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'/', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'/', INTEGER, FLOAT}:                FLOAT,
	[3]KeyWord{'/', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'/', QUATERNION, FLOAT}:             QUATERNION,
	[3]KeyWord{'/', QUATERNION, INTEGER}:           QUATERNION,
	[3]KeyWord{'/', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'/', VECTOR, FLOAT}:                 VECTOR,
	[3]KeyWord{'/', VECTOR, INTEGER}:               VECTOR,
	[3]KeyWord{'/', VECTOR, QUATERNION}:            VECTOR,
	[3]KeyWord{'<', FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{'<', FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{'<', INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{'<', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'=', FLOAT, FLOAT}:                  FLOAT,
	[3]KeyWord{'=', FLOAT, INTEGER}:                FLOAT,
	[3]KeyWord{'=', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'=', LIST, LIST}:                    LIST,
	[3]KeyWord{'=', LIST, MAP}:                     LIST,
	[3]KeyWord{'=', LLKEY, LLKEY}:                  LLKEY,
	[3]KeyWord{'=', LLKEY, STRING}:                 LLKEY,
	[3]KeyWord{'=', MAP, MAP}:                      MAP,
	[3]KeyWord{'=', QUATERNION, QUATERNION}:        QUATERNION,
	[3]KeyWord{'=', STRING, LLKEY}:                 STRING,
	[3]KeyWord{'=', STRING, STRING}:                STRING,
	[3]KeyWord{'=', VECTOR, VECTOR}:                VECTOR,
	[3]KeyWord{'>', FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{'>', FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{'>', INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{'>', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'^', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'|', INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{'~', INTEGER, 0}:                    INTEGER,
	[3]KeyWord{ADD_ASSIGN, FLOAT, FLOAT}:           FLOAT,
	[3]KeyWord{ADD_ASSIGN, FLOAT, INTEGER}:         FLOAT,
	[3]KeyWord{ADD_ASSIGN, INTEGER, FLOAT}:         FLOAT,
	[3]KeyWord{ADD_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{ADD_ASSIGN, LIST, FLOAT}:            LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, INTEGER}:          LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, LIST}:             LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, LLKEY}:            LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, QUATERNION}:       LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, STRING}:           LIST,
	[3]KeyWord{ADD_ASSIGN, LIST, VECTOR}:           LIST,
	[3]KeyWord{ADD_ASSIGN, MAP, MAP}:               MAP,
	[3]KeyWord{ADD_ASSIGN, QUATERNION, QUATERNION}: QUATERNION,
	[3]KeyWord{ADD_ASSIGN, STRING, STRING}:         STRING,
	[3]KeyWord{ADD_ASSIGN, VECTOR, VECTOR}:         VECTOR,
	[3]KeyWord{BOOLEAN_AND, INTEGER, INTEGER}:      INTEGER,
	[3]KeyWord{BOOLEAN_OR, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{DEC_OP, INTEGER, 0}:                 INTEGER,
	[3]KeyWord{DIV_ASSIGN, FLOAT, FLOAT}:           FLOAT,
	[3]KeyWord{DIV_ASSIGN, FLOAT, INTEGER}:         FLOAT,
	[3]KeyWord{DIV_ASSIGN, INTEGER, FLOAT}:         FLOAT,
	[3]KeyWord{DIV_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{DIV_ASSIGN, QUATERNION, QUATERNION}: QUATERNION,
	[3]KeyWord{DIV_ASSIGN, VECTOR, QUATERNION}:     QUATERNION,
	[3]KeyWord{EQ, FLOAT, FLOAT}:                   INTEGER,
	[3]KeyWord{EQ, FLOAT, INTEGER}:                 INTEGER,
	[3]KeyWord{EQ, INTEGER, FLOAT}:                 INTEGER,
	[3]KeyWord{EQ, INTEGER, INTEGER}:               INTEGER,
	[3]KeyWord{EQ, LIST, LIST}:                     INTEGER,
	[3]KeyWord{EQ, LLKEY, LLKEY}:                   INTEGER,
	[3]KeyWord{EQ, LLKEY, STRING}:                  INTEGER,
	[3]KeyWord{EQ, MAP, MAP}:                       INTEGER,
	[3]KeyWord{EQ, QUATERNION, QUATERNION}:         INTEGER,
	[3]KeyWord{EQ, STRING, LLKEY}:                  INTEGER,
	[3]KeyWord{EQ, STRING, STRING}:                 INTEGER,
	[3]KeyWord{EQ, VECTOR, VECTOR}:                 INTEGER,
	[3]KeyWord{GEQ, FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{GEQ, FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{GEQ, INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{GEQ, INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{INC_OP, INTEGER, 0}:                 INTEGER,
	[3]KeyWord{LEQ, FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{LEQ, FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{LEQ, INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{LEQ, INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{LSHIFT_ASSIGN, INTEGER, INTEGER}:    INTEGER,
	[3]KeyWord{MOD_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{MUL_ASSIGN, FLOAT, FLOAT}:           FLOAT,
	[3]KeyWord{MUL_ASSIGN, FLOAT, INTEGER}:         FLOAT,
	[3]KeyWord{MUL_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{MUL_ASSIGN, QUATERNION, FLOAT}:      QUATERNION,
	[3]KeyWord{MUL_ASSIGN, QUATERNION, INTEGER}:    QUATERNION,
	[3]KeyWord{MUL_ASSIGN, QUATERNION, QUATERNION}: QUATERNION,
	[3]KeyWord{MUL_ASSIGN, VECTOR, FLOAT}:          VECTOR,
	[3]KeyWord{MUL_ASSIGN, VECTOR, INTEGER}:        VECTOR,
	[3]KeyWord{MUL_ASSIGN, VECTOR, QUATERNION}:     VECTOR,
	[3]KeyWord{NEQ, FLOAT, FLOAT}:                  INTEGER,
	[3]KeyWord{NEQ, FLOAT, INTEGER}:                INTEGER,
	[3]KeyWord{NEQ, INTEGER, FLOAT}:                INTEGER,
	[3]KeyWord{NEQ, INTEGER, INTEGER}:              INTEGER,
	[3]KeyWord{NEQ, LIST, LIST}:                    INTEGER,
	[3]KeyWord{NEQ, LLKEY, LLKEY}:                  INTEGER,
	[3]KeyWord{NEQ, LLKEY, STRING}:                 INTEGER,
	[3]KeyWord{NEQ, QUATERNION, QUATERNION}:        INTEGER,
	[3]KeyWord{NEQ, STRING, LLKEY}:                 INTEGER,
	[3]KeyWord{NEQ, STRING, STRING}:                INTEGER,
	[3]KeyWord{NEQ, VECTOR, VECTOR}:                INTEGER,
	[3]KeyWord{RSHIFT_ASSIGN, INTEGER, INTEGER}:    INTEGER,
	[3]KeyWord{SHIFT_LEFT, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{SHIFT_RIGHT, INTEGER, INTEGER}:      INTEGER,
	[3]KeyWord{SUB_ASSIGN, FLOAT, FLOAT}:           FLOAT,
	[3]KeyWord{SUB_ASSIGN, FLOAT, INTEGER}:         FLOAT,
	[3]KeyWord{SUB_ASSIGN, INTEGER, FLOAT}:         FLOAT,
	[3]KeyWord{SUB_ASSIGN, INTEGER, INTEGER}:       INTEGER,
	[3]KeyWord{SUB_ASSIGN, MAP, STRING}:            MAP,
	[3]KeyWord{SUB_ASSIGN, QUATERNION, QUATERNION}: QUATERNION,
	[3]KeyWord{SUB_ASSIGN, VECTOR, VECTOR}:         VECTOR,
}

// CheckUndefined checks for undefined variables and functions as well as type
// mismatches.
func (s *Script) CheckUndefined() {
	defer s.bailOnFailure()
	reparent(s)
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		if n.YYp().lex == nil {
			s.yy.Errorf("%d: %T s has no lexor", n.YYp().line, n)
			return false
		}
		switch t := n.(type) {
		case *Call:
			src := t.yy.Lookup(t.Name)
			if src == nil {
				t.yy.Errorf("%s: undefined", t.Name)
				return true
			}
			f, ok := src.Node.(*Function)
			if !ok {
				t.yy.Errorf("call of non-function %s", t.Name)
				return true
			}
			if len(t.Parameters) != len(f.Parameters) {
				t.yy.Errorf("%s takes %d parameters, passed %d", t.Name, len(f.Parameters), len(t.Parameters))
				return true
			}
			if t.Name == "_ListIndex" && len(t.Parameters) == 2 {
				// integer ListIndex(list array, any pattern);
				t.Name = "llListFindList"
				pattern := t.Parameters[1]
				if _, ok := pattern.(*List); !ok {
					list := &List{
						parent: t.Parent(),
						yy:     t.YY(),
						Exprs:  []Expression{pattern},
					}
					pattern.SetParent(list)
					t.Parameters[1] = list
					s.changed = true
				}
				// Now relook us up as llListFindList.
				src = t.yy.Lookup(t.Name)
				if src == nil {
					t.yy.Errorf("%s: undefined", t.Name)
					return true
				}
				f, ok = src.Node.(*Function)
				if !ok {
					t.yy.Errorf("call of non-function %s", t.Name)
					return true
				}
			}
			for i, g := range t.Parameters {
				w := f.Parameters[i]
				switch {
				case g == nil:
					t.yy.Errorf("%s parameter %d is nil", t.Name, i)
				case w == nil:
					t.yy.Errorf("%s function parameter %d is nil", f.Name, i)
				case w.Type == VOID:
					// A void can take on any value
				case !checkTypes(w.Type, g.GetType()):
					t.yy.Errorf("%s parameter `%v %s' passed %v %v", t.Name, w.Type, w.Name, g.GetType(), g)
				}
			}
		case *Binop:
			if t.Left == nil || t.Right == nil {
				return true
			}
			lt, rt := t.Left.GetType(), t.Right.GetType()
			if allowedOps[[3]KeyWord{t.Op, lt, rt}] == 0 {
				if t.Op == '+' {
					switch KeyWord(STRING) {
					case lt:
						tc := &Typecast{
							parent: t,
							yy:     t.Right.YY(),
							Type:   STRING,
							Value:  t.Right,
						}
						t.Right.SetParent(tc)
						t.Right = tc
						s.changed = true
						return true
					case rt:
						tc := &Typecast{
							parent: t,
							yy:     t.Left.YY(),
							Type:   STRING,
							Value:  t.Left,
						}
						t.Left.SetParent(tc)
						t.Left = tc
						s.changed = true
						return true
					}
				}
				t.yy.Errorf("%v %v %v: invalid type combination\n%v", lt, t.Op, rt, t.Parent())
			}
		}
		return true
	})

}

func printChain(chain []Node, _ int) {
	for i := len(chain) - 1; i >= 0; i-- {
		fmt.Printf("%*s%T\n", i+1, "", chain[i])
	}
}

func isLValue(n Node) bool {
	if v, ok := n.(*VariableDecl); ok {
		return v.Value != nil
	}
	p := n.Parent()
	for p != nil {
		switch t := p.(type) {
		case *Binop:
			if assignment[t.Op] && t.Left == n {
				return true
			}
		}
		p = p.Parent()
	}
	return false
}

func (s *Script) CountVars() map[*Source]struct{} {
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if f, ok := n.(*Function); ok && f.Inlined {
			Replace(n, &NoStatement{})
			return false
		}
		if s, ok := n.(getSource); ok {
			src := s.getSource()
			if src != nil {
				src.Read = 0
				src.Write = 0
				src.Refs = nil
			}
		}
		return true
	})
	srcs := map[*Source]struct{}{}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		if s, ok := n.(getSource); ok {
			src := s.getSource()
			if src == nil {
				return true
			}
			loc := n.YY()
			lval := isLValue(n)
			src.Refs = append(src.Refs, Ref{
				File:   loc.file,
				Line:   loc.line,
				Column: loc.column,
				LValue: lval,
			})
			if v, ok := n.(*VariableDecl); ok {
				if v.Value != nil {
					src.Write++
				}
			} else if lval {
				src.Write++
			} else {
				src.Read++
			}
			srcs[src] = struct{}{}
		}
		return true
	})
	return srcs
}

func DisplayCounts(srcs map[*Source]struct{}) {
	var srcList []*Source
	for src := range srcs {
		srcList = append(srcList, src)
	}
	sort.Slice(srcList, func(i, j int) bool {
		si, sj := srcList[i], srcList[j]
		var yi, yj yySymType
		if si.Node == nil {
			return false
		}
		if sj.Node == nil {
			return true
		}
		yi = si.Node.YY()
		yj = sj.Node.YY()
		if yi.file != yj.file {
			return yi.file < yj.file
		}
		if si.Name != sj.Name {
			return si.Name < sj.Name
		}
		return yi.line < yj.line
	})

	lastfile := "\000"
	for _, src := range srcList {
		var ref yySymType
		ref.file = "nil"
		var annotate string

		// No name means we are most likely a parameter to
		// a call.  Probably should look at all the locations
		// that assing a new source.
		if src.Name == "" {
			continue
		}
		if src.Node != nil {
			ref = src.Node.YY()
			switch src.Node.(type) {
			case *Function:
				annotate = "()"
			}
		}
		if ref.file != lastfile {
			if lastfile != "\000" {
				fmt.Println("//")
			}
			lastfile = ref.file
			if ref.file != "~" {
				fmt.Printf("// File %s:\n", ref.file)
			} else {
				fmt.Printf("// Builtins:\n")
			}
		}
		if ref.line < 0 {
			fmt.Printf("//     %-8v %s%s [%d,%d]", src.Type, src.Name, annotate, src.Write, src.Read)
		} else {
			fmt.Printf("// %3d %-8v %s%s [%d,%d]", ref.line, src.Type, src.Name, annotate, src.Write, src.Read)
		}
		for _, r := range src.Refs {
			var file string
			if r.File != lastfile {
				file = r.File + ":"
			}
			if r.LValue {
				fmt.Printf(" &%s%d", file, r.Line)
			} else {
				fmt.Printf(" %s%d", file, r.Line)
			}
		}
		fmt.Println()
	}
}

func removeIdentifier(n Node, s *Source) {
	for p := n.Parent(); p != nil; p = p.Parent() {
		b, ok := p.(*Block)
		if !ok {
			continue
		}
		if b.yy.scope.Identifiers[s.Name] == s {
			delete(b.yy.scope.Identifiers, s.Name)
		}
	}
}

func (s *Script) CheckVars() {
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()
	// First step is to elide statements.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *AStatement:
			switch b := t.Node.(type) {
			case *Binop:
				if b.Left != nil && assignment[b.Op] {
					// Descend
					return true
				}
				le := hasSideEffect(b.Left)
				re := hasSideEffect(b.Right)
				switch {
				case le && re:
				case le:
					s.elide(b.Right, "useless rhs")
					t.Node = b.Left
				case re:
					s.elide(b.Left, "useless lhs")
					t.Node = b.Right
				default:
					s.elide(t, "unused expression")
					Replace(t, &EmptyStatement{yy: t.yy})
				}
			case *LValue:
				Replace(t, &EmptyStatement{yy: t.yy})
				changed = true
				// We should be able to elide any Expression
				// where hasSideEffect returns false.
			default:
			}
			return true
		case *GlobalList:
			ng := make([]Node, 0, len(t.Globals))
			for _, g := range t.Globals {
				// None of these actually change the
				// program so they do not need to force
				// us to re-evaluate.
				switch g.(type) {
				case nil:
				case *EmptyStatement:
				case *NoStatement:
				case *Enum:
				case *Const:
				default:
					ng = append(ng, g)
				}
			}
			t.Globals = ng
		}
		return true
	})
	if changed {
		reparent(s)
	}

	s.CountVars()

	if s.lexer.pragmas["no-elide"] {
		return
	}

	// Now elide any variable that either has no references or its only
	// reference is the initial assignment and the assignment makes no
	// call or does any other assignment.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Binop:
			if !assignment[t.Op] {
				return true
			}
			switch l := t.Left.(type) {
			case *LValue:
				if l.Source.Read > 0 {
					return true
				}
				t.Left = nil
			}
		case *VariableDecl:
			if t.Source.Read > 0 {
				break
			}
			if t.Source.Write > 1 {
				break
			}
			switch parent := chain[len(chain)-1].(type) {
			case *AStatement:
				switch {
				case t.Source.Write == 0:
					s.elide(t, "unused uninitialized variable")
					parent.Node = nil
					removeIdentifier(parent, t.Source)

					changed = true
				case t.Value != nil && hasSideEffect(t.Value):
					s.elide(t, "unused initialized variable")
					parent.Node = t.Value
					removeIdentifier(parent, t.Source)
					changed = true
				default:
					s.elide(t, "unused variable")
					parent.Node = nil
					removeIdentifier(parent, t.Source)
					changed = true
				}
				return false
			case *GlobalList:
				for _, g := range parent.Globals {
					if g != n {
						continue
					}
					if e, ok := g.(Elider); ok {
						s.elide(g, "")
						e.Elide(true)
					} else {
						t.YYp().Errorf("Eliding type %T", g)
					}
					changed = true
					break
				}
				return true
			default:
			}
		}
		return true
	})
}

func notGlobal(n Node) bool {
	for n != nil {
		switch n.(type) {
		case *Function:
			return true
		case *Event:
			return true
		}
		n = n.Parent()
	}
	return false
}

func (s *Script) Revive() {
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *LValue:
			if t.Source != nil && t.Source.IsElided() {
				t.Source.Elide(false)
			}
		}
		return true
	})
}

func (s *Script) FindElides() {
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		e, ok := g.(Elider)
		if !ok || !e.IsElided() {
			continue
		}
		s.elide(g, "global varible")
	}
}

func (s *Script) Inline() {
	defer s.bailOnFailure()
	reparent(s)
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok {
			return true
		}
		src := c.yy.Lookup(c.Name)
		if src == nil {
			// This is probably a call to an ll function.
			return true
		}
		if c.Source == nil {
			c.Source = src
		}
		f, ok := src.Node.(*Function)
		if !ok {
			c.yy.Errorf("%s() is not a function", c.Name)
			return true
		}
		if !f.Inlined {
			return true
		}
		if f.Body == nil {
			f.yy.Errorf("function body for %s is nil?!", c.Name)
			return true
		}

		if len(f.Parameters) != len(c.Parameters) {
			c.yy.Errorf("Call has %d parameters, %s has %d", len(c.Parameters), c.Name, len(f.Parameters))
			return true
		}

		block := f.Body.Clone().(*Block)
		reparent(block)

		params := map[*Variable]Expression{}
		for i, p := range f.Parameters {
			cp := c.Parameters[i]
			if !checkTypes(p.GetType(), cp.GetType()) {
				c.yy.Errorf("%s parameter %d is %v not %v", c.Name, i, p.GetType(), cp.GetType())
			}
			params[p] = cp
		}
		remap := map[*Variable]string{}
		block.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
			lval, ok := n.(*LValue)
			if !ok {
				return true
			}
			v, ok := lval.Source.Node.(*Variable)
			if !ok {
				return true
			}
			p := params[v]
			if p == nil {
				return true
			}
			_, complex := p.(*Binop)

			switch t := lval.Parent().(type) {
			case *Call:
			case *If:
			case *Binop:
				if hasSideEffect(t) && remap[v] == "" {
					remap[v] = nextVar()
				}
			default:

				if complex && remap[v] == "" {
					remap[v] = nextVar()
				}
			}
			if false {
				switch p.(type) {
				case *Binop:
					if remap[v] == "" {
						remap[v] = nextVar()
					}
				}
			}

			return true
		})
		srcs := map[*Variable]*Source{}
		for k, v := range remap {
			_ = k.Name
			_ = v
			// We need to add a variable decleration for v and
			// assign it the value of p.  Future references to k
			// should be switched to v.
			vd := &VariableDecl{
				yy:    k.YY(),
				Type:  k.GetType(),
				Name:  v,
				Value: params[k],
			}
			if vd.yy.lex == nil {
				panic("nil lex")
			}
			src := block.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)
			srcs[k] = src
			vd.Source = src
			block.Statements = append([]Statement{&AStatement{
				yy:   vd.yy,
				Node: vd,
			}}, block.Statements...)
		}
		reparent(block)

		// After cloning we need to walk down the chain and
		// replace all of our expressions.  We probably have to
		// introduce temporary variables if a value is used
		// more than once.
		block.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
			e, ok := n.(*LValue)
			if !ok {
				return true
			}
			if e.Source.Node == nil {
				// This is likely the result of an undefined varible.
				return true
			}
			switch t := e.Source.Node.(type) {
			case *Variable:
				if p := params[t]; p != nil {
					if v := remap[t]; v != "" {
						e.Expr = &LValue{
							yy:     p.YY(),
							Type:   t.Type,
							Name:   v,
							Source: srcs[t],
						}
					} else {
						e.Expr = wrapExpr(p)
					}
				}
				reparent(e)
			case *VariableDecl:
			default:
				e.yy.Errorf("parameter is of wrong type: %T", t)
			}
			return true
		})

		var label string
		parent := c.Parent()

		// If we are not returning anything then we must be
		// a statment.
		if f.Return == 0 {
			as, ok := parent.(*AStatement)
			if !ok {
				c.yy.Errorf("using void function %s() as an expression", c.Name)
				return true
			}
			if len(f.Body.Statements) == 0 {
				as.Node = nil
				return true
			}
			if !ok {
				f.yy.Errorf("body for function %s() not a block?!", c.Name)
				return true
			}
			if Replace(as, block) {
				parent = as.Parent()
			} else {
				as.Node = block
			}

			block.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
				r, ok := n.(*Return)
				if !ok {
					return true
				}
				if len(chain) == 0 {
					r.yy.Errorf("Function has no body, just a return?")
					return true
				}
				if len(chain) > 1 {
					if label == "" {
						label = nextLabel()
						block.Statements = append(block.Statements, &Label{
							parent: r.parent,
							yy:     r.yy,
							Name:   label,
						})
					}
					if !Replace(r, &Jump{
						parent: r.parent,
						yy:     r.yy,
						Name:   label,
					}) {
						r.yy.Errorf("inline function %s() has an embedded return", c.Name)
					}
					return true
				}
				b, ok := chain[0].(*Block)
				if !ok {
					r.yy.Errorf("inline function %s() has a return @ %d %v", c.Name, len(chain), chain[0])
					return true
				}
				if b.Statements[len(b.Statements)-1] != r {
					r.yy.Errorf("return not at end of inline function %s()", c.Name)
					return true
				}
				if r.Expr == nil {
					b.Statements = b.Statements[:len(b.Statements)-1]
					return true
				}
				b.Statements[len(b.Statements)-1] = &AStatement{yy: n.YY(), Node: r.Expr}
				return true
			})
			return true
		}
		if len(block.Statements) != 1 {
			block.yy.Errorf("inline function %s() must be a single return statement", c.Name)
			return true
		}
		r, ok := block.Statements[0].(*Return)
		if !ok {
			block.yy.Errorf("inline function %s() must be a single return statement", c.Name)
			return true
		}
		switch t := parent.(type) {
		case *CompoundExpression:
			// Just replace the *Call in the compound statement to
			// our clone.
			t.Expr = r.Expr
		case *VariableDecl:
			t.Value = r.Expr
		case *Binop:
			switch n {
			case t.Right:
				t.Right = wrapExpr(r.Expr)
			case t.Left:
				t.Left = wrapExpr(r.Expr)
			default:
				t.yy.Errorf("could not find us in the binop")
			}
		case *AStatement:
			t.Node = r.Expr
		case *Call:
			for i, p := range t.Parameters {
				if p == n {
					t.Parameters[i] = r.Expr
					return true
				}
			}
			t.yy.Errorf("Could not find us in the parameters")
		case *If:
			t.Expr = r.Expr
		case *Return:
			t.Expr = r.Expr
		case *Prefix:
			t.Right = &CompoundExpression{
				yy:   r.yy,
				Expr: r.Expr,
			}
		case *Typecast:
			t.Value = r.Expr
		default:
			c.yy.Errorf("call to function %s() must be enclosed in ()'s (%T)", c.Name, parent)
		}
		return true
	})
}

// Sweep the script looking for any statements that can never be called.
// Only do this if we have states.
func (s *Script) Sweep() {
	defer s.bailOnFailure()
	// Clear out any previous results.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		n.YYp().reached = false
		return true
	})

	// Sweep each event handler
	if s.States != nil {
		for _, n := range s.States.States {
			if n.Events != nil {
				for _, n := range n.Events.Events {
					Sweep(n.Body)
				}
			}
		}
	}
	// Sweep default inits
	for _, n := range s.Inits[""] {
		Sweep(n.Block)
	}
	if s.Globals != nil {
		for _, n := range s.Globals.Globals {
			Sweep(n)
		}
	}

	// Now walk through looking for any statement in a block that has not
	// been reached.  If we find a statemet then we substitute in a
	// NoStatement.  This will be cleaned on the next optimization pass.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if f, ok := n.(*Function); ok {
			if f.Inlined {
				return false
			}
		}
		b, ok := n.(*Block)
		if !ok {
			return true
		}
		for i, st := range b.Statements {
			yy := st.YY()
			if !yy.reached {
				s.elide(st, "unreachable code")
				b.Statements[i] = &NoStatement{}
			}
		}
		return true
	})
}

func Sweep(n Node) {
	if n == nil {
		return
	}
	// Blocks can soometime be nil, I assume when they are being
	// elided from a cannot reach zone.  Don't panic on them.
	switch t := n.(type) {
	case *Call:
		if t == nil {
			return
		}
	case *Block:
		if t == nil {
			return
		}
	case Statement:
	default:
		// Only *Call and statements can be swept normally.
		return
	}
	// Don't loop from Jumps!
	if n.YYp().reached {
		return
	}
	if c, ok := n.(*Call); ok {
		n.YYp().reached = true
		for _, p := range c.Parameters {
			Sweep(p)
		}
		if c.Source != nil {
			Sweep(c.Source.Node)
		}
		return
	}
	n.YYp().reached = true

	switch t := n.(type) {
	case *Init:
		Sweep(t.Block)
	case *AStatement:
		SweepExpr(t.Node)
	case *VariableDecl:
		SweepExpr(t.Value)
	case *Function:
		if !t.Inlined {
			Sweep(t.Body)
		}
		if t.Inits != nil {
			for _, init := range t.Inits.Statements {
				Sweep(init)
			}
		}
	case *Block:
		SweepBlock(t, 0)
	case *Do:
		SweepExpr(t.Expr)
		Sweep(t.Body)
	case *For:
		SweepExpr(t.Expr1)
		SweepExpr(t.Expr2)
		SweepExpr(t.Expr3)
		Sweep(t.Body)
	case *If:
		SweepExpr(t.Expr)
		Sweep(t.Body)
		Sweep(t.Else)
	case *LStatement:
		SweepExpr(t.Node)
	case *While:
		SweepExpr(t.Expr)
		Sweep(t.Body)
	case *Jump:
		src := t.yy.Lookup(t.Name)
		if src == nil {
			return
		}
		src.Node.YYp().reached = true
		b, ok := src.Node.Parent().(*Block)
		if ok {
			for i, s := range b.Statements {
				if lbl, ok := s.(*Label); ok && lbl.Name == t.Name {
					SweepBlock(b, i)
					return
				}
			}
		}
		t.yy.Errorf("Unable to find jump target %s", t.Name)
	}
}

func SweepBlock(b *Block, start int) {
	for _, s := range b.Statements[start:] {
		Sweep(s)
		switch s.(type) {
		case *Break, *Jump, *SwitchState, *Return:
			return
		}
	}
}

func SweepExpr(n Node) {
	if _, ok := n.(Expression); !ok {
		return
	}
	if n.YYp().reached {
		return
	}
	n.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if c, ok := n.(*Call); ok {
			Sweep(c)
		}
		n.YYp().reached = true
		return true
	})
}
