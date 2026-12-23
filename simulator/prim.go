// Package prim provides support for simulating prims.  Only a prim's state is
// kept track of.  A script always has an associated object.  If no object is
// provided then use DefaultObject to get an object.
// This is no longer a package comment.

package simulator

import (
	"crypto/rand"
	"fmt"
	"strings"
	"sync"
)

// NullKey is the LSL null key constant.
const NullKey = "00000000-0000-0000-0000-000000000000"

// NewUUID generates a random RFC 4122 version 4 UUID string.
func NewUUID() string {
	var b [16]byte
	rand.Read(b[:])             //nolint:errcheck
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant bits
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// The simulator should change vval and rval to be prim.Vector and prim.Rotation.
type (
	Vector   [3]float32
	Rotation [4]float32
)

// WorldPos returns the world-space position of p.  Child prim offsets require
// applying the root's rotation to transform correctly; instead we always use
// the root prim's position as a sufficient approximation for range checks.
func (p *PrimBase) WorldPos() Vector {
	if p.Object != nil && len(p.Object.Prims) > 0 {
		root := p.Object.Prims[0].Base()
		root.Lock()
		pos := root.Pos
		root.Unlock()
		return pos
	}
	p.Lock()
	pos := p.Pos
	p.Unlock()
	return pos
}

// distanceSq returns the squared Euclidean distance between two positions.
// Using squared distance avoids a sqrt and is sufficient for range comparisons.
func distanceSq(a, b Vector) float32 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	dz := a[2] - b[2]
	return dx*dx + dy*dy + dz*dz
}

// These constants define LSL limits
const (
	MaxPrims    = 256.0 // Maximum number of prims in an object.
	MaxDistance = 64.0  // Maximum distance a child can be from the parent
	MaxName     = 63    // Maximum UTF-8 length of the prim's name
	MaxDesc     = 127   // Maximum UTF-8 length of the prim's description
)

// PassTouches constants for llPassTouches / PrimBase.PassTouches.
const (
	PassIfNotHandled = 0 // PASS_IF_NOT_HANDLED: pass touch to root only if no touch handler in this prim
	PassAlways       = 1 // PASS_ALWAYS: always pass touch to root
	PassNever        = 2 // PASS_NEVER: never pass touch to root
)

// AllSides is LSL's ALL_SIDES face selector: a setter applies to every face and
// a getter reads the first face.
const AllSides = -1

// DefaultTexture is the UUID of SL's grid default ("Plywood") texture, returned
// for any face that has not had a texture assigned; matches the LSL constant
// TEXTURE_DEFAULT / TEXTURE_PLYWOOD.
//
// D16 NOTE: the rez+XferScript harness (2026-06-20) read a fresh prim's face as
// 5748decc... (TEXTURE_BLANK), but that was a CLIENT-side artifact -- the test
// viewer is configured to texture new prims blank instead of plywood.  The
// authoritative GRID default is plywood (89556747...), so elslsim models that.
const DefaultTexture = "89556747-24cb-43ed-920b-47caed15465f"

// Face holds the per-face appearance of a prim.  The simulator stores these as
// data only; nothing is rendered.  Repeats/Offsets use the x and y components
// (the z component is unused, mirroring SL's PRIM_TEXTURE vectors).
type Face struct {
	Texture  string  // texture UUID (or the raw name passed to llSetTexture)
	Repeats  Vector  // texture scale: <horizontal, vertical, 0> (llScaleTexture)
	Offsets  Vector  // texture offset: <horizontal, vertical, 0> (llOffsetTexture)
	Rotation float32 // texture rotation in radians
	Color    Vector  // <r, g, b> in 0..1
	Alpha    float32 // opacity in 0..1
	Material string  // render-material name/UUID (llSetRenderMaterial); "" = none

	// params holds the per-face PRIM_* parameters stored generically (bump/shiny,
	// fullbright, texgen, glow, specular/normal maps, alpha mode, GLTF material,
	// etc.), keyed by PRIM_* code -> the raw value arguments (the face selector
	// is not included).  See primParamSpecs.  nil until first written; reads fall
	// back to the per-code default.
	params map[int32][]Value
}

