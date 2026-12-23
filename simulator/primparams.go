package simulator

import (
	"math"
	"reflect"
	"strings"
)

// llSetPrimitiveParams, llGetPrimitiveParams and their link forms, and what the
// single-purpose setters share with them: which types an element of the list may
// have, what ends the list, and what Second Life makes of a value out of range.
//
// All of it measured 2026-12-22 in rezzed prims; the cases are in
// sl_bench/simdiff/probes: set.probe, ptype.probe, ptype2.probe, ev/prim2.lsl.
//
//   - Each element must have the type due.  Only an integer where a float is due
//     is let through, and a key where a texture is; nothing is cast.
//   - A wrong type, a missing element, an unknown code or a link that is not
//     there ends the list.  What came before it stays done.
//   - A negative face is every face; one past the last is none, and no error.

// primParam describes one PRIM_* code.
type primParam struct {
	face bool // a face number comes first

	// args is one letter for each value the setter takes: i, f, s, v, r, or k
	// for a texture (a string or a key).
	args string

	// get returns the values read, with the prim locked.  nil: the code is not
	// known to the getter and ends its list.
	get func(p Prim, face int) []Value

	// set stores a with the prim locked and returns the changed bits it raises.
	// It returns ok false if the values are such that the list ends here.
	set func(s *Sim, p Prim, face int, a []Value) (changed int32, ok bool)
}

// stored is a primParam that keeps its values as they are, once clean has put
// them in range, under its code: in the face for a face parameter and in the
// prim otherwise.  clean gets the values there are now as well; it returns nil to
// leave those alone.
func stored(code int32, face bool, args string, def []Value, clean func(old, a []Value) []Value) *primParam {
	read := func(p Prim, face int) []Value {
		vals := p.Base().params[code]
		if face >= 0 {
			vals = p.Base().Faces[face].params[code]
		}
		if vals == nil {
			return def
		}
		return vals
	}
	return &primParam{face: face, args: args, get: read,
		set: func(_ *Sim, p Prim, face int, a []Value) (int32, bool) {
			if clean != nil {
				if a = clean(read(p, face), a); a == nil {
					return 0, true
				}
			}
			m := &p.Base().params
			if face >= 0 {
				m = &p.Base().Faces[face].params
			}
			if *m == nil {
				*m = map[int32][]Value{}
			}
			(*m)[code] = a
			return 0, true
		}}
}

// inRange lets integers through that are 0 to top, each its own; any other
// leaves what there was.
func inRange(top ...int32) func(old, a []Value) []Value {
	return func(_, a []Value) []Value {
		for i, v := range a {
			if v.ival < 0 || v.ival > top[i] {
				return nil
			}
		}
		return a
	}
}

// nullTexture reports whether a texture argument names no texture, and gives the
// form it is kept in: a UUID in lower case, or the name of an item in the prim.
func nullTexture(p *PrimBase, tex string) (string, bool) {
	switch {
	case isKeyText(tex):
		tex = strings.ToLower(tex)
		return tex, tex == NullKey
	case tex != "" && invFindItem(p, tex) >= 0:
		return tex, false
	}
	return NullKey, true
}

// asset is the form in which p keeps the texture or material a script names.  An
// item's name is looked up in the script's own prim; another prim is given the
// item's key.  The caller holds no prim's lock.
func (s *Sim) asset(p *PrimBase, name string) string {
	if p == s.Prim || isKeyText(name) {
		return name
	}
	s.Prim.Lock()
	defer s.Prim.Unlock()
	if i := invFindItem(s.Prim, name); i >= 0 {
		return s.Prim.Inventory[i].UUID
	}
	return ""
}

// needAsset is called by the functions that complain when the texture, sound or
// other asset they are given is not there: see missing.
func (s *Sim) needAsset(name string) {
	s.Prim.Lock()
	_, null := nullTexture(s.Prim, name)
	s.Prim.Unlock()
	if null {
		s.missing()
	}
}

// texLayer is the first four values of a material's texture layer.  With no
// texture the layer goes back to its default.
func texLayer(def []Value) func(p Prim, a []Value) []Value {
	return func(p Prim, a []Value) []Value {
		tex, null := nullTexture(p.Base(), a[0].String())
		if null {
			return def
		}
		a[0] = KeyVal(tex)
		a[1], a[2] = flat(a[1]), flat(a[2])
		return a
	}
}

// flat is the vector v with its z made 0.
func flat(v Value) Value { return VectorVal(v.vval[0], v.vval[1], 0) }

func clamp32(v, lo, hi float32) float32 { return min(max(v, lo), hi) }

