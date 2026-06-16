package simulator

import "sync"

// This file implements Category F ("agent / avatar model + universal key
// resolver") of the simulator function-mechanism plan: a first-class avatar
// entity registered in the World by UUID, plus the attachment relation that
// llAttachToAvatar / llDetachFromAvatar mutate.  Like everything else in the
// headless simulator, an agent is data only -- nothing is rendered.

// DefaultAgentSize is SL's fallback avatar bounding box (llGetAgentSize) used
// when an agent is registered without an explicit size.
var DefaultAgentSize = Vector{0.45, 0.6, 1.8}

// permissionAttach is PERMISSION_ATTACH (0x20), the gate llAttachToAvatar /
// llDetachFromAvatar require (Category D provides the grant).
const permissionAttach = 0x20

// Permission gates used by the Phase 4 avatar functions.
const (
	permissionTakeControls = 0x4    // PERMISSION_TAKE_CONTROLS
	permissionTriggerAnim  = 0x10   // PERMISSION_TRIGGER_ANIMATION
	permissionTeleport     = 0x1000 // PERMISSION_TELEPORT
)

// AGENT_* info bits returned by llGetAgentInfo.  Only the always-true ALWAYS_RUN
// and a couple of attachment-related bits are modeled; the rest read as 0.
const (
	AgentFlying      = 0x0001 // AGENT_FLYING
	AgentAttachments = 0x0002 // AGENT_ATTACHMENTS: wearing at least one attachment
	AgentScripted    = 0x0004 // AGENT_SCRIPTED: wearing a scripted attachment
	AgentSitting     = 0x0010 // AGENT_SITTING
	AgentOnObject    = 0x0020 // AGENT_ON_OBJECT
)

// Agent is an avatar in the world.  UUID is immutable; the remaining fields are
// guarded by mu so a script goroutine and the CLI can touch an agent at once.
type Agent struct {
	UUID string // immutable after construction

	mu        sync.Mutex
	Name      string            // legacy name (llKey2Name, llDetectedName)
	Username  string            // login username (llGetUsername)
	Display   string            // display name (llGetDisplayName)
	Language  string            // preferred language (llGetAgentLanguage)
	Born      string            // account birth date "YYYY-MM-DD" (llRequestAgentData)
	Pos       Vector            // region position
	Velocity  Vector            // current velocity
	Rot       Rotation          // body rotation
	Size      Vector            // bounding box (llGetAgentSize)
	Group     string            // active group UUID (NullKey if none)
	Inventory []InventoryItem   // items received via llGiveAgentInventory
	Anims     []string          // active animations (llStartAnimation, Phase 4 G16)
	AnimOver  map[string]string // animation overrides by state (llSetAnimationOverride)
	Health    float32           // combat health 0..100 (Phase 5 G19); 0 = unset -> 100
	healthSet bool              // true once Health has been explicitly set
}

// NewAgent returns an avatar with the given UUID and name and SL-default size,
// identity rotation, and no group.  Username/Display default to Name.
func NewAgent(uuid, name string, pos Vector) *Agent {
	if uuid == "" {
		uuid = NewUUID()
	}
	return &Agent{
		UUID:     uuid,
		Name:     name,
		Username: name,
		Display:  name,
		Language: "en",
		Born:     "2000-01-01",
		Pos:      pos,
		Rot:      Rotation{0, 0, 0, 1},
		Size:     DefaultAgentSize,
		Group:    NullKey,
	}
}

// Lock / Unlock guard the agent's mutable fields.
func (a *Agent) Lock()   { a.mu.Lock() }
func (a *Agent) Unlock() { a.mu.Unlock() }