// DefaultFace returns the SL default appearance of an untouched face.
func DefaultFace() Face {
	return Face{
		Texture: DefaultTexture,
		Repeats: Vector{1, 1, 0},
		Offsets: Vector{0, 0, 0},
		Color:   Vector{1, 1, 1},
		Alpha:   1,
	}
}

// A Prim is any type of prim.
type Prim interface {
	IsPrim() bool
	Base() *PrimBase
}

// LinksetEntry holds a single key-value pair in the linkset datastore.
// Pass is empty for unprotected keys.
type LinksetEntry struct {
	Value string
	Pass  string // empty = unprotected
}

// INVENTORY_* type constants.  These are the integer values used by LSL.
const (
	InventoryAll       = -1
	InventoryTexture   = 0
	InventorySound     = 1
	InventoryLandmark  = 3
	InventoryClothing  = 5
	InventoryObject    = 6
	InventoryNotecard  = 7
	InventoryScript    = 10
	InventoryBodyPart  = 13
	InventoryAnimation = 20
	InventoryGesture   = 21
	InventorySetting   = 56
	InventoryMaterial  = 57
	InventoryNone      = -1
)

// MASK_* permission category indices into InventoryItem.Perms.
const (
	MaskBase     = 0
	MaskOwner    = 1
	MaskGroup    = 2
	MaskEveryone = 3
	MaskNext     = 4
)

// PERM_* permission bit values.
const (
	PermAll      = 0x7FFFFFFF
	PermCopy     = 0x00008000
	PermModify   = 0x00004000
	PermMove     = 0x00080000
	PermTransfer = 0x00002000
)

// InventoryItem represents one item in a prim's inventory.
// Data is type-specific: for scripts it is a file path or script text;
// for notecards it is the notecard text; for objects it is JSON.
// Perms holds [MASK_BASE, MASK_OWNER, MASK_GROUP, MASK_EVERYONE, MASK_NEXT].
// Disabled is true for scripts received via llGiveInventory that cannot run.
//
// StartParam is the start parameter a script item carries.  SL stores it with
// the inventory ITEM, not with a running script: llRemoteLoadScriptPin sets it,
// and a script delivered stopped and started by hand minutes later still reads
// it from llGetStartParameter (V5, D58).  A script started with no rez reads
// its item's value; a rez gives the script the REZ parameter instead, and
// taking an object into inventory discards the value, so it never outlives a
// take-and-rez.
type InventoryItem struct {
	Name       string  // Name of the item (must be unique within a prim)
	Desc       string  // Description of the item
	Type       int     // INVENTORY_* type constant
	UUID       string  // UUID of the item
	Time       string  // Acquire time in UTC: "YYYY-MM-DDThh:mm:ssZ"
	Creator    string  // UUID of the creator
	Data       string  // Type-specific data (script path/text, notecard text, object JSON)
	Disabled   bool    // true = script received via llGiveInventory; will not run
	StartParam int32   // scripts: what llGetStartParameter returns when started with no rez
	Arrived    float64 // scripts delivered stopped: World clock at delivery; llGetTime counts from it once started (D77)
	HasArrived bool    // Arrived is set
	Perms      [5]int  // Permissions by category: [BASE, OWNER, GROUP, EVERYONE, NEXT]

	Run *ScriptRunJSON // scripts: run state to resume from when started (D78); nil = from the top
}

// An Object is one ore more linked prims.  The first prim is the root prim and
// it's Pos and Rot are global positions.  All other prims are child prims and
// their Pos and Rot are relative to the root prim.
//
// If an object has a single prim then that prim's link number is 0.  If an
// object has multiple prims then ther link number is there index into Prims + 1
// (the root prim in a multi-prim object is 1, not 0).
type Object struct {
	Prims       []Prim
	ldMu        sync.RWMutex // guards LinksetData
	LinksetData map[string]LinksetEntry

	attMu       sync.Mutex // guards the attachment relation below
	attached    *Agent     // avatar this object is attached to (nil = in-world)
	attachPoint int        // ATTACH_* point when attached
}

// Attach records that obj is worn by agent at the given ATTACH_* point.
func (o *Object) Attach(agent *Agent, point int) {
	o.attMu.Lock()
	o.attached = agent
	o.attachPoint = point
	o.attMu.Unlock()
}