// clampXY is v with x and y held between the bounds and z made 0.
func clampXY(v Vector, xlo, xhi, ylo, yhi float32) Vector {
	return Vector{clamp32(v[0], xlo, xhi), clamp32(v[1], ylo, yhi), 0}
}

// cutRange is a path cut, a slice, a dimple or an advanced cut: 0 to 1, with the
// begin at least 0.02 before the end.
func cutRange(v Vector) Vector {
	const gap = 0.02
	b, e := clamp32(v[0], 0, 1), clamp32(v[1], 0, 1)
	if e-b < gap {
		if b = e - gap; b < 0 {
			b, e = 0, gap
		}
	}
	return Vector{b, e, 0}
}

// steps255 is a light's colour or intensity: 0 to 1, in steps of 1/255.
func steps255(v float32) float64 {
	n := float32(math.Floor(float64(clamp32(v, 0, 1)*255) + 0.5))
	return float64(n * float32(1.0/255))
}

// flexStep is one of a flexible prim's four numbers: held to its range and
// cut to tenths.
func flexStep(v Value, lo, hi float64) Value {
	x := min(max(v.fval, lo), hi)
	n := float32(math.Floor((x - lo) * 10.01))
	return FloatVal(float64(n/10 + float32(lo)))
}

// PRIM_* codes with fields of their own in the prim, and those kept as they are
// given.
var primParams map[int32]*primParam

