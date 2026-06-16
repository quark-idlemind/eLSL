# LSL Functions - lslsim Implementation Status

Status values:
- **Implemented** - works correctly (or close enough for optimizer testing)
- **Partial** - present but with significant limitations
- **Stub** - registered; returns a trivial/fixed/zero value or no-ops
- **Missing** - not registered; prints "[sim] unimplemented: NAME" and returns zero

| Function | Status | Comments |
|---|---|---|
| llAbs | Implemented | |
| llAcos | Implemented | |
| llAddToLandBanList | Missing | No parcel/land system |
| llAddToLandPassList | Missing | No parcel/land system |
| llAdjustDamage | Missing | No damage system |
| llAdjustSoundVolume | Stub | No-op; sound not modeled (G4) |
| llAgentInExperience | Missing | No experience system |
| llAllowInventoryDrop | Implemented | Stores the allow-drop flag (G7) |
| llAngleBetween | Implemented | |
| llApplyImpulse | Missing | No physics |
| llApplyRotationalImpulse | Missing | No physics |
| llAsin | Implemented | |
| llAtan2 | Implemented | |
| llAttachToAvatar | Implemented | Attaches to the PERMISSION_ATTACH grantor at the given point (Category F) |
| llAttachToAvatarTemp | Implemented | Same as llAttachToAvatar (no temp/persistent distinction) (Category F) |
| llAvatarOnLinkSitTarget | Implemented | The avatar seated on a link, or NULL_KEY (G12) |
| llAvatarOnSitTarget | Implemented | The avatar seated on this prim, or NULL_KEY (G12) |
| llAxes2Rot | Implemented | |
| llAxisAngle2Rot | Implemented | In-world validated |
| llBase64ToInteger | Implemented | Big-endian signed; 0 if >8 chars; in-world validated |
| llBase64ToString | Implemented | |
| llBreakAllLinks | Implemented | Delinks all children to own objects; PERMISSION_CHANGE_LINKS-gated; fires changed(CHANGED_LINK) (Category C) |
| llBreakLink | Implemented | Delinks one prim to its own object (root promotes next); gated; fires changed(CHANGED_LINK) (Category C) |
| llCSV2List | Implemented | |
| llCastRay | Missing | No physics/raycasting |
| llCeil | Implemented | |
| llChar | Implemented | |
| llClearCameraParams | Missing | No camera system |
| llClearExperience | Missing | No experience system |
| llClearExperiencePermissions | Missing | No experience system |
| llClearLinkMedia | Stub | Returns STATUS_OK; media not modeled (G3) |
| llClearPrimMedia | Stub | Returns STATUS_OK; media not modeled (G3) |
| llCloseRemoteDataChannel | Missing | No XML-RPC |
| llCloud | Missing | No environment simulation |
| llCollisionFilter | Stub | No-op; collisions not modeled (G13) |
| llCollisionSound | Stub | No-op; collisions not modeled (G13) |
| llCollisionSprite | Stub | No-op; collisions not modeled (G13) |
| llComputeHash | Implemented | md5/md5_sha1/sha1/sha224/sha256/sha384/sha512 hex; in-world validated |
| llCos | Implemented | |
| llCreateCharacter | Missing | No pathfinding/character system |
| llCreateKeyValue | Missing | No experience key-value store |
| llCreateLink | Implemented | Merges the target object into the linkset (parent selects root); gated; fires changed(CHANGED_LINK) (Category C) |
| llDamage | Missing | No damage system |
| llDataSizeKeyValue | Missing | No experience key-value store |
| llDeleteCharacter | Missing | No pathfinding/character system |
| llDeleteKeyValue | Missing | No experience key-value store |
| llDeleteSubList | Implemented | |
| llDeleteSubString | Implemented | |
| llDerezObject | Implemented | Removes the target object and stops its scripts (G6) |
| llDetachFromAvatar | Implemented | Clears the attachment relation, gated by PERMISSION_ATTACH (Category F) |
| llDetectedDamage | Missing | No damage system |
| llDetectedGrab | Implemented | Reads the event detection context (Category G); <0,0,0> if unset |
| llDetectedGroup | Implemented | Reads the event detection context (Category G); NULL_KEY if unset |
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
| llDie | Implemented | Removes the object from the world and stops its scripts (Category E) |
| llDumpList2String | Implemented | |
| llEdgeOfWorld | Missing | No world boundary simulation |
| llEjectFromLand | Missing | No parcel system |
| llEmail | Missing | No email system |
| llEscapeURL | Implemented | Percent-encodes all but [A-Za-z0-9], UTF-8; in-world validated |
| llEuler2Rot | Implemented | |
| llEvade | Missing | No pathfinding system |
| llExecCharacterCmd | Missing | No pathfinding system |
| llFabs | Implemented | |
| llFindNotecardTextCount | Implemented | dataserver returns the substring-match line count; not in-world validated (G11) |
| llFindNotecardTextSync | Implemented | Returns matching line numbers (substring); not in-world validated (G11) |
| llFleeFrom | Missing | No pathfinding system |
| llFloor | Implemented | |
| llForceMouselook | Missing | No camera system |
| llFrand | Implemented | |
| llGenerateKey | Implemented | |
| llGetAccel | Missing | No physics |
| llGetAgentInfo | Implemented | AGENT_ATTACHMENTS/AGENT_SCRIPTED from worn objects; 0 for non-agents (Category F) |
| llGetAgentLanguage | Implemented | Agent language (default "en"); "" for non-agents (G8) |
| llGetAgentList | Implemented | Returns all registered agent keys (G8) |
| llGetAgentSize | Implemented | Agent bounding box; ZERO_VECTOR if not a present avatar (Category F) |
| llGetAlpha | Implemented | Per-face alpha; ALL_SIDES returns the SUM (SL quirk); in-world validated |
| llGetAndResetTime | Implemented | |
| llGetAnimation | Missing | No avatar animation system |
| llGetAnimationList | Missing | No avatar animation system |
| llGetAnimationOverride | Missing | No avatar animation system |
| llGetAttached | Implemented | ATTACH_* point of this object, or 0 if in-world (Category F) |
| llGetAttachedList | Implemented | Keys of objects attached to the avatar (G8) |
| llGetAttachedListFiltered | Implemented | Same as llGetAttachedList (filters ignored) (G8) |
| llGetBoundingBox | Implemented | [-size/2, +size/2] of the prim/agent (G9) |
| llGetCameraAspect | Missing | No camera system |
| llGetCameraFOV | Missing | No camera system |
| llGetCameraPos | Missing | No camera system |
| llGetCameraRot | Missing | No camera system |
| llGetCenterOfMass | Missing | No physics |
| llGetClosestNavPoint | Missing | No pathfinding system |
| llGetColor | Implemented | Per-face color; ALL_SIDES returns the average; in-world validated |
| llGetCreator | Implemented | Returns PrimBase.Creator |
| llGetDate | Implemented | Returns real UTC date |
| llGetDayLength | Missing | No environment simulation |
| llGetDayOffset | Missing | No environment simulation |
| llGetDisplayName | Implemented | Agent display name; "" for non-agents (Category F) |
| llGetEnergy | Missing | No physics |
| llGetEnv | Missing | No environment query system |
| llGetEnvironment | Missing | No environment system |
| llGetExperienceDetails | Missing | No experience system |
| llGetExperienceErrorMessage | Missing | No experience system |
| llGetExperienceList | Missing | No experience system |
| llGetForce | Partial | Returns the stored force vector (G5) |
| llGetFreeMemory | Partial | memLimit - fixed used estimate; no real allocation (G1) |
| llGetFreeURLs | Missing | No URL system |
| llGetGMTclock | Implemented | Seconds since UTC midnight (G2) |
| llGetGeometricCenter | Implemented | Mean child offset relative to root (G9) |
| llGetHTTPHeader | Missing | No HTTP server |
| llGetHealth | Missing | No damage/health system |
| llGetInventoryAcquireTime | Implemented | |
| llGetInventoryCreator | Implemented | |
| llGetInventoryDesc | Implemented | |
| llGetInventoryKey | Implemented | |
| llGetInventoryName | Implemented | |
| llGetInventoryNumber | Implemented | |
| llGetInventoryPermMask | Implemented | |
| llGetInventoryType | Implemented | |
| llGetKey | Implemented | Returns prim UUID |
| llGetLandOwnerAt | Missing | No parcel system |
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
| llGetMass | Missing | No physics |
| llGetMassMKS | Missing | No physics |
| llGetMaxScaleFactor | Implemented | 64m / largest dimension (G9) |
| llGetMemoryLimit | Partial | Returns the script's memory limit, default 65536 (G1) |
| llGetMinScaleFactor | Implemented | 0.01m / smallest dimension (G9) |
| llGetMoonDirection | Missing | No environment simulation |
| llGetMoonRotation | Missing | No environment simulation |
| llGetNextEmail | Missing | No email system |
| llGetNotecardLine | Implemented | dataserver returns the line text, or EOF past the end (G11) |
| llGetNotecardLineSync | Implemented | Returns the line synchronously, or EOF (G11) |
| llGetNumberOfNotecardLines | Implemented | dataserver returns the line count (G11) |
| llGetNumberOfPrims | Implemented | |
| llGetNumberOfSides | Implemented | Base count + 1 hollow + 2 path-cut for box/cylinder/prism; round prims = base |
| llGetObjectAnimationNames | Missing | No object animation system |
| llGetObjectDesc | Implemented | |
| llGetObjectDetails | Implemented | Resolves a prim or an avatar (Category F); common OBJECT_* codes, others 0 |
| llGetObjectLinkKey | Implemented | Key of the link-th prim in a resolved object (G7) |
| llGetObjectMass | Missing | No physics |
| llGetObjectName | Implemented | |
| llGetObjectPermMask | Implemented | Object perm mask; default full owner (G7) |
| llGetObjectPrimCount | Implemented | Prim count of the resolved object; 0 for avatars/unknown (G7) |
| llGetOmega | Missing | No physics |
| llGetOwner | Implemented | Returns prim owner UUID |
| llGetOwnerKey | Implemented | Resolves a key to its object owner / the avatar itself (Category F) |
| llGetParcelDetails | Missing | No parcel system |
| llGetParcelFlags | Missing | No parcel system |
| llGetParcelMaxPrims | Missing | No parcel system |
| llGetParcelMusicURL | Missing | No parcel system |
| llGetParcelPrimCount | Missing | No parcel system |
| llGetParcelPrimOwners | Missing | No parcel system |
| llGetPermissions | Implemented | Returns the granted mask (Category D) |
| llGetPermissionsKey | Implemented | Returns the agent permissions are held for, else NULL_KEY (Category D) |
| llGetPhysicsMaterial | Missing | No physics |
| llGetPos | Implemented | |
| llGetPrimMediaParams | Stub | Returns empty list; media not modeled (G3) |
| llGetPrimitiveParams | Implemented | All documented PRIM_* codes; unset codes return SL defaults; PRIM_PROJECTOR is write-only |
| llGetRegionAgentCount | Implemented | Counts registered agents (G2) |
| llGetRegionCorner | Implemented | From RegionInfo (configurable global corner) (G2) |
| llGetRegionDayLength | Missing | No environment simulation |
| llGetRegionDayOffset | Missing | No environment simulation |
| llGetRegionFPS | Implemented | From RegionInfo (default 45.0) (G2) |
| llGetRegionFlags | Implemented | From RegionInfo (default 0) (G2) |
| llGetRegionMoonDirection | Missing | No environment simulation |
| llGetRegionMoonRotation | Missing | No environment simulation |
| llGetRegionName | Implemented | From configurable RegionInfo (default "Simulator") (G2) |
| llGetRegionSunDirection | Missing | No environment simulation |
| llGetRegionSunRotation | Missing | No environment simulation |
| llGetRegionTimeDilation | Implemented | From RegionInfo (default 1.0) (G2) |
| llGetRegionTimeOfDay | Missing | No environment simulation |
| llGetRenderMaterial | Implemented | Per-face render-material name (stored as data) (G3) |
| llGetRootPosition | Implemented | |
| llGetRootRotation | Implemented | |
| llGetRot | Implemented | |
| llGetSPMaxMemory | Partial | Fixed estimate; no real allocation (G1) |
| llGetScale | Implemented | |
| llGetScriptName | Implemented | |
| llGetScriptState | Stub | Always returns 1 (running) |
| llGetSimStats | Stub | Returns 0; no region statistics modeled (G2) |
| llGetSimulatorHostname | Implemented | From RegionInfo (default "localhost") (G2) |
| llGetStartParameter | Implemented | Returns the on_rez/llRezObject start parameter (G6) |
| llGetStartString | Stub | Returns "" (deprecated) (G6) |
| llGetStaticPath | Missing | No pathfinding system |
| llGetStatus | Implemented | Reads a stored status flag (G5) |
| llGetSubString | Implemented | |
| llGetSunDirection | Missing | No environment simulation |
| llGetSunRotation | Missing | No environment simulation |
| llGetTexture | Implemented | Per-face texture (stored as data) |
| llGetTextureOffset | Implemented | Per-face texture offset (stored as data) |
| llGetTextureRot | Implemented | Per-face texture rotation (set by llRotateTexture) (G3) |
| llGetTextureScale | Implemented | Per-face texture scale/repeats (stored as data) |
| llGetTime | Implemented | |
| llGetTimeOfDay | Missing | No environment simulation |
| llGetTimestamp | Implemented | |
| llGetTorque | Partial | Returns the stored torque vector (G5) |
| llGetUnixTime | Implemented | |
| llGetUsedMemory | Partial | Fixed estimate; no real allocation (G1) |
| llGetUsername | Implemented | Agent login username; "" for non-agents (Category F) |
| llGetVel | Missing | No physics |
| llGetVisualParams | Missing | No avatar appearance system |
| llGetWallclock | Implemented | Returns real wall clock time |
| llGiveAgentInventory | Implemented | Moves items into the agent's inventory (G8) |
| llGiveInventory | Implemented | Moves a copy into the target prim (scripts arrive disabled); fires changed(CHANGED_INVENTORY) (Category E) |
| llGiveInventoryList | Implemented | Moves each item into the target prim; one changed(CHANGED_INVENTORY) (Category E) |
| llGiveMoney | Missing | No economy system |
| llGodLikeRezObject | Stub | No-op; needs an asset store (G6) |
| llGround | Missing | No terrain system |
| llGroundContour | Missing | No terrain system |
| llGroundNormal | Missing | No terrain system |
| llGroundRepel | Missing | No physics/terrain |
| llGroundSlope | Missing | No terrain system |
| llHMAC | Implemented | base64 HMAC; in-world validated |
| llHTTPRequest | Stub | Logs URL to output; returns null key; http_response never fires |
| llHTTPResponse | Missing | No HTTP server |
| llHash | Implemented | SDBM over code points; in-world validated |
| llInsertString | Implemented | |
| llInstantMessage | Partial | Logs message to output; not delivered to avatar |
| llIntegerToBase64 | Implemented | Big-endian 4 bytes; in-world validated |
| llIsFriend | Missing | No social/friend system |
| llIsLinkGLTFMaterial | Stub | Returns FALSE; GLTF materials not modeled (G3) |
| llJson2List | Implemented | Typed numbers, nested->JSON string, true/false/null->JSON_* consts; in-world validated |
| llJsonGetValue | Implemented | |
| llJsonSetValue | Implemented | |
| llJsonValueType | Implemented | |
| llKey2Name | Implemented | Name of the prim or avatar with the key; "" if absent (Category F) |
| llKeyCountKeyValue | Missing | No experience key-value store |
| llKeysKeyValue | Missing | No experience key-value store |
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
| llListSort | Implemented | |
| llListSortStrided | Implemented | Stable within-class sort (SL is unstable); homogeneous-key case exact |
| llListStatistics | Implemented | |
| llListen | Implemented | |
| llListenControl | Implemented | |
| llListenRemove | Implemented | |
| llLoadURL | Missing | No browser/URL system |
| llLog | Implemented | |
| llLog10 | Implemented | |
| llLookAt | Missing | No physics/animation |
| llLoopSound | Stub | No-op; sound not modeled (G4) |
| llLoopSoundMaster | Stub | No-op; sound not modeled (G4) |
| llLoopSoundSlave | Stub | No-op; sound not modeled (G4) |
| llMD5String | Implemented | md5(msg + ":" + nonce); in-world validated |
| llMakeExplosion | Stub | No-op (legacy); particles not modeled (G4) |
| llMakeFire | Stub | No-op (legacy); particles not modeled (G4) |
| llMakeFountain | Stub | No-op (legacy); particles not modeled (G4) |
| llMakeSmoke | Stub | No-op (legacy); particles not modeled (G4) |
| llManageEstateAccess | Missing | No estate system |
| llMapBeacon | Missing | No map system |
| llMapDestination | Missing | No map system |
| llMessageLinked | Implemented | Delivers link_message to target prims |
| llMinEventDelay | Stub | Stores the throttle; not enforced (G10) |
| llModPow | Implemented | Fully unsigned 32-bit per SL spec |
| llModifyLand | Missing | No terrain system |
| llMoveToTarget | Missing | No physics |
| llName2Key | Implemented | Resolves a legacy name to an agent key; NULL_KEY if absent (G8) |
| llNavigateTo | Missing | No pathfinding system |
| llOffsetTexture | Implemented | Per-face texture offset (stored as data) |
| llOpenFloater | Missing | No UI system |
| llOpenRemoteDataChannel | Missing | No XML-RPC |
| llOrd | Implemented | |
| llOverMyLand | Missing | No parcel system |
| llOwnerSay | Implemented | Outputs to stdout |
| llParcelMediaCommandList | Stub | No-op; parcel media not modeled (G3) |
| llParcelMediaQuery | Stub | Returns empty list; parcel media not modeled (G3) |
| llParseString2List | Implemented | |
| llParseStringKeepNulls | Implemented | |
| llParticleSystem | Stub | No-op; particles not modeled (G4) |
| llPassCollisions | Stub | No-op; collisions not modeled (G13) |
| llPassTouches | Partial | No-op for root prim; limited modeling |
| llPatrolPoints | Missing | No pathfinding system |
| llPlaySound | Stub | No-op; sound not modeled (G4) |
| llPlaySoundSlave | Stub | No-op; sound not modeled (G4) |
| llPointAt | Missing | No avatar animation system |
| llPow | Implemented | |
| llPreloadSound | Stub | No-op; sound not modeled (G4) |
| llPursue | Missing | No pathfinding system |
| llPushObject | Missing | No physics |
| llReadKeyValue | Missing | No experience key-value store |
| llRefreshPrimURL | Stub | No-op (deprecated); media not modeled (G3) |
| llRegionSay | Implemented | No distance limit broadcast |
| llRegionSayTo | Implemented | Targeted delivery by UUID |
| llReleaseCamera | Missing | No camera system |
| llReleaseControls | Missing | No control system |
| llReleaseURL | Missing | No URL system |
| llRemoteDataReply | Missing | No XML-RPC |
| llRemoteDataSetRegion | Missing | No XML-RPC |
| llRemoteLoadScript | Stub | No-op (obsolete, always blocked in SL) (G7) |
| llRemoteLoadScriptPin | Implemented | Pin-checked script transfer; starts it when running (G7) |
| llRemoveFromLandBanList | Missing | No parcel system |
| llRemoveFromLandPassList | Missing | No parcel system |
| llRemoveInventory | Implemented | Removes item; stops script if self-removed |
| llRemoveVehicleFlags | Stub | No-op; vehicle dynamics deferred (G5) |
| llReplaceAgentEnvironment | Missing | No environment system |
| llReplaceEnvironment | Missing | No environment system |
| llReplaceSubString | Implemented | count 0/all, >0 left, <0 right; in-world validated |
| llRequestAgentData | Implemented | dataserver returns DATA_ONLINE/NAME/BORN/RATING/PAYINFO (G8) |
| llRequestDisplayName | Implemented | dataserver returns the agent display name (G8) |
| llRequestExperiencePermissions | Missing | No experience system |
| llRequestInventoryData | Implemented | dataserver returns ZERO_VECTOR for landmarks, else "" (G11) |
| llRequestPermissions | Implemented | Headless auto-grant to the owner; fires run_time_permissions (Category D) |
| llRequestSecureURL | Missing | No URL system |
| llRequestSimulatorData | Missing | No region data system |
| llRequestURL | Missing | No URL system |
| llRequestUserKey | Implemented | dataserver returns the key for a username (G8) |
| llRequestUsername | Implemented | dataserver returns the agent username (G8) |
| llResetAnimationOverride | Missing | No avatar animation system |
| llResetLandBanList | Missing | No parcel system |
| llResetLandPassList | Missing | No parcel system |
| llResetOtherScript | Implemented | Re-runs state_entry on another script in the prim (G7) |
| llResetScript | Implemented | Re-fires state_entry on current state |
| llResetTime | Implemented | |
| llReturnObjectsByID | Implemented | Removes the listed objects; returns the count (G7) |
| llReturnObjectsByOwner | Implemented | Removes objects owned by the key; returns the count (G7) |
| llRezAtRoot | Implemented | Same as llRezObject; placement semantics not distinguished (Category E) |
| llRezObject | Implemented | Rezzes an inventory object into the world, starts its scripts, fires object_rez + on_rez (Category E) |
| llRezObjectWithParams | Implemented | Parses REZ_POS/REZ_ROT/REZ_PARAM and rezzes; returns the rezzed key (G6) |
| llRot2Angle | Implemented | |
| llRot2Axis | Implemented | |
| llRot2Euler | Implemented | |
| llRot2Fwd | Implemented | In-world validated |
| llRot2Left | Implemented | In-world validated |
| llRot2Up | Implemented | In-world validated |
| llRotBetween | Implemented | Shortest-arc; antiparallel matches SL; in-world validated |
| llRotLookAt | Missing | No physics/animation |
| llRotTarget | Missing | No rotation target system |
| llRotTargetRemove | Missing | No rotation target system |
| llRotateTexture | Implemented | Per-face texture rotation (stored as data); in-world validated |
| llRound | Implemented | |
| llSHA1String | Implemented | Lowercase 40-hex SHA-1 of UTF-8 bytes |
| llSHA256String | Implemented | Lowercase 64-hex; in-world validated |
| llSameGroup | Missing | No group system |
| llSay | Implemented | 20m broadcast; channel 0 goes to stdout |
| llScaleByFactor | Implemented | Scales all prim sizes; 0 if out of [0.01,64] (G9) |
| llScaleTexture | Implemented | Per-face texture scale/repeats (stored as data) |
| llScriptDanger | Missing | No parcel system |
| llScriptProfiler | Stub | No-op |
| llSendRemoteData | Missing | No XML-RPC |
| llSensor | Implemented | One-shot sweep; fires sensor/no_sensor with detect context (G13) |
| llSensorRemove | Implemented | Cancels the repeating sweep (G13) |
| llSensorRepeat | Implemented | Repeating sweep on the World clock (G13) |
| llSetAgentEnvironment | Missing | No environment system |
| llSetAgentRot | Missing | No avatar system |
| llSetAlpha | Implemented | Per-face alpha, clamped 0..1 (stored as data) |
| llSetAngularVelocity | Missing | No physics |
| llSetAnimationOverride | Missing | No avatar animation system |
| llSetBuoyancy | Partial | Stores buoyancy; no dynamics (G5) |
| llSetCameraAtOffset | Missing | No camera system |
| llSetCameraEyeOffset | Missing | No camera system |
| llSetCameraParams | Missing | No camera system |
| llSetClickAction | Implemented | Stored as PRIM_CLICK_ACTION |
| llSetColor | Implemented | Per-face RGB (keeps alpha); in-world validated |
| llSetContentType | Missing | No URL/HTTP system |
| llSetDamage | Missing | No damage system |
| llSetEnvironment | Missing | No environment system |
| llSetExperienceKey | Missing | No experience system |
| llSetForce | Partial | Stores the force vector; no dynamics (G5) |
| llSetForceAndTorque | Missing | No physics |
| llSetGroundTexture | Missing | No terrain system |
| llSetHoverHeight | Missing | No physics |
| llSetInventoryPermMask | Implemented | |
| llSetKeyframedMotion | Missing | No keyframed motion system |
| llSetLinkAlpha | Implemented | Per-link per-face alpha; LINK_SET/ALL_OTHERS/ALL_CHILDREN |
| llSetLinkCamera | Missing | No camera system |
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
| llSetMemoryLimit | Partial | Lowers the tracked limit (Mono only); TRUE on success (G1) |
| llSetObjectDesc | Implemented | |
| llSetObjectName | Implemented | |
| llSetObjectPermMask | Implemented | Stores the object perm mask (G7) |
| llSetParcelForSale | Missing | No parcel system |
| llSetParcelMusicURL | Missing | No parcel system |
| llSetPayPrice | Missing | No economy system |
| llSetPhysicsMaterial | Missing | No physics |
| llSetPos | Implemented | |
| llSetPrimMediaParams | Stub | Returns STATUS_OK; media not modeled (G3) |
| llSetPrimURL | Stub | No-op (deprecated); media not modeled (G3) |
| llSetPrimitiveParams | Implemented | All documented PRIM_* codes stored; pos/size/rot/type/name/desc/text/texture/color map to real prim state, the rest are generic store/retrieve |
| llSetRegionPos | Missing | No region positioning |
| llSetRemoteScriptAccessPin | Implemented | Stores the remote-load access pin (G7) |
| llSetRenderMaterial | Implemented | Stores per-face render-material name (G3) |
| llSetRot | Implemented | |
| llSetScale | Implemented | |
| llSetScriptState | Stub | No-op |
| llSetSitText | Implemented | Stores the sit pie-menu label (G12) |
| llSetSoundQueueing | Stub | No-op; sound not modeled (G4) |
| llSetSoundRadius | Stub | No-op; sound not modeled (G4) |
| llSetStatus | Implemented | Stores the status-flag bitmask (G5) |
| llSetText | Implemented | Stores text/color/alpha; read back via PRIM_TEXT |
| llSetTexture | Implemented | Per-face texture UUID (stored as data) |
| llSetTextureAnim | Stub | No-op; texture animation not modeled (G3) |
| llSetTimerEvent | Implemented | Fires timer events on the World clock (G10) |
| llSetTorque | Partial | Stores the torque vector; no dynamics (G5) |
| llSetTouchText | Implemented | Stores the touch pie-menu label (G12) |
| llSetVehicleFlags | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVehicleFloatParam | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVehicleRotationParam | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVehicleType | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVehicleVectorParam | Stub | No-op; vehicle dynamics deferred (G5) |
| llSetVelocity | Missing | No physics |
| llShout | Implemented | 100m broadcast; channel 0 goes to stdout |
| llSignRSA | Implemented | PKCS#1 v1.5 base64 sig; key passed in PEM; in-world validated |
| llSin | Implemented | |
| llSitOnLink | Implemented | Seats a present avatar on a link; TRUE on success (G12) |
| llSitTarget | Implemented | Stores the prim's sit target (G12) |
| llSleep | Stub | No-op; deliberately skipped in simulation |
| llSound | Stub | No-op (deprecated); sound not modeled (G4) |
| llSoundPreload | Stub | No-op (deprecated); sound not modeled (G4) |
| llSqrt | Implemented | |
| llStartAnimation | Missing | No avatar animation system |
| llStartObjectAnimation | Missing | No object animation system |
| llStopAnimation | Missing | No avatar animation system |
| llStopHover | Missing | No physics |
| llStopLookAt | Missing | No avatar animation system |
| llStopMoveToTarget | Missing | No physics |
| llStopObjectAnimation | Missing | No object animation system |
| llStopPointAt | Missing | No avatar animation system |
| llStopSound | Stub | No-op; sound not modeled (G4) |
| llStringLength | Implemented | |
| llStringToBase64 | Implemented | |
| llStringTrim | Implemented | |
| llSubStringIndex | Implemented | |
| llTakeCamera | Missing | No camera system |
| llTakeControls | Missing | No control system |
| llTan | Implemented | |
| llTarget | Missing | No position target system |
| llTargetOmega | Implemented | Stores PRIM_OMEGA [axis, spinrate, gain]; in-world validated |
| llTargetRemove | Missing | No position target system |
| llTargetedEmail | Missing | No email system |
| llTeleportAgent | Missing | No teleport system |
| llTeleportAgentGlobalCoords | Missing | No teleport system |
| llTeleportAgentHome | Missing | No teleport system |
| llTextBox | Implemented | Registers a pending text box; a driver reply arrives as a listen on the channel (Category H) |
| llToLower | Implemented | |
| llToUpper | Implemented | |
| llTransferLindenDollars | Missing | No economy system |
| llTransferOwnership | Missing | No ownership system |
| llTriggerSound | Stub | No-op; sound not modeled (G4) |
| llTriggerSoundLimited | Stub | No-op; sound not modeled (G4) |
| llUnSit | Implemented | Stands the avatar up off this object (G12) |
| llUnescapeURL | Implemented | Decodes %XX (case-insensitive), '+' kept literal; in-world validated |
| llUpdateCharacter | Missing | No pathfinding system |
| llUpdateKeyValue | Missing | No experience key-value store |
| llVecDist | Implemented | |
| llVecMag | Implemented | |
| llVecNorm | Implemented | |
| llVerifyRSA | Implemented | PKCS#1 v1.5 verify; key passed in PEM; in-world validated |
| llVolumeDetect | Stub | No-op; collisions not modeled (G13) |
| llWanderWithin | Missing | No pathfinding system |
| llWater | Missing | No terrain/water system |
| llWhisper | Implemented | 10m broadcast; channel 0 goes to stdout |
| llWind | Missing | No wind simulation |
| llWorldPosToHUD | Missing | No HUD/camera system |
| llXorBase64 | Implemented | Cyclic-key XOR of base64 bytes |
| llXorBase64Strings | Implemented | Deprecated 6-bit base64-SYMBOL XOR (cyclic key, '=' passes through); in-world validated |
| llXorBase64StringsCorrect | Implemented | Cyclic byte XOR with the key truncated at its first NUL byte; in-world validated |
| llsRGB2Linear | Implemented | Inverse sRGB per component; in-world validated |
