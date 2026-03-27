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

// A Prim is any type of prim.
type Prim interface {
	IsPrim() bool
	Base() *PrimBase
}

// An Object is one ore more linked prims.  The first prim is the root prim and
// it's Pos and Rot are global positions.  All other prims are child prims and
// their Pos and Rot are relative to the root prim.
//
// If an object has a single prim then that prim's link number is 0.  If an
// object has multiple prims then ther link number is there index into Prims + 1
// (the root prim in a multi-prim object is 1, not 0).
type Object struct {
	Prims []Prim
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
	UUID   string
	Owner  string
	Object *Object // the object this prim belongs to

	mu sync.Mutex // guards all mutable fields below

	Name        string // Name of the prim
	Desc        string // Description of the prim
	Type        int    // Type of the prim
	Size        Vector
	Pos         Vector   // Child prim's relative position or root prims location
	Rot         Rotation // Child prim's relative rotation or root prims rotation
	Group       string   // UUID of the prim's group (NullKey if none)
	PassTouches int      // PASS_IF_NOT_HANDLED / PASS_ALWAYS / PASS_NEVER

	Scripts []*Sim // Scripts running in this prim

	// TODO: add support for inventory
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
		PrimBase: PrimBase{
			UUID:   NewUUID(),
			Owner:  "00000000-0000-0000-0000-000000000002",
			Object: obj,
			Name:   "Object",
			Type:   PrimTypeBox,
			Size:   Vector{0.5, 0.5, 0.5},
			Rot:    Rotation{0.0, 0.0, 0.0, 1.0},
			Group:  NullKey,
		},
		TopSize: Vector{1.0, 1.0, 0.0},
	}
	obj.Prims = []Prim{p}
	return p
}

// The prim:"N" struct tag on each field indicates its 1-based position in the
// PRIM_TYPE parameter list returned/consumed by llGetPrimitiveParams and
// llSetPrimitiveParams.  Position 0 is always the integer prim type code
// (PrimBase.Type), so shape-specific fields start at 1.  The reflect helpers
// in the simulator package use these tags rather than relying on field order.

type (
	Box struct {
		PrimBase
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
		PrimBase
		HoleShape int     `prim:"1"`
		Cut       Vector  `prim:"2"`
		Hollow    float32 `prim:"3"`
		Twist     Vector  `prim:"4"`
		Dimple    Vector  `prim:"5"`
	}

	Torus struct {
		PrimBase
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
		PrimBase
		Map  string `prim:"1"`
		Type int    `prim:"2"`
	}
)

// deliverToScripts enqueues eventName to every script in the list.
func deliverToScripts(scripts []*Sim, eventName string, args []Value) {
	for _, sim := range scripts {
		sim.EnqueueEvent(eventName, args...)
	}
}

// DeliverTouch routes a touch_start, touch, or touch_end event to the
// appropriate scripts according to the prim's PassTouches setting.
//
//   - PassAlways: deliver to the root prim's scripts.
//   - PassNever: deliver to this prim's scripts.
//   - PassIfNotHandled: deliver to this prim's scripts if any of them has a
//     handler for the event; otherwise deliver to the root prim's scripts.
func (p *PrimBase) DeliverTouch(eventName string, args ...Value) {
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
		deliverToScripts(rootScripts, eventName, args)

	case PassNever:
		deliverToScripts(scripts, eventName, args)

	default: // PassIfNotHandled
		for _, sim := range scripts {
			if sim.HasEventHandler(eventName) {
				deliverToScripts(scripts, eventName, args)
				return
			}
		}
		root.Lock()
		rootScripts := append([]*Sim(nil), root.Scripts...)
		root.Unlock()
		deliverToScripts(rootScripts, eventName, args)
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
