package simulator

// Phase 2 support: direct extensions of the existing world (E), agent (F),
// permission (D), and prim-param (B) mechanisms -- rez/lifecycle extras, script
// and object management, avatar data + the dataserver request pattern, and
// geometry helpers.  Builtins are registered in builtins.go; this file holds
// the shared state helpers.

// defaultObjectPerms is the SL default object permission mask (full owner).
var defaultObjectPerms = [5]int{
	MaskBase:     PermAll,
	MaskOwner:    PermAll,
	MaskGroup:    0,
	MaskEveryone: 0,
	MaskNext:     PermMove | PermTransfer, // measured on a new prim, 2026-12-22
}

// permMask returns the object's permission for a MASK_* category.
func (p *PrimBase) permMask(cat int) int {
	p.Lock()
	defer p.Unlock()
	perms := defaultObjectPerms
	if p.objectPerms != nil {
		perms = *p.objectPerms
	}
	if cat < 0 || cat >= len(perms) {
		return 0
	}
	return perms[cat]
}

// setPermMask sets the object's permission for a MASK_* category.
func (p *PrimBase) setPermMask(cat, val int) {
	p.Lock()
	defer p.Unlock()
	if p.objectPerms == nil {
		d := defaultObjectPerms
		p.objectPerms = &d
	}
	if cat >= 0 && cat < len(p.objectPerms) {
		p.objectPerms[cat] = val
	}
}

// dataserverRequest fires an asynchronous query: it returns a fresh query key
// immediately and enqueues a dataserver(query_id, result) event back to this
// script (Phase 2 G8).  The simulator computes the result synchronously, so the
// event is queued right away.
func (s *Sim) dataserverRequest(result string) Value {
	qid := NewUUID()
	s.EnqueueEvent("dataserver", KeyVal(qid), StringVal(result))
	return KeyVal(qid)
}

// scriptInPrim returns the script named name running in this prim, or nil.
func (s *Sim) scriptInPrim(name string) *Sim {
	pb := s.Prim
	pb.Lock()
	defer pb.Unlock()
	for _, sim := range pb.Scripts {
		if sim.ScriptName == name {
			return sim
		}
	}
	return nil
}

// needScript is needAsset for a script of the prim, running or stopped.
func (s *Sim) needScript(name string) {
	if s.scriptInPrim(name) != nil {
		return
	}
	s.Prim.Lock()
	i := invFindItem(s.Prim, name)
	found := i >= 0 && s.Prim.Inventory[i].Type == InventoryScript
	s.Prim.Unlock()
	if !found {
		s.missing()
	}
}

// objectPrimKey returns the key of the link-th prim in obj (0 or LINK_ROOT for a
// single-prim object's only prim; 1-based for multi-prim), or "" if out of range.
func objectPrimKey(obj *Object, link int32) string {
	if obj == nil {
		return ""
	}
	prims := obj.Prims
	if len(prims) == 1 {
		if link == 0 || link == 1 {
			return prims[0].Base().UUID
		}
		return ""
	}
	if link < 1 || int(link) > len(prims) {
		return ""
	}
	return prims[link-1].Base().UUID
}

// objectSize returns the root prim's size of obj.
func objectSize(obj *Object) Vector {
	if obj == nil || len(obj.Prims) == 0 {
		return Vector{}
	}
	root := obj.Prims[0].Base()
	root.Lock()
	sz := root.Size
	root.Unlock()
	return sz
}

// scaleLimits returns the max and min uniform scale factors for size, holding
// every dimension within SL's [0.01, 64] metre prim bounds.
func scaleLimits(size Vector) (maxF, minF float64) {
	maxDim, minDim := float64(size[0]), float64(size[0])
	for _, d := range []float32{size[1], size[2]} {
		if float64(d) > maxDim {
			maxDim = float64(d)
		}
		if float64(d) < minDim {
			minDim = float64(d)
		}
	}
	if maxDim <= 0 {
		maxDim = 0.01
	}
	if minDim <= 0 {
		minDim = 0.01
	}
	return 64.0 / maxDim, 0.01 / minDim
}

// scaleObjectBy multiplies every prim's size in obj by factor, if the result
// keeps all dimensions within [0.01, 64].  Returns false (no change) otherwise.
func scaleObjectBy(obj *Object, factor float64) bool {
	if obj == nil || factor <= 0 {
		return false
	}
	for _, p := range obj.Prims {
		pb := p.Base()
		pb.Lock()
		for _, d := range pb.Size {
			nd := float64(d) * factor
			if nd < 0.01 || nd > 64.0 {
				pb.Unlock()
				return false
			}
		}
		pb.Unlock()
	}
	for _, p := range obj.Prims {
		pb := p.Base()
		pb.Lock()
		pb.Size = Vector{pb.Size[0] * float32(factor), pb.Size[1] * float32(factor), pb.Size[2] * float32(factor)}
		pb.Unlock()
	}
	return true
}

// parseRezParams pulls the position, rotation, and start parameter out of an
// llRezObjectWithParams parameter list ([REZ_POS, vector, REZ_ROT, rotation,
// REZ_PARAM, integer, ...]); unrecognized [code, value] pairs are skipped.
func parseRezParams(params []Value, defPos [3]float64, defRot [4]float64) (pos [3]float64, rot [4]float64, param int32) {
	pos, rot = defPos, defRot
	for i := 0; i+1 < len(params); i += 2 {
		switch params[i].ToInt().ival {
		case rezPos:
			pos = params[i+1].ToVector().vval
		case rezRot:
			rot = params[i+1].ToRotation().rval
		case rezParam:
			param = params[i+1].ToInt().ival
		}
	}
	return
}