func init() {
	layer := func(rest ...Value) []Value {
		return append([]Value{KeyVal(NullKey), VectorVal(1, 1, 0), VectorVal(0, 0, 0), FloatVal(0)}, rest...)
	}
	gltf := func(n int) []Value { // values nobody has set are empty strings
		d := []Value{StringVal(""), VectorVal(1, 1, 0), VectorVal(0, 0, 0), FloatVal(0)}
		for len(d) < n {
			d = append(d, StringVal(""))
		}
		return d
	}
	// material is a stored layer that needs the prim, for its inventory.
	material := func(code int32, args string, def []Value, rest func(a []Value)) *primParam {
		pp := stored(code, true, args, def, nil)
		put, tex := pp.set, texLayer(def)
		pp.set = func(s *Sim, p Prim, face int, a []Value) (int32, bool) {
			if rest != nil {
				rest(a)
			}
			return put(s, p, face, tex(p, a))
		}
		return pp
	}
	vec := func(get func(*PrimBase) *Vector, set func(*Sim, *PrimBase, Vector) int32) *primParam {
		return &primParam{args: "v",
			get: func(p Prim, _ int) []Value { return []Value{PrimVecToVal(*get(p.Base()))} },
			set: func(s *Sim, p Prim, _ int, a []Value) (int32, bool) {
				return set(s, p.Base(), ValToPrimVec(a[0])), true
			},
		}
	}
	pos := vec(func(p *PrimBase) *Vector { return &p.Pos }, func(s *Sim, p *PrimBase, v Vector) int32 {
		s.movePrim(p, v, maxMove)
		return 0
	})
	rot := &primParam{args: "r",
		get: func(p Prim, _ int) []Value { return []Value{PrimRotToVal(p.Base().Rot)} },
		set: func(_ *Sim, p Prim, _ int, a []Value) (int32, bool) {
			p.Base().Rot = unitRot(ValToPrimRot(a[0]))
			return 0, true
		}}
	text := func(field func(*PrimBase) *string, limit int) *primParam {
		return &primParam{args: "s",
			get: func(p Prim, _ int) []Value { return []Value{StringVal(*field(p.Base()))} },
			set: func(_ *Sim, p Prim, _ int, a []Value) (int32, bool) {
				*field(p.Base()) = plainText(a[0].sval, limit)
				return 0, true
			}}
	}
	// status is a flag that llSetStatus sets too.  Any number but 0 is TRUE.
	status := func(bit int32) *primParam {
		return &primParam{args: "i",
			get: func(p Prim, _ int) []Value { return []Value{boolVal(p.Base().StatusFlags&bit != 0)} },
			set: func(_ *Sim, p Prim, _ int, a []Value) (int32, bool) {
				p.Base().StatusFlags = setBits(p.Base().StatusFlags, bit, a[0].ival != 0)
				return 0, true
			}}
	}
	// sit is one bit of the sit flags.
	sit := func(bit int32) *primParam {
		return &primParam{args: "i",
			get: func(p Prim, _ int) []Value { return []Value{boolVal(p.Base().sitFlags()&bit != 0)} },
			set: func(_ *Sim, p Prim, _ int, a []Value) (int32, bool) {
				p.Base().setSitFlags(setBits(p.Base().sitFlags(), bit, a[0].ival != 0))
				return 0, true
			}}
	}
	boolean := func(_, a []Value) []Value { return []Value{boolVal(a[0].ival != 0)} }

	primParams = map[int32]*primParam{
		PRIM_POSITION:  pos,
		PRIM_POS_LOCAL: pos,
		PRIM_ROTATION:  rot,
		PRIM_ROT_LOCAL: rot,
		PRIM_SIZE: vec(func(p *PrimBase) *Vector { return &p.Size }, func(_ *Sim, p *PrimBase, v Vector) int32 {
			return p.resize(v)
		}),
		PRIM_NAME: text(func(p *PrimBase) *string { return &p.Name }, MaxName),
		PRIM_DESC: text(func(p *PrimBase) *string { return &p.Desc }, MaxDesc),
		PRIM_TEXT: {args: "svf",
			get: func(p Prim, _ int) []Value {
				b := p.Base()
				if !b.textSet {
					return []Value{StringVal(b.Text), PrimVecToVal(b.TextColor), FloatVal(1)}
				}
				return []Value{StringVal(b.Text), PrimVecToVal(b.TextColor), FloatVal(float64(b.TextAlpha))}
			},
			set: func(_ *Sim, p Prim, _ int, a []Value) (int32, bool) {
				p.Base().setText(a[0].sval, ValToPrimVec(a[1]), float32(a[2].fval))
				return 0, true
			}},
		PRIM_TEXTURE: {face: true, args: "kvvf",
			get: func(p Prim, face int) []Value {
				f := &p.Base().Faces[face]
				return []Value{StringVal(f.Texture), PrimVecToVal(f.Repeats), PrimVecToVal(f.Offsets), FloatVal(float64(f.Rotation))}
			},
			set: func(_ *Sim, p Prim, face int, a []Value) (int32, bool) {
				f := &p.Base().Faces[face]
				f.Texture, _ = nullTexture(p.Base(), a[0].String())
				f.Repeats, f.Offsets = ValToPrimVec(flat(a[1])), ValToPrimVec(flat(a[2]))
				f.Rotation = float32(a[3].fval)
				return 0, true
			}},
		PRIM_COLOR: {face: true, args: "vf",
			get: func(p Prim, face int) []Value {
				f := &p.Base().Faces[face]
				return []Value{PrimVecToVal(f.Color), FloatVal(float64(f.Alpha))}
			},
			set: func(_ *Sim, p Prim, face int, a []Value) (int32, bool) {
				// Here the colour is held to 0 to 1; llSetColor does not.
				f := &p.Base().Faces[face]
				f.Color, f.Alpha = clampColor(ValToPrimVec(a[0])), clampUnit(float32(a[1].fval))
				return changedColor, true
			}},
		PRIM_RENDER_MATERIAL: {face: true, args: "k",
			get: func(p Prim, face int) []Value {
				return []Value{StringVal(faceMaterial(p.Base().Faces[face]))}
			},
			set: func(_ *Sim, p Prim, face int, a []Value) (int32, bool) {
				p.Base().Faces[face].Material, _ = nullTexture(p.Base(), a[0].String())
				return 0, true
			}},
		PRIM_PHYSICS:           status(STATUS_PHYSICS),
		PRIM_PHANTOM:           status(STATUS_PHANTOM),
		PRIM_ALLOW_UNSIT:       sit(sitAllowUnsit),
		PRIM_SCRIPTED_SIT_ONLY: sit(sitScriptedOnly),
		PRIM_SIT_FLAGS: {args: "i",
			get: func(p Prim, _ int) []Value { return []Value{IntVal(p.Base().sitFlags())} },
			set: func(_ *Sim, p Prim, _ int, a []Value) (int32, bool) {
				p.Base().setSitFlags(a[0].ival)
				return 0, true
			}},
		PRIM_SIT_TARGET: {args: "ivr",
			get: func(p Prim, _ int) []Value {
				b := p.Base()
				if !b.hasSitTarget {
					return []Value{IntVal(0), VectorVal(0, 0, 0), RotationVal(0, 0, 0, 1)}
				}
				return []Value{IntVal(1), PrimVecToVal(b.SitTarget), PrimRotToVal(b.SitRot)}
			},
			set: func(_ *Sim, p Prim, _ int, a []Value) (int32, bool) {
				p.Base().setSitTarget(a[0].ival != 0, ValToPrimVec(a[1]), ValToPrimRot(a[2]))
				return 0, true
			}},

		// Kept as given, within bounds.  A number out of its range is ignored.
		PRIM_MATERIAL:    stored(PRIM_MATERIAL, false, "i", []Value{IntVal(3)}, inRange(7)), // wood
		PRIM_TEMP_ON_REZ: stored(PRIM_TEMP_ON_REZ, false, "i", []Value{IntVal(0)}, boolean),
		PRIM_PHYSICS_SHAPE_TYPE: stored(PRIM_PHYSICS_SHAPE_TYPE, false, "i", []Value{IntVal(0)}, func(_, a []Value) []Value {
			if a[0].ival != 0 && a[0].ival != 2 { // the root prim cannot be PRIM_PHYSICS_SHAPE_NONE
				return nil
			}
			return a
		}),
		PRIM_CLICK_ACTION: stored(PRIM_CLICK_ACTION, false, "i", []Value{IntVal(0)}, inRange(9)),
		PRIM_HEALTH:       stored(PRIM_HEALTH, false, "f", []Value{FloatVal(0)}, nil),
		PRIM_DAMAGE:       stored(PRIM_DAMAGE, false, "fi", []Value{FloatVal(0), IntVal(0)}, nil),
		PRIM_SLICE: stored(PRIM_SLICE, false, "v", []Value{VectorVal(0, 1, 0)}, func(_, a []Value) []Value {
			return []Value{PrimVecToVal(cutRange(ValToPrimVec(a[0])))}
		}),
		PRIM_FLEXIBLE: stored(PRIM_FLEXIBLE, false, "iiffffv",
			[]Value{IntVal(0), IntVal(0), FloatVal(0), FloatVal(0), FloatVal(0), FloatVal(0), VectorVal(0, 0, 0)},
			func(_, a []Value) []Value {
				if a[0].ival == 0 {
					return []Value{IntVal(0), IntVal(0), FloatVal(0), FloatVal(0), FloatVal(0), FloatVal(0), VectorVal(0, 0, 0)}
				}
				return []Value{IntVal(1), IntVal(min(max(a[1].ival, 0), 3)),
					flexStep(a[2], -10, 10), flexStep(a[3], 0, 10), flexStep(a[4], 0, 10), flexStep(a[5], 0, 10), a[6]}
			}),
		PRIM_POINT_LIGHT: stored(PRIM_POINT_LIGHT, false, "ivfff",
			[]Value{IntVal(0), VectorVal(0, 0, 0), FloatVal(0), FloatVal(0), FloatVal(0)},
			func(_, a []Value) []Value {
				if a[0].ival == 0 {
					return []Value{IntVal(0), VectorVal(0, 0, 0), FloatVal(0), FloatVal(0), FloatVal(0)}
				}
				c := ValToPrimVec(a[1])
				return []Value{IntVal(1), VectorVal(steps255(c[0]), steps255(c[1]), steps255(c[2])),
					FloatVal(steps255(float32(a[2].fval))),
					FloatVal(min(max(a[3].fval, 0), 20)), FloatVal(min(max(a[4].fval, 0), 2))}
			}),
		PRIM_OMEGA: stored(PRIM_OMEGA, false, "vff", []Value{VectorVal(0, 0, 0), FloatVal(0), FloatVal(0)},
			func(_, a []Value) []Value { return omega(ValToPrimVec(a[0]), a[1].fval, a[2].fval) }),
		PRIM_REFLECTION_PROBE: stored(PRIM_REFLECTION_PROBE, false, "iffi",
			[]Value{IntVal(0), FloatVal(0), FloatVal(0), IntVal(0)}, nil),
		PRIM_PROJECTOR: {args: "kfff", // can only be set
			set: func(*Sim, Prim, int, []Value) (int32, bool) { return 0, true }},
		PRIM_CAST_SHADOWS: {args: "i", // out of use, and unknown to the getter
			set: func(*Sim, Prim, int, []Value) (int32, bool) { return 0, true }},

		PRIM_BUMP_SHINY: stored(PRIM_BUMP_SHINY, true, "ii", []Value{IntVal(0), IntVal(0)}, inRange(3, 17)),
		PRIM_FULLBRIGHT: stored(PRIM_FULLBRIGHT, true, "i", []Value{IntVal(0)}, inRange(1)),
		PRIM_TEXGEN:     stored(PRIM_TEXGEN, true, "i", []Value{IntVal(0)}, inRange(1)),
		PRIM_GLOW: stored(PRIM_GLOW, true, "f", []Value{FloatVal(0)}, func(_, a []Value) []Value {
			if a[0].fval < 0 || a[0].fval > 1 {
				return nil
			}
			return a
		}),
		PRIM_ALPHA_MODE: stored(PRIM_ALPHA_MODE, true, "ii", []Value{IntVal(1), IntVal(0)}, func(_, a []Value) []Value {
			mode, cutoff := min(max(a[0].ival, 0), 3), int32(0)
			if mode == 2 { // the cutoff is only for PRIM_ALPHA_MODE_MASK
				cutoff = min(max(a[1].ival, 0), 255)
			}
			return []Value{IntVal(mode), IntVal(cutoff)}
		}),
		PRIM_NORMAL: material(PRIM_NORMAL, "kvvf", layer(), nil),
		PRIM_SPECULAR: material(PRIM_SPECULAR, "kvvfvii", layer(VectorVal(1, 1, 1), IntVal(51), IntVal(0)), func(a []Value) {
			c := clampColor(ValToPrimVec(a[4]))
			for i := range c { // cut to a step of 1/255, not rounded as a light's is
				c[i] = float32(math.Floor(float64(c[i]*255))) / 255
			}
			a[4] = PrimVecToVal(c)
			a[5], a[6] = IntVal(min(max(a[5].ival, 0), 255)), IntVal(min(max(a[6].ival, 0), 255))
		}),
		PRIM_GLTF_NORMAL:             stored(PRIM_GLTF_NORMAL, true, "kvvf", gltf(4), nil),
		PRIM_GLTF_EMISSIVE:           stored(PRIM_GLTF_EMISSIVE, true, "kvvfv", gltf(5), nil),
		PRIM_GLTF_METALLIC_ROUGHNESS: stored(PRIM_GLTF_METALLIC_ROUGHNESS, true, "kvvfff", gltf(6), nil),
		PRIM_GLTF_BASE_COLOR:         stored(PRIM_GLTF_BASE_COLOR, true, "kvvfvfifi", gltf(9), nil),
	}
	primParams[PRIM_TYPE] = &primParam{
		get: func(p Prim, _ int) []Value { return primTypeGetParams(p) },
	}
}

