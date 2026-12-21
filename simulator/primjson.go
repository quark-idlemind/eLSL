package simulator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// InventoryItemJSON is the JSON representation of one inventory item inside a
// PrimJSON.  The Type field uses human-readable strings ("script", "notecard",
// etc.) rather than the integer constants used at runtime.
//
// For script items, Data holds either:
//   - A file-system path (starts with "/" followed by a non-"/" character, or
//     starts with "."), in which case the file is read at load time, or
//   - Inline LSL source text, used as-is without reading any file.
//
// Disabled marks scripts that were given via llGiveInventory and must not run.
//
// StartParam (JSON "startparam") is the start parameter a script item carries:
// what llGetStartParameter returns when the script is started with no rez.
// llRemoteLoadScriptPin writes it, so a saved world holds the parameter of a
// script delivered stopped.  It is omitted when 0, and an object taken into
// inventory (the "embed" command) never carries it.
type InventoryItemJSON struct {
	Name     string `json:"name"`
	Type     string `json:"type"` // "script", "notecard", "texture", ...
	UUID     string `json:"uuid,omitempty"`
	Desc     string `json:"desc,omitempty"`
	Creator  string `json:"creator,omitempty"`
	Time     string `json:"time,omitempty"`
	Data     string `json:"data,omitempty"`
	Disabled bool   `json:"disabled,omitempty"` // true = given script, cannot run
	Perms    []int  `json:"perms,omitempty"`    // [base, owner, group, everyone, next]

	StartParam int32 `json:"startparam,omitempty"` // script start parameter (see above)

	// Run is the run state of a script that was running when its object was
	// taken into inventory (runstate.go, D78): it resumes from it, instead
	// of starting from the top, when the object is rezzed.  Ignored for a
	// disabled script.
	Run *ScriptRunJSON `json:"run,omitempty"`
}

// inventoryTypeNames maps JSON type strings to INVENTORY_* constants.
var inventoryTypeNames = map[string]int{
	"texture":   InventoryTexture,
	"sound":     InventorySound,
	"landmark":  InventoryLandmark,
	"clothing":  InventoryClothing,
	"object":    InventoryObject,
	"notecard":  InventoryNotecard,
	"script":    InventoryScript,
	"bodypart":  InventoryBodyPart,
	"animation": InventoryAnimation,
	"gesture":   InventoryGesture,
	"setting":   InventorySetting,
	"material":  InventoryMaterial,
}

// ScriptDataIsPath reports whether data is a file-system path rather than
// inline script text.  A path starts with "/" followed by a non-"/" character,
// or starts with ".".  A length less than 2 cannot be a meaningful path or script.
func ScriptDataIsPath(data string) bool {
	if len(data) < 2 {
		return false
	}
	switch data[0] {
	case '/':
		return data[1] != '/'
	case '.':
		return true
	}
	return false
}

// PrimJSON is the flat JSON representation of a single prim.
// Shape-specific fields are omitted when zero/empty.
//
// Example JSON for a box prim with a script in inventory:
//
//	{
//	  "type":   "box",
//	  "name":   "My Prim",
//	  "pos":    [128.0, 128.0, 25.0],
//	  "rot":    [0, 0, 0, 1],
//	  "size":   [0.5, 0.5, 0.5],
//	  "inventory": [
//	    {"name": "hello.lsl", "type": "script", "data": "./hello.lsl"}
//	  ]
//	}
//
// Valid prim type strings: "box", "cylinder", "prism", "sphere",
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
	// Creator is the prim's creator (llGetCreator); the owner when omitted.
	Creator string `json:"creator,omitempty"`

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

	// Inventory items for this prim (replaces the old "scripts" array).
	Inventory []InventoryItemJSON `json:"inventory,omitempty"`
}

// ObjectJSON is the JSON representation of an object (linked set of prims).
// The first prim is the root prim; subsequent prims are children.
type ObjectJSON struct {
	Prims []PrimJSON `json:"prims"`
	// LinksetData is the object's persistent linkset datastore
	// (llLinksetDataWrite), keyed by name.  Omitted when empty.
	LinksetData map[string]LinksetEntryJSON `json:"linksetdata,omitempty"`
}

// LinksetEntryJSON is the JSON form of one linkset datastore entry.  Pass is the
// protection password and is omitted for unprotected keys.
type LinksetEntryJSON struct {
	Value string `json:"value"`
	Pass  string `json:"pass,omitempty"`
}

