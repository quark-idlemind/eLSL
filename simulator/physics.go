package simulator

import "math"

// Phase 5 G18: physics & motion.  The headless simulator runs no dynamics, so
// forces / impulses / motion controllers are stored or no-op'd and the readers
// return stored or derived values (mass from volume, a default physics
// material).  llCastRay does a real geometric sphere cast against world objects,
// and llTarget / llRotTarget are evaluated each World-clock tick (see fireDue).

// targetReg / rotTargetReg are llTarget / llRotTarget registrations.
type targetReg struct {
	pos Vector
	rng float64
}
type rotTargetReg struct {
	rot   Rotation
	angle float64
}

// objectMass returns a prim's llGetMass value.  In-world validated 2026-06-17
// (sl_bench/verify-rezzed-mass.lsl): SL reports llGetMass = volume * 10 in its
// "mass unit" (a 0.25 m cube -> 0.15625), and llGetMassMKS = llGetMass * 100
// gives kilograms at water density (volume * 1000 kg/m^3).
//
// The volume is that of the shape (measured 2026-12-22,
// sl_bench/simdiff/probes/ev/mass1.lsl).  A twist and a hollow in a round prim
// come out otherwise in SL, which weighs a mesh of the prim, and are not
// modeled; a torus, a tube and a ring have the figure of one with the usual hole.
// SL works the mass out some time after an edit; here it is always up to date.
func objectMass(p Prim) float64 {
	pb := p.Base()
	pb.Lock()
	defer pb.Unlock()
	v := float64(pb.Size[0]) * float64(pb.Size[1]) * float64(pb.Size[2])
	if cut, hollow, ok := shapeCutHollow(p); ok {
		if isPathCut(cut) {
			v *= float64(cut[1]) - float64(cut[0])
		}
		v *= 1 - float64(hollow)*float64(hollow)
	}
	switch p := p.(type) {
	case *Box:
		v *= taperVolume(p.TopSize)
	case *Cylinder:
		v *= math.Pi / 4 * taperVolume(p.TopSize)
	case *Prism: // an equilateral triangle in the circle of the cylinder
		v *= 3 * math.Sqrt(3) / 16 * taperVolume(p.TopSize)
	case *Sphere:
		v *= math.Pi / 6
	case *Torus:
		v *= 0.3922
	case *Tube:
		v *= 0.5424
	case *Ring:
		v *= 0.1761
	}
	if s := pb.params[PRIM_SLICE]; s != nil {
		v *= s[0].vval[1] - s[0].vval[0]
	}
	return v * 10.0
}

// taperVolume is what is left of a prism whose top is top times its bottom; from
// 1 to 2 it is the bottom that is smaller.
func taperVolume(top Vector) float64 {
	a, b := 1-math.Abs(1-float64(top[0])), 1-math.Abs(1-float64(top[1]))
	if top == (Vector{}) { // a prim made without a shape
		return 1
	}
	return 1 + (a-1)/2 + (b-1)/2 + (a-1)*(b-1)/3
}

// physicsMaterial is the prim's gravity multiplier, restitution, friction and
// density; the prim is locked.
func (p *PrimBase) physicsMaterial() [4]float32 {
	if p.material != nil {
		return *p.material
	}
	return [4]float32{1, 0.5, 0.6, 1000}
}

// fireTargets evaluates this script's position/rotation targets and delivers the
// at_target / not_at_target / at_rot_target / not_at_rot_target events.  Called
// from fireDue each clock tick.
func (s *Sim) fireTargets() {
	s.schedMu.Lock()
	targets := make(map[int32]targetReg, len(s.targets))
	for h, r := range s.targets {
		targets[h] = r
	}
	rots := make(map[int32]rotTargetReg, len(s.rotTargets))
	for h, r := range s.rotTargets {
		rots[h] = r
	}
	s.schedMu.Unlock()
	if len(targets) == 0 && len(rots) == 0 {
		return
	}
	pos := s.Prim.WorldPos()
	for h, r := range targets {
		if distanceSq(pos, r.pos) <= float32(r.rng*r.rng) {
			s.EnqueueEvent("at_target", IntVal(h), PrimVecToVal(r.pos), PrimVecToVal(pos))
		} else {
			s.EnqueueEvent("not_at_target")
		}
	}
	s.Prim.Lock()
	rot := s.Prim.Rot
	s.Prim.Unlock()
	for h, r := range rots {
		if rotWithin(rot, r.rot, r.angle) {
			s.EnqueueEvent("at_rot_target", IntVal(h), PrimRotToVal(r.rot), PrimRotToVal(rot))
		} else {
			s.EnqueueEvent("not_at_rot_target")
		}
	}
}