// Detach clears any attachment relation, returning the avatar the object was
// attached to (nil if it was already in-world).
func (o *Object) Detach() *Agent {
	o.attMu.Lock()
	defer o.attMu.Unlock()
	agent := o.attached
	o.attached = nil
	o.attachPoint = 0
	return agent
}

// Attachment reports the avatar the object is attached to (nil if in-world) and
// the ATTACH_* point.
func (o *Object) Attachment() (*Agent, int) {
	o.attMu.Lock()
	defer o.attMu.Unlock()
	return o.attached, o.attachPoint
}

// The various types of prims supported.  The simulator only keeps track of values set.  It does not simulate the object itself.
const (
	PrimTypeBox = iota
	PrimTypeCylinder
	PrimTypePrism
	PrimTypeSphere
	PrimTypeTorus
	PrimTypeTube
	PrimTypeRing
	PrimTypeSculpt
)

// PrimBase defines the shared attributes of all prims.
//
// UUID and Owner are read-only after construction and may be accessed without
// holding the mutex.  All other fields are mutable and must be accessed while
// holding the mutex via Lock/Unlock.  Every prim in the same object shares the
// same Owner value.
type PrimBase struct {
	// Read-only after construction -- no lock required.
	UUID    string
	Owner   string
	Creator string  // UUID of the prim's creator (llGetCreator)
	Object  *Object // the object this prim belongs to

	mu sync.Mutex // guards all mutable fields below

	Name        string // Name of the prim
	Desc        string // Description of the prim
	Type        int    // Type of the prim
	Size        Vector
	Pos         Vector   // Child prim's relative position or root prims location
	Rot         Rotation // Child prim's relative rotation or root prims rotation
	Group       string   // UUID of the prim's group (NullKey if none)
	PassTouches int      // PASS_IF_NOT_HANDLED / PASS_ALWAYS / PASS_NEVER

	Text      string  // Floating text set by llSetText
	TextColor Vector  // Floating text color
	TextAlpha float32 // Floating text alpha (1 = opaque)
	textSet   bool    // Text has been set; until then its alpha reads as 1
	Faces     []Face  // Per-face appearance; nil until first accessed (see ensureFaces)

	// params holds the whole-prim PRIM_* parameters that the simulator stores
	// generically (material, physics flags, flexible, light, omega, sit target,
	// etc.), keyed by PRIM_* code -> the raw value arguments.  See the
	// primParamSpecs table.  nil until first written; reads fall back to the
	// per-code default.
	params map[int32][]Value

	// Physics data stored as values only -- no dynamics are simulated.
	// StatusFlags is the llSetStatus bitmask, but with the three bits a new
	// prim has on held the other way up: see getStatus.
	StatusFlags int32
	Force       Vector
	Torque      Vector
	Buoyancy    float32
	Velocity    Vector      // llSetVelocity / llGetVel
	AngularVel  Vector      // llSetAngularVelocity / llGetOmega
	Health      float32     // combat health 0..100 (Phase 5 G19); see primHealth
	material    *[4]float32 // llSetPhysicsMaterial; nil = the default
	Damage      float32     // damage dealt on collision (llSetDamage)
	healthSet   bool        // true once Health has been explicitly set

	// objectPerms is the object permission mask (llGet/SetObjectPermMask), nil
	// until set -- reads then fall back to the SL default (full owner perms).
	objectPerms *[5]int
	AllowDrop   bool  // llAllowInventoryDrop: non-owners may drop inventory
	ScriptPin   int32 // llSetRemoteScriptAccessPin: pin for llRemoteLoadScriptPin

	// Sit state (Phase 3 G12).  SeatedAgent is the avatar sitting on this prim
	// ("" if none); SitTarget/SitRot is the seat offset; SitText/TouchText are
	// the pie-menu button labels.
	SitTarget Vector
	SitRot    Rotation
	SitFlags  int32

	hasSitTarget bool // SitTarget is set, though it may be <0,0,0>
	sitFlagsSet  bool // SitFlags is set; until then it is the default (sitFlags)
	SitText      string
	TouchText    string
	SeatedAgent  string

	ObjectAnims []string // active object animations (llStartObjectAnimation, G16)

	Scripts   []*Sim          // Scripts running in this prim
	Inventory []InventoryItem // Items in this prim's inventory
}

