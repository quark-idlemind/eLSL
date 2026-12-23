package simulator

import (
	"fmt"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quark-idlemind/elsl/script"
)

// listenRecord holds a single llListen registration.
type listenRecord struct {
	handle  int32
	channel int32
	name    string // empty = accept any sender name
	id      string // empty or NullKey = accept any sender UUID
	msg     string // empty = accept any message
	active  bool
}

// Sim is an LSL script simulator.
type Sim struct {
	// invalidIL caches, per function or event body, whether SL refuses to
	// run it (checkInvalidIL).  Read and written only on the script's own
	// goroutine, as the handlers are.
	invalidIL map[*script.Block]bool
	jumps     map[*script.Block]bool // likewise, whether it has a jump (hasJump)

	scr      *script.Script
	globals  *Env
	state    string // current state; written only through setState, see stateMu
	states   map[string]*script.State
	funcs    map[string]*script.Function
	builtins map[string]func(*Sim, []Value) Value
	ch       chan any // buffered queue carrying Event or stopEvent (capacity 64)

	// ctl carries requests that must run on the script's own goroutine (a
	// take's capture of the run state, runstate.go): between events, or in
	// a handler that can be captured where it stands; loopDone is closed
	// when that goroutine's runLoop returns, and is nil for a sim no
	// goroutine runs (a synchronous world).
	ctl      chan func()
	loopDone chan struct{}

	// A handler in flight when its object is taken resumes in the copy
	// (D81, runstate.go).  frame records the handler running now (the
	// script's own goroutine only; nil between events and in a synchronous
	// world); resume is a saved handler a rez handed over, to run before the
	// first event, and replay the one being replayed.  takeReq counts the
	// takes waiting for a capture, so that a busy handler serves them at its
	// next statement; inCall counts the library calls in progress.  gvars
	// caches globalVars.
	frame   *frameLog
	resume  *frameReplay
	replay  *frameReplay
	takeReq atomic.Int32
	inCall  int
	missed  bool // the call under way was given a name that is not there; see missing
	gvars   []*script.VariableDecl

	// A state change made inside a FUNCTION does not abort the handler in SL:
	// the function returns, the rest of the event handler runs, and the switch
	// happens when the handler ends (measured in-world 2026-07-27; divergence
	// D49).  Executed directly in an EVENT it aborts immediately.  callDepth
	// tells the two apart, and pendingState carries the deferred switch -- the
	// LAST one set wins, except that a change to the current state is ignored
	// and leaves a pending one alone; an event-level change overrides it.
	// stateMu guards writes of state against HasEventHandler, the one reader
	// on another script's goroutine (a script asking whether a peer would
	// handle link_message).  The script's own goroutine reads state without
	// the lock, which is safe because it is also the only writer.  The lock
	// is never held across a call, so it cannot take part in a lock cycle.
	stateMu sync.Mutex

	callDepth    int
	overflow     bool // the call stack ran out, and the panic that says so is on its way up
	pendingState string
	hasPending   bool

	// resetGen counts llResetScript calls.  A transition in flight has to be
	// able to tell that a reset happened underneath it: switchState dispatches
	// state_exit, and an llResetScript in THAT handler restarts the script, so
	// the transition must be abandoned rather than completed on top of the
	// fresh script.  Comparing s.state before and after cannot see it, because
	// a reset lands in default and the exiting state often IS default.
	resetGen int

	stopped atomic.Bool // set true when the script is terminated

	// abort is set by Abort from another goroutine and read before every
	// statement.  Two flags rather than one because "give up" and "gave up"
	// are different questions: the first is asked by the interpreter on the
	// script's goroutine, the second by whoever wants to know afterwards
	// how the run ended, and a run that was told to stop after it had
	// already finished must not be reported as abandoned.
	abort   atomic.Bool
	aborted atomic.Bool

	// resetReq is set by requestReset (llResetOtherScript) from another
	// script's goroutine and honoured on this script's own: at the next
	// statement of a handler in flight, or before the next event.  dying marks
	// a script that has removed its own inventory item: it is gone, but it
	// still finishes what it is running until it sleeps or the handler ends
	// (see retireSelf).
	resetReq atomic.Bool
	dying    atomic.Bool

	// resetWake wakes a script asleep in llSleep when resetReq is set, and
	// resetGrace (the script's own goroutine only) is true from the moment
	// such a sleep was cut short until the reset is performed: see
	// requestReset and resetCheckpoint.  leaf caches which user functions
	// make no call at all.
	resetWake  chan struct{}
	resetGrace bool
	leaf       map[*script.Function]bool

	// The queue a reset by another script drops is fixed by the CALL, not by
	// when this script gets round to performing it (D80): see requestReset.
	// queueMu orders the stamping and queueing of an Event (evSeq is the
	// stamp of the last one) against a reset's drain, and resetCut is the
	// last stamp the pending reset drops.  frameResets (the script's own
	// goroutine only) lists the scripts this one has reset in its current
	// frame; endFrame sends the requests.
	queueMu     sync.Mutex
	evSeq       uint64
	resetCut    atomic.Uint64
	frameResets []*Sim

	Out        io.Writer // output for llSay/llOwnerSay etc.
	Prim       *PrimBase // prim this script is running inside (convenience accessor)
	Object     *Object   // the object (linked set) containing this prim
	ScriptName string    // inventory name of this script
	World      *World    // shared world registry; set after New for broadcasts and dynamic ops

	// Virtual clock (clock.go).  epoch anchors virtual time 0 to a wall-clock
	// time and localNow is the virtual clock in seconds; both are only used
	// when the sim has no World (a World-attached sim shares the World's
	// clock) and are only touched from the script's goroutine.  timeBase is
	// the llGetTime zero point and autoAdvance is how far the clock moves
	// after each dispatched event (simAutoAdvance builtin; 0 = off).
	epoch       time.Time
	localNow    float64
	timeBase    float64
	autoAdvance float64

	// Scheduling state (Phase 3 G10/G13), guarded by schedMu: the timer and any
	// repeating sensor live on the World clock, fired by World.fireDue.
	schedMu     sync.Mutex
	timer       float64                // llSetTimerEvent interval (0 = off)
	timerNext   float64                // next timer fire time on the World clock
	tickQueued  bool                   // a timer event is in the queue (pending.go)
	tickRunning bool                   // the timer handler is running (schedMu)
	tickAfter   float64                // no tick before this, however short the interval (schedMu)
	minDelay    float64                // llMinEventDelay throttle (stored, not enforced)
	sensorReq   *sensorRequest         // active llSensorRepeat, nil if none
	sensorNext  float64                // next sensor-repeat fire time on the World clock
	sweepQueued bool                   // a repeated sensor's answer is in the queue
	targets     map[int32]targetReg    // llTarget registrations (Phase 5 G18)
	rotTargets  map[int32]rotTargetReg // llRotTarget registrations
	nextTarget  int32                  // next target handle

	// Events waiting for the region to get round to them (pending.go).  The
	// changed fields are guarded by queueMu; the others belong to the
	// script's own goroutine.
	changedBits   int32          // own edits not reported yet
	changedQueued bool           // a changed event made of them is in the queue
	paced         bool           // a run under DrainTimed: events take time, see framePassed
	entering      bool           // a state change has just queued state_entry
	idled         bool           // the script had nothing queued until flushPending
	sensorAsked   *sensorRequest // llSensor not answered yet
	deferred      []func()       // see later

	// detected is the current event's detection context (Category G): the slice
	// the llDetected* family indexes into.  dispatch installs the handled
	// event's records here; it is nil for non-detection events.
	detected []DetectedRecord

	// Permission state (Category D).  permGranted is the mask currently held by
	// the script and permAgent is the UUID it is held for (NullKey if none).
	// AutoGrantPerms drives the headless auto-grant policy in grantPermissions.
	permGranted    int32
	permAgent      string
	AutoGrantPerms bool

	// memLimit is the script's Mono memory budget in bytes (llGetMemoryLimit /
	// llSetMemoryLimit); the simulator models no real allocation (Phase 1 G1).
	memLimit int32

	// startParam is the start parameter llGetStartParameter reports: the one an
	// llRezObject rez carried in on_rez, or the one llRemoteLoadScriptPin
	// delivered with, which arrives with no event at all (D54).
	startParam int32
	// running is the script's run state (llGetScriptState / llSetScriptState); a
	// stopped script does not dispatch events.  Default true.
	running atomic.Bool

	listenMu   sync.Mutex
	listeners  []listenRecord
	nextHandle int32
}

