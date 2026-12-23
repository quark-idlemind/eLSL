package simulator

// Object-lifecycle helpers for Category E: rezzing, dying, and giving inventory.
// These all run against the shared World registry (see world.go).

import "strconv"

// changedInventory is the CHANGED_INVENTORY bit fired when a prim's inventory
// gains an item via llGiveInventory / llGiveInventoryList.
const changedInventory = 1

// die removes the script's object from the world and stops every script in it,
// then interrupts the calling script.  It never returns normally.
func (s *Sim) die() {
	// llDie: the scripts are gone at once, queued events and all.  Measured
	// only for a script removing its own item (D75), where the statements
	// after the call still ran and the queue never did; the same is assumed
	// for the whole object, and the call is kept as an immediate stop.
	removeObject(s.World, s.Object, true)
	// Interrupt this script's execution immediately.
	panic(returnSignal{})
}

// destroyObject removes obj from the world and stops every script in it.  Safe
// with a nil world or object.  The scripts finish what they have queued; a
// lethal-damage on_death, queued just before, relies on that.
func destroyObject(w *World, obj *Object) { removeObject(w, obj, false) }

// removeObject is destroyObject with the choice of how the scripts end: with
// immediate they are destroyed at once (Sim.destroy), their queued events
// dropped, as for a script that removes its own item (measured, D75); without,
// they are stopped and run their queue out.
func removeObject(w *World, obj *Object, immediate bool) {
	if obj == nil {
		return
	}
	if w != nil {
		w.Remove(obj)
	}
	for _, prim := range obj.Prims {
		pb := prim.Base()
		pb.Lock()
		scripts := append([]*Sim(nil), pb.Scripts...)
		pb.Scripts = nil
		pb.Unlock()
		for _, sim := range scripts {
			if !immediate {
				sim.enqueueStop()
				continue
			}
			sim.destroy()
			if w != nil {
				w.retire(sim)
			}
		}
	}
}

// rezObject instantiates the named inventory object, registers it in the world,
// starts its scripts (delivering on_rez), and delivers object_rez to the rezzer.
// pos/rot place the rezzed object's root; velocity is accepted but unmodeled.
func (s *Sim) rezObject(name string, pos [3]float64, rot [4]float64, param int32) {
	s.rezObjectCore(name, pos, rot, param)
}

// rezObjectCore instantiates the named inventory object and returns the rezzed
// root's key ("" on failure).  Shared by llRezObject and llRezObjectWithParams.
func (s *Sim) rezObjectCore(name string, pos [3]float64, rot [4]float64, param int32) string {
	if s.World == nil {
		return ""
	}
	pb := s.Prim
	pb.Lock()
	idx := invFindItem(pb, name)
	if idx < 0 || pb.Inventory[idx].Type != InventoryObject {
		pb.Unlock()
		shoutDebug(s, "llRezObject: no object named "+name)
		s.missing()
		return ""
	}
	data := pb.Inventory[idx].Data
	owner := pb.Owner
	pb.Unlock()

	objs, err := ParseObjects([]byte(data))
	if err != nil || len(objs) == 0 || len(objs[0].Prims) == 0 {
		shoutDebug(s, "llRezObject: cannot rez "+name)
		return ""
	}
	obj := objs[0]

	// Place the root and stamp ownership on every prim (freshly constructed, so
	// the otherwise read-only UUID/Owner fields are safe to set here).
	root := obj.Prims[0].Base()
	root.Pos = Vector{float32(pos[0]), float32(pos[1]), float32(pos[2])}
	root.Rot = Rotation{float32(rot[0]), float32(rot[1]), float32(rot[2]), float32(rot[3])}
	for _, p := range obj.Prims {
		b := p.Base()
		b.Owner = owner
		if b.Creator == "" || b.Creator == NullKey {
			b.Creator = owner
		}
	}
	rezzedKey := root.UUID

	// Every script in the object gets the REZ parameter, started or stopped:
	// whatever start parameter its item carried before the object was taken
	// does not survive being rezzed (D58).
	for _, p := range obj.Prims {
		b := p.Base()
		b.Lock()
		for i := range b.Inventory {
			if b.Inventory[i].Type == InventoryScript {
				b.Inventory[i].StartParam = param
				// A script that stays stopped counts llGetTime from this
				// rez, whenever it is started: measured in live SL
				// 2026-12-13 (D77, 1 run), a script delivered stopped, taken
				// and rezzed again, then started 20 s after the rez, read 20.4.
				b.Inventory[i].Arrived = s.clockNow()
				b.Inventory[i].HasArrived = b.Inventory[i].Disabled
			}
		}
		b.Unlock()
	}

	// Start the rezzed scripts with an on_rez(param) after their state_entry,
	// then notify the rezzer with the new object's key.
	s.World.StartObject(obj, Event{Name: "on_rez", Args: []Value{IntVal(param)}})
	s.Prim.DeliverEvent("object_rez", KeyVal(rezzedKey))
	return rezzedKey
}

// giveInventory copies the named item from the script's prim into dst, marking
// arriving scripts disabled (they do not auto-run), assigning a fresh asset
// UUID, and -- when fireChanged -- delivering changed(CHANGED_INVENTORY).
// Returns false if the item is not found in the source prim.
func (s *Sim) giveInventory(dst *PrimBase, name string, fireChanged bool) bool {
	pb := s.Prim
	pb.Lock()
	idx := invFindItem(pb, name)
	if idx < 0 {
		pb.Unlock()
		return false
	}
	item := pb.Inventory[idx] // copy
	pb.Unlock()

	if item.Type == InventoryScript {
		item.Disabled = true
		item.StartParam = 0 // a given copy is a new item; only a rez or a remote load sets one
	}
	item.UUID = NewUUID()

	// An item of the same name is not replaced: the newcomer is renamed
	// "NAME 1", "NAME 2", ... as SL does (measured on Agni, December 2026,
	// for a notecard given into a prim that had one of its name).
	dst.Lock()
	if invFindItem(dst, item.Name) >= 0 {
		base := item.Name
		for n := 1; ; n++ {
			item.Name = base + " " + strconv.Itoa(n)
			if invFindItem(dst, item.Name) < 0 {
				break
			}
		}
	}
	dst.Inventory = append(dst.Inventory, item)
	dst.Unlock()

	if fireChanged {
		dst.DeliverEvent("changed", IntVal(changedInventory))
	}
	return true
}
