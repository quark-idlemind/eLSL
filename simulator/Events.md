# LSL Events - elslsim Implementation Status

When an event joins the queue follows what SL was seen to do: see section 2 of
[SL-Differences.md](SL-Differences.md).

| Event | Status | Comments |
|---|---|---|
| at_rot_target | Implemented | Fired by llRotTarget while in range (G18) |
| at_target | Implemented | Fired by llTarget while in range (G18) |
| attach | Missing | No avatar attachment support |
| changed | Partial | CHANGED_INVENTORY (Category E) and CHANGED_LINK (Category C); CHANGED_COLOR, CHANGED_SHAPE and CHANGED_SCALE for a script's own edits too, joined in one event when the handler ends or the script wakes from a sleep; other change bits not fired.  A script arriving by llRemoteLoadScriptPin gets no CHANGED_INVENTORY for its own arrival, only the scripts already there do (D54) |
| collision | Missing | No physics simulation |
| collision_end | Missing | No physics simulation |
| collision_start | Missing | No physics simulation |
| control | Missing | No avatar control input |
| dataserver | Implemented | Fired by notecard reads and llRequestAgentData/UserKey/etc. (G8/G11) |
| email | Implemented | Delivered in-process by llEmail (no real mail) (G20) |
| experience_permissions | Implemented | Fired by llRequestExperiencePermissions auto-grant (G22) |
| experience_permissions_denied | Stub | Never fired (headless auto-grants) (G22) |
| final_damage | Missing | No damage system |
| game_control | Missing | No game control input |
| http_request | Implemented | URL grants + loopback HTTP requests (simulated), with a key of their own; x-path-info and x-query-string are set (G20) |
| http_response | Implemented | Simulated HTTP replies (loopback / canned) (G20) |
| land_collision | Missing | No physics simulation |
| land_collision_end | Missing | No physics simulation |
| land_collision_start | Missing | No physics simulation |
| link_message | Implemented | Fired by llMessageLinked |
| linkset_data | Implemented | Fired by all llLinksetData* write/delete/reset calls |
| listen | Implemented | Fired by llSay/llWhisper/llShout/llRegionSay/llRegionSayTo and CLI chat commands |
| money | Missing | No economy system |
| moving_end | Missing | No movement tracking |
| moving_start | Missing | No movement tracking |
| no_sensor | Implemented | Fired by llSensor/llSensorRepeat when nothing matches; not for a range or type of 0 (G13) |
| not_at_rot_target | Implemented | Fired by llRotTarget while out of range (G18) |
| not_at_target | Implemented | Fired by llTarget while out of range (G18) |
| object_rez | Implemented | Delivered to the rezzer by llRezObject (Category E) |
| on_damage | Missing | No damage system |
| on_death | Implemented | Fired by lethal llDamage before the object is removed (G19) |
| on_rez | Implemented | Delivered to a rezzed object's scripts after state_entry (Category E).  NOT delivered to a script that arrived by llRemoteLoadScriptPin -- a delivery is not a rez (D54).  A script taken running (`embed`) gets no state_entry: on_rez comes first, then the events it had queued at the take; a handler it was in the middle of at the take finishes before on_rez (D81); a script taken stopped gets nothing (D78) |
| path_update | Implemented | PU_GOAL_REACHED reported by llNavigateTo (G21) |
| remote_data | Missing | XML-RPC disabled (as in SL) (G20) |
| run_time_permissions | Implemented | Fired by llRequestPermissions auto-grant, not for an agent that is not there (Category D) |
| sensor | Implemented | Fired by llSensor/llSensorRepeat with detect context (G13) |
| state_entry | Implemented | Fired on script start, state changes, and llResetScript |
| state_exit | Implemented | Fired on state transition before new state_entry |
| timer | Implemented | Fired on the World clock by llSetTimerEvent; one waits at a time (G10) |
| touch | Implemented | Fired via DeliverTouch / CLI "touch" command |
| touch_end | Implemented | Fired via DeliverTouch / CLI "touch" command |
| touch_start | Implemented | Fired via DeliverTouch / CLI "touch" command |
| transaction_result | Implemented | Fired by llTransferLindenDollars (failure; no economy) (G17) |