// AgentJSON is the JSON representation of an avatar (Agent).  Only fields that
// differ from a freshly-constructed agent are written, so a minimal avatar
// serializes to just its uuid and name.
type AgentJSON struct {
	UUID      string              `json:"uuid"`
	Name      string              `json:"name"`
	Username  string              `json:"username,omitempty"`
	Display   string              `json:"display,omitempty"`
	Language  string              `json:"language,omitempty"`
	Born      string              `json:"born,omitempty"`
	Pos       []float32           `json:"pos,omitempty"`
	Rot       []float32           `json:"rot,omitempty"`
	Size      []float32           `json:"size,omitempty"`
	Group     string              `json:"group,omitempty"`
	Inventory []InventoryItemJSON `json:"inventory,omitempty"`
	Anims     []string            `json:"anims,omitempty"`
	AnimOver  map[string]string   `json:"animover,omitempty"`
	Health    *float32            `json:"health,omitempty"`
}

// WorldJSON is the top-level on-disk representation of a saved world: every
// object plus every registered avatar.  The legacy on-disk format is a bare JSON
// array of objects (no avatars); ParseWorld and ParseObjectsFull accept both
// that array form and this object form.
type WorldJSON struct {
	Objects []ObjectJSON `json:"objects"`
	Agents  []AgentJSON  `json:"agents,omitempty"`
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
// and the raw ObjectJSON (which carries the original Inventory declarations).
// Both the legacy bare-array form and the {objects, agents} envelope are
// accepted; agents in the envelope are ignored here (use ParseWorld for those).
func ParseObjectsFull(data []byte) ([]*Object, []ObjectJSON, error) {
	raw, _, err := unmarshalWorld(data)
	if err != nil {
		return nil, nil, err
	}
	objects, err := buildObjects(raw)
	if err != nil {
		return nil, nil, err
	}
	return objects, raw, nil
}

// unmarshalWorld decodes data as either the legacy bare array of objects or the
// {objects, agents} envelope, returning the raw object and agent declarations.
func unmarshalWorld(data []byte) ([]ObjectJSON, []AgentJSON, error) {
	trimmed := bytes.TrimLeft(data, " \t\r\n")
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var raw []ObjectJSON
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, nil, fmt.Errorf("parsing world JSON: %w", err)
		}
		return raw, nil, nil
	}
	var wj WorldJSON
	if err := json.Unmarshal(data, &wj); err != nil {
		return nil, nil, fmt.Errorf("parsing world JSON: %w", err)
	}
	return wj.Objects, wj.Agents, nil
}

// ParseWorld unmarshals a saved world, returning both its objects and its
// avatars.  The legacy bare-array form parses to objects with no agents.
func ParseWorld(data []byte) ([]*Object, []*Agent, error) {
	rawObjs, rawAgents, err := unmarshalWorld(data)
	if err != nil {
		return nil, nil, err
	}
	objects, err := buildObjects(rawObjs)
	if err != nil {
		return nil, nil, err
	}
	agents := make([]*Agent, len(rawAgents))
	for i, aj := range rawAgents {
		agents[i], err = agentFromJSON(aj)
		if err != nil {
			return nil, nil, fmt.Errorf("agent %d: %w", i, err)
		}
	}
	return objects, agents, nil
}

// LoadWorld reads a world JSON file and returns its objects and avatars.
func LoadWorld(path string) ([]*Object, []*Agent, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return ParseWorld(data)
}

// buildObjects converts parsed ObjectJSON declarations into runtime Objects,
// generating fresh UUIDs wherever the JSON omits them (see parsePrimJSON and
// inventoryItemFromJSON).  It is shared by ParseObjectsFull and CloneObject.
func buildObjects(raw []ObjectJSON) ([]*Object, error) {
	objects := make([]*Object, len(raw))
	for i, oj := range raw {
		if len(oj.Prims) == 0 {
			return nil, fmt.Errorf("object %d: prims list is empty", i)
		}
		obj := &Object{Prims: make([]Prim, len(oj.Prims))}
		for j, pj := range oj.Prims {
			p, err := parsePrimJSON(pj)
			if err != nil {
				return nil, fmt.Errorf("object %d prim %d: %w", i, j, err)
			}
			p.Base().Object = obj
			// Build runtime inventory from JSON declarations.
			for k, ij := range pj.Inventory {
				item, err := inventoryItemFromJSON(ij, p.Base().Owner)
				if err != nil {
					return nil, fmt.Errorf("object %d prim %d inventory[%d]: %w", i, j, k, err)
				}
				p.Base().Inventory = append(p.Base().Inventory, item)
			}
			obj.Prims[j] = p
		}
		// Restore the linkset datastore, if any.
		if len(oj.LinksetData) > 0 {
			obj.LinksetData = make(map[string]LinksetEntry, len(oj.LinksetData))
			for k, e := range oj.LinksetData {
				obj.LinksetData[k] = LinksetEntry{Value: e.Value, Pass: e.Pass}
			}
		}
		objects[i] = obj
	}
	return objects, nil
}