// New creates a Sim from a parsed script and initializes global state.
// If p is nil, DefaultObject is used.
func New(scr *script.Script, p Prim, out io.Writer) *Sim {
	if p == nil {
		p = DefaultObject()
	}
	s := &Sim{
		scr:            scr,
		states:         make(map[string]*script.State),
		funcs:          make(map[string]*script.Function),
		ch:             make(chan any, 64),
		ctl:            make(chan func()),
		resetWake:      make(chan struct{}, 1),
		Out:            out,
		Prim:           p.Base(),
		epoch:          time.Now().UTC(),
		permAgent:      NullKey,
		AutoGrantPerms: true,
		memLimit:       monoMemoryLimit,
	}
	s.running.Store(true)
	s.builtins = makeBuiltins()
	s.globals = NewEnv(nil)
	if p.Base().Object != nil {
		s.Object = p.Base().Object
	} else {
		s.Object = &Object{Prims: []Prim{p}}
		p.Base().Object = s.Object
	}

	// Pre-define common LSL constants (most are inlined by optimizer, but just in case)
	s.globals.Define("TRUE", IntVal(TRUE))
	s.globals.Define("FALSE", IntVal(FALSE))
	s.globals.Define("NULL_KEY", KeyVal(NULL_KEY))
	s.globals.Define("ZERO_VECTOR", VectorVal(0, 0, 0))
	s.globals.Define("ZERO_ROTATION", RotationVal(0, 0, 0, 1))
	s.globals.Define("EOF", StringVal(EOF))
	s.globals.Define("PI", FloatVal(PI))
	s.globals.Define("TWO_PI", FloatVal(TWO_PI))
	s.globals.Define("PI_BY_TWO", FloatVal(PI_BY_TWO))
	s.globals.Define("DEG_TO_RAD", FloatVal(DEG_TO_RAD))
	s.globals.Define("RAD_TO_DEG", FloatVal(RAD_TO_DEG))
	s.globals.Define("SQRT2", FloatVal(SQRT2))
	s.globals.Define("PUBLIC_CHANNEL", IntVal(PUBLIC_CHANNEL))
	s.globals.Define("DEBUG_CHANNEL", IntVal(DEBUG_CHANNEL))
	s.globals.Define("OBJECT_NAME", IntVal(OBJECT_NAME))
	s.globals.Define("OBJECT_DESC", IntVal(OBJECT_DESC))
	s.globals.Define("OBJECT_POS", IntVal(OBJECT_POS))
	s.globals.Define("OBJECT_ROT", IntVal(OBJECT_ROT))
	s.globals.Define("OBJECT_VELOCITY", IntVal(OBJECT_VELOCITY))
	s.globals.Define("OBJECT_OWNER", IntVal(OBJECT_OWNER))
	s.globals.Define("OBJECT_GROUP", IntVal(OBJECT_GROUP))
	s.globals.Define("OBJECT_CREATOR", IntVal(OBJECT_CREATOR))
	s.globals.Define("AGENT", IntVal(AGENT))
	s.globals.Define("ACTIVE", IntVal(ACTIVE))
	s.globals.Define("PASSIVE", IntVal(PASSIVE))
	s.globals.Define("SCRIPTED", IntVal(SCRIPTED))
	s.globals.Define("CHANGED_INVENTORY", IntVal(CHANGED_INVENTORY))
	s.globals.Define("CHANGED_COLOR", IntVal(CHANGED_COLOR))
	s.globals.Define("CHANGED_SHAPE", IntVal(CHANGED_SHAPE))
	s.globals.Define("CHANGED_SCALE", IntVal(CHANGED_SCALE))
	s.globals.Define("CHANGED_TEXTURE", IntVal(CHANGED_TEXTURE))
	s.globals.Define("CHANGED_LINK", IntVal(CHANGED_LINK))
	s.globals.Define("CHANGED_ALLOWED_DROP", IntVal(CHANGED_ALLOWED_DROP))
	s.globals.Define("CHANGED_OWNER", IntVal(CHANGED_OWNER))
	s.globals.Define("CHANGED_REGION", IntVal(CHANGED_REGION))
	s.globals.Define("CHANGED_TELEPORT", IntVal(CHANGED_TELEPORT))

	// PRIM_* constants
	s.globals.Define("PRIM_MATERIAL", IntVal(PRIM_MATERIAL))
	s.globals.Define("PRIM_PHYSICS", IntVal(PRIM_PHYSICS))
	s.globals.Define("PRIM_TEMP_ON_REZ", IntVal(PRIM_TEMP_ON_REZ))
	s.globals.Define("PRIM_PHANTOM", IntVal(PRIM_PHANTOM))
	s.globals.Define("PRIM_POSITION", IntVal(PRIM_POSITION))
	s.globals.Define("PRIM_SIZE", IntVal(PRIM_SIZE))
	s.globals.Define("PRIM_ROTATION", IntVal(PRIM_ROTATION))
	s.globals.Define("PRIM_TYPE", IntVal(PRIM_TYPE))
	s.globals.Define("PRIM_TEXTURE", IntVal(PRIM_TEXTURE))
	s.globals.Define("PRIM_COLOR", IntVal(PRIM_COLOR))
	s.globals.Define("PRIM_BUMP_SHINY", IntVal(PRIM_BUMP_SHINY))
	s.globals.Define("PRIM_FULLBRIGHT", IntVal(PRIM_FULLBRIGHT))
	s.globals.Define("PRIM_FLEXIBLE", IntVal(PRIM_FLEXIBLE))
	s.globals.Define("PRIM_POINT_LIGHT", IntVal(PRIM_POINT_LIGHT))
	s.globals.Define("PRIM_CAST_SHADOWS", IntVal(PRIM_CAST_SHADOWS))
	s.globals.Define("PRIM_NAME", IntVal(PRIM_NAME))
	s.globals.Define("PRIM_DESC", IntVal(PRIM_DESC))
	s.globals.Define("PRIM_ROT_LOCAL", IntVal(PRIM_ROT_LOCAL))
	s.globals.Define("PRIM_OMEGA", IntVal(PRIM_OMEGA))
	s.globals.Define("PRIM_POS_LOCAL", IntVal(PRIM_POS_LOCAL))
	s.globals.Define("PRIM_LINK_TARGET", IntVal(PRIM_LINK_TARGET))
	s.globals.Define("PRIM_SLICE", IntVal(PRIM_SLICE))
	s.globals.Define("PRIM_SPECULAR", IntVal(PRIM_SPECULAR))
	s.globals.Define("PRIM_NORMAL", IntVal(PRIM_NORMAL))
	s.globals.Define("PRIM_ALPHA_MODE", IntVal(PRIM_ALPHA_MODE))
	s.globals.Define("PRIM_ALLOW_UNSIT", IntVal(PRIM_ALLOW_UNSIT))
	s.globals.Define("PRIM_SCRIPTED_SIT_ONLY", IntVal(PRIM_SCRIPTED_SIT_ONLY))
	s.globals.Define("PRIM_SIT_TARGET", IntVal(PRIM_SIT_TARGET))

	// PRIM_TYPE_* sub-constants
	s.globals.Define("PRIM_TYPE_BOX", IntVal(PRIM_TYPE_BOX))
	s.globals.Define("PRIM_TYPE_CYLINDER", IntVal(PRIM_TYPE_CYLINDER))
	s.globals.Define("PRIM_TYPE_PRISM", IntVal(PRIM_TYPE_PRISM))
	s.globals.Define("PRIM_TYPE_SPHERE", IntVal(PRIM_TYPE_SPHERE))
	s.globals.Define("PRIM_TYPE_TORUS", IntVal(PRIM_TYPE_TORUS))
	s.globals.Define("PRIM_TYPE_TUBE", IntVal(PRIM_TYPE_TUBE))
	s.globals.Define("PRIM_TYPE_RING", IntVal(PRIM_TYPE_RING))
	s.globals.Define("PRIM_TYPE_SCULPT", IntVal(PRIM_TYPE_SCULPT))

	// PRIM_MATERIAL_* sub-constants
	s.globals.Define("PRIM_MATERIAL_STONE", IntVal(PRIM_MATERIAL_STONE))
	s.globals.Define("PRIM_MATERIAL_METAL", IntVal(PRIM_MATERIAL_METAL))
	s.globals.Define("PRIM_MATERIAL_GLASS", IntVal(PRIM_MATERIAL_GLASS))
	s.globals.Define("PRIM_MATERIAL_WOOD", IntVal(PRIM_MATERIAL_WOOD))
	s.globals.Define("PRIM_MATERIAL_FLESH", IntVal(PRIM_MATERIAL_FLESH))
	s.globals.Define("PRIM_MATERIAL_PLASTIC", IntVal(PRIM_MATERIAL_PLASTIC))
	s.globals.Define("PRIM_MATERIAL_RUBBER", IntVal(PRIM_MATERIAL_RUBBER))
	s.globals.Define("PRIM_MATERIAL_LIGHT", IntVal(PRIM_MATERIAL_LIGHT))

	// PRIM_HOLE_* sub-constants
	s.globals.Define("PRIM_HOLE_DEFAULT", IntVal(PRIM_HOLE_DEFAULT))
	s.globals.Define("PRIM_HOLE_CIRCLE", IntVal(PRIM_HOLE_CIRCLE))
	s.globals.Define("PRIM_HOLE_SQUARE", IntVal(PRIM_HOLE_SQUARE))
	s.globals.Define("PRIM_HOLE_TRIANGLE", IntVal(PRIM_HOLE_TRIANGLE))

	// PRIM_SCULPT_* sub-constants
	s.globals.Define("PRIM_SCULPT_TYPE_SPHERE", IntVal(PRIM_SCULPT_TYPE_SPHERE))
	s.globals.Define("PRIM_SCULPT_TYPE_TORUS", IntVal(PRIM_SCULPT_TYPE_TORUS))
	s.globals.Define("PRIM_SCULPT_TYPE_PLANE", IntVal(PRIM_SCULPT_TYPE_PLANE))
	s.globals.Define("PRIM_SCULPT_TYPE_CYLINDER", IntVal(PRIM_SCULPT_TYPE_CYLINDER))
	s.globals.Define("PRIM_SCULPT_FLAG_ANIMESH", IntVal(PRIM_SCULPT_FLAG_ANIMESH))
	s.globals.Define("PRIM_SCULPT_FLAG_INVERT", IntVal(PRIM_SCULPT_FLAG_INVERT))
	s.globals.Define("PRIM_SCULPT_FLAG_MIRROR", IntVal(PRIM_SCULPT_FLAG_MIRROR))

	// PRIM_TEXGEN_* sub-constants
	s.globals.Define("PRIM_TEXGEN_DEFAULT", IntVal(PRIM_TEXGEN_DEFAULT))
	s.globals.Define("PRIM_TEXGEN_PLANAR", IntVal(PRIM_TEXGEN_PLANAR))

	// PRIM_SHINY_* sub-constants
	s.globals.Define("PRIM_SHINY_NONE", IntVal(PRIM_SHINY_NONE))
	s.globals.Define("PRIM_SHINY_LOW", IntVal(PRIM_SHINY_LOW))
	s.globals.Define("PRIM_SHINY_MEDIUM", IntVal(PRIM_SHINY_MEDIUM))
	s.globals.Define("PRIM_SHINY_HIGH", IntVal(PRIM_SHINY_HIGH))

	// PRIM_BUMP_* sub-constants
	s.globals.Define("PRIM_BUMP_NONE", IntVal(PRIM_BUMP_NONE))

	// LINK_* constants
	s.globals.Define("LINK_ROOT", IntVal(LINK_ROOT))
	s.globals.Define("LINK_SET", IntVal(LINK_SET))
	s.globals.Define("LINK_ALL_OTHERS", IntVal(LINK_ALL_OTHERS))
	s.globals.Define("LINK_ALL_CHILDREN", IntVal(LINK_ALL_CHILDREN))
	s.globals.Define("LINK_THIS", IntVal(LINK_THIS))

	s.globals.Define("PASS_IF_NOT_HANDLED", IntVal(PASS_IF_NOT_HANDLED))
	s.globals.Define("PASS_ALWAYS", IntVal(PASS_ALWAYS))
	s.globals.Define("PASS_NEVER", IntVal(PASS_NEVER))

	// PERMISSION_* constants for llRequestPermissions / run_time_permissions.
	s.globals.Define("PERMISSION_DEBIT", IntVal(PERMISSION_DEBIT))
	s.globals.Define("PERMISSION_TAKE_CONTROLS", IntVal(PERMISSION_TAKE_CONTROLS))
	s.globals.Define("PERMISSION_REMAP_CONTROLS", IntVal(PERMISSION_REMAP_CONTROLS))
	s.globals.Define("PERMISSION_TRIGGER_ANIMATION", IntVal(PERMISSION_TRIGGER_ANIMATION))
	s.globals.Define("PERMISSION_ATTACH", IntVal(PERMISSION_ATTACH))
	s.globals.Define("PERMISSION_RELEASE_OWNERSHIP", IntVal(PERMISSION_RELEASE_OWNERSHIP))
	s.globals.Define("PERMISSION_CHANGE_LINKS", IntVal(PERMISSION_CHANGE_LINKS))
	s.globals.Define("PERMISSION_CHANGE_JOINTS", IntVal(PERMISSION_CHANGE_JOINTS))
	s.globals.Define("PERMISSION_CHANGE_PERMISSIONS", IntVal(PERMISSION_CHANGE_PERMISSIONS))
	s.globals.Define("PERMISSION_TRACK_CAMERA", IntVal(PERMISSION_TRACK_CAMERA))
	s.globals.Define("PERMISSION_CONTROL_CAMERA", IntVal(PERMISSION_CONTROL_CAMERA))
	s.globals.Define("PERMISSION_TELEPORT", IntVal(PERMISSION_TELEPORT))
	s.globals.Define("PERMISSION_SILENT_ESTATE_MANAGEMENT", IntVal(PERMISSION_SILENT_ESTATE_MANAGEMENT))
	s.globals.Define("PERMISSION_OVERRIDE_ANIMATIONS", IntVal(PERMISSION_OVERRIDE_ANIMATIONS))
	s.globals.Define("PERMISSION_RETURN_OBJECTS", IntVal(PERMISSION_RETURN_OBJECTS))

	// TOUCH_INVALID_* sentinels returned by the llDetectedTouch* family.
	s.globals.Define("TOUCH_INVALID_FACE", IntVal(TOUCH_INVALID_FACE))
	s.globals.Define("TOUCH_INVALID_VECTOR", VectorVal(0, 0, 0))
	s.globals.Define("TOUCH_INVALID_TEXCOORD", VectorVal(-1, -1, 0))

	// AGENT_* info bits returned by llGetAgentInfo (Category F).
	s.globals.Define("AGENT_FLYING", IntVal(AGENT_FLYING))
	s.globals.Define("AGENT_ATTACHMENTS", IntVal(AGENT_ATTACHMENTS))
	s.globals.Define("AGENT_SCRIPTED", IntVal(AGENT_SCRIPTED))
	s.globals.Define("AGENT_SITTING", IntVal(AGENT_SITTING))
	s.globals.Define("AGENT_ON_OBJECT", IntVal(AGENT_ON_OBJECT))

	// ATTACH_* attachment points for llAttachToAvatar / llGetAttached.
	s.globals.Define("ATTACH_CHEST", IntVal(ATTACH_CHEST))
	s.globals.Define("ATTACH_HEAD", IntVal(ATTACH_HEAD))
	s.globals.Define("ATTACH_LSHOULDER", IntVal(ATTACH_LSHOULDER))
	s.globals.Define("ATTACH_RSHOULDER", IntVal(ATTACH_RSHOULDER))
	s.globals.Define("ATTACH_LHAND", IntVal(ATTACH_LHAND))
	s.globals.Define("ATTACH_RHAND", IntVal(ATTACH_RHAND))
	s.globals.Define("ATTACH_LFOOT", IntVal(ATTACH_LFOOT))
	s.globals.Define("ATTACH_RFOOT", IntVal(ATTACH_RFOOT))
	s.globals.Define("ATTACH_BACK", IntVal(ATTACH_BACK))
	s.globals.Define("ATTACH_PELVIS", IntVal(ATTACH_PELVIS))
	s.globals.Define("ATTACH_MOUTH", IntVal(ATTACH_MOUTH))
	s.globals.Define("ATTACH_CHIN", IntVal(ATTACH_CHIN))
	s.globals.Define("ATTACH_LEAR", IntVal(ATTACH_LEAR))
	s.globals.Define("ATTACH_REAR", IntVal(ATTACH_REAR))
	s.globals.Define("ATTACH_LEYE", IntVal(ATTACH_LEYE))
	s.globals.Define("ATTACH_REYE", IntVal(ATTACH_REYE))
	s.globals.Define("ATTACH_NOSE", IntVal(ATTACH_NOSE))

	// STATUS_* flags for llSetStatus / llGetStatus (Phase 1 G5).
	s.globals.Define("STATUS_PHYSICS", IntVal(STATUS_PHYSICS))
	s.globals.Define("STATUS_ROTATE_X", IntVal(STATUS_ROTATE_X))
	s.globals.Define("STATUS_ROTATE_Y", IntVal(STATUS_ROTATE_Y))
	s.globals.Define("STATUS_ROTATE_Z", IntVal(STATUS_ROTATE_Z))
	s.globals.Define("STATUS_PHANTOM", IntVal(STATUS_PHANTOM))
	s.globals.Define("STATUS_SANDBOX", IntVal(STATUS_SANDBOX))
	s.globals.Define("STATUS_BLOCK_GRAB", IntVal(STATUS_BLOCK_GRAB))
	s.globals.Define("STATUS_DIE_AT_EDGE", IntVal(STATUS_DIE_AT_EDGE))
	s.globals.Define("STATUS_RETURN_AT_EDGE", IntVal(STATUS_RETURN_AT_EDGE))
	s.globals.Define("STATUS_CAST_SHADOWS", IntVal(STATUS_CAST_SHADOWS))
	s.globals.Define("STATUS_BLOCK_GRAB_OBJECT", IntVal(STATUS_BLOCK_GRAB_OBJECT))
	s.globals.Define("STATUS_DIE_AT_NO_ENTRY", IntVal(STATUS_DIE_AT_NO_ENTRY))

	// DATA_* selectors for llRequestAgentData (Phase 2 G8).
	s.globals.Define("DATA_ONLINE", IntVal(DATA_ONLINE))
	s.globals.Define("DATA_NAME", IntVal(DATA_NAME))
	s.globals.Define("DATA_BORN", IntVal(DATA_BORN))
	s.globals.Define("DATA_RATING", IntVal(DATA_RATING))
	s.globals.Define("DATA_SIM_POS", IntVal(DATA_SIM_POS))
	s.globals.Define("DATA_SIM_STATUS", IntVal(DATA_SIM_STATUS))
	s.globals.Define("DATA_SIM_RATING", IntVal(DATA_SIM_RATING))
	s.globals.Define("DATA_PAYINFO", IntVal(DATA_PAYINFO))

	// AGENT_LIST_* scopes for llGetAgentList.
	s.globals.Define("AGENT_LIST_PARCEL", IntVal(AGENT_LIST_PARCEL))
	s.globals.Define("AGENT_LIST_PARCEL_OWNER", IntVal(AGENT_LIST_PARCEL_OWNER))
	s.globals.Define("AGENT_LIST_REGION", IntVal(AGENT_LIST_REGION))

	// OBJECT_RETURN_* scopes for llReturnObjectsByOwner.
	s.globals.Define("OBJECT_RETURN_PARCEL", IntVal(OBJECT_RETURN_PARCEL))
	s.globals.Define("OBJECT_RETURN_PARCEL_OWNER", IntVal(OBJECT_RETURN_PARCEL_OWNER))
	s.globals.Define("OBJECT_RETURN_REGION", IntVal(OBJECT_RETURN_REGION))

	// PARCEL_DETAILS_* selectors for llGetParcelDetails (Phase 4 G15).
	s.globals.Define("PARCEL_DETAILS_NAME", IntVal(PARCEL_DETAILS_NAME))
	s.globals.Define("PARCEL_DETAILS_DESC", IntVal(PARCEL_DETAILS_DESC))
	s.globals.Define("PARCEL_DETAILS_OWNER", IntVal(PARCEL_DETAILS_OWNER))
	s.globals.Define("PARCEL_DETAILS_GROUP", IntVal(PARCEL_DETAILS_GROUP))
	s.globals.Define("PARCEL_DETAILS_AREA", IntVal(PARCEL_DETAILS_AREA))
	s.globals.Define("PARCEL_DETAILS_ID", IntVal(PARCEL_DETAILS_ID))
	s.globals.Define("PARCEL_DETAILS_SEE_AVATARS", IntVal(PARCEL_DETAILS_SEE_AVATARS))

	// PARCEL_COUNT_* categories for llGetParcelPrimCount.
	s.globals.Define("PARCEL_COUNT_TOTAL", IntVal(PARCEL_COUNT_TOTAL))
	s.globals.Define("PARCEL_COUNT_OWNER", IntVal(PARCEL_COUNT_OWNER))
	s.globals.Define("PARCEL_COUNT_GROUP", IntVal(PARCEL_COUNT_GROUP))
	s.globals.Define("PARCEL_COUNT_OTHER", IntVal(PARCEL_COUNT_OTHER))
	s.globals.Define("PARCEL_COUNT_SELECTED", IntVal(PARCEL_COUNT_SELECTED))
	s.globals.Define("PARCEL_COUNT_TEMP", IntVal(PARCEL_COUNT_TEMP))

	// ESTATE_ACCESS_* actions for llManageEstateAccess.
	s.globals.Define("ESTATE_ACCESS_ALLOWED_AGENT_ADD", IntVal(ESTATE_ACCESS_ALLOWED_AGENT_ADD))
	s.globals.Define("ESTATE_ACCESS_ALLOWED_AGENT_REMOVE", IntVal(ESTATE_ACCESS_ALLOWED_AGENT_REMOVE))
	s.globals.Define("ESTATE_ACCESS_BANNED_AGENT_ADD", IntVal(ESTATE_ACCESS_BANNED_AGENT_ADD))
	s.globals.Define("ESTATE_ACCESS_BANNED_AGENT_REMOVE", IntVal(ESTATE_ACCESS_BANNED_AGENT_REMOVE))

	// CONTROL_* flags for llTakeControls / the control event.
	s.globals.Define("CONTROL_FWD", IntVal(CONTROL_FWD))
	s.globals.Define("CONTROL_BACK", IntVal(CONTROL_BACK))
	s.globals.Define("CONTROL_LEFT", IntVal(CONTROL_LEFT))
	s.globals.Define("CONTROL_RIGHT", IntVal(CONTROL_RIGHT))
	s.globals.Define("CONTROL_ROT_LEFT", IntVal(CONTROL_ROT_LEFT))
	s.globals.Define("CONTROL_ROT_RIGHT", IntVal(CONTROL_ROT_RIGHT))
	s.globals.Define("CONTROL_UP", IntVal(CONTROL_UP))
	s.globals.Define("CONTROL_DOWN", IntVal(CONTROL_DOWN))
	s.globals.Define("CONTROL_LBUTTON", IntVal(CONTROL_LBUTTON))
	s.globals.Define("CONTROL_ML_LBUTTON", IntVal(CONTROL_ML_LBUTTON))

	// HTTP_* option codes and URL_REQUEST_* string constants (Phase 5 G20).
	s.globals.Define("HTTP_METHOD", IntVal(HTTP_METHOD))
	s.globals.Define("HTTP_MIMETYPE", IntVal(HTTP_MIMETYPE))
	s.globals.Define("HTTP_BODY_MAXLENGTH", IntVal(HTTP_BODY_MAXLENGTH))
	s.globals.Define("HTTP_VERIFY_CERT", IntVal(HTTP_VERIFY_CERT))
	s.globals.Define("HTTP_VERBOSE_THROTTLE", IntVal(HTTP_VERBOSE_THROTTLE))
	s.globals.Define("HTTP_CUSTOM_HEADER", IntVal(HTTP_CUSTOM_HEADER))
	s.globals.Define("HTTP_PRAGMA_NO_CACHE", IntVal(HTTP_PRAGMA_NO_CACHE))
	s.globals.Define("HTTP_BODY_TRUNCATED", IntVal(HTTP_BODY_TRUNCATED))
	s.globals.Define("URL_REQUEST_GRANTED", StringVal(URL_REQUEST_GRANTED))
	s.globals.Define("URL_REQUEST_DENIED", StringVal(URL_REQUEST_DENIED))
	s.globals.Define("CONTENT_TYPE_TEXT", IntVal(CONTENT_TYPE_TEXT))
	s.globals.Define("CONTENT_TYPE_HTML", IntVal(CONTENT_TYPE_HTML))
	s.globals.Define("CONTENT_TYPE_XML", IntVal(CONTENT_TYPE_XML))
	s.globals.Define("CONTENT_TYPE_JSON", IntVal(CONTENT_TYPE_JSON))

	// REMOTE_DATA_* (XML-RPC, disabled) and PU_* path_update types (G20/G21).
	s.globals.Define("REMOTE_DATA_CHANNEL", IntVal(REMOTE_DATA_CHANNEL))
	s.globals.Define("REMOTE_DATA_REQUEST", IntVal(REMOTE_DATA_REQUEST))
	s.globals.Define("REMOTE_DATA_REPLY", IntVal(REMOTE_DATA_REPLY))
	s.globals.Define("PU_SLOWDOWN_DISTANCE_REACHED", IntVal(PU_SLOWDOWN_DISTANCE_REACHED))
	s.globals.Define("PU_GOAL_REACHED", IntVal(PU_GOAL_REACHED))
	s.globals.Define("PU_FAILURE_INVALID_START", IntVal(PU_FAILURE_INVALID_START))
	s.globals.Define("PU_FAILURE_INVALID_GOAL", IntVal(PU_FAILURE_INVALID_GOAL))
	s.globals.Define("PU_FAILURE_UNREACHABLE", IntVal(PU_FAILURE_UNREACHABLE))
	s.globals.Define("PU_FAILURE_TARGET_GONE", IntVal(PU_FAILURE_TARGET_GONE))
	s.globals.Define("PU_FAILURE_NO_VALID_DESTINATION", IntVal(PU_FAILURE_NO_VALID_DESTINATION))
	s.globals.Define("PU_EVADE_HIDDEN", IntVal(PU_EVADE_HIDDEN))
	s.globals.Define("PU_EVADE_SPOTTED", IntVal(PU_EVADE_SPOTTED))
	s.globals.Define("PU_FAILURE_NO_NAVMESH", IntVal(PU_FAILURE_NO_NAVMESH))
	s.globals.Define("PU_FAILURE_DYNAMIC_PATHFINDING_DISABLED", IntVal(PU_FAILURE_DYNAMIC_PATHFINDING_DISABLED))
	s.globals.Define("PU_FAILURE_PARCEL_UNREACHABLE", IntVal(PU_FAILURE_PARCEL_UNREACHABLE))
	s.globals.Define("PU_FAILURE_OTHER", IntVal(PU_FAILURE_OTHER))

	// XP_ERROR_* codes for the experience functions (Phase 6 G22).
	s.globals.Define("XP_ERROR_NONE", IntVal(XP_ERROR_NONE))
	s.globals.Define("XP_ERROR_THROTTLED", IntVal(XP_ERROR_THROTTLED))
	s.globals.Define("XP_ERROR_EXPERIENCES_DISABLED", IntVal(XP_ERROR_EXPERIENCES_DISABLED))
	s.globals.Define("XP_ERROR_INVALID_PARAMETERS", IntVal(XP_ERROR_INVALID_PARAMETERS))
	s.globals.Define("XP_ERROR_NOT_PERMITTED", IntVal(XP_ERROR_NOT_PERMITTED))
	s.globals.Define("XP_ERROR_NO_EXPERIENCE", IntVal(XP_ERROR_NO_EXPERIENCE))
	s.globals.Define("XP_ERROR_NOT_FOUND", IntVal(XP_ERROR_NOT_FOUND))
	s.globals.Define("XP_ERROR_INVALID_EXPERIENCE", IntVal(XP_ERROR_INVALID_EXPERIENCE))
	s.globals.Define("XP_ERROR_EXPERIENCE_DISABLED", IntVal(XP_ERROR_EXPERIENCE_DISABLED))
	s.globals.Define("XP_ERROR_EXPERIENCE_SUSPENDED", IntVal(XP_ERROR_EXPERIENCE_SUSPENDED))
	s.globals.Define("XP_ERROR_UNKNOWN_ERROR", IntVal(XP_ERROR_UNKNOWN_ERROR))
	s.globals.Define("XP_ERROR_QUOTA_EXCEEDED", IntVal(XP_ERROR_QUOTA_EXCEEDED))
	s.globals.Define("XP_ERROR_STORE_DISABLED", IntVal(XP_ERROR_STORE_DISABLED))
	s.globals.Define("XP_ERROR_STORAGE_EXCEPTION", IntVal(XP_ERROR_STORAGE_EXCEPTION))
	s.globals.Define("XP_ERROR_KEY_NOT_FOUND", IntVal(XP_ERROR_KEY_NOT_FOUND))
	s.globals.Define("XP_ERROR_RETRY_UPDATE", IntVal(XP_ERROR_RETRY_UPDATE))
	s.globals.Define("XP_ERROR_MATURITY_EXCEEDED", IntVal(XP_ERROR_MATURITY_EXCEEDED))
	s.globals.Define("XP_ERROR_NOT_PERMITTED_LAND", IntVal(XP_ERROR_NOT_PERMITTED_LAND))
	s.globals.Define("XP_ERROR_REQUEST_PERM_TIMEOUT", IntVal(XP_ERROR_REQUEST_PERM_TIMEOUT))

	// RC_* options and DATA_FLAG bits for llCastRay (Phase 5 G18).
	s.globals.Define("RC_REJECT_TYPES", IntVal(RC_REJECT_TYPES))
	s.globals.Define("RC_DETECT_PHANTOM", IntVal(RC_DETECT_PHANTOM))
	s.globals.Define("RC_DATA_FLAGS", IntVal(RC_DATA_FLAGS))
	s.globals.Define("RC_MAX_HITS", IntVal(RC_MAX_HITS))
	s.globals.Define("RC_REJECT_AGENTS", IntVal(RC_REJECT_AGENTS))
	s.globals.Define("RC_REJECT_PHYSICAL", IntVal(RC_REJECT_PHYSICAL))
	s.globals.Define("RC_REJECT_NONPHYSICAL", IntVal(RC_REJECT_NONPHYSICAL))
	s.globals.Define("RC_REJECT_LAND", IntVal(RC_REJECT_LAND))
	s.globals.Define("RC_GET_NORMAL", IntVal(RC_GET_NORMAL))
	s.globals.Define("RC_GET_ROOT_KEY", IntVal(RC_GET_ROOT_KEY))
	s.globals.Define("RC_GET_LINK_NUM", IntVal(RC_GET_LINK_NUM))

	// REZ_* parameter codes for llRezObjectWithParams.
	s.globals.Define("REZ_PARAM", IntVal(REZ_PARAM))
	s.globals.Define("REZ_FLAGS", IntVal(REZ_FLAGS))
	s.globals.Define("REZ_POS", IntVal(REZ_POS))
	s.globals.Define("REZ_ROT", IntVal(REZ_ROT))
	s.globals.Define("REZ_VEL", IntVal(REZ_VEL))
	s.globals.Define("REZ_ACCEL", IntVal(REZ_ACCEL))
	s.globals.Define("REZ_TORQUE", IntVal(REZ_TORQUE))
	s.globals.Define("REZ_OMEGA", IntVal(REZ_OMEGA))
	s.globals.Define("REZ_DAMAGE", IntVal(REZ_DAMAGE))
	s.globals.Define("REZ_SOUND", IntVal(REZ_SOUND))
	s.globals.Define("REZ_SOUND_COLLIDE", IntVal(REZ_SOUND_COLLIDE))
	s.globals.Define("REZ_LOCK_AXES", IntVal(REZ_LOCK_AXES))
	s.globals.Define("REZ_DAMAGE_TYPE", IntVal(REZ_DAMAGE_TYPE))
	s.globals.Define("REZ_PARAM_STRING", IntVal(REZ_PARAM_STRING))

	// LINKSETDATA_* action constants for the linkset_data event.
	s.globals.Define("LINKSETDATA_RESET", IntVal(LINKSETDATA_RESET))
	s.globals.Define("LINKSETDATA_UPDATE", IntVal(LINKSETDATA_UPDATE))
	s.globals.Define("LINKSETDATA_DELETE", IntVal(LINKSETDATA_DELETE))
	s.globals.Define("LINKSETDATA_MULTIDELETE", IntVal(LINKSETDATA_MULTIDELETE))

	// LINKSETDATA_* error return codes.
	s.globals.Define("LINKSETDATA_OK", IntVal(LINKSETDATA_OK))
	s.globals.Define("LINKSETDATA_EMEMORY", IntVal(LINKSETDATA_EMEMORY))
	s.globals.Define("LINKSETDATA_ENOKEY", IntVal(LINKSETDATA_ENOKEY))
	s.globals.Define("LINKSETDATA_EPROTECTED", IntVal(LINKSETDATA_EPROTECTED))
	s.globals.Define("LINKSETDATA_NOTFOUND", IntVal(LINKSETDATA_NOTFOUND))

	// INVENTORY_* type constants.
	s.globals.Define("INVENTORY_ALL", IntVal(INVENTORY_ALL))
	s.globals.Define("INVENTORY_TEXTURE", IntVal(INVENTORY_TEXTURE))
	s.globals.Define("INVENTORY_SOUND", IntVal(INVENTORY_SOUND))
	s.globals.Define("INVENTORY_LANDMARK", IntVal(INVENTORY_LANDMARK))
	s.globals.Define("INVENTORY_CLOTHING", IntVal(INVENTORY_CLOTHING))
	s.globals.Define("INVENTORY_OBJECT", IntVal(INVENTORY_OBJECT))
	s.globals.Define("INVENTORY_NOTECARD", IntVal(INVENTORY_NOTECARD))
	s.globals.Define("INVENTORY_SCRIPT", IntVal(INVENTORY_SCRIPT))
	s.globals.Define("INVENTORY_BODYPART", IntVal(INVENTORY_BODYPART))
	s.globals.Define("INVENTORY_ANIMATION", IntVal(INVENTORY_ANIMATION))
	s.globals.Define("INVENTORY_GESTURE", IntVal(INVENTORY_GESTURE))
	s.globals.Define("INVENTORY_SETTING", IntVal(INVENTORY_SETTING))
	s.globals.Define("INVENTORY_MATERIAL", IntVal(INVENTORY_MATERIAL))
	s.globals.Define("INVENTORY_NONE", IntVal(INVENTORY_NONE))

	// MASK_* permission category constants.
	s.globals.Define("MASK_BASE", IntVal(MASK_BASE))
	s.globals.Define("MASK_OWNER", IntVal(MASK_OWNER))
	s.globals.Define("MASK_GROUP", IntVal(MASK_GROUP))
	s.globals.Define("MASK_EVERYONE", IntVal(MASK_EVERYONE))
	s.globals.Define("MASK_NEXT", IntVal(MASK_NEXT))

	// PERM_* permission bit constants.
	s.globals.Define("PERM_ALL", IntVal(PERM_ALL))
	s.globals.Define("PERM_COPY", IntVal(PERM_COPY))
	s.globals.Define("PERM_MODIFY", IntVal(PERM_MODIFY))
	s.globals.Define("PERM_MOVE", IntVal(PERM_MOVE))
	s.globals.Define("PERM_TRANSFER", IntVal(PERM_TRANSFER))

	// OBJECT_* extra constants (OBJECT_NAME..CREATOR already defined above).
	// Numeric codes ground-truthed against live SL 2026-06-17
	// (sl_bench/verify-rezzed-objconsts.lsl); SL's numbering is NOT sequential
	// past code 11, so do not "tidy" these into order.
	s.globals.Define("OBJECT_RUNNING_SCRIPT_COUNT", IntVal(OBJECT_RUNNING_SCRIPT_COUNT))
	s.globals.Define("OBJECT_TOTAL_SCRIPT_COUNT", IntVal(OBJECT_TOTAL_SCRIPT_COUNT))
	s.globals.Define("OBJECT_SCRIPT_MEMORY", IntVal(OBJECT_SCRIPT_MEMORY))
	s.globals.Define("OBJECT_SCRIPT_TIME", IntVal(OBJECT_SCRIPT_TIME))
	s.globals.Define("OBJECT_PRIM_EQUIVALENCE", IntVal(OBJECT_PRIM_EQUIVALENCE))
	s.globals.Define("OBJECT_SERVER_COST", IntVal(OBJECT_SERVER_COST))
	s.globals.Define("OBJECT_STREAMING_COST", IntVal(OBJECT_STREAMING_COST))
	s.globals.Define("OBJECT_PHYSICS_COST", IntVal(OBJECT_PHYSICS_COST))
	s.globals.Define("OBJECT_CHARACTER_TIME", IntVal(OBJECT_CHARACTER_TIME))
	s.globals.Define("OBJECT_ROOT", IntVal(OBJECT_ROOT))
	s.globals.Define("OBJECT_ATTACHED_POINT", IntVal(OBJECT_ATTACHED_POINT))
	s.globals.Define("OBJECT_PATHFINDING_TYPE", IntVal(OBJECT_PATHFINDING_TYPE))
	s.globals.Define("OBJECT_PHYSICS", IntVal(OBJECT_PHYSICS))
	s.globals.Define("OBJECT_PHANTOM", IntVal(OBJECT_PHANTOM))
	s.globals.Define("OBJECT_TEMP_ON_REZ", IntVal(OBJECT_TEMP_ON_REZ))
	s.globals.Define("OBJECT_RENDER_WEIGHT", IntVal(OBJECT_RENDER_WEIGHT))
	s.globals.Define("OBJECT_HOVER_HEIGHT", IntVal(OBJECT_HOVER_HEIGHT))
	s.globals.Define("OBJECT_BODY_SHAPE_TYPE", IntVal(OBJECT_BODY_SHAPE_TYPE))
	s.globals.Define("OBJECT_LAST_OWNER_ID", IntVal(OBJECT_LAST_OWNER_ID))
	s.globals.Define("OBJECT_CLICK_ACTION", IntVal(OBJECT_CLICK_ACTION))
	s.globals.Define("OBJECT_OMEGA", IntVal(OBJECT_OMEGA))
	s.globals.Define("OBJECT_PRIM_COUNT", IntVal(OBJECT_PRIM_COUNT))
	s.globals.Define("OBJECT_TOTAL_INVENTORY_COUNT", IntVal(OBJECT_TOTAL_INVENTORY_COUNT))
	s.globals.Define("OBJECT_REZZER_KEY", IntVal(OBJECT_REZZER_KEY))
	s.globals.Define("OBJECT_SCALE", IntVal(OBJECT_SCALE))

	// ALL_SIDES constant
	s.globals.Define("ALL_SIDES", IntVal(ALL_SIDES))

	// Index states and functions
	if scr.States != nil {
		for _, st := range scr.States.States {
			s.states[st.Name] = st
		}
	}

	// Index global functions, initialize global variables and constants
	s.initScriptGlobals()

	return s
}

