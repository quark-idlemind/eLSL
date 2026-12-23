package simulator

import "strings"

// Phase 3 G11: notecard reading.  A notecard is an inventory item of type
// InventoryNotecard whose Data holds the text, one logical line per "\n".  The
// asynchronous readers return a query key now and deliver the result through the
// dataserver pattern (Phase 2 G8).

// ncEOF is the SL end-of-notecard sentinel (the EOF constant, "\n\n\n").
const ncEOF = "\n\n\n"

// ncNAK is what llGetNotecardLineSync gives when it has no line to give: the NAK
// constant.  In SL that is a notecard not in the region's cache or, as here, not
// in the prim.
const ncNAK = "\n\x15\n"

// isKeyText reports whether s is written as a key: 36 characters, hexadecimal
// digits in five groups.
func isKeyText(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

// notecardLines returns the lines of the named notecard in this prim, or
// ok=false if there is no such notecard.
func (s *Sim) notecardLines(name string) ([]string, bool) {
	pb := s.Prim
	pb.Lock()
	defer pb.Unlock()
	idx := invFindItem(pb, name)
	if idx < 0 || pb.Inventory[idx].Type != InventoryNotecard {
		return nil, false
	}
	return strings.Split(pb.Inventory[idx].Data, "\n"), true
}

// notecardLine returns line number n of the named notecard, the EOF sentinel if
// n is past the end, or ("", false) if the notecard does not exist.
func (s *Sim) notecardLine(name string, n int32) (string, bool) {
	lines, ok := s.notecardLines(name)
	if !ok {
		return "", false
	}
	if n < 0 || int(n) >= len(lines) {
		return ncEOF, true
	}
	return lines[n], true
}

// ncMatch is one llFindNotecardText* hit: the line, the code-point position of
// the match within that line, and the match length (= the pattern's code-point
// length).
type ncMatch struct{ line, pos, length int32 }

// findNotecardText returns every NON-OVERLAPPING, CASE-SENSITIVE occurrence of
// pattern across the named notecard, ordered by (line, position) -- the shape
// live SL's llFindNotecardTextSync/Count use (D12, verified live 2026-06-20,
// explore/exp-d12-verify.lsl).  Positions and lengths are in code points, not
// bytes.  An empty pattern or missing notecard yields no matches.
func (s *Sim) findNotecardText(name, pattern string) []ncMatch {
	lines, ok := s.notecardLines(name)
	if !ok || pattern == "" {
		return nil
	}
	prunes := []rune(pattern)
	plen := len(prunes)
	var out []ncMatch
	for ln, line := range lines {
		runes := []rune(line)
		for i := 0; i+plen <= len(runes); {
			if string(runes[i:i+plen]) == pattern {
				out = append(out, ncMatch{int32(ln), int32(i), int32(plen)})
				i += plen // non-overlapping: resume after the match
			} else {
				i++
			}
		}
	}
	return out
}
