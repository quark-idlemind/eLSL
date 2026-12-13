package script

import (
	"fmt"
	"math"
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

// collectScriptNames returns every identifier name declared or referenced
// anywhere in s (globals, functions, parameters, locals, constants, labels,
// states), so synthesized names cannot collide with or be captured by any
// existing binding in the script.
func collectScriptNames(s *Script) map[string]bool {
	names := map[string]bool{}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *VariableDecl:
			names[t.Name] = true
		case *Variable:
			names[t.Name] = true
		case *Function:
			names[t.Name] = true
		case *Const:
			names[t.Name] = true
		case *LValue:
			names[t.Name] = true
		case *Call:
			names[t.Name] = true
		case *Label:
			names[t.Name] = true
		case *State:
			names[t.Name] = true
		}
		return true
	})
	return names
}

// Thresholds for hoisting repeated constants to global variables.
// These are based on measured bytecode costs:
//
//	global integer declaration w/assignment: 26 bytes
//	global integer declaration w/o assignment: 22 bytes
//	global float declaration w/assignment:   40 bytes
//	global float declaration w/o assignment:   30 bytes
//	global vector declaration w/assignment:  68 bytes (saves 24-27 bytes/use)
//	global rotation decl w/assignment:       84 bytes (saves 36 bytes/use)
//	integer variable ref saves:  0 bytes vs positive integer constant
//	integer variable ref saves:  0 bytes vs negative integer constant
//	float variable ref saves:    3 bytes vs positive float constant
//	float variable ref saves:    4 bytes vs negative float constant
const (
	hoistPositiveFloatThreshold = 14 // hoist float constant if used this many times or more
	hoistNegativeFloatThreshold = 11 // hoist float constant if used this many times or more
	hoistVectorThreshold        = 4  // hoist vector constant if used this many times or more
	hoistQuatThreshold          = 3  // hoist quaternion constant if used this many times or more
)

type hoistVecKey struct {
	x, y, z uint64
}

type hoistQuatKey struct {
	x, y, z, s uint64
}

// hoistNumVal extracts a finite float64 from a constant numeric expression
// (FloatConstant or IntConstant, unwrapping parens).  Negative zero (-0.0)
// is rejected because emitting it requires a `(float)-0.0` cast that SL's
// global initializer grammar rejects.
func hoistNumVal(e Expression) (float64, bool) {
	if e == nil {
		return 0, false
	}
	switch t := unwrapExpr(e).(type) {
	case *FloatConstant:
		if math.IsNaN(t.Val) || math.IsInf(t.Val, 0) || (t.Val == 0 && math.Signbit(t.Val)) {
			return 0, false
		}
		return t.Val, true
	case *IntConstant:
		return float64(t.Val), true
	}
	return 0, false
}

// hoistCompExpr builds the canonical component literal for a hoisted vector or
// quaternion global initializer, matching Rewrite's int-component shortening
// so re-compilation is byte-for-byte idempotent.
func hoistCompExpr(yy yySymType, v float64) Expression {
	if iv := int32(v); float64(iv) == v && !math.Signbit(v) || (float64(iv) == v && v != 0) {
		return &IntConstant{yy: yy, Val: iv}
	}
	return &FloatConstant{yy: yy, Val: v}
}

func extractVecKey(v *Vector) (hoistVecKey, [3]float64, bool) {
	x, okX := hoistNumVal(v.X)
	y, okY := hoistNumVal(v.Y)
	z, okZ := hoistNumVal(v.Z)
	if !okX || !okY || !okZ {
		return hoistVecKey{}, [3]float64{}, false
	}
	k := hoistVecKey{math.Float64bits(x), math.Float64bits(y), math.Float64bits(z)}
	return k, [3]float64{x, y, z}, true
}

