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
	owner := pb.Owner
	group := pb.Group
	creator := pb.Creator
	obj := pb.Object
	pb.Unlock()

	result := make([]Value, 0, len(params))
	for _, p := range params {
		switch p.ToInt().ival {
		case 1: // OBJECT_NAME
			result = append(result, StringVal(name))
		case 2: // OBJECT_DESC
			result = append(result, StringVal(desc))
		case 3: // OBJECT_POS
			result = append(result, PrimVecToVal(pos))
		case 4: // OBJECT_ROT
			result = append(result, PrimRotToVal(rot))
		case 5: // OBJECT_VELOCITY
			result = append(result, VectorVal(0, 0, 0))
		case 6: // OBJECT_OWNER
			result = append(result, KeyVal(owner))
		case 7: // OBJECT_GROUP
			result = append(result, KeyVal(group))
		case 8: // OBJECT_CREATOR
			if creator != "" {
				result = append(result, KeyVal(creator))
			} else {
				result = append(result, KeyVal(owner))
			}
		case 9: // OBJECT_RUNNING_SCRIPT_COUNT
			result = append(result, IntVal(1))
		case 10: // OBJECT_TOTAL_SCRIPT_COUNT
			result = append(result, IntVal(1))
		case 11: // OBJECT_SCRIPT_MEMORY
			result = append(result, IntVal(65536))
		case 13: // OBJECT_ROOT -- UUID is read-only, no lock needed
			if obj != nil && len(obj.Prims) > 0 {
				result = append(result, KeyVal(obj.Prims[0].Base().UUID))
			} else {
				result = append(result, KeyVal(pb.UUID))
			}
		case 16: // OBJECT_PHYSICS
			result = append(result, IntVal(0))
		case 17: // OBJECT_PHANTOM
			result = append(result, IntVal(0))
		case 18: // OBJECT_TEMP_ON_REZ
			result = append(result, IntVal(0))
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
		case 1: // OBJECT_NAME
			result = append(result, StringVal(name))
		case 2: // OBJECT_DESC
			result = append(result, StringVal(""))
		case 3: // OBJECT_POS
			result = append(result, PrimVecToVal(pos))
		case 4: // OBJECT_ROT
			result = append(result, PrimRotToVal(rot))
		case 5: // OBJECT_VELOCITY
			result = append(result, PrimVecToVal(vel))
		case 6: // OBJECT_OWNER -- avatars own themselves
			result = append(result, KeyVal(a.UUID))
		case 7: // OBJECT_GROUP
			result = append(result, KeyVal(group))
		case 8: // OBJECT_CREATOR -- avatars have no creator
			result = append(result, KeyVal(NullKey))
		case 13: // OBJECT_ROOT -- an unsat avatar is its own root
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
