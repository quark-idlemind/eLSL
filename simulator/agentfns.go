package simulator

// Helpers behind the Category F builtins: the OBJECT_* detail readers for prims
// and agents (llGetObjectDetails resolves either kind), plus agent attachment
// queries.

// primObjectDetails returns the llGetObjectDetails values for a prim, in the
// order of params.  Unknown codes yield 0, matching SL.
func primObjectDetails(target Prim, params []Value) []Value {
	pb := target.Base()
	pb.Lock()
	name := pb.Name
	desc := pb.Desc
	pos := pb.Pos
	rot := pb.Rot
	size := pb.Size
	owner := pb.Owner
	group := pb.Group
	creator := pb.Creator
	obj := pb.Object
	invCount := len(pb.Inventory)
	pb.Unlock()

	primCount := 1
	if obj != nil && len(obj.Prims) > 0 {
		primCount = len(obj.Prims)
	}

	// OBJECT_* codes are the real-SL numbering (ground-truthed 2026-06-17,
	// sl_bench/verify-rezzed-objconsts.lsl), matching the constant table in
	// sim.go.  Unknown codes yield 0, matching SL.
	result := make([]Value, 0, len(params))
	for _, p := range params {
		switch p.ToInt().ival {
		case OBJECT_NAME:
			result = append(result, StringVal(name))
		case OBJECT_DESC:
			result = append(result, StringVal(desc))
		case OBJECT_POS:
			result = append(result, PrimVecToVal(pos))
		case OBJECT_ROT:
			result = append(result, PrimRotToVal(rot))
		case OBJECT_VELOCITY:
			result = append(result, VectorVal(0, 0, 0))
		case OBJECT_OWNER:
			result = append(result, KeyVal(owner))
		case OBJECT_GROUP:
			result = append(result, KeyVal(group))
		case OBJECT_CREATOR:
			if creator != "" {
				result = append(result, KeyVal(creator))
			} else {
				result = append(result, KeyVal(owner))
			}
		case OBJECT_RUNNING_SCRIPT_COUNT:
			result = append(result, IntVal(1))
		case OBJECT_TOTAL_SCRIPT_COUNT:
			result = append(result, IntVal(1))
		case OBJECT_SCRIPT_MEMORY:
			result = append(result, IntVal(65536))
		case OBJECT_SCRIPT_TIME:
			result = append(result, FloatVal(0.0))
		case OBJECT_ROOT: // UUID is read-only, no lock needed
			if obj != nil && len(obj.Prims) > 0 {
				result = append(result, KeyVal(obj.Prims[0].Base().UUID))
			} else {
				result = append(result, KeyVal(pb.UUID))
			}
		case OBJECT_PHYSICS:
			result = append(result, IntVal(0))
		case OBJECT_PHANTOM:
			result = append(result, IntVal(0))
		case OBJECT_TEMP_ON_REZ:
			result = append(result, IntVal(0))
		case OBJECT_BODY_SHAPE_TYPE: // -1.0 for any non-avatar prim
			result = append(result, FloatVal(-1.0))
		case OBJECT_PRIM_COUNT:
			result = append(result, IntVal(int32(primCount)))
		case OBJECT_TOTAL_INVENTORY_COUNT:
			result = append(result, IntVal(int32(invCount)))
		case OBJECT_SCALE:
			result = append(result, PrimVecToVal(size))
		default:
			result = append(result, IntVal(0))
		}
	}
	return result
}

// agentObjectDetails returns the llGetObjectDetails values for an avatar, in the
// order of params.  Avatars own themselves, have no creator, and report their
// own UUID as their root.  Unknown codes yield 0.
func agentObjectDetails(a *Agent, params []Value) []Value {
	a.Lock()
	name := a.Name
	pos := a.Pos
	rot := a.Rot
	vel := a.Velocity
	group := a.Group
	a.Unlock()

	result := make([]Value, 0, len(params))
	for _, p := range params {
		switch p.ToInt().ival {
		case OBJECT_NAME:
			result = append(result, StringVal(name))
		case OBJECT_DESC:
			result = append(result, StringVal(""))
		case OBJECT_POS:
			result = append(result, PrimVecToVal(pos))
		case OBJECT_ROT:
			result = append(result, PrimRotToVal(rot))
		case OBJECT_VELOCITY:
			result = append(result, PrimVecToVal(vel))
		case OBJECT_OWNER: // avatars own themselves
			result = append(result, KeyVal(a.UUID))
		case OBJECT_GROUP:
			result = append(result, KeyVal(group))
		case OBJECT_CREATOR: // avatars have no creator
			result = append(result, KeyVal(NullKey))
		case OBJECT_ROOT: // an unsat avatar is its own root
			result = append(result, KeyVal(a.UUID))
		default:
			result = append(result, IntVal(0))
		}
	}
	return result
}

// agentInfo computes the llGetAgentInfo bit mask for an agent by scanning the
// world for objects attached to it.
func (w *World) agentInfo(a *Agent) int32 {
	var info int32
	for _, obj := range w.snapshot() {
		if att, _ := obj.Attachment(); att == a {
			info |= AgentAttachments
			if objectHasScript(obj) {
				info |= AgentScripted
			}
		}
	}
	return info
}

// objectHasScript reports whether any prim in obj carries a script item.
func objectHasScript(obj *Object) bool {
	for _, prim := range obj.Prims {
		pb := prim.Base()
		pb.Lock()
		for _, item := range pb.Inventory {
			if item.Type == InventoryScript {
				pb.Unlock()
				return true
			}
		}
		pb.Unlock()
	}
	return false
}