// omega is PRIM_OMEGA as SL keeps it: the axis made a unit vector and its length
// put into the rate.
func omega(axis Vector, rate, gain float64) []Value {
	l := vlen(axis)
	if l > 0 {
		axis = Vector{axis[0] / l, axis[1] / l, axis[2] / l}
	}
	return []Value{PrimVecToVal(axis), FloatVal(float64(float32(rate) * l)), FloatVal(gain)}
}

func setBits(flags, bits int32, on bool) int32 {
	if on {
		return flags | bits
	}
	return flags &^ bits
}

func clampColor(c Vector) Vector { return Vector{clampUnit(c[0]), clampUnit(c[1]), clampUnit(c[2])} }

// faceMaterial is the render material of f, NULL_KEY for none.
func faceMaterial(f Face) string {
	if f.Material == "" {
		return NullKey
	}
	return f.Material
}

// primScale is a prim's size held to what SL allows; a NaN makes all of it the
// smallest.
func primScale(v Vector) Vector {
	const lo, hi = 0.01, 64
	for _, x := range v {
		if x != x {
			return Vector{lo, lo, lo}
		}
	}
	return Vector{clamp32(v[0], lo, hi), clamp32(v[1], lo, hi), clamp32(v[2], lo, hi)}
}

// resize sets the prim's size and returns the changed bits: none if it had that
// size already.  The caller holds the lock.
func (p *PrimBase) resize(v Vector) int32 {
	v = primScale(v)
	if v == p.Size {
		return 0
	}
	p.Size = v
	return changedScale
}

