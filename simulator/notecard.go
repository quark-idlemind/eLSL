package simulator

import "strings"

// Phase 3 G11: notecard reading.  A notecard is an inventory item of type
// InventoryNotecard whose Data holds the text, one logical line per "\n".  The
// asynchronous readers return a query key now and deliver the result through the
// dataserver pattern (Phase 2 G8).

// ncEOF is the SL end-of-notecard sentinel (the EOF constant, "\n\n\n").
const ncEOF = "\n\n\n"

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

// findNotecardLines returns the line numbers of the named notecard that contain
// pattern (substring match), starting at line `from` and capped at `limit`
// (limit < 0 = no cap).  Not in-world validated; substring is the simplest
// faithful interpretation of these newer search builtins.
func (s *Sim) findNotecardLines(name, pattern string, from, limit int32) []int32 {
	lines, ok := s.notecardLines(name)
	if !ok {
		return nil
	}
	var out []int32
	for i := int(from); i >= 0 && i < len(lines); i++ {
		if strings.Contains(lines[i], pattern) {
			out = append(out, int32(i))
			if limit >= 0 && int32(len(out)) >= limit {
				break
			}
		}
	}
	return out
}
