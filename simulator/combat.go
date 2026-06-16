package simulator

// Phase 5 G19: combat / damage.  Health lives on prims (PrimBase.Health) and
// agents (Agent.Health), defaulting to 100 until set.  llDamage subtracts from
// the target; an object reduced to <= 0 fires on_death and is removed, mirroring
// SL's lethal-damage behavior.  There is no collision pipeline, so llSetDamage /
// llAdjustDamage only store / no-op.

const defaultHealth = 100.0

// primHealth returns a prim's current health (100 until set).
func primHealth(pb *PrimBase) float32 {
	pb.Lock()
	defer pb.Unlock()
	if !pb.healthSet {
		return defaultHealth
	}
	return pb.Health
}

// agentHealth returns an agent's current health (100 until set).
func agentHealth(a *Agent) float32 {
	a.Lock()
	defer a.Unlock()
	if !a.healthSet {
		return defaultHealth
	}
	return a.Health
}

// applyDamage subtracts amount of damage from the keyed entity.  An object whose
// health reaches 0 fires on_death on its scripts and is destroyed.
func (s *Sim) applyDamage(id string, amount float32) {
	if s.World == nil || amount <= 0 {
		return
	}
	prim, agent := s.World.Resolve(id)
	switch {
	case agent != nil:
		agent.Lock()
		h := defaultHealth
		if agent.healthSet {
			h = float64(agent.Health)
		}
		h -= float64(amount)
		if h < 0 {
			h = 0
		}
		agent.Health = float32(h)
		agent.healthSet = true
		agent.Unlock()
	case prim != nil:
		root := prim.Base().Object.Prims[0].Base()
		root.Lock()
		h := defaultHealth
		if root.healthSet {
			h = float64(root.Health)
		}
		h -= float64(amount)
		if h < 0 {
			h = 0
		}
		root.Health = float32(h)
		root.healthSet = true
		dead := h <= 0
		obj := root.Object
		root.Unlock()
		if dead {
			root.DeliverEvent("on_death")
			destroyObject(s.World, obj)
		}
	}
}

// addCombatBuiltins registers the G19 combat functions.
func addCombatBuiltins(m map[string]func(*Sim, []Value) Value) {
	m["llSetDamage"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		s.Prim.Damage = float32(farg(args, 0))
		s.Prim.Unlock()
		return Value{}
	}
	m["llDamage"] = func(s *Sim, args []Value) Value {
		s.applyDamage(sarg(args, 0), float32(farg(args, 1)))
		return Value{}
	}
	// llAdjustDamage only has meaning inside an on_damage handler, which the
	// headless sim never fires, so it is a no-op.
	m["llAdjustDamage"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llGetHealth"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if prim, agent := s.World.Resolve(sarg(args, 0)); prim != nil {
				return FloatVal(float64(primHealth(prim.Base().Object.Prims[0].Base())))
			} else if agent != nil {
				return FloatVal(float64(agentHealth(agent)))
			}
		}
		return FloatVal(0)
	}
	// llDetectedDamage reads the detection context; with no damage pipeline it
	// returns an empty list.
	m["llDetectedDamage"] = func(_ *Sim, _ []Value) Value { return ListVal(nil) }
}