// giveAgentInventory moves a copy of the named item from this prim into agent's
// inventory (scripts arrive disabled), mirroring giveInventory.  Returns false
// if the item is not in this prim.
func (s *Sim) giveAgentInventory(agent *Agent, name string) bool {
	pb := s.Prim
	pb.Lock()
	idx := invFindItem(pb, name)
	if idx < 0 {
		pb.Unlock()
		return false
	}
	item := pb.Inventory[idx]
	pb.Unlock()
	if item.Type == InventoryScript {
		item.Disabled = true
	}
	item.UUID = NewUUID()
	agent.Lock()
	agent.Inventory = append(agent.Inventory, item)
	agent.Unlock()
	return true
}

// remoteLoadScriptPin copies the named script from this prim into the target
// prim when the access pin matches, mirroring SL's llRemoteLoadScriptPin.  A
// running load starts the script; otherwise it arrives disabled.  The scripts
// that were ALREADY in the target receive changed(CHANGED_INVENTORY).
//
// What the arriving script sees was measured in live SL 2026-08-03 over 13
// deliveries (V5, LOCAL/inworld-tasks/V5-results.md): it runs state_entry and
// nothing else.  There is NO on_rez -- delivery is not a rez -- and no
// changed(CHANGED_INVENTORY) for its own arrival, yet llGetStartParameter
// returns the value the sender passed, so the parameter is seeded without an
// event to carry it (World.StartScriptParam).  The parameter is stored with
// the inventory ITEM (InventoryItem.StartParam), so a script delivered with
// running=FALSE and started by hand later (World.StartStoppedScript) still
// reads it (D58).
//
// Delivery over a script of the same name REPLACES it: the old item is
// overwritten and the old running instance is destroyed with everything it had
// pending (D59); the replaced script is not among those told about the change.
//
// The failure paths are quiet in a different way each time, and all three are
// SL's, verbatim: a bad pin (including pin 0, and a target that never set one)
// says "Task 'A' trying to illegally load script onto task 'B'!" on the
// SENDER's DEBUG_CHANNEL, a missing inventory item says "Missing inventory
// item 'x'.", and a target key that names nobody says NOTHING AT ALL -- the
// failure mode to fear, since a mistyped key produces no message anywhere.
// None of them is visible to a script or stops the sender.
func (s *Sim) remoteLoadScriptPin(targetID, name string, pin int32, running bool, startParam int32) {
	if s.World == nil {
		return
	}
	target := s.World.FindPrim(targetID)
	if target == nil {
		return // SL is silent about a target key that names nothing
	}
	tb := target.Base()
	tb.Lock()
	tpin := tb.ScriptPin
	tb.Unlock()
	if pin == 0 || pin != tpin {
		shoutDebug(s, "Task '"+taskName(s.Prim)+"' trying to illegally load script onto task '"+taskName(tb)+"'!")
		return
	}
	pb := s.Prim
	pb.Lock()
	idx := invFindItem(pb, name)
	if idx < 0 || pb.Inventory[idx].Type != InventoryScript {
		pb.Unlock()
		shoutDebug(s, "Missing inventory item '"+name+"'.")
		return
	}
	item := pb.Inventory[idx]
	pb.Unlock()
	item.UUID = NewUUID()
	item.Disabled = !running
	// SL keeps the parameter with the ITEM, so a script delivered stopped still
	// has it when somebody starts it later (D58).
	item.StartParam = startParam
	// llGetTime of a script started later counts from the delivery, not from
	// the start: measured in live SL 2026-12-13 (D75, D77, 3 runs), a script
	// delivered stopped and started 5 s later read 8.9 s in its state_entry,
	// and a reset by another script while it was stopped changed nothing.
	item.Arrived, item.HasArrived = s.clockNow(), !running

	tb.Lock()
	if i := invFindItem(tb, item.Name); i >= 0 {
		tb.Inventory[i] = item
	} else {
		tb.Inventory = append(tb.Inventory, item)
	}
	// A script already under this name is REPLACED, not joined: its item is
	// gone, and so is the running instance (D59).  Take it out of the prim
	// first, so what is left is exactly who hears the changed.
	var replaced, existing []*Sim
	for _, sim := range tb.Scripts {
		if sim.ScriptName == item.Name {
			replaced = append(replaced, sim)
		} else {
			existing = append(existing, sim)
		}
	}
	tb.Scripts = append([]*Sim(nil), existing...)
	tb.Unlock()
	for _, sim := range replaced {
		sim.destroy()
		s.World.retire(sim)
	}
	if running {
		s.World.StartScriptParam(target, item, startParam)
	}
	for _, sim := range existing {
		sim.EnqueueEvent("changed", IntVal(changedInventory))
	}
}

// taskName returns the name SL puts in a task-level error message: the name of
// the OBJECT, which is its root prim's name, not the prim's own.
func taskName(pb *PrimBase) string {
	if pb == nil {
		return ""
	}
	if obj := pb.Object; obj != nil && len(obj.Prims) > 0 {
		root := obj.Prims[0].Base()
		root.Lock()
		defer root.Unlock()
		return root.Name
	}
	pb.Lock()
	defer pb.Unlock()
	return pb.Name
}

// REZ_* parameter codes used by llRezObjectWithParams (from the SL definitions).
const (
	rezParam = 0
	rezPos   = 2
	rezRot   = 3
)

// DATA_* selectors for llRequestAgentData.
const (
	dataOnline  = 1
	dataName    = 2
	dataBorn    = 3
	dataRating  = 4
	dataPayinfo = 8
)
