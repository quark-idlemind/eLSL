package simulator

// This file implements Category D ("permission system") of the simulator
// function-mechanism plan.  A running script carries a granted-permission mask
// and the UUID it is held for (Sim.permGranted / permAgent).  llRequestPermissions
// resolves through the headless auto-grant policy below and enqueues a
// run_time_permissions event, mirroring SL; llGetPermissions / llGetPermissionsKey
// read the state back.

// permissionBits are the PERMISSION_* bits there are; SL ignores any other.
const permissionBits = 0x1FCB6

// grantPermissions implements the headless auto-grant policy for
// llRequestPermissions.  There is no avatar to click "Yes", so the requested
// mask is auto-granted when the request targets the prim's owner (the default
// policy; clear Sim.AutoGrantPerms to deny instead).  A run_time_permissions
// event is enqueued with the resulting mask, 0 for a denial.
//
// Measured in SL 2026-12-22 (sl_bench/simdiff/probes/ev/perm1.lsl): asking an
// agent that is not there (NULL_KEY, text that is no key) raises no event and
// leaves what is held alone; asking the owner for 0 raises the event, and
// llGetPermissionsKey is then the owner.
func (s *Sim) grantPermissions(agent string, perm int32) {
	owner := agent == s.Prim.Owner
	if agent == "" || agent == NullKey || !owner && (s.World == nil || s.World.FindAgent(agent) == nil) {
		return
	}
	s.permGranted, s.permAgent = 0, NullKey
	if owner && s.AutoGrantPerms {
		s.permGranted, s.permAgent = perm&permissionBits, agent
	}
	s.EnqueueEvent("run_time_permissions", IntVal(s.permGranted))
}
