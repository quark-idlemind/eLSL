package script

import "sort"

// ShrinkNames renames every user-defined identifier to the shortest available
// name, ordered by reference frequency so the most-used identifiers get the
// shortest names.  Enabled by #pragma shrink-names.
//
// Alphabet: a-z (26), A-Z (26), then two-character combinations aa-ZZ (2704).
// Names that collide with LSL keywords, type names, builtin functions,
// constants, or events are skipped.
//
// This pass must run LAST in the pipeline: it makes names unreadable and no
// subsequent pass should run after it.
func (s *Script) ShrinkNames() {
	defer s.TraceIn()()
	if !s.lexer.pragmas["shrink-names"] {
		return
	}

	forbidden := s.shrinkBuildForbidden()

	// --- Phase 1: collect unique Source objects to rename. ---
	// We use a pointer-keyed map to deduplicate: the same Source is reached
	// from its declaration (Variable/VariableDecl/Function) and from every
	// reference (LValue/Call) that points to it.
	srcs := map[*Source]struct{}{}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		// Labels: Jump nodes carry only a Name with no Source pointer, so we
		// cannot update the jump target -- labels keep their names.  The kept
		// name must then be off-limits to the generator: SL rejects a variable
		// that shares a label's name ("Name previously declared within scope"
		// for a local in the label's scope, "Name not defined within scope"
		// when the label shadows a global; in-world probes
		// sl_bench/verify-labelns-*.lsl, 2026-06-12).  A FUNCTION sharing a
		// label's name does compile in SL, but one generator hands out one
		// alphabet for every rename, so conservatively forbid label names for
		// all of them.
		if lbl, isLabel := n.(*Label); isLabel {
			forbidden[lbl.Name] = true
			return true
		}
		g, ok := n.(getSource)
		if !ok {
			return true
		}
		src := g.getSource()
		if src == nil || src.Name == "" {
			return true
		}
		// A source we are NOT going to rename keeps its original name, so that
		// name must be off-limits to the generator: otherwise a renamed
		// identifier can be handed a name an un-renamed one already uses,
		// producing two globals with one name (which SL rejects) that alias at
		// runtime.  $reference-protected sources are the live case (the name is
		// not otherwise in the forbidden set); add every skipped name here.
		// forbidden is shared by reference with the shrinkGen below, and all
		// names are generated only after this Phase-1 walk completes, so the
		// order in which skips are recorded does not matter.
		if forbidden[src.Name] || src.Referenced {
			forbidden[src.Name] = true
			return true
		}
		// Defensive guard: event handler Function entries must not be renamed.
		if f, isFunc := n.(*Function); isFunc && f.Event {
			forbidden[src.Name] = true
			return true
		}
		srcs[src] = struct{}{}
		return true
	})

	// Collect non-default state names and count SwitchState references.
	stateFreq := map[string]int{}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *State:
			if t.Name != "default" {
				if _, seen := stateFreq[t.Name]; !seen {
					stateFreq[t.Name] = 0
				}
			}
		case *SwitchState:
			if t.Name != "default" {
				stateFreq[t.Name]++
			}
		}
		return true
	})

	// --- Phase 2: sort sources by (Read+Write) descending, name ascending. ---
	// Collect keys first, sort by Uid for a deterministic base order, then
	// apply a stable frequency sort so ties preserve that base order.
	srcList := make([]*Source, 0, len(srcs))
	for src := range srcs {
		srcList = append(srcList, src)
	}
	sort.Slice(srcList, func(i, j int) bool {
		ui, uj := srcList[i].Uid, srcList[j].Uid
		if ui.Scope != uj.Scope {
			return ui.Scope < uj.Scope
		}
		if ui.Name != uj.Name {
			return ui.Name < uj.Name
		}
		return !ui.Param && uj.Param
	})
	sort.SliceStable(srcList, func(i, j int) bool {
		fi := srcList[i].Read + srcList[i].Write
		fj := srcList[j].Read + srcList[j].Write
		if fi != fj {
			return fi > fj
		}
		return srcList[i].Name < srcList[j].Name
	})

	stateNames := make([]string, 0, len(stateFreq))
	for name := range stateFreq {
		stateNames = append(stateNames, name)
	}
	sort.Strings(stateNames)
	sort.SliceStable(stateNames, func(i, j int) bool {
		ci, cj := stateFreq[stateNames[i]], stateFreq[stateNames[j]]
		if ci != cj {
			return ci > cj
		}
		return stateNames[i] < stateNames[j]
	})

	// --- Phase 3: assign short names from the alphabet. ---
	gen := &shrinkGen{forbidden: forbidden}

	uidToName := make(map[UniqueID]string, len(srcList))
	for _, src := range srcList {
		uidToName[src.Uid] = gen.next()
	}

	stateToName := make(map[string]string, len(stateNames))
	for _, sn := range stateNames {
		stateToName[sn] = gen.next()
	}

	// --- Phase 4: patch the AST. ---
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Variable:
			if t.Source != nil {
				if nn, ok := uidToName[t.Source.Uid]; ok {
					t.Name = nn
					t.Source.Name = nn
				}
			}
		case *VariableDecl:
			if t.Source != nil {
				if nn, ok := uidToName[t.Source.Uid]; ok {
					t.Name = nn
					t.Source.Name = nn
				}
			}
		case *LValue:
			if t.Source != nil {
				if nn, ok := uidToName[t.Source.Uid]; ok {
					t.Name = nn
				}
			}
		case *Function:
			if t.Source != nil {
				if nn, ok := uidToName[t.Source.Uid]; ok {
					t.Name = nn
					t.Source.Name = nn
				}
			}
		case *Call:
			if t.Source != nil {
				if nn, ok := uidToName[t.Source.Uid]; ok {
					t.Name = nn
				}
			}
		case *State:
			if t.Name != "default" {
				if nn, ok := stateToName[t.Name]; ok {
					t.Name = nn
				}
			}
		case *SwitchState:
			if t.Name != "default" {
				if nn, ok := stateToName[t.Name]; ok {
					t.Name = nn
				}
			}
		}
		return true
	})
}

