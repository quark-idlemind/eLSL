package script

// The v3 globals cost model: what a script's global variable declarations add
// to llGetUsedMemory(), code and data together, fitted 2026-08-26 over 394
// byte-exact in-world measurements spanning 1 to 64 globals.  The derivation,
// the probes and the validation live in LOCAL/slfuzz/globals-algorithm.md;
// the executable reference is LOCAL/slfuzz/gfit/predict.py, and this file is
// that algorithm in Go.  Held-out accuracy: mean 6 bytes on value-type
// scripts, 9 with strings and keys, ~35 on list-heavy ones; 98% of all
// measurements within 16 bytes.
//
// Coefficients are in QUARTER-BYTES: at 64 globals a slope error of half a
// byte is 32 bytes, and the true slopes are not whole (a string global is
// 32.5).  The sum is divided back down once at the end.

// slgNullKeyUUID is what the NULL_KEY constant folds to in the tree.  The
// model prices it as a key wherever it appears, because that is what the
// measurements priced: the interned literal once per script, a shared boxed
// object once if any list element carries it.
const slgNullKeyUUID = "00000000-0000-0000-0000-000000000000"

// The fitted coefficients, times four.  Names follow the fit: p_* is a
// declaration of that type, i_* its initializer, e_* a list element, f1_*
// a once-per-script charge for the type being present at all.
const (
	slgPInt, slgPFlt, slgPKey, slgPVec, slgPRot, slgPLst = 58, 90, 93, 181, 215, 217
	// slgStrObj is the empty-string default object every string global
	// carries in DATA (its code side is the count law in SLGlobalsV3).
	slgStrObj = 56
	// slgPStrFit is the fitted CODE remainder per string used outside the
	// exact count law's domain (the old slgPStr 130 less the 56 object).
	slgPStrFit                                                  = 74
	slgName                                                     = 4
	slgIInt, slgIFlt, slgIStr, slgIKey, slgIVec, slgIRot        = 16, -2, 7, -1, -36, -48
	slgStrCh                                                    = 16
	slgNeFirst, slgNeList                                       = 139, 17
	slgEInt, slgEFlt, slgEStr, slgEStrNew, slgEVec, slgEKey     = 108, 128, 37, 79, 198, 44
	slgNkLit, slgNkBox                                          = 302, 318
	slgAny                                                      = 2
	slgOwnRef, slgF1Flt, slgF1Key, slgF1Vec, slgF1Rot, slgF1Lst = 259, 6, 82, 120, 168, 254
	slgXRef2, slgXRef3                                          = 56, 57
	slgH1, slgLoneRot, slgLoneKey, slgDup34, slgKnum            = 30, -60, -28, -71, 27
)

// The data-section slot each type occupies (bytes, not quarters), in
// declaration order with no alignment padding -- fifteen order-permutation
// probes read byte-identical, so layout is a function of the multiset alone.
// The section rounds to 8, and each nonempty list adds a backing array of
// 4-byte cells at a power-of-two capacity.
var slgSlot = map[KeyWord]int{
	INTEGER: 4, FLOAT: 4, STRING: 4, LLKEY: 4, LIST: 4,
	VECTOR: 12, QUATERNION: 16,
}

func slgPow2(n int) int {
	c := 1
	for c < n {
		c *= 2
	}
	return c
}

// slgElemKind classifies one list element the way the fit did.
func slgElemKind(e Expression) KeyWord {
	if sc, ok := e.(*StringConstant); ok {
		if sc.Val == slgNullKeyUUID {
			return LLKEY
		}
		return STRING
	}
	switch e.GetType() {
	case FLOAT:
		return FLOAT
	case VECTOR:
		return VECTOR
	case QUATERNION:
		// No corpus list ever held a rotation element; priced as a vector,
		// the nearest measured thing, and it registers the type below.
		return QUATERNION
	case LLKEY:
		return LLKEY
	case STRING:
		return STRING
	}
	return INTEGER
}