// baseSides returns the face count of an uncut, unhollowed prim of this type,
// per the SL wiki's Face tables: a revolved shape's base face count is its
// profile's side count -- box 6, cylinder 3, prism 5, tube(square) 4,
// ring(triangle) 3, and sphere/torus(circle)/sculpt 1 (D15, tube/ring corrected
// 2026-06-20; they were wrongly 1).
func (p *PrimBase) baseSides() int {
	switch p.Type {
	case PrimTypeBox:
		return 6
	case PrimTypeCylinder:
		return 3
	case PrimTypePrism:
		return 5
	case PrimTypeTube:
		return 4
	case PrimTypeRing:
		return 3
	default:
		return 1
	}
}

// shapeCutHollow returns the PRIM_TYPE path-cut vector and hollow fraction for
// the linear-path prim types (box/cylinder/prism), reporting ok=false for any
// other type.  Cylinder and Prism are named copies of Box, so all three share
// the Cut (prim:"2") and Hollow (prim:"3") fields.
func shapeCutHollow(p Prim) (cut Vector, hollow float32, ok bool) {
	switch s := p.(type) {
	case *Box:
		return s.Cut, s.Hollow, true
	case *Cylinder:
		return s.Cut, s.Hollow, true
	case *Prism:
		return s.Cut, s.Hollow, true
	}
	return Vector{}, 0, false
}

// isPathCut reports whether a PRIM_TYPE cut vector <begin, end, .> describes an
// actual path cut.  SL's default is <0, 1, 0> (no cut); the simulator also
// treats an unset/zero vector (end <= 0) as no cut, so prims constructed without
// an explicit cut keep their base face count.
func isPathCut(cut Vector) bool {
	begin, end := cut[0], cut[1]
	if end <= 0 {
		return false
	}
	return begin > 0 || end < 1
}

// primNumSides returns the simulator's modeled face count for a prim: the type's
// base count plus the faces introduced by hollow (+1) and a path cut (+2) for
// the box/cylinder/prism types (SL wiki Face tables).  Faces added by profile
// cuts, dimples, and the round-prim shapes are not modeled; those types keep
// their base count.
func primNumSides(p Prim) int {
	n := p.Base().baseSides()
	switch p.Base().Type {
	case PrimTypeBox, PrimTypeCylinder, PrimTypePrism:
		if cut, hollow, ok := shapeCutHollow(p); ok {
			if hollow > 0 {
				n++
			}
			if isPathCut(cut) {
				n += 2
			}
		}
	case PrimTypeSphere:
		// Live SL: a sphere gains faces with hollow (-> 4) or a path cut /
		// profile dimple (-> 3); a plain sphere is 1 (D15, verified live exp-85b).
		// Hollow dominates if both are present (combos not separately verified).
		if s, ok := p.(*Sphere); ok {
			switch {
			case s.Hollow > 0:
				n = 4
			case isPathCut(s.Cut) || isPathCut(s.Dimple):
				n = 3
			}
		}
	}
	return n
}

// ensureFaces lazily initializes p's per-face appearance slice to its modeled
// face count.  The caller must hold the prim lock.
func ensureFaces(p Prim) {
	pb := p.Base()
	if pb.Faces == nil {
		n := primNumSides(p)
		pb.Faces = make([]Face, n)
		for i := range pb.Faces {
			pb.Faces[i] = DefaultFace()
		}
	}
}

// faceIndices returns the face indices a face argument selects: any negative
// number, AllSides (-1) among them, selects every modeled face, an in-range index
// selects just that face, and one past the last selects none.  The caller must
// hold the prim lock and have called ensureFaces.
func (p *PrimBase) faceIndices(face int) []int {
	if face < 0 {
		idx := make([]int, len(p.Faces))
		for i := range idx {
			idx[i] = i
		}
		return idx
	}
	if face >= len(p.Faces) {
		return nil
	}
	return []int{face}
}

