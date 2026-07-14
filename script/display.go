package script

import (
	"fmt"
	"sort"
	"strings"
)

// emitName spells an identifier for emitted LSL output.  A stencil member is
// stored under its dotted identifier (Magic.Chan), which is not spellable in
// LSL; the emitter respells the dot as "__" (Magic__Chan).  This is a pure
// output-time respelling applied after every pass -- under shrink-names /
// obfuscate the member has already been renamed and the mangle never
// appears.  The mangled form is never a declared identifier (the symbol
// table only holds the dotted name), so a user identifier that happens to
// spell Magic__Chan is NOT detected as a conflict: the emitted script would
// fail to compile in SL with a duplicate-identifier error (a documented
// hazard of "__" in user identifiers; see Documentation/Stencil-Design.md
// section 5).  Diagnostics and provenance always use the dotted form.
func emitName(name string) string {
	if strings.IndexByte(name, '.') < 0 {
		return name
	}
	return strings.ReplaceAll(name, ".", "__")
}

func (s *Script) Obfuscate() {
	rm := s.yy.lex.renameMap
	i := 0
	getName := func(name string) string {
		if strings.HasPrefix(name, "ll") {
			return name
		}
		v := rm[name]
		if v == "" {
			i++
			v = fmt.Sprintf("_%d", i)
			rm[name] = v
			rm[v] = v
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
			// A vector/rotation component accessor (the x/y/z/s on the right of
			// a '.') is a fixed keyword, not a renamable identifier -- renaming
			// it emits invalid code like "v._3".
			if t.isField() {
				break
			}
			t.Name = getName(t.Name)
			if t.Source != nil {
				t.Source.Name = t.Name
			}
		}
		return true
	})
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
		n1e := strings.Contains(n1, "-")
		n2e := strings.Contains(n2, "-")
		if n1e == n2e {
			return n1 < n2
		}
		if n1e {
			return true
		}
		return false
	})

	fmt.Fprintf(s.lexer.output, `
// Call Tree
//
`)
	for _, caller := range names {
		funcs := calls[caller]
		sort.Strings(funcs)
		fmt.Fprintf(s.lexer.output, "//   %s\n", caller)
		for _, f := range funcs {
			fmt.Fprintf(s.lexer.output, "//     %s\n", f)
		}
	}
	fmt.Fprintf(s.lexer.output, `//

`)
}

func inList(s string, list []string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
