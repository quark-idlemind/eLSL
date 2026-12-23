package simulator

// Phase 1 support: pure data / store-or-log builtins that need no simulation
// loop -- a script memory budget, region/simulator metadata, a per-face render
// material, and physics values stored without dynamics.  The builtins
// themselves are registered in builtins.go; this file holds the shared state
// helpers and constants.

const (
	// monoMemoryLimit is the default Mono script memory budget in bytes.
	monoMemoryLimit = 65536
	// monoUsedMemory is the fixed "used" figure reported by llGetUsedMemory /
	// llGetSPMaxMemory; the simulator models no real allocation.
	monoUsedMemory = 4096
)

// region returns the metadata for the script's region, falling back to the
// package defaults when the script is not attached to a World.
func (s *Sim) region() RegionInfo {
	if s.World != nil {
		return s.World.Region()
	}
	return defaultRegion
}

// setMaterial is llSetRenderMaterial.  Like llSetTexture, it does nothing with a
// name that is not there; NULL_KEY takes the material away.
func (s *Sim) setMaterial(prims []Prim, mat string, face int) {
	if mat != "" && !isKeyText(mat) {
		s.Prim.Lock()
		found := invFindItem(s.Prim, mat) >= 0
		s.Prim.Unlock()
		if !found {
			s.missing()
			return
		}
	}
	for _, p := range prims {
		setFaceMaterial(p, s.asset(p.Base(), mat), face)
	}
}

// setFaceMaterial writes the render-material name to the selected face(s) of p
// (AllSides hits every face), mirroring setFaceTexture.
func setFaceMaterial(p Prim, mat string, face int) {
	pb := p.Base()
	pb.Lock()
	defer pb.Unlock()
	ensureFaces(p)
	for _, i := range pb.faceIndices(face) {
		pb.Faces[i].Material = mat
	}
}