// faceFor returns the effective face for a getter: an in-range index returns
// that face, a negative one the first face, and one past the last a face with
// no texture and all else 0 but white (measured 2026-12-22, misc2.lsl).  A prim
// with no faces returns the global default.  The caller must hold the prim
// lock and have called ensureFaces.
func (p *PrimBase) faceFor(face int) Face {
	if len(p.Faces) == 0 {
		return DefaultFace()
	}
	if face < 0 {
		return p.Faces[0]
	}
	if face >= len(p.Faces) {
		return Face{Texture: NullKey, Color: Vector{1, 1, 1}, Alpha: 1}
	}
	return p.Faces[face]
}

func (p *PrimBase) IsPrim() bool    { return true }
func (p *PrimBase) Base() *PrimBase { return p }

// Lock acquires the prim's mutex.  Must be held while reading or writing any
// mutable field (everything except UUID and Owner).
func (p *PrimBase) Lock() { p.mu.Lock() }

// Unlock releases the prim's mutex.
func (p *PrimBase) Unlock() { p.mu.Unlock() }

// DefaultObject returns a single-prim box object with sensible defaults.
func DefaultObject() Prim {
	obj := &Object{}
	p := &Box{
		PrimBase: &PrimBase{
			UUID:    NewUUID(),
			Owner:   "00000000-0000-0000-0000-000000000002",
			Creator: "00000000-0000-0000-0000-000000000002",
			Object:  obj,
			Name:    "Object",
			Type:    PrimTypeBox,
			Size:    Vector{0.5, 0.5, 0.5},
			Rot:     Rotation{0.0, 0.0, 0.0, 1.0},
			Group:   NullKey,
		},
		Cut:     Vector{0.0, 1.0, 0.0}, // SL default path-cut <0,1,0> (no cut), D16
		TopSize: Vector{1.0, 1.0, 0.0},
	}
	obj.Prims = []Prim{p}
	return p
}

// NewCubeObject returns a fresh single-prim object: a 0.5 x 0.5 x 0.5 box named
// name, owned (and created) by owner, positioned at pos.  Used by the CLI
// "create" command; scripts can then reshape it via the PRIM_* setters.
func NewCubeObject(name, owner string, pos Vector) *Object {
	if owner == "" {
		owner = NullKey
	}
	obj := &Object{}
	p := &Box{
		PrimBase: &PrimBase{
			UUID:    NewUUID(),
			Owner:   owner,
			Creator: owner,
			Object:  obj,
			Name:    name,
			Type:    PrimTypeBox,
			Pos:     pos,
			Size:    Vector{0.5, 0.5, 0.5},
			Rot:     Rotation{0, 0, 0, 1},
			Group:   NullKey,
		},
		Cut:     Vector{0.0, 1.0, 0.0}, // SL default path-cut <0,1,0> (no cut), D16
		TopSize: Vector{1.0, 1.0, 0.0},
	}
	obj.Prims = []Prim{p}
	return obj
}

// The prim:"N" struct tag on each field indicates its 1-based position in the
// PRIM_TYPE parameter list returned/consumed by llGetPrimitiveParams and
// llSetPrimitiveParams.  Position 0 is always the integer prim type code
// (PrimBase.Type), so shape-specific fields start at 1.  The reflect helpers
// in the simulator package use these tags rather than relying on field order.

type (
	Box struct {
		*PrimBase
		HoleShape int     `prim:"1"`
		Cut       Vector  `prim:"2"`
		Hollow    float32 `prim:"3"`
		Twist     Vector  `prim:"4"`
		TopSize   Vector  `prim:"5"`
		TopShear  Vector  `prim:"6"`
	}

	Cylinder Box
	Prism    Box

	Sphere struct {
		*PrimBase
		HoleShape int     `prim:"1"`
		Cut       Vector  `prim:"2"`
		Hollow    float32 `prim:"3"`
		Twist     Vector  `prim:"4"`
		Dimple    Vector  `prim:"5"`
	}

	Torus struct {
		*PrimBase
		HoleShape    int     `prim:"1"`
		Cut          Vector  `prim:"2"`
		Hollow       float32 `prim:"3"`
		Twist        Vector  `prim:"4"`
		TopSize      Vector  `prim:"5"`
		TopShear     Vector  `prim:"6"`
		AdvancedCut  Vector  `prim:"7"`
		Taper        Vector  `prim:"8"`
		Revolutions  float32 `prim:"9"`
		RadiusOffset float32 `prim:"10"`
		Skew         float32 `prim:"11"`
	}

	Tube Torus
	Ring Torus

	Sculpt struct {
		*PrimBase
		Map  string `prim:"1"`
		Type int    `prim:"2"`
	}
)