// SLGlobalsV3 is the v3 prediction for the script's globals: code and data
// together, in bytes.  Zero when the script declares none.
func (s *Script) SLGlobalsV3() int {
	if s == nil || s.Globals == nil {
		return 0
	}
	q := 0      // quarter-bytes
	layout := 0 // whole bytes, data section
	nAll := 0
	n := map[KeyWord]int{}
	neLists := 0
	nStr := 0
	nkAnywhere, nkElem := false, false
	hasVecElem := false
	texts := map[string]bool{}
	for _, g := range s.Globals.Globals {
		vd, ok := g.(*VariableDecl)
		if !ok || vd.IsElided() || vd.Name == "" {
			continue
		}
		nAll++
		n[vd.Type]++
		layout += slgSlot[vd.Type]
		name := vd.Name
		if vd.Source != nil {
			name = vd.Source.Uid.Name
		}
		q += slgName * len(name)
		switch vd.Type {
		case INTEGER:
			q += slgPInt
			if vd.Value != nil {
				q += slgIInt
			}
		case FLOAT:
			q += slgPFlt
			if vd.Value != nil {
				q += slgIFlt
			}
		case STRING:
			nStr++
			q += slgStrObj
			if sc, ok := vd.Value.(*StringConstant); ok && len(sc.Val) > 0 {
				q += slgIStr + slgStrCh*len(sc.Val)
			}
		case LLKEY:
			q += slgPKey
			if vd.Value != nil {
				q += slgIKey
				if sc, ok := vd.Value.(*StringConstant); ok && sc.Val == slgNullKeyUUID {
					nkAnywhere = true
				}
			}
		case VECTOR:
			q += slgPVec
			if vd.Value != nil {
				q += slgIVec
			}
		case QUATERNION:
			q += slgPRot
			if vd.Value != nil {
				q += slgIRot
			}
		case LIST:
			q += slgPLst
			if lst, ok := vd.Value.(*List); ok && len(lst.Exprs) > 0 {
				neLists++
				layout += 4 * slgPow2(len(lst.Exprs))
				kinds := map[KeyWord]bool{}
				for _, e := range lst.Exprs {
					k := slgElemKind(e)
					kinds[k] = true
					switch k {
					case INTEGER:
						q += slgEInt
					case FLOAT:
						q += slgEFlt
					case STRING:
						q += slgEStr
						if sc, ok := e.(*StringConstant); ok && !texts[sc.Val] {
							texts[sc.Val] = true
							q += slgEStrNew
							if len(sc.Val) > 1 {
								q += slgStrCh * (len(sc.Val) - 1)
							}
						}
					case VECTOR, QUATERNION:
						q += slgEVec
						hasVecElem = true
					case LLKEY:
						q += slgEKey
						nkAnywhere, nkElem = true, true
					}
				}
				if len(lst.Exprs) == 1 && (kinds[INTEGER] || kinds[FLOAT]) {
					q += slgH1
				}
				if len(lst.Exprs) >= 3 && len(lst.Exprs) <= 4 && len(kinds) == 1 &&
					(kinds[STRING] || kinds[LLKEY]) {
					q += slgDup34
				}
				if kinds[LLKEY] && (kinds[INTEGER] || kinds[FLOAT]) {
					q += slgKnum
				}
			}
		}
	}
	if nAll == 0 {
		return 0
	}
	// The string-count CODE law, measured exactly on ladders to n=18 with
	// the name bytes held fixed (three name configurations agree to the
	// byte, LOCAL/ms/VERIFIED.md): 17 a string plus 20 once from n=4 up,
	// 18n+8 below, and n=5 a genuine ~11-byte dip that survives every
	// alignment perturbation.  The law is name-free with names at len+1;
	// the model charges names at len, so each string carries its
	// terminator byte here.
	//
	// GATED to the law's measured domain -- scripts whose globals are all
	// strings.  Wired unconditionally it makes the user's ladders exact
	// (mean 0.4) and REGRESSES every mixed corpus by 3-8 (gonly 4.3->7.1,
	// nolist 4.6->12.1): in mixed contexts the 20-once overlaps shared
	// structure and the fitted slgPStr figure is nearer the truth.  The
	// same transfer hazard as every isolated law this campaign measured.
	if nStr > 0 && nStr == nAll {
		var lawBytes int
		switch {
		case nStr <= 3:
			lawBytes = 18*nStr + 8
		case nStr == 5:
			lawBytes = 94
		default:
			lawBytes = 17*nStr + 20
		}
		q += 4 * (lawBytes + nStr)
	} else {
		q += slgPStrFit * nStr
	}
	layout = (layout + 7) &^ 7
	q += slgAny
	hasKey := n[LLKEY] > 0
	hasVec := n[VECTOR] > 0 || hasVecElem
	hasRot := n[QUATERNION] > 0
	if hasKey || hasVec || hasRot {
		q += slgOwnRef
	}
	if hasKey {
		q += slgF1Key
	}
	if hasVec {
		q += slgF1Vec
	}
	if hasRot {
		q += slgF1Rot
	}
	if n[FLOAT] > 0 {
		q += slgF1Flt
	}
	if n[LIST] > 0 {
		q += slgF1Lst
	}
	refs := 0
	for _, h := range []bool{hasKey, hasVec, hasRot} {
		if h {
			refs++
		}
	}
	if refs >= 2 {
		q += slgXRef2
	}
	if refs >= 3 {
		q += slgXRef3
	}
	if neLists > 0 {
		q += slgNeFirst + slgNeList*neLists
	}
	if nkAnywhere {
		q += slgNkLit
	}
	if nkElem {
		q += slgNkBox
	}
	if nAll == 1 && n[QUATERNION] == 1 {
		q += slgLoneRot
	}
	if nAll == 1 && n[LLKEY] == 1 {
		q += slgLoneKey
	}
	return layout + q/4
}

// slGlobalTypes is the set of types the GLOBALS register, which slTypeReg
// must then not charge again: registration is shared, and the v3 figure for
// the globals side already includes it.
func (s *Script) slGlobalTypes() map[KeyWord]bool {
	seen := map[KeyWord]bool{}
	if s.Globals == nil {
		return seen
	}
	for _, g := range s.Globals.Globals {
		vd, ok := g.(*VariableDecl)
		if !ok || vd.IsElided() {
			continue
		}
		seen[vd.Type] = true
		if lst, ok := vd.Value.(*List); ok {
			for _, e := range lst.Exprs {
				switch slgElemKind(e) {
				case VECTOR, QUATERNION:
					seen[VECTOR] = true
				}
			}
		}
	}
	return seen
}