// initScriptGlobals indexes the script's global functions and evaluates its
// global variable and constant initializers into s.globals.  It is called once
// from New and again from resetScript, which is why it is separate: an
// llResetScript restarts the script with its globals back at their declared
// values (measured in-world 2026-07-28, probe V13).  Re-running it simply
// redefines every name, so it is safe to call repeatedly.
func (s *Sim) initScriptGlobals() {
	if s.scr.Globals == nil {
		return
	}
	for _, g := range s.scr.Globals.Globals {
		switch n := g.(type) {
		case *script.Function:
			// A bodyless function is a prototype declaration (used to
			// call simulator-only builtins through plain elslc); it
			// must not shadow the builtin of the same name.
			if !n.IsElided() && n.Body != nil {
				s.funcs[n.Name] = n
			}
		case *script.VariableDecl:
			if n.IsElided() {
				continue
			}
			var v Value
			if n.Value != nil {
				v = s.eval(n.Value, s.globals)
			} else {
				v = ZeroValue(n.Type)
			}
			v = coerce(v, Kind(n.Type))
			s.globals.Define(n.Name, v)
		case *script.Const:
			if n.Value != nil {
				s.globals.Define(n.Name, s.eval(n.Value, s.globals))
			}
		case *script.Consts:
			for _, c := range n.Consts {
				if c.Value != nil {
					s.globals.Define(c.Name, s.eval(c.Value, s.globals))
				}
			}
		case *script.Enum:
			for _, c := range n.Enums {
				if c.Value != nil {
					s.globals.Define(c.Name, s.eval(c.Value, s.globals))
				}
			}
		}
	}
}