// DeliverEvent enqueues eventName(args) to every script in this prim.  Used for
// non-detection events that target a specific prim (changed, object_rez, ...).
func (p *PrimBase) DeliverEvent(eventName string, args ...Value) {
	p.Lock()
	scripts := append([]*Sim(nil), p.Scripts...)
	p.Unlock()
	for _, sim := range scripts {
		sim.EnqueueEvent(eventName, args...)
	}
}

// deliverToScripts enqueues eventName to every script in the list, carrying the
// given detection context (Category G) and num_detected argument.
func deliverToScripts(scripts []*Sim, eventName string, detected []DetectedRecord) {
	args := []Value{IntVal(int32(len(detected)))}
	for _, sim := range scripts {
		sim.EnqueueEventDetected(eventName, detected, args...)
	}
}

// DeliverTouch routes a touch_start, touch, or touch_end event to the
// appropriate scripts according to the prim's PassTouches setting.  The
// detection records (the touchers) are attached for the llDetected* family and
// num_detected is derived from their count.
//
//   - PassAlways: deliver to the root prim's scripts.
//   - PassNever: deliver to this prim's scripts.
//   - PassIfNotHandled: deliver to this prim's scripts if any of them has a
//     handler for the event; otherwise deliver to the root prim's scripts.
func (p *PrimBase) DeliverTouch(eventName string, detected ...DetectedRecord) {
	p.Lock()
	mode := p.PassTouches
	scripts := append([]*Sim(nil), p.Scripts...)
	p.Unlock()

	root := p.Object.Prims[0].Base()

	switch mode {
	case PassAlways:
		root.Lock()
		rootScripts := append([]*Sim(nil), root.Scripts...)
		root.Unlock()
		deliverToScripts(rootScripts, eventName, detected)

	case PassNever:
		deliverToScripts(scripts, eventName, detected)

	default: // PassIfNotHandled
		for _, sim := range scripts {
			if sim.HasEventHandler(eventName) {
				deliverToScripts(scripts, eventName, detected)
				return
			}
		}
		root.Lock()
		rootScripts := append([]*Sim(nil), root.Scripts...)
		root.Unlock()
		deliverToScripts(rootScripts, eventName, detected)
	}
}

// primLinkNum returns the link number of p within obj.
// Single-prim objects use link number 0; multi-prim objects use 1-based indexing.
func primLinkNum(p *PrimBase, obj *Object) int32 {
	if obj == nil || len(obj.Prims) == 1 {
		return 0
	}
	for i, prim := range obj.Prims {
		if prim.Base() == p {
			return int32(i + 1)
		}
	}
	return 0
}

// FindPrim finds the prim matching the name.  It returns nil if the prim cannot
// be found.  The name can be one of:
//
//	The UUID of a particular prim
//	The NAME of a root prim
//	NAME.CHILD  a child prim named CHILD whose root is NAME
func FindPrim(name string, objects []*Object) Prim {
	// UUID lookup: UUIDs are read-only after construction so no lock is needed.
	for _, obj := range objects {
		for _, p := range obj.Prims {
			if p.Base().UUID == name {
				return p
			}
		}
	}

	// Root prim lookup by name.
	for _, obj := range objects {
		if len(obj.Prims) > 0 {
			root := obj.Prims[0]
			root.Base().Lock()
			rootName := root.Base().Name
			root.Base().Unlock()
			if rootName == name {
				return root
			}
		}
	}

	// NAME.CHILD lookup.
	if strings.Contains(name, ".") {
		for _, obj := range objects {
			if len(obj.Prims) > 1 {
				root := obj.Prims[0].Base()
				root.Lock()
				rootName := root.Name
				root.Unlock()
				for _, child := range obj.Prims[1:] {
					child.Base().Lock()
					childName := child.Base().Name
					child.Base().Unlock()
					if name == rootName+"."+childName {
						return child
					}
				}
			}
		}
	}

	return nil
}