// unitRot is r made a unit rotation; one that cannot be is no rotation.
func unitRot(r Rotation) Rotation {
	m := math.Sqrt(float64(r[0])*float64(r[0]) + float64(r[1])*float64(r[1]) +
		float64(r[2])*float64(r[2]) + float64(r[3])*float64(r[3]))
	if !(m > 0) || math.IsInf(m, 0) {
		return Rotation{0, 0, 0, 1}
	}
	if math.Abs(m-1) < 1e-6 {
		return r
	}
	for i := range r {
		r[i] = float32(float64(r[i]) / m)
	}
	return r
}

// plainText is a name or a description: no more than limit bytes, and anything
// but printable ASCII, and the bar, made a question mark, a byte at a time.
func plainText(s string, limit int) string {
	b := []byte(s)
	for i, c := range b {
		if c < 0x20 || c > 0x7E || c == '|' {
			b[i] = '?'
		}
	}
	return string(b[:min(len(b), limit)])
}

// maxHoverText is the most bytes of text over a prim.
const maxHoverText = 254

// setText is llSetText; the prim is locked.
func (p *PrimBase) setText(text string, color Vector, alpha float32) {
	p.Text, p.TextColor, p.TextAlpha = cutBytes(text, maxHoverText), clampColor(color), clampUnit(alpha)
	p.textSet = true
}