// resetScript restarts the script the way llResetScript does in SL: it returns
// to the DEFAULT state and re-evaluates every global initializer, whatever
// state the reset was called from.
//
// Measured in-world 2026-07-28 (probe V13, divergence D52).  A script that set
// a global to 99 in `default`, switched to `two`, and called llResetScript from
// `two`'s state_entry came back in DEFAULT with the global at 0 -- so neither
// half of the old "restarts in the current state" comment was right; every
// probe behind it had run in default, where the two are indistinguishable.
//
// Linkset data deliberately survives: it belongs to the OBJECT, not the script
// (confirmed by the same probe, which used it to carry the phase counter across
// the reset).  Everything script-local does not: registrations, the timer,
// permissions, the llGetTime origin, and the event queue all go back to their
// just-loaded values.
func (s *Sim) resetScript() {
	s.queueMu.Lock()
	cut := s.evSeq
	s.queueMu.Unlock()
	s.resetScriptTo(cut, nil)
}

// resetScriptTo is resetScript for a reset that drops only the events
// stamped up to cut; later ones, and held (an event already taken off the
// queue) if it is one of them, are delivered after the new state_entry.  See
// requestReset.
func (s *Sim) resetScriptTo(cut uint64, held *Event) {
	// A reset supersedes a state change a function left pending, whether it
	// would have landed in default or anywhere else.
	s.hasPending, s.pendingState = false, ""
	s.resetGen++

	s.listenMu.Lock()
	s.listeners, s.nextHandle = nil, 0
	s.listenMu.Unlock()

	s.schedMu.Lock()
	s.timer, s.timerNext, s.tickQueued = 0, 0, false
	s.minDelay = 0
	s.sensorReq, s.sensorNext, s.sweepQueued = nil, 0, false
	s.targets, s.rotTargets, s.nextTarget = nil, nil, 0
	s.schedMu.Unlock()

	s.dropPending()
	s.deferred = nil
	s.permGranted, s.permAgent = 0, NullKey
	s.detected = nil
	s.resetElapsed()

	// The start parameter is gone too.  Measured in live SL 2026-12-13 (D58,
	// 2 runs): a script delivered by llRemoteLoadScriptPin with parameter 77
	// read 77 in its first state_entry and 0 in the state_entry after its own
	// llResetScript.  A parameter the script wants to keep it must keep itself.
	s.startParam = 0

	s.initScriptGlobals()
	s.setState("default")

	// A freshly loaded script has an empty queue.  This also discards the
	// state_entry a state change in flight had queued, which is what makes a
	// reset during state_exit restart in default instead of continuing into
	// the destination state (measured; the second half of V13).  queueMu is
	// held from the drain until the new state_entry is queued in front of
	// the events that survive, so nothing sent meanwhile can get ahead of it;
	// nothing else is locked under it.
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	var kept []any
	if held != nil && held.seq > cut {
		kept = append(kept, *held)
	}
	s.changedQueued = false
	for drained := false; !drained; {
		select {
		case m := <-s.ch:
			if ev, ok := m.(Event); !ok || ev.seq > cut && ev.Name != resetMarker {
				kept = append(kept, m) // a stopEvent, or sent after the cut
				s.changedQueued = s.changedQueued || ok && ev.Name == "changed"
			}
		default:
			drained = true
		}
	}
	if !s.stopped.Load() {
		s.pushLocked(Event{Name: "state_entry"})
	}
	for _, m := range kept {
		select {
		case s.ch <- m:
		default:
		}
	}
}