func extractQuatKey(q *Quaternion) (hoistQuatKey, [4]float64, bool) {
	x, okX := hoistNumVal(q.X)
	y, okY := hoistNumVal(q.Y)
	z, okZ := hoistNumVal(q.Z)
	s, okS := hoistNumVal(q.S)
	if !okX || !okY || !okZ || !okS {
		return hoistQuatKey{}, [4]float64{}, false
	}
	k := hoistQuatKey{math.Float64bits(x), math.Float64bits(y), math.Float64bits(z), math.Float64bits(s)}
	return k, [4]float64{x, y, z, s}, true
}

// HoistConstants is a final optimization pass that promotes frequently-used
// float, vector, and quaternion constants to global variables.  It runs after
// all other optimization loops have converged so that constants already
// consolidated by earlier passes (e.g. read-only globals folded into constants)
// are visible.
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
	if s.Globals == nil {
		return
	}

	// --- Phase 1: count occurrences of each constant ---
	// Key by IEEE-754 bit pattern so +0.0 and -0.0 stay distinct (Go map
	// equality treats +0.0 == -0.0, which merged them and flipped the sign).

	floatCount := map[uint64]int{}
	vecCount := map[hoistVecKey]int{}
	vecVals := map[hoistVecKey][3]float64{}
	quatCount := map[hoistQuatKey]int{}
	quatVals := map[hoistQuatKey][4]float64{}

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		// Skip Const definitions, components inside vector/rotation literals,
		// and global variable initializers.
		if skipForHoist(chain, nil) {
			return false
		}
		switch t := n.(type) {
		case *FloatConstant:
			if math.IsNaN(t.Val) || math.IsInf(t.Val, 0) {
				return true
			}
			floatCount[math.Float64bits(t.Val)]++
		case *Vector:
			if k, vals, ok := extractVecKey(t); ok {
				vecCount[k]++
				vecVals[k] = vals
			}
		case *Quaternion:
			if k, vals, ok := extractQuatKey(t); ok {
				quatCount[k]++
				quatVals[k] = vals
			}
		}
		return true
	})

	// --- Phase 2: decide which constants to hoist ---

	type hoistedConst struct {
		name     string
		typ      KeyWord
		floatVal float64
		bits     uint64
		vecKey   hoistVecKey
		vecVal   [3]float64
		quatKey  hoistQuatKey
		quatVal  [4]float64
	}

	var candidates []hoistedConst
	replacer := strings.NewReplacer("-", "m", ".", "p", "+", "")
	for bits, cnt := range floatCount {
		val := math.Float64frombits(bits)
		neg := math.Signbit(val)
		if !neg && cnt < hoistPositiveFloatThreshold {
			continue
		}
		if neg && cnt < hoistNegativeFloatThreshold {
			continue
		}
		// Mangle %g into a valid identifier: replace '-' with 'm', '.' with 'p', drop '+'.
		mangled := replacer.Replace(fmt.Sprintf("%g", val))
		candidates = append(candidates, hoistedConst{
			name:     "_K_" + mangled,
			typ:      FLOAT,
			floatVal: val,
			bits:     bits,
		})
	}
	for k, cnt := range vecCount {
		if cnt < hoistVectorThreshold {
			continue
		}
		vals := vecVals[k]
		mangled := replacer.Replace(fmt.Sprintf("%g_%g_%g", vals[0], vals[1], vals[2]))
		candidates = append(candidates, hoistedConst{
			name:   "_K_v_" + mangled,
			typ:    VECTOR,
			vecKey: k,
			vecVal: vals,
		})
	}
	for k, cnt := range quatCount {
		if cnt < hoistQuatThreshold {
			continue
		}
		vals := quatVals[k]
		mangled := replacer.Replace(fmt.Sprintf("%g_%g_%g_%g", vals[0], vals[1], vals[2], vals[3]))
		candidates = append(candidates, hoistedConst{
			name:    "_K_q_" + mangled,
			typ:     QUATERNION,
			quatKey: k,
			quatVal: vals,
		})
	}

	if len(candidates) == 0 {
		return
	}

	// Sort deterministically before resolving collisions so suffix numbering
	// and global declaration order do not depend on Go map iteration order.
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].name != candidates[j].name {
			return candidates[i].name < candidates[j].name
		}
		if candidates[i].typ != candidates[j].typ {
			return candidates[i].typ < candidates[j].typ
		}
		switch candidates[i].typ {
		case FLOAT:
			return candidates[i].bits < candidates[j].bits
		case VECTOR:
			a, b := candidates[i].vecKey, candidates[j].vecKey
			if a.x != b.x {
				return a.x < b.x
			}
			if a.y != b.y {
				return a.y < b.y
			}
			return a.z < b.z
		case QUATERNION:
			a, b := candidates[i].quatKey, candidates[j].quatKey
			if a.x != b.x {
				return a.x < b.x
			}
			if a.y != b.y {
				return a.y < b.y
			}
			if a.z != b.z {
				return a.z < b.z
			}
			return a.s < b.s
		}
		return false
	})

	usedNames := collectScriptNames(s)
	floatToName := map[uint64]string{}
	vecToName := map[hoistVecKey]string{}
	quatToName := map[hoistQuatKey]string{}
	hoisted := make([]hoistedConst, 0, len(candidates))
	for _, h := range candidates {
		name := h.name
		if usedNames[name] || s.yy.Lookup(name) != nil {
			for n := 1; ; n++ {
				cand := fmt.Sprintf("%s_%d", h.name, n)
				if !usedNames[cand] && s.yy.Lookup(cand) == nil {
					name = cand
					break
				}
			}
		}
		usedNames[name] = true
		h.name = name
		switch h.typ {
		case FLOAT:
			floatToName[h.bits] = name
		case VECTOR:
			vecToName[h.vecKey] = name
		case QUATERNION:
			quatToName[h.quatKey] = name
		}
		hoisted = append(hoisted, h)
	}

	// --- Phase 3: create global declarations and register in scope ---

	yy := s.yy
	newGlobals := make([]Node, 0, len(hoisted))
	newDecls := map[*VariableDecl]bool{}
	for _, h := range hoisted {
		var value Expression
		switch h.typ {
		case FLOAT:
			value = &FloatConstant{yy: yy, Val: h.floatVal}
		case VECTOR:
			value = &Vector{
				yy: yy,
				X:  hoistCompExpr(yy, h.vecVal[0]),
				Y:  hoistCompExpr(yy, h.vecVal[1]),
				Z:  hoistCompExpr(yy, h.vecVal[2]),
			}
		case QUATERNION:
			value = &Quaternion{
				yy: yy,
				X:  hoistCompExpr(yy, h.quatVal[0]),
				Y:  hoistCompExpr(yy, h.quatVal[1]),
				Z:  hoistCompExpr(yy, h.quatVal[2]),
				S:  hoistCompExpr(yy, h.quatVal[3]),
			}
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
		// Skip Const definitions, components inside vector/rotation literals,
		// and the initializers of our newly-created globals.
		if skipForHoist(chain, newDecls) {
			return false
		}
		switch t := n.(type) {
		case *FloatConstant:
			if name, ok := floatToName[math.Float64bits(t.Val)]; ok {
				src := yy.Lookup(name)
				hoistReplace(t, &LValue{yy: yy, Type: FLOAT, Name: name, Source: src}, chain)
			}
		case *Vector:
			if k, _, ok := extractVecKey(t); ok {
				if name, ok2 := vecToName[k]; ok2 {
					src := yy.Lookup(name)
					hoistReplace(t, &LValue{yy: yy, Type: VECTOR, Name: name, Source: src}, chain)
					return false
				}
			}
		case *Quaternion:
			if k, _, ok := extractQuatKey(t); ok {
				if name, ok2 := quatToName[k]; ok2 {
					src := yy.Lookup(name)
					hoistReplace(t, &LValue{yy: yy, Type: QUATERNION, Name: name, Source: src}, chain)
					return false
				}
			}
		}
		return true
	})
}
