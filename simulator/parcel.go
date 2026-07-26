package simulator

// Phase 4 G15: parcel / land / estate.  The headless region is modeled as a
// single region-wide parcel whose ownership, flags, music, and ban/pass lists
// are stored on the World.

// Parcel is the single region-wide land parcel.
type Parcel struct {
	Name     string
	Desc     string
	Owner    string // owner key
	Group    string // group key
	Area     int32  // square metres
	MaxPrims int32
	Flags    int32
	MusicURL string
	BanList  []string
	PassList []string
}

func defaultParcel() Parcel {
	return Parcel{
		Name:     "elslsim Parcel",
		Owner:    NullKey,
		Group:    NullKey,
		Area:     65536,
		MaxPrims: 15000,
	}
}

// Parcel returns a copy of the world's parcel.
func (w *World) Parcel() Parcel {
	w.mu.Lock()
	defer w.mu.Unlock()
	p := w.parcel
	p.BanList = append([]string(nil), w.parcel.BanList...)
	p.PassList = append([]string(nil), w.parcel.PassList...)
	return p
}

// SetParcel replaces the world's parcel.
func (w *World) SetParcel(p Parcel) {
	w.mu.Lock()
	w.parcel = p
	w.mu.Unlock()
}

// mutateParcel applies fn to the world's parcel under lock.
func (w *World) mutateParcel(fn func(*Parcel)) {
	w.mu.Lock()
	fn(&w.parcel)
	w.mu.Unlock()
}

// parcel returns the script's parcel, defaulting when there is no World.
func (s *Sim) parcel() Parcel {
	if s.World != nil {
		return s.World.Parcel()
	}
	return defaultParcel()
}

// listRemove removes the first occurrence of v from xs.
func listRemove(xs []string, v string) []string {
	for i, x := range xs {
		if x == v {
			return append(xs[:i], xs[i+1:]...)
		}
	}
	return xs
}

// parcelPrimOwners aggregates [owner, count, owner, count, ...] over the world's
// objects, as llGetParcelPrimOwners returns.
func (w *World) parcelPrimOwners() []Value {
	counts := map[string]int{}
	var order []string
	for _, obj := range w.snapshot() {
		o := rootOwner(obj)
		if _, seen := counts[o]; !seen {
			order = append(order, o)
		}
		counts[o]++
	}
	out := make([]Value, 0, len(order)*2)
	for _, o := range order {
		out = append(out, KeyVal(o), IntVal(int32(counts[o])))
	}
	return out
}