// rotWithin reports whether rotations a and b differ by at most angle radians.
func rotWithin(a, b Rotation, angle float64) bool {
	dot := float64(a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3])
	if dot < 0 {
		dot = -dot
	}
	if dot > 1 {
		dot = 1
	}
	return 2*math.Acos(dot) <= angle
}

// castRay does a segment-vs-bounding-sphere cast against every world object
// (excluding the caster), returning the SL llCastRay result list: [key, hitpos]
// per hit (nearest first), capped at maxHits, with the hit count appended.
func (s *Sim) castRay(start, end Vector, maxHits int) []Value {
	type hit struct {
		key string
		pos Vector
		d   float32
	}
	var hits []hit
	if s.World != nil {
		dir := Vector{end[0] - start[0], end[1] - start[1], end[2] - start[2]}
		segLen := vlen(dir)
		for _, obj := range s.World.snapshot() {
			if obj == s.Object || len(obj.Prims) == 0 {
				continue
			}
			rb := obj.Prims[0].Base()
			rb.Lock()
			c, size := rb.Pos, rb.Size
			rb.Unlock()
			radius := vlen(Vector{size[0] / 2, size[1] / 2, size[2] / 2})
			if t, ok := segSphere(start, dir, segLen, c, radius); ok {
				hp := Vector{start[0] + dir[0]*t, start[1] + dir[1]*t, start[2] + dir[2]*t}
				hits = append(hits, hit{rb.UUID, hp, t})
			}
		}
	}
	// Nearest first.
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].d < hits[j-1].d; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	if maxHits < 1 {
		maxHits = 1
	}
	if len(hits) > maxHits {
		hits = hits[:maxHits]
	}
	out := make([]Value, 0, len(hits)*2+1)
	for _, h := range hits {
		out = append(out, KeyVal(h.key), PrimVecToVal(h.pos))
	}
	return append(out, IntVal(int32(len(hits))))
}

// segSphere returns the nearest intersection parameter t in [0,1] of the segment
// start + t*dir (length segLen) with the sphere (center, radius).
func segSphere(start, dir Vector, segLen float32, center Vector, radius float32) (float32, bool) {
	if segLen == 0 {
		return 0, false
	}
	// Normalize direction.
	ux, uy, uz := dir[0]/segLen, dir[1]/segLen, dir[2]/segLen
	ox, oy, oz := start[0]-center[0], start[1]-center[1], start[2]-center[2]
	b := ox*ux + oy*uy + oz*uz
	c := ox*ox + oy*oy + oz*oz - radius*radius
	disc := b*b - c
	if disc < 0 {
		return 0, false
	}
	dist := -b - float32(math.Sqrt(float64(disc)))
	if dist < 0 || dist > segLen {
		return 0, false
	}
	return dist / segLen, true
}

func vlen(v Vector) float32 {
	return float32(math.Sqrt(float64(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])))
}