// agentFromJSON builds a runtime Agent from its JSON declaration.  Fields the
// JSON omits fall back to NewAgent's defaults.
func agentFromJSON(j AgentJSON) (*Agent, error) {
	if j.UUID == "" {
		return nil, fmt.Errorf("agent has empty uuid")
	}
	a := NewAgent(j.UUID, j.Name, Vector{})
	if j.Username != "" {
		a.Username = j.Username
	}
	if j.Display != "" {
		a.Display = j.Display
	}
	if j.Language != "" {
		a.Language = j.Language
	}
	if j.Born != "" {
		a.Born = j.Born
	}
	if len(j.Pos) == 3 {
		a.Pos = Vector{j.Pos[0], j.Pos[1], j.Pos[2]}
	}
	if len(j.Rot) == 4 {
		a.Rot = Rotation{j.Rot[0], j.Rot[1], j.Rot[2], j.Rot[3]}
	}
	if len(j.Size) == 3 {
		a.Size = Vector{j.Size[0], j.Size[1], j.Size[2]}
	}
	if j.Group != "" {
		a.Group = j.Group
	}
	for k, ij := range j.Inventory {
		item, err := inventoryItemFromJSON(ij, a.UUID)
		if err != nil {
			return nil, fmt.Errorf("inventory[%d]: %w", k, err)
		}
		a.Inventory = append(a.Inventory, item)
	}
	a.Anims = append([]string(nil), j.Anims...)
	if len(j.AnimOver) > 0 {
		a.AnimOver = make(map[string]string, len(j.AnimOver))
		for k, v := range j.AnimOver {
			a.AnimOver[k] = v
		}
	}
	if j.Health != nil {
		a.Health = *j.Health
		a.healthSet = true
	}
	return a, nil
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

// inventoryItemFromJSON converts one InventoryItemJSON into a runtime
// InventoryItem.  owner is used as the Creator when the JSON omits it.
func inventoryItemFromJSON(j InventoryItemJSON, owner string) (InventoryItem, error) {
	invType, ok := inventoryTypeNames[j.Type]
	if !ok {
		return InventoryItem{}, fmt.Errorf("unknown inventory type %q", j.Type)
	}
	if j.Name == "" {
		return InventoryItem{}, fmt.Errorf("inventory item has empty name")
	}
	uuid := j.UUID
	if uuid == "" {
		uuid = NewUUID()
	}
	creator := j.Creator
	if creator == "" {
		creator = owner
	}
	acquireTime := j.Time
	if acquireTime == "" {
		acquireTime = time.Now().UTC().Format("2006-01-02T15:04:05Z")
	}
	perms := [5]int{
		MaskBase:     PermAll,
		MaskOwner:    PermAll,
		MaskGroup:    0,
		MaskEveryone: 0,
		MaskNext:     PermAll,
	}
	for idx := 0; idx < 5 && idx < len(j.Perms); idx++ {
		perms[idx] = j.Perms[idx]
	}
	return InventoryItem{
		Name:     j.Name,
		Desc:     j.Desc,
		Type:     invType,
		UUID:     uuid,
		Time:     acquireTime,
		Creator:  creator,
		Data:     j.Data,
		Disabled: j.Disabled,
		Perms:    perms,

		StartParam: j.StartParam,
		Run:        runOf(j),
	}, nil
}

// runOf returns the run state a script item resumes from: none for anything
// but a script that is not disabled.
func runOf(j InventoryItemJSON) *ScriptRunJSON {
	if j.Type != "script" || j.Disabled {
		return nil
	}
	return j.Run
}

// newInventoryItem creates an InventoryItem of the given INVENTORY_* type with
// a fresh UUID, the current time, owner as the Creator, and full owner
// permissions (BASE/OWNER/NEXT = PERM_ALL, GROUP/EVERYONE = 0).  Data is
// type-specific (script path/text, notecard text, object JSON, asset UUID).
func newInventoryItem(name string, invType int, data, owner string) InventoryItem {
	return InventoryItem{
		Name:    name,
		Type:    invType,
		UUID:    NewUUID(),
		Time:    time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		Creator: owner,
		Data:    data,
		Perms: [5]int{
			MaskBase:     PermAll,
			MaskOwner:    PermAll,
			MaskGroup:    0,
			MaskEveryone: 0,
			MaskNext:     PermAll,
		},
	}
}

// NewScriptInventoryItem creates an InventoryItem of type InventoryScript.
// name is the display name, data is a file path or inline script text, and
// owner is used as the Creator UUID.
func NewScriptInventoryItem(name, data, owner string) InventoryItem {
	return newInventoryItem(name, InventoryScript, data, owner)
}

func parsePrimJSON(pj PrimJSON) (Prim, error) {
	base := &PrimBase{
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
	base.Creator = pj.Creator
	if base.Creator == "" {
		base.Creator = base.Owner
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