// The SIT_FLAG_* bits.  sitTargetBit says whether there is a sit target and
// cannot be set.
const (
	sitTargetBit    = 0x01
	sitAllowUnsit   = 0x02
	sitScriptedOnly = 0x04
	sitSettable     = 0x36
)

func (p *PrimBase) sitFlags() int32 {
	f := p.SitFlags & sitSettable
	if !p.sitFlagsSet {
		f = sitAllowUnsit
	}
	return setBits(f, sitTargetBit, p.hasSitTarget)
}

func (p *PrimBase) setSitFlags(f int32) { p.SitFlags, p.sitFlagsSet = f&sitSettable, true }

// setSitTarget sets or removes the prim's sit target; the prim is locked.
func (p *PrimBase) setSitTarget(on bool, off Vector, rot Rotation) {
	const far = 300
	p.hasSitTarget = on
	if !on {
		off, rot = Vector{}, Rotation{0, 0, 0, 1}
	}
	p.SitTarget = Vector{clamp32(off[0], -far, far), clamp32(off[1], -far, far), clamp32(off[2], -far, far)}
	p.SitRot = unitRot(rot)
}

// defaultStatus is what a new prim has on: it may turn about every axis.  A
// prim's StatusFlags holds these three the other way up, so that 0 is a new prim.
const defaultStatus = STATUS_ROTATE_X | STATUS_ROTATE_Y | STATUS_ROTATE_Z

// getStatus is llGetStatus.  A mask of several bits asks for the first of
// the special ones it has, and otherwise whether any is on.
func (p *PrimBase) getStatus(mask int32) bool {
	const ordinary = STATUS_PHYSICS | STATUS_PHANTOM | defaultStatus
	if special := mask &^ ordinary; special != 0 {
		mask = special & -special
	}
	return (p.StatusFlags^defaultStatus)&mask != 0
}

// setStatus is llSetStatus.
func (p *PrimBase) setStatus(mask int32, on bool) {
	p.StatusFlags = setBits(p.StatusFlags^defaultStatus, mask, on) ^ defaultStatus
}

// maxMove is how far one llSetPos or PRIM_POSITION moves an object, in metres.
const maxMove = 10

// movePrim moves p to v, or at most reach towards it if reach is not 0.  An
// object does not go below the ground, unless it is there already.  A child or
// a worn prim is placed as asked.  p is locked.
func (s *Sim) movePrim(p *PrimBase, v Vector, reach float32) {
	for _, x := range v {
		if x != x {
			return
		}
	}
	if o := p.Object; o != nil {
		if agent, _ := o.Attachment(); agent != nil || len(o.Prims) > 0 && o.Prims[0].Base() != p {
			p.Pos = v
			return
		}
	}
	d := Vector{v[0] - p.Pos[0], v[1] - p.Pos[1], v[2] - p.Pos[2]}
	if l := vlen(d); reach > 0 && l > reach {
		f := reach / l
		v = Vector{p.Pos[0] + d[0]*f, p.Pos[1] + d[1]*f, p.Pos[2] + d[2]*f}
	}
	v[2] = max(v[2], min(p.Pos[2], float32(s.env().GroundHeight)))
	p.Pos = v
}

// elem returns element i of list if it has the kind due, the letter of
// primParam.args: only an integer for a float is converted.
func elem(list []Value, i int, due byte) (Value, bool) {
	if i >= len(list) {
		return Value{}, false
	}
	v := list[i]
	switch due {
	case 'i':
		return v, v.kind == KInt
	case 'f':
		if v.kind == KInt {
			return FloatVal(float64(float32(v.ival))), true
		}
		return v, v.kind == KFloat
	case 's':
		return v, v.kind == KString
	case 'k':
		return v, v.kind == KString || v.kind == KKey
	case 'v':
		return v, v.kind == KVector
	case 'r':
		return v, v.kind == KRotation
	}
	return Value{}, false
}

// elems returns the elements of list from i on that args calls for.
func elems(list []Value, i int, args string) ([]Value, bool) {
	out := make([]Value, len(args))
	for n := range out {
		v, ok := elem(list, i+n, args[n])
		if !ok {
			return nil, false
		}
		out[n] = v
	}
	return out, true
}