// shrinkBuildForbidden returns a set of names that must never be used as
// generated short identifiers.
func (s *Script) shrinkBuildForbidden() map[string]bool {
	forbidden := map[string]bool{"default": true}

	// LSL keywords and type names from the lexer identifier table.  Skip
	// lslparse-extension names (prefix '$') since our alphabet never generates
	// those characters.
	for name := range identifiers {
		if len(name) > 0 && name[0] != '$' {
			forbidden[name] = true
		}
	}

	// Builtin functions, events, and constants from the definitions file.
	if s.lexer.definitions != nil {
		for name := range s.lexer.definitions.Functions {
			forbidden[name] = true
		}
		for name := range s.lexer.definitions.Events {
			forbidden[name] = true
		}
		for name := range s.lexer.definitions.Constants {
			forbidden[name] = true
		}
	}

	// Internal lslparse constants (NULL, SEPARATOR, ...).
	for name := range builtinConstants {
		forbidden[name] = true
	}

	return forbidden
}

// shrinkGen generates names from the alphabet sequence, skipping forbidden ones.
type shrinkGen struct {
	forbidden map[string]bool
	idx       int
}

func (g *shrinkGen) next() string {
	for {
		name := shrinkIdxToName(g.idx)
		g.idx++
		if !g.forbidden[name] {
			return name
		}
	}
}

// shrinkAlphabet defines the character pool: lowercase then uppercase.
const shrinkAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// shrinkIdxToName maps an index to its name in the sequence:
//
//	0-25   -> a-z
//	26-51  -> A-Z
//	52-103 -> aa, ab, ..., aZ
//	...
func shrinkIdxToName(idx int) string {
	n := len(shrinkAlphabet)
	if idx < n {
		return string(shrinkAlphabet[idx])
	}
	idx -= n
	return string([]byte{shrinkAlphabet[idx/n], shrinkAlphabet[idx%n]})
}
