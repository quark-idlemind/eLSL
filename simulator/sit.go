package simulator

// Phase 3 G12: the sit system.  Each prim records the avatar sitting on it
// (PrimBase.SeatedAgent) plus its sit target and pie-menu button labels.  With
// no avatar interaction in a headless sim, llSitOnLink seats an agent directly
// so the relation is observable and testable.

// seatAgent records that agent is sitting on prim p, returning false if there is
// no such agent in the world.
func (s *Sim) seatAgent(p Prim, agentID string) bool {
	if s.World == nil || s.World.FindAgent(agentID) == nil {
		return false
	}
	pb := p.Base()
	pb.Lock()
	pb.SeatedAgent = agentID
	pb.Unlock()
	return true
}

// unseatAgent stands agentID up from whichever prim of this object it sits on.
func (s *Sim) unseatAgent(agentID string) {
	if s.Object == nil {
		return
	}
	for _, p := range s.Object.Prims {
		pb := p.Base()
		pb.Lock()
		if pb.SeatedAgent == agentID {
			pb.SeatedAgent = ""
		}
		pb.Unlock()
	}
}

// seatedOn returns the avatar sitting on p (its SeatedAgent), or NullKey.
func seatedOn(p Prim) string {
	if p == nil {
		return NullKey
	}
	pb := p.Base()
	pb.Lock()
	defer pb.Unlock()
	if pb.SeatedAgent == "" {
		return NullKey
	}
	return pb.SeatedAgent
}