// getPrimParams is llGetPrimitiveParams on p.
func getPrimParams(s *Sim, p Prim, list []Value) Value {
	var out []Value
	for i := 0; i < len(list); {
		code, ok := elem(list, i, 'i')
		if !ok {
			break
		}
		i++
		if code.ival == PRIM_LINK_TARGET {
			link, ok := elem(list, i, 'i')
			if !ok {
				break
			}
			if p = s.primForLink(link.ival); p == nil {
				break
			}
			i++
			continue
		}
		pp := primParams[code.ival]
		if pp == nil || pp.get == nil {
			break
		}
		face := -1
		if pp.face {
			f, ok := elem(list, i, 'i')
			if !ok {
				break
			}
			face = int(f.ival)
			i++
		}
		if code.ival == PRIM_CLICK_ACTION {
			// SL gives the click action only if no other parameter follows.
			if next, ok := elem(list, i, 'i'); ok && (primParams[next.ival] != nil || next.ival == PRIM_LINK_TARGET) {
				continue
			}
		}
		pb := p.Base()
		pb.Lock()
		if !pp.face {
			out = append(out, pp.get(p, -1)...)
		} else {
			ensureFaces(p)
			for _, f := range pb.faceIndices(face) {
				out = append(out, pp.get(p, f)...)
			}
		}
		pb.Unlock()
	}
	return ListVal(out)
}

// setPrimParams is llSetPrimitiveParams on each of prims.
func setPrimParams(s *Sim, prims []Prim, list []Value) {
	type edit struct {
		p    *PrimBase
		bits int32
	}
	var edits []edit
	defer func() {
		for _, e := range edits {
			s.primChanged(e.p, e.bits)
		}
	}()
	for i := 0; i < len(list); {
		code, ok := elem(list, i, 'i')
		if !ok {
			return
		}
		i++
		if code.ival == PRIM_LINK_TARGET {
			link, ok := elem(list, i, 'i')
			if !ok {
				return
			}
			i++
			prims = s.primsForLink(link.ival)
			// Nobody else, or no children, is no error; a link that is not
			// there is.
			if len(prims) == 0 && link.ival != LINK_ALL_OTHERS && link.ival != LINK_ALL_CHILDREN {
				return
			}
			continue
		}
		var shape []Value
		pp := primParams[code.ival]
		if code.ival == PRIM_TYPE {
			if shape = shapeArgs(list, i); shape == nil {
				return
			}
			i += len(shape)
		} else if pp == nil {
			return
		}
		face := -1
		if pp.face {
			f, ok := elem(list, i, 'i')
			if !ok {
				return
			}
			face = int(f.ival)
			i++
		}
		var args []Value
		if shape == nil {
			if args, ok = elems(list, i, pp.args); !ok {
				return
			}
			i += len(args)
		}
		var sculpt []string // the map as each prim is to keep it
		if shape != nil && shape[0].ival == PrimTypeSculpt {
			for _, p := range prims {
				sculpt = append(sculpt, s.asset(p.Base(), shape[1].String()))
			}
		}
		given := args // args[0] as the script gave it, for a texture or material
		for n, p := range prims {
			pb := p.Base()
			var bits int32
			if strings.HasPrefix(pp.args, "k") && shape == nil {
				args = append([]Value{StringVal(s.asset(pb, given[0].String()))}, given[1:]...)
			}
			pb.Lock()
			switch {
			case shape != nil:
				a := append([]Value(nil), shape...)
				if a[0].ival == PrimTypeSculpt {
					a[1] = StringVal(sculpt[n])
				}
				prims[n], bits = reshape(p, a)
			case !pp.face:
				bits, ok = pp.set(s, p, -1, append([]Value(nil), args...))
			default:
				ensureFaces(p)
				for _, f := range pb.faceIndices(face) {
					b, _ := pp.set(s, p, f, append([]Value(nil), args...))
					bits |= b
				}
			}
			pb.Unlock()
			edits = append(edits, edit{pb, bits})
		}
	}
}

// -- PRIM_TYPE --

// shapeKinds is what follows each PRIM_TYPE_* in a list.
var shapeKinds = [...]string{
	PrimTypeBox:      "ivfvvv",
	PrimTypeCylinder: "ivfvvv",
	PrimTypePrism:    "ivfvvv",
	PrimTypeSphere:   "ivfvv",
	PrimTypeTorus:    "ivfvvvvvfff",
	PrimTypeTube:     "ivfvvvvvfff",
	PrimTypeRing:     "ivfvvvvvfff",
	PrimTypeSculpt:   "ki",
}

// shapeArgs returns the type and its values from list at i, nil if they are not
// all there or not of their types.
func shapeArgs(list []Value, i int) []Value {
	t, ok := elem(list, i, 'i')
	if !ok || t.ival < 0 || int(t.ival) >= len(shapeKinds) {
		return nil
	}
	a, ok := elems(list, i+1, shapeKinds[t.ival])
	if !ok {
		return nil
	}
	return append([]Value{t}, a...)
}