// EnqueueEvent sends an event to the script's event channel.
// It is non-blocking: if the channel is full (64 events), the event is dropped.
// Does nothing if the script has been stopped.
func (s *Sim) EnqueueEvent(name string, args ...Value) {
	s.EnqueueEventDetected(name, nil, args...)
}

// EnqueueEventDetected is EnqueueEvent with a detection context (Category G):
// detected is the slice the llDetected* family will index into while the event
// is handled.  Pass nil for non-detection events.
func (s *Sim) EnqueueEventDetected(name string, detected []DetectedRecord, args ...Value) {
	s.enqueue(Event{Name: name, Args: args, Detected: detected})
}

// enqueue is EnqueueEvent for an Event; it reports whether ev was queued.
func (s *Sim) enqueue(ev Event) bool {
	if s.stopped.Load() {
		return false
	}
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	return s.pushLocked(ev)
}

// pushLocked stamps ev and queues it; queueMu is held.  It never blocks.
func (s *Sim) pushLocked(ev Event) bool {
	s.evSeq++
	ev.seq = s.evSeq
	select {
	case s.ch <- ev:
		return true
	default: // drop if channel full (LSL silently drops excess events)
		return false
	}
}

// enqueueStop sends a stopEvent to terminate the Run loop.
func (s *Sim) enqueueStop() {
	if s.stopped.CompareAndSwap(false, true) {
		s.ch <- stopEvent{}
	}
}

