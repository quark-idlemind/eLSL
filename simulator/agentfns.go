package simulator

import "time"

// Helpers behind the Category F builtins: the OBJECT_* detail readers for prims
// and agents (llGetObjectDetails resolves either kind), plus agent attachment
// queries.

// detailTime is the form of OBJECT_CREATION_TIME and OBJECT_REZ_TIME.
const detailTime = "2006-01-02T15:04:05.000000Z"

// primObjectDetails returns the llGetObjectDetails values for a prim, in the
// order of params.  rezzed is when the object came into the world.
func primObjectDetails(target Prim, params []Value, rezzed time.Time) []Value {
	pb := target.Base()
	pb.Lock()
	name := pb.Name
	desc := pb.Desc
	pos := pb.Pos
	rot := pb.Rot
	size := pb.Size
	text, textColor, textAlpha := pb.Text, pb.TextColor, pb.TextAlpha
	health := pb.Health
	param := func(code int32) Value { return primParams[code].get(target, -1)[0] }
	material, temp, click := param(PRIM_MATERIAL), param(PRIM_TEMP_ON_REZ), param(PRIM_CLICK_ACTION)
	status := pb.StatusFlags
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
	// sim.go.  A code that is not known gives OBJECT_UNKNOWN_DETAIL (-1), and
	// an element that is not an integer nothing (measured 2026-12-22).
	result := make([]Value, 0, len(params))
	for _, p := range params {
		if p.kind != KInt {
			continue
		}
		switch p.ival {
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
			result = append(result, boolVal(status&STATUS_PHYSICS != 0))
		case OBJECT_PHANTOM:
			result = append(result, boolVal(status&STATUS_PHANTOM != 0))
		case OBJECT_PRIM_EQUIVALENCE:
			result = append(result, IntVal(int32(primCount)))
		case OBJECT_OMEGA:
			result = append(result, VectorVal(0, 0, 0))
		case OBJECT_TEXT:
			result = append(result, StringVal(text))
		case OBJECT_TEMP_ON_REZ:
			result = append(result, temp)
		case OBJECT_CLICK_ACTION:
			result = append(result, click)
		case OBJECT_BODY_SHAPE_TYPE: // -1.0 for any non-avatar prim
			result = append(result, FloatVal(-1.0))
		case OBJECT_PRIM_COUNT:
			result = append(result, IntVal(int32(primCount)))
		case OBJECT_TOTAL_INVENTORY_COUNT:
			result = append(result, IntVal(int32(invCount)))
		case OBJECT_SCALE:
			result = append(result, PrimVecToVal(size))
		// The costs are those of a plain box (details.lsl).
		case OBJECT_SERVER_COST:
			result = append(result, FloatVal(0.5*float64(primCount)))
		case OBJECT_STREAMING_COST:
			result = append(result, FloatVal(0.05*float64(primCount)))
		case OBJECT_PHYSICS_COST:
			result = append(result, FloatVal(float64(primCount)))
		case OBJECT_REZZER_KEY:
			result = append(result, KeyVal(owner))
		case OBJECT_CREATION_TIME, OBJECT_REZ_TIME:
			result = append(result, StringVal(rezzed.UTC().Format(detailTime)))
		case OBJECT_ACCOUNT_LEVEL:
			result = append(result, IntVal(-1))
		case OBJECT_MATERIAL:
			result = append(result, material)
		case OBJECT_MASS: // in kilograms
			result = append(result, FloatVal(objectMass(target)*100))
		case OBJECT_TEXT_COLOR:
			result = append(result, PrimVecToVal(textColor))
		case OBJECT_TEXT_ALPHA:
			result = append(result, FloatVal(float64(textAlpha)))
		case OBJECT_HEALTH:
			result = append(result, FloatVal(float64(health)))
		case OBJECT_PERMS, OBJECT_PERMS_COMBINED:
			result = append(result, IntVal(int32(pb.permMask(MASK_OWNER))))
		default:
			result = append(result, otherDetail(p.ival))
		}
	}
	return result
}

// lastObjectDetail is the highest OBJECT_* code of llGetObjectDetails.
const lastObjectDetail = OBJECT_VOLUME_DETECT

// otherDetail is an OBJECT_* value that is not modeled: 0 in the type SL gives it,
// or OBJECT_UNKNOWN_DETAIL for a code SL has not.
func otherDetail(code int32) Value {
	if code < OBJECT_NAME || code > lastObjectDetail {
		return IntVal(OBJECT_UNKNOWN_DETAIL)
	}
	switch code {
	case OBJECT_SCRIPT_TIME, OBJECT_SERVER_COST, OBJECT_STREAMING_COST, OBJECT_PHYSICS_COST,
		OBJECT_CHARACTER_TIME, OBJECT_HOVER_HEIGHT, OBJECT_BODY_SHAPE_TYPE, OBJECT_MASS, OBJECT_DAMAGE:
		return FloatVal(0)
	case OBJECT_LAST_OWNER_ID:
		return KeyVal(NullKey)
	case OBJECT_GROUP_TAG:
		return StringVal("")
	case OBJECT_OMEGA, OBJECT_SCALE, OBJECT_TEXT_COLOR:
		return VectorVal(0, 0, 0)
	}
	return IntVal(0)
}

// agentObjectDetails returns the llGetObjectDetails values for an avatar, in the
// order of params.  Avatars own themselves, have no creator, and report their
// own UUID as their root.  Unknown codes are as in primObjectDetails.
func agentObjectDetails(a *Agent, params []Value) []Value {
	a.Lock()
	name := a.Name
	pos := a.Pos
	rot := a.Rot
	vel := a.Velocity
	group := a.Group
	health := a.Health
	if !a.healthSet {
		health = defaultHealth
	}
	a.Unlock()

	result := make([]Value, 0, len(params))
	for _, p := range params {
		if p.kind != KInt {
			continue
		}
		switch p.ival {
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
		case OBJECT_PRIM_EQUIVALENCE, OBJECT_PATHFINDING_TYPE:
			result = append(result, IntVal(1)) // the type is OPT_AVATAR
		case OBJECT_RENDER_WEIGHT:
			result = append(result, IntVal(-1))
		case OBJECT_REZZER_KEY:
			result = append(result, KeyVal(a.UUID))
		case OBJECT_HEALTH:
			result = append(result, FloatVal(float64(health)))
		case OBJECT_MATERIAL:
			result = append(result, IntVal(PRIM_MATERIAL_FLESH))
		case OBJECT_PERMS, OBJECT_PERMS_COMBINED:
			result = append(result, IntVal(int32(defaultObjectPerms[MASK_OWNER])))
		case OBJECT_CREATION_TIME, OBJECT_REZ_TIME, OBJECT_TEXT, OBJECT_GROUP_TAG:
			result = append(result, StringVal(""))
		case OBJECT_TEXT_ALPHA:
			result = append(result, FloatVal(1))
		default:
			result = append(result, otherDetail(p.ival))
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
