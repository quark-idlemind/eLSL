package simulator

// Category C: dynamic link-graph mutation (llCreateLink / llBreakLink /
// llBreakAllLinks).  These perform runtime surgery on Object.Prims -- moving
// prims between objects, re-rooting, and reparenting each moved prim's scripts
// -- then fire changed(CHANGED_LINK) to every affected script.
//
// Link numbers are not stored; they derive from each Object's Prims order
// (primLinkNum), so re-slicing Prims renumbers the linkset implicitly.
//
// All three mutations hold the World lock for the structural change, which
// serializes them against each other and against rez/die.  Per the simulator's
// long-standing convention, Object.Prims and PrimBase.Object are otherwise read
// locklessly; a script that inspects its linkset concurrently with another
// script relinking it sees a best-effort snapshot.

// changedLink is the CHANGED_LINK bit delivered to a linkset's scripts after a
// link-graph change.
const changedLink = 32

// permissionChangeLinks is PERMISSION_CHANGE_LINKS (0x80), the gate the link
// mutations require (Category D provides the grant).
const permissionChangeLinks = 0x80

// rootOwner returns the owner of an object's root prim (Owner is read-only).
func rootOwner(obj *Object) string {
	if obj == nil || len(obj.Prims) == 0 {
		return ""
	}
	return obj.Prims[0].Base().Owner
}

// scriptsIn returns every sim running in any prim of obj.
func scriptsIn(obj *Object) []*Sim {
	var out []*Sim
	for _, p := range obj.Prims {
		pb := p.Base()
		pb.Lock()
		out = append(out, pb.Scripts...)
		pb.Unlock()
	}
	return out
}

// reparent moves prim p (and its scripts) into object obj.
func reparent(p Prim, obj *Object) {
	pb := p.Base()
	pb.Lock()
	pb.Object = obj
	scripts := append([]*Sim(nil), pb.Scripts...)
	pb.Unlock()
	for _, sim := range scripts {
		sim.Object = obj
	}
}

// deliverChangedLink fires changed(CHANGED_LINK) once to each distinct sim.
func deliverChangedLink(sims []*Sim) {
	seen := make(map[*Sim]bool, len(sims))
	for _, sim := range sims {
		if seen[sim] {
			continue
		}
		seen[sim] = true
		sim.EnqueueEvent("changed", IntVal(changedLink))
	}
}

// createLink links the script's object with target's object (Category C), gated
// by PERMISSION_CHANGE_LINKS.  parent==true keeps the script's object's root as
// the combined linkset's root; parent==false makes the target's root the root.
// Both objects must share an owner.
func (s *Sim) createLink(targetKey string, parent bool) {
	if s.permGranted&permissionChangeLinks == 0 || s.World == nil || s.Object == nil {
		return
	}
	target := s.World.FindPrim(targetKey)
	if target == nil {
		return
	}
	mine := s.Object
	other := target.Base().Object
	if other == nil || other == mine {
		return // already linked, or unresolved
	}
	if rootOwner(mine) != rootOwner(other) {
		return // SL requires a common owner to link
	}

	root, child := mine, other
	if !parent {
		root, child = other, mine
	}
	mergeObjects(s.World, root, child)
	deliverChangedLink(scriptsIn(root))
}

// mergeObjects moves every prim of child into root, removes child from the
// world, and reparents the moved prims' scripts.  The caller delivers
// changed(CHANGED_LINK).  Shared by llCreateLink and the CLI "link" command.
func mergeObjects(w *World, root, child *Object) {
	w.mu.Lock()
	root.Prims = append(append([]Prim(nil), root.Prims...), child.Prims...)
	moved := append([]Prim(nil), child.Prims...)
	child.Prims = nil
	w.removeLocked(child)
	w.mu.Unlock()
	for _, p := range moved {
		reparent(p, root)
	}
}

// breakLink delinks the prim at linknum into its own single-prim object
// (Category C), gated by PERMISSION_CHANGE_LINKS.  Breaking the root promotes
// the next prim to root.  A single-prim object or an out-of-range link is a
// no-op.
func (s *Sim) breakLink(linknum int32) {
	if s.permGranted&permissionChangeLinks == 0 || s.World == nil || s.Object == nil {
		return
	}
	w := s.World
	w.mu.Lock()
	obj := s.Object
	prims := obj.Prims
	idx := int(linknum - 1)
	if len(prims) <= 1 || linknum < 1 || idx >= len(prims) {
		w.mu.Unlock()
		return
	}
	broken := prims[idx]
	obj.Prims = append(append([]Prim(nil), prims[:idx]...), prims[idx+1:]...)
	newObj := &Object{Prims: []Prim{broken}}
	w.addLocked(newObj)
	remaining := obj
	w.mu.Unlock()

	reparent(broken, newObj)
	deliverChangedLink(scriptsIn(remaining))
	deliverChangedLink(scriptsIn(newObj))
}

// breakAllLinks delinks every child prim into its own single-prim object,
// leaving the root alone in the original object (Category C), gated by
// PERMISSION_CHANGE_LINKS.  A single-prim object is a no-op.
func (s *Sim) breakAllLinks() {
	if s.permGranted&permissionChangeLinks == 0 || s.World == nil || s.Object == nil {
		return
	}
	w := s.World
	w.mu.Lock()
	obj := s.Object
	prims := obj.Prims
	if len(prims) <= 1 {
		w.mu.Unlock()
		return
	}
	children := append([]Prim(nil), prims[1:]...)
	obj.Prims = []Prim{prims[0]}
	newObjs := make([]*Object, len(children))
	for i, child := range children {
		newObj := &Object{Prims: []Prim{child}}
		newObjs[i] = newObj
		w.addLocked(newObj)
	}
	root := obj
	w.mu.Unlock()

	affected := scriptsIn(root)
	for i, child := range children {
		reparent(child, newObjs[i])
		affected = append(affected, scriptsIn(newObjs[i])...)
	}
	deliverChangedLink(affected)
}