// Stop terminates the script's Run loop.
func (s *Sim) Stop() {
	s.enqueueStop()
}

// Abort abandons the script at its next statement, from any goroutine.
//
// Stop is not enough for a caller with a deadline.  It takes effect BETWEEN
// events, and the script that most needs stopping is the one that never
// finishes an event: `while (TRUE);' is a single statement, and Stop leaves
// whoever was waiting for it waiting forever.  So the flag is read before
// every statement instead, and the handler unwinds through abortSignal.
//
// The cost when nobody ever calls this is one atomic load per statement,
// which is why the check is unconditional rather than behind a hook the
// caller has to install: a nil check would cost the same and could be
// forgotten.
//
// A run stopped this way is not a run that finished.  Aborted says which,
// because the two look identical from outside -- the queue is empty either
// way -- and the difference is the whole of what the caller asked.
//
// The stopEvent is sent without blocking, unlike Stop's.  Abort is called
// from a deadline goroutine while the script is inside a statement and so
// is not reading its own queue; a full queue would hang the very caller
// that was trying to end the run.  Dropping it costs a Drain a few more
// events, each of which aborts at its first statement.
func (s *Sim) Abort() {
	s.abort.Store(true)
	if s.stopped.CompareAndSwap(false, true) {
		select {
		case s.ch <- stopEvent{}:
		default:
		}
	}
}

// resetMarker names the event requestReset queues to wake an idle script so
// it notices the request; dispatch never delivers it to a handler.
const resetMarker = "\x00reset"

// requestReset is llResetOtherScript's effect on s, called from another
// script.  The reset itself -- everything resetScript does, the queue
// included -- happens on s's own goroutine, so it is safe in an async world.
// A script that is not running ignores it: measured in live SL 2026-12-13
// (D75, 2 runs), a script stopped with llSetScriptState(FALSE) or delivered
// stopped neither ran state_entry nor lost its globals and start parameter
// when another script reset it, and picked up where it was when started.
//
// A script asleep in llSleep is woken at once, not at the end of its sleep
// (D77, measured 2026-12-13, 20+ resets: its state_entry ran 20-40 ms after
// the call, the sleep not nearly over).  It does not stop at the wake: see
// resetCheckpoint.
//
// What the reset drops is fixed by the call, whenever s performs it (D80).
// Measured in live SL 2026-12-13 (D77, 12 runs): an event sent in the same
// timestamp as the llResetOtherScript call was dropped, 32 of 32; one sent
// 19 ms or more later arrived after the new state_entry, 43 of 43.  The sim
// has no frames, so the caller's frame is what it runs from the call to its
// next yield -- an llSleep or the end of the event handler -- and the
// request is sent then (endFrame): s is not told before, and the cut is the
// stamp of the last event queued for s by that moment.  The reset drops the
// events stamped up to the cut, from any sender, and keeps the later ones
// even if s is slow to get to it.
func (s *Sim) requestReset() {
	if !s.running.Load() {
		return
	}
	s.queueMu.Lock()
	if cut := s.evSeq; cut > s.resetCut.Load() {
		s.resetCut.Store(cut) // only ever set under queueMu
	}
	s.resetReq.Store(true)
	select {
	case s.ch <- Event{Name: resetMarker}:
	default: // a full queue has events to dispatch, and the first one resets
	}
	s.queueMu.Unlock()
	select {
	case s.resetWake <- struct{}{}:
	default:
	}
}

// endFrame ends the caller's frame of requestReset: the scripts this one has
// reset since its last yield are told now.
func (s *Sim) endFrame() {
	for _, t := range s.frameResets {
		t.requestReset()
	}
	s.frameResets = nil
}

// takeReset performs a pending requestReset on the script's own goroutine and
// reports whether it reset the script.  held is an event dispatch has already
// taken off the queue, or nil; the reset drops it if the cut covers it.
func (s *Sim) takeReset(held *Event) bool {
	if !s.resetReq.CompareAndSwap(true, false) || !s.running.Load() {
		return false
	}
	s.resetGrace = false
	select {
	case <-s.resetWake:
	default:
	}
	s.resetScriptTo(s.resetCut.Load(), held)
	return true
}

// resetCheckpoint is where a script whose llSleep was cut short by a reset
// actually restarts.  Measured in live SL 2026-12-13 (D77, 30 probes): after
// the sleep returns the script goes on with whatever does not leave the
// script itself -- assignments, arithmetic, 500 statements in a row, calls to
// functions that make no call -- and restarts at the first of
//
//   - the end of one library call (the one call runs, its effects happen),
//   - the entry to a user function that makes any call,
//   - the end of a loop's iteration, or a jump (an empty loop never gets to),
//   - a state change, a second llSleep, or the end of the handler.
//
// A reset aimed at a script that is not asleep restarts it at its next
// statement instead (a busy loop is cut short, D75).
func (s *Sim) resetCheckpoint() {
	if s.resetReq.Load() && s.takeReset(nil) {
		panic(resetSignal{})
	}
}

// graceCheckpoint is resetCheckpoint for the places that only count while a
// cut-short sleep is waiting to be followed by its reset.
func (s *Sim) graceCheckpoint() {
	if s.resetGrace {
		s.resetCheckpoint()
	}
}

// sleep makes the script sleep for dt seconds: llSleep, and the sleep that some
// library functions make their caller take (forced).
func (s *Sim) sleep(dt float64, forced bool) {
	if s.dying.Load() {
		// Its item is gone: this is where the script stops (D75).
		s.destroy()
		s.checkAbort()
	}
	// A sleep after a sleep a reset cut short is not slept (D77).
	s.graceCheckpoint()
	// The sleep ends the frame: the scripts reset in it are told (D80).
	s.endFrame()
	if dt > 0 {
		s.flushAnswers()
	}
	// An async world runs on the real-time ticker: sleep for real and let
	// the ticker advance the clock, matching SL.  Synchronous runs advance
	// the virtual clock instead, so time-dependent tests are fast and
	// deterministic (in SL, llGetTimestamp advances across llSleep).
	if s.World != nil && s.World.Async() {
		s.sleepFor(secsToDuration(dt), forced)
	} else {
		if s.paced { // it wakes on a frame (pace2.lsl)
			dt = math.Ceil(dt/frameTime-1e-6) * frameTime
		}
		s.AdvanceClock(dt)
	}
	// The script's own edits are reported when it wakes, behind what came
	// while it slept (delays6.lsl).
	s.postChanged(0)
}

// missing notes that the library function being called was given the name of an
// asset or script that is not there.  SL says so on DEBUG_CHANNEL, and the script
// sleeps a second for it on top of what the function costs (delays2.lsl).
func (s *Sim) missing() { s.missed = true }

// sleepFor is llSleep in an async world: a real sleep that a reset request
// ends early.  A script told to reset while asleep returns from the sleep at
// once and is in the grace state of resetCheckpoint.
//
// A take of the script's object while it sleeps captures it here, with the
// rest of the sleep (D81).
//
// The sleep that a library function makes (forced) is over for a script taken
// in it: the call is on record, and the script goes on after it.
func (s *Sim) sleepFor(d time.Duration, forced bool) {
	deadline := time.Now().Add(d)
	if f := s.frame; f != nil && !forced {
		f.sleepUntil = deadline
		defer func() { f.sleepUntil = time.Time{} }()
	}
	for {
		rem := time.Until(deadline)
		if rem <= 0 {
			return
		}
		var ctl chan func()
		if (s.inCall == 1 || forced && s.inCall == 0) && s.capturable() {
			ctl = s.ctl
		}
		t := time.NewTimer(rem)
		select {
		case <-t.C:
			return
		case f := <-ctl:
			t.Stop()
			f()
		case <-s.resetWake:
			t.Stop()
			if s.resetReq.Load() && s.running.Load() {
				s.resetGrace = true
				return
			}
		}
	}
}

// makesCalls reports whether the body of fn contains a call, of a library
// function or of another user function.  A function with none is a leaf: SL
// does not stop a script at its entry.
func (s *Sim) makesCalls(fn *script.Function) bool {
	if v, ok := s.leaf[fn]; ok {
		return !v
	}
	calls := false
	if fn.Body != nil {
		fn.Body.Walk(script.SelfFirst, nil, func(n script.Node, _ []script.Node, _ int) bool {
			if _, ok := n.(*script.Call); ok {
				calls = true
			}
			return !calls
		})
	}
	if s.leaf == nil {
		s.leaf = make(map[*script.Function]bool)
	}
	s.leaf[fn] = !calls
	return calls
}

// retireSelf is llRemoveInventory of the script's own item.  The script is
// out of the prim and the World at once, but it is not stopped where it stands:
// measured in live SL 2026-12-13 (D75, 2 runs), the statements after the call
// still ran (three llOwnerSay in a row) and the script died at its next
// llSleep, and the events it had queued (a link_message to itself, a timer
// tick) never ran.  So it goes on until it sleeps or its handler ends.
func (s *Sim) retireSelf() {
	s.dying.Store(true)
}

// destroy ends the script the way SL does when its inventory item is replaced:
// the instance is gone at once.  A handler it is in the middle of unwinds at
// its next statement, every event still queued dies at its first statement
// (nothing runs), and the stopped flag turns away anything sent from now on --
// chat to its listens, timer ticks, link messages.  Unlike Stop, which lets the
// queue run out first, nothing the script had pending gets to happen.  It is
// safe from the script's own goroutine, which is what a script that
// replaces itself needs.
func (s *Sim) destroy() { s.Abort() }

// Aborted reports whether a handler was actually cut short by Abort.  It is
// false when Abort arrived after the script had already run out of work,
// which is the race every deadline has and not a run that failed.
func (s *Sim) Aborted() bool { return s.aborted.Load() }

// Run executes the script, blocking until a stopEvent is received or the channel is closed.
// Meant to be called in a goroutine:
//
//	wg.Add(1)
//	go func() { defer wg.Done(); sim.Run("default") }()
func (s *Sim) Run(initialState string) {
	s.setState(initialState)
	s.EnqueueEvent("state_entry")
	s.runLoop()
}

