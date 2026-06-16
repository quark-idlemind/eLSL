package simulator

// Phase 5 G21: pathfinding / characters.  The headless region has no navmesh,
// so the character lifecycle and steering calls are no-ops.  llNavigateTo moves
// the object straight to its goal and reports path_update(PU_GOAL_REACHED) as a
// token simulation; the path queries return trivial straight-line answers.

// PU_GOAL_REACHED is the path_update type reported by llNavigateTo.
const puGoalReached = 1

// addPathfindingBuiltins registers the G21 character/navigation functions.
func addPathfindingBuiltins(m map[string]func(*Sim, []Value) Value) {
	noop := func(_ *Sim, _ []Value) Value { return Value{} }
	for _, n := range []string{
		"llCreateCharacter", "llUpdateCharacter", "llDeleteCharacter",
		"llPursue", "llEvade", "llFleeFrom", "llWanderWithin", "llPatrolPoints",
		"llExecCharacterCmd",
	} {
		m[n] = noop
	}

	// llNavigateTo moves the object straight to the goal and reports arrival.
	m["llNavigateTo"] = func(s *Sim, args []Value) Value {
		v := varg(args, 0)
		root := s.Object.Prims[0].Base()
		root.Lock()
		root.Pos = Vector{float32(v[0]), float32(v[1]), float32(v[2])}
		root.Unlock()
		s.EnqueueEvent("path_update", IntVal(puGoalReached), ListVal(nil))
		return Value{}
	}

	// llGetClosestNavPoint returns the queried point (flat, walkable everywhere).
	m["llGetClosestNavPoint"] = func(_ *Sim, args []Value) Value {
		return ListVal([]Value{PrimVecToVal(ValToPrimVec(args[0]))})
	}

	// llGetStaticPath returns a straight start->end path with a success status.
	m["llGetStaticPath"] = func(_ *Sim, args []Value) Value {
		return ListVal([]Value{
			PrimVecToVal(ValToPrimVec(args[0])),
			PrimVecToVal(ValToPrimVec(args[1])),
			IntVal(0), // 0 = path found
		})
	}
}
