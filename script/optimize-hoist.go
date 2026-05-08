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
//	global integer declaration w/assignment: 26 bytes
//	global integer declaration w/o assignment: 22 bytes
//	global float declaration w/assignment:   40 bytes
//	global float declaration w/o assignment:   30 bytes
//	integer variable ref saves:  0 bytes vs positive integer constant
//	integer variable ref saves:  0 bytes vs negative integer constant
//	float variable ref saves:    3 bytes vs positive float constant
//	float variable ref saves:    4 bytes vs negative float constant
const (
	hoistPositiveFloatThreshold = 14 // hoist float constant if used this many times or more
	hoistNegativeFloatThreshold = 11 // hoist float constant if used this many times or more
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

	floatCount := map[float64]int{}

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		// Skip Const definitions, vector/rotation literals -- their component
		// values must stay as literals.
		if skipForHoist(chain, nil) {
			return false
		}
		switch t := n.(type) {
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
	floatToName := map[float64]string{}

	for val, cnt := range floatCount {
		if val >= 0 && cnt < hoistPositiveFloatThreshold {
			continue
		}
		if val < 0 && cnt < hoistNegativeFloatThreshold {
			continue
		}
		// Mangle %g into a valid identifier: replace '-' with 'm', '.' with 'p', drop '+'.
		s := strings.NewReplacer("-", "m", ".", "p", "+", "").Replace(fmt.Sprintf("%g", val))
		name := "_K_" + s
		floatToName[val] = name
		hoisted = append(hoisted, hoistedConst{name: name, typ: FLOAT, floatVal: val})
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

	// Reparent only the globals list so Phase 4 sees current parents on
	// the freshly-prepended decls; the rest of the tree was untouched.
	reparent(s.Globals)

	// --- Phase 4: replace matching constants with variable references ---

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		// Skip Const definitions, vector/rotation literals, and the
		// initializers of our newly-created globals.
		if skipForHoist(chain, newDecls) {
			return false
		}
		switch t := n.(type) {
		case *FloatConstant:
			if name, ok := floatToName[t.Val]; ok {
				src := yy.Lookup(name)
				hoistReplace(t, &LValue{yy: yy, Type: FLOAT, Name: name, Source: src}, chain)
			}
		}
		return true
	})
}
