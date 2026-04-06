package script

import (
	"fmt"
	"sort"
	"strings"
)

// hoistReplace performs the replacement for the hoist pass using the walk's
// chain to find the true structural parent rather than the node's potentially-
// stale parent field.  When the same constant node appears at multiple
// positions in the tree (e.g. because two separate sub-trees share the same
// pointer), t.Parent() may point to the wrong ancestor; the chain always
// reflects the actual traversal path.
func hoistReplace(t, newNode Node, chain []Node) {
	if len(chain) == 0 {
		return
	}
	directParent := chain[len(chain)-1]
	Inherit(t, newNode)
	newNode.SetParent(directParent)
	directParent.Replace(t, newNode)
	reparent(directParent)
}

// Thresholds for hoisting repeated constants to global variables.
// These are based on measured bytecode costs:
//
//	global integer declaration: ~22 bytes
//	global float declaration:   ~30 bytes
//	integer variable ref saves:  4 bytes vs integer constant
//	float variable ref saves:    8 bytes vs float constant
//
// Break-even: integer at 22/4 = 5.5 (hoist at >= 6 uses)
//
//	float   at 30/8 = 3.75 (hoist at >= 4 uses)
const (
	hoistIntThreshold   = 6 // hoist integer constant if used this many times or more
	hoistFloatThreshold = 4 // hoist float constant if used this many times or more
)

// HoistConstants is a final optimization pass that promotes frequently-used
// integer and float constants to global variables.  It runs after all other
// optimization loops have converged so that constants already consolidated by
// earlier passes (e.g. read-only globals folded into constants) are visible.
// skipForHoist returns true if a node in the parent chain means the current
// node must not be counted or replaced during hoisting.
func skipForHoist(chain []Node, newDecls map[*VariableDecl]bool) bool {
	for _, p := range chain {
		switch v := p.(type) {
		case *Const:
			return true
		case *Vector:
			return true
		case *Quaternion:
			return true
		case *VariableDecl:
			if newDecls != nil && newDecls[v] {
				return true
			}
			// Global variable initializers must be constants; skip them so we
			// neither count nor replace their values.
			if _, ok := v.Parent().(*GlobalList); ok {
				return true
			}
		}
	}
	return false
}

func (s *Script) HoistConstants() {
	if !s.lexer.pragmas["hoist"] {
		return
	}
	defer s.TraceIn()()
	defer s.bailOnFailure()

	// --- Phase 1: count occurrences of each constant ---

	intCount := map[int32]int{}
	floatCount := map[float64]int{}

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		// Skip Const definitions, vector/rotation literals -- their component
		// values must stay as literals.
		if skipForHoist(chain, nil) {
			return false
		}
		switch t := n.(type) {
		case *IntConstant:
			intCount[t.Val]++
		case *FloatConstant:
			floatCount[t.Val]++
		}
		return true
	})

	// --- Phase 2: decide which constants to hoist ---

	type hoistedConst struct {
		name     string
		typ      KeyWord
		intVal   int32
		floatVal float64
	}

	var hoisted []hoistedConst
	intToName := map[int32]string{}
	floatToName := map[float64]string{}

	for val, cnt := range intCount {
		if cnt >= hoistIntThreshold {
			name := fmt.Sprintf("_K_%d", uint32(val))
			intToName[val] = name
			hoisted = append(hoisted, hoistedConst{name: name, typ: INTEGER, intVal: val})
		}
	}
	for val, cnt := range floatCount {
		if cnt >= hoistFloatThreshold {
			// Mangle %g into a valid identifier: replace '-' with 'm', '.' with 'p', drop '+'.
			s := strings.NewReplacer("-", "m", ".", "p", "+", "").Replace(fmt.Sprintf("%g", val))
			name := "_K_" + s
			floatToName[val] = name
			hoisted = append(hoisted, hoistedConst{name: name, typ: FLOAT, floatVal: val})
		}
	}

	if len(hoisted) == 0 {
		return
	}

	sort.Slice(hoisted, func(i, j int) bool {
		return hoisted[i].name < hoisted[j].name
	})

	// --- Phase 3: create global declarations and register in scope ---

	yy := s.yy
	newGlobals := make([]Node, 0, len(hoisted))
	newDecls := map[*VariableDecl]bool{}
	for _, h := range hoisted {
		var value Expression
		switch h.typ {
		case INTEGER:
			value = &IntConstant{yy: yy, Val: h.intVal}
		case FLOAT:
			value = &FloatConstant{yy: yy, Val: h.floatVal}
		}
		decl := &VariableDecl{
			yy:    yy,
			Type:  h.typ,
			Name:  h.name,
			Value: value,
		}
		yy.addIdentifier(h.typ, h.name, decl)
		newGlobals = append(newGlobals, decl)
		newDecls[decl] = true
	}

	// Prepend new globals so they appear before any code that uses them.
	s.Globals.Globals = append(newGlobals, s.Globals.Globals...)
	s.changed = true

	// Reparent so the new nodes have proper parents before Phase 4 walks them.
	reparent(s)

	// --- Phase 4: replace matching constants with variable references ---

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		// Skip Const definitions, vector/rotation literals, and the
		// initializers of our newly-created globals.
		if skipForHoist(chain, newDecls) {
			return false
		}
		switch t := n.(type) {
		case *IntConstant:
			if name, ok := intToName[t.Val]; ok {
				src := yy.Lookup(name)
				hoistReplace(t, &LValue{yy: yy, Type: INTEGER, Name: name, Source: src}, chain)
			}
		case *FloatConstant:
			if name, ok := floatToName[t.Val]; ok {
				src := yy.Lookup(name)
				hoistReplace(t, &LValue{yy: yy, Type: FLOAT, Name: name, Source: src}, chain)
			}
		}
		return true
	})

	reparent(s)
}
