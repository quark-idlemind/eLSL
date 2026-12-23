# LSL Functions - elslsim Implementation Status

Status values:
- **Implemented** - works correctly (or close enough for optimizer testing)
- **Partial** - present but with significant limitations
- **Stub** - registered; returns a trivial/fixed/zero value or no-ops
- **Missing** - not registered; prints "[sim] unimplemented: NAME" and returns zero

A function that makes its caller sleep in SL does so here too, on the virtual clock,
or for real in world mode (`fnsleep_generated.go`, from `lsl_definitions.yaml`), and one
that is given the name of a texture, sound, script or object that is not there takes a
second more.

What was found by comparing with SL, and what still differs, is in
[SL-Differences.md](SL-Differences.md).

| Function | Status | Comments |
|---|---|---|
| llAbs | Implemented | |
| llAcos | Implemented | |
| llAddToLandBanList | Stub | Adds to the parcel ban list (G15) |
| llAddToLandPassList | Stub | Adds to the parcel pass list (G15) |
| llAdjustDamage | Stub | No-op; no damage pipeline (G19) |
| llAdjustSoundVolume | Stub | No-op; sound not modeled (G4) |
| llAgentInExperience | Implemented | TRUE if the agent accepted the experience (G22) |
| llAllowInventoryDrop | Implemented | Stores the allow-drop flag (G7) |
| llAngleBetween | Implemented | |
| llApplyImpulse | Stub | No-op; no dynamics (G18) |
| llApplyRotationalImpulse | Stub | No-op; no dynamics (G18) |
| llAsin | Implemented | |
| llAtan2 | Implemented | llAtan2(-0.0, x) is 0.0 for x > 0 or 0.0, not IEEE's -0.0; in-world validated |
| llAttachToAvatar | Implemented | Attaches to the PERMISSION_ATTACH grantor at the given point (Category F) |
| llAttachToAvatarTemp | Implemented | Same as llAttachToAvatar (no temp/persistent distinction) (Category F) |
| llAvatarOnLinkSitTarget | Implemented | The avatar seated on a link, or NULL_KEY (G12) |
| llAvatarOnSitTarget | Implemented | The avatar seated on this prim, or NULL_KEY (G12) |
| llAxes2Rot | Implemented | |
| llAxisAngle2Rot | Implemented | In-world validated |
| llBase64ToInteger | Implemented | Big-endian signed; 0 if >8 chars; stops at the first character that is not base64 (SL returns leftovers of its memory if that is the first of all, this 0); in-world validated |
| llBase64ToString | Implemented | NOT the inverse of llStringToBase64: C0 controls other than tab/LF are scrubbed to '?', except in the final character; a trailing NUL terminates; in-world fuzzed |
| llBreakAllLinks | Implemented | Delinks all children to own objects; PERMISSION_CHANGE_LINKS-gated; fires changed(CHANGED_LINK) (Category C) |
| llBreakLink | Implemented | Delinks one prim to its own object (root promotes next); gated; fires changed(CHANGED_LINK) (Category C) |
| llCSV2List | Implemented | |
| llCastRay | Implemented | Geometric sphere cast against world objects; nearest-first hits (G18) |
| llCeil | Implemented | |
| llChar | Implemented | U+FFFD for surrogates, out-of-range, U+FFFE and U+FFFF; "" for 0; in-world validated |
| llClearCameraParams | Stub | No-op (G16) |
| llClearExperience | Implemented | No-op (G22) |
| llClearExperiencePermissions | Implemented | Revokes an agent's experience acceptance (G22) |
| llClearLinkMedia | Stub | Returns STATUS_OK; media not modeled (G3) |
| llClearPrimMedia | Stub | Returns STATUS_OK; media not modeled (G3) |
| llCloseRemoteDataChannel | Stub | No-op; XML-RPC disabled (G20) |
| llCloud | Implemented | 0; no clouds modeled (G14) |
| llCollisionFilter | Stub | No-op; collisions not modeled (G13) |
| llCollisionSound | Stub | No-op; collisions not modeled (G13) |
| llCollisionSprite | Stub | No-op; collisions not modeled (G13) |
| llComputeHash | Implemented | md5/md5_sha1/sha1/sha224/sha256/sha384/sha512 hex; in-world validated |
| llCos | Implemented | As the x87 fcos instruction computes it, which SL uses: exact below 1e8, then drifting from the true value, and from 2^63 the argument itself (llSin(1e20) is 1e20).  elslc does not fold it for 1e8 or more.  In-world validated; every size |
| llCreateCharacter | Stub | No-op; no navmesh (G21) |
| llCreateKeyValue | Implemented | Experience KV store via dataserver; "1" or 0
XP_ERROR (G22) |
| llCreateLink | Implemented | Merges the target object into the linkset (parent selects root); gated; fires changed(CHANGED_LINK) (Category C) |
| llDamage | Implemented | Subtracts health; lethal hit fires on_death + removes the object (G19) |
| llDataSizeKeyValue | Implemented | Experience KV total byte size via dataserver (G22) |
| llDeleteCharacter | Stub | No-op; no navmesh (G21) |
| llDeleteKeyValue | Implemented | Experience KV delete via dataserver (G22) |
| llDeleteSubList | Implemented | |
| llDeleteSubString | Implemented | |
| llDerezObject | Implemented | Removes the target object and stops its scripts (G6) |
| llDetachFromAvatar | Implemented | Clears the attachment relation, gated by PERMISSION_ATTACH (Category F) |
| llDetectedDamage | Stub | Empty list; no damage pipeline (G19) |
| llDetectedGrab | Implemented | Reads the event detection context (Category G); <0,0,0> if unset |
| llDetectedGroup | Implemented | An integer: whether the detected entity has the group of the object; 0 if nothing was detected (Category G) |
| llDetectedKey | Implemented | Reads the event detection context (Category G); NULL_KEY if unset |
| llDetectedLinkNumber | Implemented | Reads the event detection context (Category G); touch supplies the touched link |
| llDetectedName | Implemented | Reads the event detection context (Category G); "" if unset |
| llDetectedOwner | Implemented | Reads the event detection context (Category G); NULL_KEY if unset |
| llDetectedPos | Implemented | Reads the event detection context (Category G); <0,0,0> if unset |
| llDetectedRezzer | Implemented | Reads the detection context; NULL_KEY if unset (G6) |
| llDetectedRot | Implemented | Reads the event detection context (Category G); identity if unset |
| llDetectedTouchBinormal | Implemented | Reads the event detection context (Category G); <0,0,0> until a toucher (Category F) supplies it |
| llDetectedTouchFace | Implemented | Touch detection context; CLI touch supplies the face, else TOUCH_INVALID_FACE |
| llDetectedTouchNormal | Implemented | Reads the event detection context (Category G); <0,0,0> until a toucher (Category F) supplies it |
| llDetectedTouchPos | Implemented | Reads the event detection context (Category G); <0,0,0> until a toucher (Category F) supplies it |
| llDetectedTouchST | Implemented | Touch detection context; CLI touch supplies [s,t], else TOUCH_INVALID_TEXCOORD |
| llDetectedTouchUV | Implemented | Touch detection context; mirrors the CLI [s,t], else TOUCH_INVALID_TEXCOORD |
| llDetectedType | Implemented | Reads the event detection context (Category G); 0 if unset |
| llDetectedVel | Implemented | Reads the event detection context (Category G); <0,0,0> if unset |
| llDialog | Implemented | Registers a pending dialog; a driver reply arrives as a listen on the channel (Category H) |
| llDie | Implemented | Removes the object from the world; its scripts are destroyed at once, whatever they had queued never runs (Category E, D75).  The queue is assumed to go as for a self-removal -- llDie is not measured, it would destroy a worn object |
| llDumpList2String | Implemented | |
| llEdgeOfWorld | Implemented | TRUE; single region (G14) |
| llEjectFromLand | Stub | No-op (G15) |
| llEmail | Implemented | Delivers the email event to the addressed in-world prim; never sent off-host (G20) |
| llEscapeURL | Implemented | Percent-encodes all but [A-Za-z0-9], UTF-8; in-world validated |
| llEuler2Rot | Implemented | Bit-exact, including huge, infinite and NaN angles; in-world validated |
| llEvade | Stub | No-op; no navmesh (G21) |
| llExecCharacterCmd | Stub | No-op; no navmesh (G21) |
| llFabs | Implemented | llFabs(-0.0) is -0.0, as in SL |
| llFindNotecardTextCount | Implemented | dataserver returns the substring-match line count; not in-world validated (G11) |
| llFindNotecardTextSync | Implemented | Returns matching line numbers (substring); not in-world validated (G11) |
| llFleeFrom | Stub | No-op; no navmesh (G21) |
| llFloor | Implemented | |
| llForceMouselook | Stub | No-op (G16) |
| llFrand | Implemented | |
| llGenerateKey | Implemented | |
| llGetAccel | Stub | <0,0,0> (G18) |
| llGetAgentInfo | Implemented | AGENT_ATTACHMENTS/AGENT_SCRIPTED from worn objects; 0 for non-agents (Category F) |
| llGetAgentLanguage | Implemented | Agent language (default "en"); "" for non-agents (G8) |
| llGetAgentList | Implemented | Returns all registered agent keys (G8) |
| llGetAgentSize | Implemented | Agent bounding box; ZERO_VECTOR if not a present avatar (Category F) |
| llGetAlpha | Implemented | Per-face alpha; ALL_SIDES returns the SUM (SL quirk); in-world validated |
| llGetAndResetTime | Implemented | Virtual-clock based |
| llGetAnimation | Implemented | "Standing" for a present agent, else "" (G16) |
| llGetAnimationList | Implemented | The agent's active animations (G16) |
| llGetAnimationOverride | Implemented | Reads a per-agent state override (G16) |
| llGetAttached | Implemented | ATTACH_* point of this object, or 0 if in-world (Category F) |
| llGetAttachedList | Implemented | Keys of objects attached to the avatar (G8) |
| llGetAttachedListFiltered | Implemented | Same as llGetAttachedList (filters ignored) (G8) |
| llGetBoundingBox | Implemented | [-size/2, +size/2] of the prim/agent; object-local and rotation-invariant for a single prim (in-world validated 2026-06-17) (G9) |
| llGetCameraAspect | Stub | 16:9 default (G16) |
| llGetCameraFOV | Stub | 60-degree default (G16) |
| llGetCameraPos | Stub | ZERO_VECTOR (G16) |
| llGetCameraRot | Stub | ZERO_ROTATION (G16) |
| llGetCenterOfMass | Stub | <0,0,0> (G18) |
| llGetClosestNavPoint | Implemented | Returns the queried point (flat region) (G21) |
| llGetColor | Implemented | Per-face color; ALL_SIDES returns the average; in-world validated |
| llGetCreator | Implemented | Returns PrimBase.Creator |
| llGetDate | Implemented | UTC date from the virtual clock |
| llGetDayLength | Implemented | Configured day length, default 14400 (G14) |
| llGetDayOffset | Implemented | Configured day offset (G14) |
| llGetDisplayName | Implemented | Agent display name; "" for non-agents (Category F) |
| llGetEnergy | Implemented | 1.0 (full) (G18) |
| llGetEnv | Implemented | Plausible region constants by key (G14) |
| llGetEnvironment | Stub | Empty list; windlight not modeled (G14) |
| llGetExperienceDetails | Implemented | [name, owner, group, key, state, msg, public] for the experience (G22) |
| llGetExperienceErrorMessage | Implemented | Human-readable XP_ERROR_* message (G22) |
| llGetExperienceList | Implemented | [experience key] if the agent accepted it, else [] (G22) |
| llGetForce | Partial | Returns the stored force vector (G5) |
| llGetFreeMemory | Partial | memLimit - fixed used estimate; no real allocation (G1) |
| llGetFreeURLs | Implemented | 15000 minus granted URLs (G20) |
| llGetGMTclock | Implemented | Seconds since UTC midnight on the virtual clock (G2) |
| llGetGeometricCenter | Implemented | Mean child offset relative to root (G9) |
| llGetHTTPHeader | Implemented | Simulated request headers (G20) |
| llGetHealth | Implemented | Health of the resolved object/avatar; 100 until set (G19) |
| llGetInventoryAcquireTime | Implemented | |
| llGetInventoryCreator | Implemented | |
| llGetInventoryDesc | Implemented | |
| llGetInventoryKey | Implemented | |
| llGetInventoryName | Implemented | |
| llGetInventoryNumber | Implemented | |
| llGetInventoryPermMask | Implemented | |
| llGetInventoryType | Implemented | |
| llGetKey | Implemented | Returns prim UUID |
| llGetLandOwnerAt | Implemented | Parcel owner (G15) |
| llGetLinkKey | Implemented | |
| llGetLinkMedia | Stub | Returns empty list; media not modeled (G3) |
| llGetLinkName | Implemented | Name of prim at link; NULL_KEY if out of bounds |
| llGetLinkNumber | Implemented | 0 for single-prim, else 1-based link index |
| llGetLinkNumberOfSides | Implemented | Side count of the prim at link (G9) |
| llGetLinkPrimitiveParams | Implemented | All documented PRIM_* codes (store/retrieve); PRIM_LINK_TARGET does not retarget mid-list |
| llGetLinkSitFlags | Implemented | Returns the stored sit flags for a link (G12) |
| llGetListEntryType | Implemented | |
| llGetListLength | Implemented | |
| llGetLocalPos | Implemented | Same as llGetPos (no parent frame modeling) |
| llGetLocalRot | Implemented | Same as llGetRot (no parent frame modeling) |
| llGetMass | Implemented | The density times the volume of the shape, in hundreds of kilograms; in-world validated 2026-12-22, but SL weighs a mesh of the prim, so a twisted box and a hollow cylinder differ (G18) |
| llGetMassMKS | Implemented | llGetMass*100 (kilograms); in-world validated 2026-06-17 (G18) |
| llGetMaxScaleFactor | Implemented | 64m / largest dimension (G9) |
| llGetMemoryLimit | Partial | Returns the script's memory limit, default 65536 (G1) |
| llGetMinScaleFactor | Implemented | 0.01m / smallest dimension (G9) |
| llGetMoonDirection | Implemented | Configured moon direction (G14) |
| llGetMoonRotation | Implemented | Configured moon rotation (G14) |
| llGetNextEmail | Stub | No-op; email arrives via the email event (G20) |
| llGetNotecardLine | Implemented | dataserver returns the line text, or EOF past the end (G11); a notecard that is not there gives a key and no event |
| llGetNotecardLineSync | Implemented | Returns the line synchronously, EOF past the end, or NAK if the notecard is not there (G11) |
| llGetNumberOfNotecardLines | Implemented | dataserver returns the line count (G11) |
| llGetNumberOfPrims | Implemented | |
| llGetNumberOfSides | Implemented | Base count + 1 hollow + 2 path-cut for box/cylinder/prism; round prims = base |
| llGetObjectAnimationNames | Implemented | The prim's active object animations (G16) |
| llGetObjectDesc | Implemented | |
| llGetObjectDetails | Implemented | Resolves a prim or an avatar (Category F); every OBJECT_* code has its SL type, and one that is not modeled is 0 or empty; an unknown code gives OBJECT_UNKNOWN_DETAIL; in-world validated 2026-12-22 |
| llGetObjectLinkKey | Implemented | Key of the link-th prim in a resolved object (G7) |
| llGetObjectMass | Implemented | Mass of the resolved object/avatar; self in a worldless run (G18) |
| llGetObjectName | Implemented | |
| llGetObjectPermMask | Implemented | Object perm mask; default full owner (G7) |
| llGetObjectPrimCount | Implemented | Prim count of the resolved object; 0 for avatars/unknown (G7) |
| llGetOmega | Implemented | Returns the stored angular velocity (G18) |
| llGetOwner | Implemented | Returns prim owner UUID |
| llGetOwnerKey | Implemented | Resolves a key to its object owner / the avatar itself (Category F) |
| llGetParcelDetails | Implemented | From the region-wide Parcel model (G15) |
| llGetParcelFlags | Implemented | From the Parcel model (G15) |
| llGetParcelMaxPrims | Implemented | From the Parcel model (G15) |
| llGetParcelMusicURL | Implemented | From the Parcel model (G15) |
| llGetParcelPrimCount | Implemented | World object count (G15) |
| llGetParcelPrimOwners | Implemented | Aggregated [owner,count] over world objects (G15) |
| llGetPermissions | Implemented | Returns the granted mask (Category D) |
| llGetPermissionsKey | Implemented | Returns the agent permissions are held for, else NULL_KEY (Category D) |
| llGetPhysicsMaterial | Implemented | [gravity, restitution, friction, density], as set (G18) |
| llGetPos | Implemented | |
| llGetPrimMediaParams | Stub | Returns empty list; media not modeled (G3) |
| llGetPrimitiveParams | Implemented | All documented PRIM_* codes.  A code or link that is not there, or an element of the wrong type, ends the list, as in SL; a negative face gives every face; PRIM_PROJECTOR is write-only; in-world validated 2026-12-22 |
| llGetRegionAgentCount | Implemented | Counts registered agents (G2) |
| llGetRegionCorner | Implemented | From RegionInfo (configurable global corner) (G2) |
| llGetRegionDayLength | Implemented | Same as llGetDayLength (G14) |
| llGetRegionDayOffset | Implemented | Same as llGetDayOffset (G14) |
| llGetRegionFPS | Implemented | From RegionInfo (default 45.0) (G2) |
| llGetRegionFlags | Implemented | From RegionInfo (default 0) (G2) |
| llGetRegionMoonDirection | Implemented | Same as llGetMoonDirection (G14) |
| llGetRegionMoonRotation | Implemented | Same as llGetMoonRotation (G14) |
| llGetRegionName | Implemented | From configurable RegionInfo (default "Simulator") (G2) |
| llGetRegionSunDirection | Implemented | Same as llGetSunDirection (G14) |
| llGetRegionSunRotation | Implemented | Same as llGetSunRotation (G14) |
| llGetRegionTimeDilation | Implemented | From RegionInfo (default 1.0) (G2) |
| llGetRegionTimeOfDay | Implemented | Same as llGetTimeOfDay (G14) |
| llGetRenderMaterial | Implemented | Per-face render-material name (stored as data) (G3) |
| llGetRootPosition | Implemented | |
| llGetRootRotation | Implemented | |
| llGetRot | Implemented | |
| llGetSPMaxMemory | Partial | Fixed estimate; no real allocation (G1) |
| llGetScale | Implemented | |
| llGetScriptName | Implemented | |
| llGetScriptState | Implemented | 1 for a running script, 0 for a stopped one, an item that arrived stopped, or no such script (D75) |
| llGetSimStats | Stub | Returns 0; no region statistics modeled (G2) |
| llGetSimulatorHostname | Implemented | From RegionInfo (default "localhost") (G2) |
| llGetStartParameter | Implemented | Returns the rez start parameter, or the one llRemoteLoadScriptPin delivered with (which arrives without any event) (G6, D54).  The value is kept with the inventory item, so a script delivered stopped and started by hand later still reads it, a rez replaces it with the rez parameter, and a take-and-rez does not carry it; llResetScript sets it to 0 (D58) |
| llGetStartString | Stub | Returns "" (deprecated) (G6) |
| llGetStaticPath | Implemented | Straight start->end path with success status (G21) |
| llGetStatus | Implemented | Reads a stored status flag (G5) |
| llGetSubString | Implemented | |
| llGetSunDirection | Implemented | Configured sun direction (G14) |
| llGetSunRotation | Implemented | Configured sun rotation (G14) |
| llGetTexture | Implemented | Per-face texture (stored as data) |
| llGetTextureOffset | Implemented | Per-face texture offset (stored as data) |
| llGetTextureRot | Implemented | Per-face texture rotation (set by llRotateTexture) (G3) |
| llGetTextureScale | Implemented | Per-face texture scale/repeats (stored as data) |
| llGetTime | Implemented | Virtual seconds since start / llResetTime / a reset (llResetScript or llResetOtherScript).  A script delivered stopped (llRemoteLoadScriptPin running=FALSE) counts from the delivery, or from the rez of an object that was taken and rezzed meanwhile, not from the start; stopping and starting a running script does not change it (D77).  It stands still while the object is in inventory: a script taken running reads after the rez what it read at the take (D78) |
| llGetTimeOfDay | Implemented | Seconds into the day cycle from the World clock (G14) |
| llGetTimestamp | Implemented | UTC microsecond timestamp from the virtual clock |
| llGetTorque | Partial | Returns the stored torque vector (G5) |
| llGetUnixTime | Implemented | Unix time from the virtual clock |
| llGetUsedMemory | Partial | Fixed estimate; no real allocation (G1) |
| llGetUsername | Implemented | Agent login username; "" for non-agents (Category F) |
| llGetVel | Implemented | Returns the stored velocity (G18) |
| llGetVisualParams | Stub | Zeros for each requested param (G16) |
| llGetWallclock | Implemented | US-Pacific seconds-since-midnight from the virtual clock |
| llGiveAgentInventory | Implemented | Moves items into the agent's inventory (G8) |
| llGiveInventory | Implemented | Moves a copy into the target prim (scripts arrive disabled); fires changed(CHANGED_INVENTORY).  An item of the same name already there is kept, and the newcomer is renamed "NAME 1" (then "NAME 2", ...), as measured in SL (Category E) |
| llGiveInventoryList | Implemented | Moves each item into the target prim; one changed(CHANGED_INVENTORY) (Category E) |
| llGiveMoney | Stub | Returns 0; no economy (G17) |
| llGodLikeRezObject | Stub | No-op; needs an asset store (G6) |
| llGround | Implemented | Configured ground height (flat region) (G14) |
| llGroundContour | Implemented | <0,0,0> (flat) (G14) |
| llGroundNormal | Implemented | <0,0,1> (flat region) (G14) |
| llGroundRepel | Stub | No-op; no physics (G14) |
| llGroundSlope | Implemented | <0,0,0> (flat) (G14) |
| llHMAC | Implemented | base64 HMAC; in-world validated |
| llHTTPRequest | Implemented | In-process loopback to a granted URL, else a canned 200; never hits the network; NULL_KEY for what is not a URL (G20) |
| llHTTPResponse | Implemented | Routes the reply back to the requester as http_response (G20) |
| llHash | Implemented | SDBM over code points; in-world validated |
| llInsertString | Implemented | |
| llInstantMessage | Partial | Logs message to output; not delivered to avatar |
| llIntegerToBase64 | Implemented | Big-endian 4 bytes; in-world validated |
| llIsFriend | Stub | Returns 0; no friend model (G17) |
| llIsLinkGLTFMaterial | Stub | Returns FALSE; GLTF materials not modeled (G3) |
| llJson2List | Implemented | Typed numbers, nested->JSON string, true/false/null->JSON_* consts; in-world validated |
| llJsonGetValue | Implemented | |
| llJsonSetValue | Implemented | |
| llJsonValueType | Implemented | |
| llKey2Name | Implemented | Name of the prim or avatar with the key; "" if absent (Category F) |
| llKeyCountKeyValue | Implemented | Experience KV key count via dataserver (G22) |
| llKeysKeyValue | Implemented | Experience KV key listing via dataserver (G22) |
| llLinear2sRGB | Implemented | sRGB transfer per component; in-world validated |
| llLinkAdjustSoundVolume | Stub | No-op; sound not modeled (G4) |
| llLinkParticleSystem | Stub | No-op; particles not modeled (G4) |
| llLinkPlaySound | Stub | No-op; sound not modeled (G4) |
| llLinkSetSoundQueueing | Stub | No-op; sound not modeled (G4) |
| llLinkSetSoundRadius | Stub | No-op; sound not modeled (G4) |
| llLinkSitTarget | Implemented | Stores a link's sit target (G12) |
| llLinkStopSound | Stub | No-op; sound not modeled (G4) |
| llLinksetDataAvailable | Implemented | |
| llLinksetDataCountFound | Implemented | |
| llLinksetDataCountKeys | Implemented | |
| llLinksetDataDelete | Implemented | |
| llLinksetDataDeleteFound | Implemented | |
| llLinksetDataDeleteProtected | Implemented | |
| llLinksetDataFindKeys | Implemented | |
| llLinksetDataListKeys | Implemented | |
| llLinksetDataRead | Implemented | |
| llLinksetDataReadProtected | Implemented | |
| llLinksetDataReset | Implemented | |
| llLinksetDataWrite | Implemented | |
| llLinksetDataWriteProtected | Implemented | |
| llList2CSV | Implemented | |
| llList2Float | Implemented | |
| llList2Integer | Implemented | |
| llList2Json | Implemented | JSON_ARRAY/OBJECT; string-number stays quoted; in-world validated |
| llList2Key | Implemented | |
| llList2List | Implemented | |
| llList2ListSlice | Implemented | In-world validated incl. inverted prefix+suffix |
| llList2ListStrided | Implemented | |
| llList2Rot | Implemented | |
| llList2String | Implemented | |
| llList2Vector | Implemented | |
| llListFindList | Implemented | |
| llListFindListNext | Implemented | |
| llListFindStrided | Implemented | |
| llListInsertList | Implemented | |
| llListRandomize | Implemented | |
| llListReplaceList | Implemented | |
| llListSort | Implemented | SL's exchange sort, reproduced exactly: unstable ascending, ties reversed descending, mixed types only partly ordered, NaN sorts first (measured 2026-12-13) |
| llListSortStrided | Implemented | Same exchange sort as llListSort, keyed by the stride index (the llListSort behaviour was measured; the strided key form was not measured separately) |
| llListStatistics | Implemented | |
| llListen | Implemented | The same four arguments again give the handle of the listen that is there |
| llListenControl | Implemented | |
| llListenRemove | Implemented | |
| llLoadURL | Stub | No-op; no avatar viewer (G20) |
| llLog | Implemented | |
| llLog10 | Implemented | |
| llLookAt | Stub | No-op; no dynamics (G18) |
| llLoopSound | Stub | No-op; sound not modeled (G4) |
| llLoopSoundMaster | Stub | No-op; sound not modeled (G4) |
| llLoopSoundSlave | Stub | No-op; sound not modeled (G4) |
| llMD5String | Implemented | md5(msg + ":" + nonce); in-world validated |
| llMakeExplosion | Stub | No-op (legacy); particles not modeled (G4) |
| llMakeFire | Stub | No-op (legacy); particles not modeled (G4) |
| llMakeFountain | Stub | No-op (legacy); particles not modeled (G4) |
| llMakeSmoke | Stub | No-op (legacy); particles not modeled (G4) |
| llManageEstateAccess | Stub | No-op; returns TRUE (G15) |
| llMapBeacon | Stub | No-op (G17) |
| llMapDestination | Stub | No-op (G17) |
| llMessageLinked | Implemented | Delivers link_message to target prims |
| llMinEventDelay | Stub | Stores the throttle; not enforced (G10) |
| llModPow | Implemented | Fully unsigned 32-bit per SL spec |
| llModifyLand | Stub | No-op; flat region (G14) |
| llMoveToTarget | Stub | No-op; no dynamics (G18) |
| llName2Key | Implemented | Resolves a legacy name to an agent key; NULL_KEY if absent (G8) |
| llNavigateTo | Implemented | Moves straight to the goal and reports path_update(PU_GOAL_REACHED) (G21) |
| llOffsetTexture | Implemented | Per-face texture offset (stored as data) |
| llOpenFloater | Stub | No-op; returns 0 (G17) |
| llOpenRemoteDataChannel | Stub | No-op; XML-RPC disabled (G20) |
| llOrd | Implemented | |
| llOverMyLand | Implemented | TRUE if the key's owner owns the parcel (G15) |
| llOwnerSay | Implemented | Outputs to stdout, at most 1024 bytes |
| llParcelMediaCommandList | Stub | No-op; parcel media not modeled (G3) |
| llParcelMediaQuery | Stub | Returns empty list; parcel media not modeled (G3) |
| llParseString2List | Implemented | |
| llParseStringKeepNulls | Implemented | |
| llParticleSystem | Stub | No-op; particles not modeled (G4) |
| llPassCollisions | Stub | No-op; collisions not modeled (G13) |
| llPassTouches | Partial | No-op for root prim; limited modeling |
| llPatrolPoints | Stub | No-op; no navmesh (G21) |
| llPlaySound | Stub | No-op; sound not modeled (G4) |
| llPlaySoundSlave | Stub | No-op; sound not modeled (G4) |
| llPointAt | Stub | No-op (deprecated) (G16) |
| llPow | Implemented | NaN for a NaN argument, and for a base of 1 or -1 with an infinite exponent; llPow(-0.0, y) is 0.0 for y > 0; in-world validated |
| llPreloadSound | Stub | No-op; sound not modeled (G4) |
| llPursue | Stub | No-op; no navmesh (G21) |
| llPushObject | Stub | No-op; no dynamics (G18) |
| llReadKeyValue | Implemented | Experience KV read via dataserver; "1
"+value or failure (G22) |
| llRefreshPrimURL | Stub | No-op (deprecated); media not modeled (G3) |
| llRegionSay | Implemented | No distance limit broadcast |
| llRegionSayTo | Implemented | Targeted delivery by UUID |
| llReleaseCamera | Stub | No-op (G16) |
| llReleaseControls | Stub | No-op (G16) |
| llReleaseURL | Implemented | Releases a granted URL (G20) |
| llRemoteDataReply | Stub | No-op; XML-RPC disabled (G20) |
| llRemoteDataSetRegion | Stub | No-op; XML-RPC disabled (G20) |
| llRemoteLoadScript | Stub | No-op (obsolete, always blocked in SL) (G7) |
| llRemoteLoadScriptPin | Implemented | Pin-checked script transfer; starts it when running.  The arriving script runs state_entry ONLY -- no on_rez, no changed for its own arrival -- but llGetStartParameter returns the sent value; scripts already in the target do get changed(CHANGED_INVENTORY).  The start parameter is stored on the delivered item (`startparam` in the world JSON), so a delivery with running=FALSE keeps it for a later start (D58).  A script already running under the same name is replaced: it is destroyed at once, mid-event if need be, with its queued events, timer and listens (D59).  Failures are on the sender's DEBUG_CHANNEL and a target key that names nobody is silent (G7, D54) |
| llRemoveFromLandBanList | Stub | Removes from the parcel ban list (G15) |
| llRemoveFromLandPassList | Stub | Removes from the parcel pass list (G15) |
| llRemoveInventory | Implemented | Removes item.  A script removed with it is destroyed on the spot, mid-handler or mid-llSleep, with its queue, timer and listens, and nobody gets changed(CHANGED_INVENTORY).  A script removing its OWN item runs on until its next llSleep or the end of its handler and never handles another event (D75: measured in live SL).  No changed(CHANGED_INVENTORY) for any item llRemoveInventory removes: measured again 2026-12-21 with a third script watching, for a script removing itself (2 runs), another script and a notecard; deleting an item by hand, which a script cannot do, does raise it |
| llRemoveVehicleFlags | Stub | No-op; vehicle dynamics deferred (G5) |
| llReplaceAgentEnvironment | Stub | Accepted no-op; returns TRUE (G14) |
| llReplaceEnvironment | Stub | Accepted no-op; returns TRUE (G14) |
| llReplaceSubString | Implemented | count 0/all, >0 left, <0 right; in-world validated |
| llRequestAgentData | Implemented | dataserver returns DATA_ONLINE/NAME/BORN/RATING/PAYINFO (G8) |
| llRequestDisplayName | Implemented | dataserver returns the agent display name (G8) |
| llRequestExperiencePermissions | Implemented | Headless auto-grant; fires experience_permissions (G22) |
| llRequestInventoryData | Implemented | dataserver returns ZERO_VECTOR for landmarks, else "" (G11) |
| llRequestPermissions | Implemented | Headless auto-grant to the owner; fires run_time_permissions (Category D).  Nothing is raised for an agent that is not there.  In SL the owner is asked for some permissions, here all are granted at once |
| llRequestSecureURL | Implemented | Grants an https in-process URL (G20) |
| llRequestSimulatorData | Implemented | dataserver returns sim pos/status/rating (G20) |
| llRequestURL | Implemented | Grants an in-process capability URL via http_request (G20) |
| llRequestUserKey | Implemented | dataserver returns the key for a username (G8) |
| llRequestUsername | Implemented | dataserver returns the agent username (G8) |
| llResetAnimationOverride | Implemented | Clears a per-agent state override (G16) |
| llResetLandBanList | Stub | Clears the parcel ban list (G15) |
| llResetLandPassList | Stub | Clears the parcel pass list (G15) |
| llResetOtherScript | Implemented | Resets a RUNNING script in the prim as llResetScript does (globals, timer, listens, queue, start parameter 0, state_entry in default), cutting a loop in progress short; a stopped script, or an item that arrived stopped, is left alone; naming the caller is llResetScript.  A script asleep in llSleep is woken at once, not at the end of its sleep, and restarts after one more library call (it runs straight-line statements and calls of functions that make no call first; a function that makes a call, the end of a loop iteration, a jump, a state change or a second llSleep restarts it sooner).  The reset takes effect when the caller's frame ends (its next llSleep or the end of its handler): what was queued for the target by then, from any sender, is dropped, including what the caller sent after the call in the same frame; later events arrive after the new state_entry, however late the target performs the reset (G7, D75, D77, D80) |
| llResetScript | Implemented | Re-fires state_entry on current state; the start parameter reads 0 afterwards (D58) |
| llResetTime | Implemented | Virtual-clock based |
| llReturnObjectsByID | Implemented | Removes the listed objects; returns the count (G7) |
| llReturnObjectsByOwner | Implemented | Removes objects owned by the key; returns the count (G7) |
| llRezAtRoot | Implemented | Same as llRezObject; placement semantics not distinguished (Category E) |
| llRezObject | Implemented | Rezzes an inventory object into the world, starts its scripts, fires object_rez + on_rez (Category E).  A script that was running when the object was taken (`embed`) resumes its saved run state instead of starting from the top; one that was stopped stays stopped (D78) |
| llRezObjectWithParams | Implemented | Parses REZ_POS/REZ_ROT/REZ_PARAM and rezzes; returns the rezzed key (G6) |
| llRot2Angle | Implemented | |
| llRot2Axis | Implemented | |
| llRot2Euler | Implemented | Bit-exact, including non-unit, zero and non-finite rotations; in-world validated |
| llRot2Fwd | Implemented | In-world validated |
| llRot2Left | Implemented | In-world validated |
| llRot2Up | Implemented | In-world validated |
| llRotBetween | Implemented | Axis and acos(dot) angle; dot beyond +-0.99999 gives the identity or the antiparallel turn; in-world validated, antiparallel branch included (D76) |
| llRotLookAt | Stub | No-op; no dynamics (G18) |
| llRotTarget | Implemented | Registers a rotation target; at_rot_target each tick (G18) |
| llRotTargetRemove | Implemented | Removes a rotation target (G18) |
| llRotateTexture | Implemented | Per-face texture rotation (stored as data); in-world validated |
| llRound | Implemented | |
| llSHA1String | Implemented | Lowercase 40-hex SHA-1 of UTF-8 bytes |
| llSHA256String | Implemented | Lowercase 64-hex; in-world validated |
| llSameGroup | Implemented | TRUE if the key shares the prim's active group (G17) |
| llSay | Implemented | 20m broadcast; channel 0 goes to stdout |
| llScaleByFactor | Implemented | Scales all prim sizes; 0 if out of [0.01,64] (G9) |
| llScaleTexture | Implemented | Per-face texture scale/repeats (stored as data) |
| llScriptDanger | Stub | Returns FALSE; scripts safe (G15) |
| llScriptProfiler | Stub | No-op |
| llSendRemoteData | Stub | No-op; XML-RPC disabled (G20) |
| llSensor | Implemented | One-shot sweep; fires sensor/no_sensor with detect context when the handler ends or sleeps.  A second one before that replaces it; a range or type of 0 is not answered (G13) |
| llSensorRemove | Implemented | Cancels the repeating sweep (G13) |
| llSensorRepeat | Implemented | Repeating sweep on the World clock, single-script mode included; one answer waits at a time (G13).  Survives a take and rez with its phase on the script's clock (D78) |
| llSetAgentEnvironment | Stub | Accepted no-op; returns TRUE (G14) |
| llSetAgentRot | Stub | No-op (G16) |
| llSetAlpha | Implemented | Per-face alpha, clamped 0..1 (stored as data) |
| llSetAngularVelocity | Implemented | Stores the angular velocity (G18) |
| llSetAnimationOverride | Implemented | Stores a per-agent state override (G16) |
| llSetBuoyancy | Partial | Stores buoyancy; no dynamics (G5) |
| llSetCameraAtOffset | Stub | No-op (G16) |
| llSetCameraEyeOffset | Stub | No-op (G16) |
| llSetCameraParams | Stub | No-op; no headless camera (G16) |
| llSetClickAction | Implemented | Stored as PRIM_CLICK_ACTION |
| llSetColor | Implemented | Per-face RGB (keeps alpha); in-world validated |
| llSetContentType | Stub | No-op; networking simulated (G20) |
| llSetDamage | Implemented | Stores the collision damage (G19) |
| llSetEnvironment | Stub | Accepted no-op; returns TRUE (G14) |
| llSetExperienceKey | Implemented | Sets the world experience key; returns XP_ERROR_NONE (G22) |
| llSetForce | Partial | Stores the force vector; no dynamics (G5) |
| llSetForceAndTorque | Stub | No-op; no dynamics (G18) |
| llSetGroundTexture | Stub | No-op; returns TRUE (G14) |
| llSetHoverHeight | Stub | No-op; no dynamics (G18) |
| llSetInventoryPermMask | Implemented | |
| llSetKeyframedMotion | Stub | No-op; no dynamics (G18) |
| llSetLinkAlpha | Implemented | Per-link per-face alpha; LINK_SET/ALL_OTHERS/ALL_CHILDREN |
| llSetLinkCamera | Stub | No-op (G16) |
| llSetLinkColor | Implemented | Per-link per-face RGB; LINK_SET/ALL_OTHERS/ALL_CHILDREN |
| llSetLinkGLTFOverrides | Stub | No-op; GLTF materials not modeled (G3) |
| llSetLinkMedia | Stub | Returns STATUS_OK; media not modeled (G3) |
| llSetLinkPrimitiveParams | Implemented | All documented PRIM_* codes; LINK_SET/ALL_OTHERS/ALL_CHILDREN |
| llSetLinkPrimitiveParamsFast | Implemented | Same as llSetLinkPrimitiveParams |
| llSetLinkRenderMaterial | Implemented | Per-link per-face render-material (stored as data) (G3) |
| llSetLinkSitFlags | Implemented | Stores sit flags for a link (G12) |
| llSetLinkTexture | Implemented | Per-link per-face texture; LINK_SET/ALL_OTHERS/ALL_CHILDREN |
| llSetLinkTextureAnim | Stub | No-op; texture animation not modeled (G3) |
| llSetLocalRot | Implemented | |
| llSetMemoryLimit | Partial | FALSE, and no change, for less than the script uses or more than 65536; the memory a script uses is only an estimate (G1) |
| llSetObjectDesc | Implemented | |
| llSetObjectName | Implemented | |
| llSetObjectPermMask | Implemented | Stores the object perm mask (G7) |
| llSetParcelForSale | Stub | No-op; returns 0 (G15) |
| llSetParcelMusicURL | Stub | Stores the parcel music URL (G15) |
| llSetPayPrice | Stub | No-op (G17) |
| llSetPhysicsMaterial | Implemented | Stores the values in the mask that are in range (G18) |
| llSetPos | Implemented | At most 10 m, and not below the ground |
| llSetPrimMediaParams | Stub | Returns STATUS_OK; media not modeled (G3) |
| llSetPrimURL | Stub | No-op (deprecated); media not modeled (G3) |
| llSetPrimitiveParams | Implemented | All documented PRIM_* codes.  A wrong type, an unknown code or a link that is not there ends the list, and values are held to the ranges SL holds them to (simulator/primparams.go); in-world validated 2026-12-22 |
| llSetRegionPos | Implemented | Moves the object within region bounds; 0 if out of range (G15) |
| llSetRemoteScriptAccessPin | Implemented | Stores the remote-load access pin (G7) |
| llSetRenderMaterial | Implemented | Stores per-face render-material name (G3) |
| llSetRot | Implemented | |
| llSetScale | Implemented | Held to 0.01 to 64; raises changed(CHANGED_SCALE) if the size differs |
| llSetScriptState | Implemented | Stops or resumes a running script in the prim; TRUE on an item that arrived stopped starts it from the top with the start parameter it carries (D75).  A script stopped when its object is taken stays stopped after the rez and, started again, runs from the top (D78) |
| llSetSitText | Implemented | Stores the sit pie-menu label (G12) |
| llSetSoundQueueing | Stub | No-op; sound not modeled (G4) |
| llSetSoundRadius | Stub | No-op; sound not modeled (G4) |
| llSetStatus | Implemented | Stores the status-flag bitmask; a new prim has STATUS_ROTATE_X, Y and Z on (G5) |
| llSetText | Implemented | Stores text/color/alpha; read back via PRIM_TEXT |
| llSetTexture | Implemented | Per-face texture: a UUID or the name of an item in the prim; anything else changes nothing and costs the script a second more |
| llSetTextureAnim | Stub | No-op; texture animation not modeled (G3) |
| llSetTimerEvent | Implemented | Fires timer events on the virtual clock (G10); works without a world.  One tick waits at a time, and 0 takes it out of the queue; the ticks keep to a grid (pending.go).  Survives a take and rez with its phase on the script's clock, which stands still in inventory (D78) |
| llSetTorque | Partial | Stores the torque vector; no dynamics (G5) |
| llSetTouchText | Implemented | Stores the touch pie-menu label (G12) |
| llSetVehicleFlags | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVehicleFloatParam | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVehicleRotationParam | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVehicleType | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVehicleVectorParam | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVelocity | Implemented | Stores the velocity (G18) |
| llShout | Implemented | 100m broadcast; channel 0 goes to stdout |
| llSignRSA | Implemented | PKCS#1 v1.5 base64 sig; key passed in PEM; in-world validated |
| llSin | Implemented | As the x87 fsin instruction computes it, which SL uses: exact below 1e8, then drifting from the true value, and from 2^63 the argument itself (llSin(1e20) is 1e20).  elslc does not fold it for 1e8 or more.  In-world validated; llSin(-0.0) is 0.0 |
| llSitOnLink | Implemented | Seats a present avatar on a link; TRUE on success (G12) |
| llSitTarget | Implemented | Stores the prim's sit target (G12) |
| llSleep | Implemented | Advances the virtual clock (real sleep in async world mode); in single-script mode to a whole frame of 1/45 s, as in SL.  A sleep in progress when the object is taken (`embed`) goes on after each rez for what was left of it, before on_rez (D81) |
| llSound | Stub | No-op (deprecated); sound not modeled (G4) |
| llSoundPreload | Stub | No-op (deprecated); sound not modeled (G4) |
| llSqrt | Implemented | |
| llStartAnimation | Implemented | Adds to the PERMISSION_TRIGGER_ANIMATION agent's anim set (G16) |
| llStartObjectAnimation | Implemented | Adds to the prim's object-animation set (G16) |
| llStopAnimation | Implemented | Removes from the agent's anim set (G16) |
| llStopHover | Stub | No-op (G18) |
| llStopLookAt | Stub | No-op (G18) |
| llStopMoveToTarget | Stub | No-op (G18) |
| llStopObjectAnimation | Implemented | Removes from the prim's object-animation set (G16) |
| llStopPointAt | Stub | No-op (deprecated) (G16) |
| llStopSound | Stub | No-op; sound not modeled (G4) |
| llStringLength | Implemented | |
| llStringToBase64 | Implemented | |
| llStringTrim | Implemented | |
| llSubStringIndex | Implemented | |
| llTakeCamera | Stub | No-op (G16) |
| llTakeControls | Stub | No-op; no control input source (G16) |
| llTan | Implemented | As the x87 fptan instruction computes it, which SL uses: exact below 1e8, then drifting from the true value, and from 2^63 the argument itself (llSin(1e20) is 1e20).  elslc does not fold it for 1e8 or more.  In-world validated; every size |
| llTarget | Implemented | Registers a position target; at_target fired each clock tick (G18) |
| llTargetOmega | Implemented | Stores PRIM_OMEGA [axis, spinrate, gain]; in-world validated |
| llTargetRemove | Implemented | Removes a position target (G18) |
| llTargetedEmail | Stub | No-op; estate email not modeled (G20) |
| llTeleportAgent | Implemented | Moves the PERMISSION_TELEPORT agent to the target (G17) |
| llTeleportAgentGlobalCoords | Implemented | Moves the agent to the local target (G17) |
| llTeleportAgentHome | Stub | No-op (G17) |
| llTextBox | Implemented | Registers a pending text box; a driver reply arrives as a listen on the channel (Category H) |
| llToLower | Implemented | |
| llToUpper | Implemented | |
| llTransferLindenDollars | Stub | Fires transaction_result with failure; no economy (G17) |
| llTransferOwnership | Stub | No-op; returns TRUE (G17) |
| llTriggerSound | Stub | No-op; sound not modeled (G4) |
| llTriggerSoundLimited | Stub | No-op; sound not modeled (G4) |
| llUnSit | Implemented | Stands the avatar up off this object (G12) |
| llUnescapeURL | Implemented | Decodes %XX (case-insensitive), '+' kept literal; stops at a NUL; invalid UTF-8 becomes '?' per byte, but NO control scrub (unlike llBase64ToString); in-world fuzzed |
| llUpdateCharacter | Stub | No-op; no navmesh (G21) |
| llUpdateKeyValue | Implemented | Experience KV update/create (checked compare) via dataserver (G22) |
| llVecDist | Implemented | |
| llVecMag | Implemented | |
| llVecNorm | Implemented | |
| llVerifyRSA | Implemented | PKCS#1 v1.5 verify; key passed in PEM; in-world validated |
| llVolumeDetect | Stub | No-op; collisions not modeled (G13) |
| llWanderWithin | Stub | No-op; no navmesh (G21) |
| llWater | Implemented | Configured water height (G14) |
| llWhisper | Implemented | 10m broadcast; channel 0 goes to stdout |
| llWind | Implemented | <0,0,0>; no wind modeled (G14) |
| llWorldPosToHUD | Stub | ZERO_VECTOR (G16) |
| llXorBase64 | Implemented | Cyclic-key XOR of base64 bytes |
| llXorBase64Strings | Implemented | Deprecated 6-bit base64-SYMBOL XOR (cyclic key, '=' passes through); in-world validated |
| llXorBase64StringsCorrect | Implemented | Cyclic byte XOR with the key truncated at its first NUL byte; in-world validated |
| llsRGB2Linear | Implemented | Inverse sRGB per component; in-world validated |

## Simulator-only functions

These are elslsim extensions, not LSL: elslsim registers them with the parser
(AddSimFunctions), so plain elslc and real SL reject scripts that call
them undeclared.  A script that must also compile under plain elslc can
declare them as bodyless prototypes -- elslc accepts the declaration and
drops it from the output, and under elslsim the calls still resolve to the
real builtins (a prototype never shadows a builtin):

    simSetTime(string timestamp);
    simAutoAdvance(float delta);

They exist to make time-dependent scripts deterministically testable
(see clock.go).

| Function | Signature | Comments |
|---|---|---|
| simSetTime | simSetTime(string timestamp) | Set the simulated wall clock, e.g. "2026-12-31T23:59:55.000000Z" (also accepts "YYYY-MM-DD HH:MM:SS" and "YYYY-MM-DD").  Pending timers keep their remaining time |
| simAutoAdvance | simAutoAdvance(float delta) | Advance the virtual clock delta seconds after every dispatched event; 0 disables.  With an armed timer this sustains a timer-event chain in a synchronous run |