// runLoop processes events until a stopEvent or the channel closes.  The caller
// is responsible for setting s.state and queuing the initial events (Run does
// this for the default startup; the World does it for rezzed objects, which
// need an on_rez after state_entry).
//
// Between events it also runs the requests sent on ctl, ahead of any queued
// event, so that a take sees the script exactly between two handlers.
func (s *Sim) runLoop() {
	if s.loopDone != nil {
		defer close(s.loopDone)
	}
	s.runResume()
	if s.abort.Load() {
		return
	}
	for {
		select {
		case f := <-s.ctl:
			f()
			continue
		default:
		}
		var msg any
		select {
		case f := <-s.ctl:
			f()
			continue
		case m, ok := <-s.ch:
			if !ok {
				fmt.Printf("Channel is closed\n")
				return
			}
			msg = m
		}
		switch ev := msg.(type) {
		case Event:
			s.dispatchFrame(ev)
			if s.abort.Load() {
				// Destroyed (see destroy): the stopEvent may not have fitted
				// in a full queue, so do not wait for it.
				return
			}
		case stopEvent:
			fmt.Printf("Stop event\n")
			return
		}
	}
}

// Drain executes the script synchronously, processing events until the queue is empty.
// Useful for tests and single-script command-line use where there are no external event sources.
// It never advances the virtual clock, so a timer the script sets is not
// delivered; DrainTimed does that.
func (s *Sim) Drain(initialState string) {
	s.setState(initialState)
	s.EnqueueEvent("state_entry")
	s.drainQueue(math.Inf(1))
}

// drainQueue dispatches every queued event until the queue is empty, and
// reports whether it was cut short by a stop event.
// No event starts once the clock has passed end.
func (s *Sim) drainQueue(end float64) (stopped bool) {
	s.runResume()
	for s.clockNow() <= end {
		select {
		case msg := <-s.ch:
			switch ev := msg.(type) {
			case Event:
				s.dispatchFrame(ev)
				s.framePassed()
			case stopEvent:
				return true
			}
		default:
			return false
		}
	}
	return true
}

// DefaultRunLimit is the number of virtual seconds DrainTimed lets a script
// run when the caller has no better figure: long enough for a script that
// polls with a timer to do its work, short enough that one which never turns
// its timer off still ends.
const DefaultRunLimit = 60.0

// DrainTimed is Drain for a script that waits.  When the event queue is empty
// and the script has a llSetTimerEvent timer or an llSensorRepeat running, it
// moves the virtual clock to the next tick and delivers it, as a real region
// would have after the wait; nothing sleeps.  Events a handler queues for
// itself (an llMessageLinked to its own prim) are delivered as they come.  It
// stops when the queue is empty and neither is set -- nothing can wake the
// script -- or when the next tick falls more than limit virtual seconds after
// the start.
func (s *Sim) DrainTimed(initialState string, limit float64) {
	s.setState(initialState)
	s.EnqueueEvent("state_entry")
	start := s.clockNow()
	s.paced = true
	defer func() { s.paced = false }()
	for {
		if s.drainQueue(start + limit + 1e-6) {
			return
		}
		next := s.nextWake()
		if next <= 0 || next-start > limit+1e-6 { // the nanoseconds below add up
			return
		}
		// The nanosecond keeps the sum from falling a rounding error short of
		// the tick.
		s.AdvanceClock(math.Max(next-s.clockNow(), 0) + 1e-9)
		if len(s.ch) == 0 && s.nextWake() <= next {
			return // the tick was not queued; do not spin
		}
	}
}

// DrainPending processes all events currently in the channel without sending a
// new state_entry.  Useful after externally enqueueing events (e.g. from
// DeliverTouch) when the sim is not running in a goroutine.  It reports whether
// any event was processed, which World.DrainAll uses to detect quiescence.
func (s *Sim) DrainPending() bool {
	processed := s.runResume()
	for {
		select {
		case msg := <-s.ch:
			switch ev := msg.(type) {
			case Event:
				processed = true
				s.dispatchFrame(ev)
			case stopEvent:
				return processed
			}
		default:
			return processed
		}
	}
}

// ShouldDeliver reports whether the script has an active llListen registration
// that matches the given channel, sender name, sender UUID, and message.
// Called from broadcast (potentially a different goroutine), so listenMu is held.
func (s *Sim) ShouldDeliver(channel int32, senderName, senderID, msg string) bool {
	s.listenMu.Lock()
	defer s.listenMu.Unlock()
	for _, l := range s.listeners {
		if !l.active || l.channel != channel {
			continue
		}
		if l.name != "" && l.name != senderName {
			continue
		}
		if l.id != "" && l.id != NullKey && l.id != senderID {
			continue
		}
		if l.msg != "" && l.msg != msg {
			continue
		}
		return true
	}
	return false
}

// setState changes the current state.  Only the script's own goroutine calls
// it (or the World before the script starts).
func (s *Sim) setState(name string) {
	s.stateMu.Lock()
	s.state = name
	s.stateMu.Unlock()
}

// HasEventHandler reports whether the script has a handler for eventName in
// its current state.  s.states is immutable after New; s.state can change
// under another goroutine's feet (a reset), so it is read under stateMu.
func (s *Sim) HasEventHandler(eventName string) bool {
	s.stateMu.Lock()
	cur := s.state
	s.stateMu.Unlock()
	st, ok := s.states[cur]
	if !ok || st.Events == nil {
		return false
	}
	for _, e := range st.Events.Events {
		if e.Name == eventName {
			return true
		}
	}
	return false
}

// dispatchFrame is dispatch for an event off the queue: the end of its
// handler ends the script's frame (see requestReset).
func (s *Sim) dispatchFrame(ev Event) {
	// simAutoAdvance: move the virtual clock forward once this event has been
	// handled (whether or not the state has a handler for it), firing any
	// timers that come due into the queue.
	defer func() {
		if dt := s.autoAdvance; dt > 0 {
			s.AdvanceClock(dt)
		}
	}()
	defer s.endFrame()
	defer s.tickEnded() // behind the changed event (timefuzz.py, seed 18)
	defer s.flushPending()
	if s.loopDone != nil {
		// An async script can be taken in the middle of this handler (D81).
		s.frame = s.newFrame(ev)
		defer func() { s.frame = nil }()
	}
	s.dispatch(ev)
}

// dispatch finds and executes the named event handler in the current state.
func (s *Sim) dispatch(ev Event) {
	// A script that finishes its handler after removing its own item is gone.
	defer func() {
		if s.dying.Load() {
			s.destroy()
		}
	}()
	// llResetOtherScript: the reset drops whatever was queued, this event too.
	if s.takeReset(&ev) || ev.Name == resetMarker {
		return
	}
	switch ev.Name {
	case "timer":
		s.tickBegun()
	case "sensor", "no_sensor":
		s.sweepDelivered()
	case "changed":
		s.queueMu.Lock()
		s.changedQueued = false
		s.queueMu.Unlock()
	}
	// A script set not-running by llSetScriptState does not handle events.
	if !s.running.Load() {
		return
	}
	// Install the event's detection context for the llDetected* family.  Events
	// are handled one at a time per Sim, so a plain field is sufficient; it
	// resets to nil for non-detection events.
	s.detected = ev.Detected
	st, ok := s.states[s.state]
	if !ok {
		return
	}
	if st.Events == nil {
		return
	}
	for _, e := range st.Events.Events {
		if e.Name == ev.Name {
			s.execEvent(e, ev.Args)
			return
		}
	}
}

func (s *Sim) execEvent(e *script.Event, args []Value) {
	env := s.newCallEnv(e.Body)
	for i, p := range e.Parameters {
		var v Value
		if i < len(args) {
			v = args[i]
		} else {
			v = ZeroValue(p.Type)
		}
		env.Define(p.Name, v)
	}
	defer func() {
		s.overflow = false
		if r := recover(); r != nil {
			if _, ok := r.(abortSignal); ok {
				// Caught here and nowhere deeper, so that the handler is
				// left exactly where it stood.  Nothing is applied on the
				// way out -- a pending state change belongs to a handler
				// that finished, and this one did not.
				s.aborted.Store(true)
				return
			}
			if ss, ok := r.(stateSignal); ok {
				// An event-level state change aborts the handler here and now,
				// and it wins over anything a function left pending -- unless it
				// names the state the script is in, which asks for nothing and
				// leaves the pending change standing, as it does in a function.
				if ss.name == s.state {
					s.applyPendingState()
					return
				}
				s.hasPending, s.pendingState = false, ""
				s.switchState(ss.name)
				return
			}
			if _, ok := r.(returnSignal); ok {
				s.applyPendingState()
				return
			}
			if _, ok := r.(resetSignal); ok {
				// llResetScript already cleared any pending state and queued
				// state_entry; the handler simply stops here.
				//
				// callDepth is zeroed HERE and not in resetScript, because the
				// unwinding is not finished until now: resetSignal passes
				// through one callFunction defer per active call, and each
				// decrements.  Zeroing at the call site drove the count
				// NEGATIVE (once per frame the reset was nested in), and a
				// negative count made the next `state` inside a function read
				// as event-level -- aborting the whole handler instead of
				// deferring, silently undoing D49 for the rest of the run.
				s.callDepth = 0
				return
			}
			panic(r)
		}
		s.applyPendingState()
	}()
	s.checkInvalidIL(e.Body, e.Name+"()")
	s.execBlock(e.Body, env)
}

// invalidILPrefix is how SL begins the message for a method Mono will not
// compile; what follows it there (the method's CIL name and an IL offset) has
// no counterpart here.
const invalidILPrefix = "System.InvalidProgramException: Invalid IL code in "

// checkInvalidIL stops the script, as SL does, when the function or event
// handler about to run uses the value of an `integer *= float` anywhere in its
// body (script.FirstInvalidIntMulFloat).  Measured in SL (S31 follow-up, 20
// forms, 3 of 3 runs): such a method fails when it is called, before its first
// statement runs -- even when the use sits behind a condition that is never
// true -- with "System.InvalidProgramException: Invalid IL code".  A method
// that is never called never fails.  Why is read from the lslcomp port of an
// old Linden compiler, not measured: SL types the expression float but leaves
// an int32 where the float is expected, and Mono refuses that IL when it
// compiles the method, which is at its first call.
func (s *Sim) checkInvalidIL(body *script.Block, what string) {
	if body == nil {
		return
	}
	bad, ok := s.invalidIL[body]
	if !ok {
		bad = script.FirstInvalidIntMulFloat(body) != nil
		if s.invalidIL == nil {
			s.invalidIL = map[*script.Block]bool{}
		}
		s.invalidIL[body] = bad
	}
	if bad {
		panic(invalidILPrefix + what)
	}
}

// applyPendingState performs the state change a function requested, now that
// the event handler has finished.  See the Sim fields for the measured rule.
func (s *Sim) applyPendingState() {
	if !s.hasPending {
		return
	}
	name := s.pendingState
	s.hasPending, s.pendingState = false, ""
	s.switchState(name)
}