// addPhysicsBuiltins registers the G18 physics/motion functions.
func addPhysicsBuiltins(m map[string]func(*Sim, []Value) Value) {
	noop := func(_ *Sim, _ []Value) Value { return Value{} }
	for _, n := range []string{
		"llApplyImpulse", "llApplyRotationalImpulse", "llSetForceAndTorque",
		"llMoveToTarget", "llStopMoveToTarget", "llLookAt", "llRotLookAt",
		"llStopLookAt", "llSetHoverHeight", "llStopHover", "llSetKeyframedMotion",
		"llPushObject",
	} {
		m[n] = noop
	}

	setVec := func(field func(*PrimBase) *Vector) func(*Sim, []Value) Value {
		return func(s *Sim, args []Value) Value {
			v := varg(args, 0)
			s.Prim.Lock()
			*field(s.Prim) = Vector{float32(v[0]), float32(v[1]), float32(v[2])}
			s.Prim.Unlock()
			return Value{}
		}
	}
	getVec := func(field func(*PrimBase) Vector) func(*Sim, []Value) Value {
		return func(s *Sim, _ []Value) Value {
			s.Prim.Lock()
			v := field(s.Prim)
			s.Prim.Unlock()
			return PrimVecToVal(v)
		}
	}
	m["llSetVelocity"] = setVec(func(p *PrimBase) *Vector { return &p.Velocity })
	m["llSetAngularVelocity"] = setVec(func(p *PrimBase) *Vector { return &p.AngularVel })
	m["llGetVel"] = getVec(func(p *PrimBase) Vector { return p.Velocity })
	m["llGetOmega"] = getVec(func(p *PrimBase) Vector { return p.AngularVel })
	m["llGetAccel"] = func(_ *Sim, _ []Value) Value { return VectorVal(0, 0, 0) }

	m["llGetMass"] = func(s *Sim, _ []Value) Value { return FloatVal(objectMass(s.fullPrim())) }
	// llGetMassMKS reports kilograms == llGetMass * 100 (in-world validated).
	m["llGetMassMKS"] = func(s *Sim, _ []Value) Value { return FloatVal(objectMass(s.fullPrim()) * 100.0) }
	m["llGetObjectMass"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if prim, agent := s.World.Resolve(sarg(args, 0)); prim != nil {
				return FloatVal(objectMass(prim))
			} else if agent != nil {
				return FloatVal(80.0) // a default avatar mass
			}
			return FloatVal(0) // key resolves to nothing in this region
		}
		// No World: the only object is our own prim.
		if sarg(args, 0) != s.Prim.UUID {
			return FloatVal(0)
		}
		return FloatVal(objectMass(s.fullPrim()))
	}
	m["llGetCenterOfMass"] = getVec(func(p *PrimBase) Vector { return p.Pos })
	m["llGetEnergy"] = func(_ *Sim, _ []Value) Value { return FloatVal(1.0) }
	// llGetPhysicsMaterial is [gravity multiplier, restitution, friction, density].
	m["llGetPhysicsMaterial"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		var out []Value
		for _, x := range s.Prim.physicsMaterial() {
			out = append(out, FloatVal(float64(x)))
		}
		return ListVal(out)
	}
	// llSetPhysicsMaterial(mask, gravity, restitution, friction, density) sets the
	// ones in mask; one out of range is left alone (measured 2026-12-22, set.probe).
	m["llSetPhysicsMaterial"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		mat := s.Prim.physicsMaterial()
		for i, r := range [4]struct {
			bit    int32
			lo, hi float64
		}{{GRAVITY_MULTIPLIER, -1, 28}, {RESTITUTION, 0, 1}, {FRICTION, 0, 255}, {DENSITY, 1, 22587}} {
			if x := farg(args, i+1); iarg(args, 0)&r.bit != 0 && x >= r.lo && x <= r.hi {
				mat[i] = float32(x)
			}
		}
		s.Prim.material = &mat
		return Value{}
	}
	m["llCastRay"] = func(s *Sim, args []Value) Value {
		maxHits := 1
		params := larg(args, 2)
		for i := 0; i+1 < len(params); i += 2 {
			if params[i].ToInt().ival == 3 { // RC_MAX_HITS
				maxHits = int(params[i+1].ToInt().ival)
			}
		}
		return ListVal(s.castRay(ValToPrimVec(args[0]), ValToPrimVec(args[1]), maxHits))
	}

	m["llTarget"] = func(s *Sim, args []Value) Value {
		v := varg(args, 0)
		s.schedMu.Lock()
		if s.targets == nil {
			s.targets = map[int32]targetReg{}
		}
		s.nextTarget++
		h := s.nextTarget
		s.targets[h] = targetReg{Vector{float32(v[0]), float32(v[1]), float32(v[2])}, farg(args, 1)}
		s.schedMu.Unlock()
		return IntVal(h)
	}
	m["llTargetRemove"] = func(s *Sim, args []Value) Value {
		s.schedMu.Lock()
		delete(s.targets, iarg(args, 0))
		s.schedMu.Unlock()
		return Value{}
	}
	m["llRotTarget"] = func(s *Sim, args []Value) Value {
		r := rarg(args, 0)
		s.schedMu.Lock()
		if s.rotTargets == nil {
			s.rotTargets = map[int32]rotTargetReg{}
		}
		s.nextTarget++
		h := s.nextTarget
		s.rotTargets[h] = rotTargetReg{Rotation{float32(r[0]), float32(r[1]), float32(r[2]), float32(r[3])}, farg(args, 1)}
		s.schedMu.Unlock()
		return IntVal(h)
	}
	m["llRotTargetRemove"] = func(s *Sim, args []Value) Value {
		s.schedMu.Lock()
		delete(s.rotTargets, iarg(args, 0))
		s.schedMu.Unlock()
		return Value{}
	}
}
