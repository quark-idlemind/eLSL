package simulator

import (
	"encoding/json"
	"fmt"
	"os"
)

// PrimJSON is the flat JSON representation of a single prim.
// Shape-specific fields are omitted when zero/empty.
//
// Example JSON for a box prim:
//
//	{
//	  "type":   "box",
//	  "name":   "My Prim",
//	  "pos":    [128.0, 128.0, 25.0],
//	  "rot":    [0, 0, 0, 1],
//	  "size":   [0.5, 0.5, 0.5],
//	  "hollow": 0.5,
//	  "cut":    [0.0, 1.0, 0.0]
//	}
//
// Valid type strings: "box", "cylinder", "prism", "sphere",
// "torus", "tube", "ring", "sculpt".
type PrimJSON struct {
	Type  string    `json:"type"`
	UUID  string    `json:"uuid,omitempty"`
	Name  string    `json:"name,omitempty"`
	Desc  string    `json:"desc,omitempty"`
	Pos   []float32 `json:"pos,omitempty"`
	Rot   []float32 `json:"rot,omitempty"`
	Size  []float32 `json:"size,omitempty"`
	Owner string    `json:"owner,omitempty"`
	Group string    `json:"group,omitempty"`

	// Box / Cylinder / Prism fields
	HoleShape *int      `json:"holeshape,omitempty"`
	Cut       []float32 `json:"cut,omitempty"`
	Hollow    *float32  `json:"hollow,omitempty"`
	Twist     []float32 `json:"twist,omitempty"`
	TopSize   []float32 `json:"topsize,omitempty"`
	TopShear  []float32 `json:"topshear,omitempty"`

	// Sphere-specific
	Dimple []float32 `json:"dimple,omitempty"`

	// Torus / Tube / Ring-specific
	AdvancedCut  []float32 `json:"advancedcut,omitempty"`
	Taper        []float32 `json:"taper,omitempty"`
	Revolutions  *float32  `json:"revolutions,omitempty"`
	RadiusOffset *float32  `json:"radiusoffset,omitempty"`
	Skew         *float32  `json:"skew,omitempty"`

	// Sculpt-specific
	SculptMap  string `json:"sculptmap,omitempty"`
	SculptType *int   `json:"sculpttype,omitempty"`

	// Scripts to run in this prim (paths to .lsl files)
	Scripts []string `json:"scripts,omitempty"`
}

// ObjectJSON is the JSON representation of an object (linked set of prims).
// The first prim is the root prim; subsequent prims are children.
type ObjectJSON struct {
	Prims []PrimJSON `json:"prims"`
}

// LoadObjects reads a JSON file containing a list of ObjectJSON and returns
// the parsed []*Object.
func LoadObjects(path string) ([]*Object, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseObjects(data)
}

// ParseObjects unmarshals JSON bytes into a slice of Objects.
func ParseObjects(data []byte) ([]*Object, error) {
	objects, _, err := ParseObjectsFull(data)
	return objects, err
}

// ParseObjectsFull unmarshals JSON bytes and returns both the parsed Objects
// and the raw ObjectJSON (which includes Scripts paths per prim).
func ParseObjectsFull(data []byte) ([]*Object, []ObjectJSON, error) {
	var raw []ObjectJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, nil, fmt.Errorf("parsing prim JSON: %w", err)
	}
	objects := make([]*Object, len(raw))
	for i, oj := range raw {
		if len(oj.Prims) == 0 {
			return nil, nil, fmt.Errorf("object %d: prims list is empty", i)
		}
		obj := &Object{Prims: make([]Prim, len(oj.Prims))}
		for j, pj := range oj.Prims {
			p, err := parsePrimJSON(pj)
			if err != nil {
				return nil, nil, fmt.Errorf("object %d prim %d: %w", i, j, err)
			}
			p.Base().Object = obj
			obj.Prims[j] = p
		}
		objects[i] = obj
	}
	return objects, raw, nil
}

// LoadObjectsFull reads a JSON file and returns both parsed Objects and raw ObjectJSON.
func LoadObjectsFull(path string) ([]*Object, []ObjectJSON, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return ParseObjectsFull(data)
}

// -- helpers ------------------------------------------------------------------