// switchState performs a state transition, following the three rules measured
// in-world on 2026-07-28 (divergence D50 and the V8-V10 probe set).
func (s *Sim) switchState(name string) {
	// A change to the CURRENT state performs NO transition: no state_exit, no
	// state_entry, nothing.  In an event the statement still ends the handler
	// (the caller's stateSignal did that), and a deferred one simply
	// evaporates.  Measured: `state default;` from the default state prints the
	// entry line and NOTHING else -- no exit, no re-entry.  Without this guard
	// the sim fired state_exit and re-enqueued state_entry forever, which is
	// easy to hit now that a state change inside a function is ordinary.
	if name == s.state {
		return
	}
	if _, ok := s.states[name]; !ok {
		fmt.Fprintf(s.Out, "[sim] state %q not found\n", name)
		return
	}
	// Fire state_exit in the old state.  A state change made DURING state_exit
	// is honoured and REPLACES this destination -- SL re-runs state_exit for it
	// and lands in the LAST state requested, not this one.  (Measured: an exit
	// handler asking for `three` while a switch to `two` was in flight ends in
	// three, with state_exit firing once per request.)  The nested switchState
	// that handles it completes the transition itself, so if the state moved
	// while we were dispatching, this call has been superseded and must not
	// overwrite the result.
	before, genBefore := s.state, s.resetGen
	s.dispatch(Event{Name: "state_exit"})
	// An llResetScript inside state_exit wins outright: the script has already
	// restarted in default with a fresh state_entry queued, and completing this
	// transition would drain that event and land in the destination state
	// instead (measured in-world 2026-07-28, second half of probe V13).
	if s.resetGen != genBefore {
		return
	}
	if s.state != before {
		return
	}
	// Discard all pending events -- LSL clears the queue on state change --
	// and queue the new state_entry, which is the first event of the new
	// state.  queueMu is held from the drain until state_entry is queued, as
	// in resetScriptTo, so an event another script sends meanwhile cannot get
	// in ahead of it (D82); one sent during state_exit is still dropped.
	// setState takes stateMu under queueMu, which cannot deadlock: stateMu is
	// a leaf, held across no call, so nothing waits for queueMu while
	// holding it.
	// The timer runs on, and starts its interval again if a tick was among
	// them; a sensor does not outlive the state (timer4.lsl, sensor4.lsl).
	s.dropPending()
	s.removeSensor()
	s.queueMu.Lock()
	s.drainChannel()
	s.changedQueued = false
	s.setState(name)
	if !s.stopped.Load() {
		s.pushLocked(Event{Name: "state_entry"})
	}
	s.queueMu.Unlock()
	s.entering = true
	s.tickDropped()
	s.sweepDelivered()
}

// drainChannel discards all events currently queued in s.ch without
// processing them; queueMu is held, which keeps senders out.  A stopEvent is
// not an event: it is put back, or a script stopped while its handler ran on
// into a state change would never stop (as resetScriptTo's drain does).
func (s *Sim) drainChannel() {
	stop := false
	for drained := false; !drained; {
		select {
		case m := <-s.ch:
			if _, ok := m.(stopEvent); ok {
				stop = true
			}
		default:
			drained = true
		}
	}
	if stop {
		select {
		case s.ch <- stopEvent{}:
		default:
		}
	}
}

// linkedPrims returns the set of prims in s.Object targeted by linknum.
// The LINK_* constants are resolved as in LSL; an invalid specific link number
// returns nil (fails silently).
func (s *Sim) linkedPrims(linknum int32) []Prim {
	if s.Object == nil {
		return nil
	}
	prims := s.Object.Prims
	switch linknum {
	case LINK_SET: // all prims
		return append([]Prim(nil), prims...)
	case LINK_ALL_OTHERS: // all prims except the sender
		result := make([]Prim, 0, len(prims))
		for _, p := range prims {
			if p.Base() != s.Prim {
				result = append(result, p)
			}
		}
		return result
	case LINK_ALL_CHILDREN: // all prims except root
		if len(prims) <= 1 {
			return nil
		}
		return append([]Prim(nil), prims[1:]...)
	case LINK_THIS: // sender's own prim
		return []Prim{s.fullPrim()}
	default:
		p := s.primForLink(linknum)
		if p == nil {
			return nil // invalid link number, fail silently
		}
		return []Prim{p}
	}
}

// PrimVecToVal converts a prim.Vector (float32) to a simulator Value.
func PrimVecToVal(v Vector) Value {
	return VectorVal(float64(v[0]), float64(v[1]), float64(v[2]))
}

// ValToPrimVec converts a simulator Value to a prim.Vector (float32).
func ValToPrimVec(v Value) Vector {
	vv := v.ToVector().vval
	return Vector{float32(vv[0]), float32(vv[1]), float32(vv[2])}
}

// PrimRotToVal converts a prim.Rotation (float32) to a simulator Value.
func PrimRotToVal(r Rotation) Value {
	return RotationVal(float64(r[0]), float64(r[1]), float64(r[2]), float64(r[3]))
}

// ValToPrimRot converts a simulator Value to a prim.Rotation (float32).
func ValToPrimRot(v Value) Rotation {
	rr := v.ToRotation().rval
	return Rotation{float32(rr[0]), float32(rr[1]), float32(rr[2]), float32(rr[3])}
}

// fullPrim returns the script's prim with its shape: the entry in the object,
// which PRIM_TYPE replaces when it makes the prim another shape.
func (s *Sim) fullPrim() Prim {
	if s.Object != nil {
		for _, p := range s.Object.Prims {
			if p.Base() == s.Prim {
				return p
			}
		}
	}
	return s.Prim
}

// primForLink returns the full Prim for a given link number, or nil if out of range.
// Link numbering: single-prim object uses 0; multi-prim uses 1-based (1=root), so
// LINK_ROOT (1) is the root prim only of an object with several.
// LINK_THIS (-4) returns the script's own prim.
func (s *Sim) primForLink(link int32) Prim {
	if link == LINK_THIS {
		return s.fullPrim()
	}
	if s.Object == nil || len(s.Object.Prims) == 0 {
		return s.fullPrim()
	}
	n := int32(len(s.Object.Prims))
	if n == 1 {
		if link == 0 {
			return s.Object.Prims[0]
		}
		// Link 1, LINK_ROOT, is not there, worn (probed in-world 2026-07-23)
		// or rezzed (2026-12-22): a message to it reaches nobody.
		return nil
	}
	// Multi-prim: link 1..n
	if link < 1 || link > n {
		return nil
	}
	return s.Object.Prims[link-1]
}

// primsForLink returns every prim a link argument addresses, expanding the
// LINK_SET / LINK_ALL_OTHERS / LINK_ALL_CHILDREN selectors that target multiple
// prims.  The link setters use this; single-result getters use primForLink.
func (s *Sim) primsForLink(link int32) []Prim {
	if s.Object == nil || len(s.Object.Prims) == 0 {
		return []Prim{s.fullPrim()}
	}
	prims := s.Object.Prims
	switch link {
	case LINK_THIS:
		return []Prim{s.fullPrim()}
	case LINK_SET:
		return append([]Prim(nil), prims...)
	case LINK_ALL_OTHERS:
		out := make([]Prim, 0, len(prims))
		for _, p := range prims {
			if p.Base() != s.Prim {
				out = append(out, p)
			}
		}
		return out
	case LINK_ALL_CHILDREN:
		if len(prims) == 1 {
			return nil // a single-prim object has no children
		}
		return append([]Prim(nil), prims[1:]...)
	}
	// Specific link number (or LINK_ROOT); delegate to the single-prim lookup.
	if p := s.primForLink(link); p != nil {
		return []Prim{p}
	}
	return nil
}

// maxCallDepth is how deep a script may recurse before the simulator stops
// it.
//
// It exists because a runaway recursion does not merely hang, the way a
// runaway loop does -- it exhausts the goroutine's Go stack, and a Go stack
// overflow is a fatal runtime error that no recover() can catch.  So
// `integer f(integer n) { return f(n + 1); }' takes the whole PROCESS down,
// which for anything embedding the simulator means one caller's bad script
// killing everybody else's run.  Measured, by sending exactly that to
// elslrund, which died.
//
// The number is roughly Second Life's own limit, which depends on the size of
// the frame: a function of one integer went 6000 calls deep and not 6500, one of
// three integers 5000 and not 6000, one with five parameters and two locals 3000
// and not 4000 (depth.probe, depth2.probe, 2026-12-22).
//
// The interpreter's recover sites each raise the panic again, which makes
// unwinding quadratic in the depth: seconds, from this far down.  So the
// overflow flag tells them to let this one panic through.
const maxCallDepth = 6250

// callFunction executes a user-defined function and returns its result.
func (s *Sim) callFunction(fn *script.Function, args []Value) Value {
	// Before the increment, so the depth stays right: the defer that
	// decrements it is registered further down and never runs for a call
	// that was refused.
	if s.callDepth >= maxCallDepth {
		s.overflow = true
		panic(fmt.Sprintf("call stack too deep (%d frames); "+
			"in Second Life this is a Stack-Heap Collision", maxCallDepth))
	}
	s.checkInvalidIL(fn.Body, fn.Name+"()")
	if s.resetGrace && s.makesCalls(fn) {
		s.resetCheckpoint() // D77
	}
	env := s.newCallEnv(fn.Body)
	for i, p := range fn.Parameters {
		var v Value
		if i < len(args) {
			v = args[i]
		} else {
			v = ZeroValue(p.Type)
		}
		// Passing an int argument to a float parameter promotes it.
		env.Define(p.Name, coerce(v, Kind(p.Type)))
	}
	result := Value{}
	func() {
		// Inside a call, a state change is deferred rather than unwinding the
		// handler (see the Sim fields); callDepth is what execStatement checks.
		s.callDepth++
		defer func() {
			s.callDepth--
			if s.overflow {
				return // see maxCallDepth
			}
			if r := recover(); r != nil {
				if rs, ok := r.(returnSignal); ok {
					result = rs.val
					return
				}
				panic(r)
			}
		}()
		s.execBlock(fn.Body, env)
	}()
	// A function aborted by a state change never reached its `return`, so it
	// yields the RETURN TYPE'S ZERO VALUE -- measured in-world 2026-07-28,
	// `"Calling F: " + f()` prints "Calling F: " with nothing after it when f
	// changes state.  Without this the caller receives an empty Value and any
	// use of it panics in applyArith.
	if result.Kind() == 0 && fn.Return != 0 {
		result = ZeroValue(fn.Return)
	}
	// A returned FLOAT is not narrowed: SL hands the caller the double value
	// of the returned expression (E-F5, C109, measured 2026-12-13 --
	// `float third() { return 1.0 / 3; }` gives third() * 3.0 == 1.0).  An
	// INTEGER returned from a float function is converted to float32, which
	// coerce does: `float f() { return 16777217; }` gives f() - 16777216.0
	// == 0.0 in SL (verify-d46 case 18, 2026-07-31).
	//
	// SL is not that consistent (S28, 2026-12-18): from a tiny body a float
	// return came back narrow, and from a larger one an integer return came
	// back wide, as Mono's JIT decides.  So this model is no oracle for a
	// return that is not float32-exact (OptimizerSafety section 68).
	if fn.Return == script.FLOAT && result.kind == KFloat {
		return result
	}
	return coerce(result, Kind(fn.Return))
}
