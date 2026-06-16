package simulator

// This file implements Category G ("detected-event context") of the simulator
// function-mechanism plan: the per-detection state behind the llDetected*
// family.  A detection event (touch, collision, sensor) carries a slice of
// DetectedRecord on the Event; dispatch installs that slice as the running
// script's "current detected" context (Sim.detected) before invoking the
// handler, and llDetected*(index) reads back the matching field.

// Detection-type bits returned by llDetectedType (the AGENT / ACTIVE / PASSIVE
// / SCRIPTED constants exposed to scripts).
const (
	DetectAgent    = 1 // AGENT: the detected entity is an avatar
	DetectActive   = 2 // ACTIVE: a moving / physical object
	DetectPassive  = 4 // PASSIVE: a non-moving, non-scripted object
	DetectScripted = 8 // SCRIPTED: an object running at least one script
)

// Touch sentinel values, matching SL's TOUCH_INVALID_* constants.  A touch face
// or texture coordinate that the source could not supply reads back as these.
const TouchInvalidFace = -1

// touchInvalidTexcoord is SL's TOUCH_INVALID_TEXCOORD (<-1, -1, 0>), returned by
// llDetectedTouchST / llDetectedTouchUV when no surface coordinate is available.
var touchInvalidTexcoord = Vector{-1, -1, 0}

// DetectedRecord is the per-detection context for one detected entity.  The
// llDetected* family indexes into the slice attached to the event being
// handled; out-of-range indices return per-function defaults instead.
type DetectedRecord struct {
	Key        string   // llDetectedKey: UUID of the detected entity
	Name       string   // llDetectedName: legacy name of the entity
	Owner      string   // llDetectedOwner: owner UUID (an avatar owns itself)
	Group      string   // llDetectedGroup: active group UUID (NullKey if none)
	Type       int32    // llDetectedType: AGENT|ACTIVE|PASSIVE|SCRIPTED bitmask
	Pos        Vector   // llDetectedPos: region position of the entity
	Vel        Vector   // llDetectedVel: velocity of the entity
	Rot        Rotation // llDetectedRot: rotation of the entity
	LinkNumber int32    // llDetectedLinkNumber: link touched (touch events)
	Grab       Vector   // llDetectedGrab: grab force (touch+grab)
	Rezzer     string   // llDetectedRezzer: key of the object's rezzer

	// Touch geometry.  Meaningful for the touch_start / touch / touch_end events;
	// NewTouchDetect seeds these with SL's TOUCH_INVALID_* sentinels so an
	// unsupplied coordinate reads back as invalid rather than as a real zero.
	TouchFace     int32  // llDetectedTouchFace: face touched, or TOUCH_INVALID_FACE
	TouchPos      Vector // llDetectedTouchPos: region position of the touch
	TouchST       Vector // llDetectedTouchST: surface s/t coordinate <s, t, 0>
	TouchUV       Vector // llDetectedTouchUV: texture u/v coordinate <u, v, 0>
	TouchNormal   Vector // llDetectedTouchNormal: surface normal at the touch
	TouchBinormal Vector // llDetectedTouchBinormal: surface binormal at the touch
}

// NewTouchDetect returns a DetectedRecord seeded for a touch detection: keys
// default to NullKey, rotation to the identity, and the touch geometry to SL's
// TOUCH_INVALID_* sentinels.  Callers (a touch driver) overwrite the fields
// they have real data for.
func NewTouchDetect() DetectedRecord {
	return DetectedRecord{
		Key:           NullKey,
		Owner:         NullKey,
		Group:         NullKey,
		Rezzer:        NullKey,
		Rot:           Rotation{0, 0, 0, 1},
		TouchFace:     TouchInvalidFace,
		TouchPos:      Vector{0, 0, 0},
		TouchST:       touchInvalidTexcoord,
		TouchUV:       touchInvalidTexcoord,
		TouchNormal:   Vector{0, 0, 0},
		TouchBinormal: Vector{0, 0, 0},
	}
}

// detectedAt returns the detect record at index i for the event currently being
// handled, or the zero record and false if i is out of range (including when no
// detection context is installed).
func (s *Sim) detectedAt(i int32) (DetectedRecord, bool) {
	if i < 0 || int(i) >= len(s.detected) {
		return DetectedRecord{}, false
	}
	return s.detected[i], true
}
