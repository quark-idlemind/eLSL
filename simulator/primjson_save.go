package simulator

import (
	"encoding/json"
	"os"
)

// Serialization of live objects back to the world JSON format read by
// LoadObjects, so the CLI "save" command can persist a world.

// inventoryTypeStrings is the reverse of inventoryTypeNames.
var inventoryTypeStrings = func() map[int]string {
	m := make(map[int]string, len(inventoryTypeNames))
	for name, code := range inventoryTypeNames {
		m[code] = name
	}
	return m
}()

// SaveObjects writes objects to path as indented world JSON.
func SaveObjects(path string, objects []*Object) error {
	data, err := MarshalObjects(objects)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// MarshalObjects renders objects as the indented JSON array LoadObjects reads.
func MarshalObjects(objects []*Object) ([]byte, error) {
	out := make([]ObjectJSON, len(objects))
	for i, obj := range objects {
		out[i] = objectToJSON(obj)
	}
	return json.MarshalIndent(out, "", "  ")
}

// stripUUIDs clears the UUID of every prim and inventory item in oj so that a
// rebuild (buildObjects) assigns fresh ones -- used when cloning or embedding an
// object, where reusing the originals' UUIDs would collide with the source.
func stripUUIDs(oj *ObjectJSON) {
	for i := range oj.Prims {
		oj.Prims[i].UUID = ""
		for k := range oj.Prims[i].Inventory {
			oj.Prims[i].Inventory[k].UUID = ""
		}
	}
}

// CloneObject deep-copies obj via the world-JSON round trip, assigning fresh
// UUIDs to every prim and inventory item so the copy is fully independent of
// the original.  Scripts (stored by path or inline text) are duplicated as-is.
func CloneObject(obj *Object) (*Object, error) {
	oj := objectToJSON(obj)
	stripUUIDs(&oj)
	objs, err := buildObjects([]ObjectJSON{oj})
	if err != nil {
		return nil, err
	}
	return objs[0], nil
}

// objectInventoryJSON serializes obj as the single-object JSON array stored in
// the Data of an "object" inventory item.  UUIDs are stripped so each rez
// (llRezObject) of the item produces a fresh, non-colliding object.
func objectInventoryJSON(obj *Object) (string, error) {
	oj := objectToJSON(obj)
	stripUUIDs(&oj)
	data, err := json.MarshalIndent([]ObjectJSON{oj}, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// objectToJSON serializes one object (all its prims, root first).
func objectToJSON(obj *Object) ObjectJSON {
	oj := ObjectJSON{Prims: make([]PrimJSON, len(obj.Prims))}
	for i, p := range obj.Prims {
		oj.Prims[i] = primToJSON(p)
	}
	return oj
}

// primToJSON serializes a prim's shared and shape-specific fields plus inventory.
func primToJSON(p Prim) PrimJSON {
	pb := p.Base()
	pb.Lock()
	pj := PrimJSON{
		Type:  primTypeName(pb.Type),
		UUID:  pb.UUID,
		Name:  pb.Name,
		Desc:  pb.Desc,
		Pos:   vec3(pb.Pos),
		Rot:   rot4(pb.Rot),
		Size:  vec3(pb.Size),
		Owner: pb.Owner,
		Group: pb.Group,
	}
	for _, item := range pb.Inventory {
		pj.Inventory = append(pj.Inventory, inventoryItemToJSON(item))
	}
	pb.Unlock()

	// Shape-specific fields, only when not at their zero value.
	switch s := p.(type) {
	case *Box:
		boxShapeJSON(&pj, s.HoleShape, s.Cut, s.Hollow, s.Twist, s.TopSize, s.TopShear)
	case *Cylinder:
		boxShapeJSON(&pj, s.HoleShape, s.Cut, s.Hollow, s.Twist, s.TopSize, s.TopShear)
	case *Prism:
		boxShapeJSON(&pj, s.HoleShape, s.Cut, s.Hollow, s.Twist, s.TopSize, s.TopShear)
	case *Sphere:
		pj.HoleShape = ip(s.HoleShape)
		pj.Cut = nzVec(s.Cut)
		pj.Hollow = fp(s.Hollow)
		pj.Twist = nzVec(s.Twist)
		pj.Dimple = nzVec(s.Dimple)
	case *Torus:
		torusShapeJSON(&pj, (*Torus)(s))
	case *Tube:
		torusShapeJSON(&pj, (*Torus)(s))
	case *Ring:
		torusShapeJSON(&pj, (*Torus)(s))
	case *Sculpt:
		pj.SculptMap = s.Map
		pj.SculptType = ip(s.Type)
	}
	return pj
}

func boxShapeJSON(pj *PrimJSON, hole int, cut Vector, hollow float32, twist, topSize, topShear Vector) {
	pj.HoleShape = ip(hole)
	pj.Cut = nzVec(cut)
	pj.Hollow = fp(hollow)
	pj.Twist = nzVec(twist)
	pj.TopSize = nzVec(topSize)
	pj.TopShear = nzVec(topShear)
}

func torusShapeJSON(pj *PrimJSON, t *Torus) {
	pj.HoleShape = ip(t.HoleShape)
	pj.Cut = nzVec(t.Cut)
	pj.Hollow = fp(t.Hollow)
	pj.Twist = nzVec(t.Twist)
	pj.TopSize = nzVec(t.TopSize)
	pj.TopShear = nzVec(t.TopShear)
	pj.AdvancedCut = nzVec(t.AdvancedCut)
	pj.Taper = nzVec(t.Taper)
	pj.Revolutions = fp(t.Revolutions)
	pj.RadiusOffset = fp(t.RadiusOffset)
	pj.Skew = fp(t.Skew)
}

// inventoryItemToJSON serializes one inventory item.
func inventoryItemToJSON(item InventoryItem) InventoryItemJSON {
	typ := inventoryTypeStrings[item.Type]
	ij := InventoryItemJSON{
		Name:     item.Name,
		Type:     typ,
		UUID:     item.UUID,
		Desc:     item.Desc,
		Creator:  item.Creator,
		Time:     item.Time,
		Data:     item.Data,
		Disabled: item.Disabled,
	}
	// Persist non-default permissions only.
	if item.Perms != ([5]int{MaskBase: PermAll, MaskOwner: PermAll, MaskNext: PermAll}) {
		ij.Perms = item.Perms[:]
	}
	return ij
}

// vec3 / rot4 render coordinates as JSON slices.
func vec3(v Vector) []float32   { return []float32{v[0], v[1], v[2]} }
func rot4(r Rotation) []float32 { return []float32{r[0], r[1], r[2], r[3]} }

// nzVec returns the slice form of v, or nil if v is the zero vector.
func nzVec(v Vector) []float32 {
	if v == (Vector{}) {
		return nil
	}
	return vec3(v)
}

// ip / fp return a pointer to a non-zero int / float, or nil if zero (for the
// omitempty pointer fields in PrimJSON).
func ip(i int) *int {
	if i == 0 {
		return nil
	}
	return &i
}
func fp(f float32) *float32 {
	if f == 0 {
		return nil
	}
	return &f
}
