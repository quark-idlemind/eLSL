package script

import "sort"

// ShrinkNames renames every user-defined identifier to the shortest available
// name, minimizing Mono PE #Strings metadata and LSL source size.  Enabled by
// #pragma shrink-names.
//
// Mono metadata cost (verified in SL via slbench, 2026-12-12):
//   - Non-default state name: 2 bytes per char PER event handler in that
//     state, plus 2 per char once if a state change targets it.
//   - Global variable name, function name: 1 byte per char (+ NUL) each.
//   - Parameter name: 1 byte per char (+ NUL) per DISTINCT name across the
//     script -- Mono's #Strings heap deduplicates identical parameter names
//     across functions and event handlers.
//   - Local variable name: 0 bytes in compiled Mono bytecode.
//
// Therefore:
//  1. Parameters in different functions/events share a single pool of short
//     names (paramSlot[0], paramSlot[1], ...) disjoint from globals, functions,
//     states, labels, and forbidden names.  No parameter can shadow a global or
//     function or collide with another parameter of the same callable, while
//     every repeated parameter across callables collapses to one #Strings entry
//     (-2 to -3 bytes per deduplicated parameter).
//  2. Local variables in different functions/events likewise share a disjoint
//     local pool (localSlot[0], ...), allocated strictly AFTER all
//     metadata-bearing symbols so 0-cost locals never push a state, global,
//     function, or parameter into a 2-character name.
//  3. When metadata-bearing symbols exceed the available 1-character supply,
//     states (weight = 2 per event handler, +2 if targeted, bytes/char) are
//     prioritized ahead of 1-byte/char symbols.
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

	// --- Phase 1: collect unique Source objects, ownership, and states. ---
	// We use a pointer-keyed map to deduplicate: the same Source is reached
	// from its declaration (Variable/VariableDecl/Function) and from every
	// reference (LValue/Call) that points to it.
	srcs := map[*Source]struct{}{}
	paramOwner := map[*Source]Node{}
	localDeclOwner := map[*Source]Node{}
	stateFreq := map[string]int{}
	stateEvents := map[string]int{}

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

		switch t := n.(type) {
		case *Function:
			for _, p := range t.Parameters {
				if p != nil && p.Source != nil {
					paramOwner[p.Source] = t
				}
			}
		case *Event:
			for _, p := range t.Parameters {
				if p != nil && p.Source != nil {
					paramOwner[p.Source] = t
				}
			}
		case *Variable:
			if t.Source != nil {
				if owner := shrinkEnclosingCallable(chain); owner != nil {
					localDeclOwner[t.Source] = owner
				}
			}
		case *VariableDecl:
			if t.Source != nil {
				if owner := shrinkEnclosingCallable(chain); owner != nil {
					localDeclOwner[t.Source] = owner
				}
			}
		case *State:
			if t.Name != "default" {
				if _, seen := stateFreq[t.Name]; !seen {
					stateFreq[t.Name] = 0
				}
				evCount := 0
				if t.Events != nil {
					for _, ev := range t.Events.Events {
						if ev != nil && !ev.ElidesToNothing() {
							evCount++
						}
					}
				}
				if evCount < 1 {
					evCount = 1
				}
				stateEvents[t.Name] = evCount
			}
		case *SwitchState:
			if t.Name != "default" {
				stateFreq[t.Name]++
			}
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
		srcs[src] = struct{}{}
		return true
	})

	// --- Phase 2: bucket sources into globals/functions, shared param slots,
	// and shared local slots, all deterministically ordered. ---
	var globalSrcs []*Source
	paramsByCallable := map[Node][]*Source{}
	localsByCallable := map[Node][]*Source{}

	for src := range srcs {
		if owner, ok := paramOwner[src]; ok {
			paramsByCallable[owner] = append(paramsByCallable[owner], src)
		} else if owner, ok := localDeclOwner[src]; ok {
			localsByCallable[owner] = append(localsByCallable[owner], src)
		} else {
			globalSrcs = append(globalSrcs, src)
		}
	}

	sortShrinkSources(globalSrcs)

	paramSlots := buildShrinkSlots(paramsByCallable)
	localSlots := buildShrinkSlots(localsByCallable)

	// Name order is the base order the frequency sort below is stable against,
	// so it decides which of two equally used states gets the shorter name.
	stateNames := sortedKeys(stateFreq)
	sort.SliceStable(stateNames, func(i, j int) bool {
		ci, cj := stateFreq[stateNames[i]], stateFreq[stateNames[j]]
		if ci != cj {
			return ci > cj
		}
		return stateNames[i] < stateNames[j]
	})

	// --- Phase 3: assign short names from the alphabet. ---
	gen := &shrinkGen{forbidden: forbidden}
	uidToName := make(map[UniqueID]string, len(srcs))
	stateToName := make(map[string]string, len(stateNames))

	// Count available 1-char names (not forbidden).
	avail1 := 0
	for i := 0; i < len(shrinkAlphabet); i++ {
		if !forbidden[shrinkAlphabet[i:i+1]] {
			avail1++
		}
	}

	type shrinkMetaKind int
	const (
		shrinkMetaGlobal shrinkMetaKind = iota
		shrinkMetaParam
		shrinkMetaState
	)
	type shrinkMetaItem struct {
		kind    shrinkMetaKind
		weight  int    // Mono #Strings bytes saved per char shortened
		freq    int    // Read+Write (or stateFreq) for source-size ordering
		name    string // deterministic tie-breaker
		src     *Source
		slotIdx int
	}

	totalMeta := len(globalSrcs) + len(paramSlots) + len(stateNames)
	if totalMeta <= avail1 {
		// Every metadata-bearing symbol fits in 1 character.  Assign
		// globals/functions/param-slots by frequency, then states by
		// transition count (matching historical order on small scripts),
		// and finally 0-cost local slots last.
		items := make([]shrinkMetaItem, 0, len(globalSrcs)+len(paramSlots))
		for _, src := range globalSrcs {
			items = append(items, shrinkMetaItem{
				kind:   shrinkMetaGlobal,
				weight: 1,
				freq:   src.Read + src.Write,
				name:   src.Name,
				src:    src,
			})
		}
		for k, slot := range paramSlots {
			items = append(items, shrinkMetaItem{
				kind:    shrinkMetaParam,
				weight:  1,
				freq:    slot.freq,
				name:    slot.minName,
				slotIdx: k,
			})
		}
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].freq != items[j].freq {
				return items[i].freq > items[j].freq
			}
			return items[i].name < items[j].name
		})
		for _, it := range items {
			name := gen.next()
			if it.kind == shrinkMetaGlobal {
				uidToName[it.src.Uid] = name
			} else {
				for _, src := range paramSlots[it.slotIdx].srcs {
					uidToName[src.Uid] = name
				}
			}
		}
		for _, sn := range stateNames {
			stateToName[sn] = gen.next()
		}
	} else {
		// Metadata symbols exceed the 1-char supply: rank by bytes/char
		// weight descending (states pay 2 bytes/char per handler),
		// then frequency descending, then name ascending.
		items := make([]shrinkMetaItem, 0, totalMeta)
		for _, sn := range stateNames {
			// Measured in SL (2026-12-12): a state name costs 2 bytes a
			// character per event handler, plus 2 a character once if any
			// state change targets it.
			w := 2 * stateEvents[sn]
			if stateFreq[sn] > 0 {
				w += 2
			}
			items = append(items, shrinkMetaItem{
				kind:   shrinkMetaState,
				weight: w,
				freq:   stateFreq[sn],
				name:   sn,
			})
		}
		for _, src := range globalSrcs {
			items = append(items, shrinkMetaItem{
				kind:   shrinkMetaGlobal,
				weight: 1,
				freq:   src.Read + src.Write,
				name:   src.Name,
				src:    src,
			})
		}
		for k, slot := range paramSlots {
			items = append(items, shrinkMetaItem{
				kind:    shrinkMetaParam,
				weight:  1,
				freq:    slot.freq,
				name:    slot.minName,
				slotIdx: k,
			})
		}
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].weight != items[j].weight {
				return items[i].weight > items[j].weight
			}
			if items[i].freq != items[j].freq {
				return items[i].freq > items[j].freq
			}
			return items[i].name < items[j].name
		})
		for _, it := range items {
			name := gen.next()
			switch it.kind {
			case shrinkMetaState:
				stateToName[it.name] = name
			case shrinkMetaGlobal:
				uidToName[it.src.Uid] = name
			case shrinkMetaParam:
				for _, src := range paramSlots[it.slotIdx].srcs {
					uidToName[src.Uid] = name
				}
			}
		}
	}

	// Assign 0-cost local variable slots strictly after all metadata symbols.
	sort.SliceStable(localSlots, func(i, j int) bool {
		if localSlots[i].freq != localSlots[j].freq {
			return localSlots[i].freq > localSlots[j].freq
		}
		return localSlots[i].minName < localSlots[j].minName
	})
	for _, slot := range localSlots {
		name := gen.next()
		for _, src := range slot.srcs {
			uidToName[src.Uid] = name
		}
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
	// elslc-extension names (prefix '$') since our alphabet never generates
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

	// Internal elslc constants (SEPARATOR, ...).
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

// shrinkIdxToName maps an index to its name in the bijective base-52 sequence:
//
//	0-25    -> a-z
//	26-51   -> A-Z
//	52-103  -> aa, ab, ..., aZ
//	2756-... -> aaa, aab, ...
func shrinkIdxToName(idx int) string {
	n := len(shrinkAlphabet)
	var buf []byte
	for {
		buf = append(buf, shrinkAlphabet[idx%n])
		if idx < n {
			break
		}
		idx = idx/n - 1
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}

// shrinkEnclosingCallable returns the enclosing *Function or *Event in chain,
// or nil if the node is at global scope.
func shrinkEnclosingCallable(chain []Node) Node {
	for i := len(chain) - 1; i >= 0; i-- {
		switch chain[i].(type) {
		case *Function, *Event:
			return chain[i]
		}
	}
	return nil
}

// sortShrinkSources orders sources deterministically by Uid, then stably by
// total reference frequency descending and name ascending.
func sortShrinkSources(list []*Source) {
	sort.Slice(list, func(i, j int) bool {
		ui, uj := list[i].Uid, list[j].Uid
		if ui.Scope != uj.Scope {
			return ui.Scope < uj.Scope
		}
		if ui.Name != uj.Name {
			return ui.Name < uj.Name
		}
		return !ui.Param && uj.Param
	})
	sort.SliceStable(list, func(i, j int) bool {
		fi := list[i].Read + list[i].Write
		fj := list[j].Read + list[j].Write
		if fi != fj {
			return fi > fj
		}
		return list[i].Name < list[j].Name
	})
}

// shrinkSlot groups callable-scoped sources (parameters or locals) that occupy
// the same slot index across different functions/events and therefore safely
// share one renamed identifier.
type shrinkSlot struct {
	srcs    []*Source
	freq    int
	minName string
}

// buildShrinkSlots packs per-callable source lists into shared slots.
// Within each callable, sources are ranked by frequency descending so the
// hottest identifier occupies slot 0; across callables, all slot-k sources
// share one name.  slot.freq (sum) and slot.minName (lexicographic min) are
// commutative, so the resulting slice is independent of map iteration order.
func buildShrinkSlots(byCallable map[Node][]*Source) []shrinkSlot {
	maxSlots := 0
	for _, list := range byCallable {
		if len(list) > maxSlots {
			maxSlots = len(list)
		}
	}
	if maxSlots == 0 {
		return nil
	}
	slots := make([]shrinkSlot, maxSlots)
	for _, list := range byCallable {
		sortShrinkSources(list)
		for k, src := range list {
			slots[k].srcs = append(slots[k].srcs, src)
			slots[k].freq += src.Read + src.Write
			if slots[k].minName == "" || src.Name < slots[k].minName {
				slots[k].minName = src.Name
			}
		}
	}
	return slots
}
