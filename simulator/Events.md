# LSL Events - lslsim Implementation Status

| Event | Status | Comments |
|---|---|---|
| at_rot_target | Missing | No rotation target tracking |
| at_target | Missing | No position target tracking |
| attach | Missing | No avatar attachment support |
| changed | Partial | CHANGED_INVENTORY (Category E) and CHANGED_LINK (Category C) fired; other change bits not yet fired |
| collision | Missing | No physics simulation |
| collision_end | Missing | No physics simulation |
| collision_start | Missing | No physics simulation |
| control | Missing | No avatar control input |
| dataserver | Implemented | Fired by notecard reads and llRequestAgentData/UserKey/etc. (G8/G11) |
| email | Missing | No email delivery |
| experience_permissions | Missing | No experience system |
| experience_permissions_denied | Missing | No experience system |
| final_damage | Missing | No damage system |
| game_control | Missing | No game control input |
| http_request | Missing | No inbound HTTP server |
| http_response | Missing | llHTTPRequest is a stub; no real HTTP |
| land_collision | Missing | No physics simulation |
| land_collision_end | Missing | No physics simulation |
| land_collision_start | Missing | No physics simulation |
| link_message | Implemented | Fired by llMessageLinked |
| linkset_data | Implemented | Fired by all llLinksetData* write/delete/reset calls |
| listen | Implemented | Fired by llSay/llWhisper/llShout/llRegionSay/llRegionSayTo and CLI chat commands |
| money | Missing | No economy system |
| moving_end | Missing | No movement tracking |
| moving_start | Missing | No movement tracking |
| no_sensor | Implemented | Fired by llSensor/llSensorRepeat when nothing matches (G13) |
| not_at_rot_target | Missing | No rotation target tracking |
| not_at_target | Missing | No position target tracking |
| object_rez | Implemented | Delivered to the rezzer by llRezObject (Category E) |
| on_damage | Missing | No damage system |
| on_death | Missing | No damage system |
| on_rez | Implemented | Delivered to a rezzed object's scripts after state_entry (Category E) |
| path_update | Missing | No pathfinding system |
| remote_data | Missing | No XML-RPC support |
| run_time_permissions | Implemented | Fired by llRequestPermissions auto-grant (Category D) |
| sensor | Implemented | Fired by llSensor/llSensorRepeat with detect context (G13) |
| state_entry | Implemented | Fired on script start, state changes, and llResetScript |
| state_exit | Implemented | Fired on state transition before new state_entry |
| timer | Implemented | Fired on the World clock by llSetTimerEvent (G10) |
| touch | Implemented | Fired via DeliverTouch / CLI "touch" command |
| touch_end | Implemented | Fired via DeliverTouch / CLI "touch" command |
| touch_start | Implemented | Fired via DeliverTouch / CLI "touch" command |
| transaction_result | Implemented | Fired by llTransferLindenDollars (failure; no economy) (G17) |
