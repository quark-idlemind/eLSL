package simulator

// This file implements Category D ("permission system") of the simulator
// function-mechanism plan.  A running script carries a granted-permission mask
// and the UUID it is held for (Sim.permGranted / permAgent).  llRequestPermissions
// resolves through the headless auto-grant policy below and enqueues a
// run_time_permissions event, mirroring SL; llGetPermissions / llGetPermissionsKey
// read the state back.

// grantPermissions implements the headless auto-grant policy for
// llRequestPermissions.  There is no avatar to click "Yes", so the requested
// mask is auto-granted when the request targets the prim's owner (the default
// policy; clear Sim.AutoGrantPerms to deny instead).  A run_time_permissions
// event is enqueued with the resulting mask -- including a 0 mask on denial,
// matching SL, which always notifies the script of the outcome.
func (s *Sim) grantPermissions(agent string, perm int32) {
	var granted int32
	if s.AutoGrantPerms && agent != "" && agent != NullKey && agent == s.Prim.Owner {
		granted = perm
	}
	s.permGranted = granted
	if granted != 0 {
		s.permAgent = agent
	} else {
		s.permAgent = NullKey
	}
	s.EnqueueEvent("run_time_permissions", IntVal(granted))
}