// newShape returns a prim of the given type around the attributes b.
func newShape(typ int, b *PrimBase) Prim {
	switch typ {
	case PrimTypeCylinder:
		return &Cylinder{PrimBase: b}
	case PrimTypePrism:
		return &Prism{PrimBase: b}
	case PrimTypeSphere:
		return &Sphere{PrimBase: b}
	case PrimTypeTorus:
		return &Torus{PrimBase: b}
	case PrimTypeTube:
		return &Tube{PrimBase: b}
	case PrimTypeRing:
		return &Ring{PrimBase: b}
	case PrimTypeSculpt:
		return &Sculpt{PrimBase: b}
	}
	return &Box{PrimBase: b}
}

// reshape gives p the shape a, a type and its values, each held to its range.  It
// returns the prim, which is another Go type for another shape, and the changed
// bit it raises.  p is locked.
func reshape(p Prim, a []Value) (Prim, int32) {
	b := p.Base()
	typ := int(a[0].ival)
	a = cleanShape(b, typ, a[1:])
	if typ == PrimTypeSculpt && a == nil {
		// A sculpt of nothing: SL makes a torus of it.
		typ = PrimTypeTorus
		a = []Value{IntVal(0), VectorVal(0, 1, 0), FloatVal(0), VectorVal(0, 0, 0), VectorVal(1, 0.5, 0),
			VectorVal(0, 0, 0), VectorVal(0, 1, 0), VectorVal(0, 0, 0), FloatVal(1), FloatVal(0), FloatVal(0)}
	}
	var bits int32
	if b.Type != typ || reflect.TypeOf(p) != reflect.TypeOf(newShape(typ, b)) {
		p = newShape(typ, b)
		b.Type = typ
		bits = changedShape
		if o := b.Object; o != nil {
			for i := range o.Prims {
				if o.Prims[i].Base() == b {
					o.Prims[i] = p
				}
			}
		}
	}
	for i, fv := range primTaggedFields(p) {
		setFieldFromValue(fv, a[i])
	}
	if b.Faces != nil { // the shape has its own number of faces
		n := primNumSides(p)
		for len(b.Faces) < n {
			b.Faces = append(b.Faces, DefaultFace())
		}
		b.Faces = b.Faces[:n]
	}
	return p, bits
}

// cleanShape puts the values of a shape in range.
func cleanShape(b *PrimBase, typ int, a []Value) []Value {
	vec := func(i int, f func(Vector) Vector) { a[i] = PrimVecToVal(f(ValToPrimVec(a[i]))) }
	num := func(i int, lo, hi float32) float32 {
		x := clamp32(float32(a[i].fval), lo, hi)
		a[i] = FloatVal(float64(x))
		return x
	}
	within := func(lim float32) func(Vector) Vector {
		return func(v Vector) Vector { return clampXY(v, -lim, lim, -lim, lim) }
	}
	if typ == PrimTypeSculpt {
		m, null := nullTexture(b, a[0].String())
		if null {
			return nil
		}
		a[0] = StringVal(m)
		return a
	}
	if h := a[0].ival; h != 16 && h != 32 && h != 48 {
		a[0] = IntVal(0)
	}
	vec(1, cutRange)
	num(2, 0, 0.95)
	vec(3, within(1))
	switch typ {
	case PrimTypeBox, PrimTypeCylinder, PrimTypePrism:
		vec(4, func(v Vector) Vector { return clampXY(v, 0, 2, 0, 2) })
		vec(5, within(0.5))
	case PrimTypeSphere:
		vec(4, cutRange)
	default:
		vec(4, func(v Vector) Vector { return clampXY(v, 0.05, 1, 0.05, 0.5) })
		vec(5, within(0.5))
		vec(6, cutRange)
		vec(7, within(1))
		revs := num(8, 1, 4)
		hole, taper := ValToPrimVec(a[4]), ValToPrimVec(a[7])
		// The offset may not turn the hole inside out, nor the skew be less
		// than keeps the turns apart.
		off := float32(a[9].fval)
		ty := float32(math.Abs(float64(taper[1])))
		if off*taper[1] < 0 {
			ty = 0
		}
		lim := 1 - hole[1]*(1-ty)/(1-hole[1])
		num(9, -lim, lim)
		skew := num(10, -0.95, 0.95)
		if math.Abs(float64(revs)-1) > 0.001 {
			least := 1 - 1/(revs*hole[0]+1)
			if size := float32(math.Abs(float64(skew))); size < least {
				if skew < 0 {
					least = -least
				}
				a[10] = FloatVal(float64(least))
			}
		}
	}
	return a
}
