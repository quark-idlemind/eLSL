package simulator

import (
	"fmt"
	"io"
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
	scr        *script.Script
	globals    *Env
	state      string
	states     map[string]*script.State
	funcs      map[string]*script.Function
	builtins   map[string]func(*Sim, []Value) Value
	ch         chan any    // buffered queue carrying Event or stopEvent (capacity 64)
	stopped    atomic.Bool // set true when the script is terminated
	Out        io.Writer   // output for llSay/llOwnerSay etc.
	Prim       *PrimBase   // prim this script is running inside (convenience accessor)
	PrimFull   Prim        // full typed prim (needed for PRIM_TYPE reflection)
	Object     *Object     // the object (linked set) containing this prim
	ScriptName string      // inventory name of this script
	World      *World      // shared world registry; set after New for broadcasts and dynamic ops
	startT     time.Time

	// Scheduling state (Phase 3 G10/G13), guarded by schedMu: the timer and any
	// repeating sensor live on the World clock, fired by World.fireDue.
	schedMu    sync.Mutex
	timer      float64                // llSetTimerEvent interval (0 = off)
	timerNext  float64                // next timer fire time on the World clock
	minDelay   float64                // llMinEventDelay throttle (stored, not enforced)
	sensorReq  *sensorRequest         // active llSensorRepeat, nil if none
	sensorNext float64                // next sensor-repeat fire time on the World clock
	targets    map[int32]targetReg    // llTarget registrations (Phase 5 G18)
	rotTargets map[int32]rotTargetReg // llRotTarget registrations
	nextTarget int32                  // next target handle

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

	// startParam is the on_rez / llRezObject start parameter (llGetStartParameter).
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
		Out:            out,
		Prim:           p.Base(),
		startT:         time.Now(),
		permAgent:      NullKey,
		AutoGrantPerms: true,
		memLimit:       monoMemoryLimit,
	}
	s.running.Store(true)
	s.builtins = makeBuiltins()
	s.globals = NewEnv(nil)
	s.PrimFull = p
	if p.Base().Object != nil {
		s.Object = p.Base().Object
	} else {
		s.Object = &Object{Prims: []Prim{p}}
		p.Base().Object = s.Object
	}

	// Pre-define common LSL constants (most are inlined by optimizer, but just in case)
	s.globals.Define("TRUE", IntVal(1))
	s.globals.Define("FALSE", IntVal(0))
	s.globals.Define("NULL_KEY", KeyVal("00000000-0000-0000-0000-000000000000"))
	s.globals.Define("ZERO_VECTOR", VectorVal(0, 0, 0))
	s.globals.Define("ZERO_ROTATION", RotationVal(0, 0, 0, 1))
	s.globals.Define("EOF", StringVal("\n\n\n"))
	s.globals.Define("PI", FloatVal(3.14159274101257))
	s.globals.Define("TWO_PI", FloatVal(6.28318548202515))
	s.globals.Define("PI_BY_TWO", FloatVal(1.5707963705063))
	s.globals.Define("DEG_TO_RAD", FloatVal(0.01745329238474))
	s.globals.Define("RAD_TO_DEG", FloatVal(57.2957801818848))
	s.globals.Define("SQRT2", FloatVal(1.41421353816986))
	s.globals.Define("PUBLIC_CHANNEL", IntVal(0))
	s.globals.Define("DEBUG_CHANNEL", IntVal(0x7FFFFFFF))
	s.globals.Define("OBJECT_NAME", IntVal(1))
	s.globals.Define("OBJECT_DESC", IntVal(2))
	s.globals.Define("OBJECT_POS", IntVal(3))
	s.globals.Define("OBJECT_ROT", IntVal(4))
	s.globals.Define("OBJECT_VELOCITY", IntVal(5))
	s.globals.Define("OBJECT_OWNER", IntVal(6))
	s.globals.Define("OBJECT_GROUP", IntVal(7))
	s.globals.Define("OBJECT_CREATOR", IntVal(8))
	s.globals.Define("AGENT", IntVal(1))
	s.globals.Define("ACTIVE", IntVal(2))
	s.globals.Define("PASSIVE", IntVal(4))
	s.globals.Define("SCRIPTED", IntVal(8))
	s.globals.Define("CHANGED_INVENTORY", IntVal(1))
	s.globals.Define("CHANGED_COLOR", IntVal(2))
	s.globals.Define("CHANGED_SHAPE", IntVal(4))
	s.globals.Define("CHANGED_SCALE", IntVal(8))
	s.globals.Define("CHANGED_TEXTURE", IntVal(16))
	s.globals.Define("CHANGED_LINK", IntVal(32))
	s.globals.Define("CHANGED_ALLOWED_DROP", IntVal(64))
	s.globals.Define("CHANGED_OWNER", IntVal(128))
	s.globals.Define("CHANGED_REGION", IntVal(256))
	s.globals.Define("CHANGED_TELEPORT", IntVal(512))

	// PRIM_* constants
	s.globals.Define("PRIM_MATERIAL", IntVal(2))
	s.globals.Define("PRIM_PHYSICS", IntVal(3))
	s.globals.Define("PRIM_TEMP_ON_REZ", IntVal(4))
	s.globals.Define("PRIM_PHANTOM", IntVal(5))
	s.globals.Define("PRIM_POSITION", IntVal(6))
	s.globals.Define("PRIM_SIZE", IntVal(7))
	s.globals.Define("PRIM_ROTATION", IntVal(8))
	s.globals.Define("PRIM_TYPE", IntVal(9))
	s.globals.Define("PRIM_TEXTURE", IntVal(17))
	s.globals.Define("PRIM_COLOR", IntVal(18))
	s.globals.Define("PRIM_BUMP_SHINY", IntVal(19))
	s.globals.Define("PRIM_FULLBRIGHT", IntVal(20))
	s.globals.Define("PRIM_FLEXIBLE", IntVal(21))
	s.globals.Define("PRIM_POINT_LIGHT", IntVal(23))
	s.globals.Define("PRIM_CAST_SHADOWS", IntVal(24))
	s.globals.Define("PRIM_NAME", IntVal(27))
	s.globals.Define("PRIM_DESC", IntVal(28))
	s.globals.Define("PRIM_ROT_LOCAL", IntVal(29))
	s.globals.Define("PRIM_OMEGA", IntVal(32))
	s.globals.Define("PRIM_POS_LOCAL", IntVal(33))
	s.globals.Define("PRIM_LINK_TARGET", IntVal(34))
	s.globals.Define("PRIM_SLICE", IntVal(35))
	s.globals.Define("PRIM_SPECULAR", IntVal(36))
	s.globals.Define("PRIM_NORMAL", IntVal(37))
	s.globals.Define("PRIM_ALPHA_MODE", IntVal(38))
	s.globals.Define("PRIM_ALLOW_UNSIT", IntVal(40))
	s.globals.Define("PRIM_SCRIPTED_SIT_ONLY", IntVal(41))
	s.globals.Define("PRIM_SIT_TARGET", IntVal(42))

	// PRIM_TYPE_* sub-constants
	s.globals.Define("PRIM_TYPE_BOX", IntVal(0))
	s.globals.Define("PRIM_TYPE_CYLINDER", IntVal(1))
	s.globals.Define("PRIM_TYPE_PRISM", IntVal(2))
	s.globals.Define("PRIM_TYPE_SPHERE", IntVal(3))
	s.globals.Define("PRIM_TYPE_TORUS", IntVal(4))
	s.globals.Define("PRIM_TYPE_TUBE", IntVal(5))
	s.globals.Define("PRIM_TYPE_RING", IntVal(6))
	s.globals.Define("PRIM_TYPE_SCULPT", IntVal(7))

	// PRIM_MATERIAL_* sub-constants
	s.globals.Define("PRIM_MATERIAL_STONE", IntVal(0))
	s.globals.Define("PRIM_MATERIAL_METAL", IntVal(1))
	s.globals.Define("PRIM_MATERIAL_GLASS", IntVal(2))
	s.globals.Define("PRIM_MATERIAL_WOOD", IntVal(3))
	s.globals.Define("PRIM_MATERIAL_FLESH", IntVal(4))
	s.globals.Define("PRIM_MATERIAL_PLASTIC", IntVal(5))
	s.globals.Define("PRIM_MATERIAL_RUBBER", IntVal(6))
	s.globals.Define("PRIM_MATERIAL_LIGHT", IntVal(7))

	// PRIM_HOLE_* sub-constants
	s.globals.Define("PRIM_HOLE_DEFAULT", IntVal(0))
	s.globals.Define("PRIM_HOLE_CIRCLE", IntVal(16))
	s.globals.Define("PRIM_HOLE_SQUARE", IntVal(32))
	s.globals.Define("PRIM_HOLE_TRIANGLE", IntVal(48))

	// PRIM_SCULPT_* sub-constants
	s.globals.Define("PRIM_SCULPT_TYPE_SPHERE", IntVal(1))
	s.globals.Define("PRIM_SCULPT_TYPE_TORUS", IntVal(2))
	s.globals.Define("PRIM_SCULPT_TYPE_PLANE", IntVal(3))
	s.globals.Define("PRIM_SCULPT_TYPE_CYLINDER", IntVal(4))
	s.globals.Define("PRIM_SCULPT_INVERT", IntVal(64))
	s.globals.Define("PRIM_SCULPT_MIRROR", IntVal(128))

	// PRIM_TEXGEN_* sub-constants
	s.globals.Define("PRIM_TEXGEN_DEFAULT", IntVal(0))
	s.globals.Define("PRIM_TEXGEN_PLANAR", IntVal(1))

	// PRIM_SHINY_* sub-constants
	s.globals.Define("PRIM_SHINY_NONE", IntVal(0))
	s.globals.Define("PRIM_SHINY_LOW", IntVal(1))
	s.globals.Define("PRIM_SHINY_MEDIUM", IntVal(2))
	s.globals.Define("PRIM_SHINY_HIGH", IntVal(3))

	// PRIM_BUMP_* sub-constants
	s.globals.Define("PRIM_BUMP_NONE", IntVal(0))

	// LINK_* constants
	s.globals.Define("LINK_ROOT", IntVal(1))
	s.globals.Define("LINK_SET", IntVal(-1))
	s.globals.Define("LINK_ALL_CHILDREN", IntVal(-2))
	s.globals.Define("LINK_ALL_OTHERS", IntVal(-3))
	s.globals.Define("LINK_THIS", IntVal(-4))

	s.globals.Define("PASS_IF_NOT_HANDLED", IntVal(0))
	s.globals.Define("PASS_ALWAYS", IntVal(1))
	s.globals.Define("PASS_NEVER", IntVal(2))

	// PERMISSION_* constants for llRequestPermissions / run_time_permissions.
	s.globals.Define("PERMISSION_DEBIT", IntVal(0x2))
	s.globals.Define("PERMISSION_TAKE_CONTROLS", IntVal(0x4))
	s.globals.Define("PERMISSION_REMAP_CONTROLS", IntVal(0x8))
	s.globals.Define("PERMISSION_TRIGGER_ANIMATION", IntVal(0x10))
	s.globals.Define("PERMISSION_ATTACH", IntVal(0x20))
	s.globals.Define("PERMISSION_RELEASE_OWNERSHIP", IntVal(0x40))
	s.globals.Define("PERMISSION_CHANGE_LINKS", IntVal(0x80))
	s.globals.Define("PERMISSION_CHANGE_JOINTS", IntVal(0x100))
	s.globals.Define("PERMISSION_CHANGE_PERMISSIONS", IntVal(0x200))
	s.globals.Define("PERMISSION_TRACK_CAMERA", IntVal(0x400))
	s.globals.Define("PERMISSION_CONTROL_CAMERA", IntVal(0x800))
	s.globals.Define("PERMISSION_TELEPORT", IntVal(0x1000))
	s.globals.Define("PERMISSION_SILENT_ESTATE_MANAGEMENT", IntVal(0x4000))
	s.globals.Define("PERMISSION_OVERRIDE_ANIMATIONS", IntVal(0x8000))
	s.globals.Define("PERMISSION_RETURN_OBJECTS", IntVal(0x10000))

	// TOUCH_INVALID_* sentinels returned by the llDetectedTouch* family.
	s.globals.Define("TOUCH_INVALID_FACE", IntVal(TouchInvalidFace))
	s.globals.Define("TOUCH_INVALID_VECTOR", VectorVal(0, 0, 0))
	s.globals.Define("TOUCH_INVALID_TEXCOORD", VectorVal(-1, -1, 0))

	// AGENT_* info bits returned by llGetAgentInfo (Category F).
	s.globals.Define("AGENT_FLYING", IntVal(AgentFlying))
	s.globals.Define("AGENT_ATTACHMENTS", IntVal(AgentAttachments))
	s.globals.Define("AGENT_SCRIPTED", IntVal(AgentScripted))
	s.globals.Define("AGENT_SITTING", IntVal(AgentSitting))
	s.globals.Define("AGENT_ON_OBJECT", IntVal(AgentOnObject))

	// ATTACH_* attachment points for llAttachToAvatar / llGetAttached.
	s.globals.Define("ATTACH_CHEST", IntVal(1))
	s.globals.Define("ATTACH_HEAD", IntVal(2))
	s.globals.Define("ATTACH_LSHOULDER", IntVal(3))
	s.globals.Define("ATTACH_RSHOULDER", IntVal(4))
	s.globals.Define("ATTACH_LHAND", IntVal(5))
	s.globals.Define("ATTACH_RHAND", IntVal(6))
	s.globals.Define("ATTACH_LFOOT", IntVal(7))
	s.globals.Define("ATTACH_RFOOT", IntVal(8))
	s.globals.Define("ATTACH_BACK", IntVal(9))
	s.globals.Define("ATTACH_PELVIS", IntVal(10))
	s.globals.Define("ATTACH_MOUTH", IntVal(11))
	s.globals.Define("ATTACH_CHIN", IntVal(12))
	s.globals.Define("ATTACH_LEAR", IntVal(13))
	s.globals.Define("ATTACH_REAR", IntVal(14))
	s.globals.Define("ATTACH_LEYE", IntVal(15))
	s.globals.Define("ATTACH_REYE", IntVal(16))
	s.globals.Define("ATTACH_NOSE", IntVal(17))

	// STATUS_* flags for llSetStatus / llGetStatus (Phase 1 G5).
	s.globals.Define("STATUS_PHYSICS", IntVal(0x1))
	s.globals.Define("STATUS_ROTATE_X", IntVal(0x2))
	s.globals.Define("STATUS_ROTATE_Y", IntVal(0x4))
	s.globals.Define("STATUS_ROTATE_Z", IntVal(0x8))
	s.globals.Define("STATUS_PHANTOM", IntVal(0x10))
	s.globals.Define("STATUS_SANDBOX", IntVal(0x20))
	s.globals.Define("STATUS_BLOCK_GRAB", IntVal(0x40))
	s.globals.Define("STATUS_DIE_AT_EDGE", IntVal(0x80))
	s.globals.Define("STATUS_RETURN_AT_EDGE", IntVal(0x100))
	s.globals.Define("STATUS_CAST_SHADOWS", IntVal(0x200))
	s.globals.Define("STATUS_BLOCK_GRAB_OBJECT", IntVal(0x400))
	s.globals.Define("STATUS_DIE_AT_NO_ENTRY", IntVal(0x800))

	// DATA_* selectors for llRequestAgentData (Phase 2 G8).
	s.globals.Define("DATA_ONLINE", IntVal(1))
	s.globals.Define("DATA_NAME", IntVal(2))
	s.globals.Define("DATA_BORN", IntVal(3))
	s.globals.Define("DATA_RATING", IntVal(4))
	s.globals.Define("DATA_SIM_POS", IntVal(5))
	s.globals.Define("DATA_SIM_STATUS", IntVal(6))
	s.globals.Define("DATA_SIM_RATING", IntVal(7))
	s.globals.Define("DATA_PAYINFO", IntVal(8))

	// AGENT_LIST_* scopes for llGetAgentList.
	s.globals.Define("AGENT_LIST_PARCEL", IntVal(1))
	s.globals.Define("AGENT_LIST_PARCEL_OWNER", IntVal(2))
	s.globals.Define("AGENT_LIST_REGION", IntVal(4))

	// OBJECT_RETURN_* scopes for llReturnObjectsByOwner.
	s.globals.Define("OBJECT_RETURN_PARCEL", IntVal(1))
	s.globals.Define("OBJECT_RETURN_PARCEL_OWNER", IntVal(2))
	s.globals.Define("OBJECT_RETURN_REGION", IntVal(4))

	// PARCEL_DETAILS_* selectors for llGetParcelDetails (Phase 4 G15).
	s.globals.Define("PARCEL_DETAILS_NAME", IntVal(0))
	s.globals.Define("PARCEL_DETAILS_DESC", IntVal(1))
	s.globals.Define("PARCEL_DETAILS_OWNER", IntVal(2))
	s.globals.Define("PARCEL_DETAILS_GROUP", IntVal(3))
	s.globals.Define("PARCEL_DETAILS_AREA", IntVal(4))
	s.globals.Define("PARCEL_DETAILS_ID", IntVal(5))
	s.globals.Define("PARCEL_DETAILS_SEE_AVATARS", IntVal(6))

	// PARCEL_COUNT_* categories for llGetParcelPrimCount.
	s.globals.Define("PARCEL_COUNT_TOTAL", IntVal(0))
	s.globals.Define("PARCEL_COUNT_OWNER", IntVal(1))
	s.globals.Define("PARCEL_COUNT_GROUP", IntVal(2))
	s.globals.Define("PARCEL_COUNT_OTHER", IntVal(3))
	s.globals.Define("PARCEL_COUNT_SELECTED", IntVal(4))
	s.globals.Define("PARCEL_COUNT_TEMP", IntVal(5))

	// ESTATE_ACCESS_* actions for llManageEstateAccess.
	s.globals.Define("ESTATE_ACCESS_ALLOWED_AGENT_ADD", IntVal(4))
	s.globals.Define("ESTATE_ACCESS_ALLOWED_AGENT_REMOVE", IntVal(8))
	s.globals.Define("ESTATE_ACCESS_BANNED_AGENT_ADD", IntVal(64))
	s.globals.Define("ESTATE_ACCESS_BANNED_AGENT_REMOVE", IntVal(128))

	// CONTROL_* flags for llTakeControls / the control event.
	s.globals.Define("CONTROL_FWD", IntVal(0x1))
	s.globals.Define("CONTROL_BACK", IntVal(0x2))
	s.globals.Define("CONTROL_LEFT", IntVal(0x4))
	s.globals.Define("CONTROL_RIGHT", IntVal(0x8))
	s.globals.Define("CONTROL_ROT_LEFT", IntVal(0x100))
	s.globals.Define("CONTROL_ROT_RIGHT", IntVal(0x200))
	s.globals.Define("CONTROL_UP", IntVal(0x10))
	s.globals.Define("CONTROL_DOWN", IntVal(0x20))
	s.globals.Define("CONTROL_LBUTTON", IntVal(0x10000000))
	s.globals.Define("CONTROL_ML_LBUTTON", IntVal(0x40000000))

	// HTTP_* option codes and URL_REQUEST_* string constants (Phase 5 G20).
	s.globals.Define("HTTP_METHOD", IntVal(0))
	s.globals.Define("HTTP_MIMETYPE", IntVal(1))
	s.globals.Define("HTTP_BODY_MAXLENGTH", IntVal(2))
	s.globals.Define("HTTP_VERIFY_CERT", IntVal(3))
	s.globals.Define("HTTP_VERBOSE_THROTTLE", IntVal(4))
	s.globals.Define("HTTP_CUSTOM_HEADER", IntVal(5))
	s.globals.Define("HTTP_PRAGMA_NO_CACHE", IntVal(6))
	s.globals.Define("HTTP_BODY_TRUNCATED", IntVal(0))
	s.globals.Define("URL_REQUEST_GRANTED", StringVal("URL_REQUEST_GRANTED"))
	s.globals.Define("URL_REQUEST_DENIED", StringVal("URL_REQUEST_DENIED"))
	s.globals.Define("CONTENT_TYPE_TEXT", IntVal(0))
	s.globals.Define("CONTENT_TYPE_HTML", IntVal(1))
	s.globals.Define("CONTENT_TYPE_XML", IntVal(2))
	s.globals.Define("CONTENT_TYPE_JSON", IntVal(5))

	// REMOTE_DATA_* (XML-RPC, disabled) and PU_* path_update types (G20/G21).
	s.globals.Define("REMOTE_DATA_CHANNEL", IntVal(1))
	s.globals.Define("REMOTE_DATA_REQUEST", IntVal(2))
	s.globals.Define("REMOTE_DATA_REPLY", IntVal(3))
	s.globals.Define("PU_SLOWDOWN_DISTANCE_REACHED", IntVal(0))
	s.globals.Define("PU_GOAL_REACHED", IntVal(1))
	s.globals.Define("PU_FAILURE_INVALID_START", IntVal(2))
	s.globals.Define("PU_FAILURE_INVALID_GOAL", IntVal(3))
	s.globals.Define("PU_FAILURE_UNREACHABLE", IntVal(4))
	s.globals.Define("PU_FAILURE_TARGET_GONE", IntVal(5))
	s.globals.Define("PU_FAILURE_NO_VALID_DESTINATION", IntVal(6))
	s.globals.Define("PU_EVADE_HIDDEN", IntVal(7))
	s.globals.Define("PU_EVADE_SPOTTED", IntVal(8))
	s.globals.Define("PU_FAILURE_NO_NAVMESH", IntVal(9))
	s.globals.Define("PU_FAILURE_DYNAMIC_PATHFINDING_DISABLED", IntVal(10))
	s.globals.Define("PU_FAILURE_PARCEL_UNREACHABLE", IntVal(11))
	s.globals.Define("PU_FAILURE_OTHER", IntVal(1000000))

	// XP_ERROR_* codes for the experience functions (Phase 6 G22).
	s.globals.Define("XP_ERROR_NONE", IntVal(0))
	s.globals.Define("XP_ERROR_THROTTLED", IntVal(1))
	s.globals.Define("XP_ERROR_EXPERIENCES_DISABLED", IntVal(2))
	s.globals.Define("XP_ERROR_INVALID_PARAMETERS", IntVal(3))
	s.globals.Define("XP_ERROR_NOT_PERMITTED", IntVal(4))
	s.globals.Define("XP_ERROR_NO_EXPERIENCE", IntVal(5))
	s.globals.Define("XP_ERROR_NOT_FOUND", IntVal(6))
	s.globals.Define("XP_ERROR_INVALID_EXPERIENCE", IntVal(7))
	s.globals.Define("XP_ERROR_EXPERIENCE_DISABLED", IntVal(8))
	s.globals.Define("XP_ERROR_EXPERIENCE_SUSPENDED", IntVal(9))
	s.globals.Define("XP_ERROR_UNKNOWN_ERROR", IntVal(10))
	s.globals.Define("XP_ERROR_QUOTA_EXCEEDED", IntVal(11))
	s.globals.Define("XP_ERROR_STORE_DISABLED", IntVal(12))
	s.globals.Define("XP_ERROR_STORAGE_EXCEPTION", IntVal(13))
	s.globals.Define("XP_ERROR_KEY_NOT_FOUND", IntVal(14))
	s.globals.Define("XP_ERROR_RETRY_UPDATE", IntVal(15))
	s.globals.Define("XP_ERROR_MATURITY_EXCEEDED", IntVal(16))
	s.globals.Define("XP_ERROR_NOT_PERMITTED_LAND", IntVal(17))
	s.globals.Define("XP_ERROR_REQUEST_PERM_TIMEOUT", IntVal(18))

	// RC_* options and DATA_FLAG bits for llCastRay (Phase 5 G18).
	s.globals.Define("RC_REJECT_TYPES", IntVal(0))
	s.globals.Define("RC_DETECT_PHANTOM", IntVal(1))
	s.globals.Define("RC_DATA_FLAGS", IntVal(2))
	s.globals.Define("RC_MAX_HITS", IntVal(3))
	s.globals.Define("RC_REJECT_AGENTS", IntVal(1))
	s.globals.Define("RC_REJECT_PHYSICAL", IntVal(2))
	s.globals.Define("RC_REJECT_NONPHYSICAL", IntVal(4))
	s.globals.Define("RC_REJECT_LAND", IntVal(8))
	s.globals.Define("RC_GET_NORMAL", IntVal(1))
	s.globals.Define("RC_GET_ROOT_KEY", IntVal(2))
	s.globals.Define("RC_GET_LINK_NUM", IntVal(4))

	// REZ_* parameter codes for llRezObjectWithParams.
	s.globals.Define("REZ_PARAM", IntVal(0))
	s.globals.Define("REZ_FLAGS", IntVal(1))
	s.globals.Define("REZ_POS", IntVal(2))
	s.globals.Define("REZ_ROT", IntVal(3))
	s.globals.Define("REZ_VEL", IntVal(4))
	s.globals.Define("REZ_ACCEL", IntVal(5))
	s.globals.Define("REZ_TORQUE", IntVal(6))
	s.globals.Define("REZ_OMEGA", IntVal(7))
	s.globals.Define("REZ_DAMAGE", IntVal(8))
	s.globals.Define("REZ_SOUND", IntVal(9))
	s.globals.Define("REZ_SOUND_COLLIDE", IntVal(10))
	s.globals.Define("REZ_LOCK_AXES", IntVal(11))
	s.globals.Define("REZ_DAMAGE_TYPE", IntVal(12))
	s.globals.Define("REZ_PARAM_STRING", IntVal(13))

	// LINKSETDATA_* action constants for the linkset_data event.
	s.globals.Define("LINKSETDATA_RESET", IntVal(0))
	s.globals.Define("LINKSETDATA_UPDATE", IntVal(1))
	s.globals.Define("LINKSETDATA_DELETE", IntVal(2))
	s.globals.Define("LINKSETDATA_MULTIDELETE", IntVal(3))

	// LINKSETDATA_* error return codes.
	s.globals.Define("LINKSETDATA_OK", IntVal(0))
	s.globals.Define("LINKSETDATA_EMEMORY", IntVal(1))
	s.globals.Define("LINKSETDATA_EPROTECTED", IntVal(2))
	s.globals.Define("LINKSETDATA_ENOKEY", IntVal(3))

	// INVENTORY_* type constants.
	s.globals.Define("INVENTORY_ALL", IntVal(InventoryAll))
	s.globals.Define("INVENTORY_TEXTURE", IntVal(InventoryTexture))
	s.globals.Define("INVENTORY_SOUND", IntVal(InventorySound))
	s.globals.Define("INVENTORY_LANDMARK", IntVal(InventoryLandmark))
	s.globals.Define("INVENTORY_CLOTHING", IntVal(InventoryClothing))
	s.globals.Define("INVENTORY_OBJECT", IntVal(InventoryObject))
	s.globals.Define("INVENTORY_NOTECARD", IntVal(InventoryNotecard))
	s.globals.Define("INVENTORY_SCRIPT", IntVal(InventoryScript))
	s.globals.Define("INVENTORY_BODYPART", IntVal(InventoryBodyPart))
	s.globals.Define("INVENTORY_ANIMATION", IntVal(InventoryAnimation))
	s.globals.Define("INVENTORY_GESTURE", IntVal(InventoryGesture))
	s.globals.Define("INVENTORY_SETTING", IntVal(InventorySetting))
	s.globals.Define("INVENTORY_MATERIAL", IntVal(InventoryMaterial))
	s.globals.Define("INVENTORY_NONE", IntVal(InventoryNone))

	// MASK_* permission category constants.
	s.globals.Define("MASK_BASE", IntVal(MaskBase))
	s.globals.Define("MASK_OWNER", IntVal(MaskOwner))
	s.globals.Define("MASK_GROUP", IntVal(MaskGroup))
	s.globals.Define("MASK_EVERYONE", IntVal(MaskEveryone))
	s.globals.Define("MASK_NEXT", IntVal(MaskNext))

	// PERM_* permission bit constants.
	s.globals.Define("PERM_ALL", IntVal(PermAll))
	s.globals.Define("PERM_COPY", IntVal(PermCopy))
	s.globals.Define("PERM_MODIFY", IntVal(PermModify))
	s.globals.Define("PERM_MOVE", IntVal(PermMove))
	s.globals.Define("PERM_TRANSFER", IntVal(PermTransfer))

	// OBJECT_* extra constants (OBJECT_NAME..CREATOR already defined above)
	s.globals.Define("OBJECT_RUNNING_SCRIPT_COUNT", IntVal(9))
	s.globals.Define("OBJECT_TOTAL_SCRIPT_COUNT", IntVal(10))
	s.globals.Define("OBJECT_SCRIPT_MEMORY", IntVal(11))
	s.globals.Define("OBJECT_CHARACTER_TIME", IntVal(12))
	s.globals.Define("OBJECT_ROOT", IntVal(13))
	s.globals.Define("OBJECT_ATTACHED_POINT", IntVal(14))
	s.globals.Define("OBJECT_PATHFINDING_TYPE", IntVal(15))
	s.globals.Define("OBJECT_PHYSICS", IntVal(16))
	s.globals.Define("OBJECT_PHANTOM", IntVal(17))
	s.globals.Define("OBJECT_TEMP_ON_REZ", IntVal(18))
	s.globals.Define("OBJECT_RENDER_WEIGHT", IntVal(19))
	s.globals.Define("OBJECT_HOVER_HEIGHT", IntVal(20))
	s.globals.Define("OBJECT_BODY_SHAPE_TYPE", IntVal(21))
	s.globals.Define("OBJECT_LAST_OWNER_ID", IntVal(22))
	s.globals.Define("OBJECT_CLICK_ACTION", IntVal(23))
	s.globals.Define("OBJECT_OMEGA", IntVal(24))
	s.globals.Define("OBJECT_PRIM_EQUIVALENCE", IntVal(25))
	s.globals.Define("OBJECT_SERVER_COST", IntVal(26))
	s.globals.Define("OBJECT_STREAMING_COST", IntVal(27))
	s.globals.Define("OBJECT_PHYSICS_COST", IntVal(28))
	s.globals.Define("OBJECT_AI_BEHAVIOR", IntVal(29))
	s.globals.Define("OBJECT_REZZER_KEY", IntVal(30))

	// ALL_SIDES constant
	s.globals.Define("ALL_SIDES", IntVal(-1))

	// Index states and functions
	if scr.States != nil {
		for _, st := range scr.States.States {
			s.states[st.Name] = st
		}
	}

	// Index global functions, initialize global variables and constants
	if scr.Globals != nil {
		for _, g := range scr.Globals.Globals {
			switch n := g.(type) {
			case *script.Function:
				if !n.IsElided() {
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

	return s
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
	if s.stopped.Load() {
		return
	}
	select {
	case s.ch <- Event{Name: name, Args: args, Detected: detected}:
	default: // drop if channel full (LSL silently drops excess events)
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

// Run executes the script, blocking until a stopEvent is received or the channel is closed.
// Meant to be called in a goroutine:
//
//	wg.Add(1)
//	go func() { defer wg.Done(); sim.Run("default") }()
func (s *Sim) Run(initialState string) {
	s.state = initialState
	s.EnqueueEvent("state_entry")
	s.runLoop()
}

// runLoop processes events until a stopEvent or the channel closes.  The caller
// is responsible for setting s.state and queuing the initial events (Run does
// this for the default startup; the World does it for rezzed objects, which
// need an on_rez after state_entry).
func (s *Sim) runLoop() {
	for msg := range s.ch {
		switch ev := msg.(type) {
		case Event:
			s.dispatch(ev)
		case stopEvent:
			fmt.Printf("Stop event\n")
			return
		}
	}
	fmt.Printf("Channel is closed\n")
}

// Drain executes the script synchronously, processing events until the queue is empty.
// Useful for tests and single-script command-line use where there are no external event sources.
func (s *Sim) Drain(initialState string) {
	s.state = initialState
	s.EnqueueEvent("state_entry")
	for {
		select {
		case msg := <-s.ch:
			switch ev := msg.(type) {
			case Event:
				s.dispatch(ev)
			case stopEvent:
				return
			}
		default:
			return
		}
	}
}

// DrainPending processes all events currently in the channel without sending a
// new state_entry.  Useful after externally enqueueing events (e.g. from
// DeliverTouch) when the sim is not running in a goroutine.  It reports whether
// any event was processed, which World.DrainAll uses to detect quiescence.
func (s *Sim) DrainPending() bool {
	processed := false
	for {
		select {
		case msg := <-s.ch:
			switch ev := msg.(type) {
			case Event:
				processed = true
				s.dispatch(ev)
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

// HasEventHandler reports whether the script has a handler for eventName in
// its current state.  s.states is immutable after New, so no lock is needed;
// s.state is read without a lock (acceptable in a simulation context).
func (s *Sim) HasEventHandler(eventName string) bool {
	st, ok := s.states[s.state]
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

// dispatch finds and executes the named event handler in the current state.
func (s *Sim) dispatch(ev Event) {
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
	env := NewEnv(s.globals)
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
		if r := recover(); r != nil {
			if ss, ok := r.(stateSignal); ok {
				s.switchState(ss.name)
				return
			}
			if _, ok := r.(returnSignal); ok {
				return
			}
			panic(r)
		}
	}()
	s.execBlock(e.Body, env)
}

func (s *Sim) switchState(name string) {
	if _, ok := s.states[name]; !ok {
		fmt.Fprintf(s.Out, "[sim] state %q not found\n", name)
		return
	}
	// Fire state_exit in old state
	s.dispatch(Event{Name: "state_exit"})
	// Discard all pending events -- LSL clears the queue on state change.
	s.drainChannel()
	s.state = name
	s.EnqueueEvent("state_entry")
}

// drainChannel discards all events currently queued in s.ch without processing them.
func (s *Sim) drainChannel() {
	for {
		select {
		case <-s.ch:
		default:
			return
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
	case -1: // LINK_SET -- all prims
		return append([]Prim(nil), prims...)
	case -2: // LINK_ALL_CHILDREN -- all prims except root
		if len(prims) <= 1 {
			return nil
		}
		return append([]Prim(nil), prims[1:]...)
	case -3: // LINK_ALL_OTHERS -- all prims except the sender
		result := make([]Prim, 0, len(prims))
		for _, p := range prims {
			if p.Base() != s.Prim {
				result = append(result, p)
			}
		}
		return result
	case -4: // LINK_THIS -- sender's own prim
		return []Prim{s.PrimFull}
	default:
		p := s.primForLink(linknum)
		if p == nil {
			return nil // invalid link number, fail silently
		}
		return []Prim{p}
	}
}

// Elapsed returns seconds since sim was created.
func (s *Sim) Elapsed() float64 {
	return time.Since(s.startT).Seconds()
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

// primForLink returns the full Prim for a given link number, or nil if out of range.
// Link numbering: single-prim object uses 0; multi-prim uses 1-based (1=root).
// LINK_ROOT (1) always returns the root prim.
// LINK_THIS (-4) returns the script's own prim.
func (s *Sim) primForLink(link int32) Prim {
	if link == linkThis {
		return s.PrimFull
	}
	if s.Object == nil || len(s.Object.Prims) == 0 {
		return s.PrimFull
	}
	n := int32(len(s.Object.Prims))
	if n == 1 {
		if link == 0 || link == linkRoot {
			return s.Object.Prims[0]
		}
		return nil
	}
	// Multi-prim: link 1..n
	if link < 1 || link > n {
		return nil
	}
	return s.Object.Prims[link-1]
}

// Link selector constants for primsForLink (the negative whole-set selectors
// that target more than one prim).
const (
	linkRoot        = 1  // LINK_ROOT: the root prim
	linkSet         = -1 // LINK_SET: every prim in the object
	linkAllOthers   = -2 // LINK_ALL_OTHERS: every prim except the script's own
	linkAllChildren = -3 // LINK_ALL_CHILDREN: every child prim (not the root)
	linkThis        = -4 // LINK_THIS: the script's own prim
)

// primsForLink returns every prim a link argument addresses, expanding the
// LINK_SET / LINK_ALL_OTHERS / LINK_ALL_CHILDREN selectors that target multiple
// prims.  The link setters use this; single-result getters use primForLink.
func (s *Sim) primsForLink(link int32) []Prim {
	if s.Object == nil || len(s.Object.Prims) == 0 {
		return []Prim{s.PrimFull}
	}
	prims := s.Object.Prims
	switch link {
	case linkThis:
		return []Prim{s.PrimFull}
	case linkSet:
		return append([]Prim(nil), prims...)
	case linkAllOthers:
		out := make([]Prim, 0, len(prims))
		for _, p := range prims {
			if p.Base() != s.Prim {
				out = append(out, p)
			}
		}
		return out
	case linkAllChildren:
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

// callFunction executes a user-defined function and returns its result.
func (s *Sim) callFunction(fn *script.Function, args []Value) Value {
	env := NewEnv(s.globals)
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
		defer func() {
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
	// Returning an int from a float-typed function promotes it.
	return coerce(result, Kind(fn.Return))
}