func parsePrimJSON(pj PrimJSON) (Prim, error) {
	base := PrimBase{
		UUID:  pj.UUID,
		Name:  pj.Name,
		Desc:  pj.Desc,
		Owner: pj.Owner,
		Group: pj.Group,
	}
	if base.UUID == "" {
		base.UUID = NewUUID()
	}
	if base.Owner == "" {
		base.Owner = NullKey
	}
	if base.Group == "" {
		base.Group = NullKey
	}
	base.Pos = sliceToVec(pj.Pos)
	if len(pj.Rot) >= 4 {
		base.Rot = Rotation{pj.Rot[0], pj.Rot[1], pj.Rot[2], pj.Rot[3]}
	} else {
		base.Rot = Rotation{0, 0, 0, 1}
	}
	if len(pj.Size) >= 3 {
		base.Size = sliceToVec(pj.Size)
	} else {
		base.Size = Vector{0.5, 0.5, 0.5}
	}

	switch pj.Type {
	case "box", "":
		base.Type = PrimTypeBox
		return &Box{
			PrimBase:  base,
			HoleShape: derefInt(pj.HoleShape, 0),
			Cut:       sliceToVec(pj.Cut),
			Hollow:    derefF32(pj.Hollow, 0),
			Twist:     sliceToVec(pj.Twist),
			TopSize:   sliceToVec(pj.TopSize),
			TopShear:  sliceToVec(pj.TopShear),
		}, nil
	case "cylinder":
		base.Type = PrimTypeCylinder
		c := Cylinder(Box{
			PrimBase:  base,
			HoleShape: derefInt(pj.HoleShape, 0),
			Cut:       sliceToVec(pj.Cut),
			Hollow:    derefF32(pj.Hollow, 0),
			Twist:     sliceToVec(pj.Twist),
			TopSize:   sliceToVec(pj.TopSize),
			TopShear:  sliceToVec(pj.TopShear),
		})
		return &c, nil
	case "prism":
		base.Type = PrimTypePrism
		pr := Prism(Box{
			PrimBase:  base,
			HoleShape: derefInt(pj.HoleShape, 0),
			Cut:       sliceToVec(pj.Cut),
			Hollow:    derefF32(pj.Hollow, 0),
			Twist:     sliceToVec(pj.Twist),
			TopSize:   sliceToVec(pj.TopSize),
			TopShear:  sliceToVec(pj.TopShear),
		})
		return &pr, nil
	case "sphere":
		base.Type = PrimTypeSphere
		return &Sphere{
			PrimBase:  base,
			HoleShape: derefInt(pj.HoleShape, 0),
			Cut:       sliceToVec(pj.Cut),
			Hollow:    derefF32(pj.Hollow, 0),
			Twist:     sliceToVec(pj.Twist),
			Dimple:    sliceToVec(pj.Dimple),
		}, nil
	case "torus":
		base.Type = PrimTypeTorus
		return &Torus{
			PrimBase:     base,
			HoleShape:    derefInt(pj.HoleShape, 0),
			Cut:          sliceToVec(pj.Cut),
			Hollow:       derefF32(pj.Hollow, 0),
			Twist:        sliceToVec(pj.Twist),
			TopSize:      sliceToVec(pj.TopSize),
			TopShear:     sliceToVec(pj.TopShear),
			AdvancedCut:  sliceToVec(pj.AdvancedCut),
			Taper:        sliceToVec(pj.Taper),
			Revolutions:  derefF32(pj.Revolutions, 1.0),
			RadiusOffset: derefF32(pj.RadiusOffset, 0),
			Skew:         derefF32(pj.Skew, 0),
		}, nil
	case "tube":
		base.Type = PrimTypeTube
		t := Tube(Torus{
			PrimBase:     base,
			HoleShape:    derefInt(pj.HoleShape, 0),
			Cut:          sliceToVec(pj.Cut),
			Hollow:       derefF32(pj.Hollow, 0),
			Twist:        sliceToVec(pj.Twist),
			TopSize:      sliceToVec(pj.TopSize),
			TopShear:     sliceToVec(pj.TopShear),
			AdvancedCut:  sliceToVec(pj.AdvancedCut),
			Taper:        sliceToVec(pj.Taper),
			Revolutions:  derefF32(pj.Revolutions, 1.0),
			RadiusOffset: derefF32(pj.RadiusOffset, 0),
			Skew:         derefF32(pj.Skew, 0),
		})
		return &t, nil
	case "ring":
		base.Type = PrimTypeRing
		r := Ring(Torus{
			PrimBase:     base,
			HoleShape:    derefInt(pj.HoleShape, 0),
			Cut:          sliceToVec(pj.Cut),
			Hollow:       derefF32(pj.Hollow, 0),
			Twist:        sliceToVec(pj.Twist),
			TopSize:      sliceToVec(pj.TopSize),
			TopShear:     sliceToVec(pj.TopShear),
			AdvancedCut:  sliceToVec(pj.AdvancedCut),
			Taper:        sliceToVec(pj.Taper),
			Revolutions:  derefF32(pj.Revolutions, 1.0),
			RadiusOffset: derefF32(pj.RadiusOffset, 0),
			Skew:         derefF32(pj.Skew, 0),
		})
		return &r, nil
	case "sculpt":
		base.Type = PrimTypeSculpt
		return &Sculpt{
			PrimBase: base,
			Map:      pj.SculptMap,
			Type:     derefInt(pj.SculptType, 1),
		}, nil
	default:
		return nil, fmt.Errorf("unknown prim type %q", pj.Type)
	}
}

func sliceToVec(s []float32) Vector {
	if len(s) >= 3 {
		return Vector{s[0], s[1], s[2]}
	}
	return Vector{}
}

func derefInt(p *int, def int) int {
	if p != nil {
		return *p
	}
	return def
}

func derefF32(p *float32, def float32) float32 {
	if p != nil {
		return *p
	}
	return def
}
